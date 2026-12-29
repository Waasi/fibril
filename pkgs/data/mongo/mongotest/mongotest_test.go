package mongotest

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/waasi/fibril/pkgs/data/mongo"
)

const pingTime = 2 * time.Second

var errWrongPassword = errors.New("wrong password")

func timesOut(ctx context.Context) error {
	pause, cancel := context.WithTimeout(ctx, pingTime)
	defer cancel()
	<-pause.Done()
	return pause.Err()
}

func TestWaitingForMongoDB(t *testing.T) {
	answersAfter := func(failures int) func(context.Context) error {
		return func(ctx context.Context) error {
			if failures == 0 {
				return nil
			}
			failures--
			return timesOut(ctx)
		}
	}
	for name, test := range map[string]struct {
		ping       func(context.Context) error
		isRequired bool
		want       error
		wait       time.Duration
	}{
		"ready":                  {answersAfter(0), true, nil, 0},
		"starts slowly":          {answersAfter(3), true, nil, 3 * pingTime},
		"never answers":          {timesOut, true, context.DeadlineExceeded, requiredTimeout},
		"not required":           {timesOut, false, context.DeadlineExceeded, pingTime},
		"refuses the connection": {func(context.Context) error { return errWrongPassword }, true, errWrongPassword, 0},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				err := new(patience).wait(t.Context(), test.ping, test.isRequired)
				if waited := time.Since(start); !errors.Is(err, test.want) || waited != test.wait {
					t.Errorf("got %v after %s, want %v after %s", err, waited, test.want, test.wait)
				}
			})
		})
	}
}

func TestAMissingMongoDBIsWaitedForOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var shared patience
		for _, want := range []time.Duration{requiredTimeout, pingTime, pingTime} {
			start := time.Now()
			if err := shared.wait(t.Context(), timesOut, true); err == nil || time.Since(start) != want {
				t.Errorf("got %v after %s, want an error after %s", err, time.Since(start), want)
			}
		}
	})
}

func TestAnUnreachableMongoDBTimesOut(t *testing.T) {
	database, err := mongo.NewDatabase("mongodb://127.0.0.1:1", "fibril_test")
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Ping(t.Context()); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("the wait would not continue after %v", err)
	}
}
