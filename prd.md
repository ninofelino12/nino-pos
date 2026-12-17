Buat aplikasi kasir lengkap bernama FELINO POS.

Repository utama:
https://github.com/felinonino500-maker/felino-mod

Pelajari:
- README.md
- SKILL.md
- go.mod
- docs/
- examples/
- Source code package yang relevan

Gunakan felino-mod semaksimal mungkin
sesuai API yang benar-benar tersedia.

====================================
ATURAN TEKNOLOGI
====================================

WAJIB:

Backend:
- Golang
- net/http
- html/template
- Go embed
- felino-mod

Frontend:
- HTML5 biasa
- Pico CSS v2
- Vanilla JavaScript
- CSS tambahan seminimal mungkin

DILARANG:
- React
- Vue
- Angular
- Next.js
- Vite
- Tailwind
- Bootstrap
- SPA framework
- Node.js build system

Gunakan Server Side Rendering (SSR).

HTML dirender langsung oleh Golang
menggunakan html/template.

Gunakan go:embed untuk menyatukan:
- HTML templates
- CSS
- JavaScript
- Icon
- Static assets

Target akhir adalah satu binary Go
yang dapat menjalankan seluruh aplikasi.

Konfigurasi rahasia tetap menggunakan
environment variables.

====================================
DESAIN VISUAL
====================================

Gunakan gaya visual yang terinspirasi
dari Odoo ERP.

Karakter desain:

- Minimalis modern
- Enterprise dashboard
- Bersih dan profesional
- Dominan putih
- Abu-abu lembut
- Aksen ungu elegan
- Border tipis
- Sudut sedikit membulat
- Tipografi rapi
- Banyak ruang putih
- Tidak menggunakan efek berlebihan

Pico CSS menjadi fondasi utama.

Tambahkan custom CSS hanya untuk:
- Sidebar
- Navbar
- Data table
- Toolbar
- Status badge
- Modal
- Layout POS

Jangan membuat ulang seluruh
komponen standar Pico CSS.

====================================
GAYA TABEL ODOO
====================================

SELURUH modul data menggunakan
gaya List View seperti Odoo.

Contoh modul:
- Produk
- Kategori
- Supplier
- Pelanggan
- Karyawan
- Stok
- Pembelian
- Penjualan
- Transaksi
- Laporan

Setiap halaman tabel wajib memiliki:

1. Judul halaman
2. Tombol New
3. Search bar
4. Filter
5. Group By
6. Sort
7. Pagination
8. Checkbox per baris
9. Select All
10. Bulk Actions
11. Kolom yang bisa diatur
12. Status badge
13. Row click untuk membuka detail

DESAIN TABEL:

- Header abu-abu sangat muda
- Border horizontal tipis
- Tanpa border vertikal berlebihan
- Row hover lembut
- Padding kompak
- Alignment angka ke kanan
- Teks rata kiri
- Status menggunakan badge kecil
- Sticky table header bila diperlukan
- Horizontal scroll pada layar kecil

Buat tabel nyaman digunakan untuk
ribuan data.

Filtering, sorting, dan pagination
harus diproses secara server-side.

====================================
FORM VIEW ODOO
====================================

Saat pengguna membuka sebuah record,
tampilkan halaman detail bergaya Odoo.

Struktur:

- Breadcrumb navigasi
- Tombol Edit
- Tombol Save
- Tombol Discard
- Status record
- Form utama
- Tab informasi tambahan

Contoh halaman produk:

Tab:
- General Information
- Inventory
- Pricing
- Purchase
- History

Gunakan HTML form biasa.

Pengiriman data menggunakan HTTP POST.

Setelah berhasil, gunakan redirect
ke halaman detail atau daftar.

Tidak perlu SPA.

====================================
HALAMAN KASIR
====================================

Halaman khusus POS menggunakan
layout yang berbeda dari dashboard.

Desain:

KIRI:
- Search produk
- Barcode input
- Grid produk
- Filter kategori

KANAN:
- Daftar belanja
- Jumlah item
- Diskon
- Pajak
- Total
- Tombol pembayaran

Gunakan Vanilla JavaScript untuk:
- Menambah item
- Mengubah jumlah
- Menghitung total sementara
- Menghapus item
- Menampilkan form pembayaran

Backend Go WAJIB menghitung ulang
semua nominal sebelum menyimpan transaksi.

Jangan mempercayai perhitungan browser.

====================================
FITUR APLIKASI
====================================

Implementasikan semua modul:

1. Dashboard
2. Point of Sale
3. Produk
4. Kategori
5. Stok
6. Supplier
7. Pembelian
8. Pelanggan
9. Member
10. Karyawan
11. Shift Kasir
12. Penjualan
13. Refund
14. Laporan
15. Multi Cabang
16. Pengaturan

Integrasikan fitur felino-mod:

- Neon PostgreSQL read-only
- Firebase RTDB realtime
- Sinkronisasi data antar cabang
- Autentikasi dan sesi pengguna
- Manajemen role pengguna
- Log aktivitas
- Export data (CSV)
- Upload file (foto produk, logo)

====================================
RINCIAN MODUL
====================================

Dashboard
- Ringkasan penjualan hari ini
- Jumlah transaksi
- Produk terlaris
- Stok menipis
- Grafik penjualan 7 hari terakhir

Point of Sale
- Pilih produk lewat grid, search, atau barcode
- Keranjang belanja
- Diskon per item dan per transaksi
- Pajak
- Pilih pelanggan atau member
- Pilih metode bayar: tunai, kartu, QRIS
- Hitung kembalian
- Simpan transaksi dan kurangi stok
- Cetak struk dari browser

Produk
- Field: SKU, barcode, nama, kategori, satuan,
  harga beli, harga jual, stok minimum, foto,
  status aktif
- Varian produk bila diperlukan

Kategori
- Nama, deskripsi, status aktif

Stok
- Stok per cabang
- Penyesuaian stok masuk dan keluar
- Riwayat mutasi stok
- Peringatan stok menipis

Supplier
- Nama, kontak, alamat, catatan

Pembelian
- Buat pesanan pembelian
- Daftar item dan harga beli
- Terima barang dan tambahkan stok
- Status: draft, dipesan, diterima, batal

Pelanggan
- Nama, telepon, alamat, email
- Riwayat transaksi

Member
- Pelanggan dengan poin
- Poin bertambah dari transaksi
- Penukaran poin

Karyawan
- Data karyawan, jabatan, cabang
- Akun login dan role

Shift Kasir
- Buka shift dengan saldo awal
- Tutup shift dengan saldo akhir
- Ringkasan penjualan per shift

Penjualan
- Daftar transaksi dengan filter tanggal,
  cabang, kasir, status
- Detail transaksi
- Cetak ulang struk

Refund
- Pilih transaksi
- Pilih item yang diretur
- Kembalikan stok
- Status: diminta, disetujui, selesai

Laporan
- Laporan penjualan harian dan bulanan
- Laporan laba kotor
- Laporan stok
- Laporan per kasir dan per cabang
- Export CSV

Multi Cabang
- CRUD cabang
- Filter data berdasarkan cabang
- Stok dan transaksi per cabang

Pengaturan
- Profil toko, logo, alamat, telepon
- Pajak default
- Format struk
- Manajemen pengguna

====================================
ROLE PENGGUNA
====================================

Admin
- Akses penuh ke semua modul

Manajer
- Semua modul kecuali pengaturan pengguna

Kasir
- POS, shift kasir, penjualan, refund

Gudang
- Produk, kategori, stok, supplier, pembelian

====================================
DATA DAN BASIS DATA
====================================

Sumber data utama mengikuti felino-mod.
Gunakan Neon PostgreSQL read-only untuk
membaca data yang tersedia.

Tabel minimum:

- users
- branches
- categories
- products
- stocks
- stock_movements
- suppliers
- purchases
- purchase_items
- customers
- members
- employees
- shifts
- sales
- sale_items
- refunds
- settings
- activity_logs

Semua nominal uang disimpan sebagai integer
(dalam satuan rupiah) atau desimal yang aman.

Semua tabel memiliki:
- id
- created_at
- updated_at

====================================
RUTE HALAMAN
====================================

Gunakan pola rute berikut:

- GET  /                     -> Dashboard
- GET  /pos                  -> Halaman kasir
- POST /pos/checkout         -> Simpan transaksi
- GET  /products             -> Daftar produk
- GET  /products/new         -> Form produk baru
- POST /products             -> Simpan produk
- GET  /products/{id}        -> Detail produk
- POST /products/{id}        -> Update produk
- POST /products/{id}/delete -> Hapus produk
- Dan pola serupa untuk semua modul lain

Semua aksi daftar memakai query string:
- ?q= untuk search
- ?filter= untuk filter
- ?group= untuk group by
- ?sort= untuk sort
- ?page= untuk pagination

Bulk action dikirim lewat POST
dengan daftar id yang dicentang.

====================================
KEAMANAN
====================================

- Password di-hash dengan bcrypt
- Sesi memakai cookie HttpOnly dan Secure
- Semua form POST memakai CSRF token
- Validasi input di server
- Escape output di template
- Cek role di server untuk setiap aksi
- Jangan pernah menyimpan rahasia di kode

====================================
STRUKTUR FOLDER
====================================

- cmd/server/main.go
- internal/config
- internal/database
- internal/handler
- internal/model
- internal/service
- internal/middleware
- internal/helper
- web/templates
- web/static/css
- web/static/js
- web/static/icons

Gunakan go:embed pada folder web.

====================================
KRITERIA SELESAI
====================================

1. Aplikasi berjalan sebagai satu binary Go
2. Semua 16 modul dapat dipakai
3. Semua tabel memakai List View Odoo
4. POS menghitung ulang total di server
5. Login dan role berjalan
6. Filter, sort, pagination server-side berjalan
7. Export CSV berjalan
8. Tidak memakai framework yang dilarang
9. Kode lolos `go vet` dan `go build`
10. README berisi cara menjalankan aplikasi
