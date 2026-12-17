# FELINO POS

Aplikasi kasir (Point of Sale) berbasis Go + SSR (`net/http`, `html/template`, `go:embed`) dengan UI bergaya Odoo, Pico CSS v2, dan Vanilla JavaScript. Semua aset (template, CSS, JS) tertanam dalam satu binary Go.

## Cara menjalankan

```bash
./run.sh
```

Skrip akan:
1. Build binary `felino-pos` dari `./cmd/server`
2. Menjalankan server di `http://localhost:8080` (log ke `data/server.log`)
3. Menunggu server siap, lalu membuka browser

Perintah lain:

```bash
./run.sh nobrowser   # jalankan tanpa membuka browser
./run.sh stop        # hentikan server
PORT=9090 ./run.sh   # ganti port
```

## Akun awal

| Role | Email | Password |
|---|---|---|
| Admin | admin@kasir.com | admin123 |
| Manajer | manajer@kasir.com | admin123 |
| Kasir | kasir@kasir.com | admin123 |
| Gudang | gudang@kasir.com | admin123 |

## Modul

Dashboard, Point of Sale, Produk, Kategori, Stok, Supplier, Pembelian, Pelanggan, Member, Karyawan, Shift Kasir, Penjualan, Refund, Laporan, Multi Cabang, Pengaturan, Pengguna, Integrasi.

## Penyimpanan dan integrasi

- Data aplikasi disimpan di SQLite: `data/felino.db`.
- Saat start, jika tabel produk masih kosong, aplikasi membaca data `pos_*` dari Neon PostgreSQL (read-only) lewat `felino-mod` dan mengimpornya ke SQLite. Import ulang bisa dilakukan dari halaman **Integrasi**.
- Setiap transaksi POS mengirim data ke Firebase Realtime Database (`realtime/sales/...`) lewat `felino-mod` jika `FIREBASE_DATABASE_URL` diatur.
- Konfigurasi rahasia diambil dari environment variables / file `.env` (tidak di-commit).

## Struktur folder

```
cmd/server/main.go        entry point
internal/app/             handler, auth, database, integrasi
internal/webui/           embed template & static (Pico CSS, CSS, JS)
run.sh                    skrip jalan + buka browser
prd.md                    spesifikasi produk
```
