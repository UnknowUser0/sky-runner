-- Daftar berhalaman dan sidik jari SSE membaca ujung index, bukan seluruh tabel.
CREATE INDEX jobs_queued ON jobs (queued_at DESC, id DESC);
CREATE INDEX jobs_running ON jobs (installation_id) WHERE status = 'running';
CREATE INDEX jobs_updated ON jobs (updated_at);
CREATE INDEX vm_requests_updated ON vm_requests (updated_at);
CREATE INDEX vms_updated ON vms (updated_at);
CREATE INDEX vms_host_created ON vms (host_id, created_at);
CREATE INDEX vms_tenant_stopped ON vms (installation_id, coalesce(stopped_at, 'infinity'));
CREATE INDEX vm_requests_waiting ON vm_requests (created_at) WHERE status = 'pending';
