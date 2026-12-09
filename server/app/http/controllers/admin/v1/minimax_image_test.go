package v1

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestMiniMaxImageConfigProbe(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The probe requests a single image. An item-level failure must reach the caller.
		fmt.Fprint(w, `{"data":[{"error":{"code":"1027","message":"withheld"}}]}`)
	}))
	defer upstream.Close()
	router := gin.New()
	router.POST("/tasks/testImageConfig", new(AiController).TestImageConfig)
	body := fmt.Sprintf(`{"provider":"minimax","model":["MiniMax-H3-Image"],"base_url":%q,"api_key":"fixture"}`, upstream.URL+"/v1")
	req := httptest.NewRequest(http.MethodPost, "/tasks/testImageConfig", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	if response.Code != http.StatusInternalServerError || !strings.Contains(response.Body.String(), "1027") {
		t.Fatalf("unexpected probe response: %d %s", response.Code, response.Body.String())
	}
}
