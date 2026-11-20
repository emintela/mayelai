package fin

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// BankLimitError: the person's plan doesn't allow another bank.
type BankLimitError struct {
	Limit int
	Plan  string
}

func (e *BankLimitError) Error() string {
	return fmt.Sprintf("fin: %s plan allows %d bank(s)", e.Plan, e.Limit)
}

// CanConnect checks the plan's bank limit (0 = no plan limit) before Plaid
// Link opens, so no bank connection (and no Plaid fee) starts beyond it.
func (s *Service) CanConnect(ctx context.Context, user, plan string, limit int) error {
	if limit <= 0 {
		return nil
	}
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM fin_items WHERE user_id = $1`, user).Scan(&n); err != nil {
		return err
	}
	if n >= limit {
		return &BankLimitError{Limit: limit, Plan: plan}
	}
	return nil
}

// Seen records that the person is using Mayel'AI (at most once an hour), which
// keeps their banks connected and cancels a pending disconnect notice.
func (s *Service) Seen(ctx context.Context, user string) {
	if s == nil {
		return
	}
	now := s.now()
	if _, err := s.pool.Exec(ctx, `UPDATE fin_items SET seen_at = $2, notice_at = NULL
		WHERE user_id = $1 AND (seen_at < $3 OR notice_at IS NOT NULL)`, user, now, now.Add(-time.Hour)); err != nil {
		log.Printf("[FIN] seen: %v", err)
	}
}

// Inactive banks: a notice after warnAfter without use, then the bank is
// disconnected grace later (stopping its Plaid fee). Run on a timer.
func (s *Service) PruneInactive(ctx context.Context, warnAfter, grace time.Duration) {
	if s == nil {
		return
	}
	now := s.now()
	type row struct {
		id         uuid.UUID
		user, name string
		access     []byte
	}
	collect := func(sql string, args ...any) []row {
		rows, err := s.pool.Query(ctx, sql, args...)
		if err != nil {
			log.Printf("[FIN] inactive: %v", err)
			return nil
		}
		out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
			var x row
			return x, r.Scan(&x.id, &x.user, &x.name, &x.access)
		})
		if err != nil {
			log.Printf("[FIN] inactive: %v", err)
		}
		return out
	}

	// 1. Notice.
	for _, x := range collect(`SELECT id, user_id, institution_name, access_token FROM fin_items
		WHERE notice_at IS NULL AND seen_at < $1 LIMIT 500`, now.Add(-warnAfter)) {
		if _, err := s.pool.Exec(ctx, `UPDATE fin_items SET notice_at = $2 WHERE id = $1`, x.id, now); err != nil {
			log.Printf("[FIN] inactive notice: %v", err)
			continue
		}
		s.addAlert(ctx, x.user, Alert{Kind: "bank_inactive", Name: clip(x.name, 60), key: "inactive:" + x.id.String() + ":" + now.Format("2006-01-02")})
	}

	// 2. Disconnect after the grace period, unless they came back.
	for _, x := range collect(`SELECT id, user_id, institution_name, access_token FROM fin_items
		WHERE notice_at IS NOT NULL AND notice_at < $1 AND seen_at < notice_at LIMIT 500`, now.Add(-grace)) {
		access, err := s.seal.open(x.access)
		if err == nil {
			if err := s.plaid.RemoveItem(ctx, access); err != nil {
				log.Printf("[FIN] inactive remove at Plaid: %v", err)
				continue // try again next time, so the Plaid fee really stops
			}
		}
		if _, err := s.pool.Exec(ctx, `DELETE FROM fin_items WHERE id = $1`, x.id); err != nil {
			log.Printf("[FIN] inactive delete: %v", err)
			continue
		}
		log.Printf("[FIN] disconnected an inactive bank")
		s.addAlert(ctx, x.user, Alert{Kind: "bank_removed", Name: clip(x.name, 60), key: "removed:" + x.id.String()})
	}
}
