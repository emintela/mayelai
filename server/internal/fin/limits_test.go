package fin

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestBankLimitAndInactive(t *testing.T) {
	s, fp := newTestService(t)
	ctx := context.Background()
	var mu sync.Mutex
	var sent []string
	s.WithNotifier(func(user string, a Alert, _ AlertSettings) {
		mu.Lock()
		sent = append(sent, user+":"+a.Kind+":"+a.Name)
		mu.Unlock()
	})

	if err := s.CanConnect(ctx, "alice", "free", 1); err != nil {
		t.Fatalf("first bank: %v", err)
	}
	if err := s.Connect(ctx, "alice", "public-sandbox-x", "ins_1", "First Platypus Bank"); err != nil {
		t.Fatal(err)
	}
	var le *BankLimitError
	if err := s.CanConnect(ctx, "alice", "free", 1); !errors.As(err, &le) || le.Limit != 1 || le.Plan != "free" {
		t.Fatalf("second bank on free: %v", err)
	}
	if err := s.CanConnect(ctx, "alice", "pro", 0); err != nil {
		t.Fatalf("pro: %v", err)
	}

	start := time.Now()
	at := func(days int) { s.now = func() time.Time { return start.Add(time.Duration(days) * 24 * time.Hour) } }
	warn, grace := 60*24*time.Hour, 15*24*time.Hour
	count := func(sql string) (n int) {
		_ = s.pool.QueryRow(ctx, sql).Scan(&n)
		return
	}

	// Day 30: nothing yet. Day 61: a notice.
	at(30)
	s.PruneInactive(ctx, warn, grace)
	if len(sent) != 0 {
		t.Fatalf("early notice: %v", sent)
	}
	at(61)
	s.PruneInactive(ctx, warn, grace)
	s.PruneInactive(ctx, warn, grace) // only once
	if len(sent) != 1 || sent[0] != "alice:bank_inactive:First Platypus Bank" {
		t.Fatalf("notice: %v", sent)
	}
	// They come back: no disconnect.
	at(62)
	s.Seen(ctx, "alice")
	at(80)
	s.PruneInactive(ctx, warn, grace)
	if fp.removed || count(`SELECT count(*) FROM fin_items WHERE notice_at IS NOT NULL`) != 0 || len(sent) != 1 {
		t.Fatalf("came back but still pending: removed=%v %v", fp.removed, sent)
	}

	// Gone again: notice at day 123, disconnected 15 days later.
	at(123)
	s.PruneInactive(ctx, warn, grace)
	at(130)
	s.PruneInactive(ctx, warn, grace)
	if fp.removed || len(sent) != 2 {
		t.Fatalf("removed during grace: %v %v", fp.removed, sent)
	}
	at(139)
	s.PruneInactive(ctx, warn, grace)
	if !fp.removed || count(`SELECT count(*) FROM fin_items`) != 0 || count(`SELECT count(*) FROM fin_accounts`) != 0 {
		t.Fatalf("not disconnected: removed=%v", fp.removed)
	}
	if len(sent) != 3 || sent[2] != "alice:bank_removed:First Platypus Bank" {
		t.Fatalf("removed alert: %v", sent)
	}
	if list, _, _ := s.Alerts(ctx, "alice"); len(list) != 3 || list[0].Kind != "bank_removed" {
		t.Fatalf("alerts: %+v", list)
	}
	// With no bank left they can connect again on free.
	if err := s.CanConnect(ctx, "alice", "free", 1); err != nil {
		t.Fatalf("reconnect: %v", err)
	}
}
