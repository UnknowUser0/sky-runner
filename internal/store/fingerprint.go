package store

import "context"

// Fingerprint: sidik jari ringan per topik data konsol. Nilainya berubah bila
// datanya berubah; dipakai SSE untuk memberi tahu browser kapan harus memuat ulang.
func (s *Store) Fingerprint(ctx context.Context) (map[string]string, error) {
	var hosts, jobs, tenants, users, labels, notifs, settings string
	err := s.Pool.QueryRow(ctx, `SELECT
	  (SELECT coalesce(md5(string_agg(id || status || coalesce(last_heartbeat_at::text, ''), ',' ORDER BY id)), '') FROM hosts),
	  (SELECT count(*) || '/' || coalesce(max(updated_at)::text, '') FROM jobs)
	    || (SELECT count(*) || '/' || coalesce(max(updated_at)::text, '') FROM vm_requests)
	    || (SELECT count(*) || '/' || coalesce(max(updated_at)::text, '') FROM vms),
	  (SELECT count(*) || '/' || coalesce(max(updated_at)::text, '') FROM tenants),
	  (SELECT coalesce(md5(string_agg(id || role || disabled::text || coalesce(github_login, ''), ',' ORDER BY id)), '') FROM users)
	    || (SELECT count(*)::text FROM invites),
	  (SELECT coalesce(md5(string_agg(name || vcpu || memory_mib || disk_gib || enabled::text, ',' ORDER BY name)), '') FROM labels),
	  (SELECT count(*) || '/' || coalesce(max(id), 0) FROM notifications),
	  (SELECT coalesce(max(updated_at)::text, '') FROM settings)`).
		Scan(&hosts, &jobs, &tenants, &users, &labels, &notifs, &settings)
	if err != nil {
		return nil, err
	}
	return map[string]string{"hosts": hosts, "jobs": jobs, "tenants": tenants, "users": users,
		"labels": labels, "notifications": notifs, "settings": settings}, nil
}
