# PeopleOS — Backend

[![check](https://github.com/hyousaa/peopleos-be/actions/workflows/ci.yml/badge.svg)](https://github.com/hyousaa/peopleos-be/actions/workflows/ci.yml)

Go backend for the PeopleOS R1 (MVP) demonstration build. Documents are kept in separate repositories and cited here, never copied:

- Planning (DPP): [hyousaa/peopleos-dpp](https://github.com/hyousaa/peopleos-dpp), pinned in the engineering Intake Manifest.
- Engineering delivery (SDF): [hyousaa/peopleos-sdf](https://github.com/hyousaa/peopleos-sdf), with the R1 [Build Record](https://github.com/hyousaa/peopleos-sdf/blob/main/06-build-record.md) (BLD-002) and [QE Handoff](https://github.com/hyousaa/peopleos-sdf/blob/main/07-qe-handoff-package.md).
- Frontend: [hyousaa/peopleos-fe](https://github.com/hyousaa/peopleos-fe), a separate repository by ADR-0006.

## Status

All 19 work items of R1 are integrated on `main`: auth and sessions, multi-tenant RBAC, organisation and employees, versioned workflow configuration, request submission with ordered approval and single-decision integrity, the leave ledger with reversal, employee change requests, notifications, audit read, dashboard, security limits, instrumentation and leave-type administration. The tag `v1.0.0` marks the demonstrated state.

The `check` workflow runs on every push and pull request: build, unit tests, integration tests, tenant isolation suite, lint, `govulncheck`, gitleaks, and an image build. A separate `e2e` job in the frontend repository runs the five demo journeys against this API.

## Demo

```bash
SEED_PASSWORD='choose-a-demo-password' make demo-container   # http://localhost:8080
SEED_PASSWORD='choose-a-demo-password' make demo-local       # http://localhost:4173
```

- `demo-container` builds runtime images from local artefacts (alpine/nginx, no Go or Node images) and starts the full compose stack.
- `demo-local` runs Postgres, the Go binaries and `vite preview`; it needs Go, Node and the sibling `peopleos-fe` checkout.

Sign in as `admin@acme.test`, `manager@acme.test` or `employee@acme.test`. See [DEMO.md](DEMO.md) for the five journeys, what to look for, and the known limits. Screenshots are in the [SDF assets](https://github.com/hyousaa/peopleos-sdf/tree/main/assets/screens).

## Layout

The repository root is the Go module `github.com/hyousaa/peopleos-be`:

```
cmd/                 api, migrate, seed
internal/app/        composition root, middleware, route inventory
internal/platform/   config, database, httpx, logging, clock, ids, password, requestctx, ratelimit, telemetry
internal/shared/     shared error type
internal/modules/    identity, authorization, audit, organization, employee, workflow, request, leave, notification, dashboard
migrations/          goose migrations 0001 through 0010
tests/               integration, tenant isolation, shared harness
perf/                Go performance smoke
scripts/             demo.sh, demo-container.sh, check-secrets.sh
```

Each module follows the Clean Architecture dependency rule in ADR-0006: dependencies point inward, and `internal/app` is the only place that knows more than one module.

## Prerequisites

Go 1.27.5+, Docker + Docker Compose, `golangci-lint@2.15.0` (pinned via `mise`), `psql` client. The patch version matters: older toolchains carry reachable standard-library advisories.

## Running locally

```bash
cp .env.example .env
# export ADMIN_DATABASE_URL (owner), DATABASE_URL (app role) and SEED_PASSWORD
docker compose up -d db
make migrate-up
DATABASE_URL="$ADMIN_DATABASE_URL" SEED_PASSWORD='...' go run ./cmd/seed
make check
```

The API connects as `peopleos_app`, which has no `UPDATE` or `DELETE` on `audit_logs` (ADR-0005, DEC-067). Migrations and seeding use the owner role in `ADMIN_DATABASE_URL`.

With the demo stack running, `make perf` runs the Go smoke for 60 s at 50 rps across four read endpoints and writes `/tmp/peopleos-perf.json`; it asserts p95 < 500 ms and under 1% errors. It is a baseline, not a capacity test.

## Limits

This is a demonstration release, not a production system: one host, no HA, no 24/7 support, no compliance certification, solo review (RISK-07), per-process rate limits and metrics. See the [Release Plan](https://github.com/hyousaa/peopleos-dpp/blob/main/09-release-ops/release-plan.md) for the recorded evidence and limits.

## Licence

Documents CC BY 4.0, scripts MIT, application code follows the same terms unless a file states otherwise.
