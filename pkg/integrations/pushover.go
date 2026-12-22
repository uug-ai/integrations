package integrations

import (
	"context"
	"log"

	pusho "github.com/gregdel/pushover"
	"github.com/uug-ai/integrations/pkg/message"
)

// PushoverOptions configures Pushover.
type PushoverOptions struct {
	// ApiKey is the Pushover application token.
	ApiKey string `json:"api_key,omitempty" validate:"required"`
	// SendTo is the user or group key.
	SendTo string `json:"send_to,omitempty" validate:"required"`
}

// PushoverOptionsBuilder builds PushoverOptions.
type PushoverOptionsBuilder struct {
	options *PushoverOptions
}

// NewPushoverOptions starts building PushoverOptions.
func NewPushoverOptions() *PushoverOptionsBuilder {
	return &PushoverOptionsBuilder{options: &PushoverOptions{}}
}

// SetApiKey sets the Pushover application token.
func (b *PushoverOptionsBuilder) SetApiKey(apiKey string) *PushoverOptionsBuilder {
	b.options.ApiKey = apiKey
	return b
}

// SetSendTo sets the user or group key.
func (b *PushoverOptionsBuilder) SetSendTo(sendTo string) *PushoverOptionsBuilder {
	b.options.SendTo = sendTo
	return b
}

// Build returns the configured PushoverOptions.
func (b *PushoverOptionsBuilder) Build() *PushoverOptions {
	return b.options
}

// Pushover sends the message as a Pushover notification.
type Pushover struct {
	options *PushoverOptions
}

// NewPushover validates opts and returns a Pushover sender that uses a copy of them.
func NewPushover(opts *PushoverOptions) (*Pushover, error) {
	if err := validateOptions("pushover", opts); err != nil {
		return nil, err
	}
	options := *opts
	return &Pushover{options: &options}, nil
}

// Send delivers the message to the Pushover user or group and reports whether
// Pushover took it.
func (pushover *Pushover) Send(m message.Message) bool {
	if err := pushover.SendWithContext(context.Background(), m); err != nil {
		log.Print(err)
		return false
	}
	return true
}

// SendWithContext delivers "<title> <body>" to the Pushover user or group,
// cut to Pushover's 1024-character limit so a long body is not refused.
func (pushover *Pushover) SendWithContext(ctx context.Context, m message.Message) error {
	return runWithContext(ctx, func() error {
		app := pusho.New(pushover.options.ApiKey)
		recipient := pusho.NewRecipient(pushover.options.SendTo)
		text := truncateRunes(m.Title+" "+m.Body, pusho.MessageMaxLength)
		_, err := app.SendMessage(pusho.NewMessage(text), recipient)
		return withoutURL("pushover", err)
	})
}
