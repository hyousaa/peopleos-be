# AGENTS.md — PeopleOS Backend

## Repository purpose

This repository is the Go API for PeopleOS R1, a demonstration HR operations and approval platform. It owns the HTTP contract implementation, domain behaviour, PostgreSQL schema, migrations and backend tests.

It does not own product scope, architecture decisions or UX design. Those live in the DPP (`peopleos-dpp`) and are cited by identifier. Delivery evidence lives in the SDF (`peopleos-sdf`); this repository contains only implementation.

## Architectural responsibilities

| This repository owns | This repository does not own |
|---|---|
| HTTP handlers, routing and middleware | API contract decisions (DPP `API-`) |
| Domain rules, transactions and persistence | Business rules and acceptance criteria (DPP `BR-`/`AC-`) |
| PostgreSQL schema and forward-only migrations | Data-model decisions (DPP data model) |
| Tenant and scope enforcement | Product or UI decisions |
| Integration, isolation and unit tests | Release approval and QE evidence (SDF) |

When the contract and the implementation disagree, the DPP wins. An unclear requirement becomes an `EQ-` in `peopleos-sdf/04-engineering-query-log.md`; it is never decided in code.

## Directory structure

```
cmd/                 api, migrate, seed entry points
internal/app/        composition root, middleware, route inventory
internal/platform/   config, database, httpx, logging, clock, ids, password, requestctx, ratelimit, telemetry
internal/shared/     shared error type
internal/modules/    identity, authorization, audit, organization, employee,
                     workflow, request, leave, notification, dashboard, telemetry
migrations/          goose migrations, forward-only
tests/               integration, tenant isolation, shared harness
perf/                Go performance smoke
scripts/             demo.sh, demo-container.sh, check-secrets.sh
```

Module rules are in [`internal/AGENTS.md`](internal/AGENTS.md).

## Important references

| Need | Read |
|---|---|
| API contract | DPP `05-architecture/api-specification.md` (`API-`) |
| Data model and constraints | DPP `05-architecture/data-model.md` |
| Architecture rules | DPP `05-architecture/adr.md` (ADR-0006, ADR-0003), `architecture-overview.md` |
| Business rules and criteria | DPP `03-requirements/business-rules.md`, `user-stories.md` |
| Work item under implementation | SDF `03-implementation-plan.md` (`WI-`) |
| Build and check commands | SDF `05-baseline-setup-record.md` |
| Current evidence | SDF `06-build-record.md` |
| Demo contract | [`DEMO.md`](DEMO.md) and `README.md` |

## Workflow navigation

1. Read the work item in the SDF and every DPP identifier it cites.
2. Read the affected module, its ports and existing tests before editing.
3. Implement the smallest change that satisfies the cited behaviour.
4. Add or update tests: unit for domain rules, integration for repositories and transactions, isolation for route registration.
5. Run `make test-unit`, `make test-integration`, `make test-isolation`, `make lint`; use `make check` before handing off.
6. Record results in the SDF build record, not in this repository's code comments.

## Engineering constraints

- Dependencies point inward: `domain` imports nothing from `port`, `usecase` or `adapter`; only `internal/app` composes modules.
- Tenant identity comes from the authenticated principal, never from a body or query parameter. Tenant filters belong in the SQL and in the scope readers, not only in middleware.
- Business writes and their audit rows share one transaction. Notifications are written in the same transaction as the change they describe.
- Authorisation checks alone are not enough for scoped resources: enforce employee scope (`tenant`, `department`, `own`) in queries and detail reads.
- Migrations are forward-only and additive; never edit an applied migration. The app role has no UPDATE/DELETE on audit tables.
- Return stable error codes (`FORBIDDEN`, `ROLE_IN_USE`, `WORKFLOW_RULE_UNRESOLVED`, …) and map domain errors in the HTTP adapter; do not leak internal errors.
- JSON payloads are lower snake_case; list fields return `[]`, never `null`.
- Do not hard-delete employees or audit rows. Do not store secrets or real personal data.
- Go version and dependency versions are pinned deliberately; an upgrade is its own change.

## Skills to use

Skills live in `~/.agents/skills/<name>/SKILL.md`. Load only the skill that matches the situation; these rows are required when the situation applies.

| Situation | Skill |
|---|---|
| Any behaviour change or bug fix that needs a test first | `test-driven-development` |
| A bug, failing test or unexpected behaviour | `systematic-debugging` |
| Before claiming work complete or merging | `verification-before-completion`, `code-review-and-quality` |
| Designing or changing an endpoint, DTO or module boundary | `api-and-interface-design` |
| Auth, tenant scoping, input handling, secrets or audit | `security-and-hardening` |
| Metrics, structured logging or event emission | `observability-and-instrumentation` |
| Verifying Go, Gin or pgx behaviour against official docs | `source-driven-development` |
| A performance change or NFR-driven work | `performance-optimization` |
| Recording an architecture decision | `documentation-and-adrs` |

Do not load every skill for one change. When none fits, follow the SDF work item and the repository standards; do not improvise product behaviour.

## Context loading strategy

1. Read this file.
2. For module work, read [`internal/AGENTS.md`](internal/AGENTS.md) and then only the affected module.
3. Read the DPP contract for the endpoints involved and the SDF work item.
4. Open the existing tests before adding new ones.
5. Run the narrowest relevant check first, then the full `make check`.

Do not read the whole repository or all migrations for a single endpoint change.
