package fin

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// WithLiabilities turns on card and loan details from Plaid (the debt planner
// can still be used without them, with rates the person types in).
func (s *Service) WithLiabilities(on bool) *Service {
	if s != nil {
		s.liabilities = on
	}
	return s
}

// Debt is one credit card or loan with a balance.
type Debt struct {
	AccountID    uuid.UUID `json:"account_id"`
	Bank         string    `json:"bank"`
	Name         string    `json:"name"`
	Mask         string    `json:"mask"`
	Type         string    `json:"type"` // credit | loan
	Subtype      string    `json:"subtype"`
	BalanceCents int64     `json:"balance_cents"`
	APR          float64   `json:"apr"`
	APRSource    string    `json:"apr_source"` // bank | you | estimate
	MinCents     int64     `json:"min_cents"`
	MinSource    string    `json:"min_source"` // bank | you | estimate
	DueDate      string    `json:"due_date,omitempty"`
	Overdue      bool      `json:"overdue"`
	PaidOffMonth int       `json:"paid_off_month"` // with the chosen plan; 0 = never (or already paid)
}

type DebtBank struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Liabilities string    `json:"liabilities"` // "" not asked yet | on | consent (needs the person's OK in Plaid) | unsupported
}

type PayoffStep struct {
	AccountID uuid.UUID `json:"account_id"`
	Month     int       `json:"month"` // months from now when it's paid off
}

type PayoffPlan struct {
	Months        int          `json:"months"` // until debt-free; 0 with Never
	InterestCents int64        `json:"interest_cents"`
	Never         bool         `json:"never"` // the payments don't cover the interest
	Order         []PayoffStep `json:"order"`
}

type DebtView struct {
	Currency      string                `json:"currency"`
	Available     bool                  `json:"available"` // card and loan details from banks can be turned on
	Banks         []DebtBank            `json:"banks"`
	Debts         []Debt                `json:"debts"`
	TotalCents    int64                 `json:"total_cents"`
	MinTotalCents int64                 `json:"min_total_cents"`
	ExtraCents    int64                 `json:"extra_cents"`
	Plans         map[string]PayoffPlan `json:"plans"` // minimum, avalanche, snowball
}

// Rates used when nobody knows the real one, so the plan is still useful.
const (
	estimateCardAPR = 24.0
	estimateLoanAPR = 8.0
)

func estimateMin(d Debt) int64 {
	if d.Type == "credit" {
		// Typical card minimum: 1% of the balance plus the month's interest, at least $25.
		m := d.BalanceCents/100 + int64(float64(d.BalanceCents)*d.APR/1200)
		return min(max(m, 2500), d.BalanceCents)
	}
	return min(max(d.BalanceCents/50, 2500), d.BalanceCents) // about 2% a month for loans
}

// Debts lists cards and loans with a balance and compares payoff plans when
// paying extraCents more each month.
func (s *Service) Debts(ctx context.Context, user string, extraCents int64, today time.Time) (*DebtView, error) {
	cur, _, err := s.mainCurrency(ctx, user)
	if err != nil {
		return nil, err
	}
	extraCents = min(max(extraCents, 0), 100_000_000)
	v := &DebtView{Currency: cur, Available: s.liabilities, Banks: []DebtBank{}, Debts: []Debt{}, ExtraCents: extraCents}

	rows, err := s.pool.Query(ctx, `SELECT id, institution_name, liabilities FROM fin_items WHERE user_id = $1 ORDER BY created_at`, user)
	if err != nil {
		return nil, err
	}
	if v.Banks, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (DebtBank, error) {
		var b DebtBank
		return b, r.Scan(&b.ID, &b.Name, &b.Liabilities)
	}); err != nil {
		return nil, err
	}

	rows, err = s.pool.Query(ctx, `SELECT a.id, i.institution_name, a.name, a.mask, a.type, a.subtype, a.current_cents,
			coalesce(d.user_apr, d.apr), d.user_apr IS NOT NULL, coalesce(d.user_min_cents, d.min_cents), d.user_min_cents IS NOT NULL,
			d.due_date, coalesce(d.overdue, false)
		FROM fin_accounts a JOIN fin_items i ON i.id = a.item_id LEFT JOIN fin_debts d ON d.account_id = a.id
		WHERE a.user_id = $1 AND a.type IN ('credit', 'loan') AND a.currency = $2 AND a.current_cents > 0
		ORDER BY a.current_cents DESC`, user, cur)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d Debt
		var apr *float64
		var minCents *int64
		var aprYou, minYou bool
		var due *time.Time
		if err := rows.Scan(&d.AccountID, &d.Bank, &d.Name, &d.Mask, &d.Type, &d.Subtype, &d.BalanceCents,
			&apr, &aprYou, &minCents, &minYou, &due, &d.Overdue); err != nil {
			return nil, err
		}
		switch {
		case apr != nil && aprYou:
			d.APR, d.APRSource = *apr, "you"
		case apr != nil:
			d.APR, d.APRSource = *apr, "bank"
		case d.Type == "credit":
			d.APR, d.APRSource = estimateCardAPR, "estimate"
		default:
			d.APR, d.APRSource = estimateLoanAPR, "estimate"
		}
		switch {
		case minCents != nil && minYou:
			d.MinCents, d.MinSource = *minCents, "you"
		case minCents != nil && *minCents > 0:
			d.MinCents, d.MinSource = *minCents, "bank"
		default:
			d.MinCents, d.MinSource = estimateMin(d), "estimate"
		}
		if due != nil {
			d.DueDate = due.Format("2006-01-02")
		}
		v.Debts = append(v.Debts, d)
		v.TotalCents += d.BalanceCents
		v.MinTotalCents += d.MinCents
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	v.Plans = map[string]PayoffPlan{
		"minimum":   payoff(v.Debts, 0, "minimum"),
		"avalanche": payoff(v.Debts, extraCents, "avalanche"),
		"snowball":  payoff(v.Debts, extraCents, "snowball"),
	}
	return v, nil
}

// payoff simulates month by month. "minimum" pays only each minimum. The
// other plans pay the same total every month (all minimums + extra): what a
// paid-off debt frees up goes to the next one, highest rate first
// (avalanche) or smallest balance first (snowball).
func payoff(debts []Debt, extra int64, strategy string) PayoffPlan {
	type sim struct {
		i   int
		bal float64
	}
	plan := PayoffPlan{Order: []PayoffStep{}}
	list := make([]*sim, 0, len(debts))
	budget := float64(extra)
	for i, d := range debts {
		list = append(list, &sim{i: i, bal: float64(d.BalanceCents)})
		budget += float64(d.MinCents)
	}
	if len(list) == 0 {
		return plan
	}
	sort.SliceStable(list, func(a, b int) bool {
		da, db := debts[list[a].i], debts[list[b].i]
		if strategy == "snowball" {
			return da.BalanceCents < db.BalanceCents
		}
		if da.APR != db.APR {
			return da.APR > db.APR
		}
		return da.BalanceCents < db.BalanceCents
	})
	var interest float64
	const maxMonths = 600 // 50 years
	for month := 1; month <= maxMonths; month++ {
		left := budget
		active := 0
		for _, x := range list {
			if x.bal <= 0.5 {
				continue
			}
			active++
			in := x.bal * debts[x.i].APR / 1200
			x.bal += in
			interest += in
		}
		if active == 0 {
			break
		}
		// Minimums first.
		for _, x := range list {
			if x.bal <= 0.5 {
				continue
			}
			pay := math.Min(float64(debts[x.i].MinCents), x.bal)
			if strategy == "minimum" {
				x.bal -= pay
				continue
			}
			pay = math.Min(pay, left)
			x.bal -= pay
			left -= pay
		}
		// The rest goes to debts in plan order.
		if strategy != "minimum" {
			for _, x := range list {
				if left <= 0 {
					break
				}
				if x.bal <= 0.5 {
					continue
				}
				pay := math.Min(left, x.bal)
				x.bal -= pay
				left -= pay
			}
		}
		for _, x := range list {
			if x.bal <= 0.5 && !paid(plan.Order, debts[x.i].AccountID) {
				x.bal = 0
				plan.Order = append(plan.Order, PayoffStep{AccountID: debts[x.i].AccountID, Month: month})
			}
		}
		if len(plan.Order) == len(list) {
			plan.Months = month
			break
		}
	}
	if len(plan.Order) < len(list) {
		plan.Never = true
	}
	plan.InterestCents = int64(math.Round(interest))
	return plan
}

func paid(order []PayoffStep, id uuid.UUID) bool {
	for _, p := range order {
		if p.AccountID == id {
			return true
		}
	}
	return false
}

// SetDebtDetails stores the rate and/or minimum the person typed (nil clears it).
func (s *Service) SetDebtDetails(ctx context.Context, user string, accountID uuid.UUID, apr *float64, minCents *int64) error {
	if (apr != nil && (*apr < 0 || *apr > 100 || math.IsNaN(*apr))) || (minCents != nil && (*minCents < 0 || *minCents > 100_000_000_00)) {
		return fmt.Errorf("%w: check the rate and the minimum payment", ErrInvalid)
	}
	tag, err := s.pool.Exec(ctx, `INSERT INTO fin_debts (account_id, user_id, user_apr, user_min_cents)
		SELECT id, user_id, $3, $4 FROM fin_accounts WHERE id = $1 AND user_id = $2 AND type IN ('credit', 'loan')
		ON CONFLICT (account_id) DO UPDATE SET user_apr = $3, user_min_cents = $4, updated_at = now()`, accountID, user, apr, minCents)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// EnableDebts asks the person's banks for card and loan details (this starts
// Plaid's Liabilities fee for each bank that has them).
func (s *Service) EnableDebts(ctx context.Context, user string) error {
	if !s.liabilities {
		return fmt.Errorf("%w: card details from banks aren't available yet", ErrInvalid)
	}
	items, err := s.items(ctx, user)
	if err != nil {
		return err
	}
	for _, it := range items {
		if err := s.refreshDebts(ctx, it); err != nil {
			log.Printf("[FIN] liabilities %s: %v", it.id, err)
		}
	}
	return nil
}

// maybeRefreshDebts updates card and loan details once a day after a sync,
// for banks where the planner is on.
func (s *Service) maybeRefreshDebts(ctx context.Context, itemID uuid.UUID) {
	if !s.liabilities {
		return
	}
	var on bool
	err := s.pool.QueryRow(ctx, `SELECT liabilities = 'on' AND (liabilities_at IS NULL OR liabilities_at < $2)
		FROM fin_items WHERE id = $1`, itemID, s.now().Add(-20*time.Hour)).Scan(&on)
	if err != nil || !on {
		return
	}
	it, err := s.itemByID(ctx, itemID)
	if err != nil {
		return
	}
	if err := s.refreshDebts(ctx, it); err != nil {
		log.Printf("[FIN] liabilities %s: %v", it.id, err)
	}
}

func (s *Service) itemByID(ctx context.Context, id uuid.UUID) (*item, error) {
	var user string
	if err := s.pool.QueryRow(ctx, `SELECT user_id FROM fin_items WHERE id = $1`, id).Scan(&user); err != nil {
		return nil, err
	}
	return s.item(ctx, user, id.String())
}

func (s *Service) refreshDebts(ctx context.Context, it *item) error {
	l, err := s.plaid.Liabilities(ctx, it.access)
	var pe *PlaidError
	if errors.As(err, &pe) {
		status := ""
		switch pe.Code {
		case "ADDITIONAL_CONSENT_REQUIRED":
			status = "consent"
		case "PRODUCTS_NOT_SUPPORTED", "NO_LIABILITY_ACCOUNTS", "PRODUCT_NOT_READY":
			status = "unsupported"
		}
		if status != "" {
			_, err := s.pool.Exec(ctx, `UPDATE fin_items SET liabilities = $2, liabilities_at = $3 WHERE id = $1`, it.id, status, s.now())
			return err
		}
	}
	if needsRelink(err) {
		_, _ = s.pool.Exec(ctx, `UPDATE fin_items SET status = 'relink' WHERE id = $1`, it.id)
		return nil
	}
	if err != nil {
		return err
	}
	type info struct {
		apr     *float64
		min     *float64
		due     string
		overdue bool
	}
	byAccount := map[string]info{}
	for _, c := range l.Credit {
		x := info{min: c.MinimumPayment, due: c.NextDue, overdue: c.IsOverdue != nil && *c.IsOverdue}
		for _, a := range c.APRs { // the purchase rate is what new spending and most balances pay
			if a.Type == "purchase_apr" || x.apr == nil {
				p := a.Percentage
				x.apr = &p
			}
		}
		byAccount[c.AccountID] = x
	}
	for _, st := range l.Student {
		byAccount[st.AccountID] = info{apr: st.Rate, min: st.MinimumPayment, due: st.NextDue, overdue: st.IsOverdue != nil && *st.IsOverdue}
	}
	for _, m := range l.Mortgage {
		byAccount[m.AccountID] = info{apr: m.Rate.Percentage, min: m.NextPayment, due: m.NextDue, overdue: m.PastDue != nil && *m.PastDue > 0}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for acct, x := range byAccount {
		var due *string
		if _, err := time.Parse("2006-01-02", x.due); err == nil {
			due = &x.due
		}
		var minCents *int64
		if x.min != nil {
			c := toCents(*x.min)
			minCents = &c
		}
		if _, err := tx.Exec(ctx, `INSERT INTO fin_debts (account_id, user_id, apr, min_cents, due_date, overdue)
			SELECT id, user_id, $3, $4, $5::date, $6 FROM fin_accounts WHERE plaid_account_id = $1 AND item_id = $2
			ON CONFLICT (account_id) DO UPDATE SET apr = $3, min_cents = $4, due_date = $5::date, overdue = $6, updated_at = now()`,
			acct, it.id, x.apr, minCents, due, x.overdue); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE fin_items SET liabilities = 'on', liabilities_at = $2 WHERE id = $1`, it.id, s.now()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ConsentToken opens Plaid so the person can allow card and loan details for
// a bank connected before the planner existed.
func (s *Service) ConsentToken(ctx context.Context, user, lang, itemID string) (string, error) {
	if !s.liabilities {
		return "", fmt.Errorf("%w: card details from banks aren't available yet", ErrInvalid)
	}
	it, err := s.item(ctx, user, itemID)
	if err != nil {
		return "", err
	}
	return s.plaid.LinkToken(ctx, user, lang, it.access, []string{"liabilities"})
}
