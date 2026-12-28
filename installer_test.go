package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDSMInstall(t *testing.T) {
	d := t.TempDir()
	t.Setenv("wizard_user", "admin")
	t.Setenv("wizard_pass", "")
	t.Setenv("wizard_confirm", "")
	t.Setenv("SYNOPKG_PKG_STATUS", "UPGRADE")
	if install(d) == nil {
		t.Fatal("missing account on upgrade")
	}
	t.Setenv("SYNOPKG_PKG_STATUS", "INSTALL")
	if err := install(d); err != nil {
		t.Fatal(err)
	}
	if c, err := loadAccount(d); err != nil || !c.DisableLogin {
		t.Fatal("expected optional sign-in", err)
	}
	t.Setenv("SYNOPKG_PKG_STATUS", "UPGRADE")
	if err := install(d); err != nil {
		t.Fatal(err)
	}
	t.Setenv("wizard_pass", "podarr-test-only")
	if err := install(d); err != nil {
		t.Fatal(err)
	}
	if c, err := loadAccount(d); err != nil || !c.DisableLogin {
		t.Fatal("upgrade changed sign-in")
	}
	t.Setenv("SYNOPKG_PKG_STATUS", "INSTALL")
	if install(d) == nil {
		t.Fatal("mismatch accepted")
	}
	t.Setenv("wizard_confirm", "podarr-test-only")
	if err := install(d); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SYNOPKG_PKG_STATUS", "UPGRADE")
	t.Setenv("wizard_user", "replacement")
	if err := install(d); err != nil {
		t.Fatal(err)
	}
	c, err := loadAccount(d)
	if err != nil || c.authenticate("other", "podarr-test-only") || c.authenticate("admin", "wrong") || !c.authenticate("admin", "podarr-test-only") || c.authenticate("admin", "wrong") {
		t.Fatal("authentication or upgrade failure", err)
	}
}

func TestWebAccess(t *testing.T) {
	g := webAccess{dir: t.TempDir(), password: "local-only"}
	request := func(method, path, body string, c *http.Cookie) (bool, *httptest.ResponseRecorder) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Accept", "text/html")
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("X-PodArr", "1")
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		ok := g.authorize(w, r)
		if w.Header().Get("WWW-Authenticate") != "" {
			t.Fatal("browser challenge")
		}
		return ok, w
	}
	if ok, w := request("GET", "/", "", nil); ok || !strings.Contains(w.Body.String(), "Sign in") {
		t.Fatal("expected form")
	}
	if ok, w := request("POST", "/web-access", `{"Open":true}`, nil); ok || w.Code != 401 {
		t.Fatal("access bypass")
	}
	_, w := request("POST", "/", "user=admin&password=local-only", nil)
	if w.Code != 303 {
		t.Fatal(w.Code)
	}
	c := w.Result().Cookies()[0]
	if ok, _ := request("GET", "/api", "", c); !ok {
		t.Fatal("session rejected")
	}
	request("POST", "/web-access", `{"Open":true}`, c)
	if ok, _ := request("GET", "/api", "", nil); !ok {
		t.Fatal("anonymous access blocked")
	}
	request("POST", "/web-access", `{"Open":false}`, nil)
	if ok, _ := request("GET", "/api", "", c); ok {
		t.Fatal("stale session")
	}
}
