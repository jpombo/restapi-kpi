# Contrato: API KPI (atualizações da feature 003)

**Feature**: `003-kpi-async-processing` | **Data**: 13/11/2026
**Base**: contrato existente documentado em `docs/endpoints.md` e executável em `scripts/postman_collection.json`.

> Esta feature **não adiciona nem remove endpoints**; altera payloads de resposta e adiciona o cenário HTTP 409 para conflitos de processamento. Envelope de erro existente preservado: `{success:false, error, timestamp}` (`respondWithError`). Mensagens sempre em PT-BR (Constituição VI). **Datas/horas nas respostas** (`created_at`, `timestamp`) seguem `dd/mm/yyyy HH:mm` no fuso `America/Sao_Paulo` (Constituição VI).

## 1. Resumo das mudanças

| Endpoint | Mudança |
|---|---|
| `POST /api/v1/kpis` | `kpi` na resposta inclui `status` (= `CRIADO`); `erro_processamento`/contadores omitidos |
| `GET /api/v1/kpis` | itens de `data[]` incluem `status` e `erro_processamento` (quando FALHA) |
| `GET /api/v1/kpis/{id}` | idem — `kpi.status` + `kpi.erro_processamento` |
| `POST /api/v1/kpis/{id}/generate-requirements` | **novo 409** para claim ativo ou cooldown; sucesso também substitui requisitos (idempotência) |
| `GET /api/v1/health` | inalterado |

## 2. Campos novos nos DTOs de KPI

| Campo JSON | Tipo | Presença | Descrição |
|---|---|---|---|
| `status` | string | sempre | `CRIADO` \| `PROCESSADO` \| `FALHA` |
| `erro_processamento` | string | só quando houver (`omitempty`) | Motivo PT-BR da última falha; presente apenas com `status = "FALHA"` |

Contadores (`tentativas_falha`, `data_ultima_tentativa`) são **internos** — não fazem parte do contrato da API.

## 3. `POST /api/v1/kpis`

Request inalterado (`CreateKPIRequest` + `metas[]`). Resposta **200**:

```json
{
  "success": true,
  "message": "KPI e metas criados com sucesso",
  "kpi": {
    "id": 42,
    "nome": "Reduzir tempo de atendimento",
    "indicador_id": 1,
    "tipo_meta": "MINIMO",
    "periodicidade": "MENSAL",
    "created_at": "13/11/2026 10:00",
    "status": "CRIADO"
  },
  "metas": [ { "...": "..." } ]
}
```

- As `metas` persistidas voltam em **top-level** (`metas[]`), ecoando o conjunto gravado na mesma transação do KPI (FR-008).
- O processamento de IA **nunca** é aguardado nem refletido nesta resposta (FR-001); `requisitos_gerados` permanece **ausente** (campo com `omitempty`, omitido quando nulo).
- Erros: `400` validação/JSON (inalterado), `404` `indicador_id` inexistente, `500` falha de transação/persistência com mensagem PT-BR amigável (`"O processo apresentou problemas ao inserir os dados: ..."` — FR-003, SC-006; nenhum ID de registro não confirmado é retornado).

## 4. `GET /api/v1/kpis/{id}` e `GET /api/v1/kpis`

Resposta **200** — mesmos DTOs com os campos novos. Exemplo (por ID):

```json
{
  "success": true,
  "kpi": {
    "id": 42,
    "status": "FALHA",
    "erro_processamento": "Falha ao gerar requisitos: Ollama retornou status 500: ...",
    "created_at": "13/11/2026 10:00",
    "...": "demais campos existentes"
  },
  "metas": [],
  "requisitos_gerados": { "...": "quando há conjunto vigente" }
}
```

- Lista: `data[]` contém objetos com `status` e `erro_processamento` (mesmo shape do `KPIResponse`).
- `erro_processamento` presente ⇔ `status = "FALHA"` (SC-011).
- `requisitos_gerados` (por ID): presente sempre que houver conjunto vigente no banco — `PROCESSADO` garante a presença; `CRIADO` (nunca processado) omite o campo (SC-009, quickstart §4). A lista **não** inclui requisitos (shape `KPIResponse`).

## 5. `POST /api/v1/kpis/{id}/generate-requirements`

Sucesso **200** inalterado (`{success, kpi_id, requisitos, message}`), com a semântica nova: o conjunto anterior de requisitos do KPI é **substituído** na mesma transação da gravação e do `status` (FR-016).

**Novos cenários de conflito — 409 Conflict** (corpo visível, envelope padrão):

| Condição | `error` (PT-BR) | Regra |
|---|---|---|
| Claim ativo (agente ou chamada anterior processando o mesmo KPI) | `Já há um processamento em andamento para este KPI` | FR-017 |
| `status = FALHA` antes do cooldown (15 min até 5 tentativas; 24 h a partir da 6ª) | `Novo processamento disponível após <dd/mm/yyyy HH:mm>` | FR-013, FR-006 |

Demais erros mantêm códigos atuais (`400` ID inválido, `304` demais falhas de serviço).

**Transições observáveis via consulta:**

| Estado do KPI | Ao chamar o endpoint manual |
|---|---|
| `CRIADO` | gera e transiciona para `PROCESSADO` ou `FALHA` |
| `PROCESSADO` | regenera (substitui conjunto); sucesso mantém `PROCESSADO`, falha vai para `FALHA` |
| `FALHA` elegível (cooldown vencido) | nova tentativa (mantém/incrementa contagem interna) |
| `FALHA` em cooldown | **409** |
| qualquer + claim ativo | **409** |

## 6. Invariante de dados (observável indiretamente)

- Enquanto `status = CRIADO`: sem chamadas ao Ollama a partir do POST de criação.
- Após qualquer geração concluída: exatamente UM conjunto vigente de `requisito_kpi` por KPI (SC-009).
- Nenhuma chamada paralela ao Ollama para o mesmo `kpi_id` em uma instância (SC-010) — verificável por teste de serviço/claims (não exposto na API).

## 7. Impacto nos artefatos

- `scripts/postman_collection.json`: asserts de `status` nos requests existentes (create = `CRIADO`; get/list contém campo) + teste de cenário 409 no request de geração (ambiente com FALHA em cooldown ou claim — via testes de contrato da coleção).
- `docs/endpoints.md`: seção dos campos novos e códigos 409.
- `scripts/schema.sql`: DDL das colunas novas (não é contrato HTTP, mas é contrato de dados — ver `data-model.md`).
