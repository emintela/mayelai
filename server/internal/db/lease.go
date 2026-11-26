package db

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

// holderID names this server process in job leases.
var holderID = func() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}()

// TryLease takes the named job for ttl if no other server holds it (or this
// one already does). It works through a connection pooler, unlike session
// advisory locks. Run the job only when it returns true.
func (s *Store) TryLease(ctx context.Context, name string, ttl time.Duration) (bool, error) {
	tag, err := s.pool.Exec(ctx, `INSERT INTO job_leases (name, holder, locked_until)
		VALUES ($1, $2, now() + $3::interval)
		ON CONFLICT (name) DO UPDATE SET holder = EXCLUDED.holder, locked_until = EXCLUDED.locked_until
		WHERE job_leases.locked_until < now() OR job_leases.holder = EXCLUDED.holder`,
		name, holderID, fmt.Sprintf("%d seconds", int(ttl.Seconds())))
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}
