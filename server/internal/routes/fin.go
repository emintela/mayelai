package routes

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
	"github.com/google/uuid"

	"mayelai/server/internal/auth"
	"mayelai/server/internal/fin"
)

// AI Fin: bank accounts through Plaid.
//
//	GET    /api/fin?today=               {enabled, overview}
//	POST   /api/fin/link-token           {item_id?, lang} → {link_token}
//	POST   /api/fin/connect              {public_token, institution: {id, name}, today} → overview
//	POST   /api/fin/refresh              {today} → overview
//	GET    /api/fin/transactions?account=&category=&q=&limit=&offset=
//	DELETE /api/fin/banks/:id
//	GET    /api/fin/budgets?month=YYYY-MM&today=    PUT /api/fin/budgets {category, amount_cents}
//	DELETE /api/fin/budgets/:category               POST /api/fin/budgets/suggest {cut: 0|10|20, today}
//	POST   /api/fin/budgets/plan {budgets: [{category, amount_cents}]}
//	GET    /api/fin/tips?today=
//	GET    /api/fin/debts?extra=&today=    POST /api/fin/debts/enable    PUT /api/fin/debts/:account {apr, min_cents}
//	GET    /api/fin/sent-home?today=     money sent through remittance services
//	GET    /api/fin/subscriptions?today= payments that come back every month
//	GET    /api/fin/periods?today=       spending this month, quarter and year
//	GET    /api/fin/income?today=        income by payer and the extra-income goal
//	PUT    /api/fin/income/goal          {goal_cents}
//	GET    /api/fin/credit               credit builder: steps done, scores, cards
//	PUT    /api/fin/credit/steps/:step   {done}
//	POST   /api/fin/credit/scores?today= {score, on}
//	DELETE /api/fin/credit/scores/:id
//	GET    /api/fin/scam-check?today=    payments in the ways scammers ask to be paid
func registerFin(api fiber.Router, d Deps) {
	f := api.Group("/fin")
	// Using AI Fin keeps the person's banks connected (see StartFinSync).
	f.Use(func(c fiber.Ctx) error {
		err := c.Next()
		if d.Fin.Enabled() && c.Response().StatusCode() < 400 {
			d.Fin.Seen(c.Context(), auth.UserID(c))
		}
		return err
	})
	f.Get("/", func(c fiber.Ctx) error {
		if !d.Fin.Enabled() {
			return c.JSON(fiber.Map{"enabled": false})
		}
		o, err := d.Fin.Overview(c.Context(), auth.UserID(c), clientToday(c.Query("today")))
		if err != nil {
			return finError(c, err)
		}
		return c.JSON(fiber.Map{"enabled": true, "overview": o})
	})

	// Every call below reaches Plaid: a few per minute per person is plenty.
	plaidLimit := limiter.New(limiter.Config{
		Max:          12,
		Expiration:   time.Minute,
		KeyGenerator: func(c fiber.Ctx) string { return "fin:" + auth.UserID(c) },
		LimitReached: func(c fiber.Ctx) error {
			return jsonError(c, fiber.StatusTooManyRequests, "Too many tries. Please wait a minute.")
		},
	})
	on := func(c fiber.Ctx) error {
		if !d.Fin.Enabled() {
			return jsonError(c, fiber.StatusServiceUnavailable, "Bank connections aren't available yet.")
		}
		return c.Next()
	}

	f.Post("/link-token", on, plaidLimit, func(c fiber.Ctx) error {
		var body struct {
			ItemID      string `json:"item_id"`
			Lang        string `json:"lang"`
			Liabilities bool   `json:"liabilities"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return finError(c, fin.ErrInvalid)
		}
		if body.Liabilities { // allow card and loan details for a bank already connected
			tok, err := d.Fin.ConsentToken(c.Context(), auth.UserID(c), body.Lang, body.ItemID)
			if err != nil {
				return finError(c, err)
			}
			return c.JSON(fiber.Map{"link_token": tok})
		}
		if body.ItemID == "" {
			if err := canConnect(c, d); err != nil {
				return finError(c, err)
			}
		}
		tok, err := d.Fin.LinkToken(c.Context(), auth.UserID(c), body.Lang, body.ItemID)
		if err != nil {
			return finError(c, err)
		}
		return c.JSON(fiber.Map{"link_token": tok})
	})
	f.Post("/connect", on, plaidLimit, func(c fiber.Ctx) error {
		var body struct {
			PublicToken string `json:"public_token"`
			Institution struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"institution"`
			Today string `json:"today"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return finError(c, fin.ErrInvalid)
		}
		user := auth.UserID(c)
		if err := canConnect(c, d); err != nil {
			return finError(c, err)
		}
		if err := d.Fin.Connect(c.Context(), user, body.PublicToken, body.Institution.ID, body.Institution.Name); err != nil {
			return finError(c, err)
		}
		o, err := d.Fin.Overview(c.Context(), user, clientToday(body.Today))
		if err != nil {
			return finError(c, err)
		}
		return c.Status(fiber.StatusCreated).JSON(o)
	})
	f.Post("/refresh", on, plaidLimit, func(c fiber.Ctx) error {
		var body struct {
			Today string `json:"today"`
		}
		_ = decodeStrict(c, &body)
		user := auth.UserID(c)
		if err := d.Fin.Refresh(c.Context(), user, time.Minute); err != nil {
			return finError(c, err)
		}
		o, err := d.Fin.Overview(c.Context(), user, clientToday(body.Today))
		if err != nil {
			return finError(c, err)
		}
		return c.JSON(o)
	})
	f.Get("/transactions", on, func(c fiber.Ctx) error {
		txns, err := d.Fin.Transactions(c.Context(), auth.UserID(c), fin.TxnQuery{
			AccountID: c.Query("account"),
			Category:  strings.ToUpper(c.Query("category")),
			Search:    c.Query("q"),
			Limit:     fiber.Query[int](c, "limit", 50),
			Offset:    fiber.Query[int](c, "offset", 0),
		})
		if err != nil {
			return finError(c, err)
		}
		return c.JSON(fiber.Map{"transactions": txns})
	})
	// Budgets and tips (no Plaid call).
	f.Get("/budgets", on, func(c fiber.Ctx) error {
		today := clientToday(c.Query("today"))
		v, err := d.Fin.Budgets(c.Context(), auth.UserID(c), fin.ParseMonth(c.Query("month"), today), today)
		if err != nil {
			return finError(c, err)
		}
		return c.JSON(v)
	})
	f.Put("/budgets", on, func(c fiber.Ctx) error {
		var body struct {
			Category    string `json:"category"`
			AmountCents int64  `json:"amount_cents"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return finError(c, fin.ErrInvalid)
		}
		if err := d.Fin.SetBudget(c.Context(), auth.UserID(c), body.Category, body.AmountCents); err != nil {
			return finError(c, err)
		}
		return c.JSON(fiber.Map{"ok": true})
	})
	f.Delete("/budgets/:category", on, func(c fiber.Ctx) error {
		if err := d.Fin.DeleteBudget(c.Context(), auth.UserID(c), c.Params("category")); err != nil {
			return finError(c, err)
		}
		return c.JSON(fiber.Map{"ok": true})
	})
	f.Post("/budgets/suggest", on, func(c fiber.Ctx) error {
		var body struct {
			Cut   int    `json:"cut"`
			Today string `json:"today"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return finError(c, fin.ErrInvalid)
		}
		n, err := d.Fin.ApplySuggestions(c.Context(), auth.UserID(c), clientToday(body.Today), body.Cut)
		if err != nil {
			return finError(c, err)
		}
		return c.JSON(fiber.Map{"created": n})
	})
	// A budget plan Mayele proposed in a "My Finances" chat, created in one tap.
	f.Post("/budgets/plan", on, func(c fiber.Ctx) error {
		var body struct {
			Budgets []fin.PlanBudget `json:"budgets"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return finError(c, fin.ErrInvalid)
		}
		n, err := d.Fin.ApplyPlan(c.Context(), auth.UserID(c), body.Budgets)
		if err != nil {
			return finError(c, err)
		}
		return c.JSON(fiber.Map{"saved": n})
	})
	registerFinAlerts(f, d, on)
	// Debt planner.
	f.Get("/debts", on, func(c fiber.Ctx) error {
		v, err := d.Fin.Debts(c.Context(), auth.UserID(c), int64(fiber.Query[int](c, "extra", 0)), clientToday(c.Query("today")))
		if err != nil {
			return finError(c, err)
		}
		return c.JSON(v)
	})
	f.Post("/debts/enable", on, plaidLimit, func(c fiber.Ctx) error {
		if err := d.Fin.EnableDebts(c.Context(), auth.UserID(c)); err != nil {
			return finError(c, err)
		}
		return c.JSON(fiber.Map{"ok": true})
	})
	f.Put("/debts/:account", on, func(c fiber.Ctx) error {
		id, err := uuid.Parse(c.Params("account"))
		if err != nil {
			return finError(c, fin.ErrNotFound)
		}
		var body struct {
			APR      *float64 `json:"apr"`
			MinCents *int64   `json:"min_cents"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return finError(c, fin.ErrInvalid)
		}
		if err := d.Fin.SetDebtDetails(c.Context(), auth.UserID(c), id, body.APR, body.MinCents); err != nil {
			return finError(c, err)
		}
		return c.JSON(fiber.Map{"ok": true})
	})
	f.Get("/sent-home", on, func(c fiber.Ctx) error {
		v, err := d.Fin.SentHome(c.Context(), auth.UserID(c), clientToday(c.Query("today")))
		if err != nil {
			return finError(c, err)
		}
		return c.JSON(v)
	})
	f.Get("/subscriptions", on, func(c fiber.Ctx) error {
		v, err := d.Fin.Subscriptions(c.Context(), auth.UserID(c), clientToday(c.Query("today")))
		if err != nil {
			return finError(c, err)
		}
		return c.JSON(v)
	})
	f.Get("/credit", on, func(c fiber.Ctx) error {
		v, err := d.Fin.Credit(c.Context(), auth.UserID(c))
		if err != nil {
			return finError(c, err)
		}
		return c.JSON(v)
	})
	f.Put("/credit/steps/:step", on, func(c fiber.Ctx) error {
		var body struct {
			Done bool `json:"done"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return finError(c, fin.ErrInvalid)
		}
		if err := d.Fin.SetCreditStep(c.Context(), auth.UserID(c), c.Params("step"), body.Done); err != nil {
			return finError(c, err)
		}
		return c.JSON(fiber.Map{"ok": true})
	})
	f.Post("/credit/scores", on, func(c fiber.Ctx) error {
		var body struct {
			Score int    `json:"score"`
			On    string `json:"on"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return finError(c, fin.ErrInvalid)
		}
		v, err := d.Fin.AddCreditScore(c.Context(), auth.UserID(c), body.Score, body.On, clientToday(c.Query("today")))
		if err != nil {
			return finError(c, err)
		}
		return c.JSON(v)
	})
	f.Delete("/credit/scores/:id", on, func(c fiber.Ctx) error {
		id, err := uuid.Parse(c.Params("id"))
		if err != nil {
			return finError(c, fin.ErrInvalid)
		}
		if err := d.Fin.DeleteCreditScore(c.Context(), auth.UserID(c), id); err != nil {
			return finError(c, err)
		}
		return c.JSON(fiber.Map{"ok": true})
	})
	f.Get("/scam-check", on, func(c fiber.Ctx) error {
		v, err := d.Fin.ScamCheck(c.Context(), auth.UserID(c), clientToday(c.Query("today")))
		if err != nil {
			return finError(c, err)
		}
		return c.JSON(v)
	})
	f.Get("/periods", on, func(c fiber.Ctx) error {
		v, err := d.Fin.Periods(c.Context(), auth.UserID(c), clientToday(c.Query("today")))
		if err != nil {
			return finError(c, err)
		}
		return c.JSON(v)
	})
	f.Get("/income", on, func(c fiber.Ctx) error {
		v, err := d.Fin.Income(c.Context(), auth.UserID(c), clientToday(c.Query("today")))
		if err != nil {
			return finError(c, err)
		}
		return c.JSON(v)
	})
	f.Put("/income/goal", on, func(c fiber.Ctx) error {
		var body struct {
			GoalCents int64 `json:"goal_cents"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return finError(c, fin.ErrInvalid)
		}
		if err := d.Fin.SetIncomeGoal(c.Context(), auth.UserID(c), body.GoalCents); err != nil {
			return finError(c, err)
		}
		return c.JSON(fiber.Map{"ok": true})
	})
	f.Get("/tips", on, func(c fiber.Ctx) error {
		tips, err := d.Fin.Tips(c.Context(), auth.UserID(c), clientToday(c.Query("today")))
		if err != nil {
			return finError(c, err)
		}
		return c.JSON(tips)
	})
	f.Delete("/banks/:id", on, plaidLimit, func(c fiber.Ctx) error {
		if err := d.Fin.Disconnect(c.Context(), auth.UserID(c), c.Params("id")); err != nil {
			return finError(c, err)
		}
		return c.JSON(fiber.Map{"ok": true})
	})
}

// canConnect applies the plan's bank limit.
func canConnect(c fiber.Ctx, d Deps) error {
	p := "free"
	if d.Store != nil {
		var err error
		if p, _, err = plan(c, d); err != nil {
			return err
		}
	}
	return d.Fin.CanConnect(c.Context(), auth.UserID(c), p, d.Config.BanksFor(p))
}

func finError(c fiber.Ctx, err error) error {
	var pe *fin.PlaidError
	var le *fin.BankLimitError
	if errors.As(err, &le) {
		msg := fmt.Sprintf("You can connect up to %d banks.", le.Limit)
		if le.Plan != "pro" {
			msg = "The free plan includes 1 bank. Upgrade to Pro to connect more."
			if le.Limit != 1 {
				msg = fmt.Sprintf("The free plan includes %d banks. Upgrade to Pro to connect more.", le.Limit)
			}
		}
		return c.Status(fiber.StatusPaymentRequired).JSON(fiber.Map{"error": msg, "code": "bank_limit", "upgrade": le.Plan != "pro"})
	}
	switch {
	case errors.Is(err, fin.ErrNotFound):
		return jsonError(c, fiber.StatusNotFound, "Not found.")
	case errors.Is(err, fin.ErrInvalid):
		msg := "Invalid request."
		if s := strings.TrimPrefix(err.Error(), fin.ErrInvalid.Error()+": "); s != err.Error() {
			msg = strings.ToUpper(s[:1]) + s[1:] + "."
		}
		return jsonError(c, fiber.StatusBadRequest, msg)
	case errors.As(err, &pe):
		log.Printf("[FIN] %v", pe)
		return jsonError(c, fiber.StatusBadGateway, "Your bank didn't answer. Please try again in a moment.")
	default:
		return internal(c, err)
	}
}
