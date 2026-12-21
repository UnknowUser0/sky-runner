-- Detail mesin host (OS, kernel, model CPU, KVM, dst.) yang dikirim agent di setiap heartbeat.
ALTER TABLE hosts ADD COLUMN info JSONB NOT NULL DEFAULT '{}';
