package db

import (
	"context"
	"testing"
	"time"

	"mayelai/server/internal/testdb"
)

func TestTryLease(t *testing.T) {
	_, url := testdb.New(t)
	ctx := context.Background()
	s, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if ok, err := s.TryLease(ctx, "job", time.Minute); err != nil || !ok {
		t.Fatalf("first lease: %v %v", ok, err)
	}
	if ok, _ := s.TryLease(ctx, "job", time.Minute); !ok {
		t.Fatal("the holder can renew its own lease")
	}
	// Another server can't take it while it's held...
	if _, err := s.pool.Exec(ctx, `UPDATE job_leases SET holder = 'other' WHERE name = 'job'`); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.TryLease(ctx, "job", time.Minute); ok {
		t.Fatal("took a lease another server holds")
	}
	// ...but can once it has expired.
	if _, err := s.pool.Exec(ctx, `UPDATE job_leases SET locked_until = now() - interval '1 second' WHERE name = 'job'`); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.TryLease(ctx, "job", time.Minute); !ok {
		t.Fatal("couldn't take an expired lease")
	}
	if ok, _ := s.TryLease(ctx, "other-job", time.Minute); !ok {
		t.Fatal("jobs are independent")
	}
}
