package money

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png" // decode PNG uploads

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	MaxPhotoBytes  = 900 * 1024
	maxPhotoSide   = 4096
	maxPhotoPixels = 16_000_000
)

type ChatPhoto struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// cleanPhoto checks an uploaded JPEG or PNG and re-encodes it as JPEG, which
// drops camera metadata (location, device) the original may carry.
func cleanPhoto(raw []byte) ([]byte, int, int, error) {
	if len(raw) == 0 {
		return nil, 0, 0, invalid("The photo is empty.")
	}
	if len(raw) > MaxPhotoBytes {
		return nil, 0, 0, invalid("The photo is too large.")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "jpeg" && format != "png") {
		return nil, 0, 0, invalid("Send a JPEG or PNG photo.")
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > maxPhotoSide || cfg.Height > maxPhotoSide || cfg.Width*cfg.Height > maxPhotoPixels {
		return nil, 0, 0, invalid("The photo is too large.")
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, 0, 0, invalid("Send a JPEG or PNG photo.")
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 82}); err != nil {
		return nil, 0, 0, err
	}
	b := img.Bounds()
	return out.Bytes(), b.Dx(), b.Dy(), nil
}

// ChatPhotoData returns a chat photo for someone in the group.
func (s *Store) ChatPhotoData(ctx context.Context, user string, id, messageID uuid.UUID) ([]byte, error) {
	if _, _, err := s.chatAccess(ctx, user, id); err != nil {
		return nil, err
	}
	var data []byte
	err := s.pool.QueryRow(ctx, `SELECT data FROM money_group_photos WHERE message_id = $1 AND group_id = $2`, messageID, id).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return data, err
}
