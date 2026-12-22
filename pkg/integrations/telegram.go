package integrations

import (
	"context"
	"log"
	"net/http"
	"strings"

	tgbotapi "gopkg.in/telegram-bot-api.v4"

	"github.com/uug-ai/integrations/pkg/message"
)

// TelegramOptions configures Telegram.
type TelegramOptions struct {
	// Token is the bot token.
	Token string `json:"token,omitempty" validate:"required"`
	// Channel is the channel name, or c<id>_<hash> for a private channel.
	Channel string `json:"channel,omitempty" validate:"required"`
}

// TelegramOptionsBuilder builds TelegramOptions.
type TelegramOptionsBuilder struct {
	options *TelegramOptions
}

// NewTelegramOptions starts building TelegramOptions.
func NewTelegramOptions() *TelegramOptionsBuilder {
	return &TelegramOptionsBuilder{options: &TelegramOptions{}}
}

// SetToken sets the bot token.
func (b *TelegramOptionsBuilder) SetToken(token string) *TelegramOptionsBuilder {
	b.options.Token = token
	return b
}

// SetChannel sets the channel name, or c<id>_<hash> for a private channel.
func (b *TelegramOptionsBuilder) SetChannel(channel string) *TelegramOptionsBuilder {
	b.options.Channel = channel
	return b
}

// Build returns the configured TelegramOptions.
func (b *TelegramOptionsBuilder) Build() *TelegramOptions {
	return b.options
}

// Telegram posts the message to a Telegram channel with a bot.
type Telegram struct {
	options *TelegramOptions
}

// NewTelegram validates opts and returns a Telegram sender that uses a copy of them.
func NewTelegram(opts *TelegramOptions) (*Telegram, error) {
	if err := validateOptions("telegram", opts); err != nil {
		return nil, err
	}
	options := *opts
	return &Telegram{options: &options}, nil
}

// telegramTransport carries the Bot API requests; nil is the default
// transport. Tests replace it to answer locally.
var telegramTransport http.RoundTripper

// Send posts the message body, and the first media link, to the channel and
// reports whether Telegram took it.
func (t *Telegram) Send(m message.Message) bool {
	if err := t.SendWithContext(context.Background(), m); err != nil {
		log.Print(err)
		return false
	}
	return true
}

// telegramChatName turns a private channel's web id (c<id>_<hash>, as copied
// from web.telegram.org) into its chat id (-100<id>); other names pass as is.
func telegramChatName(channel string) string {
	if strings.HasPrefix(channel, "c") {
		channelId := strings.Split(channel, "_")[0]
		return strings.Replace(channelId, "c", "-100", 1)
	}
	return channel
}

// SendWithContext posts the message body, and the first media link, to the
// channel. Errors never contain the bot token.
func (t *Telegram) SendWithContext(ctx context.Context, m message.Message) error {
	text := m.Body
	if len(m.Media) > 0 && m.Media[0].Url != "" {
		text = text + "\r\n" + m.Media[0].Url
	}
	return runWithContext(ctx, func() error {
		bot, err := newTelegramBot(t.options.Token)
		if err != nil {
			return withoutURL("telegram", err)
		}
		_, err = bot.Send(tgbotapi.NewMessageToChannel(telegramChatName(t.options.Channel), text))
		return withoutURL("telegram", err)
	})
}

// newTelegramBot builds the bot with a client that has a timeout.
// tgbotapi.NewBotAPI would use http.DefaultClient, which has none.
func newTelegramBot(token string) (*tgbotapi.BotAPI, error) {
	return tgbotapi.NewBotAPIWithClient(token, &http.Client{Timeout: providerTimeout, Transport: telegramTransport})
}
