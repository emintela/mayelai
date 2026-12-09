package money

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const maxPinned = 3

// PinNotice: the organizer newly pinned a message; who to tell.
type PinNotice struct {
	PinnerName string
	GroupName  string
	Body       string
	HasPhoto   bool
	Tell       []string
}

// PinMessage pins or unpins a message (organizer only, at most 3 pinned).
func (s *Store) PinMessage(ctx context.Context, user string, id, messageID uuid.UUID, pin bool) (*PinNotice, error) {
	name, organizer, err := s.chatAccess(ctx, user, id)
	if err != nil {
		return nil, err
	}
	if !organizer {
		return nil, ErrNotFound
	}
	var pinned bool
	var body string
	var photo bool
	err = s.pool.QueryRow(ctx, `SELECT pinned_at IS NOT NULL, body, EXISTS (SELECT 1 FROM money_group_photos p WHERE p.message_id = m.id)
		FROM money_group_messages m WHERE id = $1 AND group_id = $2`, messageID, id).Scan(&pinned, &body, &photo)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !pin {
		_, err := s.pool.Exec(ctx, `UPDATE money_group_messages SET pinned_at = NULL WHERE id = $1`, messageID)
		return nil, err
	}
	if pinned {
		return nil, nil
	}
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM money_group_messages WHERE group_id = $1 AND pinned_at IS NOT NULL`, id).Scan(&n); err != nil {
		return nil, err
	}
	if n >= maxPinned {
		return nil, invalid("You can pin up to 3 messages. Unpin one first.")
	}
	if _, err := s.pool.Exec(ctx, `UPDATE money_group_messages SET pinned_at = now() WHERE id = $1`, messageID); err != nil {
		return nil, err
	}
	notice := &PinNotice{PinnerName: name, Body: body, HasPhoto: photo}
	if err := s.pool.QueryRow(ctx, `SELECT name FROM money_groups WHERE id = $1`, id).Scan(&notice.GroupName); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT DISTINCT u FROM (
			SELECT user_id AS u FROM money_group_members WHERE group_id = $1 AND user_id IS NOT NULL
			UNION SELECT owner_id FROM money_groups WHERE id = $1
		) x WHERE u <> $2`, id, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		notice.Tell = append(notice.Tell, u)
	}
	return notice, rows.Err()
}

// pinnedMessages lists a group's pinned messages, newest pin first.
func (s *Store) pinnedMessages(ctx context.Context, id uuid.UUID) ([]ChatQuote, error) {
	rows, err := s.pool.Query(ctx, `SELECT m.id, m.author_name, left(m.body, 200), EXISTS (SELECT 1 FROM money_group_photos p WHERE p.message_id = m.id)
		FROM money_group_messages m WHERE m.group_id = $1 AND m.pinned_at IS NOT NULL ORDER BY m.pinned_at DESC LIMIT $2`, id, maxPinned)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChatQuote{}
	for rows.Next() {
		var q ChatQuote
		if err := rows.Scan(&q.ID, &q.AuthorName, &q.Body, &q.Photo); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}
