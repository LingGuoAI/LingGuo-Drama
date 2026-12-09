package openai

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func miniMaxTestConfig(serverURL string) Config {
	cfg := Config{OpenAIBaseURL: serverURL, OpenAIKey: "fixture", OpenAIImageModel: "MiniMax-H3-Image"}
	cfg.SelectMiniMaxImage("minimax", cfg.OpenAIImageModel)
	return cfg
}

func TestMiniMaxImageResults(t *testing.T) {
	for _, tc := range []struct {
		name, response string
		want           []string
		failure        string
	}{
		{"partial success", `{"data":[{"error":{"code":"1027","message":"withheld"}},{"url":"https://example.com/image.png"}]}`, []string{"https://example.com/image.png"}, ""},
		{"item error", `{"data":[{"error":{"code":"1027","message":"withheld"}}]}`, nil, "1027"},
		{"missing URL", `{"data":[{}]}`, nil, "no image URLs"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, tc.response)
			}))
			defer server.Close()
			provider := NewProvider(miniMaxTestConfig(server.URL))
			urls, err := provider.GenerateImage(ImageRequest{Prompt: "portrait", N: 2})
			if !reflect.DeepEqual(urls, tc.want) || (err == nil) != (tc.failure == "") || (err != nil && !strings.Contains(err.Error(), tc.failure)) {
				t.Fatalf("got urls=%v, err=%v", urls, err)
			}
		})
	}
}

func TestMiniMaxImageTransport(t *testing.T) {
	var redirected atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/replayed" {
			redirected.Add(1)
			return
		}
		http.Redirect(w, r, "/replayed", http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	provider := NewProvider(miniMaxTestConfig(server.URL)).(*miniMaxImageClient)
	transport := provider.client.Transport.(*http.Transport)
	if provider.client.Timeout < 10*time.Minute || transport.ResponseHeaderTimeout < 10*time.Minute {
		t.Fatalf("short image timeouts: client=%v, headers=%v", provider.client.Timeout, transport.ResponseHeaderTimeout)
	}
	if _, err := provider.GenerateImage(ImageRequest{Prompt: "portrait"}); err == nil || redirected.Load() != 0 {
		t.Fatalf("redirected submissions=%d, err=%v", redirected.Load(), err)
	}
}

func TestMiniMaxNameWithoutImageConfigKeepsDefaultClient(t *testing.T) {
	cfg := Config{Provider: "minimax", OpenAIImageModel: "MiniMax-H3-Image"}
	if _, ok := NewProvider(cfg).(*OpenAIClient); !ok || cfg.IsMiniMaxImage() {
		t.Fatal("a provider name alone must preserve the existing client and retry policy")
	}
	cfg.SelectMiniMaxImage("minimax", "custom-image")
	if cfg.IsMiniMaxImage() {
		t.Fatal("a different image model selected the H3 transport")
	}
}
