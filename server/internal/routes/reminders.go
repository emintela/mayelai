package routes

import (
	"context"
	"log"
	"strconv"
	"strings"
	"time"

	"mayelai/server/internal/money"
	"mayelai/server/internal/push"
)

// Round reminders go out once a day, from 13:00 UTC (morning in North
// America, afternoon in Europe and Central Africa), so "due today" isn't sent
// the evening before for people in the Americas.
const reminderHourUTC = 13

// roundReminderMessage words one reminder.
func roundReminderMessage(r money.RoundReminder, lang string) push.Message {
	amount, pot := amountText(r.AmountCents, r.Currency, lang), amountText(r.PotCents, r.Currency, lang)
	n := strconv.Itoa(r.Round)
	group := "/onsave/groups/" + r.GroupID.String()
	m := push.Message{URL: group, Tag: "round-" + r.GroupID.String() + "-" + n}
	switch r.Kind {
	case "pay_tomorrow", "pay_today":
		if r.Kind == "pay_today" {
			m.Title = pick(lang, "Round "+n+" of "+r.GroupName+" is due today", "Le tour "+n+" de "+r.GroupName+" est dû aujourd'hui")
		} else {
			m.Title = pick(lang, "Round "+n+" of "+r.GroupName+" is due tomorrow", "Le tour "+n+" de "+r.GroupName+" est dû demain")
		}
		m.Body = pick(lang, "Pay "+amount+" to "+r.RecipientName+", then tap I paid.", "Payez "+amount+" à "+r.RecipientName+", puis touchez J'ai payé.")
		m.URL = group + "/pay"
	case "pay_late", "pay_late_week":
		if r.Kind == "pay_late_week" {
			m.Title = pick(lang, "Round "+n+" of "+r.GroupName+" is a week late", "Le tour "+n+" de "+r.GroupName+" a une semaine de retard")
		} else {
			m.Title = pick(lang, "Round "+n+" of "+r.GroupName+" is late", "Le tour "+n+" de "+r.GroupName+" est en retard")
		}
		due := dueText(r.DueDate, lang)
		m.Body = pick(lang, "Your "+amount+" for "+r.RecipientName+" was due "+due+". Pay, then tap I paid.",
			"Vos "+amount+" pour "+r.RecipientName+" étaient dus le "+due+". Payez, puis touchez J'ai payé.")
		m.URL = group + "/pay"
		m.Tag = "late-" + r.GroupID.String() + "-" + n
	case "organizer_late":
		names := strings.Join(r.Unpaid, ", ")
		if len(r.Unpaid) == 1 {
			m.Title = pick(lang, r.Unpaid[0]+" hasn't paid round "+n+" of "+r.GroupName, r.Unpaid[0]+" n'a pas payé le tour "+n+" de "+r.GroupName)
		} else {
			c := strconv.Itoa(len(r.Unpaid))
			m.Title = pick(lang, c+" members haven't paid round "+n+" of "+r.GroupName, c+" membres n'ont pas payé le tour "+n+" de "+r.GroupName)
		}
		m.Body = pick(lang, names+". It was due "+dueText(r.DueDate, lang)+". Tap to send a reminder.",
			names+". C'était dû le "+dueText(r.DueDate, lang)+". Touchez pour envoyer un rappel.")
		m.Tag = "late-org-" + r.GroupID.String() + "-" + n
	case "receive_tomorrow":
		m.Title = pick(lang, "Your turn tomorrow in "+r.GroupName, "C'est votre tour demain dans "+r.GroupName)
		m.Body = pick(lang, "You receive "+pot+" in round "+n+".", "Vous recevez "+pot+" au tour "+n+".")
	case "receive_today":
		m.Title = pick(lang, "Your turn today in "+r.GroupName, "C'est votre tour aujourd'hui dans "+r.GroupName)
		m.Body = pick(lang, "You receive "+pot+" in round "+n+".", "Vous recevez "+pot+" au tour "+n+".")
	}
	return m
}

// SendRoundReminders sends the reminders due now (nothing before 13:00 UTC).
func SendRoundReminders(ctx context.Context, m *money.Store, p *push.Service, now time.Time) (int, error) {
	now = now.UTC()
	if now.Hour() < reminderHourUTC {
		return 0, nil
	}
	list, err := m.DueReminders(ctx, now)
	if err != nil {
		return 0, err
	}
	for _, r := range list {
		r := r
		p.Notify(r.UserID, func(lang string) push.Message { return roundReminderMessage(r, lang) })
	}
	return len(list), nil
}

// StartRoundReminders checks every hour (one server at a time).
func StartRoundReminders(ctx context.Context, m *money.Store, p *push.Service, lease Lease) {
	if p == nil || !p.Enabled() {
		return
	}
	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if ok, err := lease(ctx, "round-reminders", 50*time.Minute); err != nil || !ok {
					continue
				}
				c, cancel := context.WithTimeout(ctx, 10*time.Minute)
				if n, err := SendRoundReminders(c, m, p, time.Now()); err != nil {
					log.Printf("[ONSAVE] round reminders: %v", err)
				} else if n > 0 {
					log.Printf("[ONSAVE] sent %d round reminders", n)
				}
				cancel()
			}
		}
	}()
	log.Println("[ONSAVE] round reminders every hour")
}
