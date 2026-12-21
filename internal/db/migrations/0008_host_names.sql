-- Nama host ditentukan admin saat menambah host (terikat ke join token), dan host yang
-- dicabut tidak lagi menahan namanya serta bisa dihapus sepenuhnya.
ALTER TABLE host_join_tokens ADD COLUMN host_name TEXT;

ALTER TABLE hosts DROP CONSTRAINT hosts_name_key;
CREATE UNIQUE INDEX hosts_name_live ON hosts (name) WHERE status <> 'revoked';

ALTER TABLE host_join_tokens DROP CONSTRAINT host_join_tokens_used_by_host_fkey,
    ADD CONSTRAINT host_join_tokens_used_by_host_fkey FOREIGN KEY (used_by_host) REFERENCES hosts (id) ON DELETE SET NULL;
ALTER TABLE vm_requests DROP CONSTRAINT vm_requests_claimed_by_host_fkey,
    ADD CONSTRAINT vm_requests_claimed_by_host_fkey FOREIGN KEY (claimed_by_host) REFERENCES hosts (id) ON DELETE SET NULL;
ALTER TABLE vms DROP CONSTRAINT vms_host_id_fkey,
    ADD CONSTRAINT vms_host_id_fkey FOREIGN KEY (host_id) REFERENCES hosts (id) ON DELETE CASCADE;
