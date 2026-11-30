# Contrato: API de Tarefas do KPI (feature 006)

**Feature**: `006-kpi-tasks-ollama` | **Data**: 25/11/2026
**Base**: contrato existente documentado em `docs/endpoints.md` e executável em `scripts/postman_collection.json`; envelope de erro inalterado `{success:false, error, timestamp}` (`respondWithError`); mensagens em PT-BR (Constituição VI); datas/horas em `dd/mm/yyyy HH:mm`, fuso `America/Sao_Paulo` (Constituição VI).

## 1. Resumo das mudanças

| Endpoint | Mudança |
|---|---|
| `POST /api/v1/kpis/{id}/generate-tasks` | **Gerar Tarefas** (novo): sem corpo; enfileira a etapa TAREFA e retorna ack assíncrono |
| `GET /api/v1/kpis/{id}` | + campo **`tarefas`** (`omitempty`; lista completa, sem paginação) |
| `GET /api/v1/kpis` | **inalterado** — nenhuma tarefa na lista |
| Demais endpoints | inalterados, salvo **409** de `resetMetas` com tarefas (ver §5) |

## 2. Status (valores do contrato — inclusão nova)

| Valor | Significado |
|---|---|
| `GERANDO_TAREFAS` | etapa de tarefas em execução (novo; valor definido pelo usuário em 25/11/2026) |
| demais valores | inalterados: `CRIADO`, `Gerando Metas`, `Falha Metas`, `Gerando Requisitos`, `Falha Requisitos`, `PROCESSADO` |

Observações:
- `GERANDO_TAREFAS` nasce de `PROCESSADO` no aceite e retorna a `PROCESSADO` em sucesso e falha; entre o aceite e o início da etapa, outra etapa da fila única pode projetar transitoriamente seu próprio status (spec FR-003) — a integridade é preservada pelo claim por KPI.
- Em falha, `erro_processamento` (campo já existente, `omitempty`) expõe o motivo PT-BR da última falha de geração de tarefas.

## 3. `POST /api/v1/kpis/{id}/generate-tasks` — Gerar Tarefas

- **Request**: sem corpo (apenas o `id` na rota; `Content-Type` não é exigido).
- **Efeitos no servidor** (transação única): valida pré-condições → grava `kpi.status = GERANDO_TAREFAS` → enfileira trabalho `tipo=TAREFA`, `origem=MANUAL` → commit → notifica o agente (best-effort; a varredura de 60 s recupera não notificados). O Ollama **não** é chamado nesta requisição.

Resposta de sucesso (200) — mesmo shape do ack de Gerar Estrutura:

```json
{
  "success": true,
  "message": "Geração de tarefas registrada com sucesso",
  "trabalho_id": 17,
  "kpi_id": 42,
  "status": "GERANDO_TAREFAS"
}
```

| Campo | Tipo | Observação |
|---|---|---|
| `success` | bool | `true` |
| `message` | string | confirmação em PT-BR |
| `trabalho_id` | number | registro enfileirado na fila de geração |
| `kpi_id` | number | KPI alvo |
| `status` | string | `GERANDO_TAREFAS` no momento do aceite |

Erros (envelope inalterado) — ordem de verificação (research R6):

| Status | Quando | Mensagem (PT-BR) |
|---|---|---|
| `400` | `id` não numérico | `"ID inválido"` |
| `404` | KPI inexistente | `"KPI não encontrado: ..."` |
| `409` | **sem metas** (`CRIADO` / `Gerando Metas` / `Falha Metas` — lista vazia; Ollama nunca acionado) | `"KPI possui problemas: nenhuma meta registrada para geração de tarefas"` |
| `409` | **trava ativa** (≥1 tarefa persistida) | `"Tarefas já geradas para este KPI"` |
| `409` | **em andamento** (`GERANDO_TAREFAS` ou claim ocupado por outra geração) | `"Já há um processamento em andamento para este KPI"` |
| `409` | **cooldown** (etapa TAREFA em FALHA aguardando retentativa) | `"Novo processamento disponível"` |
| `500` | falha inesperada de persistência | mensagem amigável + detalhe no log |

## 4. `GET /api/v1/kpis/{id}` — campo `tarefas`

Novo campo no `CompleteKPIResponse` (aditivo — clientes antigos continuam válidos):

```json
{
  "kpi": { "...": "..." },
  "requisitos_gerados": { "...": "..." },
  "metas": [ { "...": "..." } ],
  "tarefas": [
    {
      "id": 3,
      "titulo": "Análise e revisão do atual processo",
      "descricao": "Revisar o atual processo de monitoramento de problemas/falhas; Identificar os principais motivos de falhas ou problemas atuais",
      "data_criacao": "25/11/2026 14:30"
    }
  ],
  "success": true
}
```

| Regra | Detalhe |
|---|---|
| Presença | `omitempty` — **omitido** quando o KPI nunca gerou tarefas; presente com array (possivelmente vazio? **não**: com trava derivada, ≥1 tarefa) quando existirem |
| Ordenação | ordem de persistência (`id` crescente) — sem garantia semântica além da ordem de inserção |
| Paginação | **nenhuma** — lista completa (FR-011) |
| Lista (`GET /api/v1/kpis`) | inalterada — sem campo de tarefas |

## 5. Interações com endpoints existentes

| Situação | Comportamento |
|---|---|
| `POST .../generate-structure` com `tipo=meta&resetMetas=true` para KPI **com** tarefas | **409** — `"Não é possível resetar metas: o KPI possui tarefas geradas"` (novo erro tipado) |
| `POST .../generate-structure` durante `GERANDO_TAREFAS` (ou vice-versa) | **409** — `"Já há um processamento em andamento para este KPI"` (claim/status) |
| `POST .../generate-tasks` com etapa `META`/`REQUISITO` em processamento (claim ocupado) | **409** — "Já há um processamento em andamento para este KPI" (caso "em andamento" da §3) |
| `POST .../generate-tasks` durante cooldown de `META`/`REQUISITO` | **não bloqueia** — a etapa `TAREFA` é enfileirada normalmente; apenas o cooldown da própria etapa de tarefas gera 409 (§3) |
| Exclusão do KPI com tarefas | bloqueada pela integridade referencial (FK `RESTRICT`); não há endpoint de exclusão hoje |

## 6. Formato do prompt/saída do Ollama (interno, para testes de contrato do serviço)

- **Prompt**: bloco de metas em lista numerada (`1. **título**: descrição`) + instrução de saída JSON.
- **Saída exigida**: `{"tarefas":[{"titulo":"...","descricao":"..."}]}` — JSON estrito; itens com `titulo`/`descricao` não vazios; `titulo ≤ 255`, `descricao ≤ 500`.
- **Fora do contrato**: texto livre/markdown, campos extras são ignorados? **Não** — campos ausentes ou tipos errados = falha da etapa (nada persistido); campos extras são tolerados (decode ignora desconhecidos).
- **Dedup**: descrições repetidas (existentes no KPI ou na própria resposta) são descartadas — primeira ocorrência vence; resposta final com **0 tarefas válidas** conclui sem travar (R3).
