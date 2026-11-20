// Package sms texts money alerts with Twilio, to a phone number the person
// confirmed with a code.
package sms

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	// ErrOptedOut: the person replied STOP; Twilio won't deliver until they reply START.
	ErrOptedOut = errors.New("sms: number opted out")
	// ErrBadNumber: Twilio can't text this number (invalid, landline, unsupported country).
	ErrBadNumber = errors.New("sms: can't text this number")
)

// Sender sends one text message.
type Sender interface {
	Send(ctx context.Context, to, body string) error
}

// Twilio sends texts through Twilio's Messages API, from a number or a
// Messaging Service.
type Twilio struct {
	sid, token, from, service string
	base                      string
	hc                        *http.Client
}

// NewTwilio returns nil unless the account, token and a sender (number or
// Messaging Service SID) are all set.
func NewTwilio(sid, token, from, service string) *Twilio {
	if sid == "" || token == "" || (from == "" && service == "") {
		return nil
	}
	return &Twilio{sid: sid, token: token, from: from, service: service, base: "https://api.twilio.com", hc: &http.Client{Timeout: 15 * time.Second}}
}

// WithBase points the client at a test server.
func (t *Twilio) WithBase(base string) *Twilio {
	t.base = base
	return t
}

// TwilioError is an error Twilio returned.
type TwilioError struct {
	Status  int
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *TwilioError) Error() string {
	return fmt.Sprintf("twilio %d (code %d): %s", e.Status, e.Code, e.Message)
}

func (t *Twilio) Send(ctx context.Context, to, body string) error {
	form := url.Values{"To": {to}, "Body": {body}}
	if t.service != "" {
		form.Set("MessagingServiceSid", t.service)
	} else {
		form.Set("From", t.from)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.base+"/2010-04-01/Accounts/"+url.PathEscape(t.sid)+"/Messages.json", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.SetBasicAuth(t.sid, t.token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := t.hc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if res.StatusCode < 300 {
		return nil
	}
	e := &TwilioError{Status: res.StatusCode}
	_ = json.Unmarshal(data, e)
	switch e.Code {
	case 21610: // replied STOP
		return fmt.Errorf("%w: %v", ErrOptedOut, e)
	case 21211, 21214, 21217, 21408, 21612, 21614: // invalid, unreachable, country not enabled, landline
		return fmt.Errorf("%w: %v", ErrBadNumber, e)
	}
	return e
}
