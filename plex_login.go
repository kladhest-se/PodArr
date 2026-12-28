package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type plexLogin struct {
	code    string
	id      int64
	expires time.Time
	servers map[string]string
}

func plexAPI(ctx context.Context, method, path, client, token string, out any) error {
	req, e := http.NewRequestWithContext(ctx, method, "https://plex.tv/api/v2/"+path, nil)
	if e != nil {
		return e
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Plex-Product", "PodArr")
	req.Header.Set("X-Plex-Version", "0.1")
	req.Header.Set("X-Plex-Client-Identifier", client)
	if token != "" {
		req.Header.Set("X-Plex-Token", token)
	}
	h := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := h.Do(req)
	if e != nil {
		return errors.New("Cannot reach Plex")
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 || json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(out) != nil {
		return errors.New("Plex sign-in failed. Please retry.")
	}
	return nil
}

func (a *App) plexAuth(ctx context.Context, start bool, session string) (any, error) {
	client, err := a.plexClientID()
	if err != nil {
		return nil, err
	}
	var pin struct {
		ID              int64
		Code, AuthToken string
	}
	expired := errors.New("Plex sign-in expired. Sign in again.")
	if start {
		if e := plexAPI(ctx, "POST", "pins?strong=true", client, "", &pin); e != nil {
			return nil, e
		}
		if pin.ID <= 0 || pin.Code == "" {
			return nil, expired
		}
		session = rand.Text()
		a.Lock()
		a.plexSessions = map[string]plexLogin{session: {id: pin.ID, code: pin.Code, expires: time.Now().Add(5 * time.Minute)}}
		a.Unlock()
		time.AfterFunc(5*time.Minute, func() { a.Lock(); delete(a.plexSessions, session); a.Unlock() })
		return map[string]string{"Session": session, "URL": "https://app.plex.tv/auth#?clientID=" + url.QueryEscape(client) + "&code=" + url.QueryEscape(pin.Code) + "&context%5Bdevice%5D%5Bproduct%5D=PodArr"}, nil
	}
	a.Lock()
	login, ok := a.plexSessions[session]
	a.Unlock()
	if !ok || time.Now().After(login.expires) {
		return nil, expired
	}
	if e := plexAPI(ctx, "GET", "pins/"+strconv.FormatInt(login.id, 10)+"?code="+url.QueryEscape(login.code), client, "", &pin); e != nil {
		return nil, e
	}
	if pin.AuthToken == "" {
		return map[string]bool{"Pending": true}, nil
	}
	var devices []struct {
		Name, Provides, AccessToken string
		Owned                       bool
		Connections                 []struct {
			URI          string
			Local, Relay bool
		}
	}
	if e := plexAPI(ctx, "GET", "resources?includeHttps=1&includeRelay=0", client, pin.AuthToken, &devices); e != nil {
		return nil, e
	}
	login.servers = map[string]string{}
	var servers []map[string]string
	for _, d := range devices {
		if !strings.Contains(d.Provides, "server") || d.AccessToken == "" {
			continue
		}
		for _, conn := range d.Connections {
			u, e := url.Parse(conn.URI)
			if e != nil || conn.Relay || u.Scheme != "https" || u.User != nil || !strings.HasSuffix(u.Hostname(), ".plex.direct") || u.RawQuery != "" || u.Fragment != "" {
				continue
			}
			addr := "https://" + u.Host
			login.servers[addr] = d.AccessToken
			name := d.Name
			if !d.Owned {
				name += " (shared)"
			}
			label := name + " · Remote"
			if conn.Local {
				label = name + " · Local"
			}
			servers = append(servers, map[string]string{"URL": addr, "Name": label})
		}
	}
	if len(servers) == 0 {
		return nil, errors.New("No accessible Plex servers with secure connections found. Check Plex server settings.")
	}
	a.Lock()
	defer a.Unlock()
	if _, ok := a.plexSessions[session]; !ok {
		return nil, expired
	}
	a.plexSessions[session] = login
	return map[string]any{"Servers": servers}, nil
}

func (a *App) plexClientID() (string, error) {
	a.Lock()
	defer a.Unlock()
	path := filepath.Join(a.data, "plex-client-id")
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		b = []byte(rand.Text())
		e = writePrivateBytes(path, b)
	}
	if e != nil || len(b) == 0 {
		return "", errors.New("Cannot load Plex client ID")
	}
	return string(b), nil
}
