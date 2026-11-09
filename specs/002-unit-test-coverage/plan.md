# Implementation Plan: Testes Unitários e Portão de Cobertura (Constituição III)

**Branch**: `002-unit-test-coverage` | **Date**: 2026-11-08 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/002-unit-test-coverage/spec.md`

## Summary

Adicionar a primeira suíte de testes unitários do projeto, priorizando as regras
de negócio internas da camada de serviço (FR-002, US1) e validando nas
fronteiras apenas contratos de envio de dados e condicionais de tratativa de
erros (FR-003, US2), com portão de cobertura ≥ 80% sobre a base definida —
projeto inteiro exceto bootstrap (`main.go`), mapeamento de rotas (`routes/`) e
carga de configuração (`config/`) (clarificações Q1/Q3). Abordagem: testes com
a biblioteca padrão da linguagem, dublês nas fronteiras externas (banco via
falso de driver SQL, Ollama via falso injetado e servidor HTTP local de teste)
através de interfaces estreitas mínimas exigidas pelo Princípio III, sem
alterar comportamento observável da API (FR-010); defeitos descobertos são
reportados, não corrigidos (FR-007). Documentação durável em `docs/testes.md`
com listas de regras/contratos e instruções de medição (FR-008/FR-011,
clarificação Q4).

## Technical Context

**Language/Version**: Go 1.21 (module `kpi-requirement-generator`); suíte em
`_test.go` com identificadores em inglês, mensagens human-facing em PT-BR
(FR-009)

**Primary Dependencies**: existentes e inalterados (gorilla/mux,
go-sql-driver/mysql, godotenv); nova dependência **somente de teste**:
`github.com/DATA-DOG/go-sqlmock` (falso de driver SQL) + stdlib
`testing`/`net/http/httptest`

**Storage**: MySQL 8.x, banco `restmetas` — **nunca acessado pelos testes**;
fronteira de banco faked via sqlmock injetado em `database.DB{Conn}` (FR-004)

**Testing**: `go test` (stdlib) + `go tool cover` com `-coverpkg` explícito
excluindo `main`, `routes`, `config` (base da cobertura, clarificações Q1/Q3);
meta ≥ 80% (FR-001)

**Target Platform**: Linux (servidor local `:8080` apenas em execução real);
suíte deve rodar em máquina de dev antiga (Ubuntu, 24 GB RAM) sem MySQL nem
Ollama ativos (FR-005)

**Project Type**: Web-service (REST) — feature de testes + refatoração mínima
de isolação (interfaces estreitas) sem mudança de contrato externo

**Performance Goals**: suíte completa < 60 s na máquina de dev, sem I/O de
rede externa nem esperas fixas longas (testes assíncronos coordenados por
canais, com timeout de segurança)

**Constraints**: PT-BR obrigatório (constituição VI); cobertura ≥ 80% é gate
de conclusão (FR-001/FR-006); nenhum teste pode exigir servidor vivo
(FR-004/FR-005); comportamento atual preservado — defeitos só reportados
(FR-007); zero mudança em endpoints, payloads, DDL, coleção Postman (FR-010)

**Scale/Scope**: ~1.250 LOC de produção em 7 arquivos (handlers, service,
database, models, ollama, routes, config + main); 5 endpoints; suíte nova em
4 pacotes testáveis (`handlers`, `service`, `database`, `ollama`); base de
cobertura = esses 4 pacotes + `models` (sem função cobrir — sem impacto no
denominador); artefatos da feature apenas em `specs/002-unit-test-coverage/`
e `docs/testes.md`

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| # | Princípio (constitution v1.1.0) | Status | Evidência no plano |
|---|----------------------------------|--------|--------------------|
| I | Endpoint-Driven Contracts | PASS | Nenhum endpoint/payload alterado (FR-010); testes de fronteira fixam o contrato atual (status 200/304/400/404/500 + corpo) em `contracts/boundary-contracts.md`; `scripts/postman_collection.json` intacto |
| II | Data Integrity & Schema Discipline | PASS | Nenhum SQL de produção alterado; parâmetros `?` preservados; DDL (`scripts/schema.sql`) intacto; testes usam falso de driver, nunca string-concatenado SQL em produção |
| III | Test-First with Coverage Gate (80%) | PASS | Esta feature É o cumprimento do princípio: suíte nova, gate ≥ 80% mensurável (FR-001), fronteiras externas isoladas atrás de interfaces estreitas (`RequirementGenerator`, `KPIProvider`) e falso de driver SQL — tudo fakeável sem servidor vivo |
| IV | Documentation-in-Change | PASS | `docs/testes.md` (FR-008: instruções de execução/medição + exclusões; FR-011: listas de regras e contratos) entregue na mesma mudança |
| V | Ollama Integration Resilience | PASS | Testes do cliente Ollama via `httptest` cobrem status ≠ 200, resposta malformada e falha de rede → erro controlado (US2.8); serviço de geração faked — suíte nunca depende de Ollama; sem chamadas paralelas ilimitadas nos testes |
| VI | PT-BR Localization & Communication | PASS | Mensagens de falha dos testes e saídas human-facing em PT-BR; identificadores de teste em inglês (convenção Go); asserções reproduzem mensagens PT-BR da API |

**Gate result**: PASS — nenhuma violação; Complexity Tracking vazio.

**Re-check após Phase 1**: PASS — artifacts de design (research, data-model,
contracts, quickstart) em PT-BR; interfaces estreitas adicionadas não alteram
comportamento observável (adaptadores naturais: `*ollama.Client` e
`*service.KPIService` já satisfazem as interfaces); contrato de fronteira
paritário com `handlers/kpi_handler.go`.

## Project Structure

### Documentation (this feature)

```text
specs/002-unit-test-coverage/
├── plan.md              # Este arquivo (/speckit.plan)
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── contracts/           # Phase 1 output
│   └── boundary-contracts.md
├── checklists/
│   └── requirements.md  # Checklist de qualidade do spec (já existente)
└── tasks.md             # Phase 2 output (/speckit.tasks — NÃO criado por /speckit.plan)
```

### Source Code (repository root)

```text
handlers/
├── kpi_handler.go               # inalterado em comportamento; campo vira interface estreita KPIProvider
└── kpi_handler_test.go          # NOVO — fronteira: contratos de dados + condicionais de erro

service/
├── kpi_service.go               # inalterado em comportamento; gerador vira interface estreita RequirementGenerator
├── kpi_service_test.go          # NOVO — P1: regras de negócio (transação, rollback, parse, orquestração)
└── fakes_test.go                # NOVO (se necessário) — dublês de gerador e leituras

database/
├── db.go                        # inalterado (NEWDB/queries preservados)
└── db_test.go                   # NOVO — métodos de persistência com sqlmock (sem MySQL vivo)

ollama/
├── client.go                    # inalterado; satisfaz RequirementGenerator
└── client_test.go               # NOVO — contrato de requisição/resposta e condicionais de erro via httptest

models/                          # sem funções; sem teste dedicado (sem impacto no denominador)
main.go                          # EXCLUÍDO da base de cobertura (bootstrap — clarificação Q1)
routes/                          # EXCLUÍDO da base (mapeamento de rotas — clarificação Q3)
config/                          # EXCLUÍDO da base (carga de configuração — clarificação Q1)

docs/
└── testes.md                    # NOVO — FR-008/FR-011: como rodar/medir + listas de regras e contratos
```

**Structure Decision**: testes `_test.go` colocados junto aos pacotes de
produção (convenção Go — nenhum diretório `tests/`); cobertura medida só nos
pacotes incluídos (`handlers`, `service`, `database`, `models`, `ollama`) via
`-coverpkg` explícito; exclusões de bootstrap/rotas/config conforme
clarificações Q1 e Q3; documentação durável em `docs/testes.md` (Q4).

## Complexity Tracking

> **Fill ONLY if Constitution Check has violations that must be justified**

Nenhuma violação — tabela vazia.
