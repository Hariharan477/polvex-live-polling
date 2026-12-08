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
│   │   ├── components/        # Shared reusable UI components
│   │   ├── features/          # Feature-specific modules (polls, voting, analytics)
│   │   ├── hooks/             # Custom React hooks
│   │   ├── pages/             # Route-level page components
│   │   ├── services/          # REST API and WebSocket client services
│   │   ├── types/             # Shared TypeScript type definitions
│   │   └── utils/             # Pure utility and formatting helpers
│   └── .env.example           # Frontend environment variable template
├── backend/                   # Go + Gin API and WebSocket server
│   ├── cmd/
│   │   └── server/            # Application entry point
│   ├── internal/
│   │   ├── config/            # Environment and application configuration
│   │   ├── handlers/          # HTTP request handlers
│   │   ├── middleware/        # Gin middleware (CORS, logging, rate limiting)
│   │   ├── models/            # Domain models and request/response structs
│   │   ├── repository/        # Database and cache data-access layer
│   │   ├── router/            # Route registration and API versioning
│   │   ├── services/          # Business logic layer
│   │   └── websocket/         # WebSocket hub, rooms, and Pub/Sub integration
│   ├── pkg/
│   │   ├── database/          # MongoDB connection and lifecycle management
│   │   └── redis/             # Redis client and Pub/Sub helpers
│   └── .env.example           # Backend environment variable template
├── .gitignore                 # Monorepo Git ignore rules
└── README.md                  # Project overview and architecture documentation
```

---

## Environment Setup

Both applications maintain separate environment configurations:

- **Frontend**: Copy `frontend/.env.example` to `frontend/.env`
- **Backend**: Copy `backend/.env.example` to `backend/.env`

---

## Project Status

- [x] Monorepo structure & architecture scaffolding
- [ ] Backend core server, MongoDB & Redis integration
- [ ] Frontend Vite + React + TypeScript initialization
- [ ] Real-time WebSocket polling engine
- [ ] Production containerization & deployment configuration
