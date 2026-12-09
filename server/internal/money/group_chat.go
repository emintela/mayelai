package money

// Group chat. Only the organizer and members linked to an account can read or
// write; the author's name comes from the group (their member name, or the
// organizer's name), not from the client.

import (
	"context"
	"errors"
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
	ID         uuid.UUID `json:"id"`
	AuthorName string    `json:"author_name"`
	Mine       bool      `json:"mine"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"created_at"`
	CanDelete  bool      `json:"can_delete"`
}

type ChatPage struct {
	Messages  []ChatMessage `json:"messages"` // oldest first
	More      bool          `json:"more"`     // older messages exist
	Muted     bool          `json:"muted"`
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
	rows, err := s.pool.Query(ctx, `SELECT id, user_id, author_name, body, created_at FROM money_group_messages
		WHERE group_id = $1 AND ($2::timestamptz IS NULL OR created_at < $2)
		ORDER BY created_at DESC, id DESC LIMIT $3`, id, before, chatPage+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := &ChatPage{Messages: []ChatMessage{}, Organizer: organizer}
	for rows.Next() {
		var m ChatMessage
		var author string
		if err := rows.Scan(&m.ID, &author, &m.AuthorName, &m.Body, &m.CreatedAt); err != nil {
			return nil, err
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

// PostMessage adds a message; it returns it and the accounts to tell (in the
// group, not muted, not the author).
func (s *Store) PostMessage(ctx context.Context, user string, id uuid.UUID, body string) (*ChatMessage, []string, string, error) {
	body = strings.TrimSpace(body)
	if body == "" || utf8.RuneCountInString(body) > 1000 {
		return nil, nil, "", invalid("Write a message of up to 1,000 characters.")
	}
	name, _, err := s.chatAccess(ctx, user, id)
	if err != nil {
		return nil, nil, "", err
	}
	var recent int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM money_group_messages WHERE group_id = $1 AND user_id = $2
		AND created_at > now() - interval '1 minute'`, id, user).Scan(&recent); err != nil {
		return nil, nil, "", err
	}
	if recent >= chatPerMinuteMax {
		return nil, nil, "", invalid("You're sending messages too fast. Wait a moment.")
	}
	m := ChatMessage{AuthorName: name, Mine: true, Body: body, CanDelete: true}
	if err := s.pool.QueryRow(ctx, `INSERT INTO money_group_messages (group_id, user_id, author_name, body) VALUES ($1, $2, $3, $4)
		RETURNING id, created_at`, id, user, name, body).Scan(&m.ID, &m.CreatedAt); err != nil {
		return nil, nil, "", err
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO money_group_chat_reads (group_id, user_id) VALUES ($1, $2)
		ON CONFLICT (group_id, user_id) DO UPDATE SET last_read_at = now()`, id, user); err != nil {
		return nil, nil, "", err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT u FROM (
			SELECT user_id AS u FROM money_group_members WHERE group_id = $1 AND user_id IS NOT NULL
			UNION SELECT owner_id FROM money_groups WHERE id = $1
		) x
		WHERE u <> $2 AND NOT EXISTS (SELECT 1 FROM money_group_chat_reads r WHERE r.group_id = $1 AND r.user_id = x.u AND r.muted)`, id, user)
	if err != nil {
		return nil, nil, "", err
	}
	defer rows.Close()
	tell := []string{}
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, nil, "", err
		}
		tell = append(tell, u)
	}
	var group string
	if err := s.pool.QueryRow(ctx, `SELECT name FROM money_groups WHERE id = $1`, id).Scan(&group); err != nil {
		return nil, nil, "", err
	}
	return &m, tell, group, rows.Err()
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
