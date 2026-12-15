package worker

import (
	"context"
	"log/slog"
	"time"
)

func Poll(ctx context.Context, name string, next func(context.Context) (bool, error)) {
	for ctx.Err() == nil {
		attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
		more, err := next(attempt)
		cancel()

		delay := 200 * time.Millisecond
		if err != nil && ctx.Err() == nil {
			slog.Warn("background task failed", "worker", name, "error", err)
			delay = time.Second
		} else if more {
			continue
		}

		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
		case <-timer.C:
		}
		timer.Stop()
	}
}
