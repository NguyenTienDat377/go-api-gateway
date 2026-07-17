# Go API Gateway

A small API gateway written in Go: it rate-limits incoming requests per client, looks up a matching backend route (loaded from SQLite), and proxies the request there.

## How it works

```text
request → [rate limiter] → [router: match path/method/header → backend URL] → proxy
```

- **Rate limiting** (`limiter/`): protects backends from being overwhelmed by a single client.
- **Routing** (`gateway/`): matches a request's path/method/header against rows in the `routes` table and returns the backend URL to forward to.
- **Admin API**: `POST /admin/routes` lets you register new routes at runtime without touching SQLite by hand.

## Running it

```bash
go run .
```

Configuration comes from environment variables (or a `.env` file):

| Variable       | Default        | Description                                                |
| -------------- | -------------- | ----------------------------------------------------------- |
| `PORT`         | `8000`         | Port the gateway listens on                                |
| `DB_PATH`      | `./gateway.db` | Path to the SQLite database                                |
| `LIMITER_TYPE` | `token_bucket` | Rate limiting strategy: `token_bucket` or `fixed_window`   |

## Database

Routes are stored in a `routes` table:

```sql
CREATE TABLE routes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    path TEXT NOT NULL,
    method TEXT NOT NULL,
    require_header TEXT,
    backend_url TEXT NOT NULL
);
```

Add a route without SQL, while the gateway is running:

```bash
curl -X POST http://localhost:8000/admin/routes \
  -H "Content-Type: application/json" \
  -d '{"path":"/api/v1","method":"GET","require_header":"","backend_url":"http://httpbin.org/anything"}'
```

New routes take effect immediately (no restart needed) and are persisted for the next startup.

## Rate limiting: why token bucket over fixed window

Two strategies are implemented (`limiter/token_bucket.go`, `limiter/limiter.go`), selectable via `LIMITER_TYPE`.

**Fixed window** counts requests in, e.g., 1-minute buckets (`12:48:00`–`12:49:00`, `12:49:00`–`12:50:00`, ...) and resets the count to zero at each boundary. This creates a **boundary burst problem**: a client can send 90 requests at `12:48:50` (allowed — under the 100/min cap for that window) and another 90 at `12:49:01` (also allowed — new window, count reset). That's 180 requests inside ~11 seconds, even though the limiter is configured as "100 requests per minute." The limit only holds within a single fixed window, not over any rolling minute.

**Token bucket** avoids this: each client has a bucket that holds up to `maxToken` tokens and refills continuously at `refillRate` tokens/sec. Every request costs 1 token; if the bucket is empty, the request is rejected. Because refill is continuous rather than reset-on-a-clock-tick, there's no boundary to exploit — usage is smoothed over time instead of allowed to double up at window edges.

This gateway defaults to `token_bucket` for that reason. `fixed_window` is kept available (and unit-testable) for comparison.

## Project structure

```
main.go              — config, wiring, HTTP handlers (proxy + admin)
gateway/gateway.go    — Route struct + thread-safe Router (path/method/header matching)
limiter/token_bucket.go — token bucket rate limiter
limiter/limiter.go      — fixed window rate limiter + shared Limiter interface
```
