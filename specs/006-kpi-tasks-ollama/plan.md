# Plano de Implementação: Sugestão de Tarefas via Ollama a partir das Metas do KPI

**Branch**: `006-kpi-tasks-ollama` | **Data**: 25/11/2026 | **Especificação**: [spec.md](./spec.md)

**Entrada**: Especificação da feature em `/specs/006-kpi-tasks-ollama/spec.md`

## Resumo

Novo endpoint **Gerar Tarefas** (`POST /api/v1/kpis/{id}/generate-tasks`, sem corpo) que, para um KPI com metas, grava o status `GERANDO_TAREFAS` e enfileira uma etapa `TAREFA` na fila existente; o agente em segundo plano monta o prompt com a lista de metas (estilo definido pelo usuário), chama o Ollama exigindo saída JSON `{"tarefas":[{"titulo","descricao"}]}`, valida o JSON, aplica anti-duplicidade **por descrição** (aplicação + índice único) e persiste a nova tabela `tarefa` em transação — sucesso retorna o status a `PROCESSADO`, falha também retorna a `PROCESSADO` (expondo o motivo pelo campo `erro_processamento` já existente — coluna `ultimo_erro`) com o registro da fila não concluído para retentativa por cooldown. Trava única derivada da persistência (engata somente com ≥1 tarefa → rechamada 409), `resetMetas` bloqueado com 409 enquanto houver tarefas, campo aditivo `tarefas` (omitido quando nunca gerado, sem paginação) na consulta por ID e contrato de erros 400/404/409/500/200 em PT-BR, sem autenticação.

## Contexto Técnico

**Linguagem/Versão**: Go 1.21 (módulo `kpi-requirement-generator`)

**Dependências primárias**: `gorilla/mux` (roteamento), `go-sql-driver/mysql` (MySQL 8), `godotenv` (env vars), `go-sqlmock`/`httptest` em testes (**nenhuma dependência nova**)

**Persistência**: MySQL 8.x, database `restmetas` — **nova tabela `tarefa`** (FK `kpi_id ON DELETE RESTRICT`, `UNIQUE (kpi_id, descricao)`); `trabalho_geracao` recebe o tipo `'TAREFA'` (`VARCHAR(10)` comporta); `kpi.status` comporta `GERANDO_TAREFAS` (15 chars em `VARCHAR(20)` — **sem alteração de coluna**); DDL idempotente em `scripts/schema.sql`

**Testes**: `go test -count=1 -race ./...`, cobertura agregada ≥ 80% (Constituição III), red-green por comportamento novo, fakes para Ollama e sqlmock para MySQL (mesmos mecanismos das features 003/004)

**Plataforma alvo**: Linux servidor (PoC local — máquina Ubuntu antiga; Ollama sequencial, sem paralelismo ilimitado)

**Tipo de projeto**: web-service (API HTTP + agente em background na mesma binária)

**Metas de desempenho**: sem SLA de latência de geração (decisão 003 mantida); a chamada de geração de tarefas retorna **imediatamente** (ack), nunca aguarda o Ollama

**Restrições**: construir/testar sem Ollama rodando; chamadas Ollama exclusivamente em `ollama/client.go` com timeout (`OLLAMA_TIMEOUT`); 1 geração por vez por KPI (claim); PT-BR em toda comunicação humana; cobertura ≥ 80%; `schema.sql` + Postman + docs na mesma mudança

**Escala/Escopo**: PoC local — dezenas de KPIs, dezenas de tarefas por KPI; superfície nova: 1 endpoint, 1 tabela, 1 campo no GET por ID, 1 tipo de trabalho; ~6 pacotes Go tocados (`routes`, `handlers`, `service`, `database`, `models`, `ollama`)

## Verificação da Constituição

*PORTÃO: deve passar antes da pesquisa da Fase 0. Re-check após o design da Fase 1.*

| # | Princípio | Status | Evidência no design |
|---|-----------|--------|---------------------|
| I | Endpoint-Driven Contracts | PASS | Novo shape de ack (`GerarTarefasResponse`) e de tarefa (`TaskResponse`) em `models/`, validação de pré-condições em `handlers/` (ID, 409s tipados); rota nova documentada e `scripts/postman_collection.json` atualizado na mesma mudança; orquestração em `service/`, persistência em `database/`; contrato detalhado em `contracts/kpi-tasks-api.md`. |
| II | Data Integrity & Schema Discipline | PASS | Queries parametrizadas (`?`); nova tabela `tarefa` em `scripts/schema.sql` na mesma mudança, estilo idempotente (`DROP IF EXISTS` na ordem das FKs + `CREATE IF NOT EXISTS`); transação atômica por geração (nunca linha parcial); segredos só em env vars. |
| III | Test-First with Coverage Gate | PASS | Comportamento novo (pré-condições 409, fluxo `GERANDO_TAREFAS`↔`PROCESSADO`, parse JSON estrito, dedup por descrição, trava derivada, bloqueio de `resetMetas`, campo `tarefas`) com testes red-green; Ollama isolado por interface estreita (fake) e MySQL em sqlmock; gate ≥ 80%. |
| IV | Documentation-in-Change | PASS | `contracts/kpi-tasks-api.md`, `docs/endpoints.md`, `docs/arquitetura.md`, `docs/dados.md`, `docs/testes.md`, `README.md`, `scripts/schema.sql` comentado e Postman na mesma mudança. |
| V | Ollama Integration Resilience | PASS | Tarefas passam exclusivamente por `ollama/client.go` (novo método sobre o mesmo builder com timeout/context); agente sequencial (1 trabalho por ciclo, claim por KPI); JSON inválido = falha da etapa com rollback (0 linhas parciais); trava/rechamada em 409 (clearly rejected on retry) e dedup por descrição impedem duplicação em retries. |
| VI | PT-BR Localization | PASS | Mensagens de erro/validação em PT-BR (409s em PT-BR), valor de status `GERANDO_TAREFAS` (PT-BR, definido pelo usuário), datas `dd/mm/yyyy` + fuso SP no formato de resposta, docs e comentários PT-BR; identificadores de código em inglês (Go). |

**Resultado do portão**: PASS — sem violações; nada a justificar em Rastreamento de complexidade.

## Estrutura do Projeto

### Documentação (esta feature)

```text
specs/006-kpi-tasks-ollama/
├── plan.md              # Este arquivo (saída do comando /speckit.plan)
├── research.md          # Saída da Fase 0 (comando /speckit.plan)
├── data-model.md        # Saída da Fase 1 (comando /speckit.plan)
├── quickstart.md        # Saída da Fase 1 (comando /speckit.plan)
├── contracts/           # Saída da Fase 1 (comando /speckit.plan)
│   └── kpi-tasks-api.md
├── checklists/
│   └── requirements.md  # Checklist de qualidade da spec
└── tasks.md             # Saída da Fase 2 (comando /speckit.tasks — NÃO criado por /speckit.plan)
```

### Código-fonte (raiz do repositório)

```text
main.go                  # wiring: inalterado salvo novas dependências de serviço
routes/
└── route.go             # nova rota POST /api/v1/kpis/{id}/generate-tasks
handlers/
├── kpi_handler.go       # GerarTarefas (sem corpo; 400/404/409 tipados), GetKPI (+tarefas)
└── kpi_handler_test.go
service/
├── kpi_service.go       # pré-condições (metas, trava, em andamento/cooldown), enfileiramento TAREFA, status GERANDO_TAREFAS, execução da etapa (prompt→Ollama→parse→dedup→persistência), projeção de status sucesso/falha, bloqueio de resetMetas
├── kpi_agent.go         # elegibilidade/sequência para tipo TAREFA (metas concluídas; bloqueio apenas com META aberto — REQUISITO não bloqueia)
├── retry.go             # reuso do cooldown por trabalho (sem nova política)
├── claims.go            # claim por KPI mantido (inalterado)
├── errors.go            # novos erros tipados PT-BR (trava, reset bloqueado, sem metas)
├── dedup.go             # dedup por descrição (aplicação + helper de filtro)
└── *_test.go
database/
├── db.go                # CRUD tarefa (inserir/listar/existe), trava por existência, enfileiramento TAREFA, projeção de status
└── db_test.go
models/
├── models.go            # GerarTarefasResponse, TaskResponse, Tarefa, constantes status GERANDO_TAREFAS, tipo TAREFA, CompleteKPIResponse (+Tarefas)
└── models_test.go
ollama/
├── client.go            # GenerateTasks(ctx, prompt) — novo método sobre o builder existente (timeout/context)
└── client_test.go
scripts/
├── schema.sql           # tabela tarefa (+ DROP na ordem das FKs)
├── postman_collection.json  # nova rota + asserts
└── reset.sql            # limpeza da tabela tarefa (prática PoC mantida)
docs/
├── endpoints.md         # Gerar Tarefas + campo tarefas no GET por ID + códigos
├── arquitetura.md       # etapa TAREFA no fluxo do agente
├── dados.md             # tabela tarefa + fluxo de status
└── testes.md            # enumeração dos testes novos
README.md                # endpoints/síntese atualizados
```

**Decisão de estrutura**: Single project (web-service Go) — estrutura existente mantida (`routes→handlers→service→database`, `models` compartilhado, `ollama` confinado). A feature adiciona a tabela `tarefa` (persistência) e os artefatos de spec em `specs/006-kpi-tasks-ollama/`; nenhum diretório novo de código é necessário.

## Rastreamento de complexidade

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| *(nenhuma — Verificação da Constituição sem violações)* | — | — |
