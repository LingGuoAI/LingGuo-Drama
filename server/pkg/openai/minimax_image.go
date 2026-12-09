package openai

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// SelectMiniMaxImage opts an explicitly configured H3 image model into its transport and retry policy.
func (c *Config) SelectMiniMaxImage(provider, model string) {
	c.miniMaxImage = provider == "minimax" && (model == "MiniMax-H3-Image" || model == "MiniMax-H3-Image-Highspeed")
}

func (c Config) IsMiniMaxImage() bool {
	return c.miniMaxImage
}

type miniMaxImageClient struct {
	config Config
	client *http.Client
}

func (c *miniMaxImageClient) GenerateScript(ScriptRequest) (string, error) {
	return "", fmt.Errorf("the MiniMax image configuration only supports image generation")
}

func (c *miniMaxImageClient) GenerateImage(req ImageRequest) ([]string, error) {
	payload := struct {
		Model          string `json:"model"`
		Prompt         string `json:"prompt"`
		N              int    `json:"n,omitempty"`
		Size           string `json:"size,omitempty"`
		ResponseFormat string `json:"response_format"`
		OutputFormat   string `json:"output_format"`
	}{Model: c.config.OpenAIImageModel, Prompt: req.Prompt, N: req.N, Size: req.Size, ResponseFormat: "url", OutputFormat: "png"}

	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequest(http.MethodPost, strings.TrimRight(c.config.OpenAIBaseURL, "/")+"/images/generations", bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+c.config.OpenAIKey)
	request.Header.Set("Content-Type", "application/json")
	response, err := c.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		var failure CommonErrorResponse
		json.NewDecoder(io.LimitReader(response.Body, 16<<10)).Decode(&failure)
		return nil, fmt.Errorf("MiniMax image generation returned HTTP %d: %s", response.StatusCode, failure.Error.Message)
	}
	var result struct {
		Data []struct {
			URL   string `json:"url"`
			Error *struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		} `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode MiniMax image response: %w", err)
	}
	var urls []string
	var itemError error
	for _, item := range result.Data {
		if item.Error != nil {
			itemError = fmt.Errorf("MiniMax image error %s: %s", item.Error.Code, item.Error.Message)
		} else if item.URL != "" {
			urls = append(urls, item.URL)
		}
	}
	if len(urls) == 0 {
		if itemError != nil {
			return nil, itemError
		}
		return nil, fmt.Errorf("MiniMax returned no image URLs")
	}
	return urls, nil
}
