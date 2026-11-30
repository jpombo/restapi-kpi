---

description: "Tasks — 006-kpi-tasks-ollama: Sugestão de Tarefas via Ollama a partir das Metas do KPI"
---

# Tasks: Sugestão de Tarefas via Ollama a partir das Metas do KPI

**Input**: Design documents from `/specs/006-kpi-tasks-ollama/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/kpi-tasks-api.md, quickstart.md

**Tests**: **Incluídos** — exigidos pela Constituição III (red-green, cobertura ≥ 80%) e pelo `plan.md` (Fase de estratégia de teste). Escrever e verificar FAIL antes da implementação.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3)
- Include exact file paths in descriptions

## Path Conventions

Single project (web-service Go) na raiz do repositório — `routes/`, `handlers/`, `service/`, `database/`, `models/`, `ollama/`, `scripts/`, `docs/` conforme `plan.md`.

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Baseline verde antes de qualquer mudança (repositório existente)

- [X] T001 Executar o baseline na raiz — `go build ./... && go vet ./... && go test -count=1 ./...` — e confirmar estado verde inicial (qualquer falha seguinte é da feature)

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Entidade `tarefa`, constantes de contrato e erros tipados que TODAS as user stories dependem

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T002 Adicionar a tabela `tarefa` em `scripts/schema.sql` — `DROP IF EXISTS tarefa` na ordem das FKs + `CREATE TABLE IF NOT EXISTS tarefa` com `kpi_id INT UNSIGNED NOT NULL` FK → `kpi(id)` `ON UPDATE CASCADE ON DELETE RESTRICT`, `titulo VARCHAR(255) NOT NULL`, `descricao VARCHAR(500) NOT NULL`, `data_criacao DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP`, `INDEX idx_tarefa_kpi (kpi_id)`, `UNIQUE KEY uq_tarefa_kpi_descricao (kpi_id, descricao)` (data-model.md §Tabela `tarefa`; research R8)
- [X] T003 [P] Criar structs e constantes em `models/models.go` — `Tarefa`, `TaskResponse` (`id`, `titulo`, `descricao`, `data_criacao`), `GerarTarefasResponse` (`success`, `message`, `trabalho_id`, `kpi_id`, `status`), constantes `StatusGerandoTarefas = "GERANDO_TAREFAS"` e `TrabalhoTipoTarefa = "TAREFA"` — com testes em `models/models_test.go`
- [X] T004 [P] Adicionar erros tipados PT-BR em `service/errors.go` — `ErrTarefasJaGeradas` ("Tarefas já geradas para este KPI"), `ErrSemMetasParaTarefas` ("KPI possui problemas: nenhuma meta registrada para geração de tarefas"), `ErrResetBloqueadoPorTarefas` ("Não é possível resetar metas: o KPI possui tarefas geradas") (contracts §3/§5; research R6)
- [X] T005 [P] Escrever testes red (sqlmock) dos helpers de tarefa em `database/db_test.go` — inserção atômica (commit/rollback), listagem por KPI, `EXISTS` da trava, violação de `uq_tarefa_kpi_descricao`
- [X] T006 Implementar helpers de persistência em `database/db.go` — `InserirTarefasTx` (transação única: todas ou nenhuma), `ListarTarefasPorKPI`, `ExisteTarefaPorKPI`, queries parametrizadas (depende de T002, T005)

**Checkpoint**: Fundação pronta — as user stories podem iniciar

---

## Phase 3: User Story 1 - Gerar tarefas de um KPI sob demanda (Priority: P1) 🎯 MVP

**Goal**: Endpoint `POST /api/v1/kpis/{id}/generate-tasks` aceita, transita `GERANDO_TAREFAS` → `PROCESSADO`, persiste tarefas do Ollama sem duplicatas, com 409s de pré-condição e falha sem dados parciais

**Independent Test**: KPI processado com metas → chamada retorna ack 200 imediato com `GERANDO_TAREFAS`; após o agente, `PROCESSADO` + tarefas gravadas; rechamada → 409 trava; KPI sem metas → 409 sem acionar Ollama; JSON inválido → rollback com 0 tarefas e `PROCESSADO` + `erro_processamento`

### Tests for User Story 1 ⚠️ (red-green — escrever PRIMEIRO e ver falhar)

- [X] T007 [P] [US1] Testes red de contrato do handler em `handlers/kpi_handler_test.go` — 200 com ack exato de 5 campos, 400 "ID inválido", 404, 409 nos quatro casos (sem metas / trava / em andamento / cooldown), 500
- [X] T008 [P] [US1] Testes red de serviço em `service/kpi_service_test.go` — ordem das pré-condições do research R6 (404 → sem metas → trava → em andamento → cooldown), transação única `GERANDO_TAREFAS` + enfileiramento `TAREFA`, rollback em falha de gravação
- [X] T009 [P] [US1] Testes red da execução da etapa em `service/kpi_service_test.go` — prompt com lista de metas no estilo numerado (`1. **título**: descrição` + cláusula JSON), parse estrito (válido/inválido/vazio), dedup por descrição (existente + intra-resposta, primeira ocorrência vence), sucesso → `PROCESSADO` + `CONCLUIDO` na mesma transação, falha → `PROCESSADO` + `ultimo_erro` + trabalho `FALHA` + 0 tarefas
- [X] T010 [P] [US1] Testes red de elegibilidade em `service/retry_test.go` — `TAREFA` bloqueado apenas com trabalho `META` aberto do mesmo KPI (trabalho `REQUISITO` aberto NÃO bloqueia); cooldown 15 min/24 h reaproveitado; elegível mesmo com `kpi.status = PROCESSADO`; trabalho `TAREFA` em `EM_PROCESSAMENTO` interrompido é re-enfileirado na reinicialização (retomada genérica — edge case da spec, research R4(d))
- [X] T011 [P] [US1] Testes red de `GenerateTasks` em `ollama/client_test.go` — saída JSON validada pelo contrato, timeout do builder (`OLLAMA_TIMEOUT`), erro de transporte

### Implementation for User Story 1

- [X] T012 [US1] Implementar `GenerateTasks(ctx, prompt)` em `ollama/client.go` sobre o builder/transporte existente (timeout/context) (depende de T011)
- [X] T013 [US1] Implementar dedup por descrição em `service/dedup.go` — filtro das existentes do KPI + intra-resposta, primeira ocorrência vence (depende de T003)
- [X] T014 [US1] Implementar `GerarTarefas` e a execução da etapa `TAREFA` em `service/kpi_service.go` — pré-condições na ordem do R6 → grava `GERANDO_TAREFAS` → enfileira `TAREFA` na mesma transação; etapa: prompt → `GenerateTasks` → parse estrito → dedup → `InserirTarefasTx`; sucesso via `FinalizarEtapaSucesso` (`PROCESSADO`), falha → `PROCESSADO` + `ultimo_erro` PT-BR + trabalho `FALHA` (depende de T004, T006, T008, T009, T012, T013)
- [X] T015 [US1] Implementar elegibilidade do tipo `TAREFA` em `service/retry.go` (bloqueio apenas com `META` aberto do mesmo KPI) e projeção de `GERANDO_TAREFAS` no início da etapa em `service/kpi_service.go` (depende de T010)
- [X] T016 [US1] Implementar o handler `GerarTarefas` em `handlers/kpi_handler.go` — sem corpo de requisição, switch `errors.Is` → 400/404/409/500 com mensagens PT-BR, ack 200 (depende de T007, T014)
- [X] T017 [US1] Registrar a rota `POST /api/v1/kpis/{id}/generate-tasks` em `routes/route.go` (subrouter `/api/v1`; depende de T016)

**Checkpoint**: US1 funcional e testável de forma independente — `go test ./handlers/ ./service/ ./ollama/ ./database/ ./models/` verde

---

## Phase 4: User Story 2 - Consultar as tarefas junto do KPI (Priority: P2)

**Goal**: `GET /api/v1/kpis/{id}` expõe o campo aditivo `tarefas` (omitido quando nunca gerado, sem paginação); lista de KPIs inalterada

**Independent Test**: KPI com tarefas → campo presente com `id`/`titulo`/`descricao`/`data_criacao` em `dd/mm/yyyy HH:mm`; KPI sem tarefas → campo ausente; `GET /api/v1/kpis` idêntico ao atual

### Tests for User Story 2 ⚠️ (red-green)

- [X] T018 [P] [US2] Testes red da consulta em `handlers/kpi_handler_test.go` — `tarefas` presente com shape correto, ausente (`omitempty`), e `GET /api/v1/kpis` sem nenhuma tarefa

### Implementation for User Story 2

- [X] T019 [P] [US2] Adicionar `Tarefas []TaskResponse \`json:"tarefas,omitempty"\`` em `CompleteKPIResponse` em `models/models.go` (depende de T003)
- [X] T020 [US2] Integrar a consulta — expor `ListarTarefasPorKPI` na consulta por ID em `service/kpi_service.go` e montar o campo em `GetKPI` de `handlers/kpi_handler.go` (depende de T006, T018, T019)

**Checkpoint**: US1 + US2 funcionando e testáveis de forma independente

---

## Phase 5: User Story 3 - Proteger as tarefas contra regeneração e reprocessamento (Priority: P3)

**Goal**: Trava definitiva, `resetMetas` bloqueado com 409, tarefas imutáveis e FK `RESTRICT` impedindo exclusão do KPI

**Independent Test**: Com tarefas existentes: `resetMetas=true` → 409 com metas e tarefas intactas; `generate-structure` durante `GERANDO_TAREFAS` → 409; aplicar `scripts/schema.sql` → FK `RESTRICT` bloqueia exclusão do KPI

### Tests for User Story 3 ⚠️ (red-green)

- [X] T021 [P] [US3] Testes red de proteções em `service/kpi_service_test.go` e `handlers/kpi_handler_test.go` — `resetMetas=true` com tarefas → 409 (`ErrResetBloqueadoPorTarefas`) e nenhum dado alterado; `generate-structure` com claim ocupado/`GERANDO_TAREFAS` → 409; nenhuma operação atualiza ou apaga tarefas existentes (imutabilidade)

### Implementation for User Story 3

- [X] T022 [US3] Bloquear `resetMetas` em `service/kpi_service.go` (verificação de `ExisteTarefaPorKPI` antes do enfileiramento, retornando `ErrResetBloqueadoPorTarefas`); **adicionar em `GerarEstrutura`, após `GetKPIWithIndicador`, a verificação `kpi.Status == StatusGerandoTarefas` → `ErrKPIEmProcessamento` (409)** — cobre a janela com claim livre entre o aceite e a retirada do trabalho pelo agente; e mapear o novo 409 no switch de `GerarEstrutura` de `handlers/kpi_handler.go` (depende de T004, T021)

**Checkpoint**: Todas as user stories funcionando de forma independente

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Sincronismo de artefatos (Constituição IV), gate de qualidade e validação ponta a ponta

- [X] T023 [P] Documentar o endpoint e o campo em `docs/endpoints.md` — Gerar Tarefas (rota, ack, tabela de erros 400/404/409/500), campo `tarefas`, status `GERANDO_TAREFAS`
- [X] T024 [P] Atualizar `docs/arquitetura.md` e `docs/dados.md` — etapa `TAREFA` no fluxo do agente, tabela `tarefa`, transições `GERANDO_TAREFAS` ↔ `PROCESSADO`
- [X] T025 [P] Atualizar `docs/testes.md` com a enumeração dos testes novos (T005, T007–T011, T018, T021)
- [X] T026 [P] Atualizar `README.md` — endpoints e síntese da feature
- [X] T027 [P] Atualizar `scripts/postman_collection.json` — request **Gerar Tarefas** + asserts (200 ack, 400, 404, os 4×409), assert do campo `tarefas` no GET por ID e ausência na lista
- [X] T028 [P] Atualizar `scripts/reset.sql` — limpeza de `tarefa` na ordem das FKs (prática PoC)
- [X] T029 Executar o gate de qualidade na raiz — `go build ./...`, `go vet ./...`, `go test -count=1 -race -cover ./...` — cobertura ≥ 80% e verificação de red-green (Constituição III)
- [X] T030 Executar os cenários do `quickstart.md` — E2E feliz com Ollama, pré-condições 400/404/409, falha com rollback e `erro_processamento`, **proteções (FK `RESTRICT` via MySQL + resetMetas + status)**, Postman — reconciliar divergências encontradas
- [X] T031 Revisão final de sincronismo (Constituição IV) — `scripts/schema.sql` + `scripts/postman_collection.json` + docs + README alterados na mesma mudança, mensagens PT-BR, datas `dd/mm/yyyy`

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — can start immediately
- **Foundational (Phase 2)**: Depends on Setup completion — **BLOCKS all user stories**
- **User Story 1 (Phase 3)**: Depends on Foundational — MVP
- **User Story 2 (Phase 4)**: Depends on Foundational — usa helpers fundados (T006) e `TaskResponse` (T003); independente da US1 em testação (pode ser implementada em paralelo após a fundação, mas o campo só terá dado com a US1)
- **User Story 3 (Phase 5)**: Depende de tarefas existentes para exercitar proteções — prática: após a US1; os testes de bloqueio de `resetMetas` podem ser escritos desde a fundação
- **Polish (Phase 6)**: Depends on all desired user stories being complete

### User Story Dependencies

- **User Story 1 (P1)**: After Foundational — no dependencies on other stories
- **User Story 2 (P2)**: After Foundational — independent testation; integra com US1 apenas no dado exposto
- **User Story 3 (P3)**: After Foundational + US1 (proteções pressupõem tarefas persistidas)

### Within Each User Story

- Tests written and verified FAIL before implementation (Constituição III)
- Models/constants before services
- Services before handlers/rotas
- Story complete before moving to next priority

### Parallel Opportunities

- T003, T004, T005 (Foundational) — arquivos distintos
- T007–T011 (testes da US1) — todos em arquivos de teste distintos
- T018, T019 (US2) — arquivos distintos
- T021 (US3) — pode correr em paralelo com a implementação da US1
- T023–T028 (docs/Postman/reset) — todos em arquivos distintos
- Diferentes desenvolvedores: US1 vs US2 vs US3 após a fundação

---

## Parallel Example: User Story 1

```bash
# Lançar juntos os testes da US1 (arquivos distintos, todos red):
Task: "T007 — testes de contrato do handler em handlers/kpi_handler_test.go"
Task: "T008 — testes de serviço em service/kpi_service_test.go"
Task: "T009 — testes da execução da etapa em service/kpi_service_test.go"
Task: "T010 — testes de elegibilidade em service/retry_test.go"
Task: "T011 — testes de GenerateTasks em ollama/client_test.go"

# Depois, implementação encadeada:
Task: "T012 — GenerateTasks em ollama/client.go"
Task: "T013 — dedup por descrição em service/dedup.go"
Task: "T014 — serviço GerarTarefas + etapa TAREFA em service/kpi_service.go"
Task: "T015 — elegibilidade em service/retry.go"
Task: "T016 — handler em handlers/kpi_handler.go"
Task: "T017 — rota em routes/route.go"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup (T001)
2. Complete Phase 2: Foundational (T002–T006) — **CRITICAL, bloqueia tudo**
3. Complete Phase 3: User Story 1 (T007–T017)
4. **STOP and VALIDATE**: executar os testes da US1 + cenários do `quickstart.md` (feliz, 409s, falha)
5. Demo do endpoint de tarefas funcionando ponta a ponta

### Incremental Delivery

1. Setup + Foundational → fundação pronta
2. + User Story 1 → testar independente → **demo (MVP!)**
3. + User Story 2 → campo `tarefas` na consulta → testar independente → demo
4. + User Story 3 → proteções → testar independente → demo
5. Polish → gate de cobertura + docs + Postman + quickstart

### Parallel Team Strategy

1. Equipe completa Setup + Foundational juntos
2. Após a fundação: Dev A → US1 (MVP), Dev B → US2, Dev C → US3 (testes)
3. Histórias concluem e integram de forma independente

---

## Notes

- [P] tasks = different files, no dependencies
- [Story] label maps task to specific user story for traceability
- Tests: exigidos pela Constituição III — sempre red-green
- Commit por mudança/PR respeitando o sincronismo da Constituição II/IV: `scripts/schema.sql` + código dependente + docs + Postman no **mesmo commit**; agrupar tasks em commits lógicos apenas quando não houver restrição de sincronismo (ex.: T002 + T006/T014 juntos; T023–T028 + T031 juntos)
- Stop at any checkpoint to validate story independently
- Avoid: vague tasks, same file conflicts, cross-story dependencies that break independence
