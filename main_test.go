package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, name, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func get(h http.Handler, host, target string) (int, string) {
	r := httptest.NewRequest("GET", target, nil)
	r.Host = host
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func TestServer(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "secret.txt")
	write(t, outside, "secret")
	write(t, filepath.Join(root, "index.html"), "<BODY>home</BODY>")
	write(t, filepath.Join(root, "style.css"), "body{}")
	write(t, filepath.Join(root, ".env"), "secret")
	write(t, filepath.Join(root, "sub", ".git", "config"), "secret")
	write(t, filepath.Join(root, "list", "a.txt"), "a")
	write(t, filepath.Join(root, "list", ".hidden"), "secret")
	// Links may need extra rights on Windows, so these are optional there
	links := os.Symlink(outside, filepath.Join(root, "out.txt")) == nil
	links = os.Symlink(filepath.Join(root, ".env"), filepath.Join(root, "env.txt")) == nil && links

	h := newHandler(root, "", "127.0.0.1")
	host := "localhost:5173"

	blocked := []string{"/.env", "/%2eenv", "/sub/.git/config", "/list/.hidden", "/..%2f..%2fetc/passwd"}
	if links {
		blocked = append(blocked, "/out.txt", "/env.txt")
	}
	for _, target := range blocked {
		if code, body := get(h, host, target); code != 404 || strings.Contains(body, "secret") {
			t.Errorf("%s: got %d %q, want 404", target, code, body)
		}
	}

	if code, body := get(h, host, "/"); code != 200 || !strings.Contains(body, "__belloh_reload.js") {
		t.Errorf("/: got %d %q", code, body)
	}
	if code, _ := get(h, host, "/style.css"); code != 200 {
		t.Errorf("/style.css: got %d", code)
	}
	if code, body := get(h, host, "/list/"); code != 200 || !strings.Contains(body, "a.txt") || strings.Contains(body, ".hidden") {
		t.Errorf("listing: got %d %q", code, body)
	}
	if code, _ := get(h, host, "/list"); code != 302 {
		t.Errorf("/list: got %d, want redirect", code)
	}
	if code, _ := get(h, "attacker.example:5173", "/"); code != 403 {
		t.Errorf("unknown host: got %d, want 403", code)
	}
}
