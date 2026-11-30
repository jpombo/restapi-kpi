<!--
Sync Impact Report
- Version change: 1.0.0 → 1.1.0 (MINOR: new principle added)
- Modified principles: none (I–V unchanged)
- Added sections:
  - Principle VI: PT-BR Localization & Communication
- Removed sections: none
- Follow-up TODOs: none
-->

# restapi-kpi Constitution

## Core Principles

### I. Endpoint-Driven Contracts (NON-NEGOTIABLE)

Every capability is exposed exclusively through documented HTTP endpoints; no
alternative entry points (ad-hoc scripts, direct CLI mutations) may write to the
base de dados.

- Request/response shapes MUST be defined in `models/` and validated in
  `handlers/` before any persistence or Ollama call occurs.
- Endpoint additions or payload changes MUST update `scripts/postman_collection.json`
  in the same change, so the collection remains the executable contract.
- Handlers MUST NOT contain business logic; orchestration belongs in `service/`
  and persistence in `database/`.

Rationale: the project's purpose is to receive requests and feed a database;
an unstable contract breaks every downstream consumer.

### II. Data Integrity & Schema Discipline (NON-NEGOTIABLE)

All MySQL persistence goes through `go-sql-driver/mysql` with parameterized
queries; string-concatenated SQL is forbidden.

- Schema changes MUST update `scripts/schema.sql` (DDL) in the same commit as
  the code that depends on them; code MUST NOT assume columns or tables absent
  from the DDL script.
- Migrations/DDL MUST remain idempotent (`CREATE DATABASE IF NOT EXISTS`,
  `CREATE TABLE IF NOT EXISTS` or equivalent) so the PoC environment can be
  rebuilt from scratch.
- Secrets (DB credentials, Ollama endpoints) MUST live in environment
  variables loaded via `godotenv`, never in source or in `scripts/`.

Rationale: the DDL script is the source of truth for the `restmetas` schema;
divergence between code and DDL silently corrupts the base.

### III. Test-First with Coverage Gate (NON-NEGOTIABLE)

PoC status does NOT waive testing: the project MUST maintain a minimum of 80%
test coverage.

- New behavior MUST come with tests that fail before the implementation is
  added (red-green where practical).
- Coverage MUST be measured before considering a change complete; anything
  below 80% blocks completion.
- External boundaries (MySQL, Ollama) MUST be isolated behind narrow
  interfaces so they can be faked in unit tests without a live server.

Rationale: without tests today, 80% coverage is the only objective signal that
refactoring does not break the ingestion pipeline.

### IV. Documentation-in-Change (NON-NEGOTIABLE)

Every change MUST ship its documentation in the same change; documentation is
part of the definition of done, not a follow-up.

- New or changed endpoints MUST be documented (purpose, payload, response,
  error cases) and reflected in `scripts/postman_collection.json`.
- `scripts/schema.sql` MUST remain the canonical, commented DDL reference.
- README/architecture notes MUST be updated whenever wiring, configuration
  (env vars), or external dependencies (MySQL, Ollama) change.

Rationale: the PoC has no docs today; deferring documentation guarantees it
will never be written.

### V. Ollama Integration Resilience & Resource Awareness

All Ollama usage MUST be confined to `ollama/client.go` behind explicit
timeouts and error handling; call sites MUST tolerate Ollama being slow,
unavailable, or CPU-saturated.

- Ollama requests MUST have bounded timeouts and MUST NOT be issued in
  unbounded parallel (the dev machine is an old Ubuntu box where Ollama alone
  saturates 100% CPU).
- Failure or slowness of Ollama MUST result in a controlled HTTP error, never
  a hung request or a partially written database row.
- Processing MUST remain idempotent or clearly rejected on retry so
  CPU-starved retries do not duplicate data.

Rationale: the hardware constraint makes Ollama the most likely failure point;
the API must degrade predictably instead of exhausting the machine.

### VI. PT-BR Localization & Communication (NON-NEGOTIABLE)

The project MUST operate in Brazilian Portuguese locale and language.

- All human-facing communication MUST be in PT-BR: documentation, README,
  comments in `scripts/schema.sql`, Postman descriptions, commit messages,
  PR descriptions, and error messages returned by the API.
- Date/time values presented by the API, in scripts, and in documentation
  MUST follow PT-BR conventions (`dd/mm/yyyy`, 24-hour clock) and use the
  `America/Sao_Paulo` timezone.
- Monetary values MUST use the Brazilian Real format (`R$`, comma as decimal
  separator, dot as thousands separator, e.g. `R$ 1.234,56`) wherever they
  appear in responses, payloads, and docs.
- Code identifiers (package, function, variable names) remain in English per
  Go convention; only communication and rendered values are PT-BR.

Rationale: the domain, stakeholders, and base de dados are PT-BR; mixed
locales silently corrupt dates and currency in KPI calculations.

## Additional Constraints: Technology Stack & Environment

- Language/runtime: Go 1.21 (`kpi-requirement-generator` module).
- HTTP routing: `gorilla/mux`; configuration: `godotenv`.
- Database: MySQL 8.x, database `restmetas`, driver `go-sql-driver/mysql`.
  Local validation: `mysql -u restkpi -p < scripts/schema.sql`.
- AI processing: Ollama, reachable only through `ollama/client.go`.
- Layering: `routes/` → `handlers/` → `service/` → `database/`, with
  `models/` shared as plain structs; no layer may skip the one below it.
- Development hardware: old Ubuntu machine (SSD/HDD, 24 GB RAM). Feature work
  MUST remain buildable and testable without Ollama running; never add
  tooling or workflows that assume free CPU headroom.
- Validation artifacts live in `scripts/` (DDL + Postman collection) and MUST
  be kept executable as-is.

## Development Workflow & Quality Gates

- Work happens on branches merged through the existing flow
  (`feature/*` → `dev` → `main` via pull requests); direct pushes to `main`
  are not allowed.
- A change is complete only when ALL gates pass:
  1. `go build ./...` and `go vet ./...` succeed.
  2. Tests pass and coverage is ≥ 80%.
  3. `scripts/schema.sql` matches any persistence change.
  4. `scripts/postman_collection.json` matches any endpoint change.
  5. Required documentation for the change is written.
- Review MUST verify constitution compliance (layering, parameterized SQL,
  timeouts on Ollama, coverage, docs) before approval.
- Configuration MUST be re-derivable from docs: a fresh clone plus
  `scripts/schema.sql` and the documented env vars MUST yield a running
  service.

## Governance

- This constitution supersedes all other practices for this repository;
  conflicting conventions MUST be resolved in favor of this document.
- Amendments MUST be proposed as a PR modifying this file, stating the
  rationale and the migration impact on existing code and scripts, and MUST
  receive explicit approval before merge.
- Versioning policy (semantic): MAJOR for removal/redefinition of existing
  principles, MINOR for new principles or materially expanded guidance,
  PATCH for clarifications and wording fixes.
- Compliance review: every PR description MUST confirm which quality gates
  were run; reviewers MUST reject changes that lower coverage below 80%,
  leave `scripts/` out of sync, or omit required documentation.
- Runtime development guidance belongs in the README/docs referenced above;
  this file states rules, not procedures.

**Version**: 1.1.0 | **Ratified**: 2026-11-08 | **Last Amended**: 2026-11-08
