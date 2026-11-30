---

description: "Task list template for feature implementation"
---

# Tasks: Documentação do Projeto restapi-kpi

**Input**: Design documents from `/specs/001-project-documentation/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/endpoints.md, quickstart.md

**Tests**: NÃO incluídos — a especificação não solicita testes; esta feature é
documental (validação via checklists e cenários do quickstart.md).

**Organization**: Tarefas agrupadas por user story para implementação e
validação independentes.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Paralelizável (arquivos distintos, sem dependências em tarefas incompletas)
- **[Story]**: User story a que pertence (US1, US2, US3)
- Caminhos de arquivo exatos em cada descrição

## Path Conventions

- Documentação de produto: `README.md` (raiz) e `docs/` (raiz do repositório)
- Artefatos de processo: `specs/001-project-documentation/`
- Código de produção: NÃO alterado (clarificação Q1)

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: inicializar a estrutura de documentação e estabelecer a linha de base

- [X] T001 Create `docs/` directory at repository root with placeholder files `docs/arquitetura.md`, `docs/endpoints.md`, `docs/dados.md`
- [X] T002 [P] Record build baseline by running `go build ./...` and `go vet ./...` and noting results (confirms zero code drift before documentation work)

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: levantar o material factual extraído do código, do qual TODAS as
user stories dependem

**⚠️ CRITICAL**: Nenhuma escrita de documentação começa antes desta fase

- [X] T003 Extract endpoint inventory (método, caminho, handler, status retornados) from `routes/route.go` and `handlers/kpi_handler.go`, reconciled against `specs/001-project-documentation/contracts/endpoints.md`
- [X] T004 [P] Extract configuration inventory (variáveis `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_LOCAL`, `DB_NAME`, `OLLAMA_URL`, `OLLAMA_MODEL`, `OLLAMA_TIMEOUT`, porta 8080, sem valores secretos) from `config/config.go` and `main.go`
- [X] T005 [P] Extract table and transaction inventory (`indicador`, `kpi`, `meta`, `requisito_kpi`, `categoria_nao_funcional`; transação KPI+metas com rollback; transação separada de requisitos) from `scripts/schema.sql` and `service/kpi_service.go`
- [X] T006 [P] Extract Ollama behavior inventory (timeout `OLLAMA_TIMEOUT` padrão 600s, geração assíncrona na criação em `service/kpi_service.go`, geração síncrona em `GenerateRequirementsForExistingKPI`, cliente HTTP em `ollama/client.go`) from `service/kpi_service.go` and `ollama/client.go`

**Checkpoint**: base factual pronta — US1, US2 e US3 podem iniciar

---

## Phase 3: User Story 1 - Compreensão das fronteiras do sistema (Priority: P1) 🎯 MVP

**Goal**: documentar as 4 fronteiras (entrada, processamento, persistência,
retorno) com diagrama de fluxo, em `docs/arquitetura.md`

**Independent Test**: leitor consulta apenas `docs/arquitetura.md` e aponta, em
até 10 minutos, cada fronteira com o que entra, o que sai e sua responsabilidade
(SC-003), incluindo o diagrama Mermaid (FR-012)

### Implementation for User Story 1

- [X] T007 [US1] Write the four boundaries section (Entrada: endpoints de `routes/route.go`; Processamento: chamada Ollama; Persistência: transações MySQL; Retorno: status ao chamador) in `docs/arquitetura.md`
- [X] T008 [US1] Add Mermaid flow diagram showing sequence entrada → Ollama → MySQL → retorno do status in `docs/arquitetura.md` (depends on T007)
- [X] T009 [US1] Document layer architecture (roteamento → handlers → serviço → banco/Ollama) and the async flow (criação dispara geração em segundo plano; resposta refere-se à persistência) versus sync flow (`POST /api/v1/kpis/{id}/generate-requirements`) in `docs/arquitetura.md` (depends on T007, based on T006)
- [X] T010 [US1] Validate SC-003 by performing the 10-minute read-through of `docs/arquitetura.md` without consulting code and recording the result in `specs/001-project-documentation/quickstart.md` scenario V3 notes

**Checkpoint**: US1 testável e entregável isoladamente (MVP)

---

## Phase 4: User Story 2 - README do projeto como porta de entrada (Priority: P2)

**Goal**: gerar `README.md` na raiz com declaração de PoC de estudo e
instruções completas de uso

**Independent Test**: seguir exclusivamente `README.md` em máquina limpa até
serviço respondendo e um endpoint validado em até 15 minutos (SC-002), com
menção explícita de PoC de estudo (SC-005)

### Implementation for User Story 2

- [X] T011 [US2] Write purpose section of `README.md` explicitly declaring the project as "PoC de estudo" (Proof of Concept) in PT-BR per FR-007
- [X] T012 [US2] Add prerequisites, environment configuration (variáveis de `config/config.go` sem valores secretos), database setup via `scripts/schema.sql`, and service startup (porta 8080) sections in `README.md` (depends on T011, T004)
- [X] T013 [US2] Add endpoint list table (método, caminho, propósito) matching the T003 inventory and linking to `docs/endpoints.md` in `README.md` (depends on T011, T003)
- [X] T014 [US2] Validate SC-002/SC-005 by performing the README-only setup walkthrough and recording elapsed time and PoC mention verification in `specs/001-project-documentation/quickstart.md` scenario V5 notes

**Checkpoint**: README funcional como porta de entrada, independente de US1/US3

---

## Phase 5: User Story 3 - Referência executável de endpoints e banco (Priority: P3)

**Goal**: gerar referência detalhada de endpoints (`docs/endpoints.md`) e de
dados (`docs/dados.md`) alinhadas à coleção de validação e ao DDL

**Independent Test**: cada chamada descrita em `docs/endpoints.md` executada
contra o serviço retorna os status documentados; tabelas citadas em
`docs/dados.md` existem em `scripts/schema.sql`

### Implementation for User Story 3

- [X] T015 [P] [US3] Document all 5 endpoints with método, caminho, payload de requisição, forma da resposta e status (200/400/404/500/304 conforme `contracts/endpoints.md`) in `docs/endpoints.md`
- [X] T016 [P] [US3] Document the tables of the flow (`indicador`, `kpi`, `meta`, `requisito_kpi`, `categoria_nao_funcional`), the two transactions with atomicidade/rollback, and the reference to `scripts/schema.sql` as source of truth, plus the divergence report section (report-only, Q1) in `docs/dados.md` (based on T005)
- [X] T017 [US3] Add cross-links among `README.md`, `docs/arquitetura.md`, `docs/endpoints.md`, and `docs/dados.md` (depends on T013, T007, T015, T016)
- [X] T018 [US3] Validate SC-001/SC-004 by comparing `docs/endpoints.md` against `routes/route.go` and `scripts/postman_collection.json` and recording results in `specs/001-project-documentation/quickstart.md` scenario V2 notes

**Checkpoint**: todas as user stories independentemente funcionais

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: validação transversal, sincronia e convenções

- [X] T019 [P] Run parity checklist docs × `routes/route.go` × `README.md` × `scripts/postman_collection.json` (método, caminho, status) and record any divergence as report-only in the PR description per SC-001/SC-004 and clarificação Q1
- [X] T020 [P] Run DDL parity check `docs/dados.md` × `scripts/schema.sql` and record any divergence as report-only in the PR description (no artifact changes)
- [X] T021 Review `README.md` and `docs/` for PT-BR compliance (FR-009): textos em PT-BR, datas em dd/mm/aaaa, valores em `R$ 1.234,56`, nenhum valor secreto documentado (SC-006)
- [X] T022 Execute quickstart scenarios V1–V7 in `specs/001-project-documentation/quickstart.md` (serviço no ar, paridade, fronteiras, fluxo completo, README, sem Ollama, PT-BR) and record outcomes in the PR
- [X] T023 Verify traceability of FR-001 through FR-012 and SC-001 through SC-006 against the delivered documents, and update `specs/001-project-documentation/checklists/requirements.md` notes with final status

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: sem dependências — inicia imediatamente
- **Foundational (Phase 2)**: depende do Setup — BLOQUEIA todas as user stories
- **US1 (Phase 3)**: depende de T003, T006 (Foundational)
- **US2 (Phase 4)**: depende de T003, T004 (Foundational)
- **US3 (Phase 5)**: depende de T003, T005 (Foundational)
- **Polish (Phase 6)**: depende de US1+US2+US3 (T019–T021 podem iniciar assim que as docs correspondentes existirem; T022/T023 ao final)

### User Story Dependencies

- **US1 (P1)**: após Foundational; sem dependências de outras stories
- **US2 (P2)**: após Foundational; usa inventário de endpoints (T003), não requer US1/US3 concluídas (link para `docs/endpoints.md` referência caminho que será criado)
- **US3 (P3)**: após Foundational; independente de US1/US2 (T017 é o único ponto de cruzamento, no fim)

### Within Each User Story

- Levantamento (Foundational) antes da escrita
- Escrita antes da validação da story
- Checkpoint da story antes de avançar de prioridade

### Parallel Opportunities

- T004, T005, T006 em paralelo (arquivos distintos)
- T015 e T016 em paralelo (arquivos distintos)
- T019 e T020 em paralelo (artefatos de comparação distintos)
- US1, US2 e US3 podem ser executadas em paralelo após Foundational (pessoas distintas), pois escrevem arquivos distintos

---

## Parallel Example: User Story 3

```bash
# Launch together (different files, no shared dependencies):
Task: "T015 Document all 5 endpoints ... in docs/endpoints.md"
Task: "T016 Document the tables of the flow ... in docs/dados.md"

# Then sequentially:
Task: "T017 Add cross-links among README.md and docs/*"
Task: "T018 Validate SC-001/SC-004 parity ... quickstart V2 notes"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Completar Phase 1: Setup
2. Completar Phase 2: Foundational (CRÍTICO — bloqueia tudo)
3. Completar Phase 3: US1 (`docs/arquitetura.md` completo com diagrama)
4. **PARAR E VALIDAR**: cenário V3 do quickstart (SC-003 ≤10 min)
5. Entregar/documentar como MVP das fronteiras

### Incremental Delivery

1. Setup + Foundational → base factual pronta
2. US1 → validada (V3) → entregável de fronteiras
3. US2 → validada (V5) → porta de entrada pronta
4. US3 → validada (V2/V4) → referência executável pronta
5. Polish → V1–V7 + paridade + PT-BR → PR com relatório de divergências (report-only)

### Parallel Team Strategy

1. Equipe completa Setup + Foundational junto
2. Após Foundational:
   - Dev A: US1 (`docs/arquitetura.md`)
   - Dev B: US2 (`README.md`)
   - Dev C: US3 (`docs/endpoints.md`, `docs/dados.md`)
3. Polish coordenado (T017 integra cross-links ao final)

---

## Notes

- [P] = arquivos distintos, sem dependências
- [Story] liga a tarefa à user story para rastreabilidade
- Nenhuma tarefa altera código, `scripts/schema.sql` ou
  `scripts/postman_collection.json` (clarificação Q1: divergências são
  reportadas, não corrigidas)
- Toda documentação em PT-BR, datas dd/mm/aaaa, valores em R$ (constituição VI)
- Commit após cada task ou grupo lógico
- Parar em qualquer checkpoint para validar a story isoladamente
