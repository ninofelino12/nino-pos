package app

import (
	"database/sql"
	"fmt"
	"html"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Option adalah pilihan dropdown.
type Option struct {
	Value string
	Label string
	Tone  string
}

// Field adalah satu kolom form/tabel.
type Field struct {
	Name        string
	Label       string
	Type        string // text, number, textarea, select, checkbox, password, badge
	Tab         string
	Placeholder string
	Help        string
	Options     []Option
	Required    bool
	Money       bool
	Full        bool
	List        bool
	Sortable    bool
	Filter      bool
	Group       bool
	Disabled    bool
	Current     string
}

// Res adalah satu resource CRUD.
type Res struct {
	Key         string
	Title       string
	Table       string
	BasePath    string
	Fields      []Field
	SearchCols  []string
	DefaultSort string
}

type resRoute struct {
	pattern string
	handler http.HandlerFunc
}

func (res *Res) routes(a *App) []resRoute {
	return []resRoute{
		{"GET " + res.BasePath, a.handleList(res)},
		{"GET " + res.BasePath + "/new", a.handleForm(res)},
		{"POST " + res.BasePath, a.handleSave(res)},
		{"GET " + res.BasePath + "/{id}", a.handleForm(res)},
		{"POST " + res.BasePath + "/{id}", a.handleSave(res)},
		{"POST " + res.BasePath + "/{id}/delete", a.handleDelete(res)},
		{"POST " + res.BasePath + "/bulk", a.handleBulk(res)},
	}
}

// aktifField adalah field standar untuk kolom aktif.
func aktifField() Field {
	return Field{Name: "active", Label: "Status", Type: "badge", List: true, Sortable: true, Filter: true, Group: true,
		Options: []Option{{Value: "1", Label: "Aktif", Tone: "success"}, {Value: "0", Label: "Nonaktif", Tone: "muted"}}}
}

func (a *App) selectOptions(table, labelCol string) []Option {
	rows, err := a.DB.Query(`SELECT id, ` + labelCol + ` FROM ` + table + ` ORDER BY ` + labelCol)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Option
	for rows.Next() {
		var id int64
		var label string
		if err := rows.Scan(&id, &label); err == nil {
			out = append(out, Option{Value: strconv.FormatInt(id, 10), Label: label})
		}
	}
	return out
}

// resources mendefinisikan semua modul CRUD.
func (a *App) resources() []*Res {
	catOpts := a.selectOptions("categories", "name")
	branchOpts := a.selectOptions("branches", "name")
	return []*Res{
		{
			Key: "categories", Title: "Kategori", Table: "categories", BasePath: "/categories", DefaultSort: "name", SearchCols: []string{"name", "description"},
			Fields: []Field{
				{Name: "name", Label: "Nama Kategori", Type: "text", Tab: "Informasi", Required: true, List: true, Sortable: true, Full: true},
				{Name: "description", Label: "Deskripsi", Type: "textarea", Tab: "Informasi", List: true, Full: true},
				aktifField(),
			},
		},
		{
			Key: "products", Title: "Produk", Table: "products", BasePath: "/products", DefaultSort: "-id", SearchCols: []string{"name", "sku", "barcode"},
			Fields: []Field{
				{Name: "name", Label: "Nama Produk", Type: "text", Tab: "General Information", Required: true, List: true, Sortable: true, Full: true},
				{Name: "sku", Label: "SKU", Type: "text", Tab: "General Information", List: true, Sortable: true},
				{Name: "barcode", Label: "Barcode", Type: "text", Tab: "General Information", List: true},
				{Name: "category_id", Label: "Kategori", Type: "select", Tab: "General Information", Options: catOpts, List: true, Filter: true, Group: true, Sortable: true},
				{Name: "unit", Label: "Satuan", Type: "text", Tab: "General Information", List: true, Placeholder: "pcs"},
				{Name: "stock_min", Label: "Stok Minimum", Type: "number", Tab: "Inventory", List: true},
				{Name: "purchase_price", Label: "Harga Beli (Rp)", Type: "number", Tab: "Pricing", Money: true, List: true, Sortable: true},
				{Name: "selling_price", Label: "Harga Jual (Rp)", Type: "number", Tab: "Pricing", Money: true, List: true, Sortable: true},
				{Name: "image_url", Label: "URL Gambar", Type: "text", Tab: "Purchase", Full: true, Placeholder: "https://..."},
				aktifField(),
			},
		},
		{
			Key: "suppliers", Title: "Supplier", Table: "suppliers", BasePath: "/suppliers", DefaultSort: "name", SearchCols: []string{"name", "phone", "email"},
			Fields: []Field{
				{Name: "name", Label: "Nama Supplier", Type: "text", Tab: "Informasi", Required: true, List: true, Sortable: true, Full: true},
				{Name: "phone", Label: "Telepon", Type: "text", Tab: "Informasi", List: true},
				{Name: "email", Label: "Email", Type: "text", Tab: "Informasi", List: true},
				{Name: "address", Label: "Alamat", Type: "textarea", Tab: "Informasi", Full: true},
				{Name: "notes", Label: "Catatan", Type: "textarea", Tab: "Informasi", Full: true},
				aktifField(),
			},
		},
		{
			Key: "customers", Title: "Pelanggan", Table: "customers", BasePath: "/customers", DefaultSort: "name", SearchCols: []string{"name", "phone", "email"},
			Fields: []Field{
				{Name: "name", Label: "Nama Pelanggan", Type: "text", Tab: "Informasi", Required: true, List: true, Sortable: true, Full: true},
				{Name: "phone", Label: "Telepon", Type: "text", Tab: "Informasi", List: true},
				{Name: "email", Label: "Email", Type: "text", Tab: "Informasi", List: true},
				{Name: "address", Label: "Alamat", Type: "textarea", Tab: "Informasi", Full: true},
				aktifField(),
			},
		},
		{
			Key: "members", Title: "Member", Table: "members", BasePath: "/members", DefaultSort: "name", SearchCols: []string{"name", "phone", "email"},
			Fields: []Field{
				{Name: "name", Label: "Nama Member", Type: "text", Tab: "Informasi", Required: true, List: true, Sortable: true, Full: true},
				{Name: "phone", Label: "Telepon", Type: "text", Tab: "Informasi", List: true},
				{Name: "email", Label: "Email", Type: "text", Tab: "Informasi", List: true},
				{Name: "tier", Label: "Tier", Type: "select", Tab: "Informasi", List: true, Filter: true,
					Options: []Option{{Value: "Silver", Label: "Silver"}, {Value: "Gold", Label: "Gold"}, {Value: "Platinum", Label: "Platinum"}}},
				{Name: "points", Label: "Poin", Type: "number", Tab: "Informasi", List: true, Sortable: true},
				aktifField(),
			},
		},
		{
			Key: "employees", Title: "Karyawan", Table: "employees", BasePath: "/employees", DefaultSort: "name", SearchCols: []string{"name", "position", "phone", "email"},
			Fields: []Field{
				{Name: "name", Label: "Nama Karyawan", Type: "text", Tab: "Informasi", Required: true, List: true, Sortable: true, Full: true},
				{Name: "position", Label: "Jabatan", Type: "text", Tab: "Informasi", List: true},
				{Name: "phone", Label: "Telepon", Type: "text", Tab: "Informasi", List: true},
				{Name: "email", Label: "Email", Type: "text", Tab: "Informasi", List: true},
				{Name: "branch_id", Label: "Cabang", Type: "select", Tab: "Informasi", Options: branchOpts, List: true, Filter: true, Group: true},
				aktifField(),
			},
		},
		{
			Key: "branches", Title: "Multi Cabang", Table: "branches", BasePath: "/branches", DefaultSort: "name", SearchCols: []string{"name", "code", "address"},
			Fields: []Field{
				{Name: "name", Label: "Nama Cabang", Type: "text", Tab: "Informasi", Required: true, List: true, Sortable: true, Full: true},
				{Name: "code", Label: "Kode", Type: "text", Tab: "Informasi", List: true},
				{Name: "phone", Label: "Telepon", Type: "text", Tab: "Informasi", List: true},
				{Name: "address", Label: "Alamat", Type: "textarea", Tab: "Informasi", Full: true},
				aktifField(),
			},
		},
		{
			Key: "users", Title: "Pengguna", Table: "users", BasePath: "/users", DefaultSort: "name", SearchCols: []string{"name", "email", "role"},
			Fields: []Field{
				{Name: "name", Label: "Nama", Type: "text", Tab: "Informasi", Required: true, List: true, Sortable: true},
				{Name: "email", Label: "Email", Type: "text", Tab: "Informasi", Required: true, List: true, Sortable: true},
				{Name: "role", Label: "Role", Type: "select", Tab: "Informasi", Required: true, List: true, Filter: true, Group: true, Sortable: true,
					Options: []Option{{Value: "admin", Label: "Admin"}, {Value: "manajer", Label: "Manajer"}, {Value: "kasir", Label: "Kasir"}, {Value: "gudang", Label: "Gudang"}}},
				{Name: "branch_id", Label: "Cabang", Type: "select", Tab: "Informasi", Options: branchOpts, List: true, Filter: true, Group: true},
				{Name: "password", Label: "Password", Type: "password", Tab: "Informasi", Help: "Kosongkan jika tidak ingin mengganti password."},
				aktifField(),
			},
		},
	}
}

func esc(s string) string { return html.EscapeString(s) }

// cell merender nilai sel tabel sesuai tipe field.
func cell(f Field, row map[string]string) template.HTML {
	val := row[f.Name]
	switch f.Type {
	case "badge":
		for _, o := range f.Options {
			if o.Value == val {
				tone := o.Tone
				if tone == "" {
					tone = "muted"
				}
				return template.HTML(`<span class="badge badge-` + esc(tone) + `">` + esc(o.Label) + `</span>`)
			}
		}
		return template.HTML(esc(val))
	case "select":
		if val == "" || val == "0" {
			return template.HTML(`<span class="muted">—</span>`)
		}
		for _, o := range f.Options {
			if o.Value == val {
				return template.HTML(esc(o.Label))
			}
		}
		return template.HTML(esc(val))
	case "checkbox":
		if val == "1" {
			return template.HTML(`<span class="badge badge-success">Ya</span>`)
		}
		return template.HTML(`<span class="badge badge-muted">Tidak</span>`)
	}
	if f.Money {
		return template.HTML(esc(Rp(parseInt(val))))
	}
	return template.HTML(esc(val))
}

// ---------- LIST ----------

func (a *App) handleList(res *Res) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.listResource(w, r, res)
	}
}

func (a *App) listResource(w http.ResponseWriter, r *http.Request, res *Res) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	sort := r.URL.Query().Get("sort")
	group := r.URL.Query().Get("g")
	per, _ := strconv.Atoi(r.URL.Query().Get("per"))
	if per != 10 && per != 25 && per != 50 && per != 100 {
		per = 10
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}

	// Kolom
	idField := Field{Name: "id", Label: "ID", Type: "text", List: true, Sortable: true}
	cols := []Field{idField}
	var filterFields, groupFields, sortFields []Field
	for _, f := range res.Fields {
		if f.List {
			cols = append(cols, f)
		}
		if f.Filter && len(f.Options) > 0 {
			filterFields = append(filterFields, f)
		}
		if f.Group && len(f.Options) > 0 {
			groupFields = append(groupFields, f)
		}
		if f.Sortable {
			sortFields = append(sortFields, f)
		}
	}

	// WHERE
	var where []string
	var args []any
	if q != "" && len(res.SearchCols) > 0 {
		var parts []string
		for _, c := range res.SearchCols {
			parts = append(parts, c+" LIKE ?")
			args = append(args, "%"+q+"%")
		}
		where = append(where, "("+strings.Join(parts, " OR ")+")")
	}
	hasFilter := q != ""
	for _, f := range filterFields {
		v := strings.TrimSpace(r.URL.Query().Get("f_" + f.Name))
		if v == "" {
			continue
		}
		hasFilter = true
		where = append(where, f.Name+" = ?")
		args = append(args, v)
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}

	// SORT
	sortCol := strings.TrimPrefix(res.DefaultSort, "-")
	valid := map[string]bool{"id": true}
	for _, f := range res.Fields {
		if f.Sortable || f.List {
			valid[f.Name] = true
		}
	}
	if sort != "" {
		s := strings.TrimPrefix(sort, "-")
		if valid[s] {
			sortCol = s
		}
	} else if !valid[sortCol] {
		sortCol = "id"
	}
	dir := "ASC"
	if strings.HasPrefix(res.DefaultSort, "-") && sort == "" {
		dir = "DESC"
	}
	if strings.HasPrefix(sort, "-") {
		dir = "DESC"
	} else if sort != "" {
		dir = "ASC"
	}
	order := sortCol + " " + dir
	if group != "" {
		gv := false
		for _, f := range groupFields {
			if f.Name == group {
				gv = true
			}
		}
		if gv {
			order = group + " ASC, " + order
		} else {
			group = ""
		}
	}

	var total int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM `+res.Table+whereSQL, args...).Scan(&total)
	pages := (total + per - 1) / per
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	offset := (page - 1) * per

	rows, err := queryMaps(a.DB, `SELECT * FROM `+res.Table+whereSQL+` ORDER BY `+order+` LIMIT ? OFFSET ?`, append(args, per, offset)...)
	if err != nil {
		rows = nil
	}

	// URL helpers
	base := res.BasePath
	mk := func(pageNo int) string {
		vals := url.Values{}
		if q != "" {
			vals.Set("q", q)
		}
		if sort != "" {
			vals.Set("sort", sort)
		}
		if group != "" {
			vals.Set("g", group)
		}
		if per != 10 {
			vals.Set("per", strconv.Itoa(per))
		}
		if pageNo > 1 {
			vals.Set("page", strconv.Itoa(pageNo))
		}
		for _, f := range filterFields {
			if v := r.URL.Query().Get("f_" + f.Name); v != "" {
				vals.Set("f_"+f.Name, v)
			}
		}
		enc := vals.Encode()
		if enc == "" {
			return base
		}
		return base + "?" + enc
	}
	curURL := mk(page)
	backURL := curURL

	type pageLink struct {
		N   int
		URL string
		Cur bool
	}
	var pageNums []pageLink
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
		pageNums = append(pageNums, pageLink{N: n, URL: mk(n), Cur: n == page})
	}
	prevURL, nextURL := "", ""
	if page > 1 {
		prevURL = mk(page - 1)
	}
	if page < pages {
		nextURL = mk(page + 1)
	}
	from, to := 0, 0
	if total > 0 {
		from = offset + 1
		to = offset + len(rows)
	}

	// current filter values
	var filtersOut []Field
	for _, f := range filterFields {
		ff := f
		ff.Current = r.URL.Query().Get("f_" + f.Name)
		filtersOut = append(filtersOut, ff)
	}

	data := map[string]any{
		"Res":          res,
		"Rows":         rows,
		"Total":        total,
		"Page":         page,
		"Pages":        pages,
		"Per":          per,
		"PerOptions":   []int{10, 25, 50, 100},
		"Q":            q,
		"Sort":         sort,
		"Group":        group,
		"From":         from,
		"To":           to,
		"Columns":      cols,
		"FilterFields": filtersOut,
		"GroupFields":  groupFields,
		"SortFields":   sortFields,
		"HasFilter":    hasFilter || sort != "" || group != "" || per != 10,
		"PrevURL":      prevURL,
		"NextURL":      nextURL,
		"PageNums":     pageNums,
		"BackURL":      backURL,
		"ReadOnly":     res.Key == "users" && currentUser(r) != nil && currentUser(r).Role != "admin",
	}
	a.render(w, r, "list", res.Title, res.Key, data)
}

// ---------- FORM ----------

func (a *App) applyFieldTabs(res *Res) []string {
	var tabs []string
	seen := map[string]bool{}
	for i := range res.Fields {
		if res.Fields[i].Tab == "" {
			res.Fields[i].Tab = "Informasi"
		}
		t := res.Fields[i].Tab
		if !seen[t] {
			seen[t] = true
			tabs = append(tabs, t)
		}
	}
	return tabs
}

func (a *App) defaultValues(res *Res) map[string]string {
	vals := map[string]string{}
	for _, f := range res.Fields {
		switch f.Name {
		case "active":
			vals[f.Name] = "1"
		case "unit":
			vals[f.Name] = "pcs"
		case "stock_min":
			vals[f.Name] = "5"
		case "tier":
			vals[f.Name] = "Silver"
		case "role":
			vals[f.Name] = "kasir"
		case "branch_id":
			vals[f.Name] = "1"
		case "purchase_price", "selling_price", "points":
			vals[f.Name] = "0"
		}
	}
	return vals
}

func (a *App) handleForm(res *Res) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tabs := a.applyFieldTabs(res)
		var rowID int64
		isNew := r.PathValue("id") == "" || r.PathValue("id") == "new"
		vals := a.defaultValues(res)
		recordTitle := "New " + res.Title
		if !isNew {
			id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			rowID = id
			rows, err := queryMaps(a.DB, `SELECT * FROM `+res.Table+` WHERE id=?`, id)
			if err != nil || len(rows) == 0 {
				http.NotFound(w, r)
				return
			}
			for _, f := range res.Fields {
				if f.Type == "password" {
					vals[f.Name] = ""
				} else {
					vals[f.Name] = rows[0][f.Name]
				}
			}
			if n := rows[0]["name"]; n != "" {
				recordTitle = n
			} else if n := rows[0]["invoice_number"]; n != "" {
				recordTitle = n
			} else {
				recordTitle = "#" + strconv.FormatInt(id, 10)
			}
		}
		if res.Key == "users" && currentUser(r).Role != "admin" {
			http.Error(w, "403 - Hanya admin yang bisa mengelola pengguna", http.StatusForbidden)
			return
		}
		data := map[string]any{
			"Res":         res,
			"Fields":      res.Fields,
			"Tabs":        tabs,
			"Values":      vals,
			"RowID":       rowID,
			"IsNew":       isNew,
			"RecordTitle": recordTitle,
		}
		a.render(w, r, "form", res.Title, res.Key, data)
	}
}

func (a *App) handleSave(res *Res) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		isNew := r.PathValue("id") == ""
		var rowID int64
		if !isNew {
			rowID, _ = strconv.ParseInt(r.PathValue("id"), 10, 64)
		}
		if res.Key == "users" && u.Role != "admin" {
			http.Error(w, "403 - Hanya admin yang bisa mengelola pengguna", http.StatusForbidden)
			return
		}
		vals := map[string]string{}
		for _, f := range res.Fields {
			if f.Type == "checkbox" {
				v := r.FormValue(f.Name)
				if v == "1" || v == "on" {
					vals[f.Name] = "1"
				} else {
					vals[f.Name] = "0"
				}
				continue
			}
			v := strings.TrimSpace(r.FormValue(f.Name))
			if f.Type == "number" {
				v = strconv.FormatInt(parseInt(v), 10)
			}
			if f.Required && v == "" {
				back := res.BasePath + "/new"
				if !isNew {
					back = fmt.Sprintf("%s/%d", res.BasePath, rowID)
				}
				a.redirect(w, r, back+"?err="+url.QueryEscape("Field "+f.Label+" wajib diisi."))
				return
			}
			vals[f.Name] = v
		}
		if res.Key == "users" {
			vals["email"] = strings.ToLower(vals["email"])
			pw := vals["password"]
			delete(vals, "password")
			if pw != "" {
				h, err := hashPassword(pw)
				if err != nil {
					a.redirect(w, r, "/users?err="+url.QueryEscape("Gagal membuat hash password."))
					return
				}
				vals["password_hash"] = h
			} else if isNew {
				a.redirect(w, r, "/users/new?err="+url.QueryEscape("Password wajib diisi untuk pengguna baru."))
				return
			}
		}
		var cols []string
		var args []any
		for _, f := range res.Fields {
			if v, ok := vals[f.Name]; ok {
				cols = append(cols, f.Name)
				args = append(args, v)
			}
		}
		var err error
		if isNew {
			ph := make([]string, len(cols))
			for i := range ph {
				ph[i] = "?"
			}
			_, err = a.DB.Exec(`INSERT INTO `+res.Table+` (`+strings.Join(cols, ",")+`) VALUES (`+strings.Join(ph, ",")+`)`, args...)
		} else {
			if res.Key == "products" {
				cols = append(cols, "updated_at")
				args = append(args, nowStr())
			}
			sets := make([]string, len(cols))
			for i, c := range cols {
				sets[i] = c + " = ?"
			}
			args = append(args, rowID)
			_, err = a.DB.Exec(`UPDATE `+res.Table+` SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...)
		}
		if err != nil {
			msg := err.Error()
			if strings.Contains(msg, "UNIQUE") {
				msg = "Data dengan nilai unik tersebut sudah ada (misalnya email atau SKU)."
			}
			back := res.BasePath + "/new"
			if !isNew {
				back = fmt.Sprintf("%s/%d", res.BasePath, rowID)
			}
			a.redirect(w, r, back+"?err="+url.QueryEscape(msg))
			return
		}
		a.log(u.ID, "save_"+res.Key, fmt.Sprintf("Simpan %s #%d", res.Title, rowID))
		if isNew {
			a.redirect(w, r, res.BasePath+"?msg="+url.QueryEscape(res.Title+" berhasil ditambahkan."))
		} else {
			a.redirect(w, r, fmt.Sprintf("%s/%d?msg=%s", res.BasePath, rowID, url.QueryEscape("Perubahan disimpan.")))
		}
	}
}

func (a *App) handleDelete(res *Res) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		if res.Key == "users" && u.Role != "admin" {
			http.Error(w, "403", http.StatusForbidden)
			return
		}
		id := pathID(r)
		if id <= 0 {
			http.NotFound(w, r)
			return
		}
		if res.Table == "users" && id == u.ID {
			a.redirect(w, r, "/users?err="+url.QueryEscape("Tidak bisa menghapus akun sendiri."))
			return
		}
		if res.Table == "branches" && id == 1 {
			a.redirect(w, r, "/branches?err="+url.QueryEscape("Cabang utama tidak bisa dihapus."))
			return
		}
		_, _ = a.DB.Exec(`DELETE FROM `+res.Table+` WHERE id=?`, id)
		a.log(u.ID, "delete_"+res.Key, fmt.Sprintf("Hapus %s #%d", res.Title, id))
		a.redirect(w, r, res.BasePath+"?msg="+url.QueryEscape(res.Title+" berhasil dihapus."))
	}
}

func (a *App) handleBulk(res *Res) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		back := r.FormValue("back")
		if !strings.HasPrefix(back, res.BasePath) {
			back = res.BasePath
		}
		if res.Key == "users" && u.Role != "admin" {
			http.Error(w, "403", http.StatusForbidden)
			return
		}
		action := r.FormValue("action")
		ids := r.Form["ids"]
		count := 0
		for _, sid := range ids {
			id, err := strconv.ParseInt(sid, 10, 64)
			if err != nil || id <= 0 {
				continue
			}
			if res.Table == "users" && id == u.ID {
				continue
			}
			if res.Table == "branches" && id == 1 {
				continue
			}
			switch action {
			case "delete":
				if _, err := a.DB.Exec(`DELETE FROM `+res.Table+` WHERE id=?`, id); err == nil {
					count++
				}
			case "activate":
				if _, err := a.DB.Exec(`UPDATE `+res.Table+` SET active=1 WHERE id=?`, id); err == nil {
					count++
				}
			case "deactivate":
				if res.Table != "users" || id != u.ID {
					if _, err := a.DB.Exec(`UPDATE `+res.Table+` SET active=0 WHERE id=?`, id); err == nil {
						count++
					}
				}
			}
		}
		a.log(u.ID, "bulk_"+res.Key, fmt.Sprintf("%s %d data", action, count))
		sep := "?"
		if strings.Contains(back, "?") {
			sep = "&"
		}
		a.redirect(w, r, back+sep+"msg="+url.QueryEscape(fmt.Sprintf("%d data diproses.", count)))
	}
}

func nowStr() string {
	return timeNow().Format("2006-01-02 15:04:05")
}

var _ = sql.ErrNoRows
