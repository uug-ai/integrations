package integrations

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/uug-ai/integrations/pkg/message"
	pushb "github.com/xconstruct/go-pushbullet"
)

func alertMessage() message.Message {
	return message.Message{
		Type:      "customalert",
		Title:     "Person at the gate",
		Body:      "Front gate camera saw a person at 21:04.",
		Timestamp: 1798000000,
		Media:     []message.Media{{Url: "https://hub.example/media/1"}},
	}
}

func statusServer(t *testing.T, status int, inspect func(*http.Request)) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if inspect != nil {
			inspect(r)
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(server.Close)
	return server
}

func wantStatus(t *testing.T, err error, status int) {
	t.Helper()
	var statusErr interface{ HTTPStatusCode() int }
	if !errors.As(err, &statusErr) || statusErr.HTTPStatusCode() != status {
		t.Fatalf("error = %v, want HTTP %d", err, status)
	}
}

func TestAlexaReportsOutcome(t *testing.T) {
	var got map[string]string
	server := statusServer(t, http.StatusOK, func(r *http.Request) { json.NewDecoder(r.Body).Decode(&got) })
	alexaURL = server.URL
	t.Cleanup(func() { alexaURL = "https://api.notifymyecho.com/v1/NotifyMe" })
	alexa, _ := NewAlexa(NewAlexaOptions().SetAccessCode("code-1").Build())

	if err := alexa.SendWithContext(context.Background(), alertMessage()); err != nil {
		t.Fatal(err)
	}
	if got["notification"] != alertMessage().Body || got["accessCode"] != "code-1" {
		t.Fatalf("payload = %v", got)
	}

	alexaURL = statusServer(t, http.StatusUnauthorized, nil).URL
	wantStatus(t, alexa.SendWithContext(context.Background(), alertMessage()), http.StatusUnauthorized)
	if alexa.Send(alertMessage()) {
		t.Fatal("Send reported success for a refused notification")
	}
}

// A network failure used to panic, taking the caller's process down with it.
func TestAlexaNetworkFailureIsAnError(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	alexaURL = server.URL
	server.Close()
	t.Cleanup(func() { alexaURL = "https://api.notifymyecho.com/v1/NotifyMe" })
	alexa, _ := NewAlexa(NewAlexaOptions().SetAccessCode("code-1").Build())
	if err := alexa.SendWithContext(context.Background(), alertMessage()); err == nil {
		t.Fatal("want an error for an unreachable provider")
	}
}

func TestIftttTriggersTheEventAndHidesTheKey(t *testing.T) {
	var path string
	var values map[string]string
	server := statusServer(t, http.StatusOK, func(r *http.Request) {
		path = r.URL.Path
		json.NewDecoder(r.Body).Decode(&values)
	})
	iftttURL = server.URL + "/trigger/%s/with/key/%s"
	t.Cleanup(func() { iftttURL = "https://maker.ifttt.com/trigger/%s/with/key/%s" })
	ifttt, _ := NewIfttt(NewIftttOptions().SetToken("secret-key").Build())

	if err := ifttt.SendWithContext(context.Background(), alertMessage()); err != nil {
		t.Fatal(err)
	}
	if path != "/trigger/customalert/with/key/secret-key" {
		t.Fatalf("path = %q", path)
	}
	if values["value1"] != alertMessage().Title || values["value2"] != alertMessage().Body || values["value3"] != "1798000000" {
		t.Fatalf("values = %v", values)
	}

	closed := httptest.NewServer(http.NotFoundHandler())
	iftttURL = closed.URL + "/trigger/%s/with/key/%s"
	closed.Close()
	err := ifttt.SendWithContext(context.Background(), alertMessage())
	if err == nil || strings.Contains(err.Error(), "secret-key") {
		t.Fatalf("error = %v, want a failure without the key", err)
	}

	iftttURL = statusServer(t, http.StatusUnauthorized, nil).URL + "/trigger/%s/with/key/%s"
	wantStatus(t, ifttt.SendWithContext(context.Background(), alertMessage()), http.StatusUnauthorized)
}

func pushbulletServer(t *testing.T, devices []string, pushStatus int, pushes *atomic.Int32) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/devices":
			list := []map[string]any{}
			for _, iden := range devices {
				list = append(list, map[string]any{"iden": iden, "active": true})
			}
			json.NewEncoder(w).Encode(map[string]any{"devices": list})
		case "/pushes":
			pushes.Add(1)
			w.WriteHeader(pushStatus)
			io.WriteString(w, `{}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	pushbulletEndpoint = pushb.Endpoint{URL: server.URL}
	t.Cleanup(func() { pushbulletEndpoint = pushb.Endpoint{URL: "https://api.pushbullet.com/v2"} })
}

func TestPushbulletPushesToEveryDevice(t *testing.T) {
	var pushes atomic.Int32
	pushbulletServer(t, []string{"phone", "laptop"}, http.StatusOK, &pushes)
	sender, _ := NewPushbullet(NewPushbulletOptions().SetApiKey("token").Build())
	if err := sender.SendWithContext(context.Background(), alertMessage()); err != nil {
		t.Fatal(err)
	}
	if pushes.Load() != 2 {
		t.Fatalf("pushes = %d, want 2", pushes.Load())
	}
}

func TestPushbulletReportsNoDevicesAndFailedPushes(t *testing.T) {
	var pushes atomic.Int32
	pushbulletServer(t, nil, http.StatusOK, &pushes)
	sender, _ := NewPushbullet(NewPushbulletOptions().SetApiKey("token").Build())
	if err := sender.SendWithContext(context.Background(), alertMessage()); !errors.Is(err, ErrNoPushbulletDevices) {
		t.Fatalf("error = %v, want ErrNoPushbulletDevices", err)
	}

	pushbulletServer(t, []string{"phone"}, http.StatusUnauthorized, &pushes)
	if err := sender.SendWithContext(context.Background(), alertMessage()); err == nil {
		t.Fatal("want the failed push reported")
	}
	if sender.SendMessage(alertMessage()) {
		t.Fatal("SendMessage reported success for a failed push")
	}
}

// rewriteTransport sends every request to target, keeping its path.
type rewriteTransport struct{ target *url.URL }

func (rt rewriteTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host = rt.target.Scheme, rt.target.Host
	return http.DefaultTransport.RoundTrip(r)
}

func telegramServer(t *testing.T, sendOK bool, sent *atomic.Value) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		switch {
		case strings.HasSuffix(r.URL.Path, "/getMe"):
			io.WriteString(w, `{"ok":true,"result":{"id":1,"is_bot":true,"first_name":"hub","username":"hub_bot"}}`)
		case strings.HasSuffix(r.URL.Path, "/sendMessage"):
			sent.Store(map[string]string{"chat_id": r.PostForm.Get("chat_id"), "text": r.PostForm.Get("text")})
			if !sendOK {
				io.WriteString(w, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`)
				return
			}
			io.WriteString(w, `{"ok":true,"result":{"message_id":7,"date":0,"chat":{"id":-1001375189391,"type":"channel"}}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	target, _ := url.Parse(server.URL)
	telegramTransport = rewriteTransport{target: target}
	t.Cleanup(func() { telegramTransport = nil })
}

func TestTelegramPostsToTheChannel(t *testing.T) {
	var sent atomic.Value
	telegramServer(t, true, &sent)
	sender, _ := NewTelegram(NewTelegramOptions().SetToken("123:secret").SetChannel("c1375189391_8694429167782276799").Build())
	if err := sender.SendWithContext(context.Background(), alertMessage()); err != nil {
		t.Fatal(err)
	}
	got := sent.Load().(map[string]string)
	if got["chat_id"] != "-1001375189391" {
		t.Fatalf("chat_id = %q", got["chat_id"])
	}
	if got["text"] != alertMessage().Body+"\r\n"+alertMessage().Media[0].Url {
		t.Fatalf("text = %q", got["text"])
	}
}

func TestTelegramRefusalIsAnErrorWithoutTheToken(t *testing.T) {
	var sent atomic.Value
	telegramServer(t, false, &sent)
	sender, _ := NewTelegram(NewTelegramOptions().SetToken("123:secret").SetChannel("@alerts").Build())
	err := sender.SendWithContext(context.Background(), alertMessage())
	if err == nil || strings.Contains(err.Error(), "123:secret") {
		t.Fatalf("error = %v, want a refusal without the token", err)
	}
	if sender.Send(alertMessage()) {
		t.Fatal("Send reported success for a refused message")
	}
}

func TestSmsSendsTheAlertText(t *testing.T) {
	var body string
	server := statusServer(t, http.StatusCreated, func(r *http.Request) {
		r.ParseForm()
		body = r.PostForm.Get("Body")
	})
	twilioAPIBase = server.URL
	t.Cleanup(func() { twilioAPIBase = "https://api.twilio.com/2010-04-01" })
	sms, _ := NewSms(NewSmsOptions().SetAccountSID("AC1").SetAuthToken("t").SetFrom("+1").SetTo("+2").Build())

	if err := sms.SendWithContext(context.Background(), alertMessage()); err != nil {
		t.Fatal(err)
	}
	want := "Person at the gate\nFront gate camera saw a person at 21:04.\nhttps://hub.example/media/1"
	if body != want {
		t.Fatalf("body = %q, want %q", body, want)
	}
}

func TestSmsRefusalKeepsTheCodeNotTheMessage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"code":21211,"message":"The 'To' number +32470000000 is not a valid phone number."}`)
	}))
	t.Cleanup(server.Close)
	twilioAPIBase = server.URL
	t.Cleanup(func() { twilioAPIBase = "https://api.twilio.com/2010-04-01" })
	sms, _ := NewSms(NewSmsOptions().SetAccountSID("AC1").SetAuthToken("t").SetFrom("+1").SetTo("+32470000000").Build())

	err := sms.SendWithContext(context.Background(), alertMessage())
	wantStatus(t, err, http.StatusBadRequest)
	if !strings.Contains(err.Error(), "21211") || strings.Contains(err.Error(), "+32470000000") {
		t.Fatalf("error = %q", err)
	}
	if sms.Send(alertMessage()) {
		t.Fatal("Send reported success for a refused SMS")
	}
}

func TestSmsTextIsCutToTwiliosLimit(t *testing.T) {
	long := message.Message{Body: strings.Repeat("é", smsMaxLength+50)}
	if got := len([]rune(smsText(long))); got != smsMaxLength {
		t.Fatalf("length = %d", got)
	}
}

func TestPushoverStopsWhenTheContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	sender, _ := NewPushover(NewPushoverOptions().SetApiKey("a").SetSendTo("u").Build())
	if err := sender.SendWithContext(ctx, alertMessage()); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}

func TestRunWithContextTurnsAPanicIntoAnError(t *testing.T) {
	err := runWithContext(context.Background(), func() error { panic("boom") })
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("error = %v", err)
	}
}
