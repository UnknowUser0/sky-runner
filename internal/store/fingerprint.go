package store

import "context"

// recent: 50 baris yang terakhir berubah, dibaca dari ujung index updated_at. Lebih dari satu baris karena
// transaksi yang mulai lebih dulu bisa selesai belakangan dengan updated_at yang lebih lama.
func recent(table string) string {
	return `(SELECT coalesce(md5(string_agg(id || '/' || updated_at, ',' ORDER BY updated_at DESC, id)), '') FROM (SELECT id, updated_at FROM ` + table + ` ORDER BY updated_at DESC LIMIT 50) x)`
}

// Fingerprint: sidik jari ringan per topik data konsol. Nilainya berubah bila
// datanya berubah; dipakai SSE untuk memberi tahu browser kapan harus memuat ulang.
func (s *Store) Fingerprint(ctx context.Context) (map[string]string, error) {
	var hosts, jobs, tenants, users, labels, notifs, settings, sandboxes string
	err := s.Pool.QueryRow(ctx, `SELECT
	  (SELECT coalesce(md5(string_agg(id || status || coalesce(last_heartbeat_at::text, ''), ',' ORDER BY id)), '') FROM hosts),
	  `+recent("jobs")+` || `+recent("vm_requests")+` || `+recent("vms")+`,
	  (SELECT count(*) || '/' || coalesce(max(updated_at)::text, '') FROM tenants),
	  (SELECT coalesce(md5(string_agg(id || role || disabled::text || coalesce(github_login, ''), ',' ORDER BY id)), '') FROM users)
	    || (SELECT count(*)::text FROM invites),
	  (SELECT coalesce(md5(string_agg(name || vcpu || memory_mib || disk_gib || enabled::text, ',' ORDER BY name)), '') FROM labels),
	  (SELECT count(*) || '/' || coalesce(max(id), 0) FROM notifications),
	  (SELECT coalesce(max(updated_at)::text, '') FROM settings), `+recent("sandboxes")).
		Scan(&hosts, &jobs, &tenants, &users, &labels, &notifs, &settings, &sandboxes)
	if err != nil {
		return nil, err
	}
	return map[string]string{"hosts": hosts, "jobs": jobs, "tenants": tenants, "users": users,
		"labels": labels, "notifications": notifs, "settings": settings, "sandboxes": sandboxes}, nil
}
