# Contracts — Contratos de fronteira e condicionais de erro

**Feature**: 002-unit-test-coverage | **Data**: 2026-11-08

Fonte da verdade: `handlers/kpi_handler.go` (status/mensagens) e
`ollama/client.go` (fronteira externa). Este inventário é a base dos testes de
fronteira (FR-003) e é espelhado duravelmente em `docs/testes.md` (FR-011,
clarificação Q4). **Restrição de teste**: por ponto de entrada, validar apenas
(a) contratos de envio dos dados e (b) condicionais de tratativa de erros —
nenhuma asserção de lógica interna (FR-003/SC-004).

> Contratos completos de payload/status dos endpoints também estão em
> `specs/001-project-documentation/contracts/endpoints.md`; este documento
> restringe-se ao que os testes de fronteira DEVEM asserir.

## 1. `POST /api/v1/kpis` (criação)

**Contrato de envio**

- Corpo decodificável em JSON com: `nome`, `indicador_id`, `tipo_meta`,
  `periodicidade` (obrigatórios); `descricao`, `formula_calculo`,
  `unidade_medida_kpi`, `metas[]` (opcionais).
- Sucesso → `200` com `CompleteKPIResponse`: `kpi` (id, nome, descricao,
  indicador_id, tipo_meta, periodicidade, created_at), `metas[]`,
  `success: true`, `message` PT-BR.

**Condicionais de erro**

| Falha na fronteira | Status | Corpo esperado |
|--------------------|--------|----------------|
| Corpo não é JSON válido (vazio/ilegível) | 400 | `success: false`, `error` contendo `JSON inválido: ...`, `timestamp` |
| Campo obrigatório ausente (`nome`, `indicador_id`, `tipo_meta`, `periodicidade` — testar cada um) | 400 | `error` nomeando o campo: `campo '<nome>' é obrigatório` |
| Serviço reporta falha de persistência | 304 | **vazio** (HTTP 304 não transporta corpo); prefixo `Falha ao inserir dados: ...` em log |

## 2. `GET /api/v1/kpis` (listagem)

**Contrato de envio**: requisição sem corpo.

**Condicionais de erro**

| Falha na fronteira | Status | Corpo esperado |
|--------------------|--------|----------------|
| Serviço reporta erro de leitura | 500 | `error` contendo `Erro ao buscar KPIs: ...` |

Sucesso → `200` com `{"success": true, "data": [...], "count": N}`.

## 3. `GET /api/v1/kpis/{id}` (busca)

**Contrato de envio**: `id` numérico na rota.

**Condicionais de erro**

| Falha na fronteira | Status | Corpo esperado |
|--------------------|--------|----------------|
| `id` não numérico | 400 | `error`: `ID inválido` |
| Serviço reporta KPI inexistente | 404 | `error` iniciando por `KPI não encontrado: ...` |

Sucesso → `200` com `CompleteKPIResponse` (`kpi`, `metas`, `success: true`).

## 4. `POST /api/v1/kpis/{id}/generate-requirements` (geração síncrona)

**Contrato de envio**: `id` numérico na rota, sem corpo.

**Condicionais de erro**

| Falha na fronteira | Status | Corpo esperado |
|--------------------|--------|----------------|
| `id` não numérico | 400 | `error`: `ID inválido` |
| Serviço reporta falha em qualquer etapa | 304 | **vazio** (HTTP 304 não transporta corpo); prefixo `Erro ao gerar requisitos: ...` em log |

Sucesso → `200` com `{"success": true, "kpi_id": N, "requisitos": {...},
"message": "Requisitos gerados com sucesso"}`.

## 5. `GET /api/v1/health`

**Contrato de envio**: sem corpo.

**Condicionais de erro**: nenhuma ramificação de erro no handler.

Sucesso → `200` com `{"status": "healthy", "service":
"kpi-requirement-generator"}`.

## 6. Fronteira externa — cliente Ollama (`ollama/client.go`)

**Contrato de envio** (requisição para `/api/generate`):

- `{"model": <model>, "prompt": <kpiJSON>, "stream": <bool>,
  "temperature": 0.3}` — `Content-Type: application/json`.
- `prompt` é o KPI serializado recebido pelo serviço.

**Contrato de resposta**: `200` + JSON `{"response": "<texto>"}` → devolve o
texto; fluxos de streaming decodificam sequência de `{"response","done"}`.

**Condicionais de erro** (todas devolvem erro controlado — nunca pânico,
travamento ou resposta parcial):

| Falha na fronteira | Comportamento esperado |
|--------------------|------------------------|
| Status HTTP ≠ 200 | erro informando status e corpo |
| Corpo/fluxo não decodificável como JSON | erro de decodificação |
| Falha de conexão (servidor fora do ar) | erro de chamada |
| Tempo limite excedido | erro de timeout (cliente configurado com timeout explícito) |

## Sincronia

- Este inventário deve coincidir com os status/mensagens de
  `handlers/kpi_handler.go` e `ollama/client.go` (fonte: código).
- Nenhuma mudança de contrato é permitida nesta feature (FR-010); divergência
  encontrada entre este documento e o código é **reportada**, não corrigida
  (FR-007).
- Paridade com `scripts/postman_collection.json` permanece garantida pela
  feature 001; nada nesta feature altera a coleção.
