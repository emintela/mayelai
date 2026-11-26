package fin

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
)

// ---------- newcomer credit builder ----------

// CreditSteps are the steps to a US credit score from zero, in order.
var CreditSteps = []string{"id", "bank", "card", "use", "autopay", "rent", "report", "grow"}

func validStep(s string) bool {
	for _, x := range CreditSteps {
		if x == s {
			return true
		}
	}
	return false
}

// CreditCard is a connected credit card, for the "keep usage low" step.
type CreditCard struct {
	Name         string `json:"name"`
	Mask         string `json:"mask"`
	BalanceCents int64  `json:"balance_cents"`
	LimitCents   int64  `json:"limit_cents"`
}

type CreditScore struct {
	ID    uuid.UUID `json:"id"`
	Score int       `json:"score"`
	On    string    `json:"on"`
}

type Credit struct {
	Done     []string      `json:"done"` // steps the person marked done
	Scores   []CreditScore `json:"scores"`
	Currency string        `json:"currency"`
	// From the bank: a connected checking/savings account, and credit cards.
	HasBank bool         `json:"has_bank"`
	Cards   []CreditCard `json:"cards"`
	// Percent of card limits in use (nil without a card with a limit).
	Utilization *float64 `json:"utilization"`
}

// Credit returns the person's credit-builder progress, scores and what the bank shows.
func (s *Service) Credit(ctx context.Context, user string) (*Credit, error) {
	cur, _, err := s.mainCurrency(ctx, user)
	if err != nil {
		return nil, err
	}
	out := &Credit{Done: []string{}, Scores: []CreditScore{}, Cards: []CreditCard{}, Currency: cur}
	rows, err := s.pool.Query(ctx, `SELECT step FROM fin_credit_steps WHERE user_id = $1`, user)
	if err != nil {
		return nil, err
	}
	done := map[string]bool{}
	for rows.Next() {
		var st string
		if err := rows.Scan(&st); err != nil {
			rows.Close()
			return nil, err
		}
		done[st] = true
	}
	rows.Close()
	for _, st := range CreditSteps {
		if done[st] {
			out.Done = append(out.Done, st)
		}
	}

	srows, err := s.pool.Query(ctx, `SELECT id, score, on_date FROM fin_credit_scores WHERE user_id = $1 ORDER BY on_date, created_at LIMIT 60`, user)
	if err != nil {
		return nil, err
	}
	for srows.Next() {
		var c CreditScore
		var on time.Time
		if err := srows.Scan(&c.ID, &c.Score, &on); err != nil {
			srows.Close()
			return nil, err
		}
		c.On = on.Format("2006-01-02")
		out.Scores = append(out.Scores, c)
	}
	srows.Close()

	arows, err := s.pool.Query(ctx, `SELECT type, name, mask, coalesce(current_cents, 0), coalesce(limit_cents, 0) FROM fin_accounts
		WHERE user_id = $1 AND currency = $2 AND type IN ('depository', 'credit') ORDER BY name`, user, cur)
	if err != nil {
		return nil, err
	}
	var bal, lim int64
	for arows.Next() {
		var typ string
		var c CreditCard
		if err := arows.Scan(&typ, &c.Name, &c.Mask, &c.BalanceCents, &c.LimitCents); err != nil {
			arows.Close()
			return nil, err
		}
		if typ == "depository" {
			out.HasBank = true
			continue
		}
		out.Cards = append(out.Cards, c)
		if c.LimitCents > 0 {
			bal += max(c.BalanceCents, 0)
			lim += c.LimitCents
		}
	}
	arows.Close()
	if err := arows.Err(); err != nil {
		return nil, err
	}
	if lim > 0 {
		u := float64(bal) / float64(lim) * 100
		out.Utilization = &u
	}
	return out, nil
}

// SetCreditStep marks a step done or not done.
func (s *Service) SetCreditStep(ctx context.Context, user, step string, done bool) error {
	if !validStep(step) {
		return ErrInvalid
	}
	if !done {
		_, err := s.pool.Exec(ctx, `DELETE FROM fin_credit_steps WHERE user_id = $1 AND step = $2`, user, step)
		return err
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO fin_credit_steps (user_id, step) VALUES ($1, $2) ON CONFLICT DO NOTHING`, user, step)
	return err
}

// AddCreditScore records a score the person saw (300–850), on a date not in the future.
func (s *Service) AddCreditScore(ctx context.Context, user string, score int, on string, today time.Time) (*CreditScore, error) {
	d, err := time.Parse("2006-01-02", on)
	if err != nil || score < 300 || score > 850 || d.After(today) || d.Before(today.AddDate(-10, 0, 0)) {
		return nil, ErrInvalid
	}
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM fin_credit_scores WHERE user_id = $1`, user).Scan(&n); err != nil {
		return nil, err
	}
	if n >= 60 {
		return nil, ErrInvalid
	}
	c := &CreditScore{ID: uuid.New(), Score: score, On: on}
	_, err = s.pool.Exec(ctx, `INSERT INTO fin_credit_scores (id, user_id, score, on_date) VALUES ($1, $2, $3, $4)`, c.ID, user, score, d)
	return c, err
}

func (s *Service) DeleteCreditScore(ctx context.Context, user string, id uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM fin_credit_scores WHERE user_id = $1 AND id = $2`, user, id)
	return err
}

// ---------- scam check ----------

// Payments scammers ask for, as they show up in bank transaction names. Each
// kind has a minimum amount, so a small purchase doesn't raise a flag.
var scamKinds = []struct {
	kind, pattern string
	minCents      int64
}{
	{"crypto", `\y(coinbase|binance|crypto\.com|kraken|kucoin|bybit|okx|bitstamp|paxful|moonpay|bitcoin|coinflip|coin cloud|bitcoin depot|athena bitcoin|novatech)\y`, 5000},
	{"gift_card", `\y(gift ?cards?|giftcard|vanilla (visa|gift)|green dot|steam wallet|razer gold)\y`, 10000},
	{"wire", `\y(wire transfer|outgoing wire|wire out|intl wire|domestic wire)\y`, 50000},
	{"trading", `\y(forex|fx trading|trading club|investment club|binary option)`, 5000},
}

type ScamFlag struct {
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Date        string `json:"date"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
}

type ScamCheck struct {
	Connected bool             `json:"connected"`
	Days      int              `json:"days"`
	Flags     []ScamFlag       `json:"flags"`  // newest first, at most 20
	Totals    map[string]int64 `json:"totals"` // by kind, in the main currency
	Currency  string           `json:"currency"`
}

const scamDays = 60

// ScamCheck looks at the last 60 days for payments in the ways scammers ask
// to be paid: crypto, gift cards, wires and "trading" platforms.
func (s *Service) ScamCheck(ctx context.Context, user string, today time.Time) (*ScamCheck, error) {
	cur, connected, err := s.mainCurrency(ctx, user)
	if err != nil {
		return nil, err
	}
	out := &ScamCheck{Connected: connected, Days: scamDays, Flags: []ScamFlag{}, Totals: map[string]int64{}, Currency: cur}
	from := today.AddDate(0, 0, -scamDays)
	for _, k := range scamKinds {
		rows, err := s.pool.Query(ctx, `SELECT coalesce(nullif(merchant_name, ''), name), date, amount_cents, currency FROM fin_transactions
			WHERE user_id = $1 AND date >= $2 AND date <= $3 AND amount_cents >= $4
			  AND lower(name || ' ' || merchant_name) ~ $5
			ORDER BY date DESC LIMIT 20`, user, from, today, k.minCents, k.pattern)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			f := ScamFlag{Kind: k.kind}
			var d time.Time
			if err := rows.Scan(&f.Name, &d, &f.AmountCents, &f.Currency); err != nil {
				rows.Close()
				return nil, err
			}
			f.Date = d.Format("2006-01-02")
			f.Name = clip(f.Name, 60)
			out.Flags = append(out.Flags, f)
			if f.Currency == cur {
				out.Totals[k.kind] += f.AmountCents
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	sort.SliceStable(out.Flags, func(i, j int) bool {
		if out.Flags[i].Date != out.Flags[j].Date {
			return out.Flags[i].Date > out.Flags[j].Date
		}
		return out.Flags[i].AmountCents > out.Flags[j].AmountCents
	})
	if len(out.Flags) > 20 {
		out.Flags = out.Flags[:20]
	}
	return out, nil
}
