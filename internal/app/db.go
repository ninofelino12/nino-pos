package app

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

const schemaSQL = `
CREATE TABLE IF NOT EXISTS users (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  email TEXT NOT NULL UNIQUE,
  password_hash TEXT NOT NULL DEFAULT '',
  role TEXT NOT NULL DEFAULT 'kasir',
  branch_id INTEGER DEFAULT 1,
  active INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
);
CREATE TABLE IF NOT EXISTS branches (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  code TEXT DEFAULT '',
  address TEXT DEFAULT '',
  phone TEXT DEFAULT '',
  active INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
);
CREATE TABLE IF NOT EXISTS categories (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  description TEXT DEFAULT '',
  active INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
);
CREATE TABLE IF NOT EXISTS products (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  sku TEXT DEFAULT '',
  barcode TEXT DEFAULT '',
  name TEXT NOT NULL,
  category_id INTEGER DEFAULT 0,
  unit TEXT DEFAULT 'pcs',
  purchase_price INTEGER NOT NULL DEFAULT 0,
  selling_price INTEGER NOT NULL DEFAULT 0,
  stock_min INTEGER NOT NULL DEFAULT 5,
  image_url TEXT DEFAULT '',
  active INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
);
CREATE TABLE IF NOT EXISTS stocks (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  product_id INTEGER NOT NULL,
  branch_id INTEGER NOT NULL,
  qty INTEGER NOT NULL DEFAULT 0,
  UNIQUE(product_id, branch_id)
);
CREATE TABLE IF NOT EXISTS stock_movements (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  product_id INTEGER NOT NULL,
  branch_id INTEGER DEFAULT 1,
  type TEXT NOT NULL,
  qty INTEGER NOT NULL,
  note TEXT DEFAULT '',
  ref TEXT DEFAULT '',
  user_id INTEGER DEFAULT 0,
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
);
CREATE TABLE IF NOT EXISTS suppliers (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  phone TEXT DEFAULT '',
  email TEXT DEFAULT '',
  address TEXT DEFAULT '',
  notes TEXT DEFAULT '',
  active INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
);
CREATE TABLE IF NOT EXISTS purchases (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  invoice_number TEXT NOT NULL UNIQUE,
  supplier_id INTEGER DEFAULT 0,
  branch_id INTEGER DEFAULT 1,
  notes TEXT DEFAULT '',
  status TEXT NOT NULL DEFAULT 'draft',
  total INTEGER NOT NULL DEFAULT 0,
  received_at TEXT DEFAULT '',
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
);
CREATE TABLE IF NOT EXISTS purchase_items (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  purchase_id INTEGER NOT NULL,
  product_id INTEGER NOT NULL,
  product_name TEXT DEFAULT '',
  qty INTEGER NOT NULL DEFAULT 0,
  price INTEGER NOT NULL DEFAULT 0,
  subtotal INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS customers (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  phone TEXT DEFAULT '',
  email TEXT DEFAULT '',
  address TEXT DEFAULT '',
  active INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
);
CREATE TABLE IF NOT EXISTS members (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  phone TEXT DEFAULT '',
  email TEXT DEFAULT '',
  tier TEXT DEFAULT 'Silver',
  points INTEGER NOT NULL DEFAULT 0,
  active INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
);
CREATE TABLE IF NOT EXISTS employees (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  position TEXT DEFAULT '',
  phone TEXT DEFAULT '',
  email TEXT DEFAULT '',
  branch_id INTEGER DEFAULT 1,
  active INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
);
CREATE TABLE IF NOT EXISTS shifts (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL,
  branch_id INTEGER DEFAULT 1,
  opening_cash INTEGER NOT NULL DEFAULT 0,
  closing_cash INTEGER NOT NULL DEFAULT 0,
  start_time TEXT NOT NULL DEFAULT (datetime('now','localtime')),
  end_time TEXT DEFAULT '',
  status TEXT NOT NULL DEFAULT 'open',
  notes TEXT DEFAULT ''
);
CREATE TABLE IF NOT EXISTS sales (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  invoice_number TEXT NOT NULL UNIQUE,
  branch_id INTEGER DEFAULT 1,
  user_id INTEGER DEFAULT 0,
  customer_id INTEGER DEFAULT 0,
  shift_id INTEGER DEFAULT 0,
  subtotal INTEGER NOT NULL DEFAULT 0,
  discount INTEGER NOT NULL DEFAULT 0,
  tax INTEGER NOT NULL DEFAULT 0,
  total INTEGER NOT NULL DEFAULT 0,
  payment_method TEXT DEFAULT 'cash',
  amount_paid INTEGER NOT NULL DEFAULT 0,
  change_amount INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL DEFAULT 'completed',
  notes TEXT DEFAULT '',
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
);
CREATE TABLE IF NOT EXISTS sale_items (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  sale_id INTEGER NOT NULL,
  product_id INTEGER NOT NULL,
  product_name TEXT DEFAULT '',
  qty INTEGER NOT NULL DEFAULT 0,
  price INTEGER NOT NULL DEFAULT 0,
  subtotal INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS refunds (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  sale_id INTEGER NOT NULL,
  user_id INTEGER DEFAULT 0,
  reason TEXT DEFAULT '',
  total INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL DEFAULT 'requested',
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
);
CREATE TABLE IF NOT EXISTS refund_items (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  refund_id INTEGER NOT NULL,
  product_id INTEGER NOT NULL,
  product_name TEXT DEFAULT '',
  qty INTEGER NOT NULL DEFAULT 0,
  price INTEGER NOT NULL DEFAULT 0,
  subtotal INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS activity_logs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER DEFAULT 0,
  action TEXT NOT NULL,
  detail TEXT DEFAULT '',
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
);
`

// OpenDB membuka database SQLite dan membuat skema.
func OpenDB(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schemaSQL); err != nil {
		return nil, fmt.Errorf("buat skema: %w", err)
	}
	return db, nil
}

// Seed mengisi data awal: admin, cabang, pengaturan, dan data contoh.
func Seed(db *sql.DB) error {
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	if n == 0 {
		hash, err := hashPassword("admin123")
		if err != nil {
			return err
		}
		_, err = db.Exec(`INSERT INTO users (id,name,email,password_hash,role,branch_id,active) VALUES (1,'Super Admin','admin@kasir.com',?,'admin',1,1)`, hash)
		if err != nil {
			return err
		}
		// akun demo per role
		for _, u := range []struct{ name, email, role string }{
			{"Manajer Toko", "manajer@kasir.com", "manajer"},
			{"Kasir Satu", "kasir@kasir.com", "kasir"},
			{"Staf Gudang", "gudang@kasir.com", "gudang"},
		} {
			h, _ := hashPassword("admin123")
			_, _ = db.Exec(`INSERT OR IGNORE INTO users (name,email,password_hash,role,branch_id,active) VALUES (?,?,?,?,1,1)`, u.name, u.email, h, u.role)
		}
	}
	_ = db.QueryRow(`SELECT COUNT(*) FROM branches`).Scan(&n)
	if n == 0 {
		_, _ = db.Exec(`INSERT INTO branches (id,name,code,address,phone,active) VALUES (1,'Cabang Utama','PST','Jl. Merdeka No. 1','021-5550001',1)`)
		_, _ = db.Exec(`INSERT INTO branches (name,code,address,phone,active) VALUES ('Cabang Timur','TMR','Jl. Timur Raya No. 8','021-5550002',1)`)
	}
	_ = db.QueryRow(`SELECT COUNT(*) FROM settings`).Scan(&n)
	if n == 0 {
		defaults := map[string]string{
			"store_name":     "FELINO POS",
			"store_address":  "Jl. Merdeka No. 1, Jakarta",
			"store_phone":    "021-5550001",
			"tax_percent":    "0",
			"receipt_footer": "Terima kasih sudah berbelanja!",
			"logo_url":       "",
		}
		for k, v := range defaults {
			_, _ = db.Exec(`INSERT OR IGNORE INTO settings (key,value) VALUES (?,?)`, k, v)
		}
	}
	_ = db.QueryRow(`SELECT COUNT(*) FROM suppliers`).Scan(&n)
	if n == 0 {
		_, _ = db.Exec(`INSERT INTO suppliers (name,phone,email,address,notes,active) VALUES
			('PT Sumber Pangan','021-7770001','sales@sumberpangan.co.id','Jl. Industri No. 10','Supplier utama makanan',1),
			('CV Elektronik Jaya','021-7770002','order@elektronikjaya.co.id','Jl. Elektro No. 5','Supplier elektronik',1)`)
	}
	_ = db.QueryRow(`SELECT COUNT(*) FROM employees`).Scan(&n)
	if n == 0 {
		_, _ = db.Exec(`INSERT INTO employees (name,position,phone,email,branch_id,active) VALUES
			('Super Admin','Admin','081200000001','admin@kasir.com',1,1),
			('Kasir Satu','Kasir','081200000002','kasir@kasir.com',1,1)`)
	}
	return nil
}

// ImportFromNeon membaca data pos_* dari Neon lewat felino-mod (read-only)
// dan memasukkannya ke penyimpanan lokal jika tabel lokal masih kosong.
func (a *App) ImportFromNeon(ctx context.Context, force bool) (string, error) {
	if a.Neon == nil {
		return "", fmt.Errorf("Neon belum dikonfigurasi")
	}
	var cnt int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM products`).Scan(&cnt)
	if cnt > 0 && !force {
		return "Data produk lokal sudah ada, import dilewati.", nil
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	// Kategori
	_, rows, err := a.Neon.QueryReadOnly(ctx, `SELECT id, name, COALESCE(description,'') FROM public.pos_categories ORDER BY id`)
	if err != nil {
		return "", fmt.Errorf("baca pos_categories: %w", err)
	}
	catN := 0
	for _, r := range rows {
		if _, err := a.DB.Exec(`INSERT OR IGNORE INTO categories (id,name,description,active) VALUES (?,?,?,1)`, toInt(r[0]), toStr(r[1]), toStr(r[2])); err == nil {
			catN++
		}
	}
	// Produk (harga Neon sudah dalam rupiah, numeric skala 2)
	_, rows, err = a.Neon.QueryReadOnly(ctx, `SELECT id, COALESCE(category_id,0), name, COALESCE(sku,''), COALESCE(barcode,''),
		COALESCE(CAST(ROUND(purchase_price) AS BIGINT),0), COALESCE(CAST(ROUND(selling_price) AS BIGINT),0),
		COALESCE(stock,0), COALESCE(image_url,'') FROM public.pos_products ORDER BY id`)
	if err != nil {
		return "", fmt.Errorf("baca pos_products: %w", err)
	}
	imported := 0
	for _, r := range rows {
		_, err := a.DB.Exec(`INSERT OR IGNORE INTO products (id,category_id,name,sku,barcode,purchase_price,selling_price,unit,stock_min,image_url,active)
			VALUES (?,?,?,?,?,?,?,'pcs',5,?,1)`,
			toInt(r[0]), toInt(r[1]), toStr(r[2]), toStr(r[3]), toStr(r[4]), toInt(r[5]), toInt(r[6]), toStr(r[8]))
		if err == nil {
			imported++
			_, _ = a.DB.Exec(`INSERT OR IGNORE INTO stocks (product_id,branch_id,qty) VALUES (?,1,?)`, toInt(r[0]), toInt(r[7]))
		}
	}
	// Pelanggan
	_, rows, _ = a.Neon.QueryReadOnly(ctx, `SELECT id, name, COALESCE(phone,''), COALESCE(email,'') FROM public.pos_customers ORDER BY id`)
	custN := 0
	for _, r := range rows {
		if _, err := a.DB.Exec(`INSERT OR IGNORE INTO customers (id,name,phone,email,active) VALUES (?,?,?,?,1)`, toInt(r[0]), toStr(r[1]), toStr(r[2]), toStr(r[3])); err == nil {
			custN++
		}
	}
	// User dari Neon (hash password asli dipertahankan; email yang sudah ada dilewati)
	_, rows, _ = a.Neon.QueryReadOnly(ctx, `SELECT id, name, COALESCE(email,''), COALESCE(role,'kasir'), COALESCE(password_hash,'') FROM public.pos_users ORDER BY id`)
	userN := 0
	for _, r := range rows {
		if _, err := a.DB.Exec(`INSERT OR IGNORE INTO users (id,name,email,password_hash,role,branch_id,active) VALUES (?,?,?,?,?,1,1)`,
			toInt(r[0]), toStr(r[1]), toStr(r[2]), toStr(r[4]), toStr(r[3])); err == nil {
			userN++
		}
	}
	if imported == 0 {
		return "", nil
	}
	a.log(0, "import_neon", "Import "+strconv.Itoa(imported)+" produk dari Neon")
	return fmt.Sprintf("Berhasil import %d produk, %d kategori, %d pelanggan, dan %d user dari Neon.", imported, catN, custN, userN), nil
}

// SeedFallbackProducts dijalankan jika tidak ada produk sama sekali.
func SeedFallbackProducts(db *sql.DB) {
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM products`).Scan(&n)
	if n > 0 {
		return
	}
	_, _ = db.Exec(`INSERT OR IGNORE INTO categories (id,name,description,active) VALUES (1,'Makanan','Makanan dan minuman',1),(2,'Minuman','Minuman dingin',1)`)
	demo := []struct{ sku, barcode, name, cat, buy, sell, stock string }{
		{"MKN-001", "8991001001", "Nasi Goreng Special", "1", "12000", "18000", "50"},
		{"MNM-001", "8992002002", "Es Teh Manis", "2", "2000", "5000", "100"},
		{"MNM-002", "8992002003", "Kopi Susu", "2", "7000", "12000", "40"},
		{"MKN-002", "8991001002", "Ayam Geprek", "1", "13000", "20000", "30"},
		{"MKN-003", "8991001003", "Mie Ayam", "1", "10000", "15000", "25"},
	}
	for _, d := range demo {
		_, _ = db.Exec(`INSERT INTO products (sku,barcode,name,category_id,purchase_price,selling_price,unit,active) VALUES (?,?,?,?,?,?,'pcs',1)`,
			d.sku, d.barcode, d.name, d.cat, d.buy, d.sell)
		_, _ = db.Exec(`INSERT OR IGNORE INTO stocks (product_id,branch_id,qty) VALUES (last_insert_rowid(),1,?)`, d.stock)
	}
}

func hashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

func toInt(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int32:
		return int64(x)
	case int:
		return int64(x)
	case int16:
		return int64(x)
	case float64:
		return int64(x)
	case string:
		i, _ := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return i
	case []byte:
		i, _ := strconv.ParseInt(strings.TrimSpace(string(x)), 10, 64)
		return i
	case nil:
		return 0
	default:
		i, _ := strconv.ParseInt(fmt.Sprint(v), 10, 64)
		return i
	}
}

func toStr(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case []byte:
		return string(x)
	case time.Time:
		return x.Local().Format("2006-01-02 15:04:05")
	default:
		return fmt.Sprint(v)
	}
}
