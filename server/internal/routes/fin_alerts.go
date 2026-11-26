package routes

import (
	"context"
	"log"
	"time"

	"github.com/gofiber/fiber/v3"

	"mayelai/server/internal/auth"
	"mayelai/server/internal/fin"
	"mayelai/server/internal/push"
	"mayelai/server/internal/sms"
)

var catEn = map[string]string{
	"TOTAL": "Your spending", "FOOD_AND_DRINK": "Food & dining", "RENT_AND_UTILITIES": "Housing & bills", "TRANSPORTATION": "Transportation",
	"GENERAL_MERCHANDISE": "Shopping", "ENTERTAINMENT": "Entertainment", "PERSONAL_CARE": "Personal care", "MEDICAL": "Health",
	"TRAVEL": "Travel", "HOME_IMPROVEMENT": "Home", "GENERAL_SERVICES": "Services", "GOVERNMENT_AND_NON_PROFIT": "Taxes & giving",
	"BANK_FEES": "Bank fees", "OTHER": "Other",
}
var catFr = map[string]string{
	"TOTAL": "Vos dépenses", "FOOD_AND_DRINK": "Alimentation et restos", "RENT_AND_UTILITIES": "Logement et factures", "TRANSPORTATION": "Transport",
	"GENERAL_MERCHANDISE": "Achats", "ENTERTAINMENT": "Loisirs", "PERSONAL_CARE": "Soins personnels", "MEDICAL": "Santé",
	"TRAVEL": "Voyages", "HOME_IMPROVEMENT": "Maison", "GENERAL_SERVICES": "Services", "GOVERNMENT_AND_NON_PROFIT": "Impôts et dons",
	"BANK_FEES": "Frais bancaires", "OTHER": "Autre",
}

func catText(c, lang string) string {
	m := catEn
	if lang == "fr" {
		m = catFr
	}
	if n, ok := m[c]; ok {
		return n
	}
	return c
}

// finAlertMessage is the push notification for one alert.
func finAlertMessage(a fin.Alert, lang string) push.Message {
	amt := amountText(a.AmountCents, a.Currency, lang)
	cat := catText(a.Category, lang)
	m := push.Message{URL: "/onsave/alerts", Tag: "fin-" + a.Kind + "-" + a.Category}
	switch a.Kind {
	case "over_budget":
		m.Title = pick(lang, "Over budget", "Budget dépassé")
		m.Body = pick(lang, cat+" is "+amt+" over this month's budget.", cat+" dépasse le budget du mois de "+amt+".")
	case "near_budget":
		m.Title = pick(lang, "Budget almost used", "Budget presque épuisé")
		m.Body = pick(lang, cat+": only "+amt+" left this month.", cat+" : il ne reste que "+amt+" ce mois-ci.")
	case "low_balance":
		m.Title = pick(lang, "Low balance", "Solde bas")
		m.Body = pick(lang, "Your bank balance is down to "+amt+".", "Votre solde bancaire est descendu à "+amt+".")
	case "large_charge":
		m.Title = pick(lang, "Large charge", "Grosse dépense")
		m.Body = pick(lang, amt+" at "+a.Name+".", amt+" chez "+a.Name+".")
		m.Tag = "fin-large-" + a.ID.String()
	case "bill_due":
		m.Title = pick(lang, "Bill coming up", "Facture à venir")
		m.Body = pick(lang, a.Name+" (about "+amt+") is due in the next few days.", a.Name+" (environ "+amt+") arrive dans les prochains jours.")
	case "card_due":
		m.Title = pick(lang, "Payment due soon", "Paiement bientôt dû")
		m.Body = pick(lang, a.Name+": minimum payment of "+amt+" is due in the next few days.", a.Name+" : paiement minimum de "+amt+" dû dans les prochains jours.")
		m.URL = "/onsave/debt"
	case "payment_overdue":
		m.Title = pick(lang, "Payment overdue", "Paiement en retard")
		m.Body = pick(lang, a.Name+" has a late payment. Pay at least "+amt+" to avoid more fees.", a.Name+" a un paiement en retard. Payez au moins "+amt+" pour éviter d'autres frais.")
		m.URL = "/onsave/debt"
	case "bank_inactive":
		m.Title = pick(lang, "Still using AI Fin?", "Vous utilisez encore AI Fin ?")
		m.Body = pick(lang, "We'll disconnect "+a.Name+" in 15 days unless you open Mayel'AI. You can reconnect anytime.",
			"Nous déconnecterons "+a.Name+" dans 15 jours si vous n'ouvrez pas Mayel'AI. Vous pourrez la reconnecter à tout moment.")
		m.URL = "/onsave/fin"
	case "bank_removed":
		m.Title = pick(lang, "Bank disconnected", "Banque déconnectée")
		m.Body = pick(lang, a.Name+" was disconnected after a long time without use. Reconnect it in AI Fin anytime.",
			a.Name+" a été déconnectée après une longue période sans utilisation. Reconnectez-la dans AI Fin à tout moment.")
		m.URL = "/onsave/fin"
	default:
		m.Title, m.Body = "Mayel'AI", a.Kind
	}
	return m
}

// FinNotifier sends each new alert as a push alert, and as a text when the
// person switched texts on and confirmed their number.
func FinNotifier(p *push.Service, texts *sms.Service) fin.Notifier {
	return func(user string, a fin.Alert, set fin.AlertSettings) {
		p.Notify(user, func(lang string) push.Message { return finAlertMessage(a, lang) })
		if set.SMS && texts.Enabled() {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				if err := texts.Text(ctx, user, func(lang string) string { return finAlertText(a, lang) }); err != nil {
					log.Printf("[SMS] alert text: %v", err)
				}
			}()
		}
	}
}

// finAlertText is the text message for one alert.
func finAlertText(a fin.Alert, lang string) string {
	m := finAlertMessage(a, lang)
	return "Mayel'AI: " + m.Title + ". " + m.Body + " " + pick(lang, "Details:", "Détails :") + " https://mayelai.com/onsave/alerts"
}

// Banks of people who stopped using Mayel'AI: a notice after 60 days, and
// the bank is disconnected 15 days later (its Plaid fee stops).
const (
	InactiveWarnAfter = 60 * 24 * time.Hour
	InactiveGrace     = 15 * 24 * time.Hour
)

// Lease lets one server at a time run a background job (see db.Store.TryLease).
type Lease func(ctx context.Context, name string, ttl time.Duration) (bool, error)

// StartFinSync refreshes banks in the background every interval, so alerts
// arrive even when nobody opens the app. With several servers, one runs it.
func StartFinSync(ctx context.Context, f *fin.Service, lease Lease, every, olderThan time.Duration) {
	if !f.Enabled() {
		return
	}
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if ok, err := lease(ctx, "fin-sync", every-time.Minute); err != nil || !ok {
					continue
				}
				c, cancel := context.WithTimeout(ctx, every-time.Minute)
				f.SyncAll(c, olderThan)
				f.PruneInactive(c, InactiveWarnAfter, InactiveGrace)
				cancel()
			}
		}
	}()
	log.Printf("[FIN] background sync every %s", every)
}

// GET  /api/fin/alerts             {alerts, unread, settings, sms_available, sms_phone}
// POST /api/fin/alerts/read
// PUT  /api/fin/alert-settings     AlertSettings
func registerFinAlerts(f fiber.Router, d Deps, on fiber.Handler) {
	f.Get("/alerts", on, func(c fiber.Ctx) error {
		user := auth.UserID(c)
		list, unread, err := d.Fin.Alerts(c.Context(), user)
		if err != nil {
			return finError(c, err)
		}
		set, err := d.Fin.AlertSettings(c.Context(), user)
		if err != nil {
			return finError(c, err)
		}
		var phone string
		if d.SMS.Enabled() {
			p, err := d.SMS.Phone(c.Context(), user)
			if err != nil {
				return internal(c, err)
			}
			phone = p.Phone
		}
		if phone == "" {
			set.SMS = false // no confirmed number: nothing is texted
		}
		return c.JSON(fiber.Map{"alerts": list, "unread": unread, "settings": set, "sms_available": d.SMS.Enabled(), "sms_phone": phone})
	})
	f.Post("/alerts/read", on, func(c fiber.Ctx) error {
		if err := d.Fin.MarkAlertsRead(c.Context(), auth.UserID(c)); err != nil {
			return finError(c, err)
		}
		return c.JSON(fiber.Map{"ok": true})
	})
	f.Put("/alert-settings", on, func(c fiber.Ctx) error {
		var body fin.AlertSettings
		if err := decodeStrict(c, &body); err != nil {
			return finError(c, fin.ErrInvalid)
		}
		// Texts can only be on with a confirmed number.
		hasPhone, err := d.SMS.HasPhone(c.Context(), auth.UserID(c))
		if err != nil {
			return internal(c, err)
		}
		set, err := d.Fin.SaveAlertSettings(c.Context(), auth.UserID(c), body, hasPhone)
		if err != nil {
			return finError(c, err)
		}
		return c.JSON(set)
	})
}
