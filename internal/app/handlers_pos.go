package app

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ---------- DASHBOARD ----------

func (a *App) handleDashboard(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	today := now.Format("2006-01-02")
	month := now.Format("2006-01")
	var todayTotal, monthTotal int64
	var todayCount, monthCount, productCount, lowStockCount, customerCount, memberCount int
	_ = a.DB.QueryRow(`SELECT COALESCE(SUM(total),0), COUNT(*) FROM sales WHERE status='completed' AND date(created_at)=?`, today).Scan(&todayTotal, &todayCount)
	_ = a.DB.QueryRow(`SELECT COALESCE(SUM(total),0), COUNT(*) FROM sales WHERE status='completed' AND strftime('%Y-%m',created_at)=?`, month).Scan(&monthTotal, &monthCount)
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM products WHERE active=1`).Scan(&productCount)
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM stocks s JOIN products p ON p.id=s.product_id WHERE p.active=1 AND s.qty <= p.stock_min`).Scan(&lowStockCount)
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM customers WHERE active=1`).Scan(&customerCount)
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM members WHERE active=1`).Scan(&memberCount)

	type chartDay struct {
		Label  string
		Total  int64
		Height int
	}
	days := make([]chartDay, 0, 7)
	var maxTotal int64
	dayNames := []string{"Min", "Sen", "Sel", "Rab", "Kam", "Jum", "Sab"}
	for i := 6; i >= 0; i-- {
		d := now.AddDate(0, 0, -i)
		var total int64
		_ = a.DB.QueryRow(`SELECT COALESCE(SUM(total),0) FROM sales WHERE status='completed' AND date(created_at)=?`, d.Format("2006-01-02")).Scan(&total)
		days = append(days, chartDay{Label: dayNames[int(d.Weekday())], Total: total})
		if total > maxTotal {
			maxTotal = total
		}
	}
	for i := range days {
		if maxTotal > 0 && days[i].Total > 0 {
			h := int(days[i].Total * 100 / maxTotal)
			if h < 4 {
				h = 4
			}
			days[i].Height = h
		} else {
			days[i].Height = 2
		}
	}

	top, _ := queryMaps(a.DB, `SELECT si.product_name AS name, SUM(si.qty) AS qty, SUM(si.subtotal) AS total
		FROM sale_items si JOIN sales s ON s.id=si.sale_id
		WHERE s.status='completed' AND strftime('%Y-%m',s.created_at)=?
		GROUP BY si.product_name ORDER BY qty DESC LIMIT 5`, month)
	low, _ := queryMaps(a.DB, `SELECT p.id, p.name, s.qty, p.stock_min FROM stocks s JOIN products p ON p.id=s.product_id
		WHERE p.active=1 AND s.qty <= p.stock_min ORDER BY s.qty ASC LIMIT 5`)
	recentRaw, _ := queryMaps(a.DB, `SELECT id, invoice_number, created_at, total, status FROM sales ORDER BY id DESC LIMIT 5`)
	recent := make([]map[string]any, 0, len(recentRaw))
	for _, s := range recentRaw {
		label, tone := statusBadge("sale", s["status"])
		recent = append(recent, map[string]any{
			"id": s["id"], "invoice_number": s["invoice_number"], "created_at": s["created_at"],
			"total": parseInt(s["total"]), "status_label": label, "tone": tone,
		})
	}

	data := map[string]any{
		"TodayTotal": todayTotal, "TodayCount": todayCount,
		"MonthTotal": monthTotal, "MonthCount": monthCount,
		"ProductCount": productCount, "LowStockCount": lowStockCount,
		"CustomerCount": customerCount, "MemberCount": memberCount,
		"Chart": days, "TopProducts": top, "LowStock": low, "RecentSales": recent,
	}
	a.render(w, r, "dashboard", "Dashboard", "dashboard", data)
}

func statusBadge(kind, status string) (string, string) {
	type st struct{ label, tone string }
	m := map[string]map[string]st{
		"sale": {
			"completed": {label: "Selesai", tone: "success"},
			"refunded":  {label: "Direfund", tone: "warn"},
			"void":      {label: "Batal", tone: "danger"},
		},
		"purchase": {
			"draft":     {label: "Draft", tone: "muted"},
			"ordered":   {label: "Dipesan", tone: "info"},
			"received":  {label: "Diterima", tone: "success"},
			"cancelled": {label: "Batal", tone: "danger"},
		},
		"refund": {
			"requested": {label: "Diminta", tone: "warn"},
			"approved":  {label: "Disetujui", tone: "info"},
			"completed": {label: "Selesai", tone: "success"},
		},
		"shift": {
			"open":   {label: "Buka", tone: "success"},
			"closed": {label: "Tutup", tone: "muted"},
		},
		"stock": {
			"in":      {label: "Masuk", tone: "success"},
			"out":     {label: "Keluar", tone: "danger"},
			"adjust":  {label: "Sesuaikan", tone: "info"},
			"sale":    {label: "Penjualan", tone: "purple"},
			"purchase": {label: "Pembelian", tone: "success"},
			"refund":  {label: "Refund", tone: "warn"},
		},
	}
	if byKind, ok := m[kind]; ok {
		if s, ok := byKind[status]; ok {
			return s.label, s.tone
		}
	}
	return status, "muted"
}

// ---------- POS ----------

func (a *App) handlePOSPage(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	rows, err := a.DB.Query(`SELECT p.id, p.name, COALESCE(p.sku,''), COALESCE(p.barcode,''), p.selling_price, COALESCE(p.category_id,0), COALESCE(s.qty,0)
		FROM products p LEFT JOIN stocks s ON s.product_id=p.id AND s.branch_id=?
		WHERE p.active=1 ORDER BY p.name`, u.BranchID)
	products := []map[string]any{}
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var id, cat, price, stock int64
			var name, sku, barcode string
			if err := rows.Scan(&id, &name, &sku, &barcode, &price, &cat, &stock); err == nil {
				products = append(products, map[string]any{
					"id": id, "name": name, "sku": sku, "barcode": barcode,
					"price": price, "stock": stock, "category_id": cat,
				})
			}
		}
	}
	var customers []Option
	if crows, err := a.DB.Query(`SELECT id, name FROM customers WHERE active=1 ORDER BY name`); err == nil {
		defer crows.Close()
		for crows.Next() {
			var id int64
			var name string
			if crows.Scan(&id, &name) == nil {
				customers = append(customers, Option{Value: strconv.FormatInt(id, 10), Label: name})
			}
		}
	}
	data := map[string]any{
		"Bare":         true,
		"TaxPercent":   a.taxPercent(),
		"User":         userMap(u),
		"CSRF":         a.csrfToken(r),
		"ProductsJSON": jsonForHTML(products),
		"Categories":   a.selectOptions("categories", "name"),
		"Customers":    customers,
		"QuickCash1":   20000,
		"QuickCash2":   50000,
		"QuickCash3":   100000,
	}
	a.renderBare(w, r, "pos", data)
}

type cartItem struct {
	ProductID int64 `json:"product_id"`
	Qty       int64 `json:"qty"`
}

func (a *App) handleCheckout(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	fail := func(msg string) {
		a.redirect(w, r, "/pos?err="+url.QueryEscape(msg))
	}
	var items []cartItem
	if err := json.Unmarshal([]byte(r.FormValue("items")), &items); err != nil || len(items) == 0 {
		fail("Keranjang kosong atau data tidak valid.")
		return
	}
	// gabungkan item dengan produk yang sama
	merged := map[int64]int64{}
	var order []int64
	for _, it := range items {
		if it.ProductID <= 0 || it.Qty <= 0 {
			continue
		}
		if _, ok := merged[it.ProductID]; !ok {
			order = append(order, it.ProductID)
		}
		merged[it.ProductID] += it.Qty
	}
	if len(order) == 0 {
		fail("Tidak ada item valid di keranjang.")
		return
	}
	discount := parseInt(r.FormValue("discount"))
	if discount < 0 {
		discount = 0
	}
	paid := parseInt(r.FormValue("amount_paid"))
	method := r.FormValue("payment_method")
	if method != "cash" && method != "card" && method != "qris" {
		method = "cash"
	}
	var customerID int64
	customerID, _ = strconv.ParseInt(r.FormValue("customer_id"), 10, 64)
	taxPct := a.taxPercent() // baca sebelum transaksi agar tidak memakai koneksi DB yang sama

	tx, err := a.DB.Begin()
	if err != nil {
		fail("Gagal memulai transaksi database.")
		return
	}
	defer tx.Rollback()

	type line struct {
		ProductID   int64
		Name        string
		Qty         int64
		Price       int64
		Subtotal    int64
	}
	var lines []line
	var subtotal int64
	for _, pid := range order {
		qty := merged[pid]
		var name string
		var price, active int64
		err := tx.QueryRow(`SELECT name, selling_price, active FROM products WHERE id=?`, pid).Scan(&name, &price, &active)
		if err != nil || active == 0 {
			fail("Produk tidak ditemukan atau tidak aktif.")
			return
		}
		var stock int64
		err = tx.QueryRow(`SELECT COALESCE(qty,0) FROM stocks WHERE product_id=? AND branch_id=?`, pid, u.BranchID).Scan(&stock)
		if err != nil {
			stock = 0
		}
		if stock < qty {
			fail(fmt.Sprintf("Stok %s tidak cukup (tersedia %d).", name, stock))
			return
		}
		sub := price * qty
		subtotal += sub
		lines = append(lines, line{ProductID: pid, Name: name, Qty: qty, Price: price, Subtotal: sub})
	}
	if discount > subtotal {
		discount = subtotal
	}
	tax := int64(0)
	if taxPct > 0 {
		tax = int64(float64(subtotal-discount) * taxPct / 100.0)
		if tax < 0 {
			tax = 0
		}
	}
	total := subtotal - discount + tax
	if paid < total {
		fail("Jumlah bayar kurang dari total.")
		return
	}
	change := paid - total

	var shiftID int64
	_ = tx.QueryRow(`SELECT id FROM shifts WHERE user_id=? AND status='open' ORDER BY id DESC LIMIT 1`, u.ID).Scan(&shiftID)

	var nextID int64
	_ = tx.QueryRow(`SELECT COALESCE(MAX(id),0)+1 FROM sales`).Scan(&nextID)
	invoice := fmt.Sprintf("INV-%05d", nextID)
	res, err := tx.Exec(`INSERT INTO sales (invoice_number,branch_id,user_id,customer_id,shift_id,subtotal,discount,tax,total,payment_method,amount_paid,change_amount,status,notes)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,'completed','')`,
		invoice, u.BranchID, u.ID, customerID, shiftID, subtotal, discount, tax, total, method, paid, change)
	if err != nil {
		fail("Gagal menyimpan transaksi: " + err.Error())
		return
	}
	saleID, _ := res.LastInsertId()
	for _, ln := range lines {
		if _, err := tx.Exec(`INSERT INTO sale_items (sale_id,product_id,product_name,qty,price,subtotal) VALUES (?,?,?,?,?,?)`,
			saleID, ln.ProductID, ln.Name, ln.Qty, ln.Price, ln.Subtotal); err != nil {
			fail("Gagal menyimpan item transaksi.")
			return
		}
		if _, err := tx.Exec(`UPDATE stocks SET qty = qty - ? WHERE product_id=? AND branch_id=?`, ln.Qty, ln.ProductID, u.BranchID); err != nil {
			// baris stok mungkin belum ada; buat dengan qty negatif tidak diizinkan
			fail("Gagal mengurangi stok " + ln.Name + ".")
			return
		}
		if _, err := tx.Exec(`INSERT INTO stock_movements (product_id,branch_id,type,qty,note,ref,user_id) VALUES (?,?,'sale',?,?,?,?)`,
			ln.ProductID, u.BranchID, ln.Qty, "Penjualan "+invoice, invoice, u.ID); err != nil {
			fail("Gagal mencatat mutasi stok.")
			return
		}
	}
	if _, err := tx.Exec(`INSERT INTO activity_logs (user_id,action,detail) VALUES (?,?,?)`, u.ID, "checkout", "Penjualan "+invoice+" total "+Rp(total)); err != nil {
		// log tidak wajib
	}
	if err := tx.Commit(); err != nil {
		fail("Gagal menyelesaikan transaksi: " + err.Error())
		return
	}

	// realtime ke Firebase RTDB lewat felino-mod (best-effort)
	a.pushRTDB("realtime/sales/"+invoice, map[string]any{
		"invoice": invoice, "total": total, "payment_method": method,
		"branch_id": u.BranchID, "user": u.Name, "created_at": nowStr(),
	})
	a.pushRTDB("realtime/last_sale", map[string]any{"invoice": invoice, "total": total, "created_at": nowStr()})

	a.redirect(w, r, fmt.Sprintf("/sales/%d?msg=%s", saleID, url.QueryEscape("Transaksi berhasil disimpan.")))
}

// ---------- SALES ----------

func saleMap(m map[string]string) map[string]any {
	label, tone := statusBadge("sale", m["status"])
	return map[string]any{
		"id": parseInt(m["id"]), "invoice_number": m["invoice_number"], "created_at": m["created_at"],
		"cashier_name": m["cashier_name"], "branch_name": m["branch_name"], "customer_name": m["customer_name"],
		"subtotal": parseInt(m["subtotal"]), "discount": parseInt(m["discount"]), "tax": parseInt(m["tax"]),
		"total": parseInt(m["total"]), "amount_paid": parseInt(m["amount_paid"]), "change_amount": parseInt(m["change_amount"]),
		"payment_method": m["payment_method"], "status": m["status"], "status_label": label, "tone": tone, "notes": m["notes"],
	}
}

func (a *App) loadSale(id int64) (map[string]any, []map[string]string, bool) {
	rows, err := queryMaps(a.DB, `SELECT s.*, COALESCE(u.name,'-') AS cashier_name, COALESCE(b.name,'-') AS branch_name, COALESCE(c.name,'') AS customer_name
		FROM sales s LEFT JOIN users u ON u.id=s.user_id LEFT JOIN branches b ON b.id=s.branch_id LEFT JOIN customers c ON c.id=s.customer_id
		WHERE s.id=?`, id)
	if err != nil || len(rows) == 0 {
		return nil, nil, false
	}
	items, err := queryMaps(a.DB, `SELECT * FROM sale_items WHERE sale_id=? ORDER BY id`, id)
	if err != nil {
		items = nil
	}
	return saleMap(rows[0]), items, true
}

func (a *App) handleSaleDetail(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	sale, items, ok := a.loadSale(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	data := map[string]any{"Sale": sale, "Items": items}
	a.render(w, r, "sale_detail", "Detail Penjualan", "sales", data)
}

func (a *App) handleReceipt(w http.ResponseWriter, r *http.Request) {
	sale, items, ok := a.loadSale(pathID(r))
	if !ok {
		http.NotFound(w, r)
		return
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	data := map[string]any{
		"BaseURL":       scheme + "://" + r.Host,
		"Sale":          sale,
		"Items":         items,
		"StoreName":     a.setting("store_name"),
		"StoreAddress":  a.setting("store_address"),
		"StorePhone":    a.setting("store_phone"),
		"ReceiptFooter": a.setting("receipt_footer"),
	}
	a.renderBare(w, r, "receipt", data)
}

func buildListURL(base string, r *http.Request, page int, skip ...string) string {
	skipSet := map[string]bool{"page": true}
	for _, s := range skip {
		skipSet[s] = true
	}
	vals := url.Values{}
	for k, vs := range r.URL.Query() {
		if skipSet[k] || len(vs) == 0 || vs[0] == "" {
			continue
		}
		vals.Set(k, vs[0])
	}
	if page > 1 {
		vals.Set("page", strconv.Itoa(page))
	}
	enc := vals.Encode()
	if enc == "" {
		return base
	}
	return base + "?" + enc
}

func pageLinks(base string, r *http.Request, page, pages int) []map[string]any {
	var out []map[string]any
	start := page - 2
	if start < 1 {
		start = 1
	}
	end := start + 4
	if end > pages {
		end = pages
	}
	if end-start < 4 {
		start = end - 4
		if start < 1 {
			start = 1
		}
	}
	for n := start; n <= end; n++ {
		out = append(out, map[string]any{"N": n, "URL": buildListURL(base, r, n), "Cur": n == page})
	}
	return out
}

func (a *App) handleSalesList(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	status := r.URL.Query().Get("f_status")
	branch := r.URL.Query().Get("f_branch_id")
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	per := 10

	var where []string
	var args []any
	if q != "" {
		where = append(where, "s.invoice_number LIKE ?")
		args = append(args, "%"+q+"%")
	}
	if status != "" {
		where = append(where, "s.status = ?")
		args = append(args, status)
	}
	if branch != "" {
		where = append(where, "s.branch_id = ?")
		args = append(args, branch)
	}
	if from != "" {
		where = append(where, "s.created_at >= ?")
		args = append(args, from)
	}
	if to != "" {
		where = append(where, "s.created_at < date(?, '+1 day')")
		args = append(args, to)
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}
	baseSQL := ` FROM sales s LEFT JOIN users u ON u.id=s.user_id LEFT JOIN branches b ON b.id=s.branch_id LEFT JOIN customers c ON c.id=s.customer_id`
	var total int
	_ = a.DB.QueryRow(`SELECT COUNT(*)`+baseSQL+whereSQL, args...).Scan(&total)
	pages := (total + per - 1) / per
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	rows, _ := queryMaps(a.DB, `SELECT s.id, s.invoice_number, s.created_at, COALESCE(c.name,'-') AS customer_name, COALESCE(u.name,'-') AS cashier_name, COALESCE(b.name,'-') AS branch_name, s.total, s.status`+baseSQL+whereSQL+` ORDER BY s.id DESC LIMIT ? OFFSET ?`, append(args, per, (page-1)*per)...)
	for i := range rows {
		rows[i]["_href"] = "/sales/" + rows[i]["id"]
	}

	statusField := Field{Name: "status", Label: "Status", Type: "badge", Options: []Option{
		{Value: "completed", Label: "Selesai", Tone: "success"},
		{Value: "refunded", Label: "Direfund", Tone: "warn"},
		{Value: "void", Label: "Batal", Tone: "danger"},
	}}
	branchField := Field{Name: "branch_id", Label: "Cabang", Type: "select", Options: a.selectOptions("branches", "name")}
	branchField.Options = append([]Option{{Value: "1", Label: "Cabang Utama"}}, branchField.Options...)

	cols := []Field{
		{Name: "invoice_number", Label: "Invoice"},
		{Name: "created_at", Label: "Tanggal"},
		{Name: "customer_name", Label: "Pelanggan"},
		{Name: "cashier_name", Label: "Kasir"},
		{Name: "branch_name", Label: "Cabang"},
		{Name: "total", Label: "Total", Money: true},
		statusField,
	}
	prevURL, nextURL := "", ""
	if page > 1 {
		prevURL = buildListURL("/sales", r, page-1)
	}
	if page < pages {
		nextURL = buildListURL("/sales", r, page+1)
	}
	data := map[string]any{
		"Title":             "Penjualan",
		"Subtitle":          fmt.Sprintf("%d transaksi tercatat", total),
		"Key":               "sales",
		"BasePath":          "/sales",
		"SearchPlaceholder": "Cari nomor invoice...",
		"Q":                 q,
		"Filters": []map[string]any{
			{"Name": "f_status", "Label": "Status", "Current": status, "Options": []Option{{Value: "completed", Label: "Selesai"}, {Value: "refunded", Label: "Direfund"}, {Value: "void", Label: "Batal"}}},
			{"Name": "f_branch_id", "Label": "Cabang", "Current": branch, "Options": a.selectOptions("branches", "name")},
		},
		"ExtraFilters": `<label class="inline">Dari <input type="date" name="from" value="` + esc(from) + `" style="height:32px;margin:0;font-size:13px;width:auto"></label>
			<label class="inline">Sampai <input type="date" name="to" value="` + esc(to) + `" style="height:32px;margin:0;font-size:13px;width:auto"></label>`,
		"HasFilter":  q != "" || status != "" || branch != "" || from != "" || to != "",
		"Cols":       cols,
		"Rows":       rows,
		"RowLinks":   false,
		"Total":      total,
		"Page":       page,
		"Pages":      pages,
		"PrevURL":    prevURL,
		"NextURL":    nextURL,
		"PageNums":   pageLinks("/sales", r, page, pages),
		"HeadActions": []map[string]string{{"Label": "Export CSV", "URL": "/sales/export?" + r.URL.Query().Encode()}},
	}
	a.render(w, r, "clist", "Penjualan", "sales", data)
}

func (a *App) handleSalesExport(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	status := r.URL.Query().Get("f_status")
	var where []string
	var args []any
	if q != "" {
		where = append(where, "s.invoice_number LIKE ?")
		args = append(args, "%"+q+"%")
	}
	if status != "" {
		where = append(where, "s.status = ?")
		args = append(args, status)
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}
	rows, _ := queryMaps(a.DB, `SELECT s.invoice_number, s.created_at, COALESCE(c.name,'') AS customer, COALESCE(u.name,'') AS cashier, COALESCE(b.name,'') AS branch, s.payment_method, s.subtotal, s.discount, s.tax, s.total, s.status
		FROM sales s LEFT JOIN users u ON u.id=s.user_id LEFT JOIN branches b ON b.id=s.branch_id LEFT JOIN customers c ON c.id=s.customer_id`+whereSQL+` ORDER BY s.id DESC`, args...)
	csvRows := [][]string{{"Invoice", "Tanggal", "Pelanggan", "Kasir", "Cabang", "Metode Bayar", "Subtotal", "Diskon", "Pajak", "Total", "Status"}}
	for _, m := range rows {
		csvRows = append(csvRows, []string{m["invoice_number"], m["created_at"], m["customer"], m["cashier"], m["branch"], m["payment_method"], m["subtotal"], m["discount"], m["tax"], m["total"], m["status"]})
	}
	writeCSV(w, "penjualan.csv", csvRows)
}

// ---------- REFUNDS ----------

func (a *App) handleRefundList(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	status := r.URL.Query().Get("f_status")
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	per := 10
	var where []string
	var args []any
	if q != "" {
		where = append(where, "(s.invoice_number LIKE ? OR rf.reason LIKE ?)")
		args = append(args, "%"+q+"%", "%"+q+"%")
	}
	if status != "" {
		where = append(where, "rf.status = ?")
		args = append(args, status)
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}
	baseSQL := ` FROM refunds rf LEFT JOIN sales s ON s.id=rf.sale_id LEFT JOIN users u ON u.id=rf.user_id`
	var total int
	_ = a.DB.QueryRow(`SELECT COUNT(*)`+baseSQL+whereSQL, args...).Scan(&total)
	pages := (total + per - 1) / per
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	rows, _ := queryMaps(a.DB, `SELECT rf.id, rf.sale_id, COALESCE(s.invoice_number,'-') AS invoice_number, rf.created_at, COALESCE(u.name,'-') AS cashier_name, rf.reason, rf.total, rf.status`+baseSQL+whereSQL+` ORDER BY rf.id DESC LIMIT ? OFFSET ?`, append(args, per, (page-1)*per)...)
	for i := range rows {
		rows[i]["_href"] = "/sales/" + rows[i]["sale_id"]
	}

	statusField := Field{Name: "status", Label: "Status", Type: "badge", Options: []Option{
		{Value: "requested", Label: "Diminta", Tone: "warn"},
		{Value: "approved", Label: "Disetujui", Tone: "info"},
		{Value: "completed", Label: "Selesai", Tone: "success"},
	}}
	cols := []Field{
		{Name: "invoice_number", Label: "Invoice"},
		{Name: "created_at", Label: "Tanggal"},
		{Name: "cashier_name", Label: "Kasir"},
		{Name: "reason", Label: "Alasan"},
		{Name: "total", Label: "Total", Money: true},
		statusField,
	}
	prevURL, nextURL := "", ""
	if page > 1 {
		prevURL = buildListURL("/refunds", r, page-1)
	}
	if page < pages {
		nextURL = buildListURL("/refunds", r, page+1)
	}
	data := map[string]any{
		"Title":             "Refund",
		"Subtitle":          fmt.Sprintf("%d pengajuan refund", total),
		"Key":               "refunds",
		"BasePath":          "/refunds",
		"NewURL":            "/refunds/new",
		"NewLabel":          "+ Refund Baru",
		"SearchPlaceholder": "Cari invoice atau alasan...",
		"Q":                 q,
		"Filters": []map[string]any{
			{"Name": "f_status", "Label": "Status", "Current": status, "Options": []Option{{Value: "requested", Label: "Diminta"}, {Value: "approved", Label: "Disetujui"}, {Value: "completed", Label: "Selesai"}}},
		},
		"HasFilter": q != "" || status != "",
		"Cols":      cols,
		"Rows":      rows,
		"RowLinks":  true,
		"CSRF":      a.csrfToken(r),
		"Total":     total,
		"Page":      page,
		"Pages":     pages,
		"PrevURL":   prevURL,
		"NextURL":   nextURL,
		"PageNums":  pageLinks("/refunds", r, page, pages),
	}
	a.render(w, r, "clist", "Refund", "refunds", data)
}

func (a *App) handleRefundForm(w http.ResponseWriter, r *http.Request) {
	saleID, _ := strconv.ParseInt(r.URL.Query().Get("sale_id"), 10, 64)
	sales, _ := queryMaps(a.DB, `SELECT s.id, s.invoice_number, s.created_at, s.total FROM sales s WHERE s.status='completed' ORDER BY s.id DESC LIMIT 100`)
	saleOpts := []Option{}
	for _, s := range sales {
		saleOpts = append(saleOpts, Option{Value: s["id"], Label: s["invoice_number"] + " · " + s["created_at"] + " · " + Rp(parseInt(s["total"]))})
	}
	data := map[string]any{"Sales": saleOpts, "SaleID": strconv.FormatInt(saleID, 10)}
	if saleID > 0 {
		sale, items, ok := a.loadSale(saleID)
		if ok && sale["status"] == "completed" {
			data["Sale"] = sale
			data["Items"] = items
		}
	}
	a.render(w, r, "refund_form", "Buat Refund", "refunds", data)
}

func (a *App) handleRefundCreate(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	saleID, _ := strconv.ParseInt(r.FormValue("sale_id"), 10, 64)
	reason := strings.TrimSpace(r.FormValue("reason"))
	if saleID <= 0 || reason == "" {
		a.redirect(w, r, "/refunds/new?err="+url.QueryEscape("Transaksi dan alasan wajib diisi."))
		return
	}
	sale, _, ok := a.loadSale(saleID)
	if !ok || sale["status"] != "completed" {
		a.redirect(w, r, "/refunds/new?err="+url.QueryEscape("Transaksi tidak bisa direfund."))
		return
	}
	items, _ := queryMaps(a.DB, `SELECT * FROM sale_items WHERE sale_id=?`, saleID)
	type ri struct {
		ProductID int64
		Name      string
		Qty       int64
		Price     int64
		Subtotal  int64
	}
	var list []ri
	var total int64
	for _, it := range items {
		qty := parseInt(r.FormValue("qty_" + it["id"]))
		if qty <= 0 {
			continue
		}
		maxQty := parseInt(it["qty"])
		if qty > maxQty {
			qty = maxQty
		}
		price := parseInt(it["price"])
		sub := price * qty
		total += sub
		list = append(list, ri{parseInt(it["product_id"]), it["product_name"], qty, price, sub})
	}
	if len(list) == 0 {
		a.redirect(w, r, fmt.Sprintf("/refunds/new?sale_id=%d&err=%s", saleID, url.QueryEscape("Pilih minimal satu item dengan qty retur.")))
		return
	}
	tx, err := a.DB.Begin()
	if err != nil {
		a.redirect(w, r, "/refunds?err="+url.QueryEscape("Gagal memulai transaksi."))
		return
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT INTO refunds (sale_id,user_id,reason,total,status) VALUES (?,?,?,?,'requested')`, saleID, u.ID, reason, total)
	if err != nil {
		a.redirect(w, r, "/refunds?err="+url.QueryEscape("Gagal membuat refund."))
		return
	}
	rid, _ := res.LastInsertId()
	for _, ln := range list {
		if _, err := tx.Exec(`INSERT INTO refund_items (refund_id,product_id,product_name,qty,price,subtotal) VALUES (?,?,?,?,?,?)`,
			rid, ln.ProductID, ln.Name, ln.Qty, ln.Price, ln.Subtotal); err != nil {
			a.redirect(w, r, "/refunds?err="+url.QueryEscape("Gagal menyimpan item refund."))
			return
		}
	}
	if err := tx.Commit(); err != nil {
		a.redirect(w, r, "/refunds?err="+url.QueryEscape("Gagal menyimpan refund."))
		return
	}
	a.log(u.ID, "refund_request", fmt.Sprintf("Refund #%d untuk %v", rid, sale["invoice_number"]))
	a.redirect(w, r, "/refunds?msg="+url.QueryEscape("Pengajuan refund dibuat."))
}

func (a *App) handleRefundApprove(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := pathID(r)
	tx, err := a.DB.Begin()
	if err != nil {
		a.redirect(w, r, "/refunds?err="+url.QueryEscape("Gagal memproses."))
		return
	}
	defer tx.Rollback()
	var saleID int64
	var status string
	err = tx.QueryRow(`SELECT sale_id, status FROM refunds WHERE id=?`, id).Scan(&saleID, &status)
	if err != nil || status != "requested" {
		a.redirect(w, r, "/refunds?err="+url.QueryEscape("Refund tidak ditemukan atau sudah diproses."))
		return
	}
	var branchID, invoice string
	_ = tx.QueryRow(`SELECT branch_id, invoice_number FROM sales WHERE id=?`, saleID).Scan(&branchID, &invoice)
	rows, err := tx.Query(`SELECT product_id, product_name, qty FROM refund_items WHERE refund_id=?`, id)
	if err != nil {
		a.redirect(w, r, "/refunds?err="+url.QueryEscape("Gagal membaca item refund."))
		return
	}
	type ritem struct {
		pid   int64
		name  string
		qty   int64
	}
	var items []ritem
	for rows.Next() {
		var it ritem
		if rows.Scan(&it.pid, &it.name, &it.qty) == nil {
			items = append(items, it)
		}
	}
	rows.Close()
	for _, it := range items {
		_, _ = tx.Exec(`INSERT INTO stocks (product_id,branch_id,qty) VALUES (?,?,?)
			ON CONFLICT(product_id,branch_id) DO UPDATE SET qty = qty + excluded.qty`, it.pid, branchID, it.qty)
		_, _ = tx.Exec(`INSERT INTO stock_movements (product_id,branch_id,type,qty,note,ref,user_id) VALUES (?,?,'refund',?,?,?,?)`,
			it.pid, branchID, it.qty, "Refund "+invoice, invoice, u.ID)
	}
	if _, err := tx.Exec(`UPDATE refunds SET status='approved' WHERE id=?`, id); err != nil {
		a.redirect(w, r, "/refunds?err="+url.QueryEscape("Gagal menyetujui refund."))
		return
	}
	if err := tx.Commit(); err != nil {
		a.redirect(w, r, "/refunds?err="+url.QueryEscape("Gagal menyimpan."))
		return
	}
	a.log(u.ID, "refund_approve", fmt.Sprintf("Setujui refund #%d", id))
	a.redirect(w, r, "/refunds?msg="+url.QueryEscape("Refund disetujui dan stok dikembalikan."))
}

func (a *App) handleRefundComplete(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := pathID(r)
	res, err := a.DB.Exec(`UPDATE refunds SET status='completed' WHERE id=? AND status='approved'`, id)
	if err != nil {
		a.redirect(w, r, "/refunds?err="+url.QueryEscape("Gagal menyelesaikan refund."))
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		a.redirect(w, r, "/refunds?err="+url.QueryEscape("Refund harus disetujui terlebih dahulu."))
		return
	}
	a.log(u.ID, "refund_complete", fmt.Sprintf("Selesaikan refund #%d", id))
	a.redirect(w, r, "/refunds?msg="+url.QueryEscape("Refund selesai."))
}

var _ = sql.ErrNoRows
