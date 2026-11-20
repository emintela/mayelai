package fin

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPayoff(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	debts := []Debt{
		{AccountID: a, BalanceCents: 100000, APR: 12, MinCents: 10000}, // $1,000 at 12%
		{AccountID: b, BalanceCents: 300000, APR: 24, MinCents: 15000}, // $3,000 at 24%
	}
	minOnly := payoff(debts, 0, "minimum")
	av := payoff(debts, 10000, "avalanche")
	sb := payoff(debts, 10000, "snowball")
	if minOnly.Never || av.Never || sb.Never {
		t.Fatalf("never: %+v %+v %+v", minOnly, av, sb)
	}
	// Paying more is faster and cheaper; highest rate first costs the least interest.
	if !(av.Months < minOnly.Months && av.InterestCents < minOnly.InterestCents && av.InterestCents <= sb.InterestCents) {
		t.Fatalf("minimum %+v avalanche %+v snowball %+v", minOnly, av, sb)
	}
	// Snowball sends the extra to the small debt, so it's gone sooner than with avalanche
	// (which sends it to the 24% card, paid off no later than with snowball).
	monthOf := func(p PayoffPlan, id uuid.UUID) int {
		for _, s := range p.Order {
			if s.AccountID == id {
				return s.Month
			}
		}
		return 0
	}
	if !(monthOf(sb, a) < monthOf(av, a)) || !(monthOf(av, b) <= monthOf(sb, b)) {
		t.Fatalf("order: avalanche %+v snowball %+v", av.Order, sb.Order)
	}
	// $1,000 at 12% with $100 a month: 11 months, about $58 interest.
	one := payoff(debts[:1], 0, "minimum")
	if one.Months != 11 || one.InterestCents < 5000 || one.InterestCents > 6500 {
		t.Fatalf("one debt: %+v", one)
	}
	// $10,000 at 24% with a $100 minimum never ends; $300 more does.
	big := []Debt{{AccountID: a, BalanceCents: 1_000_000, APR: 24, MinCents: 10000}}
	if p := payoff(big, 0, "minimum"); !p.Never {
		t.Fatalf("should never end: %+v", p)
	}
	if p := payoff(big, 30000, "avalanche"); p.Never || p.Months > 60 {
		t.Fatalf("with extra: %+v", p)
	}
	if p := payoff(nil, 0, "avalanche"); p.Months != 0 || p.Never {
		t.Fatalf("no debt: %+v", p)
	}
}

func TestDebts(t *testing.T) {
	s, fp := newTestService(t)
	s.WithLiabilities(true)
	ctx := context.Background()
	today := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)

	// New banks are asked to allow card details (not billed until used).
	if _, err := s.LinkToken(ctx, "alice", "en", ""); err != nil || len(fp.consent) != 1 || fp.consent[0] != "liabilities" {
		t.Fatalf("consent at connect: %v %v", fp.consent, err)
	}
	if err := s.Connect(ctx, "alice", "public-sandbox-x", "ins_1", "Bank"); err != nil {
		t.Fatal(err)
	}

	// Before turning it on: the card with estimates; no Liabilities call yet.
	v, err := s.Debts(ctx, "alice", 5000, today)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Debts) != 1 || v.Debts[0].Name != "Plaid Credit Card" || v.Debts[0].BalanceCents != 41025 || v.Debts[0].APRSource != "estimate" ||
		v.Debts[0].MinSource != "estimate" || v.Debts[0].MinCents != 2500 || v.Banks[0].Liabilities != "" || !v.Available {
		t.Fatalf("before: %+v", v)
	}
	for _, c := range fp.calls {
		if c == "/liabilities/get" {
			t.Fatal("liabilities asked before the person turned it on")
		}
	}

	// A bank connected before: Plaid needs the person's OK first.
	fp.noConsent = true
	if err := s.EnableDebts(ctx, "alice"); err != nil {
		t.Fatal(err)
	}
	if v, _ = s.Debts(ctx, "alice", 0, today); v.Banks[0].Liabilities != "consent" {
		t.Fatalf("consent: %+v", v.Banks)
	}
	if _, err := s.ConsentToken(ctx, "alice", "en", v.Banks[0].ID.String()); err != nil || len(fp.consent) != 1 {
		t.Fatalf("consent token: %v %v", fp.consent, err)
	}
	fp.noConsent = false
	if err := s.EnableDebts(ctx, "alice"); err != nil {
		t.Fatal(err)
	}
	v, _ = s.Debts(ctx, "alice", 5000, today)
	d := v.Debts[0]
	if v.Banks[0].Liabilities != "on" || d.APR != 24.99 || d.APRSource != "bank" || d.MinCents != 3500 || d.MinSource != "bank" || d.DueDate != "2026-11-12" {
		t.Fatalf("from bank: %+v %+v", v.Banks, d)
	}
	if v.Plans["avalanche"].Months == 0 || v.Plans["avalanche"].Months >= v.Plans["minimum"].Months {
		t.Fatalf("plans: %+v", v.Plans)
	}

	// The person's own numbers win; clearing them goes back to the bank's.
	apr, minC := 19.5, int64(6000)
	if err := s.SetDebtDetails(ctx, "alice", d.AccountID, &apr, &minC); err != nil {
		t.Fatal(err)
	}
	if v, _ = s.Debts(ctx, "alice", 0, today); v.Debts[0].APR != 19.5 || v.Debts[0].APRSource != "you" || v.Debts[0].MinCents != 6000 {
		t.Fatalf("typed: %+v", v.Debts[0])
	}
	if err := s.SetDebtDetails(ctx, "alice", d.AccountID, nil, nil); err != nil {
		t.Fatal(err)
	}
	if v, _ = s.Debts(ctx, "alice", 0, today); v.Debts[0].APRSource != "bank" {
		t.Fatalf("cleared: %+v", v.Debts[0])
	}
	bad := 150.0
	if err := s.SetDebtDetails(ctx, "alice", d.AccountID, &bad, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("150%%: %v", err)
	}
	if err := s.SetDebtDetails(ctx, "bob", d.AccountID, &apr, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone else's card: %v", err)
	}

	// Due in 2 days: an alert with the bank's minimum.
	var got []Alert
	s.WithNotifier(func(_ string, a Alert, _ AlertSettings) { got = append(got, a) })
	if err := s.checkAlerts(ctx, "alice", today, nil); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, a := range got {
		if a.Kind == "card_due" && a.Name == "Plaid Credit Card" && a.AmountCents == 3500 {
			found = true
		}
	}
	if !found {
		t.Fatalf("no card_due alert: %+v", got)
	}

	sum, err := s.Summary(ctx, "alice", today)
	if err != nil || !strings.Contains(sum, "DEBTS") || !strings.Contains(sum, "24.99% APR (bank)") || !strings.Contains(sum, "next due 2026-11-12") {
		t.Fatalf("summary: %v\n%s", err, sum)
	}
}
