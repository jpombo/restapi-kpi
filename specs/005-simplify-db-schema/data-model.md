# Modelo de Dados: Simplificação da Estrutura do Banco de Dados

**Feature**: 005-simplify-db-schema | **Data**: 20/11/2026 | **Especificação**: [spec.md](./spec.md)

Fonte da verdade do schema: `scripts/schema.sql` (atualizado no mesmo change — Constituição II).

## 1. Entidades

### 1.1 `tipo_requisito` (REMOVIDA)

- Tabela **não** existe mais no DDL (FR-002). Domínio migra para `requisito_kpi.tipo_requisito`.

### 1.2 `categoria_nao_funcional` (REMOVIDA)

- Tabela **não** existe mais no DDL (FR-001). Domínio migra para `requisito_kpi.categoria` (FR-011).

### 1.3 `meta` (ALTERAÇÃO)

| Coluna | Tipo | Mudança | Observação |
|--------|------|---------|------------|
| `id` | INT UNSIGNED PK AI | — | |
| `kpi_id` | INT UNSIGNED FK → `kpi` | — | |
| ~~`ano`~~ | — | **REMOVIDA** | FR-006 |
| `periodo_referencia` | VARCHAR(20) NULL | — | única referência temporal; realinhamento de ano (FR-008a) |
| `valor_meta_numerica` | DECIMAL(15,4) NULL | — | |
| `valor_meta_percentual` | DECIMAL(7,4) NULL | — | |
| `valor_meta_min`, `valor_meta_max` | DECIMAL(15,4) NULL | — | |
| `tipo_meta_realizado` | VARCHAR(30) NOT NULL | **domínio** | `META_PERCENTUAL` \| `META_NUMERICA` \| `META_LOGICA` (FR-009) |
| `observacao` | TEXT NULL | — | |

- **Índice único**: `uq_meta_kpi_periodo (kpi_id, periodo_referencia)` (FR-007) — substitui o índice que incluía `ano`.
- `NULL` em `periodo_referencia` não colide no índice único; dedup de `NULL` é da aplicação (`service/dedup.go`).
- **Sem** `DELETE ... AND ano != ?` no merge (coluna inexiste).

### 1.4 `requisito_kpi` (ALTERAÇÃO — domínios e remoções)

| Coluna | Tipo | Mudança | Observação |
|--------|------|---------|------------|
| `id` | INT UNSIGNED PK AI | — | |
| `kpi_id` | INT UNSIGNED FK → `kpi` | — | |
| `tipo_requisito` | VARCHAR(15) NOT NULL | **renomeada** (era `tipo_requisito_id` INT) | `TECNICO` \| `NAO_FUNCIONAL` (FR-003); sem FK |
| `codigo` | VARCHAR(30) NOT NULL | — | `uq_requisito_kpi_codigo (kpi_id, codigo)` |
| `titulo` | VARCHAR(255) NOT NULL | — | |
| `descricao` | TEXT NOT NULL | — | |
| `categoria` | VARCHAR(50) NULL | **renomeada** (era `categoria_nao_funcional_id` INT) | nomes do domínio antigo, grafia do catálogo (FR-011); `NULL` em técnicos; sem FK |
| `prioridade` | VARCHAR(20) NOT NULL | — | |
| `complexidade_estimada` | VARCHAR(30) NOT NULL | — | |
| ~~`status`~~ | — | **REMOVIDA** | FR-010 |
| ~~`criado_por`~~ | — | **REMOVIDA** | FR-010 |
| `data_criacao` | DATETIME DEFAULT CURRENT_TIMESTAMP | — | |

### 1.5 `indicador`, `kpi`, `trabalho_geracao` (sem alteração de schema)

- `indicador` permanece catálogo manual.
- `kpi` e `trabalho_geracao` inalterados (spec Assumptions).

## 2. Domínios

### 2.1 `tipo_requisito` (coluna)

| Valor | Origem |
|-------|--------|
| `TECNICO` | lista `requisitos_tecnicos` do modelo |
| `NAO_FUNCIONAL` | lista `requisitos_nao_funcionais` do modelo |

### 2.2 `categoria` (coluna)

| Valor canônico | Notas |
|----------------|-------|
| `Seguranca` | grafia do catálogo antigo (Q5) |
| `Desempenho` | |
| `Confiabilidade` | |
| `Usabilidade` | |
| `Portabilidade` | |
| `Manutenibilidade` | |
| `Compatibilidade` | |

Normalização (FR-005): case-insensitive + alias do vocabulário IA → valor canônico; sem match → default fixo documentado em research R3 (função pura testável).

### 2.3 `tipo_meta_realizado` (coluna)

| Valor | Notas |
|-------|-------|
| `META_PERCENTUAL` | |
| `META_NUMERICA` | default em normalização sem match (research R4) |
| `META_LOGICA` | |

## 3. Máquina de estados (inalterada)

`kpi.status` e `trabalho_geracao.status` permanecem conforme a feature 004 (spec Assumptions: fila e status por etapa não mudam).

## 4. Modelos de domínio (`models/models.go`)

| Struct | Mudança |
|--------|---------|
| `Meta` | **−`Ano`** (`json:"ano"`/`db:"ano"`); demais campos inalterados |
| `MetaResponse` | **−`Ano`** (FR-008) |
| `RequisitoKPI` | `TipoRequisitoID uint` → **`TipoRequisito string`** `db:"tipo_requisito"`; `CategoriaNaoFuncionalID *uint` → **`Categoria *string`** `db:"categoria"`; **−`Status`**, **−`CriadoPor`** |
| constantes | +`TipoReqTecnico`, +`TipoReqNaoFuncional`; domínios de categoria/tipo de meta em helper(s) de normalização (`service/`) |
| `RequisitoTecnico`/`RequisitoNaoFuncional`/`GeneratedRequirements` | **inalterados** (contrato de resposta) |
| `KPIResponse`, `CreateKPIResponse`, `GerarEstrutura*` | inalterados |

## 5. Relacionamentos (resumo)

```text
indicador 1 ──── * kpi 1 ──── * meta            (índice único kpi_id+periodo_referencia)
                    │
                    ├──── * trabalho_geracao
                    │
                    └──── * requisito_kpi       (tipo_requisito e categoria: domínios textuais, sem FK)
```

**Removido**: `tipo_requisito` e `categoria_nao_funcional` como tabelas.

## 6. Impacto em queries (`database/`, `service/`)

| Local | Antes | Depois |
|-------|-------|--------|
| SELECT metas | incluía `ano` | sem `ano` |
| INSERT meta | incluía `ano` | sem `ano` |
| Merge reset=false | `DELETE ... ano != ?` | removido |
| SELECT requisitos | `tipo_requisito_id` + `LEFT JOIN categoria` | `tipo_requisito` + `categoria`, sem JOIN |
| INSERT requisito | id de tipo/categoria + status + criado_por | domínios textuais, sem status/criado_por |
| Lookup categoria | `SELECT id FROM categoria_nao_funcional` | removido (normalização em memória) |
