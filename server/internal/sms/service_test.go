package sms

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"mayelai/server/internal/testdb"
)

type fakeSender struct {
	mu   sync.Mutex
	sent []string // "to: body"
	err  error
}

func (f *fakeSender) Send(_ context.Context, to, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, to+": "+body)
	return nil
}

func (f *fakeSender) last() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.sent) == 0 {
		return ""
	}
	return f.sent[len(f.sent)-1]
}

var codeRe = regexp.MustCompile(`\b(\d{6})\b`)

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"(555) 123-4567": "+15551234567", "1 555 123 4567": "+15551234567", "+243 81 234 5678": "+243812345678",
		"0033 6 12 34 56 78": "+33612345678", "+1.555.123.4567": "+15551234567",
	} {
		if got, ok := Normalize(in); !ok || got != want {
			t.Fatalf("%q: %q %v", in, got, ok)
		}
	}
	for _, bad := range []string{"", "12345", "call me", "555-1234", "+0123456789", "55+51234567", "+1234567890123456"} {
		if got, ok := Normalize(bad); ok {
			t.Fatalf("%q accepted as %q", bad, got)
		}
	}
}

func TestVerifyAndText(t *testing.T) {
	pool, _ := testdb.New(t)
	ctx := context.Background()
	f := &fakeSender{}
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	s := New(pool, f).WithClock(func() time.Time { return now })

	// No number yet: texts do nothing.
	if err := s.Text(ctx, "alice", func(string) string { return "hi" }); err != nil || len(f.sent) != 0 {
		t.Fatalf("text without number: %v %v", err, f.sent)
	}
	if _, err := s.Start(ctx, "alice", "call me", "en"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad number: %v", err)
	}
	phone, err := s.Start(ctx, "alice", "(555) 123-4567", "fr")
	if err != nil || phone != "+15551234567" {
		t.Fatalf("start: %q %v", phone, err)
	}
	msg := f.last()
	if !strings.HasPrefix(msg, "+15551234567: Mayel'AI : votre code") {
		t.Fatalf("code text: %q", msg)
	}
	code := codeRe.FindString(msg)

	// Asking again right away is refused; the code is kept.
	if _, err := s.Start(ctx, "alice", "5551234567", "fr"); !errors.Is(err, ErrWait) {
		t.Fatalf("resend: %v", err)
	}
	if p, _ := s.Phone(ctx, "alice"); p.Phone != "" || p.Pending != "+15551234567" {
		t.Fatalf("pending: %+v", p)
	}
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	if _, err := s.Verify(ctx, "alice", wrong); !errors.Is(err, ErrBadCode) {
		t.Fatalf("wrong code: %v", err)
	}
	if _, err := s.Verify(ctx, "bob", code); !errors.Is(err, ErrNoCode) {
		t.Fatalf("someone else's code: %v", err)
	}
	if got, err := s.Verify(ctx, "alice", " "+code+" "); err != nil || got != "+15551234567" {
		t.Fatalf("verify: %q %v", got, err)
	}
	if _, err := s.Verify(ctx, "alice", code); !errors.Is(err, ErrNoCode) {
		t.Fatalf("code used twice: %v", err)
	}
	if ok, _ := s.HasPhone(ctx, "alice"); !ok {
		t.Fatal("no phone after verify")
	}

	// Alerts are texted in French, at most TextsPerDay a day.
	for i := 0; i < TextsPerDay+3; i++ {
		if err := s.Text(ctx, "alice", func(lang string) string { return "alerte " + lang }); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(f.sent); n != 1+TextsPerDay || f.last() != "+15551234567: alerte fr" {
		t.Fatalf("texts: %d %q", n, f.last())
	}
	now = now.Add(24 * time.Hour)
	_ = s.Text(ctx, "alice", func(string) string { return "next day" })
	if f.last() != "+15551234567: next day" {
		t.Fatalf("next day: %q", f.last())
	}

	// Changing number: the old one keeps working until the new code is confirmed.
	now = now.Add(2 * time.Minute)
	if _, err := s.Start(ctx, "alice", "+243 81 234 5678", "fr"); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.Phone(ctx, "alice"); p.Phone != "+15551234567" || p.Pending != "+243812345678" {
		t.Fatalf("changing: %+v", p)
	}
	// Five wrong tries use up the code.
	for i := 0; i < triesPerCode; i++ {
		_, _ = s.Verify(ctx, "alice", "999999x")
	}
	if _, err := s.Verify(ctx, "alice", codeRe.FindString(f.last())); !errors.Is(err, ErrNoCode) {
		t.Fatalf("code after 5 tries: %v", err)
	}
	// Expired codes don't work.
	now = now.Add(2 * time.Minute)
	if _, err := s.Start(ctx, "alice", "+243 81 234 5678", "fr"); err != nil {
		t.Fatal(err)
	}
	c2 := codeRe.FindString(f.last())
	now = now.Add(11 * time.Minute)
	if _, err := s.Verify(ctx, "alice", c2); !errors.Is(err, ErrNoCode) {
		t.Fatalf("expired code: %v", err)
	}
	// Five codes a day at most (two used above, plus the first, on another day).
	for i := 0; i < 3; i++ {
		now = now.Add(2 * time.Minute)
		if _, err := s.Start(ctx, "alice", "+243 81 234 5678", "fr"); err != nil {
			t.Fatalf("code %d: %v", i, err)
		}
	}
	now = now.Add(2 * time.Minute)
	if _, err := s.Start(ctx, "alice", "+243 81 234 5678", "fr"); !errors.Is(err, ErrTooMany) {
		t.Fatalf("6th code today: %v", err)
	}

	// A STOP reply makes Twilio refuse: the number is forgotten.
	f.err = ErrOptedOut
	if err := s.Text(ctx, "alice", func(string) string { return "x" }); !errors.Is(err, ErrOptedOut) {
		t.Fatalf("opted out: %v", err)
	}
	if ok, _ := s.HasPhone(ctx, "alice"); ok {
		t.Fatal("opted-out number kept")
	}

	// A code that can't be sent doesn't leave a pending number.
	f.err = ErrBadNumber
	if _, err := s.Start(ctx, "bob", "+15550000000", "en"); !errors.Is(err, ErrBadNumber) {
		t.Fatalf("bad number send: %v", err)
	}
	if p, _ := s.Phone(ctx, "bob"); p.Pending != "" {
		t.Fatalf("pending after failed send: %+v", p)
	}
}

func TestTwilio(t *testing.T) {
	var got struct {
		path, user, pass, to, from, service, body string
	}
	status, reply := 201, `{"sid":"SM1"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		got.path = r.URL.Path
		got.user, got.pass, _ = r.BasicAuth()
		got.to, got.from, got.service, got.body = r.Form.Get("To"), r.Form.Get("From"), r.Form.Get("MessagingServiceSid"), r.Form.Get("Body")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	defer srv.Close()

	if NewTwilio("AC1", "tok", "", "") != nil {
		t.Fatal("twilio without a sender")
	}
	tw := NewTwilio("AC1", "tok", "+15550001111", "").WithBase(srv.URL)
	if err := tw.Send(context.Background(), "+15551234567", "hello & bye"); err != nil {
		t.Fatal(err)
	}
	if got.path != "/2010-04-01/Accounts/AC1/Messages.json" || got.user != "AC1" || got.pass != "tok" || got.to != "+15551234567" ||
		got.from != "+15550001111" || got.service != "" || got.body != "hello & bye" {
		t.Fatalf("request: %+v", got)
	}
	tw = NewTwilio("AC1", "tok", "+15550001111", "MG9").WithBase(srv.URL)
	_ = tw.Send(context.Background(), "+15551234567", "x")
	if got.service != "MG9" || got.from != "" {
		t.Fatalf("messaging service: %+v", got)
	}
	status, reply = 400, `{"code":21610,"message":"Attempt to send to unsubscribed recipient"}`
	if err := tw.Send(context.Background(), "+15551234567", "x"); !errors.Is(err, ErrOptedOut) {
		t.Fatalf("21610: %v", err)
	}
	status, reply = 400, `{"code":21211,"message":"Invalid 'To' Phone Number"}`
	if err := tw.Send(context.Background(), "+15551234567", "x"); !errors.Is(err, ErrBadNumber) {
		t.Fatalf("21211: %v", err)
	}
	status, reply = 401, `{"code":20003,"message":"Authenticate"}`
	var te *TwilioError
	if err := tw.Send(context.Background(), "+15551234567", "x"); !errors.As(err, &te) || te.Code != 20003 {
		t.Fatalf("auth error: %v", err)
	}
}
