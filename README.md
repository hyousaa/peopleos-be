# PeopleOS — Code Repository

Code for the PeopleOS R1 (MVP) demo build. Documents are kept in separate repositories and cited here, never copied:

- Planning (DPP): [hyousaa/peopleos-dpp](https://github.com/hyousaa/peopleos-dpp), pinned in the engineering Intake Manifest.
- Engineering delivery (SDF): [hyousaa/peopleos-sdf](https://github.com/hyousaa/peopleos-sdf).

## Status

Baseline repository created 2026-12-07. Work items come from the SDF [Implementation Plan](https://github.com/hyousaa/peopleos-sdf/blob/main/03-implementation-plan.md). WI-001 (repository, build and automated checks baseline) is the next work item.

## Layout (from the SDF Baseline Setup Record §1)

```
backend/   cmd, internal/platform, internal/modules, migrations, tests
frontend/  src/app, features, components, api
```

Neither folder exists yet; WI-001 creates them.

## Prerequisites

Go 1.22+, Node 20+, Docker + Docker Compose, `golangci-lint@2.15.0` (pinned via `mise`), `psql` client. Full setup steps are in the SDF Baseline Setup Record §3.

## Licence

Documents CC BY 4.0, scripts MIT, application code follows the same terms unless a file states otherwise.
