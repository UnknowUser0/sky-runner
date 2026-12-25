package db

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
)

// Integration test dengan Postgres nyata. Jalankan:
//
//	SKY_TEST_DATABASE_URL=postgres://user:pass@localhost:5432/db?sslmode=disable go test ./internal/db/
//
// Database harus kosong; test menghapus skema public di awal.
func TestMigrateIdempotentAndConstraints(t *testing.T) {
	url := os.Getenv("SKY_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("SKY_TEST_DATABASE_URL tidak diset")
	}
	ctx := context.Background()
	pool, err := Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	for i := range 2 { // kedua kali harus no-op
		if err := Migrate(ctx, pool, log); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM schema_migrations`).Scan(&n); err != nil || n != 21 {
		t.Fatalf("schema_migrations = %d, %v", n, err)
	}

	mustExec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	mustFail := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err == nil {
			t.Fatalf("seharusnya ditolak: %s", sql)
		}
	}

	// Super admin: paling banyak satu, dan selalu berperan admin.
	mustExec(`INSERT INTO users (username, password_hash, super_admin) VALUES ('a@contoh.com', 'x', true)`)
	mustFail(`INSERT INTO users (username, password_hash, super_admin) VALUES ('b@contoh.com', 'x', true)`)
	mustFail(`INSERT INTO users (username, role, super_admin) VALUES ('c@contoh.com', 'user', true)`)
	mustFail(`UPDATE users SET role = 'user' WHERE username = 'a@contoh.com'`)

	mustExec(`INSERT INTO tenants (installation_id, account_login, account_type) VALUES (1, 'acme', 'Organization')`)
	mustFail(`INSERT INTO tenants (installation_id, account_login, account_type) VALUES (2, 'x', 'Enterprise')`)

	// Job rejected wajib punya alasan, job lain tidak boleh.
	mustFail(`INSERT INTO jobs (id, installation_id, repo_full_name, run_id, label, status) VALUES (10, 1, 'acme/a', 1, 'sky-runner-small', 'rejected')`)
	mustExec(`INSERT INTO jobs (id, installation_id, repo_full_name, run_id, label, status, reject_reason) VALUES (10, 1, 'acme/a', 1, 'sky-runner-x', 'rejected', 'unknown label')`)
	mustExec(`INSERT INTO jobs (id, installation_id, repo_full_name, run_id, label, status) VALUES (11, 1, 'acme/a', 1, 'sky-runner-small', 'queued')`)

	// Request claimed wajib punya host dan lease.
	mustExec(`INSERT INTO vm_requests (installation_id, job_id, label, vcpu, memory_mib, disk_gib, timeout_minutes) VALUES (1, 11, 'sky-runner-small', 2, 4096, 20, 60)`)
	mustFail(`UPDATE vm_requests SET status = 'claimed' WHERE job_id = 11`)

	// Nama VM wajib berprefix sr- (dipakai reconciler untuk mengenali runner milik kita).
	mustExec(`INSERT INTO hosts (id, name, token_hash, vcpu_total, memory_mib_total, disk_gib_total) VALUES ('h1', 'host-1', '\x01', 32, 65536, 500)`)
	mustFail(`INSERT INTO vms (id, request_id, host_id, installation_id, label, vcpu, memory_mib, disk_gib) SELECT 'vm-1', id, 'h1', 1, label, vcpu, memory_mib, disk_gib FROM vm_requests WHERE job_id = 11`)
	mustExec(`INSERT INTO vms (id, request_id, host_id, installation_id, label, vcpu, memory_mib, disk_gib) SELECT 'sr-h1-1', id, 'h1', 1, label, vcpu, memory_mib, disk_gib FROM vm_requests WHERE job_id = 11`)
}
