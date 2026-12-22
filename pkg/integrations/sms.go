package integrations

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"

	"github.com/uug-ai/integrations/pkg/message"
)

// twilioAPIBase is Twilio's API; tests point it at a local server.
var twilioAPIBase = "https://api.twilio.com/2010-04-01"

// SmsOptions configures Sms.
type SmsOptions struct {
	// AccountSID is the Twilio account SID.
	AccountSID string `json:"accountsid,omitempty" validate:"required"`
	// AuthToken is the Twilio auth token.
	AuthToken string `json:"authtoken,omitempty" validate:"required"`
	// From is the sending phone number.
	From string `json:"from,omitempty" validate:"required"`
	// To is the receiving phone number.
	To string `json:"to,omitempty" validate:"required"`
}

// SmsOptionsBuilder builds SmsOptions.
type SmsOptionsBuilder struct {
	options *SmsOptions
}

// NewSmsOptions starts building SmsOptions.
func NewSmsOptions() *SmsOptionsBuilder {
	return &SmsOptionsBuilder{options: &SmsOptions{}}
}

// SetAccountSID sets the Twilio account SID.
func (b *SmsOptionsBuilder) SetAccountSID(accountSID string) *SmsOptionsBuilder {
	b.options.AccountSID = accountSID
	return b
}

// SetAuthToken sets the Twilio auth token.
func (b *SmsOptionsBuilder) SetAuthToken(authToken string) *SmsOptionsBuilder {
	b.options.AuthToken = authToken
	return b
}

// SetFrom sets the sending phone number.
func (b *SmsOptionsBuilder) SetFrom(from string) *SmsOptionsBuilder {
	b.options.From = from
	return b
}

// SetTo sets the receiving phone number.
func (b *SmsOptionsBuilder) SetTo(to string) *SmsOptionsBuilder {
	b.options.To = to
	return b
}

// Build returns the configured SmsOptions.
func (b *SmsOptionsBuilder) Build() *SmsOptions {
	return b.options
}

// Sms sends a text message through Twilio.
type Sms struct {
	options *SmsOptions
}

// NewSms validates opts and returns a Sms sender that uses a copy of them.
func NewSms(opts *SmsOptions) (*Sms, error) {
	if err := validateOptions("sms", opts); err != nil {
		return nil, err
	}
	options := *opts
	return &Sms{options: &options}, nil
}

// smsMaxLength is the longest body Twilio accepts.
const smsMaxLength = 1600

// Send texts the message to the configured number and reports whether Twilio
// took it.
func (sms *Sms) Send(m message.Message) bool {
	if err := sms.SendWithContext(context.Background(), m); err != nil {
		log.Print(err)
		return false
	}
	return true
}

// SendWithContext texts the message to the configured number: the title, the
// body and the first media link, each on its own line, cut to Twilio's limit.
// It returns a ProviderStatusError, with Twilio's error code, when Twilio
// refuses it.
func (sms *Sms) SendWithContext(ctx context.Context, m message.Message) error {
	return sendTwilioSMS(ctx, twilioAPIBase, sms.options.AccountSID, sms.options.AuthToken, sms.options.From, sms.options.To, smsText(m))
}

// smsText is the text of an SMS for m.
func smsText(m message.Message) string {
	lines := []string{}
	for _, line := range []string{m.Title, m.Body} {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, strings.TrimSpace(line))
		}
	}
	if len(m.Media) > 0 && m.Media[0].Url != "" {
		lines = append(lines, m.Media[0].Url)
	}
	return truncateRunes(strings.Join(lines, "\n"), smsMaxLength)
}

// sendTwilioSMS posts a message to Twilio's Messages API. It replaces
// github.com/sfreiberg/gotwilio, which pulled in golang-jwt/jwt v3
// (GO-2025-3553) and gorilla/schema v1.1.0 (GO-2024-2958). A refusal reports
// the status and Twilio's error code only: Twilio's error message can repeat
// the phone numbers.
func sendTwilioSMS(ctx context.Context, apiBase, accountSid, authToken, from, to, body string) error {
	form := url.Values{}
	form.Set("From", from)
	form.Set("To", to)
	form.Set("Body", body)

	endpoint := apiBase + "/Accounts/" + url.PathEscape(accountSid) + "/Messages.json"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return withoutURL("twilio", err)
	}
	req.SetBasicAuth(accountSid, authToken)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := providerClient.Do(req)
	if err != nil {
		return withoutURL("twilio", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		statusErr := ProviderStatusError{Provider: "twilio", StatusCode: resp.StatusCode}
		var twilioError struct {
			Code json.Number `json:"code"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&twilioError) == nil {
			statusErr.Code = twilioError.Code.String()
		}
		return statusErr
	}
	return nil
}
