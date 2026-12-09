package v1

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestMiniMaxTextConfig(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model    string
			Messages []struct{ Role, Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected route: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("missing configured MiniMax credential")
		}
		if body.Model != "MiniMax-M4" || len(body.Messages) != 1 || body.Messages[0].Role != "user" {
			t.Errorf("unexpected model or messages: %+v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","reasoning_content":"thinking","content":"Ready"}}]}`))
	}))
	defer upstream.Close()
	form, err := json.Marshal(TestConfigReq{
		BaseURL:  upstream.URL + "/v1",
		APIKey:   "test-key",
		Provider: "minimax",
		Model:    []string{"MiniMax-M4"},
	})
	if err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/test-text", bytes.NewReader(form))
	ctx.Request.Header.Set("Content-Type", "application/json")
	new(AiController).TestTextConfig(ctx)
	var result struct{ Data struct{ Reply string } }
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != http.StatusOK || result.Data.Reply != "Ready" {
		t.Fatalf("unexpected result: %d %s", recorder.Code, recorder.Body.String())
	}
}
