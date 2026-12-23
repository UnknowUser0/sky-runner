# Batas dan keamanan

## Batas pemakaian

Batas dihitung per akun atau organisasi GitHub. Nilai bawaannya:

| Batas | Nilai bawaan | Bila tercapai |
|---|---|---|
| VM bersamaan | 4 | Job berikutnya menunggu |
| Job per hari | 200 | Job ditolak |
| Menit VM per hari | 600 | Job ditolak |
| Lama satu job | 360 menit | VM dihentikan |

Admin bisa mengubah nilai ini untuk semua orang atau untuk satu akun saja. Pemakaian Anda hari ini tampil di beranda dashboard. Hari dihitung dalam UTC.

## Isolasi

- Setiap job berjalan di VM sendiri dengan kernel sendiri, bukan di container bersama.
- VM tidak bisa menghubungi mesin host, VM lain, atau jaringan privat.
- VM dan disknya dihapus setelah satu job, jadi tidak ada yang terbawa ke job berikutnya.

## Job dari fork

Job dari fork ditolak secara bawaan. Pull request dari fork berisi kode orang lain, dan kode itu akan berjalan dengan akses internet dari mesin Anda. Admin bisa mengizinkannya per tenant.

## Yang disimpan sky-runner

sky-runner menyimpan nama repo, workflow, job, status, dan waktunya. Isi repo tidak disimpan. Log diambil dari GitHub saat Anda membukanya.
