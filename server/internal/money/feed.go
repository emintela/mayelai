package money

// Activity feed: one Venmo-style list of money moments (requests, loans,
// gifts, help, likelemba rounds) for the person and the people they're
// connected with: members of their groups and people they've exchanged
// requests with.
//
// Privacy is applied here, on the server, so hidden names, amounts and notes
// never leave it:
//   - People involved in an item always see all of it.
//   - Everyone else sees a request only once money moved (sent or received),
//     and each side appears as they chose: name shown (everyone), "Someone"
//     (hide_name) or not at all (private: the item is dropped).
//   - A person without an account is always "Someone" to others.
//   - Amounts show to others only when every side allows it; notes only when
//     both sides show their name.
//   - Group events are seen by group members only; members with an account
//     follow their own setting.

import (
	"context"
	"sort"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const defaultFeedVisibility = "hide_name"

var FeedVisibilities = map[string]bool{"everyone": true, "hide_name": true, "private": true}

type FeedSettings struct {
	Visibility  string `json:"visibility"`
	ShowAmounts bool   `json:"show_amounts"`
	// Alerts: friends asking for help (on by default), friends' other new activity (off).
	AlertHelp     bool `json:"alert_friend_help"`
	AlertActivity bool `json:"alert_friend_activity"`
	Chosen        bool `json:"chosen"` // the person saved a choice (otherwise the defaults apply)
}

func defaultFeedSettings() FeedSettings {
	return FeedSettings{Visibility: defaultFeedVisibility, AlertHelp: true}
}

const feedSettingsCols = `visibility, show_amounts, alert_friend_help, alert_friend_activity`

func (s *Store) FeedSettings(ctx context.Context, user string) (FeedSettings, error) {
	fs := defaultFeedSettings()
	err := s.pool.QueryRow(ctx, `SELECT `+feedSettingsCols+` FROM onsave_feed_settings WHERE user_id = $1`, user).
		Scan(&fs.Visibility, &fs.ShowAmounts, &fs.AlertHelp, &fs.AlertActivity)
	if err == pgx.ErrNoRows {
		return fs, nil
	}
	if err != nil {
		return fs, err
	}
	fs.Chosen = true
	return fs, nil
}

// SetFeedSettings saves the person's choices; a nil alert keeps its current value.
func (s *Store) SetFeedSettings(ctx context.Context, user, visibility string, showAmounts bool, alertHelp, alertActivity *bool) (FeedSettings, error) {
	if !FeedVisibilities[visibility] {
		return FeedSettings{}, invalid("Choose who can see your activity.")
	}
	fs, err := s.FeedSettings(ctx, user)
	if err != nil {
		return FeedSettings{}, err
	}
	fs.Visibility, fs.ShowAmounts, fs.Chosen = visibility, showAmounts, true
	if alertHelp != nil {
		fs.AlertHelp = *alertHelp
	}
	if alertActivity != nil {
		fs.AlertActivity = *alertActivity
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO onsave_feed_settings (user_id, `+feedSettingsCols+`) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (user_id) DO UPDATE SET visibility = $2, show_amounts = $3, alert_friend_help = $4,
			alert_friend_activity = $5, updated_at = now()`,
		user, fs.Visibility, fs.ShowAmounts, fs.AlertHelp, fs.AlertActivity)
	if err != nil {
		return FeedSettings{}, err
	}
	return fs, nil
}

// SetRequestFeed sets how the person appears on one request ("" = their setting).
func (s *Store) SetRequestFeed(ctx context.Context, user string, id uuid.UUID, visibility string) error {
	if visibility != "" && !FeedVisibilities[visibility] {
		return invalid("Choose who can see this.")
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE money_requests SET
			owner_feed = CASE WHEN owner_id = $1 THEN $3 ELSE owner_feed END,
			counterparty_feed = CASE WHEN owner_id <> $1 AND counterparty_user_id = $1 THEN $3 ELSE counterparty_feed END,
			updated_at = updated_at
		WHERE id = $2 AND (owner_id = $1 OR counterparty_user_id = $1)`, user, id, visibility)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// FeedItem is one line of the feed. Who/With are the two sides; an empty name
// with *Hidden set means "Someone". For requests, Who is the person who made
// it and With the other person; the app words the sentence from Kind+Done.
type FeedItem struct {
	ID          string     `json:"id"`
	Kind        string     `json:"kind"` // borrow, help, owed, gift, repaid | joined, paid, payout | help_post
	Done        bool       `json:"done"` // requests: money moved
	Status      string     `json:"status,omitempty"`
	Who         string     `json:"who"`
	WhoYou      bool       `json:"who_you"`
	WhoHidden   bool       `json:"who_hidden"`
	With        string     `json:"with,omitempty"`
	WithYou     bool       `json:"with_you"`
	WithHidden  bool       `json:"with_hidden"`
	GroupID     *uuid.UUID `json:"group_id,omitempty"`
	GroupName   string     `json:"group_name,omitempty"`
	Round       *int       `json:"round,omitempty"`
	Note        string     `json:"note,omitempty"`
	AmountCents *int64     `json:"amount_cents,omitempty"`
	Currency    string     `json:"currency"`
	Mine        bool       `json:"mine"`  // you're involved
	Group       bool       `json:"group"` // a likelemba event
	NeedsYou    bool       `json:"needs_you"`
	Link        string     `json:"link,omitempty"`
	RequestID   *uuid.UUID `json:"request_id,omitempty"` // yours to set privacy on
	Privacy     string     `json:"privacy,omitempty"`    // how you appear on it to others
	PrivacyOwn  bool       `json:"privacy_own"`          // set on this item (not your default)
	// Help requests to friends (kind "help_post").
	HelpPostID  *uuid.UUID `json:"help_post_id,omitempty"`
	RaisedCents *int64     `json:"raised_cents,omitempty"`
	Helpers     int        `json:"helpers,omitempty"`
	Open        bool       `json:"open,omitempty"`
	Likes       int        `json:"likes"`
	Liked       bool       `json:"liked"` // you liked it
	Comments    int        `json:"comments"`
	At          time.Time  `json:"at"`
}

var FeedFilters = map[string]bool{"all": true, "friends": true, "groups": true, "mine": true}

// extraRow lets scanRequest read the request columns plus a few more.
type extraRow struct {
	pgx.Row
	extra []any
}

func (r extraRow) Scan(dest ...any) error { return r.Row.Scan(append(dest, r.extra...)...) }

type feedReq struct {
	r                 *Request
	ownerFeed, cpFeed string
	loanStatus        *string
	loanClosed        *time.Time
}

// Feed returns the newest items for the person, privacy applied, with their
// likes and comments counts.
func (s *Store) Feed(ctx context.Context, user, filter string, limit int) ([]FeedItem, error) {
	if !FeedFilters[filter] {
		filter = "all"
	}
	out, _, err := s.visibleItems(ctx, user, limit, feedOnly{})
	if err != nil {
		return nil, err
	}
	kept := out[:0]
	for _, it := range out {
		switch filter {
		case "friends":
			if it.Group || it.Mine {
				continue
			}
		case "groups":
			if !it.Group {
				continue
			}
		case "mine":
			if !it.Mine {
				continue
			}
		}
		kept = append(kept, it)
	}
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].At.After(kept[j].At) })
	if len(kept) > limit {
		kept = kept[:limit]
	}
	if err := s.attachSocial(ctx, user, kept); err != nil {
		return nil, err
	}
	return kept, nil
}

// visibleItems builds the items the person may see, optionally for one request
// or one group only. parts maps each item to the accounts involved in it.
func (s *Store) visibleItems(ctx context.Context, user string, limit int, only feedOnly) ([]FeedItem, map[string][]string, error) {
	var reqs []feedReq
	var groupItems, helpItems []FeedItem
	var groupUsers, helpOwners []string
	var err error
	all := only.req == nil && only.group == nil && only.help == nil
	if all || only.req != nil {
		if reqs, err = s.feedRequests(ctx, user, limit, only.req); err != nil {
			return nil, nil, err
		}
	}
	if all || only.group != nil {
		if groupItems, groupUsers, err = s.feedGroupEvents(ctx, user, limit, only.group); err != nil {
			return nil, nil, err
		}
	}
	if all || only.help != nil {
		if helpItems, helpOwners, err = s.feedHelpPosts(ctx, user, limit, only.help); err != nil {
			return nil, nil, err
		}
	}

	ids := map[string]bool{user: true}
	for _, q := range reqs {
		ids[q.r.ownerID] = true
		if q.r.counterpartyUserID != "" {
			ids[q.r.counterpartyUserID] = true
		}
	}
	for _, u := range groupUsers {
		if u != "" {
			ids[u] = true
		}
	}
	settings, err := s.feedSettingsFor(ctx, ids)
	if err != nil {
		return nil, nil, err
	}

	out := []FeedItem{}
	parts := map[string][]string{}
	for _, q := range reqs {
		involved := []string{q.r.ownerID}
		if q.r.counterpartyUserID != "" && q.r.counterpartyUserID != q.r.ownerID {
			involved = append(involved, q.r.counterpartyUserID)
		}
		for _, it := range requestItems(q, user, settings) {
			parts[it.ID] = involved
			out = append(out, it)
		}
	}
	for i, it := range groupItems {
		u := groupUsers[i]
		if !it.WhoYou && u != "" {
			switch settings[u].Visibility {
			case "private":
				continue
			case "hide_name":
				it.Who, it.WhoHidden = "", true
			}
		}
		if u != "" {
			parts[it.ID] = []string{u}
		}
		out = append(out, it)
	}
	for i, it := range helpItems {
		parts[it.ID] = []string{helpOwners[i]}
		out = append(out, it)
	}
	return out, parts, nil
}

// feedOnly narrows visibleItems to one request, group or help request.
type feedOnly struct{ req, group, help *uuid.UUID }

func (s *Store) feedSettingsFor(ctx context.Context, ids map[string]bool) (map[string]FeedSettings, error) {
	list := make([]string, 0, len(ids))
	out := make(map[string]FeedSettings, len(ids))
	for id := range ids {
		list = append(list, id)
		out[id] = defaultFeedSettings()
	}
	rows, err := s.pool.Query(ctx, `SELECT user_id, `+feedSettingsCols+` FROM onsave_feed_settings WHERE user_id = ANY($1)`, list)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		fs := FeedSettings{Chosen: true}
		if err := rows.Scan(&id, &fs.Visibility, &fs.ShowAmounts, &fs.AlertHelp, &fs.AlertActivity); err != nil {
			return nil, err
		}
		out[id] = fs
	}
	return out, rows.Err()
}

// People the person is connected with: same group (member or organizer), or a
// request between them.
const feedConnections = `
	conn AS (
		SELECT m2.user_id AS uid FROM money_group_members m1
			JOIN money_group_members m2 ON m2.group_id = m1.group_id
			WHERE m1.user_id = $1 AND m2.user_id IS NOT NULL
		UNION SELECT g.owner_id FROM money_groups g JOIN money_group_members m ON m.group_id = g.id WHERE m.user_id = $1
		UNION SELECT m.user_id FROM money_groups g JOIN money_group_members m ON m.group_id = g.id
			WHERE g.owner_id = $1 AND m.user_id IS NOT NULL
		UNION SELECT counterparty_user_id FROM money_requests WHERE owner_id = $1 AND counterparty_user_id IS NOT NULL
		UNION SELECT owner_id FROM money_requests WHERE counterparty_user_id = $1
	)`

func (s *Store) feedRequests(ctx context.Context, user string, limit int, only *uuid.UUID) ([]feedReq, error) {
	rows, err := s.pool.Query(ctx, `
		WITH `+feedConnections+`
		SELECT `+reqCols+`, owner_feed, counterparty_feed,
			(SELECT l.status FROM money_loans l WHERE l.id = money_requests.loan_id),
			(SELECT l.closed_at FROM money_loans l WHERE l.id = money_requests.loan_id)
		FROM money_requests
		WHERE status <> 'cancelled' AND ($3::uuid IS NULL OR id = $3) AND (
			owner_id = $1 OR counterparty_user_id = $1
			OR (status IN ('sent', 'received') AND (
				owner_id IN (SELECT uid FROM conn) OR counterparty_user_id IN (SELECT uid FROM conn)))
		)
		ORDER BY updated_at DESC LIMIT $2`, user, limit, only)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []feedReq{}
	for rows.Next() {
		var q feedReq
		r, err := scanRequest(extraRow{rows, []any{&q.ownerFeed, &q.cpFeed, &q.loanStatus, &q.loanClosed}})
		if err != nil {
			return nil, err
		}
		q.r = r
		out = append(out, q)
	}
	return out, rows.Err()
}

func effective(override string, fs FeedSettings) string {
	if override != "" {
		return override
	}
	return fs.Visibility
}

// requestItems turns one request into its feed item (and a "repaid" item once
// a borrow request's loan is paid off), as the viewer may see them.
func requestItems(q feedReq, viewer string, settings map[string]FeedSettings) []FeedItem {
	r := q.r
	owner, cp := r.ownerID, r.counterpartyUserID
	isOwner, isCp := owner == viewer, cp != "" && cp == viewer && owner != viewer
	done := r.Status == "sent" || r.Status == "received"
	amount := r.AmountCents
	if r.CounterAmountCents != nil && r.Status != "pending" && r.Status != "countered" && r.Status != "declined" {
		amount = *r.CounterAmountCents
	}
	at := r.UpdatedAt
	if done {
		switch {
		case r.ReceivedAt != nil:
			at = *r.ReceivedAt
		case r.SentAt != nil:
			at = *r.SentAt
		}
	}

	base := FeedItem{
		ID: "r:" + r.ID.String(), Kind: r.Kind, Done: done, Currency: r.Currency, At: at,
		Who: r.OwnerName, With: r.CounterpartyName, WhoYou: isOwner, WithYou: isCp,
	}
	if base.Who == "" {
		base.WhoHidden = true
	}

	var items []FeedItem
	if isOwner || isCp {
		it := base
		it.Mine, it.Status, it.Note = true, r.Status, r.Note
		a := amount
		it.AmountCents = &a
		id := r.ID
		it.RequestID = &id
		if isOwner {
			it.Link = "/onsave/money/requests/" + r.ID.String()
			it.NeedsYou = r.Status == "countered" || (r.Status == "sent" && r.OwnerReceives())
			it.Privacy, it.PrivacyOwn = effective(q.ownerFeed, settings[viewer]), q.ownerFeed != ""
		} else {
			it.Link = "/r/" + r.ShareToken
			if r.Kind == "gift" {
				it.NeedsYou = r.Status == "sent"
			} else {
				it.NeedsYou = r.Status == "pending" || r.Status == "accepted"
			}
			it.Privacy, it.PrivacyOwn = effective(q.cpFeed, settings[viewer]), q.cpFeed != ""
		}
		items = append(items, it)
		if r.Kind == "borrow" && q.loanStatus != nil && *q.loanStatus == "paid" && q.loanClosed != nil {
			rep := it
			rep.ID, rep.Kind, rep.Done, rep.At, rep.NeedsYou, rep.Note = "l:"+r.ID.String(), "repaid", true, *q.loanClosed, false, ""
			items = append(items, rep)
		}
		return items
	}

	// Someone else's request.
	if !done {
		return nil
	}
	ownerVis := effective(q.ownerFeed, settings[owner])
	cpVis, cpAmounts := "hide_name", true // no account: always "Someone"
	if cp != "" {
		cpVis, cpAmounts = effective(q.cpFeed, settings[cp]), settings[cp].ShowAmounts
	}
	if ownerVis == "private" || cpVis == "private" {
		return nil
	}
	it := base
	if ownerVis == "hide_name" {
		it.Who, it.WhoHidden = "", true
	}
	if cpVis == "hide_name" {
		it.With, it.WithHidden = "", true
	}
	if it.WhoHidden && it.WithHidden {
		return nil // "Someone … someone" says nothing
	}
	if settings[owner].ShowAmounts && cpAmounts {
		a := amount
		it.AmountCents = &a
	}
	if !it.WhoHidden && !it.WithHidden {
		it.Note = r.Note
	}
	items = append(items, it)
	if r.Kind == "borrow" && q.loanStatus != nil && *q.loanStatus == "paid" && q.loanClosed != nil {
		rep := it
		rep.ID, rep.Kind, rep.At, rep.Note = "l:"+r.ID.String(), "repaid", *q.loanClosed, ""
		items = append(items, rep)
	}
	return items
}

// feedGroupEvents: joins, confirmed contributions and payouts in the person's
// groups. The second list holds each event's member account ("" if none).
func (s *Store) feedGroupEvents(ctx context.Context, user string, limit int, only *uuid.UUID) ([]FeedItem, []string, error) {
	rows, err := s.pool.Query(ctx, `
		WITH mine AS (
			SELECT g.id, g.name, g.currency, g.amount_cents,
				(SELECT count(*) FROM money_group_members c WHERE c.group_id = g.id) AS n
			FROM money_groups g WHERE `+myGroupWhere+` AND ($3::uuid IS NULL OR g.id = $3)
		)
		SELECT kind, gid, gname, mid, who, uid, round, cents, currency, at FROM (
			SELECT 'joined' AS kind, mine.id AS gid, mine.name AS gname, m.id AS mid, m.name AS who, COALESCE(m.user_id, '') AS uid,
				NULL::int AS round, 0::bigint AS cents, mine.currency, m.created_at AS at
			FROM money_group_members m JOIN mine ON mine.id = m.group_id
			UNION ALL
			SELECT 'paid', mine.id, mine.name, m.id, m.name, COALESCE(m.user_id, ''), p.round, mine.amount_cents, mine.currency, p.received_at
			FROM money_group_payments p JOIN money_group_members m ON m.id = p.member_id JOIN mine ON mine.id = p.group_id
			WHERE p.received_at IS NOT NULL
			UNION ALL
			SELECT 'payout', mine.id, mine.name, m.id, m.name, COALESCE(m.user_id, ''), po.round, mine.amount_cents * mine.n, mine.currency, po.paid_at
			FROM money_group_payouts po JOIN mine ON mine.id = po.group_id
			JOIN money_group_members m ON m.group_id = po.group_id AND m.position = po.round
		) e ORDER BY at DESC LIMIT $2`, user, limit, only)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	items, users := []FeedItem{}, []string{}
	for rows.Next() {
		var it FeedItem
		var gid, mid uuid.UUID
		var uid string
		var cents int64
		if err := rows.Scan(&it.Kind, &gid, &it.GroupName, &mid, &it.Who, &uid, &it.Round, &cents, &it.Currency, &it.At); err != nil {
			return nil, nil, err
		}
		round := 0
		if it.Round != nil {
			round = *it.Round
		}
		it.ID = "g:" + it.Kind + ":" + gid.String() + ":" + mid.String() + ":" + strconv.Itoa(round)
		it.GroupID = &gid
		it.Group, it.Done = true, true
		it.WhoYou = uid != "" && uid == user
		it.Mine = it.WhoYou
		it.Link = "/onsave/groups/" + gid.String()
		if cents > 0 {
			c := cents
			it.AmountCents = &c
		}
		items = append(items, it)
		users = append(users, uid)
	}
	return items, users, rows.Err()
}
