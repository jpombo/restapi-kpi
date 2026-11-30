# Contracts — Inventário canônico de endpoints

**Feature**: 001-project-documentation | **Data**: 2026-11-08

Fonte da verdade: `routes/route.go` (código) e `handlers/kpi_handler.go`
(status/respostas). A documentação de produto (`README.md`, `docs/endpoints.md`)
DEVE espelhar 100% deste contrato (SC-001/SC-004). Prefixo comum: `/api/v1`.
Todas as respostas: `Content-Type: application/json`, corpo em PT-BR.

## 1. `GET /api/v1/health`

- **Propósito**: health check do serviço (fronteira de entrada, sem
  processamento nem persistência).
- **Requisição**: sem corpo.
- **Resposta 200**: `{"status": "healthy", "service": "kpi-requirement-generator"}`

## 2. `POST /api/v1/kpis`

- **Propósito**: criar KPI + metas (persistência em transação) e disparar
  geração assíncrona de requisitos via Ollama (fronteiras: entrada,
  persistência, processamento assíncrono, retorno).
- **Requisição (obrigatórios)**: `nome`, `indicador_id`, `tipo_meta`,
  `periodicidade`; opcionais: `descricao`, `formula_calculo`,
  `unidade_medida_kpi`; `metas[]` (lista de metas do KPI).
- **Status**:
  - `200` — KPI e metas persistidos; corpo: `CompleteKPIResponse`
    (`kpi`, `metas`, `success: true`, `message`).
  - `400` — JSON inválido ou campo obrigatório ausente
    (`{"success": false, "error": "...", "timestamp": "..."}`).
  - `304` — falha de persistência (indicador inexistente, erro de transação);
    mensagem `Falha ao inserir dados: ...`.
- **Nota**: o status imediato refere-se à persistência; a geração de
  requisitos segue em segundo plano (sucesso/falha dela só aparece em log e na
  tabela `requisito_kpi`).

## 3. `GET /api/v1/kpis`

- **Propósito**: listar KPIs ativos (fronteira de persistência → retorno).
- **Requisição**: sem corpo.
- **Status**:
  - `200` — `{"success": true, "data": [KPIResponse...], "count": N}`.
  - `500` — falha interna de leitura.

## 4. `GET /api/v1/kpis/{id}`

- **Propósito**: buscar KPI com metas por ID (persistência → retorno).
- **Requisição**: `id` numérico na rota.
- **Status**:
  - `200` — `CompleteKPIResponse` (`kpi`, `metas`, `success: true`).
  - `400` — `id` não numérico (`ID inválido`).
  - `404` — KPI inexistente (`KPI não encontrado: ...`).

## 5. `POST /api/v1/kpis/{id}/generate-requirements`

- **Propósito**: gerar requisitos via Ollama de forma **síncrona** para um KPI
  existente e persisti-los (fronteiras: entrada, processamento, persistência,
  retorno — fluxo síncrono completo).
- **Requisição**: `id` numérico na rota, sem corpo.
- **Status**:
  - `200` — `{"success": true, "kpi_id": N, "requisitos": {...}, "message":
    "Requisitos gerados com sucesso"}`.
  - `400` — `id` não numérico.
  - `304` — falha em qualquer etapa (`Erro ao gerar requisitos: ...`).

## Sincronia

Este contrato deve coincidir com as requisições de
`scripts/postman_collection.json` (5 itens: Health Check, Criar KPI com Metas,
Listar KPIs, Buscar KPI por ID, Gerar Requisitos para KPI existente). Qualquer
divergência observada entre código, coleção e documentação é **reportada**,
não corrigida nesta feature (clarificação Q1).
