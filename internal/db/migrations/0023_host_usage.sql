-- Pemakaian mesin host per menit, untuk grafik di konsol. Tiap baris adalah jumlah dari beberapa laporan agent.
CREATE TABLE host_usage (
  host_id TEXT NOT NULL REFERENCES hosts (id) ON DELETE CASCADE,
  t TIMESTAMPTZ NOT NULL,        -- awal menit
  n INT NOT NULL,                -- jumlah laporan; persen dibagi n
  sec DOUBLE PRECISION NOT NULL, -- lama yang tercakup; byte dibagi sec menjadi kecepatan
  cpu DOUBLE PRECISION NOT NULL,
  mem DOUBLE PRECISION NOT NULL,
  disk DOUBLE PRECISION NOT NULL,
  read_bytes BIGINT NOT NULL,
  write_bytes BIGINT NOT NULL,
  rx_bytes BIGINT NOT NULL,
  tx_bytes BIGINT NOT NULL,
  PRIMARY KEY (host_id, t)
);
CREATE INDEX host_usage_t ON host_usage (t); -- pembersihan
