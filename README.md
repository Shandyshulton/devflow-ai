# DevFlow AI

**Intelligent Multi-Workspace & Multi-Project Developer Workspace for AI-Assisted Engineering Management**

DevFlow AI is a full-stack developer workspace application built with **Go (Gin + GORM)** and **React 19 (Vite + TypeScript + Tailwind CSS)**. It combines dynamic Kanban task management, QA bug tracking with two-way task synchronization, `@mention` collaboration, project activity auditing, live analytics, and project-aware AI assistance in a responsive UI (`360px` – `1440px`).

---

## Key Features

- **Multi-Workspace & Project Isolation (RBAC):**
  - Roles: `Owner`, `Admin`, `Member`, and `Viewer` (read-only enforcement).
  - Private (email invitation) and Public (shareable invite link) workspace visibility, plus per-project member access control.
- **Dynamic Kanban Board & Daily Productivity:**
  - Customizable columns, preset board templates, drag-and-drop, subtasks/checklists, due dates with overdue indicators, and `Ctrl+K` / `Cmd+K` Global Search & Command Palette.
- **Bug Tracking & Two-Way Auto-Sync:**
  - Sequential bug codes (`BUG-001`), severity/priority tracking, **Convert Bug to Task**, and automatic two-way sync of `status` and `assignee_id` between linked Tasks and Bugs.
- **Collaboration & Notifications:**
  - Task & Bug comments with `@mention` autocomplete, **In-App Bell Notification**, Dashboard **Mentions for You**, optional async **SMTP Email Notifications**, and full **Project Activity Log & Audit Trail**.
- **AI Engineering Assistant:**
  - Persistent per-project AI Chat with toggleable live project context (active tasks & open bugs), **AI Bug Triage**, and **Requirement Breakdown** with one-click bulk import to Kanban.
- **Analytics, Reporting & Onboarding:**
  - Live Dashboard charts (*Task Distribution by Column* & *Bug Breakdown by Severity & Status*), **CSV & PDF Export**, **Interactive Product Tour**, and **User Profile / Change Password / Notification Preferences**.

---

## Tech Stack

| Layer | Technology |
|---|---|
| **Backend** | Go 1.23+, Gin, GORM, JWT (`HS256`), `bcrypt`, Tollbooth Rate Limiter, Swagger/OpenAPI |
| **Database** | PostgreSQL 16 (production / Docker) with automatic SQLite (`glebarez/sqlite`) fallback |
| **Frontend** | React 19, TypeScript, Vite, Tailwind CSS (Dark & Light Mode), TanStack Query, Axios, Lucide Icons, Vitest |
| **AI Integration** | Ollama (local default), Groq, OpenAI-compatible, or Google Gemini API (with structured simulation fallback) |
| **Infrastructure** | Multi-stage Dockerfiles (`golang:1.23-alpine` + `alpine:3.20`, `node:20-alpine` + `nginx:alpine`), Docker Compose |

---

## Quick Start with Docker Compose (Production)

Run **PostgreSQL + Go Backend + Nginx Frontend** from the project root:

```bash
docker compose up -d --build
```

- **Frontend (Nginx SPA + `/api/` Reverse Proxy):** `http://localhost` (port `80`)
- **Backend API:** `http://localhost:8080/api/v1`
- **Swagger UI:** `http://localhost:8080/swagger/index.html`

Stop all services:

```bash
docker compose down
```

### Publishing to Docker Hub

Set `DOCKERHUB_USER` and build/push the images:

```bash
export DOCKERHUB_USER=your_dockerhub_username
docker compose build
docker compose push
```

---

## Local Development (Without Docker)

### 1. Backend (`/backend`)

```bash
cd backend
cp .env.example .env
go run ./cmd/api
```

*(If PostgreSQL is not running locally, the backend automatically falls back to SQLite `devflow.db`.)*

Run backend tests:

```bash
go test -v ./...
```

### 2. Frontend (`/frontend`)

```bash
cd frontend
cp .env.example .env
npm install
npm run dev
```

- **Frontend Dev Server:** `http://localhost:5173`

Run frontend tests & production build:

```bash
npm test -- --run
npm run build
```

---

## Environment Variables

### Backend (`backend/.env`)

| Variable | Default / Example | Description |
|---|---|---|
| `PORT` | `8080` | HTTP server port |
| `DB_DRIVER` | `postgres` | `postgres` (with SQLite fallback) or `sqlite` |
| `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME` | `localhost`, `5432`, ... | PostgreSQL connection settings |
| `SQLITE_PATH` | `devflow.db` | SQLite database file path |
| `JWT_SECRET` | *(change in prod)* | Secret key for signing JWT tokens |
| `JWT_EXPIRY_HOURS` | `72` | JWT expiration duration in hours |
| `FRONTEND_URL` | `http://localhost:5173` | Base URL used in email/invite links |
| `CORS_ALLOWED_ORIGINS` | `http://localhost,http://localhost:5173` | Comma-separated allowed origins |
| `AI_PROVIDER` | `ollama` | `ollama`, `groq`, `openai`, or `gemini` |
| `AI_BASE_URL` | `http://localhost:11434/v1` | AI API endpoint |
| `AI_MODEL` | `qwen3.5:4b` | Model identifier |
| `AI_API_KEY` | *(empty)* | API key for cloud AI providers |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASS`, `SMTP_FROM` | *(optional)* | SMTP credentials for async `@mention` emails |

### Frontend (`frontend/.env`)

| Variable | Default / Example | Description |
|---|---|---|
| `VITE_API_URL` | `http://localhost:8080/api/v1` | Backend API base URL (`/api/v1` when served via Nginx reverse proxy) |
