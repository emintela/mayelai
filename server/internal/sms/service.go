package sms

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalid  = errors.New("invalid")
	ErrWait     = errors.New("wait before asking for a new code")
	ErrTooMany  = errors.New("too many codes today")
	ErrBadCode  = errors.New("wrong code")
	ErrNoCode   = errors.New("no code to check")
	ErrDisabled = errors.New("texts are off")
)

const (
	codeTTL      = 10 * time.Minute
	resendAfter  = time.Minute
	codesPerDay  = 5
	triesPerCode = 5
	TextsPerDay  = 6 // money alerts texted per person per day, at most
)

type Service struct {
	pool   *pgxpool.Pool
	sender Sender
	now    func() time.Time
}

// New returns a service that texts through sender; with a nil sender texts are off.
func New(pool *pgxpool.Pool, sender Sender) *Service {
	return &Service{pool: pool, sender: sender, now: time.Now}
}

func (s *Service) Enabled() bool { return s != nil && s.sender != nil }

// WithClock is for tests.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

// Phone is what the person sees in settings.
type Phone struct {
	Phone   string `json:"phone"`   // confirmed number, "" = none
	Pending string `json:"pending"` // waiting for its code
}

var e164 = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

// Normalize turns "(555) 123-4567" or "+243 81 234 5678" into E.164.
// Ten digits without a country code are taken as a US/Canada number.
func Normalize(raw string) (string, bool) {
	var b strings.Builder
	for i, r := range strings.TrimSpace(raw) {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' && i == 0:
			b.WriteRune(r)
		case strings.ContainsRune(" -().", r):
		default:
			return "", false
		}
	}
	n := b.String()
	if strings.HasPrefix(n, "00") {
		n = "+" + n[2:]
	}
	if !strings.HasPrefix(n, "+") {
		switch {
		case len(n) == 10:
			n = "+1" + n
		case len(n) == 11 && n[0] == '1':
			n = "+" + n
		default:
			return "", false
		}
	}
	return n, e164.MatchString(n)
}

func (s *Service) Phone(ctx context.Context, user string) (Phone, error) {
	var p Phone
	var expires *time.Time
	err := s.pool.QueryRow(ctx, `SELECT phone, pending_phone, code_expires FROM sms_phones WHERE user_id = $1`, user).Scan(&p.Phone, &p.Pending, &expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return Phone{}, nil
	}
	if expires == nil || s.now().After(*expires) {
		p.Pending = ""
	}
	return p, err
}

func hashCode(user, phone, code string) string {
	h := sha256.Sum256([]byte(user + "|" + phone + "|" + code))
	return hex.EncodeToString(h[:])
}

func day(t time.Time) string { return t.UTC().Format("2006-01-02") }

// Start texts a 6-digit code to phone. The number is used once the code is confirmed.
func (s *Service) Start(ctx context.Context, user, raw, lang string) (string, error) {
	if !s.Enabled() {
		return "", ErrDisabled
	}
	phone, ok := Normalize(raw)
	if !ok {
		return "", ErrInvalid
	}
	if lang != "fr" {
		lang = "en"
	}
	now := s.now()
	today := day(now)

	var last *time.Time
	var codesDay *time.Time
	var sent int
	err := s.pool.QueryRow(ctx, `SELECT last_code_at, codes_day, codes_sent FROM sms_phones WHERE user_id = $1`, user).Scan(&last, &codesDay, &sent)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if codesDay == nil || codesDay.Format("2006-01-02") != today {
		sent = 0
	}
	if last != nil && now.Sub(*last) < resendAfter {
		return "", ErrWait
	}
	if sent >= codesPerDay {
		return "", ErrTooMany
	}

	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	body := "Mayel'AI: your code is " + code + ". It expires in 10 minutes. Reply STOP to stop texts."
	if lang == "fr" {
		body = "Mayel'AI : votre code est " + code + ". Il expire dans 10 minutes. Répondez STOP pour arrêter les SMS."
	}
	// Count the code before sending, so failures still use up tries.
	_, err = s.pool.Exec(ctx, `INSERT INTO sms_phones (user_id, lang, pending_phone, code_hash, code_expires, attempts, last_code_at, codes_day, codes_sent)
		VALUES ($1, $2, $3, $4, $5, 0, $6, $7::date, $8)
		ON CONFLICT (user_id) DO UPDATE SET lang = $2, pending_phone = $3, code_hash = $4, code_expires = $5, attempts = 0,
			last_code_at = $6, codes_day = $7::date, codes_sent = $8, updated_at = now()`,
		user, lang, phone, hashCode(user, phone, code), now.Add(codeTTL), now, today, sent+1)
	if err != nil {
		return "", err
	}
	if err := s.sender.Send(ctx, phone, body); err != nil {
		_, _ = s.pool.Exec(ctx, `UPDATE sms_phones SET pending_phone = '', code_hash = '', last_code_at = NULL WHERE user_id = $1`, user)
		return "", err
	}
	return phone, nil
}

// Verify checks the code and makes the pending number the person's number.
func (s *Service) Verify(ctx context.Context, user, code string) (string, error) {
	code = strings.TrimSpace(code)
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var pending, hash string
	var expires *time.Time
	var attempts int
	err = tx.QueryRow(ctx, `SELECT pending_phone, code_hash, code_expires, attempts FROM sms_phones WHERE user_id = $1 FOR UPDATE`, user).
		Scan(&pending, &hash, &expires, &attempts)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (pending == "" || hash == "" || expires == nil || s.now().After(*expires) || attempts >= triesPerCode)) {
		return "", ErrNoCode
	}
	if err != nil {
		return "", err
	}
	if subtle.ConstantTimeCompare([]byte(hashCode(user, pending, code)), []byte(hash)) != 1 {
		if _, err := tx.Exec(ctx, `UPDATE sms_phones SET attempts = attempts + 1 WHERE user_id = $1`, user); err != nil {
			return "", err
		}
		if err := tx.Commit(ctx); err != nil {
			return "", err
		}
		if attempts+1 >= triesPerCode {
			return "", ErrNoCode
		}
		return "", ErrBadCode
	}
	if _, err := tx.Exec(ctx, `UPDATE sms_phones SET phone = pending_phone, verified_at = now(), pending_phone = '', code_hash = '',
		code_expires = NULL, attempts = 0, updated_at = now() WHERE user_id = $1`, user); err != nil {
		return "", err
	}
	return pending, tx.Commit(ctx)
}

// Remove forgets the person's number (and any code waiting).
func (s *Service) Remove(ctx context.Context, user string) error {
	_, err := s.pool.Exec(ctx, `UPDATE sms_phones SET phone = '', verified_at = NULL, pending_phone = '', code_hash = '', updated_at = now() WHERE user_id = $1`, user)
	return err
}

// Text sends a message, in the person's language, to their confirmed number.
// It does nothing without one, and at most TextsPerDay a day. A number that
// replied STOP is forgotten.
func (s *Service) Text(ctx context.Context, user string, msg func(lang string) string) error {
	if !s.Enabled() {
		return ErrDisabled
	}
	today := day(s.now())
	var phone, lang string
	// Count first: a text is only sent when the day still has room.
	err := s.pool.QueryRow(ctx, `UPDATE sms_phones SET
			texts_sent = CASE WHEN texts_day = $2::date THEN texts_sent + 1 ELSE 1 END, texts_day = $2::date
		WHERE user_id = $1 AND phone <> '' AND (texts_day IS DISTINCT FROM $2::date OR texts_sent < $3)
		RETURNING phone, lang`, user, today, TextsPerDay).Scan(&phone, &lang)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // no number, or today's texts are used up
	}
	if err != nil {
		return err
	}
	err = s.sender.Send(ctx, phone, msg(lang))
	if errors.Is(err, ErrOptedOut) || errors.Is(err, ErrBadNumber) {
		log.Printf("[SMS] forgetting a number: %v", err)
		_, _ = s.pool.Exec(ctx, `UPDATE sms_phones SET phone = '', verified_at = NULL WHERE user_id = $1 AND phone = $2`, user, phone)
	}
	return err
}

// HasPhone: the person has a confirmed number.
func (s *Service) HasPhone(ctx context.Context, user string) (bool, error) {
	if !s.Enabled() {
		return false, nil
	}
	p, err := s.Phone(ctx, user)
	return p.Phone != "", err
}
