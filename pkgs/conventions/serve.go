package conventions

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"

	"github.com/gofiber/fiber/v3"
)

func Serve(app *fiber.App, address string) error {
	if path := os.Getenv(RoutesFileVariable); path != "" {
		return writeRoutes(app, path)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return runUntilDone(ctx, app, func() error { return app.Listen(address) })
}

func runUntilDone(ctx context.Context, app *fiber.App, listen func() error) error {
	stopped := make(chan error, 1)
	go func() { stopped <- listen() }()
	select {
	case err := <-stopped:
		return err
	case <-ctx.Done():
		deadline, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		return errors.Join(app.ShutdownWithContext(deadline), WaitForBackground(deadline, app))
	}
}
