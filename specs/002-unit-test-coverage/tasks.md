---

description: "Task list template for feature implementation"
---

# Tasks: Testes Unitários e Portão de Cobertura (Constituição III)

**Input**: Design documents from `/specs/002-unit-test-coverage/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md,
contracts/boundary-contracts.md, quickstart.md

**Tests**: INCLUÍDOS — testes são a entrega central desta feature (FR-002,
FR-003; usuário pediu explicitamente testes unitários). Cada fase de user
story contém tarefas de teste que devem passar antes do checkpoint.

**Organization**: Tarefas agrupadas por user story para implementação e
validação independentes.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Paralelizável (arquivos distintos, sem dependências em tarefas incompletas)
- **[Story]**: User story a que pertence (US1, US2, US3)
- Caminhos de arquivo exatos em cada descrição

## Path Conventions

- Testes colocados junto aos pacotes de produção (convenção Go, `_test.go`)
  — nenhum diretório `tests/`
- Pacotes incluídos na base de cobertura: `handlers/`, `service/`,
  `database/`, `models/`, `ollama/` (excluídos `main.go`, `routes/`,
  `config/` — clarificações Q1/Q3)
- Documentação durável: `docs/testes.md`
- Artefatos de processo: `specs/002-unit-test-coverage/`
- Código de produção: apenas refatoração mínima de interfaces estreitas
  (T003/T004), comportamento observável inalterado (FR-010)

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: dependência de teste e linha de base de compilação

- [X] T001 Add test-only dependency `github.com/DATA-DOG/go-sqlmock` by running `go get github.com/DATA-DOG/go-sqlmock@latest`, updating `go.mod` and `go.sum` (research D1)
- [X] T002 [P] Record build baseline by running `go build ./...` and `go vet ./...` and noting results in the PR notes (confirms zero drift before test work)

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: interfaces estreitas de isolação exigidas pelo Princípio III, das
quais TODAS as user stories dependem

**⚠️ CRITICAL**: Nenhum teste de história começa antes desta fase

- [X] T003 Define narrow interface `RequirementGenerator` with single method `GenerateRequirements(kpiJSON string) (string, error)` in `service/kpi_service.go`, changing the `KPIService` field and `NewKPIService` parameter from `*ollama.Client` to the interface (production wiring in `main.go` unchanged — `*ollama.Client` satisfies it naturally; research D2)
- [X] T004 [P] Define narrow interface `KPIProvider` with the 4 service methods used by handlers (`CreateKPIWithMetasAndGenerateRequirements`, `GetKPIWithMetas`, `GenerateRequirementsForExistingKPI`, `GetAllKPIs`) in `handlers/kpi_handler.go`, changing the `KPIHandler` field and `NewKPIHandler` parameter from `*service.KPIService` to the interface (production wiring in `main.go` unchanged — `*service.KPIService` satisfies it naturally; research D4)
- [X] T005 Verify foundation: run `go build ./...` and `go vet ./...` and confirm `main.go` diff is empty (FR-010 — no observable behavior change; depends on T003, T004)

**Checkpoint**: fundação pronta — US1, US2 e US3 podem iniciar

---

## Phase 3: User Story 1 - Regras de negócio internas cobertas por testes (Priority: P1) 🎯 MVP

**Goal**: exercitar por testes unitários as regras de negócio internas
(criação com transação/rollback, interpretação da resposta do Ollama,
persistência de requisitos, listagem, conversões, propagação de erros de
persistência) com banco e IA fakeados — catálogo `RN-01`…`RN-12`, `RN-14`

**Independent Test**: `go test ./service/... ./database/... -count=1` verde em
ambiente sem MySQL e sem Ollama (quickstart V5)

### Tests for User Story 1

> **NOTE**: os testes são a entrega; escrever primeiro e confirmar que passam
> contra o código atual. Falha = defeito → reportar, não corrigir (FR-007)

- [X] T006 [US1] Create test helpers: scripted fake `RequirementGenerator` with response/error control and blocking trigger for async scenarios, plus sqlmock factory wiring `database.DB{Conn: mock}` in `service/fakes_test.go` (research D2/D3/D6; depends on T001, T003)
- [X] T007 [US1] Write creation-flow tests in `service/kpi_service_test.go` covering RN-01 (indicador ausente → erro antes de qualquer escrita), RN-02 (falha em qualquer insert → rollback total), RN-03 (falha no commit → erro, sem sucesso), RN-04 (sucesso → `CompleteKPIResponse` com `success: true` e mensagem PT-BR), RN-05 (resposta retorna com gerador ainda bloqueado; erro do gerador não altera resposta) and RN-06 (falha ao reler indicador pós-commit → fallback "Indicador não encontrado", sucesso preservado), plus edge cases "lista de metas vazia" (criação prossegue sem metas) and "campos opcionais nulos" (sem panic, resposta montada) — RN-05 via channel-based blocking trigger per research D6, no `time.Sleep` (depends on T006)
- [X] T008 [US1] Write Ollama-response interpretation tests in `service/kpi_service_test.go` covering RN-07: JSON embutido em texto livre → requisitos decodificados; sem `{`/`}` → erro "resposta não contém JSON válido"; JSON inválido → erro de decodificação, nada salvo (depends on T006)
- [X] T009 [US1] Write requirements-persistence tests in `service/kpi_service_test.go` covering RN-08 (transação própria; falha em gravação → erro com código do requisito), RN-09 (categoria ausente → `sql.ErrNoRows` → FK nula, gravação prossegue) and RN-11 (`GenerateRequirementsForExistingKPI`: KPI inexistente → erro; falha de geração → erro; falha de gravação → erro) (depends on T006)
- [X] T010 [US1] Write list/conversion tests in `service/kpi_service_test.go` covering RN-10 (`GetAllKPIs` consulta apenas `ativo = TRUE` ordenado por `data_criacao DESC`, erro de leitura propagado) and RN-12 (`convertToMetaResponses` converte campo a campo) (depends on T006)
- [X] T011 [P] [US1] Write persistence-layer tests in `database/db_test.go` covering RN-14: `CreateKPI`, `CreateMeta`, `GetKPIByID`, `GetIndicadorByID`, `GetKPIWithIndicador`, `GetCategoriaNaoFuncionalID` (ErrNoRows → nil,nil), `SaveRequisito`, `SaveMeta` — queries parametrizadas asseridas via sqlmock e erro do driver propagado, nunca dados parciais (depends on T001)
- [X] T012 [US1] Run checkpoint `go test ./service/... ./database/... -count=1` and confirm all green with no external services running (quickstart V5)

**Checkpoint**: US1 totalmente testada e verificável de forma independente

---

## Phase 4: User Story 2 - Contratos e condicionais de erro nas fronteiras (Priority: P2)

**Goal**: testes de fronteira que validam APENAS contratos de envio de dados e
condicionais de tratativa de erros — handlers via falso `KPIProvider` e
cliente Ollama via `httptest` (FR-003, `contracts/boundary-contracts.md`)

**Independent Test**: `go test ./handlers/... ./ollama/... -count=1` verde sem
serviços externos (quickstart V4)

### Tests for User Story 2

- [X] T013 [US2] Create fake `KPIProvider` helper scripted per scenario (success payload or error) in `handlers/kpi_handler_test.go` (research D4; depends on T004)
- [X] T014 [US2] Write `POST /api/v1/kpis` contract tests in `handlers/kpi_handler_test.go` per `contracts/boundary-contracts.md` §1: JSON inválido/vazio → 400 (`JSON inválido: ...`); cada campo obrigatório ausente (`nome`, `indicador_id`, `tipo_meta`, `periodicidade`) → 400 nomeando o campo; falha de serviço → 304 (`Falha ao inserir dados: ...`); sucesso → 200 com forma de `CompleteKPIResponse` (`kpi`, `metas`, `success: true`, `message`); corpo com campos opcionais nulos (`descricao`, `formula_calculo`, valores de meta) → processado sem panic e contrato de resposta preservado (depends on T013)
- [X] T015 [US2] Write remaining endpoint contract tests in `handlers/kpi_handler_test.go` per `contracts/boundary-contracts.md` §2–§5: `GET /kpis` 200 `{success,data,count}` / 500; `GET /kpis/{id}` id não numérico → 400 `ID inválido` / não encontrado → 404 / sucesso → 200; `POST /kpis/{id}/generate-requirements` 400 / 304 (`Erro ao gerar requisitos: ...`) / 200 com forma esperada; `GET /health` 200 com `status`/`service` (depends on T013)
- [X] T016 [P] [US2] Write Ollama client contract tests in `ollama/client_test.go` using `httptest.NewServer` per `contracts/boundary-contracts.md` §6: requisição contém `model`, `prompt`, `stream`, `temperature: 0.3` com `Content-Type: application/json`; 200 + JSON válido → texto devolvido; status ≠ 200 → erro informando status; corpo malformado → erro de decodificação; conexão recusada → erro de chamada; tempo limite excedido (servidor `httptest` lento + cliente com timeout curto) → erro de timeout — sempre erro controlado, sem pânico/travamento (research D5; depends on T001)
- [X] T017 [US2] Run checkpoint `go test ./handlers/... ./ollama/... -count=1` and confirm all green (quickstart V4)

**Checkpoint**: US2 totalmente testada; US1 + US2 cobrem as fronteiras e o núcleo

---

## Phase 5: User Story 3 - Portão de cobertura mensurável e executável (Priority: P3)

**Goal**: portão ≥ 80% mensurável sobre a base definida + documentação
durável com instruções e listas (FR-001, FR-006, FR-008, FR-011)

**Independent Test**: comandos do quickstart V3 reportam `total ≥ 80.0%` sem
`main`/`routes`/`config` no perfil, e V6 encontra `docs/testes.md` completo

### Implementation for User Story 3

- [X] T018 [US3] Create `docs/testes.md` with execution instructions (prerequisites: sem MySQL/Ollama; `go test ./handlers/... ./service/... ./database/... ./models/... ./ollama/... -count=1`) and coverage measurement instructions (`-coverpkg=kpi-requirement-generator/handlers,kpi-requirement-generator/service,kpi-requirement-generator/database,kpi-requirement-generator/models,kpi-requirement-generator/ollama -coverprofile=coverage.out` + `go tool cover -func`), explicitly documenting the base exclusions `main` (bootstrap), `routes` (mapeamento de rotas), `config` (carga de configuração) per clarifications Q1/Q3 (FR-008; research D7/D8)
- [X] T019 [US3] Add the business-rules catalog `RN-01`…`RN-14` to `docs/testes.md`, each with success/failure scenarios and the exact `_test.go` function that covers it (FR-011, SC-003; content from `data-model.md` §2, depends on T018)
- [X] T020 [US3] Add the boundary contracts/conditionals list to `docs/testes.md`, mirroring `specs/002-unit-test-coverage/contracts/boundary-contracts.md` (FR-011, SC-004; depends on T018)
- [X] T021 [US3] Run the coverage gate command from T018, confirm `total ≥ 80.0%` and `grep -c 'main.go\|routes/\|config/' coverage.out` → `0`, and record the exact percentage in the PR notes (FR-001, FR-006, SC-001; depends on T012, T017, T018)
- [X] T022 [US3] If total < 80%, identify uncovered statements in included packages via `go tool cover -html=coverage.out` and add targeted tests in the corresponding `_test.go` files until ≥ 80% (SC-002 gate; depends on T021)

**Checkpoint**: portão mensurável atingido e documentado

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: validação ponta a ponta, conformidade e evidências

- [X] T023 [P] Run all quickstart validation scenarios V1–V7 in `specs/002-unit-test-coverage/quickstart.md` and fix any finding in the corresponding test/doc file (depends on T021, T022)
- [X] T024 [P] Verify FR-010 by running `git diff main...HEAD -- scripts/ README.md docs/endpoints.md docs/dados.md docs/arquitetura.md` and confirming zero changes to DDL, Postman collection and feature-001 documentation
- [X] T025 [P] Compile the FR-007 defect report: list every defect discovered by the tests (behavior preserved, not fixed) into the PR description draft — no code fixes unless indispensable for the test to exist (depends on T012, T017)
- [X] T026 Final quality gates: `go build ./...`, `go vet ./...`, full suite `go test ./handlers/... ./service/... ./database/... ./models/... ./ollama/... -count=1` green, and PT-BR spot-check of test failure messages/logs (FR-009) — all evidence recorded for the PR (depends on T023, T024, T025)

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: sem dependências — inicia imediatamente
- **Foundational (Phase 2)**: depende do Setup (T001) — BLOQUEIA todas as user stories
- **User Story 1 (Phase 3)**: depende do Foundational (T003/T005)
- **User Story 2 (Phase 4)**: depende do Foundational (T004/T005); independente da US1
- **User Story 3 (Phase 5)**: testes próprios exigem US1+US2 completas (T012, T017); criação do `docs/testes.md` (T018) pode começar após Foundational
- **Polish (Phase 6)**: depende de todas as stories desejadas

### User Story Dependencies

- **User Story 1 (P1)**: inicia após Foundational — sem dependência das demais stories
- **User Story 2 (P2)**: inicia após Foundational — independente da US1 (falso `KPIProvider` não toca o serviço)
- **User Story 3 (P3)**: T018–T020 independentes; T021–T022 dependem de US1+US2

### Within Each User Story

- Testes escritos e verdes antes do checkpoint da fase
- Helpers/fakes antes dos testes que os usam
- Mesmo arquivo `_test.go` → tarefas sequenciais (sem `[P]`)
- História completa antes da próxima prioridade (ou paralela se houver equipe)

### Parallel Opportunities

- T002 ∥ T001 (linha de base vs dependência)
- T003 ∥ T004 (arquivos distintos: `service/` vs `handlers/`)
- T011 ∥ T007–T010 (`database/db_test.go` vs `service/*_test.go`)
- T016 ∥ T014–T015 (`ollama/client_test.go` vs `handlers/*_test.go`)
- T023 ∥ T024 ∥ T025 (verificações de diff/quickstart/relatório)

---

## Parallel Example: User Story 1

```bash
# Tarefas paralelas da US1 (arquivos distintos):
Task: "Write persistence-layer tests in database/db_test.go"          # T011
Task: "Write creation-flow tests in service/kpi_service_test.go"      # T007 (após T006)

# Sequenciais no mesmo arquivo service/kpi_service_test.go:
# T006 → T007 → T008 → T009 → T010 → T012
```

## Parallel Example: User Story 2

```bash
# Tarefas paralelas da US2 (arquivos distintos):
Task: "Write Ollama client contract tests in ollama/client_test.go"   # T016
Task: "Write POST /api/v1/kpis contract tests in handlers/kpi_handler_test.go"  # T014 (após T013)

# Sequenciais em handlers/kpi_handler_test.go:
# T013 → T014 → T015 → T017
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Completar Phase 1: Setup
2. Completar Phase 2: Foundational (CRITICAL — bloqueia todas as stories)
3. Completar Phase 3: User Story 1
4. **PARAR e VALIDAR**: `go test ./service/... ./database/... -count=1` verde sem serviços externos (V5)
5. Demo/entrega parcial se desejado

### Incremental Delivery

1. Setup + Foundational → fundação pronta
2. Adicionar US1 → testar independentemente → demo (MVP!)
3. Adicionar US2 → testar independentemente → demo
4. Adicionar US3 → portão ≥ 80% + documentação → mudança completa
5. Polish → quickstart V1–V7 → evidências do PR

### Parallel Team Strategy

Com múltiplos desenvolvedores:

1. Equipe completa Setup + Foundational juntos
2. Depois do Foundational:
   - Dev A: US1 (`service/`, `database/`)
   - Dev B: US2 (`handlers/`, `ollama/`)
   - Dev C: US3 parcial (`docs/testes.md`, T018–T020)
3. US1+US2 concluídas → T021–T022 (portão de cobertura) → Polish

---

## Notes

- [P] = arquivos distintos, sem dependências entre tarefas incompletas
- [Story] rastreia a tarefa à user story (US1/US2/US3)
- Cada story é completável e testável de forma independente
- Mensagens de teste em PT-BR, nomes de teste em inglês (FR-009)
- Defeitos descobertos → reporte no PR, nunca correção silenciosa (FR-007)
- Commit após cada tarefa ou grupo lógico
- Pare em qualquer checkpoint para validar a story independentemente
- Evitar: tarefas vagas, conflitos no mesmo arquivo entre stories, dependências cruzadas que quebram a independência
