// auth.go: signed session cookie, request user, and the authed/admin/API-key guards.

package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const cookieName = "phos_session"
const sessionTTL = 30 * 24 * time.Hour

type ctxKey int

const userKey ctxKey = 1

func (a *App) sign(s string) string {
	m := hmac.New(sha256.New, a.cfg.SessionSecret)
	m.Write([]byte(s))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (a *App) makeToken(u *User) string {
	payload := u.Name + "|" + strconv.FormatInt(time.Now().Add(sessionTTL).Unix(), 10) + "|" + sessionVersion(u)
	enc := base64.RawURLEncoding.EncodeToString([]byte(payload))
	return enc + "." + a.sign(enc)
}

func (a *App) parseToken(tok string) *User {
	parts := strings.SplitN(tok, ".", 2)
	if len(parts) != 2 || !hmac.Equal([]byte(a.sign(parts[0])), []byte(parts[1])) {
		return nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil
	}
	f := strings.SplitN(string(raw), "|", 3)
	if len(f) != 3 {
		return nil
	}
	exp, _ := strconv.ParseInt(f[1], 10, 64)
	if time.Now().Unix() > exp {
		return nil
	}
	u := a.users.Get(f[0])
	if u == nil || f[2] != sessionVersion(u) {
		return nil // user removed/disabled or password changed
	}
	return u
}

func (a *App) checkPassword(name, pass string) *User { return a.users.Check(name, pass) }

func (a *App) apiKeyOK(r *http.Request) bool {
	if a.cfg.APIKey == "" {
		return false
	}
	k := r.Header.Get("X-Api-Key")
	if k == "" {
		k = r.URL.Query().Get("api_key")
	}
	return k != "" && subtle.ConstantTimeCompare([]byte(k), []byte(a.cfg.APIKey)) == 1
}

func currentUser(r *http.Request) *User {
	u, _ := r.Context().Value(userKey).(*User)
	return u
}

// withUser attaches the session user (if any) to the request context.
func (a *App) withUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(cookieName); err == nil {
			if u := a.parseToken(c.Value); u != nil {
				a.users.touch(u)
				r = r.WithContext(context.WithValue(r.Context(), userKey, u))
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) authed(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if currentUser(r) == nil {
			jsonErr(w, http.StatusUnauthorized, "login required")
			return
		}
		h(w, r)
	}
}

func (a *App) admin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		if u == nil {
			jsonErr(w, http.StatusUnauthorized, "login required")
			return
		}
		if !u.Admin {
			jsonErr(w, http.StatusForbidden, "admin only")
			return
		}
		h(w, r)
	}
}

// adminOrKey allows an admin session or the API key (Home Assistant).
func (a *App) adminOrKey(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.apiKeyOK(r) {
			h(w, r)
			return
		}
		a.admin(h)(w, r)
	}
}

func (a *App) userOrKey(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.apiKeyOK(r) || currentUser(r) != nil {
			h(w, r)
			return
		}
		jsonErr(w, http.StatusUnauthorized, "login or X-Api-Key required")
	}
}
