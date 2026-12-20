-- Tahap 3: admission (kebijakan fork), retry provisioning, dan pembersihan runner.

-- false = request menunggu cek fork (repo publik). Claim hanya mengambil yang true.
ALTER TABLE vm_requests ADD COLUMN admitted BOOLEAN NOT NULL DEFAULT true;
-- Berapa kali request di-claim. Request yang VM-nya gagal sebelum boot diantrekan
-- ulang sampai 3 kali, setelah itu expired.
ALTER TABLE vm_requests ADD COLUMN attempts INT NOT NULL DEFAULT 0;
DROP INDEX vm_requests_pending;
CREATE INDEX vm_requests_pending ON vm_requests (created_at) WHERE status = 'pending' AND admitted;
CREATE INDEX vm_requests_admission ON vm_requests (created_at) WHERE status = 'pending' AND NOT admitted;

-- Satu request bisa punya lebih dari satu VM bila percobaan pertama gagal.
ALTER TABLE vms DROP CONSTRAINT vms_request_id_key;
CREATE INDEX vms_request_id ON vms (request_id);

-- true setelah registrasi runner di GitHub dipastikan terhapus (DELETE 204/404).
ALTER TABLE vms ADD COLUMN runner_cleaned BOOLEAN NOT NULL DEFAULT false;
CREATE INDEX vms_runner_cleanup ON vms (destroyed_at)
    WHERE github_runner_id IS NOT NULL AND NOT runner_cleaned AND status IN ('destroyed', 'failed');
