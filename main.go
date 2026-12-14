package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type headerFlags map[string][]string

func (h headerFlags) String() string {
	var parts []string
	for name, values := range h {
		for _, value := range values {
			parts = append(parts, name+":"+value)
		}
	}
	return strings.Join(parts, ", ")
}

func (h headerFlags) Set(value string) error {
	name, val, ok := strings.Cut(value, ":")
	if !ok {
		return errors.New("header must be name:value")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("header name is required")
	}
	if h == nil {
		return errors.New("header map is not initialized")
	}
	h[name] = append(h[name], strings.TrimSpace(val))
	return nil
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("rescach", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".rescach-cache", "cache directory")
	ttl := fs.Duration("ttl", 10*time.Minute, "entry lifetime")
	url := fs.String("url", "", "request URL")
	method := fs.String("method", "GET", "HTTP method")
	refresh := fs.Bool("refresh", false, "skip existing cache entry")
	purge := fs.Bool("purge", false, "remove expired entries and exit")
	headers := headerFlags{}
	fs.Var(headers, "header", "request header name:value (repeatable)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	store, err := NewStore(*dir, *ttl)
	if err != nil {
		return err
	}
	if *purge {
		count, err := store.PurgeExpired()
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "purged %d entries\n", count)
		return nil
	}
	if *url == "" {
		return errors.New("--url is required")
	}
	key := CacheKey(*method, *url, headers)
	if !*refresh {
		entry, err := store.Get(key)
		if err == nil {
			fmt.Fprintf(stderr, "cache hit %s\n", key[:12])
			if _, err := stdout.Write(entry.Body); err != nil {
				return err
			}
			if len(entry.Body) == 0 || entry.Body[len(entry.Body)-1] != '\n' {
				_, err = fmt.Fprintln(stdout)
			}
			return err
		}
		if !errors.Is(err, ErrCacheMiss) {
			return err
		}
	}
	req, err := http.NewRequest(strings.ToUpper(*method), *url, nil)
	if err != nil {
		return err
	}
	for name, values := range headers {
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 5<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("upstream returned %s", resp.Status)
	}
	contentType := resp.Header.Get("Content-Type")
	if !strings.Contains(strings.ToLower(contentType), "json") && !json.Valid(body) {
		return errors.New("response is not JSON")
	}
	entry := &Entry{Key: key, Method: strings.ToUpper(*method), URL: *url, Status: resp.StatusCode, ContentType: contentType, Body: body}
	if err := store.Put(entry); err != nil {
		return err
	}
	fmt.Fprintf(stderr, "cache miss %s\n", key[:12])
	if _, err := stdout.Write(body); err != nil {
		return err
	}
	if len(body) == 0 || body[len(body)-1] != '\n' {
		_, err = fmt.Fprintln(stdout)
	}
	return err
}
