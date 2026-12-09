package money

// Likes and comments on activity feed items. Only people who can see an item
// (as Feed shows it to them) can like it, read its comments or comment.
//
// Commenters' names follow the same privacy as the feed: the people involved
// in the item see who commented; anyone else sees the name only when the
// commenter shows their name ("everyone"), otherwise "Someone".

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const maxCommentsPerItem = 200

type FeedComment struct {
	ID           uuid.UUID `json:"id"`
	Author       string    `json:"author"`
	AuthorYou    bool      `json:"author_you"`
	AuthorHidden bool      `json:"author_hidden"`
	Body         string    `json:"body"`
	At           time.Time `json:"at"`
	CanDelete    bool      `json:"can_delete"`
}

// FindFeedItem returns the item as the person sees it, and the accounts
// involved in it, or ErrNotFound when they can't see it.
func (s *Store) FindFeedItem(ctx context.Context, user, itemID string) (*FeedItem, []string, error) {
	var only feedOnly
	limit := 5
	switch {
	case strings.HasPrefix(itemID, "r:"), strings.HasPrefix(itemID, "l:"):
		id, err := uuid.Parse(itemID[2:])
		if err != nil {
			return nil, nil, ErrNotFound
		}
		only.req = &id
	case strings.HasPrefix(itemID, "h:"):
		id, err := uuid.Parse(itemID[2:])
		if err != nil {
			return nil, nil, ErrNotFound
		}
		only.help = &id
	case strings.HasPrefix(itemID, "g:"):
		p := strings.Split(itemID, ":")
		if len(p) != 5 {
			return nil, nil, ErrNotFound
		}
		id, err := uuid.Parse(p[2])
		if err != nil {
			return nil, nil, ErrNotFound
		}
		only.group, limit = &id, 5000
	default:
		return nil, nil, ErrNotFound
	}
	items, parts, err := s.visibleItems(ctx, user, limit, only)
	if err != nil {
		return nil, nil, err
	}
	for i := range items {
		if items[i].ID == itemID {
			return &items[i], parts[itemID], nil
		}
	}
	return nil, nil, ErrNotFound
}

func (s *Store) attachSocial(ctx context.Context, user string, items []FeedItem) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]string, len(items))
	at := make(map[string]int, len(items))
	for i, it := range items {
		ids[i] = it.ID
		at[it.ID] = i
	}
	rows, err := s.pool.Query(ctx, `SELECT item_id, count(*), bool_or(user_id = $2) FROM onsave_feed_likes
		WHERE item_id = ANY($1) GROUP BY item_id`, ids, user)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id string
		var n int
		var mine bool
		if err := rows.Scan(&id, &n, &mine); err != nil {
			rows.Close()
			return err
		}
		items[at[id]].Likes, items[at[id]].Liked = n, mine
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = s.pool.Query(ctx, `SELECT item_id, count(*) FROM onsave_feed_comments WHERE item_id = ANY($1) GROUP BY item_id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return err
		}
		items[at[id]].Comments = n
	}
	return rows.Err()
}

// LikeResult is the item's like count after a change. Fresh is set when this
// was a new like (to tell the people involved); Parts lists them.
type LikeResult struct {
	Likes int
	Liked bool
	Fresh bool
	Item  *FeedItem
	Parts []string
}

// SetLike likes or unlikes an item the person can see.
func (s *Store) SetLike(ctx context.Context, user, itemID string, liked bool) (*LikeResult, error) {
	item, parts, err := s.FindFeedItem(ctx, user, itemID)
	if err != nil {
		return nil, err
	}
	res := &LikeResult{Liked: liked, Item: item, Parts: parts}
	if liked {
		tag, err := s.pool.Exec(ctx, `INSERT INTO onsave_feed_likes (item_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, itemID, user)
		if err != nil {
			return nil, err
		}
		res.Fresh = tag.RowsAffected() == 1
	} else if _, err := s.pool.Exec(ctx, `DELETE FROM onsave_feed_likes WHERE item_id = $1 AND user_id = $2`, itemID, user); err != nil {
		return nil, err
	}
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM onsave_feed_likes WHERE item_id = $1`, itemID).Scan(&res.Likes); err != nil {
		return nil, err
	}
	return res, nil
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// Comments lists an item's comments, oldest first, as the person may see them.
func (s *Store) Comments(ctx context.Context, user, itemID string) ([]FeedComment, error) {
	_, parts, err := s.FindFeedItem(ctx, user, itemID)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT id, user_id, author_name, body, created_at FROM onsave_feed_comments
		WHERE item_id = $1 ORDER BY created_at, id LIMIT $2`, itemID, maxCommentsPerItem)
	if err != nil {
		return nil, err
	}
	type raw struct {
		c   FeedComment
		uid string
	}
	list := []raw{}
	authors := map[string]bool{}
	for rows.Next() {
		var r raw
		if err := rows.Scan(&r.c.ID, &r.uid, &r.c.Author, &r.c.Body, &r.c.At); err != nil {
			rows.Close()
			return nil, err
		}
		authors[r.uid] = true
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	settings, err := s.feedSettingsFor(ctx, authors)
	if err != nil {
		return nil, err
	}
	involved := contains(parts, user)
	out := make([]FeedComment, 0, len(list))
	for _, r := range list {
		c := r.c
		c.AuthorYou = r.uid == user
		c.CanDelete = c.AuthorYou || involved
		if !c.AuthorYou && !involved && settings[r.uid].Visibility != "everyone" {
			c.Author = ""
		}
		if c.Author == "" {
			c.AuthorHidden = true
		}
		out = append(out, c)
	}
	return out, nil
}

// AddComment adds a comment; it returns it and the accounts involved in the
// item (to tell them).
func (s *Store) AddComment(ctx context.Context, user, itemID, authorName, body string) (*FeedComment, []string, error) {
	body = strings.TrimSpace(body)
	authorName = strings.TrimSpace(authorName)
	if body == "" || utf8.RuneCountInString(body) > 300 {
		return nil, nil, invalid("Write a comment of up to 300 characters.")
	}
	if utf8.RuneCountInString(authorName) > 80 {
		authorName = string([]rune(authorName)[:80])
	}
	_, parts, err := s.FindFeedItem(ctx, user, itemID)
	if err != nil {
		return nil, nil, err
	}
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM onsave_feed_comments WHERE item_id = $1`, itemID).Scan(&n); err != nil {
		return nil, nil, err
	}
	if n >= maxCommentsPerItem {
		return nil, nil, invalid("This conversation is full.")
	}
	c := FeedComment{Author: authorName, Body: body, AuthorYou: true, CanDelete: true, AuthorHidden: authorName == ""}
	err = s.pool.QueryRow(ctx, `INSERT INTO onsave_feed_comments (item_id, user_id, author_name, body) VALUES ($1, $2, $3, $4)
		RETURNING id, created_at`, itemID, user, authorName, body).Scan(&c.ID, &c.At)
	if err != nil {
		return nil, nil, err
	}
	return &c, parts, nil
}

// DeleteComment: the author, or someone involved in the item, can remove it.
func (s *Store) DeleteComment(ctx context.Context, user string, id uuid.UUID) error {
	var itemID, author string
	err := s.pool.QueryRow(ctx, `SELECT item_id, user_id FROM onsave_feed_comments WHERE id = $1`, id).Scan(&itemID, &author)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if author != user {
		_, parts, err := s.FindFeedItem(ctx, user, itemID)
		if err != nil {
			return err
		}
		if !contains(parts, user) {
			return ErrNotFound
		}
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM onsave_feed_comments WHERE id = $1`, id)
	return err
}
