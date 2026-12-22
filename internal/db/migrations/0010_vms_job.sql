-- Riwayat job di konsol mencari VM per job; tanpa indeks ini tiap baris memindai seluruh vms.
CREATE INDEX vms_job_id ON vms (job_id);
