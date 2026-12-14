# rescach

`rescach` fetches a JSON HTTP response and stores it by request hash for the configured TTL. Later requests read the cached body until it expires or `--refresh` is set.

## Quick start

```sh
go install github.com/ralmashdetalstat/rescach@latest
rescach --dir cache --ttl 10m --url https://api.local.test/status
```

The first request prints the upstream body and records it. The second request prints the same body from disk.

## Flags

| Flag | Default | Meaning |
| --- | --- | --- |
| `--dir` | `.rescach-cache` | Directory for JSON cache entries. |
| `--ttl` | `10m` | Lifetime for each stored response. |
| `--url` | required | Request URL to fetch or read from cache. |
| `--method` | `GET` | HTTP method used in the request hash. |
| `--header` | none | Request header in `name:value` form; repeatable. |
| `--refresh` | `false` | Ignore an existing entry and fetch upstream. |
| `--purge` | `false` | Remove expired entries, print the count, and exit. |

`--purge` does not require `--url`. The cache key includes method, URL, and sorted header values, so changing a header selects a different entry.

## Exit codes

| Code | Meaning |
| --- | --- |
| `0` | Request succeeded, cache purge completed, or cached body was written. |
| `1` | Invalid flags, network error, non-2xx upstream status, or non-JSON response. |

## Sample output

```text
$ rescach --dir cache --ttl 10m --url https://api.local.test/status
{"service":"status","ok":true}
$ rescach --dir cache --ttl 10m --url https://api.local.test/status
{"service":"status","ok":true}
```

Hit and miss notices are written to stderr so stdout stays valid JSON.

## Tests

```sh
go test ./...
go vet ./...
```
