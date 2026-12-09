# POLVEX

**POLVEX** is a real-time audience polling platform built for live events, interactive classrooms, webinars, and developer conferences. Presenters sign in with email/password or Google Identity Services, create polls with shareable unguessable links, monitor participation from an interactive workspace dashboard, and stream live results to audiences over WebSockets backed by Redis Pub/Sub and MongoDB.

---

## Key Features

- **Workspace & Poll Lifecycle Management**: Create polls with 2–10 custom options, preview participant views live, edit open polls, manually close polls, configure optional expirations, and track total polls, active/closed counts, recent activity, and aggregate votes from a real-time dashboard (`GET /api/v1/polls/summary`).
- **Authentication & Session Security**: Email/password registration and login (`bcrypt`), Google Identity Services Sign-In (`POST /api/v1/auth/google`), short-lived `HttpOnly` JWT cookies, Redis-backed token revocation (`jti`) on logout, double-submit CSRF protection, and configurable shared cookie domains.
- **Anonymous Public Voting**: Visitors vote on `/share/:shareId` without registering, identified by a cryptographically random `HttpOnly` cookie (`polvex_voter_id`) hashed with HMAC-SHA256 before persistence and enforced with a MongoDB unique compound index (`pollId` + `voterIdentifierHash`).
- **Real-Time Results Streaming**: WebSocket endpoint `GET /api/v1/polls/share/:shareId/ws` backed by per-poll Redis Pub/Sub rooms, subscribe-before-snapshot race protection, `Ping`/`Pong` heartbeats, automatic Redis reconnect + MongoDB counter reconciliation, and exponential-backoff WebSocket reconnection with HTTP fallback on the React client.

---

## Technology Architecture

| Layer | Technology | Purpose |
| :--- | :--- | :--- |
| **Frontend** | React 19 + TypeScript + Vite | SPA client hosted on Vercel with SPA rewrite support |
| **Backend** | Go + Gin + `gorilla/websocket` | REST API, CSRF/CORS middleware, rate limiting, and WebSocket streaming |
| **Database** | MongoDB (Local Docker / MongoDB Atlas) | Authoritative storage for users, polls, and unique vote records |
| **Realtime & Cache** | Redis (Local Docker / Redis Cloud TLS) | Atomic Lua vote counters, Pub/Sub fan-out (`polvex:poll:<id>:updates`), JWT revocations, and rate limits |

```mermaid
flowchart LR
    Client["React SPA (Vercel)"]
    API["Go + Gin API & WS Hub (Render)"]
    Redis["Redis Cloud (Counters, Pub/Sub, Revocations)"]
    Mongo["MongoDB Atlas (Authoritative Store)"]

    Client -- "HTTPS JSON (HttpOnly JWT/Voter + X-CSRF-Token)" --> API
    Client <-- "WSS /api/v1/polls/share/:shareId/ws" --> API
    API -- "Read/Write + Indexes" --> Mongo
    API <-- "Lua Counters + Pub/Sub + Revocations" --> Redis
```

---

## Repository Structure

```text
Polvex/
├── frontend/                  # React + TypeScript + Vite client application
│   ├── src/
│   │   ├── components/
│   │   │   ├── auth/          # ProtectedRoute, GoogleSignInButton
│   │   │   ├── layout/        # AppShell, Header, Sidebar
│   │   │   └── ui/            # Badge, Button, Card, Container, FormField
│   │   ├── context/           # AuthContext
│   │   ├── features/
│   │   │   └── workspace/     # SystemStatusCard (dev/admin diagnostics)
│   │   ├── hooks/             # useAuth, useBackendHealth, usePollRealtime
│   │   ├── pages/             # Login, Signup, DashboardShell, CreatePoll, MyPolls, PollDetails, PublicPoll
│   │   ├── services/          # apiClient, authService, healthService, pollService
│   │   ├── styles/            # Centralized light-lavender design tokens & global CSS
│   │   ├── types/             # TypeScript API, auth, poll, and navigation contracts
│   │   └── utils/             # env helpers, share URL formatting
│   ├── vercel.json            # Vercel SPA rewrite configuration
│   ├── .env.example           # Frontend environment variable template
│   └── package.json
├── backend/                   # Go + Gin API and WebSocket server
│   ├── cmd/server/main.go     # Server bootstrap, dependency checks, graceful shutdown
│   ├── internal/
│   │   ├── config/            # Validated env config (PORT, cookies, Redis URL/TLS/ACL, proxies)
│   │   ├── handlers/          # AuthHandler, HealthHandler, PollHandler, VoteHandler, WebSocketHandler
│   │   ├── middleware/        # CORS, CSRFProtection, RequireAuth, RateLimit, JSONRecovery
│   │   ├── models/            # User, Poll, Vote, Health, and PollRealtimeEvent structs
│   │   ├── realtime/          # Per-poll Redis Pub/Sub Hub, reconnect & limit management
│   │   ├── repository/        # MongoDB repositories & index initialization
│   │   ├── router/            # Gin engine, trusted proxy config & /api/v1 routes
│   │   └── services/          # AuthService, GoogleVerifier, HealthService, PollService, VoteService
│   ├── pkg/
│   │   ├── database/          # MongoDB client wrapper (Atlas SRV, TLS & pooling)
│   │   └── redis/             # Redis client wrapper (URL/rediss TLS/ACL, Lua counters, Pub/Sub)
│   ├── .env.example           # Backend environment variable template
│   └── go.mod
├── docker-compose.yml         # Local MongoDB 8.0 & Redis 7.4 infrastructure
├── .gitignore
└── README.md
```

---

## Local Development Setup

### Prerequisites

- **Go** `1.26+`
- **Node.js** `v20+` and **npm**
- **Docker & Docker Compose** (for local MongoDB and Redis)

### 1. Start Infrastructure (Docker)

```bash
docker compose up -d
docker compose ps
```

This starts local `mongo:8.0` on `127.0.0.1:27017` and `redis:7.4-alpine` on `127.0.0.1:6379`.

### 2. Configure and Run Backend (`backend/`)

```bash
cd backend
cp .env.example .env
go mod tidy
go run ./cmd/server
```

Defaults: listens on `:8080` (`0.0.0.0`), connects to `mongodb://127.0.0.1:27017/polvex` and `127.0.0.1:6379`, and allows `http://localhost:5173`. Never commit real `.env` files.

### 3. Configure and Run Frontend (`frontend/`)

```bash
cd frontend
cp .env.example .env
npm ci
npm run dev
```

Runs Vite at `http://localhost:5173`.

---

## Environment Variables

Do **not** commit real secrets or `.env` files to source control. Always copy `.env.example` or configure variables in your hosting dashboard.

### Development Example (Backend & Frontend)

- **Backend**:
  - `APP_ENV=development`
  - `PORT=8080`
  - `CORS_ALLOWED_ORIGINS=http://localhost:5173`
  - `AUTH_COOKIE_SECURE=false`
  - `AUTH_COOKIE_SAMESITE=lax`
  - `MONGO_URI=mongodb://127.0.0.1:27017`
  - `REDIS_ADDR=127.0.0.1:6379`
  - `REDIS_TLS_ENABLED=false`
- **Frontend**:
  - `VITE_API_BASE_URL=http://localhost:8080/api/v1`
  - `VITE_GOOGLE_CLIENT_ID=<your-oauth-web-client-id>`

### Production Reference (Variable Names Only)

#### Frontend (Vercel)

| Variable | Description |
| :--- | :--- |
| `VITE_API_BASE_URL` | Deployed backend API URL ending in `/api/v1` (also drives `wss://` WebSocket URLs) |
| `VITE_GOOGLE_CLIENT_ID` | Google OAuth 2.0 Web Client ID (must match backend `GOOGLE_CLIENT_ID`) |
| `VITE_ENABLE_DIAGNOSTICS` | Optional; keep unset or `false` in production so internal diagnostics stay hidden |

#### Backend (Render)

| Category | Variables |
| :--- | :--- |
| **Server & Proxy** | `APP_ENV` (`production`), `APP_VERSION`, `PORT` (injected by Render), `CORS_ALLOWED_ORIGINS` (exact HTTPS frontend origin, no trailing slash), `TRUSTED_PROXIES` (comma-separated proxy IPs/CIDRs; empty disables proxy header trust), `READINESS_TIMEOUT_SECONDS` |
| **Auth & Cookies** | `JWT_SECRET` (required `>= 32` chars), `JWT_ISSUER`, `JWT_ACCESS_TTL_MINUTES`, `AUTH_COOKIE_NAME`, `CSRF_COOKIE_NAME`, `AUTH_COOKIE_SECURE` (`true`), `AUTH_COOKIE_SAMESITE` (`lax` for shared parent domain; `none` for cross-site), `AUTH_COOKIE_DOMAIN`, `CSRF_COOKIE_DOMAIN`, `BCRYPT_COST`, `GOOGLE_CLIENT_ID` |
| **Voting & Limits** | `VOTER_COOKIE_NAME`, `VOTER_COOKIE_TTL_DAYS`, `VOTER_HASH_SECRET` (recommended distinct 32+ char secret), `VOTE_RATE_LIMIT_PER_MIN` |
| **MongoDB Atlas** | `MONGO_URI` (`mongodb+srv://...` with least-privilege DB credentials and TLS), `MONGO_DB_NAME`, `MONGO_CONNECT_TIMEOUT_SECONDS`, `MONGO_PING_TIMEOUT_SECONDS`, `MONGO_MAX_POOL_SIZE`, `MONGO_MIN_POOL_SIZE` |
| **Redis Cloud** | `REDIS_URL` (`rediss://...` preferred for TLS + ACL user), or `REDIS_ADDR` + `REDIS_USERNAME` + `REDIS_PASSWORD` + `REDIS_DB` (`0`) + `REDIS_TLS_ENABLED` (`true`), `REDIS_DIAL_TIMEOUT_SECONDS`, `REDIS_READ_TIMEOUT_SECONDS`, `REDIS_WRITE_TIMEOUT_SECONDS`, `REDIS_POOL_SIZE`, `REDIS_MIN_IDLE_CONNS` |

---

## Authentication & Cross-Origin Cookie Architecture

- User passwords are hashed with `bcrypt` (`BCRYPT_COST=12`).
- Google Sign-In uses Google Identity Services in the browser and verifies ID tokens server-side (`google.golang.org/api/idtoken`) for signature, issuer, expiry, audience (`GOOGLE_CLIENT_ID`), and `email_verified`, using `sub` as the stable provider ID without silently merging existing local accounts.
- On sign-in, the backend sets:
  - `polvex_access_token`: `HttpOnly`, `Secure` (production), signed HS256 JWT (`15m` default TTL) with `jti` checked against Redis revocations on every protected request.
  - `polvex_csrf_token`: Double-submit CSRF token checked against `X-CSRF-Token` on all mutating (`POST` / `PATCH`) requests alongside strict `Origin`/`Referer` validation.
  - Response header `X-CSRF-Token` (exposed via CORS `Access-Control-Expose-Headers`) allows cross-origin frontends to store the token cleanly without widening CORS to wildcards.

### Deployment Cookie Domain Tradeoffs

1. **Recommended Production Setup — Shared Apex Domain (`app.<domain>` + `api.<domain>`)**:
   - Configure `AUTH_COOKIE_DOMAIN=.<domain>`, `CSRF_COOKIE_DOMAIN=.<domain>`, `AUTH_COOKIE_SECURE=true`, and `AUTH_COOKIE_SAMESITE=lax`.
   - Browsers treat frontend and backend as **first-party / same-site**, ensuring reliable cookies across Chrome, Firefox, Safari ITP, and WebSockets without third-party cookie blocking.
2. **Alternative Free-Subdomain Deployment (`<app>.vercel.app` + `<api>.onrender.com`)**:
   - Because `.vercel.app` and `.onrender.com` are on the Public Suffix List, `SameSite=Lax` cookies will **not** be sent cross-origin.
   - You must set `AUTH_COOKIE_SAMESITE=none`, `AUTH_COOKIE_SECURE=true`, leave `AUTH_COOKIE_DOMAIN` empty, and rely on the CORS-exposed `X-CSRF-Token` header rather than `document.cookie` alone.
   - **Tradeoff**: Privacy-strict browsers (Safari ITP, Brave Shields, Chrome third-party cookie restrictions) may still block `SameSite=None` third-party cookies on separate PSL domains. Prefer a shared custom apex domain for full cross-browser compatibility.

---

## WebSocket & Redis Event Flow

1. A viewer opens `/share/:shareId`. The React client fetches initial poll metadata (`GET /api/v1/polls/share/:shareId`) and results (`GET /api/v1/polls/share/:shareId/results`), receiving an anonymous `HttpOnly` `polvex_voter_id` cookie.
2. Once loaded, `usePollRealtime` connects to `GET /api/v1/polls/share/:shareId/ws` (`wss://` in HTTPS production).
3. On upgrade, `WebSocketHandler` validates the exact `Origin` and `shareId`, then `realtime.Hub`:
   - Subscribes to `polvex:poll:<pollId>:updates` in Redis Pub/Sub **first**.
   - Registers the client's buffered outbound channel (`64` events) before querying MongoDB/Redis.
   - Sends an authoritative `"results_snapshot"` as WebSocket frame #1, deduplicating any overlap `"vote_update"` frames already captured by the snapshot.
4. When any participant submits a vote (`POST /api/v1/polls/share/:shareId/votes`), `VoteService` writes to MongoDB first (enforcing `(pollId, voterIdentifierHash)` uniqueness), atomically updates Redis Lua counters (reconciling from MongoDB if uninitialized), and publishes a `"vote_update"` JSON event (containing `pollId`, counts, percentages, `totalVotes`, and `timestamp`) to Redis Pub/Sub.
5. If Redis Pub/Sub disconnects, `pollRoom` keeps WebSockets alive, reconnects to Redis with exponential backoff, reconciles Redis counters from MongoDB via `ReconcileAndGetPublicSnapshot`, and broadcasts a fresh `"results_snapshot"`.
6. If the browser WebSocket disconnects, `usePollRealtime` reconnects with exponential backoff (`1s`–`16s` + jitter) and triggers a one-time HTTP fallback sync after 3 attempts without `setInterval` polling.

---

## API Documentation

| Method & Path | Auth | Purpose |
| :--- | :--- | :--- |
| `GET /api/v1/health` | Public | Server liveness (`200 OK`) |
| `GET /api/v1/ready` | Public | MongoDB & Redis readiness (`200 OK` / `503`) |
| `GET /api/v1/auth/csrf` | Public | Bootstraps double-submit CSRF cookie and `X-CSRF-Token` |
| `POST /api/v1/auth/register` | Public / CSRF | Email signup, issues session + CSRF cookies |
| `POST /api/v1/auth/login` | Public | Email login, issues session + CSRF cookies |
| `POST /api/v1/auth/google` | Public | Google ID token login |
| `POST /api/v1/auth/logout` | Cookie + CSRF | Revokes JWT `jti` in Redis and clears cookies |
| `GET /api/v1/auth/me` | JWT Cookie | Returns authenticated user profile |
| `GET /api/v1/polls/summary` | JWT Cookie | Dashboard counts (`totalPolls`, `activePolls`, `closedPolls`, `totalVotes`, `recentPolls`) |
| `POST /api/v1/polls` | JWT + CSRF | Create new poll (`201 Created`) |
| `GET /api/v1/polls` | JWT Cookie | Paginated list of creator's polls |
| `GET /api/v1/polls/:id` | Owner JWT | Poll details for creator |
| `PATCH /api/v1/polls/:id` | Owner + CSRF | Edit open poll |
| `PATCH /api/v1/polls/:id/close` | Owner + CSRF | Close poll immediately |
| `GET /api/v1/polls/share/:shareId` | Public | Public poll payload + sets anonymous voter cookie |
| `GET /api/v1/polls/share/:shareId/results` | Public | Current vote counts, percentages & `hasVoted` state |
| `POST /api/v1/polls/share/:shareId/votes` | Voter + CSRF | Cast vote (rate-limited, `409 Conflict` on duplicate/closed) |
| `GET /api/v1/polls/share/:shareId/ws` | Origin-checked | WebSocket stream for `results_snapshot` & `vote_update` events |

---

## Testing Commands

### Backend (`backend/`)

```bash
cd backend
gofmt -w .
go mod tidy
go test -count=1 ./...
go build ./...
```

Run live MongoDB + Redis integration tests (requires running MongoDB & Redis):

```bash
POLVEX_RUN_INTEGRATION_TESTS=true go test -v -count=1 ./internal/repository ./pkg/database ./pkg/redis
```

### Frontend (`frontend/`)

```bash
cd frontend
npm ci
npm run typecheck
npm run lint
npm run build
```

---

## Deployment Instructions (Production)

1. **MongoDB Atlas**:
   - Create cluster and obtain a `mongodb+srv://` URI (TLS enabled by default).
   - Create a dedicated least-privilege database user (`readWrite` on only the POLVEX database, never Atlas admin).
   - Configure **Network Access** with Render outbound static IPs (avoid permanent `0.0.0.0/0` where possible).
   - Startup automatically ensures unique & query indexes via `EnsureIndexes`.
2. **Redis Cloud**:
   - Provision a database (`DB 0`), configure eviction policy `noeviction` or non-volatile so counters & revocations stay intact, and enable TLS (`rediss://`) + an ACL user/password (`default` or dedicated ACL user).
   - Restrict access to Render's outbound IPs.
3. **Render (Backend Web Service)**:
   - **Root Directory**: `backend`
   - **Build Command**: `go build -o bin/server ./cmd/server`
   - **Start Command**: `./bin/server`
   - **Health Check Path**: `/api/v1/ready`
   - Configure all backend environment variables (`APP_ENV=production`, `JWT_SECRET`, `MONGO_URI`, `REDIS_URL`, `CORS_ALLOWED_ORIGINS`, cookie & proxy variables).
4. **Vercel (Frontend)**:
   - **Root Directory**: `frontend`
   - **Install Command**: `npm ci`
   - **Build Command**: `npm run build`
   - **Output Directory**: `dist`
   - [frontend/vercel.json](frontend/vercel.json) handles SPA rewrites for `/login`, `/signup`, `/dashboard`, `/polls`, `/polls/new`, `/polls/:id`, and `/share/:shareId`.
   - Set `VITE_API_BASE_URL` and `VITE_GOOGLE_CLIENT_ID`.
5. **Google Cloud Console**:
   - Add the production frontend HTTPS URL under **Authorized JavaScript origins** (never add client secrets to `frontend/` or Git).

---

## Security Considerations

- No plaintext passwords, password hashes, voter cookie values, voter HMAC hashes, JWT secrets, or Redis/Mongo credentials are ever logged or returned in API/WebSocket responses.
- WebSocket upgrades validate exact `Origin`, enforce frame read limits (`1024` bytes), ignore client-sent frames, bound concurrent sockets per poll and globally, and clean up subscriptions on disconnect.
- Gin disables trusting forwarded proxy headers unless `TRUSTED_PROXIES` is explicitly configured with valid IP/CIDR allowlists so IP-based rate limiting cannot be trivially spoofed.
- Never commit `.env`, downloaded Google OAuth JSON secrets, or build outputs (`dist/`).
