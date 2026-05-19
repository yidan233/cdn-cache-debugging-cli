# CDN Cache Debugging CLI Point it at a URL and it fetches the response, reads every cache-related header, detects which CDN (if any) is serving the content, computes a 0–100 cache health score, and explains in plain English exactly why your content is or isn't being cached.

Works with any website — not just Cloudflare. Auto-detects Cloudflare, AWS CloudFront, Fastly, Akamai, and Vercel. Normalises CDN-specific status values into a single common format so the rest of the output stays consistent regardless of which CDN you're behind.

---

## Why this exists

Most cache-debugging workflows look like:
```
curl -I https://example.com | grep -i cache
```
That shows raw headers but gives you nothing about *why* they're set that way, what effect they have, or what to change. cachelens does the interpretation for you: it reads the full picture, applies a set of caching rules derived from RFC 7234 and CDN vendor documentation, and tells you what's wrong and how to fix it.

---

## Install

**From source (requires Go 1.21+):**
```bash
git clone https://github.com/cachelens/cachelens
cd cachelens
go build -o cachelens ./cmd/cachelens/
```

**Windows (no admin needed):**
```powershell
go build -o cachelens.exe ./cmd/cachelens/
```

**Direct install:**
```bash
go install github.com/cachelens/cachelens/cmd/cachelens@latest
```

---

## Commands

### `inspect` — full cache diagnosis of a single URL

The main command. Fetches the URL, follows redirects manually (capturing headers at every hop), detects the CDN, and produces a full diagnosis.

```bash
cachelens inspect https://example.com/api/products
```

```
URL:           https://example.com/api/products
Status:        200
CDN detected:  Cloudflare

Cache headers
  CF-Cache-Status        DYNAMIC
  Cache-Control          private, max-age=0
  Set-Cookie             session_id=abc123
  Vary                   Authorization

Redirect chain
  No redirects

Diagnosis: NOT cacheable
TTL:       0 — expires immediately

Cache score: 20/100  Grade: F
  (+10)  No Vary: * issues
  (-25)  Cache-Control: private
  (-20)  No s-maxage set
  (-30)  Set-Cookie present (session_id)
  (-20)  Vary: Authorization

Reasons
  [!] Cache-Control is private — CDNs will not cache this
  [!] Response sets a cookie (session_id) — Cloudflare bypasses cache
  [!] Vary: Authorization — fragments cache per user, effectively uncacheable
  [~] Cloudflare CF-Cache-Status is DYNAMIC — this response is not being cached

Suggestions
  → Use Cache-Control: public, s-maxage=300 if safe to share across users
  → Remove Set-Cookie from cacheable responses or move auth to a separate endpoint
  → Separate public and authenticated endpoints so the public one can be cached freely

Suggested Cloudflare Cache Rule
  If:                        URL path contains /api/products
  Then: Cache eligibility  → Override → Eligible for cache (Cache Everything)
        Edge TTL            → 300 seconds
        Bypass Cache Cookie → session_id
```

**What the output sections mean:**

- **Cache headers** — only shows the headers that matter for caching: `Cache-Control`, `CF-Cache-Status`, `Set-Cookie`, `Vary`, `Age`, `ETag`, `Last-Modified`, `Expires`, `Pragma`, and CDN-specific equivalents. Strips noise.
- **Redirect chain** — shows every intermediate URL and status code. Redirect responses themselves are rarely cached and can silently break caching at a hop.
- **Diagnosis** — the single cacheable/not-cacheable verdict.
- **TTL** — computed as `s-maxage - Age` (falls back to `max-age - Age`, then `Expires - Date`). Shows how many seconds remain before this response expires from the CDN edge cache.
- **Cache score** — 0–100 rating with each contributing factor listed. See [scoring rubric](#cache-score-rubric) below.
- **Reasons** — ordered list of what's blocking (or allowing) caching. `[!]` = error (blocks cache), `[~]` = warning (degrades cache), `[i]` = info.
- **Suggestions** — concrete next steps phrased as actionable changes.
- **Suggested Cloudflare Cache Rule** — when the site is behind Cloudflare and has fixable issues, generates the exact Cache Rule config you can paste into the Cloudflare dashboard.

#### Redirect tracing

cachelens deliberately does **not** let Go follow redirects automatically. Instead it follows them in a loop using `CheckRedirect: http.ErrUseLastResponse`, capturing the full response headers at each hop. This matters because:
- A 301/302 response itself has its own `Cache-Control` headers that affect how browsers cache the redirect
- CDNs sometimes insert or strip headers at redirect hops
- A miscached redirect can send users to stale locations permanently

#### Multi-region cache comparison

```bash
cachelens inspect https://example.com --regions us-east,eu-west,ap-south
```

Fires one goroutine per region concurrently, each making a request with a unique cache key. Shows how cache status and age vary by region — useful for spotting uneven cache warming after a deploy.

```
Regions
  us-east      → HIT   (Age: 243s)
  eu-west      → MISS
  ap-south     → HIT   (Age: 12s)
```

> **Note:** Regional simulation works by appending `?_cachelens_region=<name>` to create separate cache keys. Requests still originate from your machine — this tells you whether each key is cached, not whether a user in that geography would get a HIT.

---

### `watch` — monitor cache status over time

```bash
cachelens watch https://example.com/api/products --interval 10s
```

Polls the URL on a fixed interval and prints one line per poll. Press `Ctrl+C` to stop. Useful for:
- Watching a cold cache warm up after a deploy
- Confirming a TTL change took effect
- Spotting intermittent BYPASS or MISS responses

```
Watching https://example.com/api/products every 10s — press Ctrl+C to stop

[14:00:00]  status=MISS        ttl=-         score=45/D    cacheable=no
[14:00:10]  status=MISS        ttl=-         score=45/D    cacheable=no
[14:00:20]  status=HIT         ttl=299s      score=80/B    cacheable=yes
[14:00:30]  status=HIT         ttl=289s      score=80/B    cacheable=yes
```

Default interval is `5s`. Accepts any Go duration string: `10s`, `1m`, `90s`.

---

### `compare` — diff two URLs side by side

```bash
cachelens compare https://example.com/v1/items https://example.com/v2/items
```

Fetches both URLs concurrently (two goroutines) and prints a side-by-side comparison table. Good for comparing:
- A cached vs. uncached variant of the same resource
- Two API versions to see if a cache regression was introduced
- A CDN-fronted URL vs. the origin URL directly

```
                        https://example.com/v1/items      https://example.com/v2/items
  ────────────────────────────────────────────────────────────────────────────────────
  CDN                   Cloudflare                        Cloudflare
  Cache status          HIT                               MISS
  Cacheable             YES                               NO
  Score                 82/100  Grade: B                  20/100  Grade: F
  Remaining TTL         240s                              -

  Reasons for https://example.com/v2/items
    [!] Cache-Control is private — CDNs will not cache this
    [!] Response sets a cookie (session)
```

---

### `report` — bulk audit from a file

```bash
cachelens report urls.txt
cachelens report urls.txt --concurrency 20
```

Reads URLs from a plain-text file and audits all of them concurrently. Uses a semaphore to cap parallelism (default 10). All results save to history automatically.

**urls.txt format** — one URL per line. Lines starting with `#` and blank lines are skipped.

```
# homepage and marketing
https://example.com/
https://example.com/about

# API endpoints (these should NOT be cached)
https://example.com/api/users
https://example.com/api/orders

# Static assets (these SHOULD be cached)
https://example.com/static/main.js
https://example.com/static/logo.png
```

**Output:**
```
Scanning 6 URL(s) with 6 concurrent workers...

URL                                            STATUS      SCORE     ISSUES
───────────────────────────────────────────────────────────────────────────
https://example.com/                           HIT         88/B    ✓
https://example.com/about                      HIT         82/B    ✓
https://example.com/api/users                  MISS        20/F    ✗  Cache-Control is private…
https://example.com/api/orders                 MISS        15/F    ✗  Cache-Control is private…
https://example.com/static/main.js             HIT         95/A    ✓
https://example.com/static/logo.png            HIT         95/A    ✓
───────────────────────────────────────────────────────────────────────────

6 URLs  │  4 cacheable  │  2 not cacheable  │  avg score: 65
```

**Why concurrent?** Each URL is an independent HTTP request with no shared state. Goroutines are the natural fit: fanning out N requests into a buffered channel (`make(chan result, N)`) means the total runtime is roughly the slowest single request, not the sum of all of them. Checking 50 URLs takes about the same time as checking 5.

---

### `history` — view past inspection results

```bash
cachelens history https://example.com/api/users
```

Every `inspect` and `report` run appends a result to `~/.cachelens/history.json`. The `history` command filters and displays entries for a specific URL, oldest first.

```
https://example.com/api/users
Date          Status        Score       Grade       CDN
─────────────────────────────────────────────────────
2026-05-14    DYNAMIC       35/100      D           Cloudflare
2026-05-15    HIT           82/100      B           Cloudflare
2026-05-16    HIT           82/100      B           Cloudflare
```

This lets you see cache behaviour change across deploys. The jump from DYNAMIC (35/D) to HIT (82/B) on May 15 corresponds to a deploy that added `Cache-Control: public, s-maxage=300`.

**Storage:** `~/.cachelens/history.json` — a flat JSON array of entries. Each entry records: URL, timestamp, CDN, cache status, cacheability, score, and grade.

---

## How redirect following works

Most HTTP clients follow redirects silently and only give you the final response. cachelens follows them manually:

```go
client := &http.Client{
    CheckRedirect: func(req *http.Request, via []*http.Request) error {
        return http.ErrUseLastResponse  // stop; return the 3xx as-is
    },
}
```

Then in a loop (capped at 10 hops): make the request → save headers → check for `Location` → resolve relative URLs → repeat. Each hop becomes a `HopResult` with its own URL, status code, and full header map. The final non-redirect response is used for diagnosis.

---

## How the cache score works

Score starts at **50**. Good headers push it up; anti-patterns pull it down. Clamped to 0–100.

| Factor | Points |
|--------|--------|
| `Cache-Control: public` | +15 |
| `s-maxage` set (> 0) | +20 |
| `ETag` present | +10 |
| `Last-Modified` present | +5 |
| No `Vary: *` issues | +10 |
| CDN cache `HIT` | +15 |
| `Cache-Control: private` | −25 |
| `Cache-Control: no-store` | −40 |
| `Cache-Control: no-cache` | −15 |
| `max-age=0` | −20 |
| `s-maxage` absent | −20 |
| `Set-Cookie` present | −30 |
| `Vary: Authorization` | −20 |
| `Vary: *` | −30 |
| CDN status `DYNAMIC` or `BYPASS` | −10 |

| Grade | Score |
|-------|-------|
| A | 90–100 |
| B | 75–89 |
| C | 60–74 |
| D | 45–59 |
| F | 0–44 |

---

## CDN detection

Detection runs against the final hop's response headers, checked in priority order:

| CDN | How detected | Cache status header | Possible values |
|-----|-------------|---------------------|-----------------|
| Cloudflare | `Server: cloudflare` | `CF-Cache-Status` | HIT, MISS, DYNAMIC, BYPASS, EXPIRED, STALE, REVALIDATED |
| AWS CloudFront | `Via` contains `CloudFront` | `X-Cache` | "Hit from cloudfront", "Miss from cloudfront" |
| Fastly | `X-Served-By` present | `X-Cache` | HIT, MISS |
| Akamai | `X-Check-Cacheable` present | `X-Cache-Remote` | HIT, MISS |
| Vercel | `X-Vercel-Cache` present | `X-Vercel-Cache` | HIT, MISS, BYPASS |
| Unknown | none matched | `Age` header (non-zero Age → probable HIT) | — |

All CDN-specific values are normalised to one of: `HIT`, `MISS`, `BYPASS`, `DYNAMIC`, `EXPIRED`, `STALE`, `REVALIDATED`, `UNKNOWN`. This means the diagnosis and scoring logic never needs to know which CDN it's talking to.

---

## Caching rules applied

Each rule is a separate function in [`internal/diagnosis/rules.go`](internal/diagnosis/rules.go):

| Rule | Severity | Fires when |
|------|----------|-----------|
| `Cache-Control: private` | error | `private` directive present |
| `Cache-Control: no-store` | error | `no-store` directive present |
| `Cache-Control: no-cache` | warning | `no-cache` directive present |
| `max-age=0` | error | MaxAge is zero (and not already blocked) |
| `s-maxage` missing | warning | SMaxAge is nil, response is not private/no-store |
| `Set-Cookie` present | error | Response sets any cookie |
| `Vary: Authorization` | error | Vary header contains Authorization |
| `Vary: *` | error | Vary is exactly `*` |
| Redirect hops | info | Any intermediate hop has a 3xx status |
| Cloudflare DYNAMIC | warning | CF-Cache-Status is DYNAMIC |
| Stale content | error | Computed TTL is negative |

---

## Project structure

```
cachelens/
  cmd/
    cachelens/
      main.go          entry point — calls cmd.Execute()
    root.go            cobra root command and Execute()
    inspect.go         inspect command — wires fetcher → detector → prober → diagnosis → output
    watch.go           watch command — ticker loop with signal handling
    compare.go         compare command — two concurrent goroutines, side-by-side output
    history.go         history command — reads ~/.cachelens/history.json
    report.go          report command — semaphore-bounded goroutine fan-out

  internal/
    fetcher/
      fetcher.go       HTTP client with manual redirect following; context-aware
      cache_control.go Cache-Control header parser → CacheControlDirectives struct
      fetcher_test.go  httptest-based integration tests

    detector/
      detector.go      CDN fingerprinting and status normalisation

    prober/
      prober.go        goroutine fan-out via buffered channel; Fetcher interface for mocking
      prober_test.go   mock-based concurrency tests

    diagnosis/
      diagnosis.go     orchestrates rules, TTL computation, scoring, CF rule generation
      rules.go         one function per caching rule; generates reasons and suggestions
      score.go         0–100 scoring rubric with per-factor breakdown
      cfrules.go       Cloudflare Cache Rule config generator
      diagnosis_test.go table-driven tests — no HTTP, pure struct input

    output/
      output.go        all stdout rendering: Print, PrintWatch, PrintCompare, score, CF rules

    history/
      history.go       append/read ~/.cachelens/history.json
```

**Key design decisions:**

- `internal/diagnosis` has zero I/O — it takes structs in and returns structs out, which is why it's fully unit-testable without mocking HTTP.
- `internal/output` is the only package that writes to stdout, so the formatting is easy to change without touching logic.
- `internal/fetcher` exposes a `Fetcher` interface consumed by `internal/prober`, so the concurrency tests use a mock and never make real network calls.

---

## Dependencies

```
github.com/spf13/cobra   v1.8.0   — CLI commands, flags, help text
github.com/fatih/color   v1.16.0  — ANSI terminal colours (HIT=green, MISS=red, BYPASS=orange)
```

Everything else — HTTP client, goroutines, channels, JSON, file I/O, signal handling — uses the Go standard library.

---

## Running tests

```bash
go test ./...
```

```
ok  github.com/cachelens/cachelens/internal/diagnosis   (10 tests)
ok  github.com/cachelens/cachelens/internal/fetcher     (4 tests, uses httptest)
ok  github.com/cachelens/cachelens/internal/prober      (4 tests, uses mock Fetcher)
```
