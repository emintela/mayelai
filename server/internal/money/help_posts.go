package money

// Help requests to friends. Someone asks everyone they're connected with
// (same group, or a request between them) for help with an amount. It shows
// in those friends' feeds with the owner's name (they chose to ask), the goal
// and what was raised. A friend who taps "Help" gets their own help request
// from the owner, linked to the post, and answers it the usual way: give,
// offer another amount, or lend (with or without interest).

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const maxOpenHelpPosts = 3

type HelpPost struct {
	ID          uuid.UUID `json:"id"`
	OwnerName   string    `json:"owner_name"`
	AmountCents int64     `json:"amount_cents"`
	Currency    string    `json:"currency"`
	Note        string    `json:"note"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
}

type NewHelpPost struct {
	OwnerName string `json:"owner_name"`
	Amount    string `json:"amount"`
	Currency  string `json:"currency"`
	Note      string `json:"note"`
}

// Connections lists the accounts the person is connected with.
func (s *Store) Connections(ctx context.Context, user string) ([]string, error) {
	rows, err := s.pool.Query(ctx, `WITH `+feedConnections+` SELECT DISTINCT uid FROM conn WHERE uid <> $1`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) connected(ctx context.Context, a, b string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `WITH `+feedConnections+` SELECT EXISTS (SELECT 1 FROM conn WHERE uid = $2)`, a, b).Scan(&ok)
	return ok, err
}

// CreateHelpPost posts a help request to the person's friends. It returns the
// post and the friends who want to be told.
func (s *Store) CreateHelpPost(ctx context.Context, user string, n NewHelpPost) (*HelpPost, []string, error) {
	name, err := cleanText(n.OwnerName, 80, "Your name")
	if err != nil {
		return nil, nil, err
	}
	if name == "" {
		return nil, nil, invalid("Add your name so friends know who's asking.")
	}
	note, err := cleanText(n.Note, 300, "Note")
	if err != nil {
		return nil, nil, err
	}
	currency := strings.ToUpper(strings.TrimSpace(n.Currency))
	if !Currencies[currency] {
		return nil, nil, invalid("Currency must be USD, EUR or CAD.")
	}
	cents, err := ParseAmount(n.Amount)
	if err != nil {
		return nil, nil, err
	}
	var open int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM onsave_help_posts WHERE owner_id = $1 AND status = 'open'`, user).Scan(&open); err != nil {
		return nil, nil, err
	}
	if open >= maxOpenHelpPosts {
		return nil, nil, invalid("You already have %d open help requests. Close one first.", maxOpenHelpPosts)
	}
	p := HelpPost{OwnerName: name, AmountCents: cents, Currency: currency, Note: note, Status: "open"}
	err = s.pool.QueryRow(ctx, `INSERT INTO onsave_help_posts (owner_id, owner_name, amount_cents, currency, note)
		VALUES ($1, $2, $3, $4, $5) RETURNING id, created_at`, user, name, cents, currency, note).Scan(&p.ID, &p.CreatedAt)
	if err != nil {
		return nil, nil, err
	}
	friends, err := s.Connections(ctx, user)
	if err != nil {
		return nil, nil, err
	}
	ids := map[string]bool{}
	for _, f := range friends {
		ids[f] = true
	}
	settings, err := s.feedSettingsFor(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	tell := []string{}
	for _, f := range friends {
		if settings[f].AlertHelp {
			tell = append(tell, f)
		}
	}
	return &p, tell, nil
}

// RespondHelpPost gives the friend their own help request for the post (the
// same one if they already have it) and returns its share token.
func (s *Store) RespondHelpPost(ctx context.Context, user string, id uuid.UUID, name string) (string, error) {
	var ownerID, ownerName, currency, note, status string
	var goal int64
	err := s.pool.QueryRow(ctx, `SELECT owner_id, owner_name, amount_cents, currency, note, status FROM onsave_help_posts WHERE id = $1`, id).
		Scan(&ownerID, &ownerName, &goal, &currency, &note, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if ownerID == user {
		return "", ErrNotFound
	}
	ok, err := s.connected(ctx, user, ownerID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", ErrNotFound
	}
	var token string
	err = s.pool.QueryRow(ctx, `SELECT share_token FROM money_requests WHERE help_post_id = $1 AND counterparty_user_id = $2`, id, user).Scan(&token)
	if err == nil {
		return token, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if status != "open" {
		return "", ErrState
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Friend"
	}
	if len([]rune(name)) > 80 {
		name = string([]rune(name)[:80])
	}
	var raised int64
	if err := s.pool.QueryRow(ctx, `SELECT COALESCE(sum(COALESCE(counter_amount_cents, amount_cents)), 0) FROM money_requests
		WHERE help_post_id = $1 AND status IN ('sent', 'received')`, id).Scan(&raised); err != nil {
		return "", err
	}
	ask := goal - raised
	if ask <= 0 {
		ask = goal
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO money_requests (owner_id, owner_name, kind, counterparty_name, counterparty_user_id, amount_cents, currency,
			note, status, share_token, help_post_id)
		VALUES ($1, $2, 'help', $3, $4, $5, $6, $7, 'pending', $8, $9)
		ON CONFLICT (help_post_id, counterparty_user_id) WHERE help_post_id IS NOT NULL DO NOTHING`,
		ownerID, ownerName, name, user, ask, currency, note, newToken(), id)
	if err != nil {
		return "", err
	}
	err = s.pool.QueryRow(ctx, `SELECT share_token FROM money_requests WHERE help_post_id = $1 AND counterparty_user_id = $2`, id, user).Scan(&token)
	return token, err
}

// CloseHelpPost: the owner stops asking.
func (s *Store) CloseHelpPost(ctx context.Context, user string, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `UPDATE onsave_help_posts SET status = 'closed', closed_at = now()
		WHERE id = $1 AND owner_id = $2 AND status = 'open'`, id, user)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	var owner string
	if err := s.pool.QueryRow(ctx, `SELECT owner_id FROM onsave_help_posts WHERE id = $1`, id).Scan(&owner); err != nil || owner != user {
		return ErrNotFound
	}
	return ErrState
}

// feedHelpPosts: the person's own posts and their friends' posts. The second
// list holds each post's owner.
func (s *Store) feedHelpPosts(ctx context.Context, user string, limit int, only *uuid.UUID) ([]FeedItem, []string, error) {
	rows, err := s.pool.Query(ctx, `
		WITH `+feedConnections+`
		SELECT p.id, p.owner_id, p.owner_name, p.amount_cents, p.currency, p.note, p.status, p.created_at,
			COALESCE((SELECT sum(COALESCE(r.counter_amount_cents, r.amount_cents)) FROM money_requests r
				WHERE r.help_post_id = p.id AND r.status IN ('sent', 'received')), 0),
			(SELECT count(*) FROM money_requests r WHERE r.help_post_id = p.id AND r.status IN ('sent', 'received')),
			COALESCE((SELECT r.share_token FROM money_requests r WHERE r.help_post_id = p.id AND r.counterparty_user_id = $1), '')
		FROM onsave_help_posts p
		WHERE ($3::uuid IS NULL OR p.id = $3) AND (p.owner_id = $1 OR p.owner_id IN (SELECT uid FROM conn))
		ORDER BY p.created_at DESC LIMIT $2`, user, limit, only)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	items, owners := []FeedItem{}, []string{}
	for rows.Next() {
		var it FeedItem
		var id uuid.UUID
		var owner, status, token string
		var goal, raised int64
		if err := rows.Scan(&id, &owner, &it.Who, &goal, &it.Currency, &it.Note, &status, &it.At, &raised, &it.Helpers, &token); err != nil {
			return nil, nil, err
		}
		pid := id
		it.ID, it.Kind, it.HelpPostID = "h:"+id.String(), "help_post", &pid
		it.AmountCents, it.RaisedCents = &goal, &raised
		it.Open = status == "open"
		it.Status = status
		it.WhoYou = owner == user
		it.Mine = it.WhoYou
		if token != "" {
			it.Link = "/r/" + token
		}
		items = append(items, it)
		owners = append(owners, owner)
	}
	return items, owners, rows.Err()
}

// FriendActivityAlerts finds, for a newly visible item, the friends of the
// people involved who want activity alerts and can see it, with the item as
// each of them sees it.
func (s *Store) FriendActivityAlerts(ctx context.Context, itemID string, involved ...string) (map[string]*FeedItem, error) {
	ids := map[string]bool{}
	for _, u := range involved {
		if u == "" {
			continue
		}
		friends, err := s.Connections(ctx, u)
		if err != nil {
			return nil, err
		}
		for _, f := range friends {
			ids[f] = true
		}
	}
	for _, u := range involved {
		delete(ids, u)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	settings, err := s.feedSettingsFor(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := map[string]*FeedItem{}
	for u := range ids {
		if !settings[u].AlertActivity {
			continue
		}
		it, _, err := s.FindFeedItem(ctx, u, itemID)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !it.Mine {
			out[u] = it
		}
	}
	return out, nil
}

// RequestForLoan returns the borrow request a loan came from, if any.
func (s *Store) RequestForLoan(ctx context.Context, loanID uuid.UUID) (*Request, error) {
	return scanRequest(s.pool.QueryRow(ctx, `SELECT `+reqCols+` FROM money_requests WHERE loan_id = $1 LIMIT 1`, loanID))
}

// FriendGroup is a likelemba a friend organizes that's still getting ready,
// so the person can ask to join through its invite link.
type FriendGroup struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	OwnerName   string    `json:"owner_name"`
	AmountCents int64     `json:"amount_cents"`
	Currency    string    `json:"currency"`
	Frequency   string    `json:"frequency"`
	MemberCount int       `json:"member_count"`
	ShareToken  string    `json:"share_token"`
	CreatedAt   time.Time `json:"created_at"`
}

// FriendGroups lists groups getting ready that the person's friends organize
// and the person isn't in. Left out: groups whose organizer turned off
// "friends can see it", and organizers who chose "Only me".
func (s *Store) FriendGroups(ctx context.Context, user string) ([]FriendGroup, error) {
	rows, err := s.pool.Query(ctx, `
		WITH `+feedConnections+`
		SELECT g.id, g.name, g.owner_name, g.amount_cents, g.currency, g.frequency,
			(SELECT count(*) FROM money_group_members m WHERE m.group_id = g.id), g.share_token, g.created_at, g.owner_id
		FROM money_groups g
		WHERE g.status = 'forming' AND g.friends_can_see AND g.owner_id <> $1 AND g.owner_id IN (SELECT uid FROM conn)
			AND NOT `+myGroupWhere+`
		ORDER BY g.created_at DESC LIMIT 30`, user)
	if err != nil {
		return nil, err
	}
	type row struct {
		g     FriendGroup
		owner string
	}
	list := []row{}
	owners := map[string]bool{}
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.g.ID, &r.g.Name, &r.g.OwnerName, &r.g.AmountCents, &r.g.Currency, &r.g.Frequency,
			&r.g.MemberCount, &r.g.ShareToken, &r.g.CreatedAt, &r.owner); err != nil {
			rows.Close()
			return nil, err
		}
		owners[r.owner] = true
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	settings, err := s.feedSettingsFor(ctx, owners)
	if err != nil {
		return nil, err
	}
	out := []FriendGroup{}
	for _, r := range list {
		if settings[r.owner].Visibility == "private" {
			continue
		}
		out = append(out, r.g)
	}
	return out, nil
}
