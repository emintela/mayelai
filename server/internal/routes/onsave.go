package routes

import (
	"context"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"mayelai/server/internal/auth"
	"mayelai/server/internal/money"
	"mayelai/server/internal/push"
)

// onSave: the likelemba app for signed-in people (organizers and members).
// Organizer actions keep using /api/money/groups/:id/...
//
//	GET  /api/onsave/groups                  groups I organize or belong to
//	GET  /api/onsave/groups/:id
//	POST /api/onsave/groups/:id/paid         {round, method}  my own contribution
//	POST /api/onsave/join/:token             {name, phone}    join a forming group with my account
//	POST /api/onsave/claim                   {token, member_token}  link a personal link to my account
//	GET  /api/onsave/activity
func registerOnSave(api fiber.Router, d Deps) {
	o := api.Group("/onsave")
	o.Get("/groups", func(c fiber.Ctx) error {
		list, err := d.Money.MyGroups(c.Context(), auth.UserID(c))
		if err != nil {
			return internal(c, err)
		}
		p, _, err := plan(c, d)
		if err != nil {
			return internal(c, err)
		}
		return c.JSON(fiber.Map{"groups": list, "plan": p, "active_limit": d.Config.ActiveGroupsFor(p)})
	})
	o.Get("/groups/:id", func(c fiber.Ctx) error {
		id, err := loanID(c, "id")
		if err != nil {
			return moneyError(c, err)
		}
		g, err := d.Money.MyGroup(c.Context(), auth.UserID(c), id)
		if err != nil {
			return moneyError(c, err)
		}
		return c.JSON(g)
	})
	o.Post("/groups/:id/paid", func(c fiber.Ctx) error {
		id, err := loanID(c, "id")
		if err != nil {
			return moneyError(c, err)
		}
		var body struct {
			Round  int    `json:"round"`
			Method string `json:"method"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return moneyError(c, err)
		}
		g, notice, err := d.Money.PayAsMember(c.Context(), auth.UserID(c), id, body.Round, body.Method)
		if err != nil {
			return moneyError(c, err)
		}
		notifyPaid(d, notice)
		return c.JSON(g)
	})
	// Group chat (organizer and members with an account).
	//	GET    /api/onsave/groups/:id/messages?before=RFC3339
	//	POST   /api/onsave/groups/:id/messages       {body}
	//	DELETE /api/onsave/groups/:id/messages/:mid
	//	PUT    /api/onsave/groups/:id/chat-mute      {muted}
	o.Get("/groups/:id/messages", func(c fiber.Ctx) error {
		id, err := loanID(c, "id")
		if err != nil {
			return moneyError(c, err)
		}
		var before *time.Time
		if b := c.Query("before"); b != "" {
			t, err := time.Parse(time.RFC3339Nano, b)
			if err != nil {
				return jsonError(c, fiber.StatusBadRequest, "Invalid date.")
			}
			before = &t
		}
		page, err := d.Money.Messages(c.Context(), auth.UserID(c), id, before)
		if err != nil {
			return moneyError(c, err)
		}
		return c.JSON(page)
	})
	o.Post("/groups/:id/messages", func(c fiber.Ctx) error {
		id, err := loanID(c, "id")
		if err != nil {
			return moneyError(c, err)
		}
		var body struct {
			Body    string     `json:"body"`
			ReplyTo *uuid.UUID `json:"reply_to"`
		}
		var photo []byte
		if strings.HasPrefix(c.Get(fiber.HeaderContentType), fiber.MIMEMultipartForm) {
			// A photo, with an optional caption.
			body.Body = c.FormValue("body")
			if r := c.FormValue("reply_to"); r != "" {
				rid, err := uuid.Parse(r)
				if err != nil {
					return jsonError(c, fiber.StatusBadRequest, "Invalid reply.")
				}
				body.ReplyTo = &rid
			}
			fh, err := c.FormFile("photo")
			if err != nil {
				return jsonError(c, fiber.StatusBadRequest, "Choose a photo.")
			}
			if fh.Size > money.MaxPhotoBytes {
				return jsonError(c, fiber.StatusBadRequest, "The photo is too large.")
			}
			f, err := fh.Open()
			if err != nil {
				return jsonError(c, fiber.StatusBadRequest, "Choose a photo.")
			}
			photo, err = io.ReadAll(io.LimitReader(f, money.MaxPhotoBytes+1))
			f.Close()
			if err != nil {
				return jsonError(c, fiber.StatusBadRequest, "Choose a photo.")
			}
		} else if err := decodeStrict(c, &body); err != nil {
			return moneyError(c, err)
		}
		m, tell, mentioned, repliedTo, group, err := d.Money.PostMessage(c.Context(), auth.UserID(c), id, body.Body, photo, body.ReplyTo)
		if err != nil {
			return moneyError(c, err)
		}
		preview := func(lang string) string {
			if m.Photo != nil {
				if m.Body != "" {
					return "📷 " + m.Body
				}
				return "📷 " + pick(lang, "Photo", "Photo")
			}
			return m.Body
		}
		// A reply: its author is told even when the chat is muted.
		if repliedTo != "" {
			author, msgID := m.AuthorName, m.ID.String()
			d.Push.Notify(repliedTo, func(lang string) push.Message {
				return push.Message{
					Title: pick(lang, author+" replied to you in "+group, author+" vous a répondu dans "+group),
					Body:  preview(lang),
					URL:   "/onsave/groups/" + id.String() + "/chat",
					Tag:   "reply-" + msgID,
				}
			})
		}
		// Mentions: told even when the chat is muted, one alert per message.
		for _, u := range mentioned {
			author, msgID := m.AuthorName, m.ID.String()
			d.Push.Notify(u, func(lang string) push.Message {
				return push.Message{
					Title: pick(lang, author+" mentioned you in "+group, author+" vous a mentionné dans "+group),
					Body:  preview(lang),
					URL:   "/onsave/groups/" + id.String() + "/chat",
					Tag:   "mention-" + msgID,
				}
			})
		}
		for _, u := range tell {
			author := m.AuthorName
			d.Push.Notify(u, func(lang string) push.Message {
				return push.Message{
					Title: group,
					Body:  author + ": " + preview(lang),
					URL:   "/onsave/groups/" + id.String() + "/chat",
					Tag:   "chat-" + id.String(),
				}
			})
		}
		return c.Status(fiber.StatusCreated).JSON(m)
	})
	o.Get("/groups/:id/messages/:mid/photo", func(c fiber.Ctx) error {
		id, err := loanID(c, "id")
		if err != nil {
			return moneyError(c, err)
		}
		mid, err := loanID(c, "mid")
		if err != nil {
			return moneyError(c, err)
		}
		data, err := d.Money.ChatPhotoData(c.Context(), auth.UserID(c), id, mid)
		if err != nil {
			return moneyError(c, err)
		}
		c.Set(fiber.HeaderContentType, "image/jpeg")
		c.Set(fiber.HeaderCacheControl, "private, max-age=604800")
		return c.Send(data)
	})
	// PUT /api/onsave/groups/:id/messages/:mid/reactions   {emoji, on}
	o.Put("/groups/:id/messages/:mid/reactions", func(c fiber.Ctx) error {
		id, err := loanID(c, "id")
		if err != nil {
			return moneyError(c, err)
		}
		mid, err := loanID(c, "mid")
		if err != nil {
			return moneyError(c, err)
		}
		var body struct {
			Emoji string `json:"emoji"`
			On    bool   `json:"on"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return moneyError(c, err)
		}
		user := auth.UserID(c)
		list, n, err := d.Money.React(c.Context(), user, id, mid, body.Emoji, body.On)
		if err != nil {
			return moneyError(c, err)
		}
		// Tell the message's author (unless they muted this chat). Reactions on
		// the same message replace each other on their phone.
		if n != nil && !n.Muted {
			name, _, _ := d.Money.ChatName(c.Context(), user, id)
			d.Push.Notify(n.AuthorID, func(lang string) push.Message {
				who := name
				if who == "" {
					who = pick(lang, "Someone", "Quelqu'un")
				}
				text := n.Body
				if n.HasPhoto && text == "" {
					text = "📷 Photo"
				} else if n.HasPhoto {
					text = "📷 " + text
				}
				if r := []rune(text); len(r) > 120 {
					text = string(r[:120]) + "…"
				}
				return push.Message{
					Title: pick(lang, who+" reacted "+n.Emoji+" to your message in "+n.GroupName, who+" a réagi "+n.Emoji+" à votre message dans "+n.GroupName),
					Body:  text,
					URL:   "/onsave/groups/" + id.String() + "/chat",
					Tag:   "react-" + mid.String(),
				}
			})
		}
		return c.JSON(fiber.Map{"reactions": list})
	})
	// PUT /api/onsave/groups/:id/messages/:mid/pin   {pinned}  (organizer)
	o.Put("/groups/:id/messages/:mid/pin", func(c fiber.Ctx) error {
		id, err := loanID(c, "id")
		if err != nil {
			return moneyError(c, err)
		}
		mid, err := loanID(c, "mid")
		if err != nil {
			return moneyError(c, err)
		}
		var body struct {
			Pinned bool `json:"pinned"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return moneyError(c, err)
		}
		n, err := d.Money.PinMessage(c.Context(), auth.UserID(c), id, mid, body.Pinned)
		if err != nil {
			return moneyError(c, err)
		}
		// A new pin is an announcement: everyone is told, even with the chat muted.
		if n != nil {
			for _, u := range n.Tell {
				d.Push.Notify(u, func(lang string) push.Message {
					text := n.Body
					if n.HasPhoto && text == "" {
						text = "📷 Photo"
					} else if n.HasPhoto {
						text = "📷 " + text
					}
					if r := []rune(text); len(r) > 140 {
						text = string(r[:140]) + "…"
					}
					return push.Message{
						Title: pick(lang, n.PinnerName+" pinned a message in "+n.GroupName, n.PinnerName+" a épinglé un message dans "+n.GroupName),
						Body:  "📌 " + text,
						URL:   "/onsave/groups/" + id.String() + "/chat",
						Tag:   "pin-" + mid.String(),
					}
				})
			}
		}
		return c.JSON(fiber.Map{"pinned": body.Pinned})
	})
	o.Delete("/groups/:id/messages/:mid", func(c fiber.Ctx) error {
		id, err := loanID(c, "id")
		if err != nil {
			return moneyError(c, err)
		}
		mid, err := loanID(c, "mid")
		if err != nil {
			return moneyError(c, err)
		}
		if err := d.Money.DeleteMessage(c.Context(), auth.UserID(c), id, mid); err != nil {
			return moneyError(c, err)
		}
		return c.JSON(fiber.Map{"ok": true})
	})
	o.Put("/groups/:id/chat-mute", func(c fiber.Ctx) error {
		id, err := loanID(c, "id")
		if err != nil {
			return moneyError(c, err)
		}
		var body struct {
			Muted bool `json:"muted"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return moneyError(c, err)
		}
		if err := d.Money.SetChatMuted(c.Context(), auth.UserID(c), id, body.Muted); err != nil {
			return moneyError(c, err)
		}
		return c.JSON(fiber.Map{"muted": body.Muted})
	})
	o.Post("/join/:token", func(c fiber.Ctx) error {
		var body struct {
			Name  string `json:"name"`
			Phone string `json:"phone"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return moneyError(c, err)
		}
		user := auth.UserID(c)
		g, outcome, memberToken, err := d.Money.JoinAsUser(c.Context(), user, c.Params("token"), body.Name, body.Phone)
		if err != nil {
			return moneyError(c, err)
		}
		switch outcome {
		case "joined":
			notifyJoined(c.Context(), d, c.Params("token"), body.Name, user, false)
		case "pending":
			notifyJoined(c.Context(), d, c.Params("token"), body.Name, user, true)
		}
		if strings.HasPrefix(outcome, "pending") {
			// Waiting for the organizer: the token becomes theirs once accepted.
			return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"pending": true, "member_token": memberToken})
		}
		return c.JSON(g)
	})
	o.Post("/claim", func(c fiber.Ctx) error {
		var body struct {
			Token       string `json:"token"`
			MemberToken string `json:"member_token"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return moneyError(c, err)
		}
		id, err := d.Money.ClaimMember(c.Context(), auth.UserID(c), body.Token, body.MemberToken)
		if err != nil {
			return moneyError(c, err)
		}
		return c.JSON(fiber.Map{"group_id": id})
	})
	// Activity feed (privacy applied on the server).
	//	GET /api/onsave/feed?filter=all|friends|groups|mine
	//	GET|PUT /api/onsave/feed/settings          {visibility, show_amounts}
	//	PUT /api/onsave/feed/requests/:id          {visibility}  "" = my setting
	o.Get("/feed", func(c fiber.Ctx) error {
		user := auth.UserID(c)
		items, err := d.Money.Feed(c.Context(), user, c.Query("filter"), 80)
		if err != nil {
			return internal(c, err)
		}
		settings, err := d.Money.FeedSettings(c.Context(), user)
		if err != nil {
			return internal(c, err)
		}
		return c.JSON(fiber.Map{"items": items, "settings": settings})
	})
	o.Get("/feed/settings", func(c fiber.Ctx) error {
		s, err := d.Money.FeedSettings(c.Context(), auth.UserID(c))
		if err != nil {
			return internal(c, err)
		}
		return c.JSON(s)
	})
	o.Put("/feed/settings", func(c fiber.Ctx) error {
		var body struct {
			Visibility    string `json:"visibility"`
			ShowAmounts   bool   `json:"show_amounts"`
			AlertHelp     *bool  `json:"alert_friend_help"`
			AlertActivity *bool  `json:"alert_friend_activity"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return moneyError(c, err)
		}
		s, err := d.Money.SetFeedSettings(c.Context(), auth.UserID(c), body.Visibility, body.ShowAmounts, body.AlertHelp, body.AlertActivity)
		if err != nil {
			return moneyError(c, err)
		}
		return c.JSON(s)
	})
	o.Put("/feed/requests/:id", func(c fiber.Ctx) error {
		id, err := loanID(c, "id")
		if err != nil {
			return moneyError(c, err)
		}
		var body struct {
			Visibility string `json:"visibility"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return moneyError(c, err)
		}
		if err := d.Money.SetRequestFeed(c.Context(), auth.UserID(c), id, body.Visibility); err != nil {
			return moneyError(c, err)
		}
		return c.JSON(fiber.Map{"ok": true})
	})
	// Likes and comments (only on items the person can see).
	//	PUT    /api/onsave/feed/like              {item, liked, author_name}
	//	GET    /api/onsave/feed/comments?item=…
	//	POST   /api/onsave/feed/comments          {item, body, author_name}
	//	DELETE /api/onsave/feed/comments/:id
	o.Put("/feed/like", func(c fiber.Ctx) error {
		var body struct {
			Item       string `json:"item"`
			Liked      bool   `json:"liked"`
			AuthorName string `json:"author_name"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return moneyError(c, err)
		}
		user := auth.UserID(c)
		res, err := d.Money.SetLike(c.Context(), user, body.Item, body.Liked)
		if err != nil {
			return moneyError(c, err)
		}
		// A new like tells the people involved. Alerts share a tag per item, so a
		// newer like replaces the older one on their phone instead of piling up.
		if res.Fresh {
			who := strings.TrimSpace(body.AuthorName)
			if len([]rune(who)) > 80 {
				who = string([]rune(who)[:80])
			}
			for _, p := range res.Parts {
				if p == user {
					continue
				}
				d.Push.Notify(p, func(lang string) push.Message { return likeMessage(who, res.Item, lang) })
			}
		}
		return c.JSON(fiber.Map{"likes": res.Likes, "liked": res.Liked})
	})
	o.Get("/feed/comments", func(c fiber.Ctx) error {
		list, err := d.Money.Comments(c.Context(), auth.UserID(c), c.Query("item"))
		if err != nil {
			return moneyError(c, err)
		}
		return c.JSON(fiber.Map{"comments": list})
	})
	o.Post("/feed/comments", func(c fiber.Ctx) error {
		var body struct {
			Item       string `json:"item"`
			Body       string `json:"body"`
			AuthorName string `json:"author_name"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return moneyError(c, err)
		}
		user := auth.UserID(c)
		cm, parts, err := d.Money.AddComment(c.Context(), user, body.Item, body.AuthorName, body.Body)
		if err != nil {
			return moneyError(c, err)
		}
		for _, p := range parts {
			if p == user {
				continue
			}
			text, who := cm.Body, cm.Author
			d.Push.Notify(p, func(lang string) push.Message {
				name := who
				if name == "" {
					name = pick(lang, "Someone", "Quelqu'un")
				}
				title := pick(lang, name+" commented on your activity", name+" a commenté votre activité")
				if strings.HasPrefix(body.Item, "h:") {
					title = pick(lang, name+" commented on your help request", name+" a commenté votre demande d'aide")
				}
				return push.Message{
					Title: title,
					Body:  text,
					URL:   "/onsave/activity",
					Tag:   "feed-" + body.Item,
				}
			})
		}
		// A comment on a group event also tells the group's organizer.
		if strings.HasPrefix(body.Item, "g:") {
			if p := strings.Split(body.Item, ":"); len(p) == 5 {
				if gid, err := uuid.Parse(p[2]); err == nil {
					if owner, name, err := d.Money.GroupOwnerByID(c.Context(), gid); err == nil && owner != user && !slices.Contains(parts, owner) {
						text, who := cm.Body, cm.Author
						d.Push.Notify(owner, func(lang string) push.Message {
							if who == "" {
								who = pick(lang, "Someone", "Quelqu'un")
							}
							return push.Message{
								Title: pick(lang, who+" commented in "+name, who+" a commenté dans "+name),
								Body:  text,
								URL:   "/onsave/activity",
								Tag:   "feed-" + body.Item,
							}
						})
					}
				}
			}
		}
		return c.Status(fiber.StatusCreated).JSON(cm)
	})
	o.Delete("/feed/comments/:id", func(c fiber.Ctx) error {
		id, err := loanID(c, "id")
		if err != nil {
			return moneyError(c, err)
		}
		if err := d.Money.DeleteComment(c.Context(), auth.UserID(c), id); err != nil {
			return moneyError(c, err)
		}
		return c.JSON(fiber.Map{"ok": true})
	})
	// Help requests to friends.
	//	POST /api/onsave/help                    {owner_name, amount, currency, note}
	//	POST /api/onsave/help/:id/respond        {name}  → {token}: answer at /r/:token
	//	POST /api/onsave/help/:id/close
	o.Post("/help", func(c fiber.Ctx) error {
		var body money.NewHelpPost
		if err := decodeStrict(c, &body); err != nil {
			return moneyError(c, err)
		}
		p, tell, err := d.Money.CreateHelpPost(c.Context(), auth.UserID(c), body)
		if err != nil {
			return moneyError(c, err)
		}
		for _, f := range tell {
			d.Push.Notify(f, func(lang string) push.Message { return helpPostMessage(p, lang) })
		}
		return c.Status(fiber.StatusCreated).JSON(p)
	})
	o.Post("/help/:id/respond", func(c fiber.Ctx) error {
		id, err := loanID(c, "id")
		if err != nil {
			return moneyError(c, err)
		}
		var body struct {
			Name string `json:"name"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return moneyError(c, err)
		}
		token, err := d.Money.RespondHelpPost(c.Context(), auth.UserID(c), id, body.Name)
		if err != nil {
			return moneyError(c, err)
		}
		return c.JSON(fiber.Map{"token": token})
	})
	o.Post("/help/:id/close", func(c fiber.Ctx) error {
		id, err := loanID(c, "id")
		if err != nil {
			return moneyError(c, err)
		}
		if err := d.Money.CloseHelpPost(c.Context(), auth.UserID(c), id); err != nil {
			return moneyError(c, err)
		}
		return c.JSON(fiber.Map{"ok": true})
	})
	// Groups friends organize that are still getting ready (to ask to join).
	o.Get("/friend-groups", func(c fiber.Ctx) error {
		list, err := d.Money.FriendGroups(c.Context(), auth.UserID(c))
		if err != nil {
			return internal(c, err)
		}
		return c.JSON(fiber.Map{"groups": list})
	})
	o.Get("/activity", func(c fiber.Ctx) error {
		events, err := d.Money.Activity(c.Context(), auth.UserID(c), 60)
		if err != nil {
			return internal(c, err)
		}
		return c.JSON(fiber.Map{"events": events})
	})
}

// likeMessage: "Carol liked your activity", with what it was about.
func likeMessage(who string, it *money.FeedItem, lang string) push.Message {
	if who == "" {
		who = pick(lang, "Someone", "Quelqu'un")
	}
	body := pick(lang, "Tap to see it.", "Touchez pour voir.")
	switch {
	case it.Note != "":
		body = it.Note
	case it.Group && it.GroupName != "":
		body = it.GroupName
	}
	return push.Message{
		Title: pick(lang, who+" liked your activity", who+" a aimé votre activité"),
		Body:  body,
		URL:   "/onsave/activity",
		Tag:   "like-" + it.ID,
	}
}

// helpPostMessage: "Aimé is asking friends for help", with the amount and note.
func helpPostMessage(p *money.HelpPost, lang string) push.Message {
	body := amountText(p.AmountCents, p.Currency, lang)
	if p.Note != "" {
		body += " · " + p.Note
	}
	return push.Message{
		Title: pick(lang, p.OwnerName+" is asking friends for help", p.OwnerName+" demande de l'aide à ses amis"),
		Body:  body,
		URL:   "/onsave/activity",
		Tag:   "help-" + p.ID.String(),
	}
}

// notifyFriendActivity tells friends who turned on activity alerts about an
// item that just became visible, worded as each of them may see it. It runs
// in the background so the person acting doesn't wait.
func notifyFriendActivity(d Deps, itemID string, involved ...string) {
	if d.Push == nil || !d.Push.Enabled() {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		alerts, err := d.Money.FriendActivityAlerts(ctx, itemID, involved...)
		if err != nil {
			return
		}
		for u, it := range alerts {
			it := it
			d.Push.Notify(u, func(lang string) push.Message { return activityMessage(it, lang) })
		}
	}()
}

func activityMessage(it *money.FeedItem, lang string) push.Message {
	name := func(n string, hidden, first bool) string {
		if hidden || n == "" {
			if first {
				return pick(lang, "Someone", "Quelqu'un")
			}
			return pick(lang, "someone", "quelqu'un")
		}
		return n
	}
	who, with := it.Who, it.With
	var title string
	switch it.Kind {
	case "borrow":
		title = pick(lang, name(who, it.WhoHidden, true)+" borrowed from "+name(with, it.WithHidden, false),
			name(who, it.WhoHidden, true)+" a emprunté à "+name(with, it.WithHidden, false))
	case "help":
		title = pick(lang, name(with, it.WithHidden, true)+" helped "+name(who, it.WhoHidden, false),
			name(with, it.WithHidden, true)+" a aidé "+name(who, it.WhoHidden, false))
	case "owed":
		title = pick(lang, name(with, it.WithHidden, true)+" paid "+name(who, it.WhoHidden, false),
			name(with, it.WithHidden, true)+" a payé "+name(who, it.WhoHidden, false))
	case "gift":
		title = pick(lang, name(who, it.WhoHidden, true)+" gave money to "+name(with, it.WithHidden, false),
			name(who, it.WhoHidden, true)+" a donné de l'argent à "+name(with, it.WithHidden, false))
	case "repaid":
		title = pick(lang, name(who, it.WhoHidden, true)+" repaid "+name(with, it.WithHidden, false),
			name(who, it.WhoHidden, true)+" a remboursé "+name(with, it.WithHidden, false))
	default:
		title = pick(lang, "New activity from your friends", "Nouvelle activité de vos amis")
	}
	body := it.Note
	if body == "" {
		body = pick(lang, "Tap to see it.", "Touchez pour voir.")
	}
	return push.Message{Title: title, Body: body, URL: "/onsave/activity", Tag: "friend-" + it.ID}
}

// notifyJoined tells the organizer that someone joined their group, or asks
// to (not when the organizer is the one joining).
func notifyJoined(ctx context.Context, d Deps, token, name, joiner string, asking bool) {
	owner, id, group, members, err := d.Money.GroupOwner(ctx, token)
	if err != nil || owner == "" || owner == joiner {
		return
	}
	name = strings.TrimSpace(name)
	n := strconv.Itoa(members)
	d.Push.Notify(owner, func(lang string) push.Message {
		who := name
		if who == "" {
			who = pick(lang, "Someone", "Quelqu'un")
		}
		if asking {
			return push.Message{
				Title: pick(lang, who+" asks to join "+group, who+" demande à rejoindre "+group),
				Body:  pick(lang, "Tap to accept or decline.", "Touchez pour accepter ou refuser."),
				URL:   "/onsave/groups/" + id.String(),
				Tag:   "joinreq-" + id.String(),
			}
		}
		return push.Message{
			Title: pick(lang, who+" joined "+group, who+" a rejoint "+group),
			Body:  pick(lang, n+" members now. Tap to see the payout order.", n+" membres maintenant. Touchez pour voir l'ordre des tours."),
			URL:   "/onsave/groups/" + id.String(),
			Tag:   "join-" + id.String(),
		}
	})
}
