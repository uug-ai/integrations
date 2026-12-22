package integrations

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"

	"github.com/uug-ai/integrations/pkg/message"
)

// IftttOptions configures Ifttt.
type IftttOptions struct {
	// Token is the IFTTT webhook key.
	Token string `json:"token,omitempty" validate:"required"`
}

// IftttOptionsBuilder builds IftttOptions.
type IftttOptionsBuilder struct {
	options *IftttOptions
}

// NewIftttOptions starts building IftttOptions.
func NewIftttOptions() *IftttOptionsBuilder {
	return &IftttOptionsBuilder{options: &IftttOptions{}}
}

// SetToken sets the IFTTT webhook key.
func (b *IftttOptionsBuilder) SetToken(token string) *IftttOptionsBuilder {
	b.options.Token = token
	return b
}

// Build returns the configured IftttOptions.
func (b *IftttOptionsBuilder) Build() *IftttOptions {
	return b.options
}

// Ifttt triggers an IFTTT webhook event named after the message type.
type Ifttt struct {
	options *IftttOptions
}

// NewIfttt validates opts and returns a Ifttt sender that uses a copy of them.
func NewIfttt(opts *IftttOptions) (*Ifttt, error) {
	if err := validateOptions("ifttt", opts); err != nil {
		return nil, err
	}
	options := *opts
	return &Ifttt{options: &options}, nil
}

// iftttURL is the Webhooks trigger endpoint, with the event and key filled
// in; tests point it at a local server.
var iftttURL = "https://maker.ifttt.com/trigger/%s/with/key/%s"

// Send triggers the IFTTT event named after the message type and reports
// whether IFTTT took it.
func (ifthisthenthat *Ifttt) Send(m message.Message) bool {
	if err := ifthisthenthat.SendWithContext(context.Background(), m); err != nil {
		log.Print(err)
		return false
	}
	return true
}

// SendWithContext triggers the IFTTT Webhooks event named after the message
// type, with the title, body and timestamp as value1 to value3. It returns a
// ProviderStatusError when IFTTT answers with a non-2xx status. Errors never
// contain the request URL, which holds the webhook key.
func (ifthisthenthat *Ifttt) SendWithContext(ctx context.Context, m message.Message) error {
	payload, err := json.Marshal(map[string]string{
		"value1": m.Title,
		"value2": m.Body,
		"value3": strconv.FormatInt(m.Timestamp, 10),
	})
	if err != nil {
		return err
	}
	endpoint := fmt.Sprintf(iftttURL, url.PathEscape(m.Type), url.PathEscape(ifthisthenthat.options.Token))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return withoutURL("ifttt", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := providerClient.Do(req)
	if err != nil {
		return withoutURL("ifttt", err)
	}
	defer resp.Body.Close()
	return checkStatus("ifttt", resp)
}
