package integrations

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// providerTimeout bounds one HTTP request to a provider made by a sender in
// this package. A caller's context can end it sooner.
const providerTimeout = 10 * time.Second

var providerClient = &http.Client{Timeout: providerTimeout}

// ProviderStatusError reports that a provider answered with a non-2xx HTTP
// status. It names the provider and status only: a provider's response body
// can repeat recipients or keys, so it is never included.
type ProviderStatusError struct {
	Provider   string
	StatusCode int
	// Code is the provider's own error code when it gives one (for Twilio,
	// the numeric "code" of its error response), else empty.
	Code string
}

func (err ProviderStatusError) Error() string {
	if err.Code != "" {
		return fmt.Sprintf("%s: provider returned HTTP %d (code %s)", err.Provider, err.StatusCode, err.Code)
	}
	return fmt.Sprintf("%s: provider returned HTTP %d", err.Provider, err.StatusCode)
}

// HTTPStatusCode lets callers tell a rejected message (4xx) from an
// unavailable provider (5xx).
func (err ProviderStatusError) HTTPStatusCode() int {
	return err.StatusCode
}

// checkStatus returns a ProviderStatusError for a non-2xx response.
func checkStatus(provider string, resp *http.Response) error {
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return ProviderStatusError{Provider: provider, StatusCode: resp.StatusCode}
	}
	return nil
}

// withoutURL drops the request URL from a transport error. Several providers
// put the key or token in the URL (Telegram's bot token, IFTTT's webhook key),
// and net/http repeats the URL in its errors. The underlying error stays
// wrapped, so timeouts and cancellation are still recognisable.
func withoutURL(provider string, err error) error {
	if err == nil {
		return nil
	}
	var urlError *url.Error
	if errors.As(err, &urlError) {
		return fmt.Errorf("%s: %s request failed: %w", provider, urlError.Op, urlError.Err)
	}
	return fmt.Errorf("%s: %w", provider, err)
}

// runWithContext runs send, which cannot take a context itself, and returns
// when it finishes or when ctx ends, whichever comes first. A send still
// running then finishes in the background and its result is ignored.
func runWithContext(ctx context.Context, send func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				done <- fmt.Errorf("sender panicked: %v", recovered)
			}
		}()
		done <- send()
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// truncateRunes shortens s to at most limit characters.
func truncateRunes(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit])
}
