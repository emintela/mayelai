package main

import (
	"strings"

	"github.com/gofiber/fiber/v3"

	"mayelai/server/internal/config"
)

// securityHeaders asks browsers to use HTTPS only, not guess content types,
// not frame the app on other sites, and to limit what the page can use.
func securityHeaders() fiber.Handler {
	return func(c fiber.Ctx) error {
		h := &c.Response().Header
		h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), geolocation=(), payment=(), usb=(), microphone=(self)")
		h.Set("Content-Security-Policy", "frame-ancestors 'none'; base-uri 'self'; object-src 'none'")
		h.Set("Cross-Origin-Opener-Policy", "same-origin-allow-popups")
		return c.Next()
	}
}

// smallBodies rejects large request bodies everywhere except the chat
// (which carries attachments), so a public link can't be sent megabytes.
func smallBodies(limit int, bigPrefixes ...string) fiber.Handler {
	return func(c fiber.Ctx) error {
		if c.Request().Header.ContentLength() > limit {
			for _, p := range bigPrefixes {
				if strings.HasPrefix(c.Path(), p) {
					return c.Next()
				}
			}
			return c.Status(fiber.StatusRequestEntityTooLarge).JSON(fiber.Map{"error": "Request too large."})
		}
		return c.Next()
	}
}

// corsOrigins: the sites allowed to call the API from a browser. In
// production that's the app's own origins (the Clerk authorized parties);
// locally, the dev server.
func corsOrigins(cfg config.Config) []string {
	seen := map[string]bool{}
	var out []string
	add := func(o string) {
		o = strings.TrimRight(strings.TrimSpace(o), "/")
		if o != "" && o != "*" && !seen[o] {
			seen[o] = true
			out = append(out, o)
		}
	}
	for _, o := range cfg.AuthorizedOrigins {
		add(o)
	}
	add(cfg.AppURL)
	if len(cfg.AuthorizedOrigins) == 0 {
		add("http://localhost:5173")
	}
	add("capacitor://localhost") // the phone app's own pages
	return out
}
