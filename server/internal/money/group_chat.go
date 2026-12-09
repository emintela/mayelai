package money

// Group chat. Only the organizer and members linked to an account can read or
// write; the author's name comes from the group (their member name, or the
// organizer's name), not from the client.

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	chatPage         = 50
	chatPerMinuteMax = 20
)

type ChatMessage struct {
	ID         uuid.UUID      `json:"id"`
	AuthorName string         `json:"author_name"`
	Mine       bool           `json:"mine"`
	Body       string         `json:"body"`
	CreatedAt  time.Time      `json:"created_at"`
	CanDelete  bool           `json:"can_delete"`
	Photo      *ChatPhoto     `json:"photo,omitempty"`
	Reactions  []ChatReaction `json:"reactions"`
	ReplyTo    *ChatQuote     `json:"reply_to,omitempty"`
	Pinned     bool           `json:"pinned"`
}

// ChatQuote is the message a reply answers, shown above it.
type ChatQuote struct {
	ID         uuid.UUID `json:"id"`
	AuthorName string    `json:"author_name"`
	Body       string    `json:"body"`
	Photo      bool      `json:"photo"`
}

type ChatPage struct {
	Messages  []ChatMessage `json:"messages"` // oldest first
	More      bool          `json:"more"`     // older messages exist
	Muted     bool          `json:"muted"`
	Pinned    []ChatQuote   `json:"pinned"` // newest pin first
	Organizer bool          `json:"organizer"`
}

// chatAccess checks the person is in the group (organizer or linked member)
// and returns the name they post under and whether they organize it.
func (s *Store) chatAccess(ctx context.Context, user string, id uuid.UUID) (name string, organizer bool, err error) {
	var owner, ownerName string
	err = s.pool.QueryRow(ctx, `SELECT owner_id, owner_name FROM money_groups WHERE id = $1`, id).Scan(&owner, &ownerName)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, ErrNotFound
	}
	if err != nil {
		return "", false, err
	}
	err = s.pool.QueryRow(ctx, `SELECT name FROM money_group_members WHERE group_id = $1 AND user_id = $2`, id, user).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		if owner != user {
			return "", false, ErrNotFound
		}
		name, err = ownerName, nil
	}
	if err != nil {
		return "", false, err
	}
	if name == "" {
		name = "Organizer"
	}
	return name, owner == user, nil
}

// Messages returns a page of the chat (the newest, or those before a time),
// and marks the chat read when it's the newest page.
func (s *Store) Messages(ctx context.Context, user string, id uuid.UUID, before *time.Time) (*ChatPage, error) {
	_, organizer, err := s.chatAccess(ctx, user, id)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT m.id, m.user_id, m.author_name, m.body, m.created_at, p.width, p.height,
			q.id, q.author_name, left(q.body, 160), EXISTS (SELECT 1 FROM money_group_photos qp WHERE qp.message_id = q.id),
			m.pinned_at IS NOT NULL
		FROM money_group_messages m LEFT JOIN money_group_photos p ON p.message_id = m.id
		LEFT JOIN money_group_messages q ON q.id = m.reply_to
		WHERE m.group_id = $1 AND ($2::timestamptz IS NULL OR m.created_at < $2)
		ORDER BY m.created_at DESC, m.id DESC LIMIT $3`, id, before, chatPage+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := &ChatPage{Messages: []ChatMessage{}, Organizer: organizer}
	for rows.Next() {
		var m ChatMessage
		var author string
		var w, h *int
		var qid *uuid.UUID
		var qAuthor, qBody *string
		var qPhoto *bool
		if err := rows.Scan(&m.ID, &author, &m.AuthorName, &m.Body, &m.CreatedAt, &w, &h, &qid, &qAuthor, &qBody, &qPhoto, &m.Pinned); err != nil {
			return nil, err
		}
		if qid != nil {
			m.ReplyTo = &ChatQuote{ID: *qid, AuthorName: *qAuthor, Body: *qBody, Photo: qPhoto != nil && *qPhoto}
		}
		if w != nil && h != nil {
			m.Photo = &ChatPhoto{Width: *w, Height: *h}
		}
		m.Mine = author == user
		m.CanDelete = m.Mine || organizer
		page.Messages = append(page.Messages, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(page.Messages) > chatPage {
		page.Messages, page.More = page.Messages[:chatPage], true
	}
	if page.Pinned, err = s.pinnedMessages(ctx, id); err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(page.Messages))
	for i, m := range page.Messages {
		ids[i] = m.ID
	}
	reacts, err := s.reactions(ctx, user, ids)
	if err != nil {
		return nil, err
	}
	for i := range page.Messages {
		page.Messages[i].Reactions = reacts[page.Messages[i].ID]
		if page.Messages[i].Reactions == nil {
			page.Messages[i].Reactions = []ChatReaction{}
		}
	}
	for i, j := 0, len(page.Messages)-1; i < j; i, j = i+1, j-1 {
		page.Messages[i], page.Messages[j] = page.Messages[j], page.Messages[i]
	}
	if before == nil {
		if err := s.pool.QueryRow(ctx, `INSERT INTO money_group_chat_reads (group_id, user_id) VALUES ($1, $2)
			ON CONFLICT (group_id, user_id) DO UPDATE SET last_read_at = now() RETURNING muted`, id, user).Scan(&page.Muted); err != nil {
			return nil, err
		}
	}
	return page, nil
}

// PostMessage adds a message. It returns it, the accounts to tell (in the
// group, not muted, not the author, not mentioned), the accounts it mentions
// with @Name (told even when muted), and the group's name.
// A photo (JPEG or PNG bytes) may come with or without text. replyTo answers
// an earlier message of the group; its author is returned in repliedTo (told
// even when muted, unless they wrote this message).
func (s *Store) PostMessage(ctx context.Context, user string, id uuid.UUID, body string, photo []byte, replyTo *uuid.UUID) (m *ChatMessage, tell, mentioned []string, repliedTo string, group string, err error) {
	body = strings.TrimSpace(body)
	if (body == "" && photo == nil) || utf8.RuneCountInString(body) > 1000 {
		return nil, nil, nil, "", "", invalid("Write a message of up to 1,000 characters.")
	}
	var clean []byte
	var pw, ph int
	if photo != nil {
		if clean, pw, ph, err = cleanPhoto(photo); err != nil {
			return nil, nil, nil, "", "", err
		}
	}
	name, _, err := s.chatAccess(ctx, user, id)
	if err != nil {
		return nil, nil, nil, "", "", err
	}
	var recent int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM money_group_messages WHERE group_id = $1 AND user_id = $2
		AND created_at > now() - interval '1 minute'`, id, user).Scan(&recent); err != nil {
		return nil, nil, nil, "", "", err
	}
	if recent >= chatPerMinuteMax {
		return nil, nil, nil, "", "", invalid("You're sending messages too fast. Wait a moment.")
	}
	m = &ChatMessage{AuthorName: name, Mine: true, Body: body, CanDelete: true, Reactions: []ChatReaction{}}
	if replyTo != nil {
		var q ChatQuote
		var qUser string
		err := s.pool.QueryRow(ctx, `SELECT m.id, m.author_name, left(m.body, 160), m.user_id,
				EXISTS (SELECT 1 FROM money_group_photos p WHERE p.message_id = m.id)
			FROM money_group_messages m WHERE m.id = $1 AND m.group_id = $2`, *replyTo, id).Scan(&q.ID, &q.AuthorName, &q.Body, &qUser, &q.Photo)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, nil, "", "", invalid("The message you're replying to was deleted.")
		}
		if err != nil {
			return nil, nil, nil, "", "", err
		}
		m.ReplyTo = &q
		if qUser != user {
			repliedTo = qUser
		}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, nil, nil, "", "", err
	}
	defer tx.Rollback(ctx)
	if err := tx.QueryRow(ctx, `INSERT INTO money_group_messages (group_id, user_id, author_name, body, reply_to) VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at`, id, user, name, body, replyTo).Scan(&m.ID, &m.CreatedAt); err != nil {
		return nil, nil, nil, "", "", err
	}
	if clean != nil {
		if _, err := tx.Exec(ctx, `INSERT INTO money_group_photos (message_id, group_id, data, width, height) VALUES ($1, $2, $3, $4, $5)`,
			m.ID, id, clean, pw, ph); err != nil {
			return nil, nil, nil, "", "", err
		}
		m.Photo = &ChatPhoto{Width: pw, Height: ph}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, nil, "", "", err
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO money_group_chat_reads (group_id, user_id) VALUES ($1, $2)
		ON CONFLICT (group_id, user_id) DO UPDATE SET last_read_at = now()`, id, user); err != nil {
		return nil, nil, nil, "", "", err
	}
	// Everyone in the chat with their name (member name first, else the organizer's).
	rows, err := s.pool.Query(ctx, `
		SELECT x.u, x.name, COALESCE(r.muted, false) FROM (
			SELECT DISTINCT ON (u) u, name FROM (
				SELECT user_id AS u, name, 0 AS pri FROM money_group_members WHERE group_id = $1 AND user_id IS NOT NULL
				UNION ALL SELECT owner_id, owner_name, 1 FROM money_groups WHERE id = $1
			) y ORDER BY u, pri
		) x
		LEFT JOIN money_group_chat_reads r ON r.group_id = $1 AND r.user_id = x.u
		WHERE x.u <> $2`, id, user)
	if err != nil {
		return nil, nil, nil, "", "", err
	}
	type person struct {
		user, name string
		muted      bool
	}
	var people []person
	for rows.Next() {
		var p person
		if err := rows.Scan(&p.user, &p.name, &p.muted); err != nil {
			rows.Close()
			return nil, nil, nil, "", "", err
		}
		people = append(people, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, nil, "", "", err
	}
	// First names count as a mention only when nobody else in the chat shares them.
	firsts := map[string]int{}
	firsts[strings.ToLower(firstWord(name))]++
	for _, p := range people {
		firsts[strings.ToLower(firstWord(p.name))]++
	}
	tell, mentioned = []string{}, []string{}
	inChat := false
	for _, p := range people {
		inChat = inChat || p.user == repliedTo
	}
	if !inChat {
		repliedTo = "" // they're no longer in the group
	}
	for _, p := range people {
		first := firstWord(p.name)
		switch {
		case p.user == repliedTo:
			// Told once, as a reply (even if they're also mentioned).
		case mentions(body, p.name) || (first != p.name && firsts[strings.ToLower(first)] == 1 && mentions(body, first)):
			mentioned = append(mentioned, p.user)
		case !p.muted:
			tell = append(tell, p.user)
		}
	}
	if err := s.pool.QueryRow(ctx, `SELECT name FROM money_groups WHERE id = $1`, id).Scan(&group); err != nil {
		return nil, nil, nil, "", "", err
	}
	return m, tell, mentioned, repliedTo, group, nil
}

func firstWord(name string) string {
	if f := strings.Fields(name); len(f) > 0 {
		return f[0]
	}
	return name
}

// mentions reports whether body contains @name as a whole name (any case).
func mentions(body, name string) bool {
	if strings.TrimSpace(name) == "" {
		return false
	}
	re, err := regexp.Compile(`(?i)(^|[^\p{L}\p{N}_])@` + regexp.QuoteMeta(name) + `($|[^\p{L}\p{N}_])`)
	return err == nil && re.MatchString(body)
}

// DeleteMessage: the author or the organizer can remove a message.
func (s *Store) DeleteMessage(ctx context.Context, user string, id, messageID uuid.UUID) error {
	_, organizer, err := s.chatAccess(ctx, user, id)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM money_group_messages WHERE id = $1 AND group_id = $2 AND (user_id = $3 OR $4)`,
		messageID, id, user, organizer)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetChatMuted turns the group's message alerts off or on for the person.
func (s *Store) SetChatMuted(ctx context.Context, user string, id uuid.UUID, muted bool) error {
	if _, _, err := s.chatAccess(ctx, user, id); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO money_group_chat_reads (group_id, user_id, muted, last_read_at) VALUES ($1, $2, $3, 'epoch')
		ON CONFLICT (group_id, user_id) DO UPDATE SET muted = $3`, id, user, muted)
	return err
}

// unreadMessages counts messages others posted since the person last read.
func (s *Store) unreadMessages(ctx context.Context, user string, ids []uuid.UUID) (map[uuid.UUID]int, error) {
	out := map[uuid.UUID]int{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT m.group_id, count(*) FROM money_group_messages m
		LEFT JOIN money_group_chat_reads r ON r.group_id = m.group_id AND r.user_id = $2
		WHERE m.group_id = ANY($1) AND m.user_id <> $2 AND (r.last_read_at IS NULL OR m.created_at > r.last_read_at)
		GROUP BY m.group_id`, ids, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// ChatName is the name the person posts under in a group's chat.
func (s *Store) ChatName(ctx context.Context, user string, id uuid.UUID) (string, bool, error) {
	return s.chatAccess(ctx, user, id)
}
