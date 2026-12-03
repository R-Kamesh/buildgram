# BuildGram

[![CI](https://github.com/R-Kamesh/buildgram/actions/workflows/ci.yml/badge.svg)](https://github.com/R-Kamesh/buildgram/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-16-4169E1?logo=postgresql&logoColor=white)
![Redis](https://img.shields.io/badge/Redis-7-DC382D?logo=redis&logoColor=white)
![React](https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=black)
![TypeScript](https://img.shields.io/badge/TypeScript-strict-3178C6?logo=typescript&logoColor=white)

An image-sharing social network: post images, follow people, like and comment, and get notified in real time.
Built to production standards: a Go REST API on PostgreSQL and Redis, a React + TypeScript client, a background
event pipeline, integration tests against real databases, and a one-container deploy.

**Live demo:** https://buildgram.onrender.com — click **Try the demo account** (or sign in as `demo` / `buildgram-demo`).
The free tier sleeps when idle, so the first request can take ~30 s.

| Feed | Post | Mobile |
| --- | --- | --- |
| ![Feed](docs/feed.jpg) | ![Post](docs/post.jpg) | ![Mobile](docs/mobile.jpg) |

## Results

Measured locally (Windows laptop, Postgres 16 and Redis 7 in WSL) with the included load tester, `cmd/loadtest`:

| Scenario | Result |
| --- | --- |
| Mixed traffic, 50 concurrent users, 30 s (60% feed, 20% explore, 12% post, 8% like) | **4,080 req/s**, p50 11.6 ms, **p95 21.4 ms**, p99 27.1 ms, **0 errors** (122k requests) |
| Feed fan-out: one post to 10,000 followers' timelines | **36 ms** median (≈280k timeline writes/s) |
| Feed after total Redis loss | Rebuilt from PostgreSQL on first read; no data lost |

## Architecture

```mermaid
flowchart LR
  B[React SPA] -- REST + JWT --> API
  B <-- WebSocket --> HUB
  subgraph Go service
    API[Gin HTTP API] --> OB[(outbox table)]
    RELAY[Outbox relay] --> STREAM
    STREAM[[Redis Stream bg:events]] --> W[Worker consumer group]
    W --> FAN[Feed fan-out]
    W --> IMG[Image processing]
    W --> NOTIF[Notification push]
    HUB[WebSocket hub]
  end
  API --> PG[(PostgreSQL)]
  OB -.same transaction.- PG
  RELAY --> PG
  FAN --> TL[(Redis timelines tl:user)]
  API --> TL
  NOTIF -- pub/sub bg:live --> HUB
```

### Design decisions

- **Hybrid push/pull feed.** A new post is written into each follower's Redis sorted-set timeline (fan-out on write)
  so reading a feed is one `ZREVRANGEBYSCORE`. Accounts above a follower threshold ("celebrities") are skipped at
  write time and merged in at read time from PostgreSQL. This bounds the cost of one post no matter how popular the
  author is. Timelines are capped, carry a marker member to tell "empty" from "missing", and are rebuilt from
  PostgreSQL when absent. Redis holds only derived data.
- **Transactional outbox.** Every side effect (fan-out, image processing, notifications) is recorded as an outbox row
  *in the same transaction* as the change that causes it. A relay moves rows to a Redis Stream with `FOR UPDATE SKIP
  LOCKED`. Workers in a consumer group process them at least once, and `XAUTOCLAIM` retries events whose worker died.
  Every handler is idempotent. A crash can delay an event but never lose it, and never emit one for a rolled-back write.
- **Keyset pagination everywhere.** Feeds, profiles, comments and follower lists page by `(created_at, id)` cursors
  backed by composite indexes. There is no `OFFSET` scan and no skipped or duplicated rows while new posts arrive.
- **Secure sessions.** Short-lived JWT access tokens (15 min) are kept in memory. Refresh tokens are opaque, stored only as
  SHA-256 hashes, sent in an `httpOnly` `SameSite=Lax` cookie, and **rotated on every use**. Presenting a used refresh
  token again revokes the whole token family (theft detection). A 15 s grace window lets two tabs refresh at once.
  Login runs bcrypt against a dummy hash for unknown users, so response timing does not reveal which usernames exist.
- **Idempotent writes.** `POST /posts` accepts an `Idempotency-Key`. Concurrent retries are serialised with a
  Postgres advisory lock and replay the stored response, so a flaky network can never double-post.
- **Exact counters under concurrency.** Like and follow counters change only when the underlying row actually changes
  (`ON CONFLICT DO NOTHING` + `RowsAffected`) inside one transaction. Tests hammer them with concurrent double-taps.
- **Image pipeline.** Uploads are checked from the header alone (format, max 12k px a side, 40 MP total) before any
  decoding, which stops decompression bombs. Workers apply EXIF orientation, crop extreme aspect ratios, flatten
  transparency onto white, and emit 320/640/1080 px JPEG variants plus a BlurHash placeholder. Variants are served with
  `immutable` caching and ETags.
- **Real-time.** Notifications are pushed over WebSockets. Each instance subscribes to a Redis pub/sub channel, so any
  number of API instances can deliver to any user. The socket authenticates with its first message, which keeps tokens
  out of URLs and logs.
- **Operational basics.** Per-user/IP rate limits via an atomic Redis Lua script (fails open), Prometheus metrics
  (latency histograms, fan-out writes, event outcomes, open sockets), structured JSON logs, a health check that probes
  both datastores, graceful shutdown, and embedded SQL migrations guarded by an advisory lock.

## Tech stack

**Backend:** Go, Gin, PostgreSQL (pgx, full-text search, trigram indexes), Redis (sorted sets, Streams, pub/sub,
Lua), WebSockets, JWT, bcrypt, Prometheus
**Frontend:** React 19, TypeScript (strict), Vite, Tailwind CSS v4, TanStack Query, React Router, BlurHash
**Infrastructure:** Docker (multi-stage, distroless, non-root), GitHub Actions CI, Render, Neon PostgreSQL

## API

All endpoints are under `/api/v1` and return errors as `{"error": {"code", "message"}}`.

| Area | Endpoints |
| --- | --- |
| Auth | `POST auth/register`, `auth/login`, `auth/refresh`, `auth/logout` |
| Feed and discovery | `GET feed`, `explore`, `search?q=`, `users/suggested` |
| People | `GET users/:username`, `…/posts`, `…/followers`, `…/following`; `POST/DELETE users/:username/follow`; `GET/PATCH me` |
| Posts | `POST media` (multipart), `GET media/:id`, `POST posts`, `GET/DELETE posts/:id`, `POST/DELETE posts/:id/like` |
| Comments | `GET/POST posts/:id/comments`, `DELETE comments/:id` |
| Notifications | `GET notifications`, `GET notifications/unread-count`, `POST notifications/read`, `GET ws` |

## Run locally

Requirements: Go 1.26, Node 22+, PostgreSQL 16 and Redis 7.

```bash
# API (creates the schema on start)
cd api
go run ./cmd/seed          # demo users and generated artwork
go run ./cmd/server        # http://localhost:8080 (set PORT to change)

# Web (proxies /api and /media to the API)
cd web
npm install
API_URL=http://localhost:8080 npm run dev
```

Or build the single production image: `docker build -t buildgram . && docker run -p 8080:8080 -e DATABASE_URL=… -e REDIS_URL=… -e JWT_SECRET=… buildgram`.

## Tests

```bash
cd api && go test -race ./...
```

The integration tests drive the real HTTP router against PostgreSQL and Redis. They cover refresh-token rotation and
reuse detection, the two-tab grace window, uniform login errors, the hybrid feed (push for normal authors, pull for
celebrities, ordering across pages, deletes), rebuilding after Redis loss, idempotent post creation under concurrent
retries, exact like counts under concurrent toggles, the image pipeline, upload validation, notifications,
authorisation and rate limiting. CI runs them with the race detector on every push.

Load and fan-out benchmarks:

```bash
RATE_LIMIT=false go run ./cmd/server &
go run ./cmd/loadtest -c 50 -d 30s
go run ./cmd/loadtest -fanout 10000
```
