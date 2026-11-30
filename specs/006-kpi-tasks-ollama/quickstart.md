# Quickstart — Validação da Feature 006-kpi-tasks-ollama

Guia de execução/validação ponta a ponta. Contrato completo: [`contracts/kpi-tasks-api.md`](./contracts/kpi-tasks-api.md); modelo: [`data-model.md`](./data-model.md). Sem código de implementação — os corpos de serviço/handler vivem na implementação e em `tasks.md` (Fase 2).

## Pré-requisitos

- Go 1.21+ (build/teste) e MySQL 8.x (execução).
- Ollama acessível (`OLLAMA_URL`, modelo `OLLAMA_MODEL`, timeout `OLLAMA_TIMEOUT`) — **opcional** para os testes automatizados (fakes), **obrigatório** apenas para o cenário E2E completo.
- Variáveis de ambiente conforme `README.md` (`DB_*`, `OLLAMA_*`).

## Setup

```bash
# 1. Schema (idempotente — reexecutável; inclui a nova tabela tarefa)
mysql -u restkpi -p < scripts/schema.sql

# 2. Build + portões de qualidade (Constituição: gate de compilação/cobertura)
go build ./... && go vet ./...
go test -count=1 -race -cover ./...

# 3. Executar o serviço (agente em background incluído)
go run .
```

## Cenários de validação automatizados (sem Ollama)

```bash
go test -count=1 -race ./handlers/ ./service/ ./database/ ./models/ ./ollama/
```

Cobertura esperada (≥ 80% exigido): pré-condições 400/404/409 do novo endpoint, transições `GERANDO_TAREFAS`↔`PROCESSADO` (sucesso e falha), parse JSON estrito (válido/inválido/vazio), dedup por descrição (existente + intra-resposta), trava com ≥1 e com 0 tarefas, bloqueio de `resetMetas`, presença/ausência do campo `tarefas`.

## Cenário E2E — fluxo feliz (com Ollama)

1. **Criar KPI** (`POST /api/v1/kpis`) → 200 com `status: "CRIADO"`.
2. **Aguardar** até `GET /api/v1/kpis/{id}` retornar `status: "PROCESSADO"` com `metas` não vazias (pipeline metas→requisitos; ordem de minutos).
3. **Gerar tarefas** (`POST /api/v1/kpis/{id}/generate-tasks`) → esperado **200**:
   `{"success":true, "message":"...", "trabalho_id":N, "kpi_id":N, "status":"GERANDO_TAREFAS"}`.
4. **Consultar durante a execução da etapa** (`GET /api/v1/kpis/{id}`) → `status: "GERANDO_TAREFAS"` e campo `tarefas` ausente (FR-003/FR-011).
5. **Consultar após concluir** → `status: "PROCESSADO"` e `tarefas[]` presente com `id`, `titulo`, `descricao`, `data_criacao` em `dd/mm/yyyy HH:mm` (FR-007/FR-011).
6. **Rechamar Gerar Tarefas** → esperado **409** `"Tarefas já geradas para este KPI"` (trava — SC-004).
7. **Resetar metas** (`POST .../generate-structure` com `tipo=meta`, `resetMetas=true`) → esperado **409** de bloqueio; metas e tarefas intactas (SC-008).
8. **Consultar a lista** (`GET /api/v1/kpis`) → resposta idêntica à atual, sem tarefas (FR-011).

## Cenário de pré-condições (409/404/400)

| Passo | Ação | Esperado |
|---|---|---|
| 1 | `generate-tasks` com `id` não numérico | `400 "ID inválido"` |
| 2 | `generate-tasks` para `id` inexistente | `404 "KPI não encontrado"` |
| 3 | `generate-tasks` para KPI recém-criado (sem metas) | `409 "KPI possui problemas: nenhuma meta registrada..."` — **nenhuma** chamada ao Ollama (SC-004) |
| 4 | Duas chamadas simultâneas para o mesmo KPI processado | uma → 200; outra → `409 "Já há um processamento..."` |

## Cenário de falha (com Ollama induzido a falhar)

1. Aponte `OLLAMA_URL` para endpoint inválido/pare e execute os passos 1–3 do fluxo feliz.
2. Esperado: em até ~1 ciclo do agente (60 s) + timeout, `GET` retorna `status: "PROCESSADO"` com `erro_processamento` (motivo PT-BR) e **`tarefas` ausente**; `trabalho_geracao` da etapa em `FALHA` (retentativa por cooldown).
3. **0** linhas na tabela `tarefa` (rollback atômico — SC-005).
4. Corrija `OLLAMA_URL` e aguarde a retentativa (cooldown 15 min) ou revalide após reenfileiramento: a geração completa e o `erro_processamento` desaparece (campo `omitempty`).

## Cenário de proteções (US3)

1. Com um KPI com tarefas persistidas, executar no MySQL `DELETE FROM kpi WHERE id = ?;` → esperado erro **1451** — exclusão bloqueada (FR-012). *Nota (execução em 30/11/2026)*: havendo também metas/requisitos, o MySQL reporta primeiro o `fk_meta_kpi` (igualmente `ON DELETE RESTRICT`); com a `tarefa` como única filha restante, o erro nomeia `fk_tarefa_kpi` (`ON DELETE RESTRICT`) — a proteção vale para as duas FKs (mesmo código 1451).
2. `generate-structure` com `tipo=meta`, `resetMetas=true` → **409** `"Não é possível resetar metas: o KPI possui tarefas geradas"` (passo 7 do fluxo feliz; SC-008).
3. `generate-structure` durante `GERANDO_TAREFAS` → **409** `"Já há um processamento em andamento para este KPI"` (FR-012).

## Validação de contrato (Postman)

1. Abra `scripts/postman_collection.json` (atualizado na mesma mudança — Constituição IV).
2. Execute a pasta **Gerar Tarefas**: requests de sucesso (ack 200), cada 409 (sem metas / trava / em andamento / cooldown), o 400 de ID inválido e o 404.
3. Execute a consulta **Obter KPI por ID** e valide o assert do campo `tarefas` (presente/ausente) e a ausência do campo na lista.

As pré-condições dos 409 usam as variáveis da coleção: `kpiIdTarefas` (KPI
com tarefas), `kpiIdEmAndamento` (janela `GERANDO_TAREFAS` — chame
`generate-tasks` logo antes de rodar) e `kpiIdCooldown` (etapa `TAREFA` em
`FALHA`); o 409 de sem metas usa o KPI recém-criado pela própria coleção.
Via CLI:

```bash
npx newman run scripts/postman_collection.json \
  --env-var kpiIdTarefas=<id com tarefas> \
  --env-var kpiIdEmAndamento=<id em GERANDO_TAREFAS> \
  --env-var kpiIdCooldown=<id com etapa TAREFA em FALHA>
```

## Resultado da execução (30/11/2026)

| Cenário | Resultado |
|---|---|
| Pré-condições `400`/`404` | ✓ `ID inválido` e `KPI não encontrado: 999999` |
| Sem metas → 409 (Ollama não acionado) | ✓ mensagem exata, KPI recém-criado |
| Fluxo feliz (ack 200 → `GERANDO_TAREFAS` → `PROCESSADO` + `tarefas[]`) | ✓ ack de 5 campos; 4 tarefas com `dd/mm/aaaa HH:mm`; `tarefas` ausente durante a etapa |
| Rechamada → 409 trava | ✓ `Tarefas já geradas para este KPI` |
| Rechamada imediata → 409 em andamento | ✓ `Já há um processamento em andamento para este KPI` |
| `resetMetas=true` com tarefas → 409 | ✓ metas (3) e tarefas (4) intactas |
| Lista `GET /kpis` inalterada | ✓ nenhum item com `tarefas` |
| FK `RESTRICT` | ✓ erro 1451 (ver nota no cenário de proteções) |
| Falha com `OLLAMA_URL` inválido | ✓ `PROCESSADO` + `erro_processamento` PT-BR, **0** tarefas (rollback), trabalho `FALHA` |
| Rechamada em cooldown → 409 | ✓ `Novo processamento disponível após 30/11/2026 09:33` |
| Retentativa por cooldown | ✓ após 15 min: `PROCESSADO` + 6 tarefas e `erro_processamento` removido (`omitempty`) |
| Postman (newman) | ✓ 24 requests, 54 asserts, **0 falhas** |

## Sincronismo de artefatos (checklist de entrega)

- [x] `scripts/schema.sql` com a tabela `tarefa` (reexecutável)
- [x] `scripts/postman_collection.json` com a nova rota e asserts
- [x] `docs/endpoints.md` (Gerar Tarefas + `tarefas` + códigos), `docs/arquitetura.md`, `docs/dados.md`, `docs/testes.md`, `README.md`
- [x] Cobertura ≥ 80%, `go vet`, `go build` limpos
