package routes

import (
	"errors"
	"log"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
	"github.com/google/uuid"

	"mayelai/server/internal/auth"
	"mayelai/server/internal/money"
	"mayelai/server/internal/push"
)

// Likelemba groups.
//
//	GET    /api/money/groups
//	POST   /api/money/groups                         free plan: 1 forming/active group
//	GET    /api/money/groups/:id                     members (phones, personal links) + rounds
//	PATCH  /api/money/groups/:id
//	DELETE /api/money/groups/:id
//	POST   /api/money/groups/:id/members             {name, phone}  (forming)
//	PATCH  /api/money/groups/:id/members/:mid        {name?, phone?}
//	DELETE /api/money/groups/:id/members/:mid        (forming)
//	POST   /api/money/groups/:id/order               {member_ids: [...]} (forming)
//	POST   /api/money/groups/:id/draw                random order (forming)
//	POST   /api/money/groups/:id/start               {start_date}
//	POST   /api/money/groups/:id/payments            {member_id, round, status: received|sent|none, method}
//	POST   /api/money/groups/:id/payouts             {round, paid}
//	POST   /api/money/groups/:id/cancel
//	POST   /api/money/groups/:id/link
//	POST   /api/money/groups/:id/draft               AI {purpose: reminder|update, language, member_id?}
//
// Public (no account; X-Member-Token identifies a member's own device):
//
//	GET  /api/public/groups/:token
//	POST /api/public/groups/:token/join              {name, phone}   (forming)
//	POST /api/public/groups/:token/paid              {round, method} (active; member token required)
func registerGroups(m fiber.Router, d Deps, aiLimiter fiber.Handler) {
	g := m.Group("/groups")
	g.Get("", func(c fiber.Ctx) error {
		list, err := d.Money.ListGroups(c.Context(), auth.UserID(c))
		if err != nil {
			return internal(c, err)
		}
		p, _, err := plan(c, d)
		if err != nil {
			return internal(c, err)
		}
		return c.JSON(fiber.Map{"groups": list, "plan": p, "active_limit": d.Config.ActiveGroupsFor(p)})
	})
	g.Post("", func(c fiber.Ctx) error {
		var body money.NewGroup
		if err := decodeStrict(c, &body); err != nil {
			return moneyError(c, err)
		}
		p, _, err := plan(c, d)
		if err != nil {
			return internal(c, err)
		}
		grp, err := d.Money.CreateGroup(c.Context(), auth.UserID(c), body, d.Config.ActiveGroupsFor(p))
		if err != nil {
			return moneyError(c, err)
		}
		return c.Status(fiber.StatusCreated).JSON(grp)
	})
	withID := func(fn func(c fiber.Ctx, id uuid.UUID) (*money.Group, error)) fiber.Handler {
		return func(c fiber.Ctx) error {
			id, err := loanID(c, "id")
			if err != nil {
				return moneyError(c, err)
			}
			grp, err := fn(c, id)
			if err != nil {
				return moneyError(c, err)
			}
			return c.JSON(grp)
		}
	}
	g.Get("/:id", withID(func(c fiber.Ctx, id uuid.UUID) (*money.Group, error) {
		return d.Money.GetGroup(c.Context(), auth.UserID(c), id)
	}))
	g.Patch("/:id", withID(func(c fiber.Ctx, id uuid.UUID) (*money.Group, error) {
		var body money.GroupPatch
		if err := decodeStrict(c, &body); err != nil {
			return nil, err
		}
		return d.Money.UpdateGroup(c.Context(), auth.UserID(c), id, body)
	}))
	g.Delete("/:id", func(c fiber.Ctx) error {
		id, err := loanID(c, "id")
		if err != nil {
			return moneyError(c, err)
		}
		if err := d.Money.DeleteGroup(c.Context(), auth.UserID(c), id); err != nil {
			return moneyError(c, err)
		}
		return c.SendStatus(fiber.StatusNoContent)
	})
	// Requests to join (groups that need approval).
	g.Get("/:id/requests", func(c fiber.Ctx) error {
		id, err := loanID(c, "id")
		if err != nil {
			return moneyError(c, err)
		}
		list, err := d.Money.JoinRequests(c.Context(), auth.UserID(c), id)
		if err != nil {
			return moneyError(c, err)
		}
		return c.JSON(fiber.Map{"requests": list})
	})
	g.Post("/:id/requests/:rid/:decision", func(c fiber.Ctx) error {
		id, err := loanID(c, "id")
		if err != nil {
			return moneyError(c, err)
		}
		rid, err := loanID(c, "rid")
		if err != nil {
			return moneyError(c, err)
		}
		decision := c.Params("decision")
		if decision != "accept" && decision != "decline" {
			return jsonError(c, fiber.StatusNotFound, "Not found.")
		}
		grp, r, err := d.Money.DecideJoinRequest(c.Context(), auth.UserID(c), id, rid, decision == "accept")
		if err != nil {
			return moneyError(c, err)
		}
		if u := r.UserID(); u != "" {
			name, owner := grp.Name, grp.OwnerName
			accepted := r.Status == "accepted"
			d.Push.Notify(u, func(lang string) push.Message {
				if accepted {
					return push.Message{
						Title: pick(lang, "You're in "+name+"!", "Vous faites partie de "+name+" !"),
						Body:  pick(lang, owner+" accepted your request. Tap to see the group.", owner+" a accepté votre demande. Touchez pour voir le groupe."),
						URL:   "/onsave/groups/" + grp.ID.String(),
						Tag:   "joinreq-" + grp.ID.String(),
					}
				}
				return push.Message{
					Title: pick(lang, "Your request to join "+name+" wasn't accepted", "Votre demande pour rejoindre "+name+" n'a pas été acceptée"),
					Body:  pick(lang, "You can still start your own group.", "Vous pouvez toujours créer votre propre groupe."),
					URL:   "/onsave/save",
					Tag:   "joinreq-" + grp.ID.String(),
				}
			})
		}
		return c.JSON(fiber.Map{"group": grp, "request": r})
	})
	g.Post("/:id/members", withID(func(c fiber.Ctx, id uuid.UUID) (*money.Group, error) {
		var body struct {
			Name  string `json:"name"`
			Phone string `json:"phone"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return nil, err
		}
		return d.Money.AddMember(c.Context(), auth.UserID(c), id, body.Name, body.Phone)
	}))
	g.Patch("/:id/members/:mid", withID(func(c fiber.Ctx, id uuid.UUID) (*money.Group, error) {
		mid, err := loanID(c, "mid")
		if err != nil {
			return nil, err
		}
		var body struct {
			Name  *string `json:"name"`
			Phone *string `json:"phone"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return nil, err
		}
		return d.Money.UpdateMember(c.Context(), auth.UserID(c), id, mid, body.Name, body.Phone)
	}))
	g.Delete("/:id/members/:mid", withID(func(c fiber.Ctx, id uuid.UUID) (*money.Group, error) {
		mid, err := loanID(c, "mid")
		if err != nil {
			return nil, err
		}
		return d.Money.RemoveMember(c.Context(), auth.UserID(c), id, mid)
	}))
	g.Post("/:id/order", withID(func(c fiber.Ctx, id uuid.UUID) (*money.Group, error) {
		var body struct {
			MemberIDs []uuid.UUID `json:"member_ids"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return nil, err
		}
		return d.Money.SetOrder(c.Context(), auth.UserID(c), id, body.MemberIDs)
	}))
	g.Post("/:id/draw", withID(func(c fiber.Ctx, id uuid.UUID) (*money.Group, error) {
		return d.Money.DrawOrder(c.Context(), auth.UserID(c), id)
	}))
	g.Post("/:id/start", withID(func(c fiber.Ctx, id uuid.UUID) (*money.Group, error) {
		var body struct {
			StartDate string `json:"start_date"`
			Today     string `json:"today"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return nil, err
		}
		owner := auth.UserID(c)
		grp, err := d.Money.Start(c.Context(), owner, id, body.StartDate, clientToday(body.Today))
		if err == nil {
			notifyStarted(d, grp, owner)
		}
		return grp, err
	}))
	g.Post("/:id/payments", withID(func(c fiber.Ctx, id uuid.UUID) (*money.Group, error) {
		var body struct {
			MemberID uuid.UUID `json:"member_id"`
			Round    int       `json:"round"`
			Status   string    `json:"status"`
			Method   string    `json:"method"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return nil, err
		}
		owner := auth.UserID(c)
		was := ""
		if before, err := d.Money.GetGroup(c.Context(), owner, id); err == nil {
			for _, r := range before.Rounds {
				if r.Number == body.Round {
					for _, p := range r.Payments {
						if p.MemberID == body.MemberID {
							was = p.Status
						}
					}
				}
			}
		}
		grp, err := d.Money.SetPayment(c.Context(), owner, id, body.MemberID, body.Round, body.Status, body.Method)
		if err == nil && body.Status == "received" && was != "received" {
			notifyConfirmed(d, grp, body.MemberID, body.Round, owner)
		}
		return grp, err
	}))
	g.Post("/:id/payouts", withID(func(c fiber.Ctx, id uuid.UUID) (*money.Group, error) {
		var body struct {
			Round int  `json:"round"`
			Paid  bool `json:"paid"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return nil, err
		}
		owner := auth.UserID(c)
		wasPaid := false
		if before, err := d.Money.GetGroup(c.Context(), owner, id); err == nil {
			for _, r := range before.Rounds {
				if r.Number == body.Round {
					wasPaid = r.PaidOut
				}
			}
		}
		grp, err := d.Money.SetPayout(c.Context(), owner, id, body.Round, body.Paid)
		if err == nil && body.Paid && !wasPaid {
			notifyPayout(d, grp, body.Round, owner)
		}
		return grp, err
	}))
	g.Post("/:id/cancel", withID(func(c fiber.Ctx, id uuid.UUID) (*money.Group, error) {
		return d.Money.CancelGroup(c.Context(), auth.UserID(c), id)
	}))
	g.Post("/:id/link", withID(func(c fiber.Ctx, id uuid.UUID) (*money.Group, error) {
		return d.Money.RotateGroupLink(c.Context(), auth.UserID(c), id)
	}))
	g.Post("/:id/draft", aiLimiter, groupDraft(d))
}

func registerPublicGroups(app *fiber.App, d Deps) {
	limit := func(max int) fiber.Handler {
		return limiter.New(limiter.Config{
			Max:        max,
			Expiration: time.Minute,
			LimitReached: func(c fiber.Ctx) error {
				return jsonError(c, fiber.StatusTooManyRequests, "Too many requests. Please wait a moment.")
			},
		})
	}
	member := func(c fiber.Ctx) string { return c.Get("X-Member-Token") }
	app.Get("/api/public/groups/:token", limit(60), func(c fiber.Ctx) error {
		grp, err := d.Money.PublicGroupByToken(c.Context(), c.Params("token"), member(c))
		if err != nil {
			return moneyError(c, err)
		}
		c.Set(fiber.HeaderCacheControl, "no-store")
		return c.JSON(grp)
	})
	app.Post("/api/public/groups/:token/join", limit(5), func(c fiber.Ctx) error {
		var body struct {
			Name  string `json:"name"`
			Phone string `json:"phone"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return moneyError(c, err)
		}
		grp, memberToken, pending, err := d.Money.Join(c.Context(), c.Params("token"), body.Name, body.Phone)
		if err != nil {
			return moneyError(c, err)
		}
		notifyJoined(c.Context(), d, c.Params("token"), body.Name, "", pending)
		return c.Status(fiber.StatusCreated).JSON(fiber.Map{"group": grp, "member_token": memberToken, "pending": pending})
	})
	app.Post("/api/public/groups/:token/paid", limit(20), func(c fiber.Ctx) error {
		var body struct {
			Round  int    `json:"round"`
			Method string `json:"method"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return moneyError(c, err)
		}
		grp, notice, err := d.Money.MemberSaysPaid(c.Context(), c.Params("token"), member(c), body.Round, body.Method)
		if err != nil {
			return moneyError(c, err)
		}
		notifyPaid(d, notice)
		return c.JSON(grp)
	})
}

func groupDraft(d Deps) fiber.Handler {
	return func(c fiber.Ctx) error {
		id, err := loanID(c, "id")
		if err != nil {
			return moneyError(c, err)
		}
		var body struct {
			Purpose  string `json:"purpose"`
			Language string `json:"language"`
			MemberID string `json:"member_id"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return moneyError(c, err)
		}
		if !money.ReminderLanguages[body.Language] {
			return jsonError(c, fiber.StatusBadRequest, "Messages are available in English and French. Lingala is coming soon.")
		}
		grp, err := d.Money.GetGroup(c.Context(), auth.UserID(c), id)
		if err != nil {
			return moneyError(c, err)
		}
		if grp.Status != "active" || grp.CurrentRound < 1 || grp.CurrentRound > len(grp.Rounds) {
			return jsonError(c, fiber.StatusConflict, "Messages are available while the group is running.")
		}
		r := grp.Rounds[grp.CurrentRound-1]
		in := money.GroupInput{
			Purpose: body.Purpose, Language: body.Language, Group: grp.Name, Organizer: grp.OwnerName,
			Amount: money.FormatAmount(grp.AmountCents, grp.Currency), Round: r.Number, Rounds: len(grp.Rounds),
			Date: r.Date.Format("2006-01-02"), Recipient: r.RecipientName, Pot: money.FormatAmount(grp.PotCents, grp.Currency),
			Paid: r.ReceivedCount + r.SentCount, Members: grp.MemberCount,
		}
		if r.Number < len(grp.Rounds) {
			next := grp.Rounds[r.Number]
			in.NextName, in.NextDate = next.RecipientName, next.Date.Format("2006-01-02")
		}
		switch body.Purpose {
		case "reminder":
			var who *money.Member
			for i := range grp.Members {
				if grp.Members[i].ID.String() == body.MemberID {
					who = &grp.Members[i]
				}
			}
			if who == nil {
				return moneyError(c, money.ErrNotFound)
			}
			for _, p := range r.Payments {
				if p.MemberID == who.ID {
					return jsonError(c, fiber.StatusConflict, "This member has already paid this round.")
				}
			}
			in.Person = who.Name
		case "update":
		default:
			return jsonError(c, fiber.StatusBadRequest, "purpose must be reminder or update.")
		}
		if ok, err := aiAllowed(c, d); !ok {
			return err
		}
		msg, u, err := d.MoneyAI.GroupDraft(c.Context(), in)
		recordAI(c.Context(), d, auth.UserID(c), u)
		if err != nil {
			if !errors.Is(err, money.ErrAIUnusable) {
				log.Printf("money: group draft: %v", err)
				return jsonError(c, fiber.StatusBadGateway, "The assistant is unavailable. You can write the message yourself.")
			}
			return moneyError(c, err)
		}
		return c.JSON(fiber.Map{"message": msg})
	}
}

// notifyStarted tells each member with the app that the group has started:
// when round 1 is and to whom they pay, and when they receive the pot.
func notifyStarted(d Deps, g *money.Group, organizer string) {
	if len(g.Rounds) == 0 {
		return
	}
	first := g.Rounds[0]
	for _, m := range g.Members {
		if m.UserID == nil || *m.UserID == "" || *m.UserID == organizer {
			continue
		}
		var mine *money.Round
		for i := range g.Rounds {
			if g.Rounds[i].RecipientID == m.ID {
				mine = &g.Rounds[i]
			}
		}
		d.Push.Notify(*m.UserID, func(lang string) push.Message {
			amount, pot := amountText(g.AmountCents, g.Currency, lang), amountText(g.PotCents, g.Currency, lang)
			var body string
			if mine != nil && mine.Number == 1 {
				body = pick(lang, "You receive the first pot: "+pot+" on "+dueText(first.Date.Time, lang)+".",
					"Vous recevez la première cagnotte : "+pot+" le "+dueText(first.Date.Time, lang)+".")
			} else {
				body = pick(lang, "Round 1 on "+dueText(first.Date.Time, lang)+": "+amount+" to "+first.RecipientName+".",
					"Tour 1 le "+dueText(first.Date.Time, lang)+" : "+amount+" pour "+first.RecipientName+".")
				if mine != nil {
					body += pick(lang, " You receive "+pot+" in round "+strconv.Itoa(mine.Number)+" ("+dueText(mine.Date.Time, lang)+").",
						" Vous recevez "+pot+" au tour "+strconv.Itoa(mine.Number)+" ("+dueText(mine.Date.Time, lang)+").")
				}
			}
			return push.Message{
				Title: pick(lang, g.Name+" has started", g.Name+" a commencé"),
				Body:  body,
				URL:   "/onsave/groups/" + g.ID.String(),
				Tag:   "start-" + g.ID.String(),
			}
		})
	}
}

// notifyPayout tells members with the app that a round's pot was handed over:
// the recipient gets congratulations, everyone else what's next.
func notifyPayout(d Deps, g *money.Group, round int, organizer string) {
	var this, next *money.Round
	for i := range g.Rounds {
		if g.Rounds[i].Number == round {
			this = &g.Rounds[i]
		}
		if next == nil && !g.Rounds[i].PaidOut {
			next = &g.Rounds[i]
		}
	}
	if this == nil {
		return
	}
	n := strconv.Itoa(round)
	tag := "payout-" + g.ID.String() + "-" + n
	url := "/onsave/groups/" + g.ID.String()
	for _, m := range g.Members {
		if m.UserID == nil || *m.UserID == "" || *m.UserID == organizer {
			continue
		}
		recipient := m.ID == this.RecipientID
		d.Push.Notify(*m.UserID, func(lang string) push.Message {
			pot := amountText(g.PotCents, g.Currency, lang)
			if recipient {
				return push.Message{
					Title: pick(lang, "You received the pot from "+g.Name, "Vous avez reçu la cagnotte de "+g.Name),
					Body:  pick(lang, pot+" for round "+n+". Congratulations!", pot+" pour le tour "+n+". Félicitations !"),
					URL:   url, Tag: tag,
				}
			}
			if next == nil {
				return push.Message{
					Title: pick(lang, g.Name+" is complete", g.Name+" est terminé"),
					Body:  pick(lang, this.RecipientName+" received the last pot. Everyone has had their turn. Thank you!", this.RecipientName+" a reçu la dernière cagnotte. Chacun a eu son tour. Merci !"),
					URL:   url, Tag: tag,
				}
			}
			amount := amountText(g.AmountCents, g.Currency, lang)
			nx := strconv.Itoa(next.Number)
			body := pick(lang, this.RecipientName+" received "+pot+". Next: round "+nx+" on "+dueText(next.Date.Time, lang)+", "+amount+" to "+next.RecipientName+".",
				this.RecipientName+" a reçu "+pot+". Prochain : tour "+nx+" le "+dueText(next.Date.Time, lang)+", "+amount+" pour "+next.RecipientName+".")
			if next.RecipientID == m.ID {
				body = pick(lang, this.RecipientName+" received "+pot+". Next: your turn in round "+nx+" on "+dueText(next.Date.Time, lang)+"!",
					this.RecipientName+" a reçu "+pot+". Prochain : votre tour, le tour "+nx+" le "+dueText(next.Date.Time, lang)+" !")
			}
			return push.Message{
				Title: pick(lang, "Round "+n+" of "+g.Name+" is complete", "Le tour "+n+" de "+g.Name+" est terminé"),
				Body:  body,
				URL:   url, Tag: tag,
			}
		})
	}
}

// notifyPaid tells the organizer that a member says they paid (the first
// time), so they can confirm it arrived.
func notifyPaid(d Deps, n *money.PaidNotice) {
	if n == nil || n.OwnerID == "" || n.OwnerID == n.MemberUserID {
		return
	}
	d.Push.Notify(n.OwnerID, func(lang string) push.Message {
		amount := amountText(n.AmountCents, n.Currency, lang)
		r := strconv.Itoa(n.Round)
		body := pick(lang, amount+". Tap to confirm you received it.", amount+". Touchez pour confirmer la réception.")
		if n.Method != "" {
			body = pick(lang, amount+" by "+n.Method+". Tap to confirm you received it.", amount+" par "+n.Method+". Touchez pour confirmer la réception.")
		}
		return push.Message{
			Title: pick(lang, n.MemberName+" says they paid round "+r+" of "+n.GroupName, n.MemberName+" dit avoir payé le tour "+r+" de "+n.GroupName),
			Body:  body,
			URL:   "/onsave/groups/" + n.GroupID.String(),
			Tag:   "paid-" + n.GroupID.String() + "-" + r + "-" + n.MemberName,
		}
	})
}

// notifyConfirmed tells a member with the app that the organizer confirmed
// receiving their contribution.
func notifyConfirmed(d Deps, g *money.Group, memberID uuid.UUID, round int, organizer string) {
	for _, m := range g.Members {
		if m.ID != memberID || m.UserID == nil || *m.UserID == "" || *m.UserID == organizer {
			continue
		}
		r := strconv.Itoa(round)
		d.Push.Notify(*m.UserID, func(lang string) push.Message {
			amount := amountText(g.AmountCents, g.Currency, lang)
			who := g.OwnerName
			if who == "" {
				who = pick(lang, "The organizer", "L'organisateur")
			}
			return push.Message{
				Title: pick(lang, who+" confirmed your "+amount+" for round "+r, who+" a confirmé vos "+amount+" pour le tour "+r),
				Body:  pick(lang, g.Name+": you're all set for this round. Thank you!", g.Name+" : vous êtes à jour pour ce tour. Merci !"),
				URL:   "/onsave/groups/" + g.ID.String(),
				Tag:   "confirmed-" + g.ID.String() + "-" + r,
			}
		})
	}
}
