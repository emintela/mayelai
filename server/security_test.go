package main

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"

	"mayelai/server/internal/config"
)

func TestSecurityMiddleware(t *testing.T) {
	cfg := config.Config{AuthorizedOrigins: []string{"https://mayelai.com"}, AppURL: "https://mayelai.com"}
	app := fiber.New(fiber.Config{TrustProxy: true, ProxyHeader: "Fly-Client-IP", TrustProxyConfig: fiber.TrustProxyConfig{Private: true, Loopback: true}, EnableIPValidation: true})
	app.Use(securityHeaders())
	app.Use(cors.New(cors.Config{AllowOrigins: corsOrigins(cfg)}))
	app.Use(smallBodies(1024, "/api/chat"))
	app.Post("/api/chat", func(c fiber.Ctx) error { return c.SendString("chat") })
	app.Post("/api/x", func(c fiber.Ctx) error { return c.SendString("x") })
	app.Get("/ip", func(c fiber.Ctx) error { return c.SendString(c.IP()) })

	do := func(method, path, body string, hdr map[string]string) (int, string, map[string]string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		resp, err := app.Test(r)
		if err != nil {
			t.Fatal(err)
		}
		b := new(strings.Builder)
		buf := make([]byte, 512)
		n, _ := resp.Body.Read(buf)
		b.Write(buf[:n])
		h := map[string]string{}
		for k := range resp.Header {
			h[k] = resp.Header.Get(k)
		}
		return resp.StatusCode, b.String(), h
	}

	big := strings.Repeat("a", 2048)
	if st, _, _ := do("POST", "/api/x", big, nil); st != 413 {
		t.Fatalf("big body on a normal route: %d", st)
	}
	if st, _, _ := do("POST", "/api/chat", big, nil); st != 200 {
		t.Fatalf("big body on chat: %d", st)
	}
	_, _, h := do("GET", "/ip", "", map[string]string{"Origin": "https://mayelai.com"})
	if h["Strict-Transport-Security"] == "" || h["X-Frame-Options"] != "DENY" || h["X-Content-Type-Options"] != "nosniff" {
		t.Fatalf("headers: %v", h)
	}
	if h["Access-Control-Allow-Origin"] != "https://mayelai.com" {
		t.Fatalf("own origin not allowed: %v", h)
	}
	if _, _, h := do("GET", "/ip", "", map[string]string{"Origin": "https://evil.example"}); h["Access-Control-Allow-Origin"] != "" {
		t.Fatalf("other origin allowed: %v", h)
	}
	// Fly-Client-IP is only trusted from Fly's private network; the test
	// client's address isn't, so a spoofed header is ignored.
	if _, ip, _ := do("GET", "/ip", "", map[string]string{"Fly-Client-IP": "203.0.113.7"}); ip == "203.0.113.7" {
		t.Fatalf("spoofed client ip trusted: %q", ip)
	}
}

func TestCORSOrigins(t *testing.T) {
	got := corsOrigins(config.Config{AuthorizedOrigins: []string{"https://mayelai.com/", "*"}, AppURL: "https://mayelai.com"})
	if strings.Join(got, ",") != "https://mayelai.com,capacitor://localhost" {
		t.Fatalf("prod: %v", got)
	}
	got = corsOrigins(config.Config{AppURL: "http://localhost:5173"})
	if strings.Join(got, ",") != "http://localhost:5173,capacitor://localhost" {
		t.Fatalf("dev: %v", got)
	}
}
