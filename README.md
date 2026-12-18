# PeopleOS — Backend

Go backend for the PeopleOS R1 (MVP) demo build. Documents are kept in separate repositories and cited here, never copied:

- Planning (DPP): [hyousaa/peopleos-dpp](https://github.com/hyousaa/peopleos-dpp), pinned in the engineering Intake Manifest.
- Engineering delivery (SDF): [hyousaa/peopleos-sdf](https://github.com/hyousaa/peopleos-sdf).
- Frontend: [hyousaa/peopleos-fe](https://github.com/hyousaa/peopleos-fe), a separate repository by ADR-0006.

## Status

Foundation (WI-001 – WI-004 and WI-014) is merged into `main` through PRs #1 – #5. The `check` workflow runs on every push and pull request: build, unit tests, integration tests, isolation tests, lint, `govulncheck` and gitleaks.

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

Go 1.27.5+, Docker + Docker Compose, `golangci-lint@2.15.0` (pinned via `mise`), `psql` client. The patch version matters: older toolchains carry reachable standard-library advisories.

## One-command demo

The full stack (Postgres, migrations, seed, API, web client) runs from this repository:

```bash
SEED_PASSWORD='choose-a-demo-password' docker compose up --build
```

Open `http://localhost:8080` and sign in as `admin@acme.test`, `manager@acme.test` or
`employee@acme.test` with the password you passed. `migrate` and `seed` run once before
the API starts, and the web container proxies `/api` to the API so the session cookie
stays same-origin. This is a demonstration environment, not a production deployment.
The container path is wired but not yet rehearsed end to end; the rehearsed one-command
path is `make demo-local` below.

### Rehearsed one-command path (no image builds)

```bash
SEED_PASSWORD='choose-a-demo-password' make demo-local
```

That starts Postgres from the compose file, builds and runs the Go binaries, seeds the
demo, builds the frontend and serves it with `vite preview` on `http://localhost:4173`,
proxying `/api` to the API on `:8080`. Requires Go, Node and the sibling `peopleos-fe`
checkout.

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
