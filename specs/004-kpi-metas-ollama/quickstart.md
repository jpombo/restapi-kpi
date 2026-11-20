# Quickstart — Validação da feature 004 (Geração de Metas e Requisitos via Ollama)

**Data**: 14/11/2026

Guia de validação ponta a ponta da spec [spec.md](./spec.md). Detalhes de shape em [contracts/kpi-api.md](./contracts/kpi-api.md); modelo de dados em [data-model.md](./data-model.md).

## 0. Pré-requisitos

- Go 1.21+; MySQL 8.x acessível conforme env (`DB_*` via `.env`/godotenv)
- Ollama local com o modelo `kpi-requirement-generator` (ver `scripts/Modelfile` e `scripts/ollama.env`) — **opcional** para os testes unitários, necessário para os cenários E2E com geração
- Ambiente PT-BR: datas `dd/mm/yyyy HH:mm`, fuso `America/Sao_Paulo`

## 1. Preparação do banco (DDL idempotente + reset PoC)

```bash
mysql -u restkpi -p < scripts/schema.sql   # cria/recria: kpi (±colunas), trabalho_geracao, índices únicos
mysql -u restkpi -p < scripts/reset.sql    # estado limpo (prática PoC da 003)
```

Esperado: tabelas `kpi` (com `objetivo`; sem `tipo_meta`/`periodicidade`/`formula_calculo`/`unidade_medida_kpi`; `status VARCHAR(20)`), `trabalho_geracao` e índices `uq_meta_kpi_periodo`/`uq_requisito_kpi_codigo` presentes.

## 2. Testes unitários + gate de cobertura (Constituição III)

```bash
gofmt -l . && go vet ./... && go build ./...
go test -count=1 -race ./...
go test -count=1 -coverprofile=/tmp/cov.out \
  -coverpkg=kpi-requirement-generator/{handlers,service,database,models,ollama} \
  ./handlers/ ./service/ ./database/ ./models/ ./ollama/
go tool cover -func=/tmp/cov.out | tail -1   # esperado: ≥ 80%
```

Escopo mínimo coberto pelos testes: validações condicionais (FR-019), atualização/reuso de `objetivo` (FR-020), sequência e retomada por etapa (FR-009/017), dedup (FR-021), coerência de datas — `ano`/`periodo_referencia` ancorados ao ano de criação do KPI (FR-022/SC-013), criação com resposta de 5 campos (SC-007), GET sem `kpi_analisado` (SC-008).

## 3. E2E — Criar KPI com objetivo (SC-001, SC-007, SC-011; US1)

```bash
curl -s -X POST localhost:8080/api/v1/kpis -H 'Content-Type: application/json' -d '{
  "nome": "Controle de qualidade das entregas do projeto X",
  "descricao": "Interrupções pós-entrega",
  "indicador_id": 1,
  "tipo_meta": "MAXIMO",
  "periodicidade": "MENSAL",
  "objetivo": "Quantidade de dias de interrupção após entrega em produção e tempo médio (máx. 5 ocorrências, máx. 60 min), controle por até 3 meses"
}'
```

Esperado: corpo **exatamente** `created_at, id, nome, descricao, status="CRIADO"` (sem `success`/`metas`); resposta imediata mesmo com Ollama parado. Sem `indicador_id` válido → 404; sem `objetivo` → 400.

## 4. E2E — Pipeline automático metas → requisitos (SC-002, SC-009; US1)

```bash
# acompanhar as transições (30s..5min dependendo do hardware)
curl -s localhost:8080/api/v1/kpis/42 | jq '.kpi.status, (.requisitos_gerados // "ausente"), (.metas | length)'
```

Esperado (Ollama saudável): `Gerando Metas` → `Gerando Requisitos` → `PROCESSADO`; metas coerentes com o `objetivo` e **sem duplicatas**; `requisitos_gerados` presente e **sem** `kpi_analisado`; `kpi.objetivo` exposto.

## 5. E2E — Falha na etapa de metas e retry (SC-003; US1)

```bash
pkill ollama   # provocar falha; depois religar
# criar um KPI novo e aguardar a falha:
curl -s localhost:8080/api/v1/kpis/43 | jq '.kpi.status'   # esperado: "Falha Metas"
```

Esperado: status `Falha Metas`, **zero** requisitos gerados, `erro_processamento` com motivo PT-BR; `trabalho_geracao` com `tipo='META'`, `status='FALHA'` e contadores; após religar o Ollama + cooldown (15 min) ou nova chamada manual de `tipo=meta`, a etapa reexecuta sozinha e o pipeline completa (`Gerando Requisitos` → `PROCESSADO`). Falha isolada de requisitos (`Falha Requisitos`, metas preservadas, retry só da etapa) é coberta pelos testes de serviço/agent (`docs/testes.md`).

## 6. E2E — Gerar Estrutura: validações (SC-011; US2)

```bash
B=localhost:8080/api/v1/kpis/42/generate-structure
curl -s -X POST $B -d '{"id":42,"tipo":"meta","resetMetas":true}' -H 'Content-Type: application/json'                    # 400: objetivo obrigatório
curl -s -X POST $B -d '{"id":42,"tipo":"requisito","resetRequisitos":true}' -H 'Content-Type: application/json'           # 400: ao menos tecnico|naotecnico
curl -s -X POST $B -d '{"id":42,"tipo":"meta","tecnico":3}' -H 'Content-Type: application/json'                            # 400: campo fora do escopo
curl -s -X POST $B -d '{"id":42,"tipo":"requisito","resetMetas":true}' -H 'Content-Type: application/json'                 # 400: campo fora do escopo
curl -s -X POST $B -d '{"tipo":"meta"}' -H 'Content-Type: application/json'                                                # 400: campo 'id' é obrigatório
curl -s -X POST $B -d '{"id":43,"tipo":"meta"}' -H 'Content-Type: application/json'                                        # 400: id do corpo difere do id da rota
```

Esperado: 400 com mensagens PT-BR, **nenhum** trabalho criado; `id` não numérico → 400 `"ID inválido"`; `id` inexistente → 404; trabalho em andamento/cooldown → 409.

## 7. E2E — resets, objetivo e anti-duplicidade (SC-005, SC-006, SC-010, SC-012; US2)

```bash
# reset=true por etapa: substitui o conjunto
curl -s -X POST $B -d '{"id":42,"tipo":"meta","resetMetas":true,"objetivo":"novo objetivo"}' -H 'Content-Type: application/json'
curl -s -X POST $B -d '{"id":42,"tipo":"requisito","resetRequisitos":true,"tecnico":4,"naotecnico":2}' -H 'Content-Type: application/json'

# reset=false (default): acréscimo sem duplicar — repetir 2x
curl -s -X POST $B -d '{"id":42,"tipo":"requisito","tecnico":2,"naotecnico":1}' -H 'Content-Type: application/json'

# objetivo: informado com resetMetas=false atualiza o KPI; ausente reusa o gravado
curl -s -X POST $B -d '{"id":42,"tipo":"meta","objetivo":"objetivo revisado"}' -H 'Content-Type: application/json'
curl -s localhost:8080/api/v1/kpis/42 | jq '.kpi.objetivo'    # esperado: "objetivo revisado"
```

Esperado: após `PROCESSADO`, contagens por `(ano, periodo_referencia)` em metas e por `codigo` em requisitos **sem repetição** (SC-010); registros antigos preservados com reset `false`, substituídos com reset `true` (SC-005/006).

## 8. E2E — Consulta (SC-008, SC-009; US3)

```bash
curl -s localhost:8080/api/v1/kpis/42 | jq '.requisitos_gerados | has("kpi_analisado")'   # esperado: false
curl -s localhost:8080/api/v1/kpis    | jq '.data[0] | has("objetivo")'                   # esperado: true
```

## 9. Contrato Postman (Constituição I/IV)

Collection `scripts/postman_collection.json`: rodar a coleção completa — criação (novo shape de 5 campos), Gerar Estrutura (ack + 5 validações 400 + 409), consultas (asserts `objetivo` e ausência de `kpi_analisado`) e cenário E2E até `PROCESSADO`.

## 10. Checagem documental (Constituição IV)

- [x] `docs/endpoints.md` — criação, Gerar Estrutura e consultas com shapes novos
- [x] `docs/dados.md` — `trabalho_geracao`, colunas removidas, fluxo por etapa
- [x] `docs/arquitetura.md` — pipeline metas→requisitos e fila do agente
- [x] `docs/testes.md` — todos os testes novos enumerados (§ por endpoint + §7 estrutura)
- [x] `README.md` — síntese de endpoints atualizada
- [x] `scripts/schema.sql` — DDL novo comentado em PT-BR e idempotente
- [x] Nenhuma data ISO em docs; mensagens da API em PT-BR
