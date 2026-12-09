package jobs

import (
	"context"
	"fmt"

	"github.com/hibiken/asynq"
	"spiritFruit/pkg/openai"
)

func generateJobImage(ctx context.Context, config openai.Config, req openai.ImageRequest) ([]string, error) {
	// A previous attempt may have generated a billable image even if the worker lost the response.
	if retries, _ := asynq.GetRetryCount(ctx); retries > 0 && config.IsMiniMaxImage() {
		return nil, fmt.Errorf("MiniMax image generation cannot be replayed")
	}
	return openai.NewProvider(config).GenerateImage(req)
}

func imageJobError(config openai.Config, err error) error {
	if err != nil && config.IsMiniMaxImage() {
		return fmt.Errorf("%w: %w", err, asynq.SkipRetry)
	}
	return err
}
