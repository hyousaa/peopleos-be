# PeopleOS — Backend

Go backend for the PeopleOS R1 (MVP) demo build. Documents are kept in separate repositories and cited here, never copied:

- Planning (DPP): [hyousaa/peopleos-dpp](https://github.com/hyousaa/peopleos-dpp), pinned in the engineering Intake Manifest.
- Engineering delivery (SDF): [hyousaa/peopleos-sdf](https://github.com/hyousaa/peopleos-sdf).
- Frontend: [hyousaa/peopleos-fe](https://github.com/hyousaa/peopleos-fe), a separate repository by ADR-0006.

## Status

Foundation is implemented locally on five branches: `wi-001-baseline`, `wi-002-schema`, `wi-003-auth`, `wi-004-rbac` and `wi-014-isolation`. The branches have not been pushed or merged, so the SDF Implementation Plan still shows these work items as `planned`. `make check` passes locally: build, unit tests, integration tests, isolation tests, lint, vulnerability scan and secret scan.

Work items WI-005 onward are blocked by the DPP M3-exit review (DEC-013).

## Layout

The repository root is the Go module `github.com/hyousaa/peopleos-be`:

```
cmd/                 api, migrate, seed
internal/app/        composition root, middleware, route inventory
internal/platform/   config, database, httpx, logging, clock, ids, password, requestctx
internal/shared/     shared error type
internal/modules/    identity, authorization, audit (domain, port, usecase, adapter)
migrations/          goose migrations 0001 through 0006
tests/               integration and tenant isolation suites
```

Each module follows the Clean Architecture dependency rule in ADR-0006: dependencies point inward, and `internal/app` is the only place that knows more than one module.

## Prerequisites

Go 1.26+, Docker + Docker Compose, `golangci-lint@2.15.0` (pinned via `mise`), `psql` client.

## Running locally

```bash
cp .env.example .env
# set DATABASE_URL and SEED_PASSWORD in .env
docker compose up -d db
go run ./cmd/migrate up
SEED_PASSWORD='...' go run ./cmd/seed
make check
```

## Licence

Documents CC BY 4.0, scripts MIT, application code follows the same terms unless a file states otherwise.
