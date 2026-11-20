package routes

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"mayelai/server/internal/auth"
	"mayelai/server/internal/fin"
	"mayelai/server/internal/sms"
	"mayelai/server/internal/testdb"
)

type textLog struct {
	mu   sync.Mutex
	msgs []string
}

func (l *textLog) Send(_ context.Context, to, body string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.msgs = append(l.msgs, to+": "+body)
	return nil
}

func (l *textLog) waitFor(t *testing.T, part string) string {
	t.Helper()
	for i := 0; i < 200; i++ {
		l.mu.Lock()
		for _, m := range l.msgs {
			if strings.Contains(m, part) {
				l.mu.Unlock()
				return m
			}
		}
		l.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no text with %q in %v", part, l.msgs)
	return ""
}

func TestSMSRoutes(t *testing.T) {
	pool, _ := testdb.New(t)
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	finSvc, err := fin.New(pool, fin.NewPlaid("cid", "sec", "sandbox"), base64.StdEncoding.EncodeToString(key))
	if err != nil {
		t.Fatal(err)
	}
	texts := &textLog{}
	smsSvc := sms.New(pool, texts)
	d := Deps{Fin: finSvc, SMS: smsSvc}

	app := fiber.New()
	app.Use(func(c fiber.Ctx) error {
		if u := c.Get("X-Test-User"); u != "" {
			auth.SetUserID(c, u)
		}
		return c.Next()
	})
	api := app.Group("/api", auth.Require())
	registerFin(api, d)
	registerSMS(api, d)

	if st, out := req(t, app, "GET", "/api/sms", "alice", ""); st != 200 || out["available"] != true || out["phone"] != "" {
		t.Fatalf("sms: %d %+v", st, out)
	}
	// Texts can't be switched on before a number is confirmed.
	settings := `{"budget":true,"low_balance":true,"low_cents":50000,"large":true,"large_cents":50000,"bills":true,"sms":true}`
	if st, out := req(t, app, "PUT", "/api/fin/alert-settings", "alice", settings); st != 200 || out["sms"] != false {
		t.Fatalf("sms on without number: %d %+v", st, out)
	}
	if st, out := req(t, app, "POST", "/api/sms/start", "alice", `{"phone":"12","lang":"en"}`); st != 400 || !strings.Contains(out["error"].(string), "country code") {
		t.Fatalf("bad number: %d %+v", st, out)
	}
	if st, out := req(t, app, "POST", "/api/sms/start", "alice", `{"phone":"(555) 123-4567","lang":"en"}`); st != 200 || out["pending"] != "+15551234567" {
		t.Fatalf("start: %d %+v", st, out)
	}
	code := regexp.MustCompile(`code is (\d{6})`).FindStringSubmatch(texts.waitFor(t, "your code is"))[1]
	if st, _ := req(t, app, "POST", "/api/sms/start", "alice", `{"phone":"5551234567","lang":"en"}`); st != 429 {
		t.Fatalf("resend at once: %d", st)
	}
	if st, _ := req(t, app, "POST", "/api/sms/verify", "alice", `{"code":"12345x"}`); st != 400 {
		t.Fatalf("wrong code: %d", st)
	}
	if st, out := req(t, app, "POST", "/api/sms/verify", "alice", `{"code":"`+code+`"}`); st != 200 || out["phone"] != "+15551234567" {
		t.Fatalf("verify: %d %+v", st, out)
	}
	if st, out := req(t, app, "PUT", "/api/fin/alert-settings", "alice", settings); st != 200 || out["sms"] != true {
		t.Fatalf("sms on: %d %+v", st, out)
	}
	if st, out := req(t, app, "GET", "/api/fin/alerts", "alice", ""); st != 200 || out["sms_phone"] != "+15551234567" || out["settings"].(map[string]any)["sms"] != true {
		t.Fatalf("alerts: %d %+v", st, out)
	}

	// A new alert is texted.
	notify := FinNotifier(nil, smsSvc)
	notify("alice", fin.Alert{ID: uuid.New(), Kind: "large_charge", Name: "Best Buy", AmountCents: 85000, Currency: "USD"}, fin.AlertSettings{SMS: true})
	if m := texts.waitFor(t, "Large charge"); !strings.Contains(m, "+15551234567: Mayel'AI: Large charge. ") || !strings.Contains(m, "Best Buy") ||
		!strings.Contains(m, "https://mayelai.com/onsave/alerts") {
		t.Fatalf("alert text: %q", m)
	}

	// Removing the number switches texts off.
	if st, _ := req(t, app, "DELETE", "/api/sms", "alice", ""); st != 200 {
		t.Fatalf("remove: %d", st)
	}
	if st, out := req(t, app, "GET", "/api/fin/alerts", "alice", ""); st != 200 || out["sms_phone"] != "" || out["settings"].(map[string]any)["sms"] != false {
		t.Fatalf("after remove: %d %+v", st, out)
	}
}

// Without Twilio keys texts say they aren't available.
func TestSMSOff(t *testing.T) {
	app := fiber.New()
	app.Use(func(c fiber.Ctx) error {
		auth.SetUserID(c, "alice")
		return c.Next()
	})
	registerSMS(app.Group("/api"), Deps{SMS: sms.New(nil, nil)})
	if st, out := req(t, app, "GET", "/api/sms", "alice", ""); st != 200 || out["available"] != false {
		t.Fatalf("off: %d %+v", st, out)
	}
	if st, _ := req(t, app, "POST", "/api/sms/start", "alice", `{"phone":"5551234567"}`); st != 503 {
		t.Fatalf("start when off: %d", st)
	}
}
