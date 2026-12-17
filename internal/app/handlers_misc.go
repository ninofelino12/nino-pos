package app

import (
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ---------- SHIFTS ----------

func (a *App) handleShiftList(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("f_status")
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	per := 10
	whereSQL := ""
	var args []any
	if status == "open" || status == "closed" {
		whereSQL = " WHERE sh.status = ?"
		args = append(args, status)
	}
	baseSQL := ` FROM shifts sh LEFT JOIN users u ON u.id=sh.user_id LEFT JOIN branches b ON b.id=sh.branch_id`
	var total int
	_ = a.DB.QueryRow(`SELECT COUNT(*)`+baseSQL+whereSQL, args...).Scan(&total)
	pages := (total + per - 1) / per
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	rows, _ := queryMaps(a.DB, `SELECT sh.id, sh.start_time, CASE WHEN sh.end_time='' THEN '-' ELSE sh.end_time END AS end_time, COALESCE(u.name,'-') AS cashier_name, COALESCE(b.name,'-') AS branch_name, sh.opening_cash, sh.closing_cash, sh.status`+baseSQL+whereSQL+` ORDER BY sh.id DESC LIMIT ? OFFSET ?`, append(args, per, (page-1)*per)...)
	cols := []Field{
		{Name: "cashier_name", Label: "Kasir"},
		{Name: "branch_name", Label: "Cabang"},
		{Name: "start_time", Label: "Mulai"},
		{Name: "end_time", Label: "Selesai"},
		{Name: "opening_cash", Label: "Saldo Awal", Money: true},
		{Name: "closing_cash", Label: "Saldo Akhir", Money: true},
		{Name: "status", Label: "Status", Type: "badge", Options: []Option{{Value: "open", Label: "Buka", Tone: "success"}, {Value: "closed", Label: "Tutup", Tone: "muted"}}},
	}
	prevURL, nextURL := "", ""
	if page > 1 {
		prevURL = buildListURL("/shifts", r, page-1)
	}
	if page < pages {
		nextURL = buildListURL("/shifts", r, page+1)
	}
	data := map[string]any{
		"Title":             "Shift Kasir",
		"Subtitle":          fmt.Sprintf("%d shift tercatat", total),
		"Key":               "shifts",
		"BasePath":          "/shifts",
		"NewURL":            "/shifts/open",
		"NewLabel":          "+ Buka Shift",
		"SearchPlaceholder": "",
		"Q":                 "",
		"Filters": []map[string]any{
			{"Name": "f_status", "Label": "Status", "Current": status, "Options": []Option{{Value: "open", Label: "Buka"}, {Value: "closed", Label: "Tutup"}}},
		},
		"HasFilter": status != "",
		"Cols":      cols,
		"Rows":      rows,
		"RowLinks":  true,
		"CSRF":      a.csrfToken(r),
		"Total":     total,
		"Page":      page,
		"Pages":     pages,
		"PrevURL":   prevURL,
		"NextURL":   nextURL,
		"PageNums":  pageLinks("/shifts", r, page, pages),
	}
	a.render(w, r, "clist", "Shift Kasir", "shifts", data)
}

func (a *App) handleShiftForm(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	res := &Res{
		Key: "shifts", Title: "Shift Kasir", Table: "shifts", BasePath: "/shifts/open",
		Fields: []Field{
			{Name: "branch_id", Label: "Cabang", Type: "select", Tab: "Informasi", Required: true, Options: a.selectOptions("branches", "name")},
			{Name: "opening_cash", Label: "Saldo Awal (Rp)", Type: "number", Tab: "Informasi", Required: true, Money: false},
			{Name: "notes", Label: "Catatan", Type: "textarea", Tab: "Informasi", Full: true},
		},
	}
	vals := map[string]string{"branch_id": strconv.FormatInt(u.BranchID, 10), "opening_cash": "0", "notes": ""}
	a.render(w, r, "form", "Buka Shift", "shifts", map[string]any{
		"Res": res, "Fields": res.Fields, "Tabs": []string{"Informasi"}, "Values": vals,
		"RowID": int64(0), "IsNew": true, "RecordTitle": "Buka Shift",
	})
}

func (a *App) handleShiftOpen(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	branchID := parseInt(r.FormValue("branch_id"))
	opening := parseInt(r.FormValue("opening_cash"))
	notes := strings.TrimSpace(r.FormValue("notes"))
	if branchID <= 0 || opening < 0 {
		a.redirect(w, r, "/shifts/open?err="+url.QueryEscape("Cabang dan saldo awal wajib diisi."))
		return
	}
	var openCount int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM shifts WHERE user_id=? AND status='open'`, u.ID).Scan(&openCount)
	if openCount > 0 {
		a.redirect(w, r, "/shifts/open?err="+url.QueryEscape("Masih ada shift terbuka. Tutup dulu shift sebelumnya."))
		return
	}
	_, err := a.DB.Exec(`INSERT INTO shifts (user_id,branch_id,opening_cash,notes,status) VALUES (?,?,?,?,'open')`, u.ID, branchID, opening, notes)
	if err != nil {
		a.redirect(w, r, "/shifts/open?err="+url.QueryEscape("Gagal membuka shift."))
		return
	}
	a.log(u.ID, "shift_open", fmt.Sprintf("Buka shift cabang %d saldo %s", branchID, Rp(opening)))
	a.redirect(w, r, "/shifts?msg="+url.QueryEscape("Shift berhasil dibuka."))
}

func (a *App) handleShiftClose(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := pathID(r)
	closing := parseInt(r.FormValue("closing_cash"))
	if closing < 0 || id <= 0 {
		a.redirect(w, r, "/shifts?err="+url.QueryEscape("Data penutupan shift tidak valid."))
		return
	}
	res, err := a.DB.Exec(`UPDATE shifts SET closing_cash=?, end_time=?, status='closed' WHERE id=? AND status='open'`, closing, nowStr(), id)
	if err != nil {
		a.redirect(w, r, "/shifts?err="+url.QueryEscape("Gagal menutup shift."))
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		a.redirect(w, r, "/shifts?err="+url.QueryEscape("Shift sudah ditutup atau tidak ditemukan."))
		return
	}
	a.log(u.ID, "shift_close", fmt.Sprintf("Tutup shift #%d saldo akhir %s", id, Rp(closing)))
	a.redirect(w, r, "/shifts?msg="+url.QueryEscape("Shift berhasil ditutup."))
}

// ---------- REPORTS ----------

func validDate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func writeCSV(w http.ResponseWriter, filename string, rows [][]string) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	cw := csv.NewWriter(w)
	_ = cw.WriteAll(rows)
}

func (a *App) handleReports(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	tab := r.URL.Query().Get("tab")
	if tab == "" {
		tab = "penjualan"
	}
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if !validDate(from) {
		from = now.Format("2006-01") + "-01"
	}
	if !validDate(to) {
		to = now.Format("2006-01-02")
	}

	var title, summary string
	var cols []Field
	var rows []map[string]string
	var csvRows [][]string

	switch tab {
	case "bulanan":
		title = "Laporan Penjualan Bulanan"
		cols = []Field{{Name: "bulan", Label: "Bulan"}, {Name: "transaksi", Label: "Transaksi"}, {Name: "total", Label: "Total Penjualan", Money: true}}
		rows, _ = queryMaps(a.DB, `SELECT strftime('%Y-%m', created_at) AS bulan, COUNT(*) AS transaksi, CAST(COALESCE(SUM(total),0) AS INTEGER) AS total
			FROM sales WHERE status='completed' AND date(created_at) BETWEEN ? AND ? GROUP BY bulan ORDER BY bulan DESC`, from, to)
	case "laba":
		title = "Laporan Laba Kotor"
		cols = []Field{{Name: "produk", Label: "Produk"}, {Name: "qty", Label: "Qty Terjual"}, {Name: "omzet", Label: "Omzet", Money: true}, {Name: "laba", Label: "Laba Kotor", Money: true}}
		rows, _ = queryMaps(a.DB, `SELECT si.product_name AS produk, SUM(si.qty) AS qty, CAST(SUM(si.subtotal) AS INTEGER) AS omzet,
			CAST(SUM(si.qty * (si.price - COALESCE(p.purchase_price,0))) AS INTEGER) AS laba
			FROM sale_items si JOIN sales s ON s.id=si.sale_id LEFT JOIN products p ON p.id=si.product_id
			WHERE s.status='completed' AND date(s.created_at) BETWEEN ? AND ?
			GROUP BY si.product_name ORDER BY laba DESC`, from, to)
	case "stok":
		title = "Laporan Stok"
		cols = []Field{{Name: "produk", Label: "Produk"}, {Name: "kategori", Label: "Kategori"}, {Name: "stok", Label: "Total Stok"}, {Name: "stock_min", Label: "Stok Min"}, {Name: "harga_beli", Label: "Harga Beli", Money: true}, {Name: "nilai", Label: "Nilai Stok", Money: true}}
		rows, _ = queryMaps(a.DB, `SELECT p.name AS produk, COALESCE(c.name,'-') AS kategori, COALESCE(SUM(st.qty),0) AS stok, p.stock_min,
			p.purchase_price AS harga_beli, CAST(COALESCE(SUM(st.qty),0) * p.purchase_price AS INTEGER) AS nilai
			FROM products p LEFT JOIN categories c ON c.id=p.category_id LEFT JOIN stocks st ON st.product_id=p.id
			WHERE p.active=1 GROUP BY p.id ORDER BY p.name`)
	case "kasir":
		title = "Laporan Penjualan per Kasir"
		cols = []Field{{Name: "kasir", Label: "Kasir"}, {Name: "transaksi", Label: "Transaksi"}, {Name: "total", Label: "Total Penjualan", Money: true}}
		rows, _ = queryMaps(a.DB, `SELECT COALESCE(u.name,'-') AS kasir, COUNT(*) AS transaksi, CAST(COALESCE(SUM(s.total),0) AS INTEGER) AS total
			FROM sales s LEFT JOIN users u ON u.id=s.user_id
			WHERE s.status='completed' AND date(s.created_at) BETWEEN ? AND ? GROUP BY s.user_id ORDER BY total DESC`, from, to)
	case "cabang":
		title = "Laporan Penjualan per Cabang"
		cols = []Field{{Name: "cabang", Label: "Cabang"}, {Name: "transaksi", Label: "Transaksi"}, {Name: "total", Label: "Total Penjualan", Money: true}}
		rows, _ = queryMaps(a.DB, `SELECT COALESCE(b.name,'-') AS cabang, COUNT(*) AS transaksi, CAST(COALESCE(SUM(s.total),0) AS INTEGER) AS total
			FROM sales s LEFT JOIN branches b ON b.id=s.branch_id
			WHERE s.status='completed' AND date(s.created_at) BETWEEN ? AND ? GROUP BY s.branch_id ORDER BY total DESC`, from, to)
	default:
		tab = "penjualan"
		title = "Laporan Penjualan Harian"
		cols = []Field{{Name: "tanggal", Label: "Tanggal"}, {Name: "transaksi", Label: "Transaksi"}, {Name: "total", Label: "Total Penjualan", Money: true}}
		rows, _ = queryMaps(a.DB, `SELECT date(created_at) AS tanggal, COUNT(*) AS transaksi, CAST(COALESCE(SUM(total),0) AS INTEGER) AS total
			FROM sales WHERE status='completed' AND date(created_at) BETWEEN ? AND ? GROUP BY tanggal ORDER BY tanggal DESC`, from, to)
	}

	// ringkasan & CSV
	var sumA, sumB int64
	header := make([]string, 0, len(cols))
	for _, c := range cols {
		header = append(header, c.Label)
	}
	csvRows = append(csvRows, header)
	for _, m := range rows {
		line := make([]string, 0, len(cols))
		for _, c := range cols {
			v := m[c.Name]
			line = append(line, v)
			if c.Money {
				sumA += parseInt(v)
			}
		}
		csvRows = append(csvRows, line)
		if tab == "bulanan" {
			sumB += parseInt(m["transaksi"])
		}
	}
	switch tab {
	case "stok":
		summary = fmt.Sprintf("Total nilai stok: %s", Rp(sumA))
	case "laba":
		var omzet int64
		for _, m := range rows {
			omzet += parseInt(m["omzet"])
		}
		summary = fmt.Sprintf("Total omzet %s · Total laba kotor %s", Rp(omzet), Rp(sumA))
	case "penjualan", "bulanan", "kasir", "cabang":
		var txCount int64
		for _, m := range rows {
			txCount += parseInt(m["transaksi"])
		}
		summary = fmt.Sprintf("Total %d transaksi · Total penjualan %s", txCount, Rp(sumA))
	}

	if r.URL.Query().Get("export") == "csv" {
		writeCSV(w, "laporan_"+tab+".csv", csvRows)
		return
	}

	data := map[string]any{
		"Tab": tab, "From": from, "To": to,
		"ReportTitle": title, "Summary": summary,
		"Cols": cols, "Rows": rows,
	}
	a.render(w, r, "reports", "Laporan", "reports", data)
}

// ---------- SETTINGS ----------

func (a *App) handleSettingsPage(w http.ResponseWriter, r *http.Request) {
	data := map[string]any{"Values": a.settings()}
	a.render(w, r, "settings", "Pengaturan", "settings", data)
}

func (a *App) handleSettingsSave(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	keys := []string{"store_name", "store_address", "store_phone", "tax_percent", "receipt_footer", "logo_url"}
	for _, k := range keys {
		v := strings.TrimSpace(r.FormValue(k))
		if k == "store_name" && v == "" {
			a.redirect(w, r, "/settings?err="+url.QueryEscape("Nama toko wajib diisi."))
			return
		}
		if k == "tax_percent" {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || f < 0 || f > 100 {
				a.redirect(w, r, "/settings?err="+url.QueryEscape("Pajak harus angka 0–100."))
				return
			}
			v = strconv.FormatFloat(f, 'f', -1, 64)
		}
		if _, err := a.DB.Exec(`INSERT INTO settings (key,value) VALUES (?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v); err != nil {
			a.redirect(w, r, "/settings?err="+url.QueryEscape("Gagal menyimpan pengaturan."))
			return
		}
	}
	a.log(u.ID, "settings_save", "Simpan pengaturan toko")
	a.redirect(w, r, "/settings?msg="+url.QueryEscape("Pengaturan disimpan."))
}

// ---------- INTEGRATION ----------

type neonCount struct {
	Name  string
	Count string
}

func (a *App) handleIntegration(w http.ResponseWriter, r *http.Request) {
	data := map[string]any{
		"NeonOK":    a.Neon != nil,
		"NeonError": "NEON_DATABASE_URL belum diisi atau koneksi gagal.",
		"RTDBOK":    a.RTDB != nil,
		"RTDBError": "FIREBASE_DATABASE_URL / FIREBASE_AUTH_TOKEN belum diatur.",
	}
	if a.Neon != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		tables, err := a.Neon.ListTables(ctx, "public")
		if err != nil {
			data["NeonOK"] = false
			data["NeonError"] = "Koneksi Neon gagal: " + err.Error()
		} else {
			var names []string
			for _, t := range tables {
				names = append(names, t.Name)
			}
			data["NeonTables"] = names
			var counts []neonCount
			for _, t := range []string{"pos_categories", "pos_products", "pos_customers", "pos_users", "pos_transactions", "pos_transaction_items"} {
				_, rows, err := a.Neon.QueryReadOnly(ctx, "SELECT COUNT(*) FROM public."+t)
				if err == nil && len(rows) > 0 && len(rows[0]) > 0 {
					counts = append(counts, neonCount{Name: t, Count: toStr(rows[0][0])})
				}
			}
			data["NeonCounts"] = counts
		}
	}
	a.render(w, r, "integration", "Integrasi", "integration", data)
}

func (a *App) handleIntegrationSync(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	msg, err := a.ImportFromNeon(r.Context(), true)
	if err != nil {
		a.redirect(w, r, "/integration?err="+url.QueryEscape("Import gagal: "+err.Error()))
		return
	}
	a.log(u.ID, "neon_import", msg)
	a.redirect(w, r, "/integration?msg="+url.QueryEscape(msg))
}
