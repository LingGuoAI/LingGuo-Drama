//go:build cgo

package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hibiken/asynq"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"spiritFruit/app/models/ai_config"
	"spiritFruit/app/models/async_tasks"
	"spiritFruit/pkg/database"
)

func TestMiniMaxCharacterImageJob(t *testing.T) {
	t.Chdir(t.TempDir())
	db, err := gorm.Open(sqlite.Open("tasks.db"))
	if err != nil {
		t.Fatal(err)
	}
	prior := database.DB
	database.DB = db
	t.Cleanup(func() {
		database.DB = prior
		if sqlDB, err := db.DB(); err == nil {
			sqlDB.Close()
		}
	})
	if err := db.AutoMigrate(&ai_config.AiConfig{}, &async_tasks.AsyncTask{}, &async_tasks.AsyncTaskEvent{}); err != nil {
		t.Fatal(err)
	}

	var attempts atomic.Int32
	mux := http.NewServeMux()
	upstream := httptest.NewServer(mux)
	defer upstream.Close()
	mux.HandleFunc("GET /result.png", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "image fixture")
	})
	mux.HandleFunc("POST /v1/images/generations", func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if r.Header.Get("Authorization") != "Bearer fixture" || body["model"] != "MiniMax-H3-Image-Highspeed" ||
			body["size"] != "1024x1024" || body["n"] != float64(1) || body["output_format"] != "png" || body["response_format"] != "url" {
			t.Errorf("unexpected image request: %v", body)
		}
		switch body["prompt"] {
		case "portrait":
			fmt.Fprintf(w, `{"data":[{"url":%q}],"output_format":"png"}`, upstream.URL+"/result.png")
		case "withheld":
			w.WriteHeader(http.StatusUnprocessableEntity)
			fmt.Fprint(w, `{"error":{"type":"invalid_request_error","message":"content check (1027)","http_code":"422"}}`)
		default:
			t.Errorf("unexpected prompt: %v", body["prompt"])
		}
	})
	provider, service, key, base := "minimax", "image", "fixture", upstream.URL+"/v1/"
	config := ai_config.AiConfig{Provider: &provider, ServiceType: &service, ApiKey: &key, BaseUrl: &base, Model: []string{"MiniMax-H3-Image-Highspeed"}}
	if err := db.Create(&config).Error; err != nil {
		t.Fatal(err)
	}

	for _, prompt := range []string{"portrait", "withheld"} {
		t.Run(prompt, func(t *testing.T) {
			task := async_tasks.AsyncTask{Type: "generate_image"}
			if err := db.Create(&task).Error; err != nil {
				t.Fatal(err)
			}
			payload := []byte(fmt.Sprintf(`{"asyncTaskId":%d,"prompt":%q}`, task.ID, prompt))
			before := attempts.Load()
			err := HandleGenerateImage(context.Background(), asynq.NewTask("generate_image", payload))
			if attempts.Load() != before+1 {
				t.Fatalf("got %d generation submissions", attempts.Load()-before)
			}
			if readErr := db.First(&task, task.ID).Error; readErr != nil {
				t.Fatal(readErr)
			}
			if prompt == "withheld" {
				if !errors.Is(err, asynq.SkipRetry) || task.Status != async_tasks.StatusFailed || !strings.Contains(task.ErrorMsg, "1027") {
					t.Fatalf("unexpected failure: err=%v, status=%d, detail=%q", err, task.Status, task.ErrorMsg)
				}
				return
			}
			if err != nil || task.Status != async_tasks.StatusSuccess {
				t.Fatalf("generation failed: err=%v, status=%d", err, task.Status)
			}
			var result struct{ URL string }
			if err := json.Unmarshal([]byte(task.Result), &result); err != nil {
				t.Fatal(err)
			}
			image, err := os.ReadFile(result.URL)
			if err != nil || string(image) != "image fixture" {
				t.Fatalf("saved image: %q, %v", image, err)
			}
		})
	}
}
