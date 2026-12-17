package app

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// ---------- STOCK ----------

func (a *App) handleStockList(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	branch := r.URL.Query().Get("f_branch_id")
	stockStatus := r.URL.Query().Get("f_status")
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	per := 10
	var where []string
	var args []any
	where = append(where, "p.active=1")
	if q != "" {
		where = append(where, "(p.name LIKE ? OR p.sku LIKE ? OR p.barcode LIKE ?)")
		args = append(args, "%"+q+"%", "%"+q+"%", "%"+q+"%")
	}
	if branch != "" {
		where = append(where, "st.branch_id = ?")
		args = append(args, branch)
	}
	whereSQL := " WHERE " + strings.Join(where, " AND ")
	switch stockStatus {
	case "low":
		whereSQL += " AND st.qty <= p.stock_min"
	case "out":
		whereSQL += " AND st.qty <= 0"
	case "ok":
		whereSQL += " AND st.qty > p.stock_min"
	}
	baseSQL := ` FROM stocks st JOIN products p ON p.id=st.product_id JOIN branches br ON br.id=st.branch_id`
	if branch == "" {
		baseSQL = ` FROM stocks st JOIN products p ON p.id=st.product_id JOIN branches br ON br.id=st.branch_id`
	}
	var total int
	_ = a.DB.QueryRow(`SELECT COUNT(*)`+baseSQL+whereSQL, args...).Scan(&total)
	pages := (total + per - 1) / per
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	rows, _ := queryMaps(a.DB, `SELECT st.id, p.id AS product_id, p.name AS product_name, COALESCE(p.sku,'') AS sku, br.name AS branch_name, st.qty, p.stock_min`+baseSQL+whereSQL+` ORDER BY (st.qty <= p.stock_min) DESC, p.name ASC LIMIT ? OFFSET ?`, append(args, per, (page-1)*per)...)
	for i := range rows {
		if parseInt(rows[i]["qty"]) <= 0 {
			rows[i]["_status"] = "out"
		} else if parseInt(rows[i]["qty"]) <= parseInt(rows[i]["stock_min"]) {
			rows[i]["_status"] = "low"
		} else {
			rows[i]["_status"] = "ok"
		}
		rows[i]["_href"] = "/products/" + rows[i]["product_id"]
	}
	cols := []Field{
		{Name: "product_name", Label: "Produk"},
		{Name: "sku", Label: "SKU"},
		{Name: "branch_name", Label: "Cabang"},
		{Name: "_status", Label: "Status", Type: "badge", Options: []Option{
			{Value: "ok", Label: "Aman", Tone: "success"},
			{Value: "low", Label: "Menipis", Tone: "warn"},
			{Value: "out", Label: "Habis", Tone: "danger"},
		}},
		{Name: "qty", Label: "Stok", Type: "text", Money: false},
		{Name: "stock_min", Label: "Min"},
	}
	prevURL, nextURL := "", ""
	if page > 1 {
		prevURL = buildListURL("/stock", r, page-1)
	}
	if page < pages {
		nextURL = buildListURL("/stock", r, page+1)
	}
	data := map[string]any{
		"Title":             "Stok",
		"Subtitle":          fmt.Sprintf("%d baris stok", total),
		"Key":               "stock",
		"BasePath":          "/stock",
		"SearchPlaceholder": "Cari produk / SKU / barcode...",
		"Q":                 q,
		"Filters": []map[string]any{
			{"Name": "f_branch_id", "Label": "Cabang", "Current": branch, "Options": a.selectOptions("branches", "name")},
			{"Name": "f_status", "Label": "Status", "Current": stockStatus, "Options": []Option{{Value: "ok", Label: "Aman"}, {Value: "low", Label: "Menipis"}, {Value: "out", Label: "Habis"}}},
		},
		"HasFilter":  q != "" || branch != "" || stockStatus != "",
		"Cols":       cols,
		"Rows":       rows,
		"RowLinks":   false,
		"Total":      total,
		"Page":       page,
		"Pages":      pages,
		"PrevURL":    prevURL,
		"NextURL":    nextURL,
		"PageNums":   pageLinks("/stock", r, page, pages),
		"HeadActions": []map[string]string{
			{"Label": "+ Penyesuaian Stok", "URL": "/stock/adjust"},
			{"Label": "Riwayat Mutasi", "URL": "/stock/movements"},
		},
	}
	a.render(w, r, "clist", "Stok", "stock", data)
}

func (a *App) productOptions() []Option {
	rows, _ := queryMaps(a.DB, `SELECT id, name, COALESCE(sku,'') AS sku FROM products WHERE active=1 ORDER BY name`)
	var out []Option
	for _, m := range rows {
		label := m["name"]
		if m["sku"] != "" {
			label += " (" + m["sku"] + ")"
		}
		out = append(out, Option{Value: m["id"], Label: label})
	}
	return out
}

func (a *App) handleStockAdjustForm(w http.ResponseWriter, r *http.Request) {
	data := map[string]any{
		"Products": a.productOptions(),
		"Branches": a.selectOptions("branches", "name"),
	}
	a.render(w, r, "stock_adjust", "Penyesuaian Stok", "stock", data)
}

func (a *App) handleStockAdjust(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	productID := parseInt(r.FormValue("product_id"))
	branchID := parseInt(r.FormValue("branch_id"))
	typ := r.FormValue("type")
	qty := parseInt(r.FormValue("qty"))
	note := strings.TrimSpace(r.FormValue("note"))
	if productID <= 0 || branchID <= 0 || qty < 0 || (typ != "in" && typ != "out" && typ != "adjust") {
		a.redirect(w, r, "/stock/adjust?err="+url.QueryEscape("Data penyesuaian tidak valid."))
		return
	}
	tx, err := a.DB.Begin()
	if err != nil {
		a.redirect(w, r, "/stock/adjust?err="+url.QueryEscape("Gagal memulai transaksi."))
		return
	}
	defer tx.Rollback()
	var pname string
	if err := tx.QueryRow(`SELECT name FROM products WHERE id=?`, productID).Scan(&pname); err != nil {
		a.redirect(w, r, "/stock/adjust?err="+url.QueryEscape("Produk tidak ditemukan."))
		return
	}
	if _, err := tx.Exec(`INSERT OR IGNORE INTO stocks (product_id,branch_id,qty) VALUES (?,?,0)`, productID, branchID); err != nil {
		a.redirect(w, r, "/stock/adjust?err="+url.QueryEscape("Gagal menyiapkan stok."))
		return
	}
	var cur int64
	_ = tx.QueryRow(`SELECT qty FROM stocks WHERE product_id=? AND branch_id=?`, productID, branchID).Scan(&cur)
	var next, delta int64
	switch typ {
	case "in":
		next = cur + qty
		delta = qty
	case "out":
		if qty > cur {
			a.redirect(w, r, "/stock/adjust?err="+url.QueryEscape("Stok keluar melebihi stok saat ini."))
			return
		}
		next = cur - qty
		delta = -qty
	case "adjust":
		next = qty
		delta = next - cur
	}
	if _, err := tx.Exec(`UPDATE stocks SET qty=? WHERE product_id=? AND branch_id=?`, next, productID, branchID); err != nil {
		a.redirect(w, r, "/stock/adjust?err="+url.QueryEscape("Gagal mengubah stok."))
		return
	}
	if note == "" {
		note = "Penyesuaian stok manual"
	}
	if _, err := tx.Exec(`INSERT INTO stock_movements (product_id,branch_id,type,qty,note,ref,user_id) VALUES (?,?,?,?,?,'manual',?)`,
		productID, branchID, typ, qty, note, u.ID); err != nil {
		a.redirect(w, r, "/stock/adjust?err="+url.QueryEscape("Gagal mencatat mutasi."))
		return
	}
	if err := tx.Commit(); err != nil {
		a.redirect(w, r, "/stock/adjust?err="+url.QueryEscape("Gagal menyimpan."))
		return
	}
	a.log(u.ID, "stock_adjust", fmt.Sprintf("%s %s qty %d (delta %+d)", typ, pname, qty, delta))
	a.redirect(w, r, "/stock?msg="+url.QueryEscape("Stok "+pname+" berhasil diperbarui."))
}

func (a *App) handleMovements(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	typ := r.URL.Query().Get("f_type")
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	per := 15
	var where []string
	var args []any
	if q != "" {
		where = append(where, "(p.name LIKE ? OR sm.ref LIKE ? OR sm.note LIKE ?)")
		args = append(args, "%"+q+"%", "%"+q+"%", "%"+q+"%")
	}
	if typ != "" {
		where = append(where, "sm.type = ?")
		args = append(args, typ)
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}
	baseSQL := ` FROM stock_movements sm LEFT JOIN products p ON p.id=sm.product_id LEFT JOIN branches b ON b.id=sm.branch_id LEFT JOIN users u ON u.id=sm.user_id`
	var total int
	_ = a.DB.QueryRow(`SELECT COUNT(*)`+baseSQL+whereSQL, args...).Scan(&total)
	pages := (total + per - 1) / per
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	rows, _ := queryMaps(a.DB, `SELECT sm.id, sm.created_at, COALESCE(p.name,'-') AS product_name, COALESCE(b.name,'-') AS branch_name, sm.type, sm.qty, sm.note, sm.ref, COALESCE(u.name,'-') AS user_name`+baseSQL+whereSQL+` ORDER BY sm.id DESC LIMIT ? OFFSET ?`, append(args, per, (page-1)*per)...)
	cols := []Field{
		{Name: "created_at", Label: "Waktu"},
		{Name: "product_name", Label: "Produk"},
		{Name: "branch_name", Label: "Cabang"},
		{Name: "type", Label: "Tipe", Type: "badge", Options: []Option{
			{Value: "in", Label: "Masuk", Tone: "success"},
			{Value: "out", Label: "Keluar", Tone: "danger"},
			{Value: "adjust", Label: "Sesuaikan", Tone: "info"},
			{Value: "sale", Label: "Penjualan", Tone: "purple"},
			{Value: "purchase", Label: "Pembelian", Tone: "success"},
			{Value: "refund", Label: "Refund", Tone: "warn"},
		}},
		{Name: "qty", Label: "Qty"},
		{Name: "note", Label: "Catatan"},
		{Name: "user_name", Label: "User"},
	}
	prevURL, nextURL := "", ""
	if page > 1 {
		prevURL = buildListURL("/stock/movements", r, page-1)
	}
	if page < pages {
		nextURL = buildListURL("/stock/movements", r, page+1)
	}
	data := map[string]any{
		"Title":             "Riwayat Mutasi Stok",
		"Subtitle":          fmt.Sprintf("%d mutasi tercatat", total),
		"Key":               "movements",
		"BasePath":          "/stock/movements",
		"SearchPlaceholder": "Cari produk / referensi / catatan...",
		"Q":                 q,
		"Filters": []map[string]any{
			{"Name": "f_type", "Label": "Tipe", "Current": typ, "Options": []Option{
				{Value: "in", Label: "Masuk"}, {Value: "out", Label: "Keluar"}, {Value: "adjust", Label: "Sesuaikan"},
				{Value: "sale", Label: "Penjualan"}, {Value: "purchase", Label: "Pembelian"}, {Value: "refund", Label: "Refund"},
			}},
		},
		"HasFilter": q != "" || typ != "",
		"Cols":      cols,
		"Rows":      rows,
		"RowLinks":  false,
		"Total":     total,
		"Page":      page,
		"Pages":     pages,
		"PrevURL":   prevURL,
		"NextURL":   nextURL,
		"PageNums":  pageLinks("/stock/movements", r, page, pages),
		"HeadActions": []map[string]string{
			{"Label": "← Stok", "URL": "/stock"},
		},
	}
	a.render(w, r, "clist", "Riwayat Mutasi Stok", "stock", data)
}

// ---------- PURCHASES ----------

func (a *App) handlePurchaseList(w http.ResponseWriter, r *http.Request) {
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
		where = append(where, "p.invoice_number LIKE ?")
		args = append(args, "%"+q+"%")
	}
	if status != "" {
		where = append(where, "p.status = ?")
		args = append(args, status)
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}
	baseSQL := ` FROM purchases p LEFT JOIN suppliers sp ON sp.id=p.supplier_id LEFT JOIN branches b ON b.id=p.branch_id`
	var total int
	_ = a.DB.QueryRow(`SELECT COUNT(*)`+baseSQL+whereSQL, args...).Scan(&total)
	pages := (total + per - 1) / per
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	rows, _ := queryMaps(a.DB, `SELECT p.id, p.invoice_number, p.created_at, COALESCE(sp.name,'-') AS supplier_name, COALESCE(b.name,'-') AS branch_name, p.total, p.status`+baseSQL+whereSQL+` ORDER BY p.id DESC LIMIT ? OFFSET ?`, append(args, per, (page-1)*per)...)
	for i := range rows {
		rows[i]["_href"] = "/purchases/" + rows[i]["id"]
	}
	cols := []Field{
		{Name: "invoice_number", Label: "Invoice"},
		{Name: "created_at", Label: "Tanggal"},
		{Name: "supplier_name", Label: "Supplier"},
		{Name: "branch_name", Label: "Cabang"},
		{Name: "total", Label: "Total", Money: true},
		{Name: "status", Label: "Status", Type: "badge", Options: []Option{
			{Value: "draft", Label: "Draft", Tone: "muted"},
			{Value: "ordered", Label: "Dipesan", Tone: "info"},
			{Value: "received", Label: "Diterima", Tone: "success"},
			{Value: "cancelled", Label: "Batal", Tone: "danger"},
		}},
	}
	prevURL, nextURL := "", ""
	if page > 1 {
		prevURL = buildListURL("/purchases", r, page-1)
	}
	if page < pages {
		nextURL = buildListURL("/purchases", r, page+1)
	}
	data := map[string]any{
		"Title":             "Pembelian",
		"Subtitle":          fmt.Sprintf("%d pesanan pembelian", total),
		"Key":               "purchases",
		"BasePath":          "/purchases",
		"NewURL":            "/purchases/new",
		"SearchPlaceholder": "Cari nomor invoice...",
		"Q":                 q,
		"Filters": []map[string]any{
			{"Name": "f_status", "Label": "Status", "Current": status, "Options": []Option{
				{Value: "draft", Label: "Draft"}, {Value: "ordered", Label: "Dipesan"}, {Value: "received", Label: "Diterima"}, {Value: "cancelled", Label: "Batal"},
			}},
		},
		"HasFilter": q != "" || status != "",
		"Cols":      cols,
		"Rows":      rows,
		"RowLinks":  false,
		"Total":     total,
		"Page":      page,
		"Pages":     pages,
		"PrevURL":   prevURL,
		"NextURL":   nextURL,
		"PageNums":  pageLinks("/purchases", r, page, pages),
	}
	a.render(w, r, "clist", "Pembelian", "purchases", data)
}

func (a *App) purchaseProducts() []map[string]string {
	rows, _ := queryMaps(a.DB, `SELECT id, name, COALESCE(sku,'') AS sku, purchase_price FROM products WHERE active=1 ORDER BY name`)
	out := make([]map[string]string, 0, len(rows))
	for _, m := range rows {
		label := m["name"]
		if m["sku"] != "" {
			label += " (" + m["sku"] + ")"
		}
		out = append(out, map[string]string{"Value": m["id"], "Label": label, "Price": m["purchase_price"]})
	}
	return out
}

func (a *App) handlePurchaseForm(w http.ResponseWriter, r *http.Request) {
	data := map[string]any{
		"Suppliers": a.selectOptions("suppliers", "name"),
		"Branches":  a.selectOptions("branches", "name"),
		"Products":  a.purchaseProducts(),
	}
	a.render(w, r, "purchase_form", "New Pembelian", "purchases", data)
}

func (a *App) handlePurchaseCreate(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	supplierID := parseInt(r.FormValue("supplier_id"))
	branchID := parseInt(r.FormValue("branch_id"))
	notes := strings.TrimSpace(r.FormValue("notes"))
	if supplierID <= 0 || branchID <= 0 {
		a.redirect(w, r, "/purchases/new?err="+url.QueryEscape("Supplier dan cabang wajib dipilih."))
		return
	}
	type pitem struct {
		ProductID int64
		Name      string
		Qty       int64
		Price     int64
		Subtotal  int64
	}
	var items []pitem
	var total int64
	for i := 0; i < 100; i++ {
		pid := parseInt(r.FormValue(fmt.Sprintf("product_id_%d", i)))
		qty := parseInt(r.FormValue(fmt.Sprintf("qty_%d", i)))
		price := parseInt(r.FormValue(fmt.Sprintf("price_%d", i)))
		if pid <= 0 || qty <= 0 {
			continue
		}
		if price < 0 {
			price = 0
		}
		var name string
		if err := a.DB.QueryRow(`SELECT name FROM products WHERE id=?`, pid).Scan(&name); err != nil {
			a.redirect(w, r, "/purchases/new?err="+url.QueryEscape("Produk tidak ditemukan."))
			return
		}
		sub := qty * price
		total += sub
		items = append(items, pitem{pid, name, qty, price, sub})
	}
	if len(items) == 0 {
		a.redirect(w, r, "/purchases/new?err="+url.QueryEscape("Tambahkan minimal satu item pembelian."))
		return
	}
	tx, err := a.DB.Begin()
	if err != nil {
		a.redirect(w, r, "/purchases/new?err="+url.QueryEscape("Gagal memulai transaksi."))
		return
	}
	defer tx.Rollback()
	var nextID int64
	_ = tx.QueryRow(`SELECT COALESCE(MAX(id),0)+1 FROM purchases`).Scan(&nextID)
	invoice := fmt.Sprintf("PO-%05d", nextID)
	res, err := tx.Exec(`INSERT INTO purchases (invoice_number,supplier_id,branch_id,notes,status,total) VALUES (?,?,?,?,'draft',?)`,
		invoice, supplierID, branchID, notes, total)
	if err != nil {
		a.redirect(w, r, "/purchases/new?err="+url.QueryEscape("Gagal menyimpan pembelian."))
		return
	}
	pid, _ := res.LastInsertId()
	for _, it := range items {
		if _, err := tx.Exec(`INSERT INTO purchase_items (purchase_id,product_id,product_name,qty,price,subtotal) VALUES (?,?,?,?,?,?)`,
			pid, it.ProductID, it.Name, it.Qty, it.Price, it.Subtotal); err != nil {
			a.redirect(w, r, "/purchases/new?err="+url.QueryEscape("Gagal menyimpan item pembelian."))
			return
		}
	}
	if err := tx.Commit(); err != nil {
		a.redirect(w, r, "/purchases/new?err="+url.QueryEscape("Gagal menyimpan pembelian."))
		return
	}
	a.log(u.ID, "purchase_create", "Pembelian "+invoice)
	a.redirect(w, r, fmt.Sprintf("/purchases/%d?msg=%s", pid, url.QueryEscape("Pembelian berhasil dibuat.")))
}

func (a *App) loadPurchase(id int64) (map[string]any, []map[string]string, bool) {
	rows, err := queryMaps(a.DB, `SELECT p.*, COALESCE(sp.name,'') AS supplier_name, COALESCE(b.name,'-') AS branch_name
		FROM purchases p LEFT JOIN suppliers sp ON sp.id=p.supplier_id LEFT JOIN branches b ON b.id=p.branch_id WHERE p.id=?`, id)
	if err != nil || len(rows) == 0 {
		return nil, nil, false
	}
	items, _ := queryMaps(a.DB, `SELECT * FROM purchase_items WHERE purchase_id=? ORDER BY id`, id)
	var count int64
	for _, it := range items {
		count += parseInt(it["qty"])
	}
	m := rows[0]
	label, tone := statusBadge("purchase", m["status"])
	pm := map[string]any{
		"id": parseInt(m["id"]), "invoice_number": m["invoice_number"], "created_at": m["created_at"],
		"supplier_name": m["supplier_name"], "branch_name": m["branch_name"], "notes": m["notes"],
		"status": m["status"], "status_label": label, "tone": tone, "total": parseInt(m["total"]),
		"item_count": count, "received_at": m["received_at"],
	}
	return pm, items, true
}

func (a *App) handlePurchaseDetail(w http.ResponseWriter, r *http.Request) {
	p, items, ok := a.loadPurchase(pathID(r))
	if !ok {
		http.NotFound(w, r)
		return
	}
	a.render(w, r, "purchase_detail", "Detail Pembelian", "purchases", map[string]any{"Purchase": p, "Items": items})
}

func (a *App) handlePurchaseReceive(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := pathID(r)
	tx, err := a.DB.Begin()
	if err != nil {
		a.redirect(w, r, fmt.Sprintf("/purchases/%d?err=%s", id, url.QueryEscape("Gagal memproses.")))
		return
	}
	defer tx.Rollback()
	var branchID int64
	var status, invoice string
	err = tx.QueryRow(`SELECT branch_id, status, invoice_number FROM purchases WHERE id=?`, id).Scan(&branchID, &status, &invoice)
	if err != nil {
		a.redirect(w, r, "/purchases?err="+url.QueryEscape("Pembelian tidak ditemukan."))
		return
	}
	if status == "received" || status == "cancelled" {
		a.redirect(w, r, fmt.Sprintf("/purchases/%d?err=%s", id, url.QueryEscape("Status pembelian tidak bisa diterima.")))
		return
	}
	rows, err := tx.Query(`SELECT product_id, product_name, qty FROM purchase_items WHERE purchase_id=?`, id)
	if err != nil {
		a.redirect(w, r, fmt.Sprintf("/purchases/%d?err=%s", id, url.QueryEscape("Gagal membaca item pembelian.")))
		return
	}
	type it struct {
		pid  int64
		name string
		qty  int64
	}
	var items []it
	for rows.Next() {
		var x it
		if rows.Scan(&x.pid, &x.name, &x.qty) == nil {
			items = append(items, x)
		}
	}
	rows.Close()
	for _, x := range items {
		if _, err := tx.Exec(`INSERT INTO stocks (product_id,branch_id,qty) VALUES (?,?,?)
			ON CONFLICT(product_id,branch_id) DO UPDATE SET qty = qty + excluded.qty`, x.pid, branchID, x.qty); err != nil {
			a.redirect(w, r, fmt.Sprintf("/purchases/%d?err=%s", id, url.QueryEscape("Gagal menambah stok.")))
			return
		}
		if _, err := tx.Exec(`INSERT INTO stock_movements (product_id,branch_id,type,qty,note,ref,user_id) VALUES (?,?,'purchase',?,?,?,?)`,
			x.pid, branchID, x.qty, "Pembelian "+invoice, invoice, u.ID); err != nil {
			a.redirect(w, r, fmt.Sprintf("/purchases/%d?err=%s", id, url.QueryEscape("Gagal mencatat mutasi stok.")))
			return
		}
	}
	if _, err := tx.Exec(`UPDATE purchases SET status='received', received_at=? WHERE id=?`, nowStr(), id); err != nil {
		a.redirect(w, r, fmt.Sprintf("/purchases/%d?err=%s", id, url.QueryEscape("Gagal memperbarui status.")))
		return
	}
	if err := tx.Commit(); err != nil {
		a.redirect(w, r, fmt.Sprintf("/purchases/%d?err=%s", id, url.QueryEscape("Gagal menyimpan.")))
		return
	}
	a.log(u.ID, "purchase_receive", "Terima pembelian "+invoice)
	a.redirect(w, r, fmt.Sprintf("/purchases/%d?msg=%s", id, url.QueryEscape("Barang diterima dan stok ditambahkan.")))
}

func (a *App) handlePurchaseCancel(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := pathID(r)
	res, err := a.DB.Exec(`UPDATE purchases SET status='cancelled' WHERE id=? AND status IN ('draft','ordered')`, id)
	if err != nil {
		a.redirect(w, r, fmt.Sprintf("/purchases/%d?err=%s", id, url.QueryEscape("Gagal membatalkan.")))
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		a.redirect(w, r, fmt.Sprintf("/purchases/%d?err=%s", id, url.QueryEscape("Pembelian tidak bisa dibatalkan.")))
		return
	}
	a.log(u.ID, "purchase_cancel", fmt.Sprintf("Batalkan pembelian #%d", id))
	a.redirect(w, r, fmt.Sprintf("/purchases/%d?msg=%s", id, url.QueryEscape("Pembelian dibatalkan.")))
}

var _ = strings.TrimSpace
