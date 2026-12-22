package integrations

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"

	"github.com/uug-ai/integrations/pkg/message"
)

// AlexaOptions configures Alexa.
type AlexaOptions struct {
	// AccessCode is the Notify Me access code.
	AccessCode string `json:"accesscode,omitempty" validate:"required"`
}

// AlexaOptionsBuilder builds AlexaOptions.
type AlexaOptionsBuilder struct {
	options *AlexaOptions
}

// NewAlexaOptions starts building AlexaOptions.
func NewAlexaOptions() *AlexaOptionsBuilder {
	return &AlexaOptionsBuilder{options: &AlexaOptions{}}
}

// SetAccessCode sets the Notify Me access code.
func (b *AlexaOptionsBuilder) SetAccessCode(accessCode string) *AlexaOptionsBuilder {
	b.options.AccessCode = accessCode
	return b
}

// Build returns the configured AlexaOptions.
func (b *AlexaOptionsBuilder) Build() *AlexaOptions {
	return b.options
}

// Alexa sends the message to an Echo through Notify Me.
type Alexa struct {
	options *AlexaOptions
}

// NewAlexa validates opts and returns a Alexa sender that uses a copy of them.
func NewAlexa(opts *AlexaOptions) (*Alexa, error) {
	if err := validateOptions("alexa", opts); err != nil {
		return nil, err
	}
	options := *opts
	return &Alexa{options: &options}, nil
}

// alexaURL is Notify Me's endpoint; tests point it at a local server.
var alexaURL = "https://api.notifymyecho.com/v1/NotifyMe"

// Send delivers the message body as an Alexa notification and reports whether
// Notify Me took it.
func (alexa *Alexa) Send(m message.Message) bool {
	if err := alexa.SendWithContext(context.Background(), m); err != nil {
		log.Print(err)
		return false
	}
	return true
}

// SendWithContext delivers the message body as an Alexa notification. It
// returns a ProviderStatusError when Notify Me answers with a non-2xx status.
func (alexa *Alexa) SendWithContext(ctx context.Context, m message.Message) error {
	payload, err := json.Marshal(map[string]string{"notification": m.Body, "accessCode": alexa.options.AccessCode})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, alexaURL, bytes.NewReader(payload))
	if err != nil {
		return withoutURL("alexa", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := providerClient.Do(req)
	if err != nil {
		return withoutURL("alexa", err)
	}
	defer resp.Body.Close()
	return checkStatus("alexa", resp)
}
