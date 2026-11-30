# Plano de Implementação: Processamento Assíncrono de KPI e METAS

**Branch**: `003-kpi-async-processing` | **Data**: 13/11/2026 | **Especificação**: [spec.md](./spec.md)

**Entrada**: Especificação da feature em `/specs/003-kpi-async-processing/spec.md`

## Resumo

Separar a criação de KPI do processamento pesado do Ollama: `POST /api/v1/kpis` persiste KPI + METAS em transação com status **CRIADO** e retorna o ID imediatamente; um agente em segundo plano (goroutine única, singleton, ticker) varre registros elegíveis, gera requisitos com claim atômico por KPI e transiciona para **PROCESSADO** ou **FALHA** (coluna de erro persistida e exposta nas consultas). Retry de FALHA com degradação (15 min até 5 tentativas, depois 1×/dia), substituição idempotente do conjunto de `requisito_kpi` na mesma transação, encerramento gracioso via `signal.NotifyContext` + `server.Shutdown` + drenagem do agente, endpoint manual alinhado às mesmas regras (recusa com 409 quando em andamento ou em cooldown), e reset dos dados históricos por script idempotente em `scripts/reset.sql`.

Abordagem técnica: toda a lógica nova vive nas camadas `service/` (agente + claims + regras de retry) e `database/` (novas queries/colunas), com `models/` ganhando os campos de status; sem novas dependências externas (stdlib: `context`, `os/signal`, `time`, `sync`); Ollama continua confinado em `ollama/client.go` com propagação de `context.Context`.

## Contexto Técnico

**Linguagem/Versão**: Go 1.21 (módulo `kpi-requirement-generator`)

**Dependências primárias**: `gorilla/mux` (rotas), `godotenv` (config), `go-sql-driver/mysql` (driver); apenas para testes: `DATA-DOG/go-sqlmock`. Nenhuma dependência nova necessária.

**Persistência**: MySQL 8.x, database `restmetas`, DDL canônico em `scripts/schema.sql`. Alterações: novas colunas na tabela `kpi` (`status`, `tentativas_falha`, `ultimo_erro`, `data_ultima_tentativa`) + índice de varredura.

**Testes**: `go test` + `go-sqlmock` (database/service) + `httptest` (handlers/ollama), fakes existentes em `service/fakes_test.go` (blocking generator, `waitCalled` sem sleeps). Gate: cobertura ≥ 80% sobre `handlers,service,database,models,ollama` conforme `docs/testes.md` (sem CI — comandos documentados).

**Plataforma alvo**: Servidor Linux (Ubuntu antigo, PoC single-instance), API em `:8080`.

**Tipo de projeto**: web-service (REST API + worker embutido no mesmo processo).

**Metas de desempenho**: SC-001 — 100% das criações retornam ID em < 2 s mesmo com Ollama indisponível; agente processa sequencialmente (1 chamada Ollama por vez, sem paralelismo não limitado).

**Restrições**: comunicação PT-BR em toda mensagem humânica (Constituição VI); cobertura ≥ 80%; `schema.sql` + `postman_collection.json` + docs atualizados na mesma mudança; Ollama com timeouts limitados (Constituição V); sem autenticação (clarificado); sem SLA de CRIADO → PROCESSADO (clarificado).

**Escala/Escopo**: PoC single-instance; dezenas de KPIs; escopo restrito aos endpoints existentes (nenhum endpoint novo); 4 user stories, FR-001…FR-018, SC-001…SC-012.

**NEEDS CLARIFICATION**: nenhum — todos os campos acima foram resolvidos pelo spec, constitution e exploração do código (ver `research.md`).

## Verificação da Constituição

*PORTÃO: deve passar antes da pesquisa da Fase 0. Reavaliado após o design da Fase 1.*

| # | Princípio | Status | Evidência no design |
|---|-----------|--------|---------------------|
| I | Endpoint-Driven Contracts | PASS | Nenhum endpoint novo; formatos de resposta definidos em `models/` (`KPIResponse` + `status`/`erro_processamento`), validação em `handlers/`; `scripts/postman_collection.json` atualizado na mesma mudança com asserts de status e cenário 409. |
| II | Data Integrity & Schema Discipline | PASS | Todas as queries com `?` parametrizado; `scripts/schema.sql` atualizado na mesma mudança (CREATE TABLE `kpi` com novas colunas); transação única para substituição de requisitos + transição de status; segredos permanecem em env vars (`godotenv`); DDL segue o estilo idempotente existente (ambiente PoC reconstruído do zero — caminho documentado no quickstart). |
| III | Test-First with Coverage Gate | PASS | Testes red-green por comportamento novo: transições de status, elegibilidade de retry, claims, substituição de requisitos, shutdown, respostas 409; MySQL e Ollama isolados atrás de `database.DB` (sqlmock) e `service.RequirementGenerator` (fakes); gate ≥ 80% verificado conforme `docs/testes.md`. |
| IV | Documentation-in-Change | PASS | `docs/endpoints.md` (campos novos + 409), `scripts/postman_collection.json`, `scripts/schema.sql` comentado em PT-BR, `scripts/reset.sql` novo; README/atualização de wiring (agente + graceful shutdown) na mesma mudança. |
| V | Ollama Integration Resilience | PASS | Chamadas continuam exclusivamente via `ollama/client.go` com timeout configurável (`OLLAMA_TIMEOUT`) + propagação de `context.Context` (cancelamento no shutdown); agente processa 1 KPI por vez (sem paralelismo não limitado); idempotência garantida por claim + substituição transacional de requisitos (FR-016/FR-017). |
| VI | PT-BR Localization | PASS | Mensagens de API, logs do agente e `ultimo_erro` persistido/exposto em PT-BR; artefatos (`schema.sql`, `reset.sql`, docs) comentados em PT-BR. |

**Gates avaliados**: nenhum ERROR. **Violações**: nenhuma → `Rastreamento de complexidade` permanece vazio (re-verificado após a Fase 1: idêntico — nenhum artefato de design introduce stack, processo ou padrão novo além do worker embutido já previsto pelo spec).

## Estrutura do Projeto

### Documentação (esta feature)

```text
specs/003-kpi-async-processing/
├── plan.md              # Este arquivo (saída do /speckit.plan)
├── research.md          # Saída da Fase 0
├── data-model.md        # Saída da Fase 1
├── quickstart.md        # Saída da Fase 1
├── contracts/
│   └── kpi-api.md       # Saída da Fase 1 — contrato HTTP atualizado
├── checklists/
│   └── requirements.md  # checklist do spec (já existente)
└── tasks.md             # Saída da Fase 2 (/speckit.tasks — NÃO criado aqui)
```

### Código-fonte (raiz do repositório)

```text
main.go                          # MODIFICAR: signal.NotifyContext, server.Shutdown, start/stop do agente
routes/route.go                  # sem mudança de rotas (nenhum endpoint novo)
handlers/kpi_handler.go          # MODIFICAR: mapear erros de claim/cooldown → 409; repassar status nos DTOs
handlers/kpi_handler_test.go     # MODIFICAR: casos 409 + asserts de status
service/kpi_service.go           # MODIFICAR: remover goroutine fire-and-forget; status na criação;
                                 #          substituição de requisitos; claims; transições; cooldown
service/kpi_agent.go             # NOVO: agente singleton (ticker + context), varredura e retry
service/claims.go                # NOVO: registro de claims em processo (map + sync.Mutex)
service/retry.go                 # NOVO: regras puras de cooldown/elegibilidade (testáveis sem DB)
service/kpi_service_test.go      # MODIFICAR/NOVO: testes de transição, claims, retry, shutdown
service/agent_test.go            # NOVO: ciclo do agente com fakes (blocking generator, waitCalled)
database/db.go                   # MODIFICAR: helpers de leitura/escrita de status, varredura elegível,
                                 #          update de transição, delete de requisitos por kpi
database/db_test.go              # MODIFICAR: sqlmock para as novas queries
models/models.go                 # MODIFICAR: KPI/KPIResponse + status, tentativas_falha,
                                 #          ultimo_erro, data_ultima_tentativa; DTO de erro_processamento
ollama/client.go                 # MODIFICAR: GenerateRequirements aceita context.Context
ollama/client_test.go            # MODIFICAR: casos de cancelamento via ctx
config/                          # sem mudança (nenhuma env var nova)
scripts/schema.sql               # MODIFICAR: CREATE TABLE kpi + colunas novas + índice
scripts/reset.sql                # NOVO: reset idempotente (DELETE na ordem das FKs)
scripts/postman_collection.json  # MODIFICAR: asserts de status/erro_processamento + cenário 409
docs/endpoints.md                # MODIFICAR: campos novos, códigos 409, status no GET/list
docs/arquitetura.md              # MODIFICAR: agente + graceful shutdown
docs/testes.md                   # se necessário, comandos inalterados (mesmo gate)
README.md                        # MODIFICAR: wiring novo (agente, shutdown) se referenciar main.go
```

**Decisão de estrutura**: projeto Go único na raiz do repositório (opção "web-service" já existente) — nenhuma nova pasta de código; artefatos da feature em `specs/003-kpi-async-processing/`. A única adição estrutural é o worker embutido (`service/kpi_agent.go`) dentro da camada de serviço, coerente com a hierarquia `routes → handlers → service → database` imposta pela constituição.

## Rastreamento de complexidade

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| *(nenhuma — Verificação da Constituição sem violações)* | — | — |
