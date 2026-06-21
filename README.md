# load-balancer

A production-style HTTP load balancer built from raw TCP in Go — no `net/http` stdlib. Built as a learning project to understand how HTTP servers, reverse proxies, and load balancers work at the protocol level.

## Architecture

```
client
  │
  ▼
TCP listener (:8000)
  │
  ├── router (exact match)
  │     ├── GET  /health  → health handler
  │     └── POST /echo    → echo handler
  │
  └── proxy (unmatched routes)
        ├── round-robin selection (atomic counter)
        ├── health checks (background ticker, every 3s)
        └── backend 1, backend 2, ...
```

## Package layout

```
cmd/main.go          entry point — TCP listener, graceful shutdown, routing, proxy wiring
pkg/http/
  request.go         Request struct, ParseRequest, SerializeRequest
  response.go        Response struct, WriteResponse, ParseResponse
  router.go          Router — exact method+path matching, Handler type
  proxy.go           Proxy — round-robin load balancing, health checks, connection pooling
  ratelimiter.go     RateLimiter — lazy token bucket, per-IP rate limiting
```

## Features

- **Raw TCP server** — goroutine-per-connection model
- **HTTP/1.1 parser** — request line, headers, body via `Content-Length`
- **Router** — exact `method + path` matching, duplicate route protection
- **Graceful shutdown** — catches SIGINT/SIGTERM, stops accepting new connections, waits for in-flight requests
- **Connection timeouts** — 5s read deadline, 2s write deadline per connection
- **Reverse proxy** — serializes and forwards requests to backends over TCP, parses responses
- **Round-robin load balancing** — atomic counter, safe under concurrent goroutines
- **Health checks** — background goroutine probes each backend every 3 seconds, automatically removes and recovers backends
- **Connection pooling** — reuses TCP connections to backends (up to 3 per backend); respects `Connection: close` and HTTP/1.0 semantics
- **`X-Forwarded-For`** — appended to forwarded requests so backends see the original client IP
- **Rate limiting** — lazy token bucket per client IP; configurable rate and burst capacity; returns 429 when exceeded

## Running

Start two backends (from different directories so responses differ):

```bash
mkdir -p /tmp/b1 /tmp/b2
echo "backend-6000" > /tmp/b1/index.html
echo "backend-6001" > /tmp/b2/index.html
python3 -m http.server --directory /tmp/b1 6000
python3 -m http.server --directory /tmp/b2 6001
```

Start the load balancer:

```bash
go run cmd/main.go
```

Test it:

```bash
# Local routes
curl http://localhost:8000/health
curl -X POST -d "hello" http://localhost:8000/echo

# Proxied — round-robins across backends
for i in {1..4}; do curl -s http://localhost:8000/index.html; done

# Health check failover — kill a backend and wait ~3s, all traffic moves to the survivor

# Rate limiting — burst 8 requests, first 5 pass, rest get 429
for i in {1..8}; do echo -n "Request $i: "; curl -s -o /dev/null -w "%{http_code}" http://localhost:8000/health; echo; done
```

## Key design decisions

**Why `atomic.Int64` for round-robin?**
Multiple goroutines call `Handle` concurrently. `atomic.Add` increments and returns in a single CPU instruction — no lock, no contention. The `backends` slice never changes after construction so reading it concurrently is always safe.

**Why `sync.RWMutex` for health state?**
The health checker writes occasionally (every 3s). `Handle` reads on every request. `RWMutex` allows many concurrent readers with no contention, blocking only when the health checker writes.

**Why serialize the request rather than copy raw bytes?**
The proxy parses the request into a `Request` struct first (for routing decisions), so raw bytes are gone by the time we forward. `SerializeRequest` reconstructs wire-format HTTP from the struct.

**Why lazy token bucket for rate limiting?**
A background goroutine refilling every bucket every second doesn't scale — with 10,000 client IPs you'd iterate the entire map constantly. The lazy approach calculates accumulated tokens on demand using `time.Since(lastSeen)`, so cost is O(1) per request regardless of how many clients exist.

**Why `Connection: close` and HTTP/1.0 checks before pooling?**
Backends that don't support keep-alive close the connection after each response. Returning a closed connection to the pool causes the next borrower to fail with EOF. Checking the response protocol and `Connection` header prevents stale connections from entering the pool.
