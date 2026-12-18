package segment

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// LockWait is the first wait before retrying a locked update; it doubles up
// to a minute. Tests shorten it.
var LockWait = 10 * time.Second

// WithLockRetry retries an update while Segment keeps the computation
// locked: an updated audience or computed trait is locked until the previous
// change has been computed. Any other error is returned at once.
func WithLockRetry(ctx context.Context, call func() (*http.Response, error)) error {
	wait := LockWait
	for attempt := 0; ; attempt++ {
		hr, err := call()
		if err == nil {
			return nil
		}
		msg := Error(err, hr)
		locked := strings.Contains(strings.ToLower(msg), "lock")
		if !locked || attempt >= 8 {
			return errorString(msg)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		if wait < time.Minute {
			wait *= 2
		}
	}
}

type errorString string

func (e errorString) Error() string { return string(e) }
