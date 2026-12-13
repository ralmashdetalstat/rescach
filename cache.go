package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var ErrCacheMiss = errors.New("cache miss")

type Entry struct {
	Key         string    `json:"key"`
	Method      string    `json:"method"`
	URL         string    `json:"url"`
	Status      int       `json:"status"`
	ContentType string    `json:"content_type"`
	Body        []byte    `json:"body"`
	StoredAt    time.Time `json:"stored_at"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type Store struct {
	dir string
	ttl time.Duration
	now func() time.Time
}

func NewStore(dir string, ttl time.Duration) (*Store, error) {
	if dir == "" {
		return nil, errors.New("cache directory is required")
	}
	if ttl <= 0 {
		return nil, errors.New("ttl must be positive")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create cache dir: %w", err)
	}
	return &Store{dir: dir, ttl: ttl, now: time.Now}, nil
}

func (s *Store) path(key string) string {
	return filepath.Join(s.dir, key+".json")
}

func (s *Store) Get(key string) (*Entry, error) {
	data, err := os.ReadFile(s.path(key))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrCacheMiss
	}
	if err != nil {
		return nil, err
	}
	var entry Entry
	if err := json.Unmarshal(data, &entry); err != nil {
		return nil, fmt.Errorf("decode cache entry: %w", err)
	}
	if !entry.ExpiresAt.After(s.now()) {
		_ = os.Remove(s.path(key))
		return nil, ErrCacheMiss
	}
	return &entry, nil
}

func (s *Store) Put(entry *Entry) error {
	if entry == nil || entry.Key == "" {
		return errors.New("cache entry key is required")
	}
	now := s.now()
	entry.StoredAt = now
	entry.ExpiresAt = now.Add(s.ttl)
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, entry.Key+".tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path(entry.Key)); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (s *Store) PurgeExpired() (int, error) {
	files, err := os.ReadDir(s.dir)
	if err != nil {
		return 0, err
	}
	now := s.now()
	removed := 0
	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		path := filepath.Join(s.dir, file.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return removed, err
		}
		var entry Entry
		if err := json.Unmarshal(data, &entry); err != nil || !entry.ExpiresAt.After(now) {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return removed, err
			}
			removed++
		}
	}
	return removed, nil
}

func CacheKey(method, url string, headers map[string][]string) string {
	parts := []string{strings.ToUpper(strings.TrimSpace(method)), strings.TrimSpace(url)}
	normalized := make(map[string][]string, len(headers))
	for name, values := range headers {
		lower := strings.ToLower(name)
		normalized[lower] = append(normalized[lower], values...)
	}
	names := make([]string, 0, len(normalized))
	for name := range normalized {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		values := append([]string(nil), normalized[name]...)
		sort.Strings(values)
		parts = append(parts, name+":"+strings.Join(values, "\x00"))
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(sum[:])
}
