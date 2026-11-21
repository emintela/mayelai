package fin

import (
	"context"
	"regexp"
	"strings"
	"time"
)

// ---------- money sent home ----------

// Money transfer services people use to send money to family abroad, as they
// show up in bank transaction names.
var remitters = []struct{ token, name string }{
	{"western union", "Western Union"}, {"moneygram", "MoneyGram"}, {"money gram", "MoneyGram"},
	{"remitly", "Remitly"}, {"transferwise", "Wise"}, {"wise", "Wise"}, {"worldremit", "WorldRemit"},
	{"world remit", "WorldRemit"}, {"xoom", "Xoom"}, {"sendwave", "Sendwave"}, {"ria money", "Ria"},
	{"ria financial", "Ria"}, {"riamoneytransfer", "Ria"}, {"taptap send", "Taptap Send"}, {"taptapsend", "Taptap Send"},
	{"tap tap send", "Taptap Send"}, {"small world", "Small World"}, {"lemfi", "LemFi"}, {"afriex", "Afriex"},
	{"nala", "NALA"}, {"mukuru", "Mukuru"}, {"boss revolution", "Boss Revolution"}, {"pangea", "Pangea"},
	{"azimo", "Azimo"}, {"m-pesa", "M-Pesa"}, {"mpesa", "M-Pesa"}, {"orange money", "Orange Money"},
	{"airtel money", "Airtel Money"}, {"mtn momo", "MTN MoMo"}, {"sendvalu", "SendValu"}, {"chipper cash", "Chipper Cash"},
	{"intermex", "Intermex"}, {"viamericas", "Viamericas"}, {"sigue", "Sigue"}, {"ace money transfer", "ACE Money Transfer"},
}

var (
	remitRe  []*regexp.Regexp // one per remitter, whole words
	remitSQL string           // the same words for Postgres (\y = word boundary)
)

func init() {
	parts := make([]string, len(remitters))
	for i, r := range remitters {
		remitRe = append(remitRe, regexp.MustCompile(`(?i)\b`+regexp.QuoteMeta(r.token)+`\b`))
		parts[i] = `\y` + strings.ReplaceAll(regexp.QuoteMeta(r.token), `\-`, `-`) + `\y`
	}
	remitSQL = strings.Join(parts, "|")
}

// remitter names the transfer service in a transaction, or "".
func remitter(name, merchant string) string {
	text := merchant + " " + name
	for i, re := range remitRe {
		if re.MatchString(text) {
			return remitters[i].name
		}
	}
	return ""
}

type MonthTotal struct {
	Month string `json:"month"` // YYYY-MM
	Cents int64  `json:"cents"`
}

type SentTxn struct {
	Date        string `json:"date"`
	Service     string `json:"service"`
	AmountCents int64  `json:"amount_cents"`
}

// SentHome: money sent through transfer services, this month and the last 6.
type SentHome struct {
	Currency       string          `json:"currency"`
	MonthCents     int64           `json:"month_cents"`
	LastMonthCents int64           `json:"last_month_cents"`
	SixMonthsCents int64           `json:"six_months_cents"`
	Months         []MonthTotal    `json:"months"`     // oldest first, 6 months ending this month
	ByService      []CategorySpend `json:"by_service"` // last 6 months, biggest first (Category = service name)
	Recent         []SentTxn       `json:"recent"`
}

func (s *Service) SentHome(ctx context.Context, user string, today time.Time) (*SentHome, error) {
	cur, _, err := s.mainCurrency(ctx, user)
	if err != nil {
		return nil, err
	}
	start := monthStart(today).AddDate(0, -5, 0)
	rows, err := s.pool.Query(ctx, `SELECT date, name, merchant_name, amount_cents FROM fin_transactions
		WHERE user_id = $1 AND currency = $2 AND date >= $3 AND amount_cents > 0 AND category <> 'INCOME'
			AND (name || ' ' || merchant_name) ~* $4
		ORDER BY date DESC`, user, cur, start, remitSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &SentHome{Currency: cur, Months: []MonthTotal{}, ByService: []CategorySpend{}, Recent: []SentTxn{}}
	byMonth := map[string]int64{}
	byService := map[string]int64{}
	this, last := today.Format("2006-01"), monthStart(today).AddDate(0, -1, 0).Format("2006-01")
	for rows.Next() {
		var d time.Time
		var name, merchant string
		var cents int64
		if err := rows.Scan(&d, &name, &merchant, &cents); err != nil {
			return nil, err
		}
		svc := remitter(name, merchant)
		if svc == "" {
			continue
		}
		m := d.Format("2006-01")
		byMonth[m] += cents
		byService[svc] += cents
		out.SixMonthsCents += cents
		if len(out.Recent) < 5 {
			out.Recent = append(out.Recent, SentTxn{Date: d.Format("2006-01-02"), Service: svc, AmountCents: cents})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := 0; i < 6; i++ {
		m := start.AddDate(0, i, 0).Format("2006-01")
		out.Months = append(out.Months, MonthTotal{Month: m, Cents: byMonth[m]})
	}
	out.MonthCents, out.LastMonthCents = byMonth[this], byMonth[last]
	for name, c := range byService {
		out.ByService = append(out.ByService, CategorySpend{Category: name, Cents: c})
	}
	sortSpend(out.ByService)
	return out, nil
}

func sortSpend(list []CategorySpend) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && (list[j].Cents > list[j-1].Cents || (list[j].Cents == list[j-1].Cents && list[j].Category < list[j-1].Category)); j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

// ---------- safe to spend ----------

// SafeToSpend is what's left to spend freely until the end of the month:
// bank cash, minus bills still expected this month, minus what the budgets
// keep for the rest of the month.
type SafeToSpend struct {
	SafeCents    int64       `json:"safe_cents"` // can be negative
	CashCents    int64       `json:"cash_cents"`
	BillsCents   int64       `json:"bills_cents"`
	BudgetsCents int64       `json:"budgets_cents"`
	PerDayCents  int64       `json:"per_day_cents"`
	DaysLeft     int         `json:"days_left"` // including today
	Until        string      `json:"until"`     // last day of the month
	Bills        []Recurring `json:"bills"`
}

func (s *Service) SafeToSpend(ctx context.Context, user string, today time.Time) (*SafeToSpend, error) {
	cur, connected, err := s.mainCurrency(ctx, user)
	if err != nil || !connected {
		return nil, err
	}
	out := &SafeToSpend{Bills: []Recurring{}}
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT coalesce(sum(coalesce(available_cents, current_cents)), 0)::bigint, count(*) FROM fin_accounts
		WHERE user_id = $1 AND type = 'depository' AND currency = $2 AND coalesce(available_cents, current_cents) IS NOT NULL`, user, cur).Scan(&out.CashCents, &n); err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, nil // no bank cash to start from (only cards or loans)
	}
	first := monthStart(today)
	end := first.AddDate(0, 1, -1)
	out.Until = end.Format("2006-01-02")
	out.DaysLeft = end.Day() - today.Day() + 1

	// Bills not paid yet this month and expected by its end.
	rec, err := s.Recurring(ctx, user, cur, today)
	if err != nil {
		return nil, err
	}
	billsIn := map[string]int64{}
	for _, r := range rec {
		if r.last.Before(first) && !r.last.AddDate(0, 1, 0).After(end) {
			out.Bills = append(out.Bills, r)
			out.BillsCents += r.MonthlyCents
			billsIn[r.Category] += r.MonthlyCents
		}
	}

	// What budgets keep for the rest of the month, beyond those bills.
	b, err := s.Budgets(ctx, user, today, today)
	if err != nil {
		return nil, err
	}
	if b.Overall != nil {
		left := max(b.Overall.AmountCents-b.Overall.SpentCents, 0)
		out.BudgetsCents = max(left-out.BillsCents, 0)
	} else {
		for _, x := range b.Budgets {
			out.BudgetsCents += max(x.AmountCents-x.SpentCents-billsIn[x.Category], 0)
		}
	}
	out.SafeCents = out.CashCents - out.BillsCents - out.BudgetsCents
	if out.SafeCents > 0 && out.DaysLeft > 0 {
		out.PerDayCents = out.SafeCents / int64(out.DaysLeft)
	}
	return out, nil
}

// ---------- subscriptions ----------

// Subscriptions: payments that come back every month at about the same amount.
type Subscriptions struct {
	Currency     string      `json:"currency"`
	MonthlyCents int64       `json:"monthly_cents"`
	YearlyCents  int64       `json:"yearly_cents"`
	Items        []Recurring `json:"items"`
}

func (s *Service) Subscriptions(ctx context.Context, user string, today time.Time) (*Subscriptions, error) {
	cur, _, err := s.mainCurrency(ctx, user)
	if err != nil {
		return nil, err
	}
	rec, err := s.Recurring(ctx, user, cur, today)
	if err != nil {
		return nil, err
	}
	out := &Subscriptions{Currency: cur, Items: rec}
	if out.Items == nil {
		out.Items = []Recurring{}
	}
	for _, r := range rec {
		out.MonthlyCents += r.MonthlyCents
	}
	out.YearlyCents = out.MonthlyCents * 12
	return out, nil
}
