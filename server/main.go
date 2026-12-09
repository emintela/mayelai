package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/compress"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/gofiber/fiber/v3/middleware/static"
	"github.com/joho/godotenv"

	"mayelai/server/internal/auth"
	"mayelai/server/internal/billing"
	"mayelai/server/internal/chat"
	"mayelai/server/internal/config"
	"mayelai/server/internal/db"
	"mayelai/server/internal/fin"
	"mayelai/server/internal/money"
	"mayelai/server/internal/openai"
	"mayelai/server/internal/push"
	"mayelai/server/internal/routes"
	"mayelai/server/internal/sms"
	"mayelai/server/internal/world"
)

func main() {
	// Load server/.env if present; real environment variables take precedence.
	_ = godotenv.Load()
	cfg := config.Load()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.ClerkSecretKey == "" {
		log.Fatal("CLERK_SECRET_KEY is not set")
	}
	clerk.SetKey(cfg.ClerkSecretKey)

	startCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	store, err := db.Open(startCtx, cfg.DatabaseURL)
	cancel()
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer store.Close()

	svc := chat.New(cfg, store, openai.New(cfg.OpenAIKey))
	go pruneCache(ctx, store, cfg.CacheTTL)

	app := fiber.New(fiber.Config{
		// Room for attachments: up to MAX_ATTACHMENTS files of MAX_ATTACHMENT_MB, base64-encoded (+33%).
		// Only the chat may send that much (see smallBodies).
		BodyLimit: cfg.MaxAttachments*cfg.MaxAttachmentBytes*4/3 + 256*1024,
		// Fly's proxy puts the visitor's address in Fly-Client-IP; trust it only
		// from the private network, so per-visitor rate limits see real visitors.
		TrustProxy:         true,
		ProxyHeader:        "Fly-Client-IP",
		TrustProxyConfig:   fiber.TrustProxyConfig{Private: true, Loopback: true},
		EnableIPValidation: true,
		// Slow or stuck clients can't hold connections open forever. Writes
		// allow for slow AI answers.
		ReadTimeout:  60 * time.Second,
		WriteTimeout: 180 * time.Second,
		IdleTimeout:  120 * time.Second,
	})
	app.Use(recover.New())
	app.Use(securityHeaders())
	app.Use(canonicalHost(cfg.CanonicalHost, cfg.RedirectHosts))
	app.Use(compress.New()) // gzip/brotli: smaller responses on slow mobile networks
	app.Use(cors.New(cors.Config{AllowOrigins: corsOrigins(cfg)}))
	app.Use(smallBodies(1<<20, "/api/chat"))

	app.Get("/healthz", func(c fiber.Ctx) error {
		if err := store.Ping(c.Context()); err != nil {
			return c.Status(fiber.StatusServiceUnavailable).SendString("db unavailable")
		}
		return c.SendString("ok")
	})

	app.Use("/api", auth.Clerk(cfg.AuthorizedOrigins))
	bill := billing.New(cfg, store)
	if bill == nil {
		log.Println("billing: Stripe not configured (set STRIPE_SECRET_KEY, STRIPE_WEBHOOK_SECRET, STRIPE_PRO_PRICE_ID)")
	}
	var moneyAI money.AI
	if cfg.OpenAIKey != "" {
		moneyAI = &money.OpenAI{Client: openai.New(cfg.OpenAIKey), Model: cfg.ChatModel, ReasoningEffort: cfg.ReasoningEffort}
	}
	// AI Fin: on when Plaid keys and the token key are set.
	var finSvc *fin.Service
	if cfg.PlaidClientID != "" && cfg.PlaidSecret != "" {
		var err error
		finSvc, err = fin.New(store.Pool(), fin.NewPlaid(cfg.PlaidClientID, cfg.PlaidSecret, cfg.PlaidEnv), cfg.FinTokenKey)
		if err != nil {
			log.Printf("[FIN] bank connections off: %v", err)
			finSvc = nil
		}
		finSvc.WithLiabilities(cfg.PlaidLiabilities)
	}

	pushSvc := push.New(store.Pool(), push.Config{
		VAPIDPublicKey: cfg.VAPIDPublicKey, VAPIDPrivateKey: cfg.VAPIDPrivateKey, Subject: pushSubject(cfg),
		FCMServiceAccount: cfg.FCMServiceAccount,
		APNsKey:           cfg.APNsKey, APNsKeyID: cfg.APNsKeyID, APNsTeamID: cfg.APNsTeamID, APNsTopic: cfg.APNsTopic,
	})

	// Text alerts: on when Twilio keys are set.
	var texter sms.Sender
	if tw := sms.NewTwilio(cfg.TwilioSID, cfg.TwilioToken, cfg.TwilioFrom, cfg.TwilioService); tw != nil {
		texter = tw
	} else {
		log.Println("[SMS] text alerts off (set TWILIO_ACCOUNT_SID, TWILIO_AUTH_TOKEN and TWILIO_FROM or TWILIO_MESSAGING_SERVICE_SID)")
	}
	smsSvc := sms.New(store.Pool(), texter)

	// New money alerts go out as push alerts (and texts); banks sync in the background.
	finSvc.WithNotifier(routes.FinNotifier(pushSvc, smsSvc))
	routes.StartFinSync(ctx, finSvc, store.TryLease, 30*time.Minute, 4*time.Hour)

	// "My Finances" chats see the person's banks, budgets and onSave.
	moneyStore := money.NewStore(store.Pool())
	svc.WithFinance(routes.FinanceContext(finSvc, moneyStore))

	// Likelemba: remind members the day before and the day a round is due.
	routes.StartRoundReminders(ctx, moneyStore, pushSvc, store.TryLease)

	routes.Register(app, routes.Deps{
		Fin:  finSvc,
		Chat: svc, Store: store, Billing: bill, Config: cfg, PerMinute: cfg.PerMinuteLimit,
		Money: moneyStore, MoneyAI: moneyAI,
		Push: pushSvc, SMS: smsSvc,
		World: world.New(),
	})

	if cfg.StaticDir != "" {
		serveFrontend(app, cfg.StaticDir)
	}

	go func() {
		<-ctx.Done()
		log.Println("shutting down…")
		_ = app.ShutdownWithTimeout(20 * time.Second)
	}()

	log.Printf("Mayel AI server listening on http://localhost:%s (model %s)", cfg.Port, cfg.ChatModel)
	if err := app.Listen(":"+cfg.Port, fiber.ListenConfig{DisableStartupMessage: true}); err != nil {
		log.Printf("server: %v", err)
	}
	svc.Wait() // let background summaries finish
}

// serveFrontend serves the built React app from dir, falling back to
// index.html for client-side routes like /chat/123.
func serveFrontend(app *fiber.App, dir string) {
	index := filepath.Join(dir, "index.html")
	if _, err := os.Stat(index); err != nil {
		log.Printf("STATIC_DIR %q has no index.html; not serving the frontend", dir)
		return
	}
	sendIndex := func(c fiber.Ctx) error {
		// A missing build file is a real 404 (an old app asking for a file
		// from a previous release), not the app's page.
		if strings.HasPrefix(c.Path(), "/assets/") {
			return c.SendStatus(fiber.StatusNotFound)
		}
		c.Set(fiber.HeaderCacheControl, "no-cache")
		return c.Status(fiber.StatusOK).SendFile(index)
	}
	app.Get("/*", static.New(dir, static.Config{
		Compress:        true,
		NotFoundHandler: sendIndex,
		ModifyResponse: func(c fiber.Ctx) error {
			// Vite puts content-hashed files in /assets, so they can be cached forever.
			if strings.HasPrefix(c.Path(), "/assets/") {
				c.Set(fiber.HeaderCacheControl, "public, max-age=31536000, immutable")
			} else {
				c.Set(fiber.HeaderCacheControl, "no-cache")
			}
			return nil
		},
	}))
}

func pruneCache(ctx context.Context, store *db.Store, ttl time.Duration) {
	t := time.NewTicker(6 * time.Hour)
	defer t.Stop()
	for {
		if ok, err := store.TryLease(ctx, "prune-cache", 5*time.Hour); err == nil && ok {
			if err := store.PruneCache(ctx, ttl); err != nil && ctx.Err() == nil {
				log.Printf("prune cache: %v", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// canonicalHost permanently redirects alias hosts (www, other TLDs) to the
// main domain, keeping the path and query. Other hosts (fly.dev, localhost,
// health checks) are served normally.
func canonicalHost(canonical string, aliases []string) fiber.Handler {
	alias := map[string]bool{}
	for _, h := range aliases {
		alias[strings.ToLower(h)] = true
	}
	return func(c fiber.Ctx) error {
		if canonical == "" || !alias[strings.ToLower(c.Hostname())] {
			return c.Next()
		}
		status := fiber.StatusMovedPermanently
		if c.Method() != fiber.MethodGet && c.Method() != fiber.MethodHead {
			status = fiber.StatusPermanentRedirect // keep the method and body
		}
		return c.Redirect().Status(status).To("https://" + canonical + c.OriginalURL())
	}
}

// pushSubject identifies us to the push services: VAPID_SUBJECT, else the app's https URL.
func pushSubject(cfg config.Config) string {
	if cfg.VAPIDSubject != "" {
		return cfg.VAPIDSubject
	}
	return cfg.AppURL
}
