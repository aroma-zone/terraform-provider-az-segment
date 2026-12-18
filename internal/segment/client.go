// Package segment wraps Segment's generated Public API SDK
// (github.com/segmentio/public-api-sdk-go) for the resources of this
// provider: authentication, base URL, retries and error messages.
package segment

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/hashicorp/go-retryablehttp"
	api "github.com/segmentio/public-api-sdk-go/api"
)

// DefaultURL is the Public API of a workspace hosted in the US. A workspace
// hosted in the EU uses https://eu1.api.segmentapis.com.
const DefaultURL = "https://api.segmentapis.com"

// Client is the configured SDK client handed to every resource.
type Client struct {
	API   *api.APIClient
	token string
}

// New builds a client for the Public API at url, authenticated with token.
// Requests that get a 429 (the audience endpoints allow 50 writes a minute)
// or a 5xx are retried, honouring Retry-After.
func New(url, token, version string) *Client {
	retry := retryablehttp.NewClient()
	retry.RetryMax = 8
	retry.RetryWaitMin = 2 * time.Second
	retry.RetryWaitMax = 65 * time.Second
	retry.Logger = nil

	cfg := api.NewConfiguration()
	cfg.UserAgent = "aroma-zone/az-segment (terraform " + version + ")"
	cfg.Servers = api.ServerConfigurations{{URL: strings.TrimRight(url, "/")}}
	cfg.HTTPClient = retry.StandardClient()
	return &Client{API: api.NewAPIClient(cfg), token: token}
}

// Ctx returns ctx carrying the Public API token, as the SDK expects.
func (c *Client) Ctx(ctx context.Context) context.Context {
	return context.WithValue(ctx, api.ContextAccessToken, c.token)
}

// IsNotFound reports whether a call failed because the object does not exist.
func IsNotFound(resp *http.Response) bool {
	return resp != nil && resp.StatusCode == http.StatusNotFound
}

// Status returns the HTTP status of a call, 0 when there is no response.
func Status(resp *http.Response) int {
	if resp == nil {
		return 0
	}
	return resp.StatusCode
}

// Error describes a failed call with the HTTP status and the API's own
// message, which the SDK keeps in the error body rather than in Error().
func Error(err error, resp *http.Response) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	var apiErr *api.GenericOpenAPIError
	if errors.As(err, &apiErr) && len(apiErr.Body()) > 0 {
		msg = strings.TrimSpace(string(apiErr.Body()))
	}
	if resp != nil {
		return fmt.Sprintf("HTTP %d: %s", resp.StatusCode, msg)
	}
	return msg
}
