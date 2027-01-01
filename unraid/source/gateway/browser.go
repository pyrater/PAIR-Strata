// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"
)

const browserPath = "/pair-ui/"
const rememberAge = 30 * 24 * time.Hour

type browserAuthKey struct{}
type browserLogin struct {
	Salt, Hash []byte
	Sessions   map[string]int64
}

var loginMu sync.Mutex
var attempts = map[string][]time.Time{}

func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func sessionID(r *http.Request, key, value string) string {
	if value == "" {
		return ""
	}
	return digest(fmt.Sprintf("%t\x00%s\x00%s\x00%s", r.TLS != nil, r.Host, key, value))
}
func loadBrowser() (browserLogin, error) {
	d := browserLogin{}
	raw, err := os.ReadFile(stateFile("browser-login"))
	if err == nil {
		err = json.Unmarshal(raw, &d)
	} else if os.IsNotExist(err) {
		err = nil
	}
	if d.Sessions == nil {
		d.Sessions = make(map[string]int64)
	}
	return d, err
}
func (d browserLogin) save() error {
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return saveJSON("browser-login", raw)
}
func passwordHash(secret string, salt []byte) []byte {
	out, err := pbkdf2.Key(sha256.New, secret, salt, 600000, 32)
	if err != nil {
		return nil
	}
	return out
}
func sameSecret(x, y string) bool {
	a, b := sha256.Sum256([]byte(x)), sha256.Sum256([]byte(y))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

// Bound password attempts without locking out the recovery key.
func tryPassword(w http.ResponseWriter, r *http.Request, d browserLogin, secret, key string) bool {
	if sameSecret(strings.TrimSpace(secret), key) {
		return true
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	now := time.Now()
	for addr, times := range attempts {
		for len(times) > 0 && now.Sub(times[0]) >= time.Minute {
			times = times[1:]
		}
		if len(times) == 0 {
			delete(attempts, addr)
		} else {
			attempts[addr] = times
		}
	}
	if len(attempts[ip]) >= 6 || len(attempts) >= 1024 {
		w.Header().Set("Retry-After", "60")
		apiError(w, 429, "Too many attempts. Try again in a minute.")
		return false
	}
	if secret != "" && len(d.Hash) == 32 && len(d.Salt) == 16 && subtle.ConstantTimeCompare(passwordHash(secret, d.Salt), d.Hash) == 1 {
		delete(attempts, ip)
		return true
	}
	attempts[ip] = append(attempts[ip], now)
	apiError(w, 401, "Incorrect password or admin key.")
	return false
}

// Browser cookies are accepted only under /pair-ui/ with a custom header.
// The ordinary API and the existing admin bearer routes are unchanged.
func browserSession(w http.ResponseWriter, r *http.Request, nets []netip.Prefix, gatewayKey string) *http.Request {
	w.Header().Set("Cache-Control", "no-store")
	if !permitted(r.RemoteAddr, nets) || r.Header.Get("X-Pair-WebUI") != "1" || r.URL.RawPath != "" || r.URL.IsAbs() {
		apiError(w, 403, "Browser connection required")
		return nil
	}
	route := strings.TrimPrefix(r.URL.Path, browserPath)
	switch route {
	case "login", "logout", "password":
		if !managementOrigin(w, r, nets) {
			return nil
		}
	case "overview", "performance", "manage", "v1/models", "v1/chat/completions":
	default:
		if !strings.HasPrefix(route, "explorer/api/") {
			apiError(w, 404, "Unknown dashboard route")
			return nil
		}
	}
	var q struct {
		Password, NewPassword string
		Remember              bool
	}
	if route == "login" || route == "password" {
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&q) != nil {
			apiError(w, 400, "Invalid sign-in request")
			return nil
		}
	}
	loginMu.Lock()
	defer loginMu.Unlock()
	raw, err := os.ReadFile(adminPath())
	key := strings.TrimSpace(string(raw))
	if err != nil || len(key) < 32 || key == gatewayKey {
		apiError(w, 401, "Use pairctl admin-key to initialize the WebUI.")
		return nil
	}
	d, err := loadBrowser()
	if err != nil {
		apiError(w, 503, "Cannot read browser sign-in data.")
		return nil
	}
	cookie := &http.Cookie{Name: "pair_browser", Path: browserPath, HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode}
	id := ""
	if c, e := r.Cookie(cookie.Name); e == nil {
		id = sessionID(r, key, c.Value)
	}
	now := time.Now()
	for k, expires := range d.Sessions {
		if expires <= now.Unix() {
			delete(d.Sessions, k)
		}
	}
	if route == "logout" {
		delete(d.Sessions, id)
		cookie.MaxAge = -1
		http.SetCookie(w, cookie)
		if d.save() != nil {
			apiError(w, 503, "Failed to revoke the session.")
			return nil
		}
		jsonResponse(w, 200, true)
		return nil
	}
	if route != "login" && d.Sessions[id] <= now.Unix() {
		apiError(w, 401, "Sign in to the WebUI.")
		return nil
	}
	if route != "login" && route != "password" {
		r = r.WithContext(context.WithValue(r.Context(), browserAuthKey{}, true))
		r.URL.Path = "/" + route
		r.RequestURI = r.URL.RequestURI()
		r.Header.Del("Cookie")
		return r
	}
	if !tryPassword(w, r, d, q.Password, key) {
		return nil
	}
	if route == "password" {
		if q.NewPassword == "" {
			apiError(w, 400, "Enter a nonempty password.")
			return nil
		}
		d.Salt = make([]byte, 16)
		rand.Read(d.Salt)
		d.Hash = passwordHash(q.NewPassword, d.Salt)
		if len(d.Hash) != 32 {
			apiError(w, 500, "Password could not be saved.")
			return nil
		}
		// Rotate this browser session and revoke every other session.
		d.Sessions = make(map[string]int64)
	}
	delete(d.Sessions, id)
	if len(d.Sessions) >= 64 {
		oldest := ""
		for k, t := range d.Sessions {
			if oldest == "" || t < d.Sessions[oldest] {
				oldest = k
			}
		}
		delete(d.Sessions, oldest)
	}
	buf := make([]byte, 32)
	rand.Read(buf)
	cookie.Value = base64.RawURLEncoding.EncodeToString(buf)
	age := 24 * time.Hour
	if q.Remember {
		age = rememberAge
		cookie.MaxAge = int(age.Seconds())
	}
	d.Sessions[sessionID(r, key, cookie.Value)] = now.Add(age).Unix()
	if d.save() != nil {
		apiError(w, 503, "Cannot save browser sign-in data.")
		return nil
	}
	http.SetCookie(w, cookie)
	jsonResponse(w, 200, true)
	return nil
}
