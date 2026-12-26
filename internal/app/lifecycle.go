package app

import (
	"context"
	"log/slog"
)

func waitForStop(ctx context.Context, errCh <-chan error, logger *slog.Logger) error {
	select {
	case <-ctx.Done():
		logger.Info("shutting down")
		return nil
	case runErr := <-errCh:
		logger.Error("server error", "err", runErr)
		return runErr
	}
}
