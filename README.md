# POLVEX

**POLVEX** is a real-time audience polling platform designed for live events, interactive classrooms, webinars, and developer conferences. Presenters create and manage live polls, while participants join via a session code and vote with instant, synchronized result updates across all connected clients.

---

## Technology Stack

| Layer | Technology | Purpose |
| :--- | :--- | :--- |
| **Frontend** | React + TypeScript + Vite | Type-safe, fast single-page application for presenters and participants |
| **Backend** | Go + Gin | High-concurrency REST API and WebSocket server |
| **Database** | MongoDB | Persistent document storage for polls, sessions, options, and vote records |
| **Realtime & Cache** | Redis + WebSockets | Sub-second vote tallying, Pub/Sub event broadcasting, and multi-instance synchronization |

---

## Planned Architecture

POLVEX follows a **decoupled client-server architecture** within a monorepo. The frontend and backend are completely independent applications with strict separation of concerns, communicating exclusively over HTTP/REST and WebSocket connections.

```mermaid
flowchart LR
    Client["Frontend (React + TypeScript + Vite)"]
    API["Backend API (Go + Gin)"]
    WS["WebSocket Hub (Go)"]
    Redis["Redis (Cache & Pub/Sub)"]
    Mongo["MongoDB (Persistent Store)"]

    Client -- "REST (HTTPS / JSON)" --> API
    Client <-- "WebSockets (Live Updates)" --> WS
    API --> Mongo
    API --> Redis
    WS <--> Redis
```

### Architectural Principles

1. **Strict Frontend/Backend Separation**: `frontend/` and `backend/` have independent dependencies, build pipelines, environment configurations, and deployment lifecycles.
2. **Layered Backend Design**:
   - `handlers/` — HTTP & WebSocket request/response handling (no business logic).
   - `services/` — Core business logic and orchestration.
   - `repository/` — Data access abstraction over MongoDB and Redis.
   - `models/` — Domain entities and DTOs.
   - `websocket/` — Connection hub, room management, and Redis Pub/Sub fan-out.
   - `middleware/` — CORS, rate limiting, logging, and request validation.
   - `pkg/` — Reusable infrastructure packages (MongoDB client, Redis client).
3. **Modular Frontend Design**:
   - `features/` — Self-contained domain modules (e.g., poll creation, live voting, results visualization).
   - `components/` — Reusable, presentational UI components.
   - `services/` — API and WebSocket client abstractions.
   - `hooks/` — Custom React hooks for state and real-time subscriptions.
   - `pages/` — Route-level views composing features and layouts.
   - `types/` & `utils/` — Shared TypeScript interfaces and pure helper functions.
4. **Horizontal Scalability**: Stateless Go API nodes coordinate live poll broadcasts through Redis Pub/Sub, enabling multi-instance production deployments behind a load balancer.

---

## Repository Structure

```text
Polvex/
├── frontend/                  # React + TypeScript + Vite client application
│   ├── src/
│   │   ├── components/
│   │   │   ├── layout/        # AppShell, Header, Sidebar
│   │   │   └── ui/            # Reusable Badge, Button, Card, Container
│   │   ├── features/
│   │   │   └── workspace/     # SystemStatusCard, ModuleRoadmapGrid
│   │   ├── hooks/             # Custom React hooks (useBackendHealth)
│   │   ├── pages/             # Route-level views (DashboardShellPage)
│   │   ├── services/          # HTTP API client & healthService
│   │   ├── styles/            # CSS design tokens & global styles
│   │   ├── types/             # Shared TypeScript interfaces
│   │   └── utils/             # Environment & pure utility helpers
│   ├── eslint.config.js       # ESLint 9 flat config (strict TypeScript)
│   ├── package.json           # Frontend scripts & dependencies
│   ├── tsconfig*.json         # Strict TypeScript project references
│   ├── vite.config.ts         # Vite configuration
│   └── .env.example           # Frontend environment variable template
├── backend/                   # Go + Gin API and WebSocket server
│   ├── cmd/
│   │   └── server/            # Application entry point (main.go)
│   ├── internal/
│   │   ├── config/            # Environment loading & validation
│   │   ├── handlers/          # HTTP request handlers (HealthHandler)
│   │   ├── middleware/        # CORS, JSON panic recovery, 404/405 handlers
│   │   ├── models/            # Domain models & JSON response structs
│   │   ├── repository/        # Database and cache data-access layer (upcoming)
│   │   ├── router/            # Gin route registration & /api/v1 group
│   │   ├── services/          # Business logic layer (HealthService)
│   │   └── websocket/         # WebSocket hub & Pub/Sub integration (upcoming)
│   ├── pkg/
│   │   ├── database/          # MongoDB client, Ping & lifecycle management
│   │   └── redis/             # Redis client, CounterStore & PubSubBroker interfaces
│   ├── go.mod                 # Go module definition
│   ├── go.sum                 # Go dependency checksums
│   └── .env.example           # Backend environment variable template
├── docker-compose.yml         # Local MongoDB 8.0 & Redis 7.4 infrastructure
├── .gitignore                 # Monorepo Git ignore rules
└── README.md                  # Project overview and setup documentation
```

---

## Local Development Setup

### Prerequisites

- **Node.js** (v20+ recommended; verified on v24.14.0) and **npm**
- **Go** (1.23+ required; verified on Go 1.27.4)
- **Docker & Docker Compose** (for running MongoDB and Redis locally)

### 1. Infrastructure Setup (MongoDB & Redis)

Start the local MongoDB (`mongo:8.0`) and Redis (`redis:7.4-alpine`) containers bound to `127.0.0.1`:

```bash
docker compose up -d
docker compose ps
```

### 2. Backend Setup (`backend/`)

```bash
cd backend
cp .env.example .env   # Configure environment variables (never commit .env)
go mod tidy
go run ./cmd/server
```

- Runs on `http://localhost:8080` by default (configurable via `PORT`).
- **Liveness**: `GET http://localhost:8080/api/v1/health` (always returns `200 OK` when the server is alive).
- **Readiness**: `GET http://localhost:8080/api/v1/ready` (returns `200 OK` when MongoDB and Redis are reachable, or `503 Service Unavailable` when any required dependency is down).
- **Authentication**:
  - `POST /api/v1/auth/register` — Creates user account with bcrypt password hashing and issues short-lived (`15m`) HttpOnly JWT + CSRF cookies.
  - `POST /api/v1/auth/login` — Authenticates credentials and issues HttpOnly JWT + CSRF cookies.
  - `POST /api/v1/auth/google` — Verifies Google Identity Services ID tokens using `google.golang.org/api/idtoken` (`GOOGLE_CLIENT_ID`) and establishes a POLVEX HttpOnly session.
  - `POST /api/v1/auth/logout` — Revokes the session token ID (`jti`) in Redis until expiry and clears session cookies (CSRF-protected).
  - `GET /api/v1/auth/me` — Returns current authenticated user profile (`401` when unauthenticated or revoked).
- **Polls (Creation & Sharing)**:
  - `POST /api/v1/polls` — Creates a poll owned by the authenticated user (`201 Created`).
  - `GET /api/v1/polls` — Lists the authenticated user's polls with pagination (`?page=1&limit=10`).
  - `GET /api/v1/polls/:id` — Returns poll details for the authenticated creator (`403` on non-owner access).
  - `GET /api/v1/polls/share/:shareId` — Public unauthenticated endpoint returning a shared poll without internal IDs.
  - `PATCH /api/v1/polls/:id` — Updates an open, non-expired poll owned by the authenticated creator.
  - `PATCH /api/v1/polls/:id/close` — Closes an open poll owned by the authenticated creator.
- **Voting & Results**:
  - `POST /api/v1/polls/share/:shareId/votes` — Submits an anonymous public vote backed by an `HttpOnly` voter cookie, CSRF protection, rate limiting, MongoDB uniqueness (`pollId` + `voterIdentifierHash`), and atomic Redis counters (`409` on duplicate or closed/expired poll).
  - `GET /api/v1/polls/share/:shareId/results` — Returns aggregated vote counts and percentages from Redis (with automatic MongoDB reconciliation).

Run backend tests and build checks:

```bash
cd backend
go test -v ./...
go build ./...
```

### 3. Frontend Setup (`frontend/`)

```bash
cd frontend
cp .env.example .env   # Optional; defaults to http://localhost:8080/api/v1
npm install
npm run dev
```

- Runs on `http://localhost:5173`.

Run frontend quality checks:

```bash
cd frontend
npm run typecheck
npm run lint
npm run build
```

---

## Project Status

- [x] Monorepo structure & architecture scaffolding
- [x] Frontend Vite + React + strict TypeScript shell initialization
- [x] Backend Go + Gin server, configuration, graceful shutdown & `/api/v1/health`
- [x] MongoDB & Redis infrastructure, Docker Compose & `/api/v1/ready`
- [x] Authentication & User Management (MongoDB, bcrypt, HS256 JWT HttpOnly cookies, CSRF & React Auth UI)
- [x] Poll Creation & Sharing (MongoDB Poll model, creator-scoped management API, unguessable share links & React Poll pages)
- [x] Voting System (Anonymous HttpOnly voter identity, MongoDB authoritative Vote persistence, atomic Redis counters & reconciliation)
- [ ] Real-time WebSocket polling engine
- [ ] Production containerization & deployment configuration
