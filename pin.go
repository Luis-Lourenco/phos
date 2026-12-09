// pin.go: the privacy PIN. A user can set a PIN in their profile; while signed in, Phos
// then locks after a while away (or as soon as the app is left) and shows a PIN screen.
//
// The lock is enforced by the server, not only drawn by the web app: an "unlock" cookie
// (signed, short-lived, renewed while in use) must go with every API request, otherwise the
// API answers 423 Locked — photos, thumbnails and streams included. Signing in with the
// password unlocks too, so a forgotten PIN only costs a sign-out.

package main

import (
	"crypto/hmac"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const unlockCookie = "phos_unlock"

// Choices for "Lock after"; 0 = as soon as you leave the app.
var lockChoices = map[int]bool{0: true, 1: true, 5: true, 15: true, 60: true}

type pinInfo struct {
	hash    string
	minutes int
	length  int
}

type pinStore struct {
	mu    sync.Mutex
	cache map[string]*pinInfo // lower-case user name → PIN settings (nil hash = no PIN)
	fails map[string]*pinFails
}

type pinFails struct {
	n     int
	until time.Time
}

func (a *App) pinFor(name string) *pinInfo {
	key := strings.ToLower(name)
	a.pins.mu.Lock()
	if a.pins.cache == nil {
		a.pins.cache = map[string]*pinInfo{}
		a.pins.fails = map[string]*pinFails{}
	}
	if p, ok := a.pins.cache[key]; ok {
		a.pins.mu.Unlock()
		return p
	}
	a.pins.mu.Unlock()
	p := &pinInfo{minutes: 5}
	a.db.QueryRow(`SELECT pin_hash, lock_minutes, pin_len FROM user_prefs WHERE user_key=$1`, key).Scan(&p.hash, &p.minutes, &p.length)
	a.pins.mu.Lock()
	a.pins.cache[key] = p
	a.pins.mu.Unlock()
	return p
}

func (a *App) forgetPin(name string) {
	a.pins.mu.Lock()
	delete(a.pins.cache, strings.ToLower(name))
	a.pins.mu.Unlock()
}

// unlockTTL: how long an unlock lasts without any request. "As soon as you leave" is done by
// the web app; the server still locks after 2 minutes without requests.
func unlockTTL(p *pinInfo) time.Duration {
	if p.minutes <= 0 {
		return 2 * time.Minute
	}
	return time.Duration(p.minutes) * time.Minute
}

func (a *App) unlockToken(u *User, p *pinInfo) string {
	payload := strings.ToLower(u.Name) + "|" + strconv.FormatInt(time.Now().Add(unlockTTL(p)).Unix(), 10) + "|" + p.hash[len(p.hash)-8:]
	enc := base64.RawURLEncoding.EncodeToString([]byte(payload))
	return enc + "." + a.sign("unlock:"+enc)
}

func (a *App) unlocked(r *http.Request, u *User, p *pinInfo) bool {
	c, err := r.Cookie(unlockCookie)
	if err != nil {
		return false
	}
	parts := strings.SplitN(c.Value, ".", 2)
	if len(parts) != 2 || !hmac.Equal([]byte(a.sign("unlock:"+parts[0])), []byte(parts[1])) {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return false
	}
	f := strings.SplitN(string(raw), "|", 3)
	if len(f) != 3 || f[0] != strings.ToLower(u.Name) || f[2] != p.hash[len(p.hash)-8:] {
		return false // another user, or the PIN changed
	}
	exp, _ := strconv.ParseInt(f[1], 10, 64)
	return time.Now().Unix() <= exp
}

func (a *App) setUnlock(w http.ResponseWriter, u *User, p *pinInfo) {
	http.SetCookie(w, &http.Cookie{Name: unlockCookie, Value: a.unlockToken(u, p), Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: a.cfg.CookieSecure, MaxAge: int(unlockTTL(p).Seconds())})
}

func clearUnlock(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: unlockCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
}

// pinOpen lists what a locked session may still use.
func pinOpen(path string) bool {
	switch path {
	case "/api/v1/me", "/api/v1/me/unlock", "/api/v1/me/lock", "/api/v1/logout", "/api/v1/login":
		return true
	}
	return !strings.HasPrefix(path, "/api/")
}

// pinGate answers 423 for a locked session, and renews the unlock while it is in use.
func (a *App) pinGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		if u == nil {
			next.ServeHTTP(w, r)
			return
		}
		p := a.pinFor(u.Name)
		if p.hash == "" {
			next.ServeHTTP(w, r)
			return
		}
		if a.unlocked(r, u, p) {
			// Renew on real use (not on the app's own background polling).
			if r.URL.Path != "/api/v1/scan/status" && r.URL.Path != "/api/v1/me" {
				a.setUnlock(w, u, p)
			}
			next.ServeHTTP(w, r)
			return
		}
		if pinOpen(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		jsonErr(w, http.StatusLocked, "locked")
	})
}

// POST /api/v1/me/unlock {pin}
func (a *App) handleUnlock(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var body struct {
		PIN string `json:"pin"`
	}
	if err := readJSON(r, &body); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	p := a.pinFor(u.Name)
	if p.hash == "" {
		writeJSON(w, 200, a.meJSON(u))
		return
	}
	key := strings.ToLower(u.Name)
	a.pins.mu.Lock()
	f := a.pins.fails[key]
	if f == nil {
		f = &pinFails{}
		a.pins.fails[key] = f
	}
	wait := time.Until(f.until)
	a.pins.mu.Unlock()
	if wait > 0 {
		jsonErr(w, 429, "too many tries; wait "+strconv.Itoa(int(wait.Seconds())+1)+" s")
		return
	}
	if !verifyPassword(p.hash, body.PIN) {
		time.Sleep(400 * time.Millisecond)
		a.pins.mu.Lock()
		f.n++
		n := f.n
		if n >= 10 { // too many: sign out, the password is needed now
			f.n = 0
			a.pins.mu.Unlock()
			http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
			clearUnlock(w)
			jsonErr(w, 401, "too many wrong PINs; sign in with your password")
			return
		}
		if n >= 5 {
			f.until = time.Now().Add(30 * time.Second)
		}
		a.pins.mu.Unlock()
		jsonErr(w, 403, "wrong PIN")
		return
	}
	a.pins.mu.Lock()
	delete(a.pins.fails, key)
	a.pins.mu.Unlock()
	a.setUnlock(w, u, p)
	m := a.meJSON(u)
	m["locked"] = false
	writeJSON(w, 200, m)
}

// POST /api/v1/me/lock: the app was left (lock as soon as you leave).
func (a *App) handleLock(w http.ResponseWriter, r *http.Request) {
	clearUnlock(w)
	w.WriteHeader(204)
}

// PUT /api/v1/me/pin {password, pin, lock_minutes, remove}: set, change or remove the PIN.
// The password is always needed, so someone holding an unlocked phone can't change it.
func (a *App) handleSetPin(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var body struct {
		Password    string `json:"password"`
		PIN         string `json:"pin"`
		LockMinutes *int   `json:"lock_minutes"`
		Remove      bool   `json:"remove"`
	}
	if err := readJSON(r, &body); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	p := a.pinFor(u.Name)
	onlyTiming := body.PIN == "" && !body.Remove && p.hash != ""
	if !onlyTiming && a.checkPassword(u.Name, body.Password) == nil {
		time.Sleep(500 * time.Millisecond)
		jsonErr(w, 403, "wrong password")
		return
	}
	minutes := p.minutes
	if body.LockMinutes != nil {
		if !lockChoices[*body.LockMinutes] {
			jsonErr(w, 400, "bad lock time")
			return
		}
		minutes = *body.LockMinutes
	}
	hash, length := p.hash, p.length
	switch {
	case body.Remove:
		hash, length = "", 0
	case body.PIN != "":
		if len(body.PIN) < 4 || len(body.PIN) > 8 || strings.Trim(body.PIN, "0123456789") != "" {
			jsonErr(w, 400, "the PIN must be 4 to 8 digits")
			return
		}
		h, err := hashPassword(body.PIN)
		if err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
		hash, length = h, len(body.PIN)
	}
	if _, err := a.db.Exec(`INSERT INTO user_prefs (user_key, pin_hash, pin_len, lock_minutes) VALUES (lower($1), $2, $3, $4)
		ON CONFLICT (user_key) DO UPDATE SET pin_hash=EXCLUDED.pin_hash, pin_len=EXCLUDED.pin_len, lock_minutes=EXCLUDED.lock_minutes, updated_at=now()`,
		u.Name, hash, length, minutes); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	a.forgetPin(u.Name)
	if np := a.pinFor(u.Name); np.hash != "" {
		a.setUnlock(w, u, np) // this device stays open after setting it
	} else {
		clearUnlock(w)
	}
	writeJSON(w, 200, a.meJSON(u))
}
