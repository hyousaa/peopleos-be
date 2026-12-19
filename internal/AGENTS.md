# AGENTS.md — Backend internals

## Directory purpose

Holds the application code: composition in `app`, reusable infrastructure in `platform`, and business modules under `modules`. Each business module follows the Clean Architecture dependency rule from ADR-0006.

## Responsibilities

- Keep domain rules independent of Gin, pgx and HTTP.
- Define module boundaries through ports, not direct cross-module imports.
- Enforce tenancy, scope and transaction rules in the persistence layer.
- Keep the route inventory and isolation suite in sync with every new route.

## Module layout

```
internal/modules/<module>/
├── domain/     types, invariants, sentinel errors
├── port/       repository, reader and effect interfaces
├── usecase/    orchestration; opens transactions; calls the audit writer
└── adapter/
    ├── postgres/ repositories and SQL
    └── http/     handlers, DTOs, error mapping
```

Modules in use: `identity`, `authorization`, `audit`, `organization`, `employee`, `workflow`, `request`, `leave`, `notification`, `dashboard`, `telemetry`.

## Rules and constraints

1. `domain` must not import `port`, `usecase`, `adapter`, Gin or pgx.
2. `usecase` may depend on `domain` and `port`; it must not import an adapter.
3. Cross-module behaviour goes through a port and is wired in `internal/app`; do not import another module's usecase or repository directly.
4. Every query that touches tenant data filters by `tenant_id`. Raw SQL without the tenant predicate is a defect even if the handler checks permission.
5. Writes that change business state and their audit event share one `WithinTx`. Notifications and approval effects use the same transaction.
6. DTOs carry explicit `json` tags; slices are initialised with `make([]T, 0, n)` or `[]T{}` so the API never returns `null`.
7. Error mapping belongs in the HTTP adapter; use the existing sentinel errors and stable codes.
8. New routes must be added to the route inventory and the isolation test allow-list when public.
9. Integration tests run against real PostgreSQL through the shared harness; do not mock repositories for behaviour that depends on constraints or transactions.
10. Never weaken a check or skip a test to pass a build.

## Verification

- `go build ./...`
- `go test ./internal/... -count=1`
- `go test ./tests/integration/... -count=1`
- `go test ./tests/isolation/... -count=1`
- `golangci-lint run ./...`

Run from the repository root. Record the result in the SDF build record when it is evidence for a work item.
