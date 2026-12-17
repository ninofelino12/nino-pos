package app

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	neon "github.com/felinonino500-maker/felino-mod"
	"github.com/felinonino500-maker/felino-mod/rtdb"
	"github.com/felinonino500-maker/felino-mod/firestore"

	"felino-pos/internal/webui"
)

// App menyimpan dependensi aplikasi.
type App struct {
	DB     *sql.DB
	Secret []byte
	Tmpl   map[string]*template.Template
	Neon   *neon.Client
	RTDB   *rtdb.Client
	Store  *firestore.Client
}

// New membuat App, memuat template dan integrasi.
func New(db *sql.DB, dataDir string) (*App, error) {
	a := &App{DB: db}
	a.Secret = loadSecret(filepath.Join(dataDir, "session.key"))
	if err := a.loadTemplates(); err != nil {
		return nil, err
	}
	// Integrasi felino-mod (opsional, gagal tidak menghentikan aplikasi).
	if u := os.Getenv("NEON_DATABASE_URL"); u != "" || os.Getenv("DATABASE_URL") != "" {
		if u == "" {
			u = os.Getenv("DATABASE_URL")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if c, err := neon.New(ctx, u); err == nil {
			a.Neon = c
		} else {
			log.Printf("Neon tidak terhubung: %v", err)
		}
		cancel()
	}
	if os.Getenv("FIREBASE_DATABASE_URL") != "" {
		if c, err := rtdb.NewFromEnv(); err == nil {
			a.RTDB = c
		} else {
			log.Printf("RTDB tidak aktif: %v", err)
		}
	}
	if c, err := firestore.NewFromEnv(); err == nil {
		a.Store = c
	}
	return a, nil
}

func loadSecret(path string) []byte {
	// Izinkan secret stabil lintas instance (penting untuk deployment serverless)
	// via variabel lingkungan SESSION_SECRET / APP_SECRET.
	for _, env := range []string{"SESSION_SECRET", "APP_SECRET"} {
		if v := os.Getenv(env); len(v) >= 32 {
			return []byte(v)
		}
	}
	if b, err := os.ReadFile(path); err == nil && len(b) >= 32 {
		return b
	}
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, key, 0o600)
	return key
}

func tmplFuncs() template.FuncMap {
	return template.FuncMap{
		"rp":      func(v any) string { return Rp(toInt(v)) },
		"rpShort": RpShort,
		"urlquery": func(s string) string { return url.QueryEscape(s) },
		"cell":    cell,
		"dict": func(kv ...any) map[string]any {
			m := map[string]any{}
			for i := 0; i+1 < len(kv); i += 2 {
				if k, ok := kv[i].(string); ok {
					m[k] = kv[i+1]
				}
			}
			return m
		},
		"inc": func(i int) int { return i + 1 },
		"dec": func(i int) int { return i - 1 },
	}
}

func (a *App) loadTemplates() error {
	a.Tmpl = map[string]*template.Template{}
	funcs := tmplFuncs()
	// Halaman yang memakai layout
	pages := []string{"dashboard", "list", "form", "clist", "sale_detail", "stock_adjust", "purchase_form", "purchase_detail", "refund_form", "reports", "settings", "integration"}
	for _, p := range pages {
		t, err := template.New("layout").Funcs(funcs).ParseFS(webui.FS, "templates/layout.html", "templates/"+p+".html")
		if err != nil {
			return fmt.Errorf("template %s: %w", p, err)
		}
		a.Tmpl[p] = t
	}
	// Halaman mandiri (tanpa layout)
	for _, p := range []string{"login", "pos", "receipt"} {
		t, err := template.New(p).Funcs(funcs).ParseFS(webui.FS, "templates/"+p+".html")
		if err != nil {
			return fmt.Errorf("template %s: %w", p, err)
		}
		a.Tmpl[p] = t
	}
	return nil
}

// Routes mengembalikan handler HTTP utama.
func (a *App) Routes() http.Handler {
	mux := http.NewServeMux()
	// static
	sub, _ := fs.Sub(webui.FS, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(sub))))

	// public
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("GET /sw.js", func(w http.ResponseWriter, r *http.Request) {
		data, err := webui.FS.ReadFile("static/sw.js")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/javascript")
		w.Header().Set("Service-Worker-Allowed", "/")
		_, _ = w.Write(data)
	})
	mux.HandleFunc("GET /login", a.handleLoginPage)
	mux.HandleFunc("POST /login", a.handleLogin)
	mux.HandleFunc("POST /logout", a.handleLogout)

	// protected
	h := func(fn http.HandlerFunc) http.Handler { return a.auth(fn) }
	mux.Handle("GET /{$}", h(a.handleDashboard))
	mux.Handle("GET /pos", h(a.handlePOSPage))
	mux.Handle("POST /pos/checkout", h(a.handleCheckout))

	// generic resources
	for _, res := range a.resources() {
		for _, r := range res.routes(a) {
			mux.Handle(r.pattern, h(r.handler))
		}
	}

	// stock
	mux.Handle("GET /stock", h(a.handleStockList))
	mux.Handle("GET /stock/adjust", h(a.handleStockAdjustForm))
	mux.Handle("POST /stock/adjust", h(a.handleStockAdjust))
	mux.Handle("GET /stock/movements", h(a.handleMovements))

	// purchases
	mux.Handle("GET /purchases", h(a.handlePurchaseList))
	mux.Handle("GET /purchases/new", h(a.handlePurchaseForm))
	mux.Handle("POST /purchases", h(a.handlePurchaseCreate))
	mux.Handle("GET /purchases/{id}", h(a.handlePurchaseDetail))
	mux.Handle("POST /purchases/{id}/receive", h(a.handlePurchaseReceive))
	mux.Handle("POST /purchases/{id}/cancel", h(a.handlePurchaseCancel))

	// sales
	mux.Handle("GET /sales", h(a.handleSalesList))
	mux.Handle("GET /sales/export", h(a.handleSalesExport))
	mux.Handle("GET /sales/{id}", h(a.handleSaleDetail))
	mux.Handle("GET /sales/{id}/receipt", h(a.handleReceipt))

	// refunds
	mux.Handle("GET /refunds", h(a.handleRefundList))
	mux.Handle("GET /refunds/new", h(a.handleRefundForm))
	mux.Handle("POST /refunds", h(a.handleRefundCreate))
	mux.Handle("POST /refunds/{id}/approve", h(a.handleRefundApprove))
	mux.Handle("POST /refunds/{id}/complete", h(a.handleRefundComplete))

	// shifts
	mux.Handle("GET /shifts", h(a.handleShiftList))
	mux.Handle("GET /shifts/open", h(a.handleShiftForm))
	mux.Handle("POST /shifts/open", h(a.handleShiftOpen))
	mux.Handle("POST /shifts/{id}/close", h(a.handleShiftClose))

	// reports, settings, integration
	mux.Handle("GET /reports", h(a.handleReports))
	mux.Handle("GET /settings", h(a.handleSettingsPage))
	mux.Handle("POST /settings", h(a.handleSettingsSave))
	mux.Handle("GET /integration", h(a.handleIntegration))
	mux.Handle("POST /integration/sync", h(a.handleIntegrationSync))

	// 404 fallback
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	return a.securityHeaders(mux)
}

func (a *App) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// ---------- helpers ----------

func Rp(v int64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	s := strconv.FormatInt(v, 10)
	var out []byte
	for i, ch := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, ch)
	}
	if neg {
		return "-Rp " + string(out)
	}
	return "Rp " + string(out)
}

func RpShort(v int64) string {
	if v >= 1_000_000 {
		return fmt.Sprintf("%.1fjt", float64(v)/1_000_000)
	}
	if v >= 1_000 {
		return fmt.Sprintf("%drb", v/1_000)
	}
	return strconv.FormatInt(v, 10)
}

func parseInt(s string) int64 {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, ".", "")
	s = strings.ReplaceAll(s, ",", "")
	v, _ := strconv.ParseInt(s, 10, 64)
	return v
}

func pathID(r *http.Request) int64 {
	v, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return v
}

// pageData membuat data dasar template (user, csrf, nav, flash).
func (a *App) pageData(r *http.Request, title, active string) map[string]any {
	u := currentUser(r)
	flash := r.URL.Query().Get("msg")
	errMsg := r.URL.Query().Get("err")
	initial := "?"
	if u != nil && len([]rune(u.Name)) > 0 {
		initial = strings.ToUpper(string([]rune(u.Name)[0]))
	}
	baseURL := a.baseURL(r)
	d := map[string]any{
		"Title":   title,
		"Active":  active,
		"CSRF":    a.csrfToken(r),
		"User":    userMap(u),
		"Initial": initial,
		"Nav":     buildNav(u, active),
		"Flash":   flash,
		"Error":   errMsg,
		"BaseURL": baseURL,
		"Path":    r.URL.RequestURI(),
	}
	return d
}

func userMap(u *User) map[string]any {
	if u == nil {
		return map[string]any{}
	}
	return map[string]any{"id": u.ID, "name": u.Name, "email": u.Email, "role": u.Role, "branch_id": u.BranchID}
}

type NavItem struct {
	Key   string
	Label string
	URL   string
	Icon  string
	Group string
}

func buildNav(u *User, active string) []NavItem {
	if u == nil {
		return nil
	}
	all := []NavItem{
		{Key: "dashboard", Label: "Dashboard", URL: "/", Icon: "▦", Group: "Utama"},
		{Key: "pos", Label: "Point of Sale", URL: "/pos", Icon: "🛒"},
		{Key: "shifts", Label: "Shift Kasir", URL: "/shifts", Icon: "⏱"},
		{Key: "products", Label: "Produk", URL: "/products", Icon: "📦", Group: "Master Data"},
		{Key: "categories", Label: "Kategori", URL: "/categories", Icon: "🏷"},
		{Key: "suppliers", Label: "Supplier", URL: "/suppliers", Icon: "🚚"},
		{Key: "customers", Label: "Pelanggan", URL: "/customers", Icon: "👤"},
		{Key: "members", Label: "Member", URL: "/members", Icon: "⭐"},
		{Key: "employees", Label: "Karyawan", URL: "/employees", Icon: "🧑‍💼"},
		{Key: "branches", Label: "Multi Cabang", URL: "/branches", Icon: "🏢"},
		{Key: "stock", Label: "Stok", URL: "/stock", Icon: "📊", Group: "Transaksi"},
		{Key: "purchases", Label: "Pembelian", URL: "/purchases", Icon: "📥"},
		{Key: "sales", Label: "Penjualan", URL: "/sales", Icon: "🧾"},
		{Key: "refunds", Label: "Refund", URL: "/refunds", Icon: "↩"},
		{Key: "reports", Label: "Laporan", URL: "/reports", Icon: "📈", Group: "Laporan"},
		{Key: "settings", Label: "Pengaturan", URL: "/settings", Icon: "⚙", Group: "Sistem"},
		{Key: "users", Label: "Pengguna", URL: "/users", Icon: "👥"},
		{Key: "integration", Label: "Integrasi", URL: "/integration", Icon: "🔌"},
	}
	var out []NavItem
	var lastGroup string
	for _, it := range all {
		if !canAccess(u.Role, it.URL) {
			continue
		}
		if it.Group != "" && it.Group != lastGroup {
			lastGroup = it.Group
		} else {
			it.Group = ""
		}
		out = append(out, it)
	}
	return out
}

// render merender halaman dengan layout.
func (a *App) render(w http.ResponseWriter, r *http.Request, name, title, active string, data map[string]any) {
	base := a.pageData(r, title, active)
	for k, v := range data {
		base[k] = v
	}
	t, ok := a.Tmpl[name]
	if !ok {
		http.Error(w, "template tidak ditemukan: "+name, 500)
		return
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout.html", base); err != nil {
		log.Printf("render %s: %v", name, err)
		http.Error(w, "Terjadi kesalahan saat merender halaman.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(buf.Bytes())
}

// renderBare merender halaman mandiri (tanpa layout).
func (a *App) renderBare(w http.ResponseWriter, r *http.Request, name string, data map[string]any) {
	t, ok := a.Tmpl[name]
	if !ok {
		http.Error(w, "template tidak ditemukan: "+name, 500)
		return
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, name+".html", data); err != nil {
		log.Printf("render bare %s: %v", name, err)
		http.Error(w, "Terjadi kesalahan saat merender halaman.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(buf.Bytes())
}

func (a *App) redirect(w http.ResponseWriter, r *http.Request, url string) {
	http.Redirect(w, r, url, http.StatusSeeOther)
}

func (a *App) log(userID int64, action, detail string) {
	_, _ = a.DB.Exec(`INSERT INTO activity_logs (user_id,action,detail) VALUES (?,?,?)`, userID, action, detail)
}

// setting mengambil satu nilai pengaturan.
func (a *App) setting(key string) string {
	var v string
	_ = a.DB.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	return v
}

func (a *App) settings() map[string]string {
	out := map[string]string{}
	rows, err := a.DB.Query(`SELECT key,value FROM settings`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		_ = rows.Scan(&k, &v)
		out[k] = v
	}
	return out
}

func (a *App) taxPercent() float64 {
	v, _ := strconv.ParseFloat(a.setting("tax_percent"), 64)
	if v < 0 {
		v = 0
	}
	return v
}

// eval string values from DB rows.
func queryMaps(db *sql.DB, query string, args ...any) ([]map[string]string, error) {
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []map[string]string{}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		m := make(map[string]string, len(cols))
		for i, c := range cols {
			m[c] = toStr(vals[i])
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// jsonForHTML mengubah data menjadi JSON aman untuk scriptJSON di template.
func jsonForHTML(v any) template.JS {
	b, err := json.Marshal(v)
	if err != nil {
		return template.JS("[]")
	}
	s := strings.ReplaceAll(string(b), "</", "<\\/")
	return template.JS(s)
}

// pushRTDB mengirim data realtime ke Firebase RTDB lewat felino-mod (best-effort).
func (a *App) pushRTDB(path string, value any) {
	if a.RTDB == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := a.RTDB.Set(ctx, path, value); err != nil {
			log.Printf("RTDB push %s gagal: %v", path, err)
		}
	}()
}

// csrf helpers
func (a *App) csrfFor(session string) string {
	m := hmac.New(sha256.New, a.Secret)
	m.Write([]byte("csrf|" + session))
	return hex.EncodeToString(m.Sum(nil))
}

func (a *App) baseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		scheme = proto
	}
	host := r.Host
	if h := r.Header.Get("X-Forwarded-Host"); h != "" {
		host = h
	}
	return scheme + "://" + host
}

func (a *App) csrfToken(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	tok := ""
	if err == nil {
		tok = c.Value
	}
	return a.csrfFor(tok)
}

func (a *App) verifyCSRF(r *http.Request) bool {
	tok := r.FormValue("csrf")
	if tok == "" {
		tok = r.Header.Get("X-CSRF-Token")
	}
	return tok != "" && hmac.Equal([]byte(tok), []byte(a.csrfToken(r)))
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

var timeNow = time.Now
