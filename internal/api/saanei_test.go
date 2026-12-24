package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSaaneiCredentialEncryptionRoundTrip(t *testing.T) {
	s := &Server{saaneiKey: make([]byte, 32)}
	for i := range s.saaneiKey { s.saaneiKey[i] = byte(i + 1) }
	encrypted, err := s.encryptSaaneiSecret("a-strong-panel-password")
	if err != nil { t.Fatal(err) }
	if strings.Contains(string(encrypted), "a-strong-panel-password") { t.Fatal("credential was stored as plaintext") }
	plain, err := s.decryptSaaneiSecret(encrypted)
	if err != nil { t.Fatal(err) }
	if plain != "a-strong-panel-password" { t.Fatalf("unexpected decrypted credential %q", plain) }
	encrypted[len(encrypted)-1] ^= 0xff
	if _, err := s.decryptSaaneiSecret(encrypted); err == nil { t.Fatal("tampered ciphertext was accepted") }
}

func TestNormalizeSaaneiURL(t *testing.T) {
	got, err := normalizeSaaneiURL(" https://panel.example.com:2053/secret/path/ ")
	if err != nil { t.Fatal(err) }
	if got != "https://panel.example.com:2053/secret/path" { t.Fatalf("unexpected normalized URL %q", got) }
	for _, value := range []string{"", "ftp://panel.example.com", "https://user:pass@panel.example.com", "https://panel.example.com?x=1", "https://panel.example.com#frag"} {
		if _, err := normalizeSaaneiURL(value); err == nil { t.Errorf("expected invalid URL %q", value) }
	}
}

func TestSaaneiLoginRetainsSessionCookie(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/csrf-token", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name:"csrf-session",Value:"csrf-cookie",Path:"/"})
		w.Header().Set("Content-Type","application/json")
		_, _ = w.Write([]byte(`{"success":true,"obj":"csrf-token-value"}`))
	})
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-CSRF-Token") != "csrf-token-value" { http.Error(w,"missing CSRF header",http.StatusForbidden); return }
		cookie, err := r.Cookie("csrf-session")
		if err != nil || cookie.Value != "csrf-cookie" { http.Error(w,"missing CSRF cookie",http.StatusForbidden); return }
		if err := r.ParseForm(); err != nil { t.Errorf("parse login form: %v", err) }
		if r.Form.Get("username") != "admin" || r.Form.Get("password") != "secret" { t.Errorf("unexpected login form") }
		http.SetCookie(w, &http.Cookie{Name:"3x-ui",Value:"session-ok",Path:"/"})
		w.Header().Set("Content-Type","application/json")
		_, _ = w.Write([]byte(`{"success":true,"msg":"success"}`))
	})
	mux.HandleFunc("/panel/api/inbounds/list", func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("3x-ui")
		if err != nil || cookie.Value != "session-ok" { http.Error(w,"missing session",http.StatusUnauthorized); return }
		w.Header().Set("Content-Type","application/json")
		_, _ = w.Write([]byte(`{"success":true,"obj":[{"id":7,"port":443}]}`))
	})
	srv := httptest.NewServer(mux); defer srv.Close()
	obj, err := saaneiLoginAndList(context.Background(),srv.URL,"admin","secret")
	if err != nil { t.Fatal(err) }
	var items []map[string]any
	if err := json.Unmarshal(obj,&items); err != nil { t.Fatal(err) }
	if len(items)!=1 || items[0]["id"]!=float64(7) { t.Fatalf("unexpected inbound payload: %s",obj) }
}

func TestSanitizeSaaneiInboundsRedactsClientSecrets(t *testing.T) {
	input := json.RawMessage(`[{"id":9,"remark":"public","port":443,"protocol":"vless","settings":{"clients":[{"email":"client@example.test","enable":true,"id":"private-uuid","password":"private-password","flow":"xtls-rprx-vision"}]},"streamSettings":{"tlsSettings":{"privateKey":"private-key"}}}]`)
	output, err := sanitizeSaaneiInbounds(input)
	if err != nil { t.Fatal(err) }
	text := string(output)
	for _, secret := range []string{"private-uuid","private-password","private-key","xtls-rprx-vision","streamSettings","settings"} {
		if strings.Contains(text, secret) { t.Errorf("sanitized response leaked %q: %s",secret,text) }
	}
	if !strings.Contains(text,"client@example.test") { t.Fatalf("client email missing from safe projection: %s",text) }
}
