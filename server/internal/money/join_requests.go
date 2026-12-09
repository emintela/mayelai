package money

// Requests to join a group that needs the organizer's approval. The member
// token is reserved on the request: once accepted it becomes the person's
// personal token, so a visitor without an account who kept it on their phone
// simply finds themselves a member.

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// JoinRequestStatus is what the person who asked sees.
type JoinRequestStatus struct {
	Name   string `json:"name"`
	Status string `json:"status"` // pending, accepted, declined
}

// JoinRequest is what the organizer sees.
type JoinRequest struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Phone     *string   `json:"phone"`
	HasApp    bool      `json:"has_app"` // asked with an account
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`

	userID string
}

func (r *JoinRequest) UserID() string { return r.userID }

func addJoinRequest(ctx context.Context, tx pgx.Tx, groupID uuid.UUID, name, phone string, userID *string) (string, error) {
	name, ph, err := validMember(name, phone)
	if err != nil {
		return "", err
	}
	var pending int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM money_group_join_requests WHERE group_id = $1 AND status = 'pending'`, groupID).Scan(&pending); err != nil {
		return "", err
	}
	if pending >= maxGroupMembers {
		return "", invalid("This group has too many requests waiting. Ask the organizer.")
	}
	token := newMemberToken()
	_, err = tx.Exec(ctx, `INSERT INTO money_group_join_requests (group_id, name, phone, user_id, member_token) VALUES ($1, $2, $3, $4, $5)`,
		groupID, name, ph, userID, token)
	return token, err
}

// JoinRequests lists the organizer's pending requests for a group.
func (s *Store) JoinRequests(ctx context.Context, owner string, id uuid.UUID) ([]JoinRequest, error) {
	if _, err := s.getOwned(ctx, owner, id); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT id, name, phone, COALESCE(user_id, ''), status, created_at FROM money_group_join_requests
		WHERE group_id = $1 AND status = 'pending' ORDER BY created_at`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []JoinRequest{}
	for rows.Next() {
		var r JoinRequest
		if err := rows.Scan(&r.ID, &r.Name, &r.Phone, &r.userID, &r.Status, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.HasApp = r.userID != ""
		out = append(out, r)
	}
	return out, rows.Err()
}

// DecideJoinRequest accepts (the person becomes a member) or declines a request.
func (s *Store) DecideJoinRequest(ctx context.Context, owner string, id, requestID uuid.UUID, accept bool) (*Group, *JoinRequest, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback(ctx)
	status, err := lockGroup(ctx, tx, owner, id)
	if err != nil {
		return nil, nil, err
	}
	var r JoinRequest
	var token string
	err = tx.QueryRow(ctx, `SELECT id, name, phone, COALESCE(user_id, ''), status, created_at, member_token FROM money_group_join_requests
		WHERE id = $1 AND group_id = $2 FOR UPDATE`, requestID, id).Scan(&r.ID, &r.Name, &r.Phone, &r.userID, &r.Status, &r.CreatedAt, &token)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	if r.Status != "pending" {
		return nil, nil, ErrState
	}
	r.HasApp = r.userID != ""
	if accept {
		if status != "forming" {
			return nil, nil, invalid("Members can only be added before the group starts.")
		}
		var user *string
		if r.userID != "" {
			var already bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM money_group_members WHERE group_id = $1 AND user_id = $2)`, id, r.userID).Scan(&already); err != nil {
				return nil, nil, err
			}
			if !already {
				u := r.userID
				user = &u
			}
		}
		phone := ""
		if r.Phone != nil {
			phone = *r.Phone
		}
		if _, err := addMemberToken(ctx, tx, id, r.Name, phone, "link", user, token); err != nil {
			return nil, nil, err
		}
		r.Status = "accepted"
	} else {
		r.Status = "declined"
	}
	if _, err := tx.Exec(ctx, `UPDATE money_group_join_requests SET status = $2, decided_at = now() WHERE id = $1`, r.ID, r.Status); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, err
	}
	g, err := s.GetGroup(ctx, owner, id)
	return g, &r, err
}
