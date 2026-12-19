# PeopleOS R1 — reviewer demo

Demonstration release, not a production deployment. The authoritative delivery evidence is the SDF QE Handoff Package and Build Record BLD-002.

## Run it

Native one-command (rehearsed, no Docker image builds for API/web):

```bash
SEED_PASSWORD='choose-a-demo-password' make demo-local   # http://localhost:4173
```

Container path (runtime images built from local artefacts):

```bash
SEED_PASSWORD='choose-a-demo-password' make demo-container   # http://localhost:8080
```

Both require a sibling `peopleos-fe` checkout. The native path needs Go and Node; the container path needs Docker with `alpine`, `nginx` and `postgres` images.

## Sign in

| User | Role | Use for |
|---|---|---|
| `admin@acme.test` | System Administrator + HR Administrator | workflow configuration, second approval step, audit |
| `manager@acme.test` | Department Manager | first approval step, dashboard queue |
| `employee@acme.test` | Employee | onboarding, change request, leave |

Password: the `SEED_PASSWORD` you passed. Two tenants are seeded; this demo uses `acme.test`.

## Five journeys and what to look for

1. **Three-role login** — sign in as each user; the rail and pending queue change with the role. A wrong password returns one generic error.
2. **Onboarding, two levels** — as employee, submit an onboarding request (`POST /api/v1/workflows/requests` with the Onboarding definition). As manager, open it from **Approvals** and approve step 1. As admin, approve step 2. The request becomes **Approved** and the timeline shows both decisions.
3. **Employee change** — as employee, open **Employees → your record → Request a change**, choose `full_name`. The name is unchanged until the manager approves it; the history then references the request.
4. **Leave** — as employee, request Mon–Fri on **Leave**; the Annual balance drops by exactly 5 after manager approval, and a second decision returns 409. Cancelling an approved leave writes a reversal, not an edit.
5. **Audit** — as admin, open **Audit**, filter `request.approved`, inspect one event: before/after, actor and request id. There is no edit or delete action.

Role administration is API-only in R1: the **Roles** screen is a read-only matrix, stated on the page.

## Where the evidence lives

- Backend CI, integration/isolation suites, `govulncheck`, gitleaks: `.github/workflows/ci.yml` and the latest run.
- Frontend check plus the five Playwright journeys: `.github/workflows/check.yml`, job `e2e`.
- Performance smoke: `go run perf/smoke.go -url http://localhost:8080 -password "$SEED_PASSWORD"`.
- Restore rehearsal and journey results: SDF `06-build-record.md` (BLD-002) and `07-qe-handoff-package.md`.

## Limits

Single host, no production environment, no 24/7 support, solo review (RISK-07), no accessibility conformance claim, per-process rate limits and metrics, and the container path is newer than the native one.
