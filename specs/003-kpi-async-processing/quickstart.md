# Quickstart — Validação da feature 003 (Processamento Assíncrono de KPI)

**Feature**: `003-kpi-async-processing` | **Data**: 13/11/2026
**Contrato**: [contracts/kpi-api.md](./contracts/kpi-api.md) | **Dados**: [data-model.md](./data-model.md)

Guia de execução/validação ponta a ponta. Não contém código de implementação — os passos provam os cenários do spec (SC-001…SC-012) em ambiente de dev.

## 0. Pré-requisitos

- Go 1.21+ (`go version`)
- MySQL 8.x acessível com usuário `restkpi` (ver `scripts/schema.sql`)
- Ollama **opcional** para os testes unitários (**obrigatório apenas** nos cenários E2E de PROCESSADO/FALHA real)
- Variáveis conforme `README.md`/`config`: `DB_*`, `OLLAMA_URL`, `OLLAMA_MODEL`, `OLLAMA_TIMEOUT`

## 1. Preparação do banco (inclui reset histórico — FR-014/SC-012)

```bash
# Destrói o schema antigo (ambiente PoC; dados são resetados por requisito da spec)
mysql -u restkpi -p -e "DROP DATABASE IF EXISTS restmetas"
mysql -u restkpi -p < scripts/schema.sql
mysql -u restkpi -p < scripts/reset.sql   # idempotente; deve ser no-op após o rebuild
```

**Esperado**: sem erros; `SHOW COLUMNS FROM kpi` lista `status`, `tentativas_falha`, `ultimo_erro`, `data_ultima_tentativa`; rodar `reset.sql` de novo também sem erro (idempotência).

## 2. Testes unitários + gate de cobertura (Constituição III)

```bash
go build ./... && go vet ./...
go test -count=1 -race ./handlers/... ./service/... ./database/... ./models/... ./ollama/...

go test -count=1 -race \
  -coverpkg=kpi-requirement-generator/{handlers,service,database,models,ollama} \
  -coverprofile=coverage.out ./handlers/... ./service/... ./database/... ./models/... ./ollama/...
go tool cover -func=coverage.out | tail -n 1
```

**Esperado**: build/vet limpos; testes verdes; cobertura **≥ 80.0%** (gate de `docs/testes.md`). Casos mínimos novos presentes: transições de status, elegibilidade de cooldown (15 min/24 h), claims sob concorrência (`-race`), substituição de requisitos no mesmo `tx`, cancelamento de shutdown, respostas 409, ctx do Ollama.

## 3. E2E — criação desacoplada (SC-001, SC-002, SC-007, US1/US4)

```bash
go run .   # em outro terminal, com Ollama parado ou apontado para porta morta
curl -s -X POST localhost:8080/api/v1/kpis -H 'Content-Type: application/json' -d @exemplo.json
```

**Esperado**: resposta **200 em < 2 s** com `kpi.id` numérico e `kpi.status = "CRIADO"`; `GET /api/v1/kpis/{id}` mostra metas gravadas e `status = "CRIADO"` (nenhuma chamada ao Ollama). Requer `indicador` válido existente (seed via SQL).

## 4. E2E — agente processa CRIADO (SC-003, US2)

Com Ollama saudável: deixar o agente rodar (ticker 60 s).

**Esperado**: sem ação manual, o KPI criado no passo 3 transiciona para `status = "PROCESSADO"`; `GET` por ID traz `requisitos_gerados` com exatamente UM conjunto vigente (SC-009) e `erro_processamento` ausente — a lista (`GET /kpis`, shape `KPIResponse`) não inclui requisitos.

## 5. E2E — FALHA + retry com degradação (SC-004, SC-011, FR-006)

Apontar `OLLAMA_URL` para porta inválida/reiniciar o Ollama com erro e criar/gerar um KPI.

**Esperado**:
1. `status = "FALHA"`, `erro_processamento` presente em PT-BR nas consultas por ID e lista (SC-011), contador interno = 1;
2. nova chamada manual ao endpoint de geração **imediatamente** → **409** com mensagem de cooldown (contrato §5);
3. após 15 min (testado por lógica de cooldown nos testes unitários, não espera real), nova tentativa falha incrementa o contador; com contador ≥ 6 a janela passa a 24 h (regra `Cooldown` em `service/retry.go` — coberta por testes puros);
4. restaurar Ollama → tentativa elegível conclui em `PROCESSADO`, `ultimo_erro` limpo.

## 6. E2E — coordenação manual × agente (SC-010, FR-017)

Teste de serviço (fake bloqueante, padrão `waitCalled` de `service/fakes_test.go`): iniciar geração e, com o Ollama fake em bloqueio, chamar o endpoint manual para o mesmo KPI.

**Esperado**: segunda chamada retorna **409** `Já há um processamento em andamento para este KPI`; zero execuções paralelas do gerador para o mesmo `kpi_id`; ao liberar o fake, claim é liberado e uma nova chamada é aceita.

## 7. E2E — encerramento limpo (SC-005, US3)

```bash
go run . &   # criar 1 KPI CRIADO e 1 em FALHA elegível
# 10 ciclos consecutivos de encerramento/retomada (SC-005 exige 10):
for i in $(seq 1 10); do
  kill -INT <pid>          # ou kill -TERM
  wait <pid>
  pgrep -af 'restapi-kpi|main'   # após cada ciclo: esperado NENHUM processo sobrando
  go run . &               # reiniciar; pendentes CRIADO/FALHA devem ser retomados (FR-011)
  pid=$!
done
```

**Esperado**: cada término ocorre em segundos (shutdown gracioso, sem esperar timeout do Ollama); **após cada um dos 10 ciclos**, `pgrep` não encontra processos filhos/órfãos (SC-005: 0 ghost processes); ao reiniciar, os KPIs pendentes (`CRIADO`/`FALHA`) são retomados sem perda de estado (FR-011).

## 8. E2E — contrato Postman (Constituição I/IV)

Abrir `scripts/postman_collection.json` no Postman e rodar a coleção.

**Esperado**: todos os 5 requests verdes; asserts novos de `status` (`CRIADO` na criação; campo presente no get/list); documentação do cenário 409 no request de geração.

## 9. Checagem documental (Constituição IV)

- [x] `scripts/schema.sql` com colunas novas e comentários PT-BR
- [x] `scripts/reset.sql` novo, comentado, idempotente (validado 2× seguidas)
- [x] `docs/endpoints.md` com campos novos + 409
- [x] `docs/arquitetura.md`/README com agente + graceful shutdown
- [x] `scripts/postman_collection.json` sincronizado (newman: 5/5 requests, 14/14 asserts)
- [ ] PR descreve gate de cobertura executado (≥ 80%) — *pendente de PR (não
      criado nesta sessão); gate executado com **88,3%** no T040 e registrado
      no relatório de conclusão*
