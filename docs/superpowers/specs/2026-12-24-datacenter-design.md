# Satu base image per host, Kubus di peta runner, dan datacenter di /capacity

Disetujui 2026-12-24.

## Base image
- Image hanya di disk utama. Hard link per VM ada di `<state>/image-pins/<id>`, lalu di-bind mount hanya-baca
  ke chroot di disk lain. Hard link itu menjaga image asal sandbox yang tidur tetap ada setelah image diperbarui.
- Salinan lama (`<disk>/sky-runner-vms/images`) dihapus saat agent mulai. Sandbox lama memakai hard link-nya sendiri.
- Konsekuensi: semua VM membaca sistemnya dari disk utama.

## Kubus
- Melompat di atas peta blok runner, menengok ke kursor, dan melompat tinggi saat runner bertambah.
- Tidak menutup angka, tidak menerima klik, diam bila gerakan dikurangi.

## Datacenter
- three.js, dimuat hanya di halaman ini. 1 host = 1 server 2U, 8 server per rak, 8 rak per baris, lantai persegi.
- Running, idle, mati: lampu dan tulisan. Satu layar besar menampilkan beban tiap server.
- Kubus dijalankan dengan WASD, panah, klik, atau sentuhan, dan menjelaskan benda di dekatnya.
- Gaya aula nyata: beton poles dengan pantulan, dinding putih, atap baja, jalur kabel, pendingin gantung.
- Scroll maju atau tombol POV: melihat dari mata Kubus. Scroll mundur keluar lagi.
- Layar monitoring melebar mengikuti jumlah server. Petaknya baru mengecil setelah dinding penuh.
- Tampilan angka lama tetap ada lewat tombol, dan dipakai bila WebGL tidak ada.
- Publik kini melihat jumlah, status, dan beban server. Nama dan id host tidak dikirim.

## Pilihan yang tidak diambil
- Reflink atau device-mapper: bergantung filesystem host.
- Isometrik 2D: lebih ringan, tetapi tidak bisa berjalan di antara rak.
