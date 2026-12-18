package segment

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/aroma-zone/terraform-provider-az-segment/internal/segfake"
)

func TestError_CarriesTheAPIMessage(t *testing.T) {
	f := segfake.New(t)
	c := New(f.URL, "token", "test")
	_, hr, err := c.API.ActivationsAPI.GetActivationFromAudience(c.Ctx(context.Background()), "spa_1", "aud_1", "act_x").Execute()
	if err == nil || !IsNotFound(hr) {
		t.Fatalf("err=%v status=%d, want a 404", err, Status(hr))
	}
	if msg := Error(err, hr); !strings.HasPrefix(msg, "HTTP 404: ") || !strings.Contains(msg, "Activation not found") {
		t.Errorf("Error() = %q", msg)
	}
}

func TestCtx_SendsTheToken(t *testing.T) {
	f := segfake.New(t)
	c := New(f.URL, "secret-token", "test")
	_, _, _ = c.API.AudiencesAPI.GetAudience(c.Ctx(context.Background()), "spa_1", "aud_1").Execute()
	if len(f.Requests) != 1 {
		t.Fatalf("requests = %v", f.Requests)
	}
	if got := f.LastAuth; got != "Bearer secret-token" {
		t.Errorf("Authorization = %q", got)
	}
}

func TestWithLockRetry_GivesUpOnOtherErrors(t *testing.T) {
	calls := 0
	err := WithLockRetry(context.Background(), func() (*http.Response, error) {
		calls++
		return nil, errorString("HTTP 400: bad query")
	})
	if err == nil || calls != 1 {
		t.Errorf("err=%v calls=%d, want one call and the error", err, calls)
	}
}
