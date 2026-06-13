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
  proxy.go           Proxy — round-robin load balancing, health checks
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
```

## Key design decisions

**Why `atomic.Int64` for round-robin?**
Multiple goroutines call `Handle` concurrently. `atomic.Add` increments and returns in a single CPU instruction — no lock, no contention. The `backends` slice never changes after construction so reading it concurrently is always safe.

**Why `sync.RWMutex` for health state?**
The health checker writes occasionally (every 3s). `Handle` reads on every request. `RWMutex` allows many concurrent readers with no contention, blocking only when the health checker writes.

**Why serialize the request rather than copy raw bytes?**
The proxy parses the request into a `Request` struct first (for routing decisions), so raw bytes are gone by the time we forward. `SerializeRequest` reconstructs wire-format HTTP from the struct.
