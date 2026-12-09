// users.go: user store (.env admins + database users), password hashing and the Users admin API.

package main

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lib/pq"
)

// Users come from two places:
//   - .env USERS: administrators. Their password can be changed in the app; the
//     change lives until the container is recreated (docker compose up --build) or
//     the .env password is edited, then the .env password applies again.
//   - the users table: managed on Admin → Users

const pbkdf2Iter = 210_000

func hashPassword(pw string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, pw, salt, pbkdf2Iter, 32)
	if err != nil {
		return "", err
	}
	enc := base64.RawStdEncoding
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", pbkdf2Iter, enc.EncodeToString(salt), enc.EncodeToString(key)), nil
}

func verifyPassword(stored, pw string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 1000 {
		return false
	}
	enc := base64.RawStdEncoding
	salt, err1 := enc.DecodeString(parts[2])
	want, err2 := enc.DecodeString(parts[3])
	if err1 != nil || err2 != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, pw, salt, iter, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

type UserStore struct {
	db  *sql.DB
	mu  sync.RWMutex
	env map[string]*User
	dbu map[string]*User

	seenMu sync.Mutex
	seen   map[string]time.Time
}

func newUserStore(db *sql.DB, env map[string]*User) *UserStore {
	for _, u := range env {
		u.Source = "env"
	}
	return &UserStore{db: db, env: env, dbu: map[string]*User{}, seen: map[string]time.Time{}}
}

func (s *UserStore) Load(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT name, pass_hash, role, all_libs, libs, disabled, created_at, last_seen FROM users`)
	if err != nil {
		return err
	}
	defer rows.Close()
	m := map[string]*User{}
	for rows.Next() {
		u := &User{Source: "db", Libs: map[string]bool{}}
		var role string
		var libs []string
		var last sql.NullTime
		if err := rows.Scan(&u.Name, &u.Hash, &role, &u.All, pq.Array(&libs), &u.Disabled, &u.Created, &last); err != nil {
			return err
		}
		u.Admin = role == "admin"
		for _, l := range libs {
			u.Libs[l] = true
		}
		if last.Valid {
			u.LastSeen = last.Time
		}
		m[strings.ToLower(u.Name)] = u
	}
	s.mu.Lock()
	s.dbu = m
	s.mu.Unlock()
	return nil
}

// Get returns an active user by name (.env admins win over database users).
func (s *UserStore) Get(name string) *User {
	k := strings.ToLower(strings.TrimSpace(name))
	s.mu.RLock()
	defer s.mu.RUnlock()
	if u := s.env[k]; u != nil {
		return u
	}
	if u := s.dbu[k]; u != nil && !u.Disabled {
		return u
	}
	return nil
}

func (s *UserStore) All() []*User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []*User{}
	for _, u := range s.env {
		out = append(out, u)
	}
	for k, u := range s.dbu {
		if _, dup := s.env[k]; !dup {
			out = append(out, u)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// Check verifies a password; returns the user or nil.
func (s *UserStore) Check(name, pass string) *User {
	u := s.Get(name)
	if u == nil {
		verifyPassword("pbkdf2-sha256$210000$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", pass)
		return nil
	}
	s.mu.RLock()
	hash := u.Hash
	s.mu.RUnlock()
	if u.Source == "env" && hash == "" {
		if subtle.ConstantTimeCompare([]byte(pass), []byte(u.Pass)) == 1 {
			return u
		}
		return nil
	}
	if verifyPassword(hash, pass) {
		return u
	}
	return nil
}

// containerID identifies this container: Docker sets the hostname to the container ID,
// which stays the same on restart and changes when the container is recreated.
func containerID() string {
	if v := env("PHOS_INSTANCE", env("ATRIUM_INSTANCE", "")); v != "" {
		return v
	}
	h, _ := os.Hostname()
	return h
}

func envFingerprint(u *User) string {
	h := sha256.Sum256([]byte("atrium-env|" + u.Pass))
	return base64.RawURLEncoding.EncodeToString(h[:9])
}

// LoadEnvPasswords applies in-app password changes of .env admins, unless the
// container was recreated or the .env password changed since.
func (s *UserStore) LoadEnvPasswords(ctx context.Context) {
	id := containerID()
	for k, u := range s.env {
		var v string
		s.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key=$1`, "envpw:"+k).Scan(&v)
		if v == "" {
			continue
		}
		f := strings.SplitN(v, "|", 3)
		if len(f) == 3 && f[0] == id && f[1] == envFingerprint(u) {
			s.mu.Lock()
			u.Hash = f[2]
			s.mu.Unlock()
			continue
		}
		s.db.ExecContext(ctx, `DELETE FROM meta WHERE key=$1`, "envpw:"+k)
		log.Printf("user %s: password from .env restored (new container or .env changed)", u.Name)
	}
}

func (s *UserStore) setEnvPassword(u *User, pw string) error {
	hash, err := hashPassword(pw)
	if err != nil {
		return err
	}
	v := containerID() + "|" + envFingerprint(u) + "|" + hash
	if _, err := s.db.Exec(`INSERT INTO meta (key, value) VALUES ($1,$2) ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value`,
		"envpw:"+strings.ToLower(u.Name), v); err != nil {
		return err
	}
	s.mu.Lock()
	u.Hash = hash
	s.mu.Unlock()
	return nil
}

func (s *UserStore) setPassword(u *User, pw string) error {
	if len(pw) < 8 {
		return fmt.Errorf("password must have at least 8 characters")
	}
	if u.Source == "env" {
		return s.setEnvPassword(u, pw)
	}
	hash, err := hashPassword(pw)
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(`UPDATE users SET pass_hash=$2 WHERE lower(name)=lower($1)`, u.Name, hash); err != nil {
		return err
	}
	return s.Load(context.Background())
}

// sessionVersion changes when the password changes, which signs the user out everywhere.
func sessionVersion(u *User) string {
	src := u.Pass
	if u.Hash != "" {
		src = u.Hash // database users, or a .env admin who changed the password in the app
	}
	h := sha256.Sum256([]byte(src))
	return base64.RawURLEncoding.EncodeToString(h[:6])
}

// touch records "last seen" (at most once a minute per user).
func (s *UserStore) touch(u *User) {
	if u == nil || u.Source != "db" {
		return
	}
	s.seenMu.Lock()
	last := s.seen[u.Name]
	now := time.Now()
	if now.Sub(last) < time.Minute {
		s.seenMu.Unlock()
		return
	}
	s.seen[u.Name] = now
	s.seenMu.Unlock()
	u.LastSeen = now
	go s.db.Exec(`UPDATE users SET last_seen = now() WHERE lower(name) = lower($1)`, u.Name)
}

// ---------- admin API ----------

var userNameRe = regexp.MustCompile(`^[A-Za-z0-9._-]{2,32}$`)

func (a *App) userJSON(u *User) map[string]any {
	libs := []string{}
	for l := range u.Libs {
		libs = append(libs, l)
	}
	sort.Strings(libs)
	m := map[string]any{"name": u.Name, "admin": u.Admin, "all_libs": u.All, "libs": libs, "source": u.Source, "disabled": u.Disabled}
	if !u.LastSeen.IsZero() {
		m["last_seen"] = u.LastSeen
	}
	if !u.Created.IsZero() {
		m["created_at"] = u.Created
	}
	if u.Source == "env" {
		a.users.mu.RLock()
		m["pw_changed"] = u.Hash != ""
		a.users.mu.RUnlock()
	}
	return m
}

func (a *App) handleUsers(w http.ResponseWriter, r *http.Request) {
	out := []map[string]any{}
	for _, u := range a.users.All() {
		out = append(out, a.userJSON(u))
	}
	libs := []map[string]any{}
	for _, l := range a.libs.All() {
		libs = append(libs, map[string]any{"slug": l.Slug, "name": l.Name, "enabled": l.Enabled})
	}
	writeJSON(w, 200, map[string]any{"users": out, "libraries": libs})
}

type userInput struct {
	Name     string   `json:"name"`
	Password string   `json:"password"`
	Admin    bool     `json:"admin"`
	AllLibs  bool     `json:"all_libs"`
	Libs     []string `json:"libs"`
	Disabled bool     `json:"disabled"`
}

func (a *App) cleanLibs(in []string) []string {
	out := []string{}
	for _, s := range in {
		if a.libs.BySlug(strings.TrimSpace(s)) != nil {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

func (a *App) handleUserCreate(w http.ResponseWriter, r *http.Request) {
	var in userInput
	if err := readJSON(r, &in); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if !userNameRe.MatchString(in.Name) {
		jsonErr(w, 400, "user name: 2–32 letters, numbers, dot, dash or underscore")
		return
	}
	if a.users.Get(in.Name) != nil || a.userExists(in.Name) {
		jsonErr(w, 409, "that user name is already taken")
		return
	}
	if len(in.Password) < 8 {
		jsonErr(w, 400, "password must have at least 8 characters")
		return
	}
	hash, err := hashPassword(in.Password)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	role := "user"
	if in.Admin {
		role = "admin"
	}
	if _, err := a.db.Exec(`INSERT INTO users (name, pass_hash, role, all_libs, libs) VALUES ($1,$2,$3,$4,$5)`,
		in.Name, hash, role, in.AllLibs, pq.Array(a.cleanLibs(in.Libs))); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	a.users.Load(r.Context())
	writeJSON(w, 200, a.userJSON(a.users.Get(in.Name)))
}

func (a *App) userExists(name string) bool {
	var n int
	a.db.QueryRow(`SELECT count(*) FROM users WHERE lower(name)=lower($1)`, name).Scan(&n)
	return n > 0
}

func (a *App) handleUserUpdate(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var in userInput
	if err := readJSON(r, &in); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	if eu := a.users.env[strings.ToLower(name)]; eu != nil {
		// .env admins: only the password can be changed here (until the container is recreated).
		if in.Password == "" {
			jsonErr(w, 400, ".env administrators: only the password can be changed here")
			return
		}
		if err := a.users.setPassword(eu, in.Password); err != nil {
			jsonErr(w, 400, err.Error())
			return
		}
		a.reissueIfSelf(w, r, eu)
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	if !a.userExists(name) {
		jsonErr(w, 404, "user not found")
		return
	}
	role := "user"
	if in.Admin {
		role = "admin"
	}
	if _, err := a.db.Exec(`UPDATE users SET role=$2, all_libs=$3, libs=$4, disabled=$5 WHERE lower(name)=lower($1)`,
		name, role, in.AllLibs, pq.Array(a.cleanLibs(in.Libs)), in.Disabled); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	a.users.Load(r.Context())
	if in.Password != "" {
		u := a.users.Get(name)
		if u == nil { // disabled: set the hash directly
			if len(in.Password) < 8 {
				jsonErr(w, 400, "password must have at least 8 characters")
				return
			}
			hash, _ := hashPassword(in.Password)
			a.db.Exec(`UPDATE users SET pass_hash=$2 WHERE lower(name)=lower($1)`, name, hash)
			a.users.Load(r.Context())
		} else if err := a.users.setPassword(u, in.Password); err != nil {
			jsonErr(w, 400, err.Error())
			return
		}
		a.reissueIfSelf(w, r, a.users.Get(name))
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleUserDelete(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if a.users.env[strings.ToLower(name)] != nil {
		jsonErr(w, 400, ".env administrators can only be removed in .env")
		return
	}
	if strings.EqualFold(name, currentUser(r).Name) {
		jsonErr(w, 400, "you can't delete yourself")
		return
	}
	res, err := a.db.Exec(`DELETE FROM users WHERE lower(name)=lower($1)`, name)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		jsonErr(w, 404, "user not found")
		return
	}
	a.db.Exec(`DELETE FROM favorites WHERE lower(user_name)=lower($1)`, name)
	a.db.Exec(`DELETE FROM user_prefs WHERE user_key=lower($1)`, name)
	a.users.Load(r.Context())
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// POST /api/v1/me/password {current, new}: change your own password.
// For .env admins the change lasts until the container is recreated.
func (a *App) handleMyPassword(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var body struct{ Current, New string }
	if err := readJSON(r, &body); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	if a.users.Check(u.Name, body.Current) == nil {
		time.Sleep(500 * time.Millisecond)
		jsonErr(w, 403, "current password is wrong")
		return
	}
	if err := a.users.setPassword(u, body.New); err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	a.reissueIfSelf(w, r, a.users.Get(u.Name))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// reissueIfSelf keeps this device signed in after changing your own password.
func (a *App) reissueIfSelf(w http.ResponseWriter, r *http.Request, u *User) {
	if u == nil || !strings.EqualFold(u.Name, currentUser(r).Name) {
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: a.makeToken(u), Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: a.cfg.CookieSecure, MaxAge: int(sessionTTL.Seconds())})
}
