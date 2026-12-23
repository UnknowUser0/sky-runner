-- Repo privat: detail job-nya hanya untuk pemilik. Job lama tidak diketahui, jadi dianggap privat.
ALTER TABLE jobs ADD COLUMN repo_private boolean NOT NULL DEFAULT true;
