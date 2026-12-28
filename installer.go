package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

type account struct {
	DisableLogin bool `json:",omitempty"`
	User         string
	Salt, Hash   []byte
	mu           sync.Mutex
	cached       [32]byte
	verified     bool
}

func (c *account) authenticate(user, password string) bool {
	if user != c.User || len(password) > 1024 {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	digest := sha256.Sum256([]byte(password))
	if c.verified {
		return subtle.ConstantTimeCompare(c.cached[:], digest[:]) == 1
	}
	hash, e := pbkdf2.Key(sha256.New, password, c.Salt, 600000, 32)
	if e != nil || subtle.ConstantTimeCompare(hash, c.Hash) != 1 {
		return false
	}
	c.verified = true
	c.cached = digest
	return true
}

func writePrivate(path string, value any) error {
	data, e := json.Marshal(value)
	if e != nil {
		return e
	}
	return writePrivateBytes(path, data)
}

func writePrivateBytes(path string, data []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".setup-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), path)
}
func install(dir string) error {
	if dir == "" {
		return errors.New("missing package directory")
	}
	// An upgrade must never replace access settings with wizard values.
	if strings.EqualFold(os.Getenv("SYNOPKG_PKG_STATUS"), "UPGRADE") {
		_, err := loadAccount(dir)
		return err
	}
	user, pw := os.Getenv("wizard_user"), os.Getenv("wizard_pass")
	if pw == "" && os.Getenv("wizard_confirm") == "" {
		path := filepath.Join(dir, "account.json")
		if _, err := os.Lstat(path); os.IsNotExist(err) && os.Getenv("SYNOPKG_PKG_STATUS") == "INSTALL" {
			return writePrivate(path, &account{DisableLogin: true})
		}
		_, err := loadAccount(dir)
		return err
	}
	if user == "" {
		user = "admin"
	}

	if !regexp.MustCompile("^[A-Za-z0-9_.-]{1,48}$").MatchString(user) || utf8.RuneCountInString(pw) < 12 || utf8.RuneCountInString(pw) > 256 || pw != os.Getenv("wizard_confirm") {
		return errors.New("invalid account settings")
	}
	c := &account{User: user, Salt: []byte(rand.Text())}
	var e error
	c.Hash, e = pbkdf2.Key(sha256.New, pw, c.Salt, 600000, 32)
	if e != nil {
		return e
	}
	if e = writePrivate(filepath.Join(dir, "web-open.json"), false); e != nil {
		return e
	}
	if e = writePrivate(filepath.Join(dir, "account.json"), c); e != nil {
		return e
	}
	return nil
}

func loadAccount(dir string) (*account, error) {
	data, err := os.ReadFile(filepath.Join(dir, "account.json"))
	if err != nil {
		return nil, err
	}
	var c account
	if json.Unmarshal(data, &c) != nil {
		return nil, errors.New("invalid PodArr account")
	}
	if c.DisableLogin && c.User == "" && c.Salt == nil && c.Hash == nil {
		return &c, nil
	}
	if c.DisableLogin || c.User == "" || len(c.Salt) == 0 || len(c.Hash) != 32 {
		return nil, errors.New("invalid PodArr account")
	}
	return &c, nil
}

// Browser sessions are process-local. API tokens and private feeds have separate gates.
type webAccess struct {
	mu       sync.Mutex
	sessions map[string]time.Time
	login    *account
	password string
	open     atomic.Bool
	dir      string
}

func (g *webAccess) enabled() bool {
	return g.login != nil && !g.login.DisableLogin || g.login == nil && g.password != ""
}
func (g *webAccess) valid(user, password string) bool {
	if g.login != nil {
		return g.login.authenticate(user, password)
	}
	return user == "admin" && g.password != "" && subtle.ConstantTimeCompare([]byte(password), []byte(g.password)) == 1
}
func (g *webAccess) authorize(w http.ResponseWriter, r *http.Request) bool {
	const name = "podarr_session"
	w.Header().Set("Cache-Control", "no-store")
	var token string
	if c, e := r.Cookie(name); e == nil {
		token = c.Value
	}
	g.mu.Lock()
	valid := g.sessions[token].After(time.Now())
	if r.URL.Path == "/logout" && r.Method == "POST" {
		delete(g.sessions, token)
		g.mu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: name, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
		return false
	}
	g.mu.Unlock()
	if g.enabled() && !g.open.Load() && !valid {
		user, pw, ok := r.BasicAuth()
		if !ok || !g.valid(user, pw) {
			if r.URL.Path != "/" || !strings.Contains(r.Header.Get("Accept"), "text/html") {
				http.Error(w, "Sign in", 401)
				return false
			}
			if r.Method == "POST" {
				r.Body = http.MaxBytesReader(w, r.Body, 8192)
				if g.valid(r.PostFormValue("user"), r.PostFormValue("password")) {
					token = rand.Text()
					g.mu.Lock()
					if g.sessions == nil {
						g.sessions = make(map[string]time.Time)
					}
					for k, t := range g.sessions {
						if time.Now().After(t) {
							delete(g.sessions, k)
						}
					}
					g.sessions[token] = time.Now().Add(12 * time.Hour)
					g.mu.Unlock()
					http.SetCookie(w, &http.Cookie{Name: name, Value: token, Path: "/", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
					http.Redirect(w, r, "/", http.StatusSeeOther)
					return false
				}
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("X-Frame-Options", "DENY")
			message := ""
			if r.Method == "POST" {
				message = "<p role=alert>Check your username and password and try again.</p>"
			}
			fmt.Fprint(w, strings.Replace(loginPage, "FAIL", message, 1))
			return false
		}
	}
	if r.URL.Path == "/web-access" {
		if r.Method != "POST" || r.Header.Get("X-PodArr") != "1" || !g.enabled() {
			http.Error(w, "Access unavailable", 403)
			return false
		}
		var choice struct{ Open *bool }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&choice) != nil || choice.Open == nil {
			http.Error(w, "Choose a login mode", 400)
			return false
		}
		g.mu.Lock()
		defer g.mu.Unlock()
		if !g.open.Load() && !g.sessions[token].After(time.Now()) {
			http.Error(w, "Sign in again", 401)
			return false
		}
		if err := writePrivate(filepath.Join(g.dir, "web-open.json"), *choice.Open); err != nil {
			http.Error(w, "Could not save access settings", 500)
			return false
		}
		g.open.Store(*choice.Open)
		clear(g.sessions)
		return false
	}
	return true
}

const loginPage = `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Sign in · PodArr</title><style>*{box-sizing:border-box}body{background:#141c27;color:#e3edf8;font:15px/1.5 system-ui;margin:0;padding:16px}form{max-width:380px;margin:12vh auto;background:#202b39;border:1px solid #344454;padding:28px;border-radius:14px}h1{margin-top:0;font-size:24px}input,button{width:100%;padding:12px;margin:6px 0 16px;border:1px solid #45576a;background:#101924;color:inherit;font:inherit;border-radius:8px}button{background:#65ddeb;color:#102030;font-weight:650;margin-bottom:0}p{color:#ffa89f}</style><form method="post"><h1>PodArr</h1>FAIL<label>Username<input name="user" autocomplete="username" required autofocus></label><label>Password<input type="password" name="password" autocomplete="current-password" required></label><button>Sign in</button></form></html>`
