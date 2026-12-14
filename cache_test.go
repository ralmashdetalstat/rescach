package main

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCacheKeyStable(t *testing.T) {
	a := CacheKey("GET", "https://example.test/a", map[string][]string{"Accept": {"application/json"}, "X-Trace": {"b", "a"}})
	b := CacheKey("get", "https://example.test/a", map[string][]string{"x-trace": {"a", "b"}, "accept": {"application/json"}})
	if a != b {
		t.Fatalf("keys differ: %s %s", a, b)
	}
	c := CacheKey("GET", "https://example.test/b", nil)
	if a == c {
		t.Fatal("different URLs produced the same key")
	}
}

func TestStoreExpiryAndPurge(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return base }
	entry := &Entry{Key: "one", Method: "GET", URL: "https://example.test/one", Status: 200, Body: []byte(`{"ok":true}`)}
	if err := store.Put(entry); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get("one"); err != nil {
		t.Fatal(err)
	}
	store.now = func() time.Time { return base.Add(2 * time.Minute) }
	if _, err := store.Get("one"); !errors.Is(err, ErrCacheMiss) {
		t.Fatalf("expected miss, got %v", err)
	}
	other := &Entry{Key: "two", Body: []byte(`{}`)}
	if err := store.Put(other); err != nil {
		t.Fatal(err)
	}
	store.now = func() time.Time { return base.Add(4 * time.Minute) }
	removed, err := store.PurgeExpired()
	if err != nil {
		t.Fatal(err)
	}
	if removed != 1 {
		t.Fatalf("removed %d entries, want 1", removed)
	}
	if _, err := os.Stat(filepath.Join(dir, "two.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("entry two should be purged: %v", err)
	}
}

func TestRunCachesJSON(t *testing.T) {
	hits := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"hits":1}`))
	}))
	defer server.Close()
	dir := t.TempDir()
	var first, second bytes.Buffer
	if err := run([]string{"--dir", dir, "--ttl", "1m", "--url", server.URL}, &first, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"--dir", dir, "--ttl", "1m", "--url", server.URL}, &second, io.Discard); err != nil {
		t.Fatal(err)
	}
	if hits != 1 {
		t.Fatalf("upstream hits = %d, want 1", hits)
	}
	if first.String() != second.String() {
		t.Fatalf("cached output differs: %q %q", first.String(), second.String())
	}
}
