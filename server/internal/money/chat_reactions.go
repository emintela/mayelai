package money

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ChatEmoji are the reactions people can add to a chat message.
var ChatEmoji = []string{"👍", "❤️", "😂", "🙏", "🎉", "😮"}

func validEmoji(e string) bool {
	for _, x := range ChatEmoji {
		if x == e {
			return true
		}
	}
	return false
}

type ChatReaction struct {
	Emoji string `json:"emoji"`
	Count int    `json:"count"`
	Mine  bool   `json:"mine"`
}

// ReactionNotice: someone newly reacted to another person's message.
type ReactionNotice struct {
	AuthorID  string // the message's author, to tell
	Muted     bool   // the author muted this chat
	GroupName string
	Emoji     string
	Body      string
	HasPhoto  bool
}

// React adds or removes one reaction of the person on a message. It returns
// the message's reactions and, for a new reaction on someone else's message,
// who to tell.
func (s *Store) React(ctx context.Context, user string, id, messageID uuid.UUID, emoji string, on bool) ([]ChatReaction, *ReactionNotice, error) {
	if !validEmoji(emoji) {
		return nil, nil, invalid("Choose a reaction.")
	}
	if _, _, err := s.chatAccess(ctx, user, id); err != nil {
		return nil, nil, err
	}
	var author, body string
	var photo bool
	err := s.pool.QueryRow(ctx, `SELECT m.user_id, m.body, EXISTS (SELECT 1 FROM money_group_photos p WHERE p.message_id = m.id)
		FROM money_group_messages m WHERE m.id = $1 AND m.group_id = $2`, messageID, id).Scan(&author, &body, &photo)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	var notice *ReactionNotice
	if on {
		tag, err := s.pool.Exec(ctx, `INSERT INTO money_group_message_reactions (message_id, user_id, emoji) VALUES ($1, $2, $3)
			ON CONFLICT DO NOTHING`, messageID, user, emoji)
		if err != nil {
			return nil, nil, err
		}
		if tag.RowsAffected() == 1 && author != user {
			notice = &ReactionNotice{AuthorID: author, Emoji: emoji, Body: body, HasPhoto: photo}
			if err := s.pool.QueryRow(ctx, `SELECT g.name, COALESCE(r.muted, false) FROM money_groups g
				LEFT JOIN money_group_chat_reads r ON r.group_id = g.id AND r.user_id = $2 WHERE g.id = $1`, id, author).
				Scan(&notice.GroupName, &notice.Muted); err != nil {
				return nil, nil, err
			}
		}
	} else if _, err := s.pool.Exec(ctx, `DELETE FROM money_group_message_reactions WHERE message_id = $1 AND user_id = $2 AND emoji = $3`,
		messageID, user, emoji); err != nil {
		return nil, nil, err
	}
	all, err := s.reactions(ctx, user, []uuid.UUID{messageID})
	if err != nil {
		return nil, nil, err
	}
	list := all[messageID]
	if list == nil {
		list = []ChatReaction{}
	}
	return list, notice, nil
}

// reactions groups the reactions on messages, in the fixed emoji order.
func (s *Store) reactions(ctx context.Context, user string, ids []uuid.UUID) (map[uuid.UUID][]ChatReaction, error) {
	out := map[uuid.UUID][]ChatReaction{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT message_id, emoji, count(*), bool_or(user_id = $2) FROM money_group_message_reactions
		WHERE message_id = ANY($1) GROUP BY message_id, emoji`, ids, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tmp := map[uuid.UUID]map[string]ChatReaction{}
	for rows.Next() {
		var id uuid.UUID
		var r ChatReaction
		if err := rows.Scan(&id, &r.Emoji, &r.Count, &r.Mine); err != nil {
			return nil, err
		}
		if tmp[id] == nil {
			tmp[id] = map[string]ChatReaction{}
		}
		tmp[id][r.Emoji] = r
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for id, m := range tmp {
		for _, e := range ChatEmoji {
			if r, ok := m[e]; ok {
				out[id] = append(out[id], r)
			}
		}
	}
	return out, nil
}
