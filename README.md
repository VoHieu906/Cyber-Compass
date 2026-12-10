# CyberCompass

[![CI](https://github.com/VoHieu906/Cyber-Compass/actions/workflows/ci.yml/badge.svg)](https://github.com/VoHieu906/Cyber-Compass/actions/workflows/ci.yml)

A personalized learning platform for cybersecurity. Take a knowledge assessment, choose a career goal, and follow a roadmap built from what you already know: lessons, exercises and safe browser-based labs, with progress tracking throughout.

> **Status: Phases 1 to 6 complete.** Courses, lessons with interactive diagrams, careers and the landing page work end to end on seeded content. Admins manage accounts and write, preview and publish lessons in the admin console at `/admin`; lessons can include interactive 3D scenes and sandboxed Three.js scripts (docs/SANDBOXED_3D.md) and eleven 2D blocks (layer stacks, sequences, flows, trees, network topologies, comparisons, timelines, bit fields, calculators, step-throughs and practice questions). The two pilot courses (Networking Fundamentals, Security Fundamentals) use them throughout, with a practice check in every lesson; [docs/CONTENT_AUTHORING_GUIDE.md](docs/CONTENT_AUTHORING_GUIDE.md) explains how to write lessons, and `content:export` writes curated lessons back to the content files. Learners take a 40-question knowledge assessment scored with a published formula, choose a career goal, and get a personal roadmap built from both, shown as a graph with a lesson drawer (an outline on phones), next to a knowledge map of every topic by domain. A dashboard shows streaks, weekly study time against a goal, progress over time, assessment history and skills by domain; notifications (in the app and, if chosen, by email) cover lesson completions, milestones, new lessons, assessment results and evening study reminders; search covers courses, lessons and careers. Features listed below are **planned** unless marked as built. See [docs/IMPLEMENTATION_ROADMAP.md](docs/IMPLEMENTATION_ROADMAP.md).

## Features

| Feature | Status |
|---|---|
| Design system: tokens, light/dark/system themes, component states | ✅ Built (`/design-system`) |
| English / Vietnamese interface | ✅ Built (switcher, cookie-persisted) |
| Typed API client (session cookie auth, problem-details errors) | ✅ Built, unit-tested |
| Versioned REST API: error envelope, CORS, rate limiting, health, OpenAPI docs | ✅ Built, feature-tested |
| Docker development environment and production images | ✅ Built |
| Auth: register, login, remember me, logout, password reset by email | ✅ Built, feature- and browser-tested |
| Profile settings: personal info, avatar, password, theme and language saved to the account | ✅ Built |
| Course catalog (search, filters, sort, favorites, pagination), course detail, enrollment | ✅ Built |
| Lesson reader with interactive diagrams (OSI, TCP handshake, CIA triad) and progress | ✅ Built |
| Career catalog and career pages with roadmap templates | ✅ Built |
| Landing page | ✅ Built |
| Initial knowledge assessment with transparent scoring, result review and history | ✅ Built |
| Career goal, learning goals, and a personalized roadmap (outline view, versioned) | ✅ Built |
| Interactive roadmap graph and knowledge map | ✅ Built |
| Exercises (7 question types, theory beside each question, graded on the server) | ✅ Built |
| Practical labs: a Linux shell, a firewall and an HTTP inspector, simulated on the server | ✅ Built |
| Dashboard: streaks, weekly time, progress over time, assessment history, skills by domain | ✅ Built |
| Notifications: bell, page, per-type in-app and email settings, milestones, study reminders | ✅ Built |
| Search across courses, lessons and careers | ✅ Built |

## Screenshots

_Screenshots are added as features ship._

## Technology

> **The backend is Go.** One binary, `cybercompass`; the PHP version is kept only at the git tag `php-final`.

| Layer | Stack |
|---|---|
| Frontend | Next.js 16 (App Router), React 19, TypeScript, Tailwind CSS 4, TanStack Query, next-intl, next-themes, Motion, Lucide. Graphs (lesson diagrams, roadmap, knowledge map) are static SVG laid out with dagre; dashboard charts are our own SVG components in `lib/charts` (D32). API types are generated from the OpenAPI contract (`npm run api:types`). |
| Backend | Go 1.27, one binary (`cybercompass serve`, `migrate`, …), chi, oapi-codegen (OpenAPI 3 contract per module), MySQL 8.4 with goose migrations; distroless production image |
| Testing | Vitest + Testing Library (frontend), `go test` on MySQL with a database per package (backend), Playwright end-to-end suite (`frontend/e2e`) |
| Infrastructure | Docker, AWS ECS Fargate, ECR, RDS MySQL, S3, CloudFront, ALB, Secrets Manager, CloudWatch |

## Architecture

```mermaid
flowchart LR
  B[Browser] -->|HTTPS| W[Next.js web]
  B -->|"/api/v1 (cookie session)"| A[Go API]
  A --> D[(MySQL)]
  A --> S[(S3)]
  Q[Queue worker] --> D
```

The frontend and backend are independent apps that communicate only through the versioned REST API, described by one OpenAPI document (`backend/api/openapi.json`). Details: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Repository structure

```text
CyberCompass/
├── frontend/            Next.js app (own package.json, Dockerfile)
├── backend/             Go API (own go.mod, Dockerfile); shared JSON contracts in backend/contracts
├── infrastructure/      Docker support files and the AWS configuration
├── docs/                Architecture, schema, API, design system, roadmap, the migration plan
├── docker-compose.yml   Local environment: mysql, mailpit, api (worker and scheduler return in F8 Phases 2 and 6)
└── .env.example         Compose variables
```

## Getting started

### Prerequisites

- **Docker Desktop.** Go, MySQL and Mailpit all run in containers, so nothing backend-related is installed on your machine.
- Node.js 22 or newer, only if you want to run frontend tests or the dev server outside Docker.

### First run

```bash
cp .env.example .env                       # compose variables: DB credentials, ports
cp backend/.env.example backend/.env       # API settings (DB_PASSWORD must match .env)
cp frontend/.env.example frontend/.env.local

docker compose up -d --build               # mysql, mailpit, api (built and reloaded by air)
docker compose exec api cybercompass migrate
```

The first start downloads the Go modules and builds the binary, which takes a minute or two. The `api` container rebuilds and restarts the server whenever a Go, SQL, YAML or JSON file changes. `docker compose exec api cybercompass <command>` always runs the current source.

Content import, the demo accounts (`demo@cybercompass.test`, `admin@cybercompass.test`, passwords from `DEMO_USER_PASSWORD` and `DEMO_ADMIN_PASSWORD` in `backend/.env`) and `cybercompass:make-admin` return in F8 Phases 1 and 2.

Then start the frontend on your machine. Hot reload inside Docker is unreliable on Windows and macOS (see ARCHITECTURE.md D13):

```bash
cd frontend && npm install && npm run dev      # http://localhost:3000
```

To run the frontend in Docker as well, for example to test the container, use `docker compose --profile web up -d`.

| URL | What |
|---|---|
| http://localhost:3000 | Web app (run `npm run dev` in `frontend/`, see below). `/status` shows live API and database status. |
| http://localhost:8000/api/v1/health | API health |
| http://localhost:8000/docs/api | OpenAPI documentation (not in production) |
| http://localhost:8025 | Mailpit, which catches outgoing email such as password resets and notification emails |

### Everyday commands

| Task | Command |
|---|---|
| Backend tests (`go test`, a MySQL database per package) | `docker compose exec api go test ./...` |
| Backend generated code (oapi-codegen, the OpenAPI bundle) | `docker compose exec api go generate ./...` |
| Backend lint (golangci-lint with depguard) | `docker run --rm -v "$PWD/backend:/src" -w /src golangci/golangci-lint:v2.15.0 golangci-lint run ./...` |
| Backend commands | `docker compose exec api cybercompass <command>` (`cybercompass help` lists them) |
| Frontend API types (after a contract change) | `cd frontend && npm run api:types` |
| Frontend tests | `cd frontend && npm test` |
| Frontend checks | `npm run typecheck` and `npm run lint` |
| After changing frontend dependencies on Windows | `npm run lock:linux` (keeps `package-lock.json` installable on Linux) |
| End-to-end tests (Playwright, Edge) | `cd frontend && npm run e2e` with the Docker stack up; the whole suite is expected to pass |
| Logs | `docker compose logs -f api` |

### Production images

```bash
docker build --target production -t cybercompass-api backend
docker build --target production --build-arg NEXT_PUBLIC_API_URL=https://api.example.com -t cybercompass-web frontend
```

The API image is a static Go binary on distroless (no shell; the container health check is `cybercompass healthcheck`). Migrations never run on container start. Every production variable is listed in `backend/.env.production.example` and `frontend/.env.production.example`. The release command, the worker and the scheduler return with their F8 phases.

**Run the production images locally** (beside the development stack; SeaweedFS stands in for S3, Mailpit for SES):

```bash
export PROD_INTERNAL_API_TOKEN="$(openssl rand -hex 24)" PROD_S3_SECRET="$(openssl rand -hex 16)"
docker compose -f docker-compose.prod.yml up -d --build
docker compose -f docker-compose.prod.yml exec api cybercompass migrate
# app http://localhost:3100, API http://localhost:8100, mail http://localhost:8125
```

## Principles

1. **Honest personalization.** The roadmap comes from a rule-based engine using assessment scores and career requirements. The product does not call this AI; the rules are in [ARCHITECTURE.md](docs/ARCHITECTURE.md) §6.
2. **Content is data.** Roadmaps, lessons, exercises and labs live in the database, loaded from YAML in `backend/content/`. UI components never hardcode them.
3. **One contract.** The frontend talks to the backend only through the versioned REST API (`/api/v1`) described in [API_SPECIFICATION.md](docs/API_SPECIFICATION.md).
4. **Safe labs.** Labs are deterministic simulations run on the server (D28): each action goes to a Go engine working on the attempt's stored state in memory, and the browser only draws. No process, file or network is touched.
5. **Designed, not generated.** The UI follows [DESIGN_SYSTEM.md](docs/DESIGN_SYSTEM.md).

Out of scope: real sandboxed VMs or containers for labs (the architecture leaves room for them), payments, social features, and LLM-generated content or recommendations.

## Documentation

- [Architecture and key decisions](docs/ARCHITECTURE.md)
- [Database schema (ERD)](docs/DATABASE_SCHEMA.md)
- [API specification](docs/API_SPECIFICATION.md). The generated OpenAPI is at `/docs/api` when running locally.
- [Design system](docs/DESIGN_SYSTEM.md)
- [Implementation roadmap](docs/IMPLEMENTATION_ROADMAP.md)

## AWS deployment

ECS Fargate services for `web`, `api` and `worker` (the queue worker and the scheduler in one task) behind an Application Load Balancer, with RDS MySQL, a private S3 bucket and CloudFront, SES, Secrets Manager and CloudWatch; about $125 a month awake and $38 asleep. The layout and its decisions: [ARCHITECTURE.md §8](docs/ARCHITECTURE.md#8-deployment-architecture-aws). The step-by-step guide, with every AWS CLI command and what it costs: [docs/DEPLOYMENT_AWS.md](docs/DEPLOYMENT_AWS.md), using the templates and scripts in [infrastructure/aws/](infrastructure/aws/). The guide is written and checked locally; the owner runs the deployment on their own schedule (it has not been run yet).

## Contributors

_To be added._

## License

_To be decided by the project team._
