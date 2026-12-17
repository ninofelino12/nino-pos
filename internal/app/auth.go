package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const sessionCookie = "fp_session"

// User adalah pengguna yang sedang login.
type User struct {
	ID       int64
	Name     string
	Email    string
	Role     string
	BranchID int64
}

type ctxKey string

const userKey ctxKey = "user"

func currentUser(r *http.Request) *User {
	u, _ := r.Context().Value(userKey).(*User)
	return u
}

// canAccess mengatur akses berdasarkan role dan path.
func canAccess(role, path string) bool {
	if path == "/logout" || strings.HasPrefix(path, "/static/") {
		return true
	}
	switch role {
	case "admin":
		return true
	case "manajer":
		return !(path == "/users" || strings.HasPrefix(path, "/users/"))
	case "kasir":
		return path == "/" || hasPrefixAny(path, "/pos", "/sales", "/refunds", "/shifts")
	case "gudang":
		return path == "/" || hasPrefixAny(path, "/products", "/categories", "/stock", "/suppliers", "/purchases", "/reports")
	}
	return false
}

func hasPrefixAny(path string, prefixes ...string) bool {
	for _, p := range prefixes {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}

func (a *App) sign(data string) string {
	m := hmac.New(sha256.New, a.Secret)
	m.Write([]byte(data))
	return b64(m.Sum(nil))
}

func (a *App) makeSession(uid int64) string {
	exp := time.Now().Add(7 * 24 * time.Hour).Unix()
	payload := strconv.FormatInt(uid, 10) + "|" + strconv.FormatInt(exp, 10)
	return b64([]byte(payload)) + "." + a.sign(payload)
}

func (a *App) parseSession(value string) (int64, bool) {
	parts := strings.SplitN(value, ".", 2)
	if len(parts) != 2 {
		return 0, false
	}
	raw, err := b64decode(parts[0])
	if err != nil {
		return 0, false
	}
	payload := string(raw)
	if !hmac.Equal([]byte(parts[1]), []byte(a.sign(payload))) {
		return 0, false
	}
	pp := strings.Split(payload, "|")
	if len(pp) != 2 {
		return 0, false
	}
	uid, _ := strconv.ParseInt(pp[0], 10, 64)
	exp, _ := strconv.ParseInt(pp[1], 10, 64)
	if uid == 0 || time.Now().Unix() > exp {
		return 0, false
	}
	return uid, true
}

func b64decode(s string) ([]byte, error) {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	var out []byte
	var buf uint32
	var bits uint
	for _, ch := range s {
		idx := strings.IndexRune(alphabet, ch)
		if idx < 0 {
			return nil, strconv.ErrSyntax
		}
		buf = (buf << 6) | uint32(idx)
		bits += 6
		if bits >= 8 {
			bits -= 8
			out = append(out, byte(buf>>bits))
		}
	}
	return out, nil
}

func (a *App) loadUser(id int64) *User {
	u := &User{}
	var active int
	err := a.DB.QueryRow(`SELECT id,name,email,role,COALESCE(branch_id,1),active FROM users WHERE id=?`, id).
		Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.BranchID, &active)
	if err != nil || active == 0 {
		return nil
	}
	return u
}

func (a *App) auth(fn http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err != nil {
			a.redirect(w, r, "/login")
			return
		}
		uid, ok := a.parseSession(c.Value)
		if !ok {
			a.redirect(w, r, "/login")
			return
		}
		u := a.loadUser(uid)
		if u == nil {
			a.redirect(w, r, "/login")
			return
		}
		if !canAccess(u.Role, r.URL.Path) {
			http.Error(w, "403 - Akses ditolak untuk role "+u.Role, http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if err := r.ParseForm(); err != nil || !a.verifyCSRF(r) {
				http.Error(w, "400 - CSRF token tidak valid", http.StatusBadRequest)
				return
			}
		}
		ctx := context.WithValue(r.Context(), userKey, u)
		fn(w, r.WithContext(ctx))
	})
}

func (a *App) handleLoginPage(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if uid, ok := a.parseSession(c.Value); ok && a.loadUser(uid) != nil {
			a.redirect(w, r, "/")
			return
		}
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	data := map[string]any{
		"CSRF":   a.csrfFor(""),
		"Email":   "",
		"Error":   "",
		"Flash":   r.URL.Query().Get("msg"),
		"BaseURL": scheme + "://" + r.Host,
	}
	a.renderBare(w, r, "login", data)
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	csrf := r.FormValue("csrf")
	if csrf == "" || !hmac.Equal([]byte(csrf), []byte(a.csrfFor(""))) {
		http.Error(w, "400 - CSRF token tidak valid", http.StatusBadRequest)
		return
	}
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	pw := r.FormValue("password")
	var id int64
	var hash, role string
	var active int
	err := a.DB.QueryRow(`SELECT id,password_hash,role,active FROM users WHERE lower(email)=?`, email).Scan(&id, &hash, &role, &active)
	if err != nil || active == 0 || bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) != nil {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		data := map[string]any{
			"CSRF":    a.csrfFor(""),
			"Email":    email,
			"Error":    "Email atau password salah.",
			"BaseURL":  scheme + "://" + r.Host,
		}
		w.WriteHeader(http.StatusUnauthorized)
		a.renderBare(w, r, "login", data)
		return
	}
	cookie := &http.Cookie{
		Name:     sessionCookie,
		Value:    a.makeSession(id),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil,
		MaxAge:   7 * 24 * 3600,
	}
	http.SetCookie(w, cookie)
	a.log(id, "login", "Login berhasil")
	a.redirect(w, r, "/")
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	a.redirect(w, r, "/login")
}

func isNoRows(err error) bool { return err == sql.ErrNoRows }
