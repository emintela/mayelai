package routes

import (
	"context"
	"testing"

	"github.com/gofiber/fiber/v3"

	"mayelai/server/internal/auth"
	"mayelai/server/internal/db"
	"mayelai/server/internal/testdb"
)

func TestRemitList(t *testing.T) {
	if l := remitList(""); l[0].ID != "remitly" || l[0].Referral || len(l) != len(remitProviders) {
		t.Fatalf("default: %+v", l[0])
	}
	l := remitList(`{"remitly":"https://remitly.example/ref?x=1","wise":"http://insecure.example","nope":"https://x.example"}`)
	if l[0].URL != "https://remitly.example/ref?x=1" || !l[0].Referral {
		t.Fatalf("referral link not applied: %+v", l[0])
	}
	if l[1].Referral || l[1].URL != "https://wise.com" {
		t.Fatalf("http link accepted: %+v", l[1])
	}
	if remitList("not json")[0].Referral {
		t.Fatal("bad setting applied")
	}
	if remitProviders[0].Referral {
		t.Fatal("defaults changed in place")
	}
}

func TestRemitClick(t *testing.T) {
	_, url := testdb.New(t)
	ctx := context.Background()
	store, err := db.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	app := fiber.New()
	app.Use(func(c fiber.Ctx) error {
		if u := c.Get("X-Test-User"); u != "" {
			auth.SetUserID(c, u)
		}
		return c.Next()
	})
	registerRemit(app.Group("/api", auth.Require()), Deps{Store: store})

	if st, out := req(t, app, "GET", "/api/remit/providers", "alice", ""); st != 200 || len(out["providers"].([]any)) != len(remitProviders) {
		t.Fatalf("providers: %d %+v", st, out)
	}
	if st, _ := req(t, app, "POST", "/api/remit/click", "alice", `{"provider":"remitly","country":"cod"}`); st != 200 {
		t.Fatalf("click: %d", st)
	}
	if st, _ := req(t, app, "POST", "/api/remit/click", "alice", `{"provider":"evil","country":"COD"}`); st != 400 {
		t.Fatalf("unknown provider: %d", st)
	}
	if st, _ := req(t, app, "POST", "/api/remit/click", "", `{"provider":"wise"}`); st != 401 {
		t.Fatalf("signed out: %d", st)
	}
	var n int
	var country string
	if err := store.Pool().QueryRow(ctx, `SELECT count(*), max(country) FROM remit_clicks WHERE user_id = 'alice'`).Scan(&n, &country); err != nil || n != 1 || country != "COD" {
		t.Fatalf("clicks: %d %q %v", n, country, err)
	}
}
