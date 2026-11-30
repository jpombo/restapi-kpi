# Contrato: API KPI (atualizações da feature 005)

**Feature**: `005-simplify-db-schema` | **Data**: 20/11/2026
**Base**: `docs/endpoints.md` e `scripts/postman_collection.json` (executável); contrato de fundação da 004 em `specs/004-kpi-metas-ollama/contracts/kpi-api.md`.

> Esta feature **não altera caminhos, métodos nem envelopes**. Mudança visível única: itens de **meta** em `GET /api/v1/kpis/{id}` **não incluem mais `ano`** e `tipo_meta_realizado` só assume os valores do domínio. `requisitos_gerados` mantém o shape de negócio (campos idênticos); a categoria exposta passa a vir da coluna de domínio `categoria` (grafia do catálogo antigo).

## 1. Resumo das mudanças

| Endpoint | Mudança |
|---|---|
| `POST /api/v1/kpis` | inalterado |
| `POST /api/v1/kpis/{id}/generate-structure` | inalterado (ack de 6 campos) |
| `GET /api/v1/kpis` | inalterado (sem metas na lista) |
| `GET /api/v1/kpis/{id}` | **`metas[]` sem `ano`**; `tipo_meta_realizado` ∈ domínio; `requisitos_gerados` shape estável (ver §3) |
| `GET /api/v1/health` | inalterado |

Envelope de erro `{success:false, error, timestamp}` e mensagens PT-BR: inalterados.

## 2. `GET /api/v1/kpis/{id}` — metas

Exemplo de item de meta:

```json
{
  "id": 1,
  "periodo_referencia": "2026-01",
  "valor_meta_percentual": 25.5,
  "tipo_meta_realizado": "META_PERCENTUAL",
  "observacao": "Meta inicial do período"
}
```

| Campo | Presente | Observação |
|---|---|---|
| `id` | sim | |
| ~~`ano`~~ | **não** | removido (FR-008) |
| `periodo_referencia` | sim | pode ser `null`; ano coerente com a criação do KPI quando o modelo divergir (FR-008a) |
| `valor_meta_*` | conforme | `omitempty` nos numéricos |
| `tipo_meta_realizado` | sim | `META_PERCENTUAL` \| `META_NUMERICA` \| `META_LOGICA` (FR-009) |
| `observacao` | sim | pode ser `null` |

## 3. `GET /api/v1/kpis/{id}` — requisitos

Shape de negócio **inalterado** em relação à 004:

```json
{
  "requisitos_gerados": {
    "requisitos_tecnicos": [
      { "codigo": "REQ-001", "titulo": "...", "descricao": "...",
        "prioridade": "ALTA", "complexidade_estimada": "MEDIA" }
    ],
    "requisitos_nao_funcionais": [
      { "codigo": "REQ-NF-001", "titulo": "...", "descricao": "...",
        "categoria": "Seguranca", "prioridade": "MEDIA",
        "complexidade_estimada": "BAIXA" }
    ]
  }
}
```

| Campo | Observação |
|---|---|
| `categoria` | string do domínio com **grafia do catálogo antigo** (`Seguranca`, `Desempenho`, …) — exemplos antigos em maiúsculas (`SEGURANCA`) devem ser atualizados nos docs |
| `status`, `criado_por` | **não** existem no payload (nunca foram expostos; colunas removidas do banco) |

## 4. Invariantes observáveis

### 4.1 Anti-duplicidade (FR-007 / FR-021)

Após qualquer sequência de gerações, **nunca** duas metas com o mesmo `(kpi_id, periodo_referencia)` (dedup em memória + índice único); dois requisitos com o mesmo `codigo` no mesmo KPI continuam impedidos.

### 4.2 Coerência de período (FR-008a)

Quando o modelo devolve `periodo_referencia` com ano diferente do ano de criação do KPI (fuso `America/Sao_Paulo`), a gravação usa o período **realinhado** ao ano de criação. Não há campo `ano` na resposta.

### 4.3 Domínios persistidos (FR-005, FR-009, FR-011)

- Metas: 100% com `tipo_meta_realizado` no domínio.
- Requisitos: `tipo_requisito` ∈ {`TECNICO`,`NAO_FUNCIONAL`}; `categoria` ∈ domínio de 7 nomes (ou `NULL` só em técnicos).
- Nada fora do domínio é persistido (normalização prévia).

## 5. Impacto nos artefatos

- `scripts/postman_collection.json`: asserts de GET — metas **sem** propriedade `ano`; `tipo_meta_realizado` no domínio; exemplos de `categoria` com grafia do catálogo.
- `scripts/schema.sql`: DDL novo (§data-model.md).
- Docs: `docs/endpoints.md` (§4 exemplos e notas FR-022→FR-008a), `docs/dados.md`, `docs/arquitetura.md`, `docs/testes.md`, `README.md`.
