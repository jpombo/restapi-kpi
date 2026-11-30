# Implementation Plan: Simplificação da Estrutura do Banco de Dados

**Branch**: `005-simplify-db-schema` | **Date**: 20/11/2026 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/005-simplify-db-schema/spec.md`

## Summary

Remover as tabelas de catálogo `tipo_requisito` e `categoria_nao_funcional`, eliminando FKs de `requisito_kpi`; a coluna de tipo vira `tipo_requisito` (domínio textual `TECNICO`|`NAO_FUNCIONAL`) e a categoria vira `categoria` (nomes do catálogo antigo, ex.: `Seguranca`). Em `meta`, remover a coluna `ano` (identidade única só com `kpi_id`+`periodo_referencia`) e restringir `tipo_meta_realizado` ao domínio `META_PERCENTUAL`|`META_NUMERICA`|`META_LOGICA`. Remover `status`/`criado_por` de `requisito_kpi`. Valores fora do domínio são **normalizados** antes da gravação; o realinhamento do ano em `periodo_referencia` (FR-008a, sem coluna `ano`) permanece. Abordagem: DDL idempotente em `scripts/schema.sql` + ajuste de models/queries/service/tests/docs no mesmo change (Constituições II–IV).

## Technical Context

**Language/Version**: Go 1.21 (`kpi-requirement-generator`)

**Primary Dependencies**: gorilla/mux, godotenv, go-sql-driver/mysql, DATA-DOG/go-sqlmock

**Storage**: MySQL 8.x database `restmetas` — DDL canônico `scripts/schema.sql` (recriação PoC, sem migração incremental)

**Testing**: `go test` (`-count=1`, `-race`), cobertura ≥ 80% (Constituição III)

**Target Platform**: Linux server (Ubuntu antigo, 24 GB RAM)

**Project Type**: web-service (API REST + pipeline assíncrono com Ollama)

**Performance Goals**: sem metas novas de latência — preservar comportamento atual do pipeline

**Constraints**: SQL parametrizado; Ollama só em `ollama/client.go` com timeout; docs/Postman no mesmo change; PT-BR em comunicação

**Scale/Scope**: PoC — recriar schema do zero; ~15 FRs (FR-001–FR-014 + FR-008a); toca `scripts/schema.sql`, `models/`, `database/`, `service/`, `handlers/` (mapeamento), docs e testes; **sem novos endpoints**

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Gate | Status | Evidência no design |
|------|--------|---------------------|
| I. Endpoint-Driven Contracts | PASS | Sem novos endpoints; `MetaResponse` perde `ano` → `docs/endpoints.md` + `scripts/postman_collection.json` no mesmo change; shapes em `models/` |
| II. Data Integrity & Schema Discipline | PASS | `scripts/schema.sql` é fonte da verdade; DDL idempotente (DROP/CREATE das transacionais + DROP dos catálogos); SQL parametrizado |
| III. Test-First ≥ 80% | PASS | Cobertura atual ≥ 80% nos pacotes afetados; testes novos de normalização, domínios e identidade de meta sem `ano` |
| IV. Documentation-in-Change | PASS | `docs/dados.md`, `docs/endpoints.md`, `docs/arquitetura.md`, `docs/testes.md`, `README.md` + Postman no mesmo change |
| V. Ollama Resilience | PASS | Prompt de metas sem campo `ano`; normalização após resposta (não falha a etapa); sem paralelismo novo |
| VI. PT-BR | PASS | Comentários DDL, docs, mensagens e commit em PT-BR; valores de domínio conforme clarificações |
| Stack/ambiente | PASS | Sem nova dependência; sem tooling pesado; testes sem Ollama |

**Re-check pós-design (Phase 1)**: **PASS** — data-model/contracts/quickstart não introduzem violações; normalização é função pura testável sem MySQL/Ollama.

## Project Structure

### Documentation (this feature)

```text
specs/005-simplify-db-schema/
├── plan.md              # Este arquivo
├── research.md          # Phase 0
├── data-model.md        # Phase 1
├── quickstart.md        # Phase 1
├── contracts/           # Phase 1
│   └── kpi-api.md
└── tasks.md             # Phase 2 (/speckit.tasks — não criado aqui)
```

### Source Code (repository root)

```text
scripts/
├── schema.sql           # DDL canônico (DROP catálogos; meta/requisito_kpi novos)
├── reset.sql            # comentário de catálogos preservados → ajustar
├── postman_collection.json  # asserts/examples sem `ano` em metas
└── Modelfile            # alinhar categorias pedidas ao domínio do catálogo antigo (T015; normalização em T004 permanece obrigatória)

models/models.go         # Meta −Ano; RequisitoKPI: TipoRequisito string, Categoria *string, −Status −CriadoPor
models/models_test.go
database/db.go           # SELECT/INSERT sem colunas removidas; sem JOIN de catálogo; sem lookup por nome
database/db_test.go
service/kpi_service.go   # converterRequisitos sem lookup; persistir sem status/criado_por; normalização; ancorar só período
service/dedup.go         # chaveMeta só com periodo_referencia
service/normalizacao.go     # normalizarCategoria/normalizarTipoMeta (funções puras)
service/normalizacao_test.go
service/dedup_test.go
service/kpi_service_test.go
service/agent_test.go
handlers/kpi_handler.go  # convertToMetaResponses sem Ano
handlers/kpi_handler_test.go
docs/{dados,endpoints,arquitetura,testes}.md
README.md
```

**Structure Decision**: monorepo Go único (layering existente `routes/` → `handlers/` → `service/` → `database/` + `models/`); sem mudança de topologia.

## Complexity Tracking

Sem violações de constituição a justificar.
