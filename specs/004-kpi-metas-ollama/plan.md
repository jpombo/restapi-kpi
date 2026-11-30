# Plano de Implementação: Geração de Metas e Requisitos via Ollama a partir do Objetivo

**Branch**: `004-kpi-metas-ollama` | **Data**: 14/11/2026 | **Especificação**: [spec.md](./spec.md)

**Entrada**: Especificação da feature em `/specs/004-kpi-metas-ollama/spec.md`

## Resumo

Substituir a lista de metas enviada na criação pelo campo `objetivo` e orquestrar as duas gerações do Ollama (metas → requisitos) com estado por etapa: `POST /api/v1/kpis` ("Criar KPI") grava apenas o KPI (com `objetivo`; sem `tipo_meta`/`periodicidade` em suas colunas, sem `formula_calculo`/`unidade_medida_kpi`) e retorna resposta reduzida (`created_at, id, nome, descricao, status`); a criação enfileira trabalhos que um agente em segundo plano processa **em sequência** — novo serviço de criação de metas com template de prompt que recebe o `objetivo`, e depois o serviço existente de requisitos (agora com quantidades `tecnico`/`naotecnico`). Novo endpoint **Gerar Estrutura** (`generate-structure`) com `tipo`, `resetMetas`/`resetRequisitos` (default `false`), obrigatoriedade condicional e atualização/reuso de `objetivo`; nova tabela `trabalho_geracao` alimenta o agente e carrega a política de retentativa por etapa (reuso do cooldown existente). Status por etapa (`Gerando Metas`/`Falha Metas`/`Gerando Requisitos`/`Falha Requisitos`, além de `CRIADO`/`PROCESSADO`), reexecução sensível à etapa, anti-duplicidade de metas/requisitos em duas camadas (aplicação + índices únicos), remoção de `kpi_analisado` de `requisitos_gerados` e exposição de `objetivo` nas consultas.

## Contexto Técnico

**Linguagem/Versão**: Go 1.21 (módulo `kpi-requirement-generator`)

**Dependências primárias**: `gorilla/mux` (roteamento), `go-sql-driver/mysql` (MySQL 8), `godotenv` (env vars), `go-sqlmock`/`httptest` em testes (sem dependências novas)

**Persistência**: MySQL 8.x, database `restmetas` — nova tabela `trabalho_geracao`; alterações em `kpi` (+`objetivo`; −`tipo_meta`, −`periodicidade`, −`formula_calculo`, −`unidade_medida_kpi`; `status` alargado para os valores por etapa); índices únicos anti-duplicidade em `meta` e `requisito_kpi`; DDL idempotente em `scripts/schema.sql`

**Testes**: `go test -count=1 -race ./...`, cobertura agregada ≥ 80% (Constituição III), red-green por comportamento novo, fakes (`service/fakes_test.go`) para Ollama e sqlmock para MySQL

**Plataforma alvo**: Linux servidor (PoC local — máquina Ubuntu antiga; Ollama sequencial, sem paralelismo ilimitado)

**Tipo de projeto**: web-service (API HTTP + agente em background na mesma binária)

**Metas de desempenho**: sem SLA de latência de geração (decisão 003 mantida); criação de KPI imediata (não aguarda Ollama)

**Restrições**: construir/testar sem Ollama rodando; chamadas Ollama exclusivamente em `ollama/client.go` com timeout (`OLLAMA_TIMEOUT`); sequência metas→requisitos sem paralelismo; PT-BR em toda comunicação humana; cobertura ≥ 80%; `schema.sql` + Postman na mesma mudança

**Escala/Escopo**: PoC local — dezenas de KPIs, dezenas de metas/requisitos por KPI; endpoints alterados: criação (payload/resposta), geração (renomeado), consultas (± `objetivo`/`kpi_analisado`); ~6 pacotes Go tocados

## Verificação da Constituição

*PORTÃO: deve passar antes da pesquisa da Fase 0. Re-check após o design da Fase 1.*

| # | Princípio | Status | Evidência no design |
|---|-----------|--------|---------------------|
| I | Endpoint-Driven Contracts | PASS | Shape de todos os payloads/respostas novos definidos em `models/` (novo `GerarEstruturaRequest`, novo `GerarEstruturaResponse` de ack, novo `CreateKPIResponse` reduzido) e validados em `handlers/` (obrigatoriedade condicional dos resets, combinações `tipo`×campos); `scripts/postman_collection.json` atualizado na mesma mudança (criação renomeada, rota `generate-structure`, asserts); orquestração em `service/`, persistência em `database/`. |
| II | Data Integrity & Schema Discipline | PASS | Queries parametrizadas (`?`); `scripts/schema.sql` na mesma mudança (tabela `trabalho_geracao`, alterações de `kpi`, índices únicos) com estilo idempotente; segredos só em env vars. |
| III | Test-First with Coverage Gate | PASS | Comportamento novo (validações condicionais, pipeline por etapa, dedup, reset, status, remoção de `kpi_analisado`) com testes red-green; Ollama isolado em `RequirementGenerator` (fakes por etapa) e MySQL em sqlmock; gate ≥ 80%. |
| IV | Documentation-in-Change | PASS | Contrato (`contracts/kpi-api.md`), `docs/endpoints.md`, `docs/arquitetura.md`, `docs/dados.md`, `docs/testes.md`, `README.md`, `scripts/schema.sql` comentado e Postman na mesma mudança. |
| V | Ollama Integration Resilience | PASS | Metas e requisitos passam exclusivamente por `ollama/client.go` (método novo sobre o mesmo builder com timeout/context); agente sequencial (1 trabalho por vez, claim por KPI); idempotência/anti-duplicidade explícita (FR-021 — índices únicos + dedup em memória), coerência de status em caso de falha parcial. |
| VI | PT-BR Localization | PASS | Valores de status expostos em PT-BR conforme spec (`Gerando Metas` etc.), mensagens de erro/validação em PT-BR, datas `dd/mm/yyyy` + fuso `America/Sao_Paulo` (padrão `MarshalJSON` existente), docs e comentários PT-BR; identificadores de código em inglês (Go). |

**Resultado do portão**: PASS — sem violações; nada a justificar em Rastreamento de complexidade.

## Estrutura do Projeto

### Documentação (esta feature)

```text
specs/004-kpi-metas-ollama/
├── plan.md              # Este arquivo (/speckit.plan command saída)
├── research.md          # Fase 0 saída (comando /speckit.plan)
├── data-model.md        # Fase 1 saída (comando /speckit.plan)
├── quickstart.md        # Fase 1 saída (comando /speckit.plan)
├── contracts/           # Fase 1 saída (comando /speckit.plan)
│   └── kpi-api.md
└── tasks.md             # Fase 2 saída (comando /speckit.tasks — NÃO criado por /speckit.plan)
```

### Código-fonte (raiz do repositório)

```text
main.go                  # wiring: rotas, agente, shutdown (inalterado salvo novas dependências de serviço)
routes/
└── route.go             # rename rota generate-requirements → generate-structure
handlers/
├── kpi_handler.go       # criar KPI (payload/resposta novos), gerar estrutura (validações), consultas (±objetivo, −kpi_analisado)
└── kpi_handler_test.go
service/
├── kpi_service.go       # criação sem metas + enfileiramento; geração de metas; reset; dedup; transições por etapa
├── kpi_agent.go         # varre trabalho_geracao (sequência meta→req, elegibilidade por etapa, retomada)
├── retry.go             # reuso do cooldown por trabalho (estado por etapa)
├── claims.go            # claim por KPI mantido
├── errors.go            # novos erros de validação condicional (PT-BR)
├── dedup.go             # dedup em memória por conjunto (FR-021) + helpers de filtro anti-duplicidade
├── fakes_test.go        # fake de metas + requisições
└── *_test.go
database/
├── db.go                # CRUD trabalho_geracao, enqueue, dedup/índices, transações por etapa
└── db_test.go
models/
├── models.go            # CreateKPIRequest (+objetivo −metas), KPI (+objetivo −4 colunas), GerarEstruturaRequest, GerarEstruturaResponse, status por etapa, GeneratedRequirements (−kpi_analisado), CreateKPIResponse
└── models_test.go
ollama/
├── client.go            # método de geração de metas (builder compartilhado, timeout/context)
└── client_test.go
scripts/
├── schema.sql           # trabalho_geracao + alterações kpi + índices únicos
├── postman_collection.json  # renomes/payloads/asserts novos
└── reset.sql            # reset de dados (prática PoC mantida)
docs/
├── endpoints.md         # Criar KPI, Gerar Estrutura, consultas
├── arquitetura.md       # pipeline metas→requisitos + tabela de trabalhos
├── dados.md             # schema + fluxos novos
└── testes.md            # enumeração dos testes novos
README.md                # endpoints/síntese atualizados
```

**Decisão de estrutura**: Single project (web-service Go) — estrutura existente mantida (`routes→handlers→service→database`, `models` compartilhado, `ollama` confinado). A feature adiciona a tabela `trabalho_geracao` (persistência) e os artefatos de spec em `specs/004-kpi-metas-ollama/`; nenhum diretório novo de código é necessário.

## Rastreamento de complexidade

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| *(nenhuma — Verificação da Constituição sem violações)* | — | — |
