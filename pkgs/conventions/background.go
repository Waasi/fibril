package conventions

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/gofiber/fiber/v3"
)

func InBackground(ctx fiber.Ctx, name string, task func(ctx context.Context) error) {
	tasks := trackerOf(ctx.App())
	detached, cancel := context.WithTimeout(context.WithoutCancel(ctx.Context()), backgroundTimeout)
	tasks.start()
	go func() {
		defer tasks.finish()
		defer cancel()
		if err := recovered(detached, task); err != nil {
			slog.Error("background task failed", "task", name, "error", err)
		}
	}()
}

func WaitForBackground(ctx context.Context, app *fiber.App) error {
	select {
	case <-trackerOf(app).finished():
		return nil
	case <-ctx.Done():
		return fmt.Errorf("background tasks are still running: %w", ctx.Err())
	}
}

func recovered(ctx context.Context, task func(ctx context.Context) error) (err error) {
	defer func() {
		if reason := recover(); reason != nil {
			err = fmt.Errorf("%w: %v", ErrPanic, reason)
		}
	}()
	return task(ctx)
}

func trackerOf(app *fiber.App) *tracker {
	trackerCreation.Lock()
	defer trackerCreation.Unlock()
	if known, exists := fiber.GetState[*tracker](app.State(), trackerKey); exists {
		return known
	}
	created := &tracker{idle: closedChannel()}
	app.State().Set(trackerKey, created)
	return created
}

func (tracker *tracker) start() {
	tracker.mutex.Lock()
	defer tracker.mutex.Unlock()
	if tracker.running == 0 {
		tracker.idle = make(chan struct{})
	}
	tracker.running++
}

func (tracker *tracker) finish() {
	tracker.mutex.Lock()
	defer tracker.mutex.Unlock()
	tracker.running--
	if tracker.running == 0 {
		close(tracker.idle)
	}
}

func (tracker *tracker) finished() <-chan struct{} {
	tracker.mutex.Lock()
	defer tracker.mutex.Unlock()
	return tracker.idle
}

func closedChannel() chan struct{} {
	channel := make(chan struct{})
	close(channel)
	return channel
}
