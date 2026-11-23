# Quickstart — Validação da feature 005 (Simplificação da Estrutura do Banco de Dados)

**Data**: 20/11/2026

Guia de validação da spec [spec.md](./spec.md). Shapes em [contracts/kpi-api.md](./contracts/kpi-api.md); modelo em [data-model.md](./data-model.md).

## 0. Pré-requisitos

- Go 1.21+; MySQL 8.x conforme env (`DB_*`)
- Ollama **opcional** para unit tests; necessário só para E2E de geração
- Ambiente PT-BR (`dd/mm/yyyy`, `America/Sao_Paulo`)

## 1. Recriar o schema (SC-001; FR-012)

```bash
mysql -u restkpi -p < scripts/schema.sql
mysql -u restkpi -p < scripts/reset.sql
```

Esperado:

```sql
SHOW TABLES;  -- NÃO deve listar tipo_requisito nem categoria_nao_funcional
SHOW COLUMNS FROM meta;              -- sem coluna ano; tipo_meta_realizado presente
SHOW COLUMNS FROM requisito_kpi;     -- tipo_requisito, categoria; SEM status, criado_por,
                                     -- tipo_requisito_id, categoria_nao_funcional_id
SHOW INDEX FROM meta;                -- uq_meta_kpi_periodo (kpi_id, periodo_referencia)
```

## 2. Gate de qualidade (Constituições III/II)

```bash
gofmt -l . && go vet ./... && go build ./...
go test -count=1 -race ./...
go test -count=1 -coverprofile=/tmp/cov.out ./handlers/ ./service/ ./database/ ./models/ ./ollama/
go tool cover -func=/tmp/cov.out | tail -1   # ≥ 80%
```

Escopo mínimo dos testes novos: normalização de categoria e `tipo_meta_realizado` (FR-005/009/013), dedup só por período (FR-007), realinhamento de `periodo_referencia` sem `ano` (FR-008a), persistência/listagem sem colunas removidas, resposta de meta sem `ano` (FR-008).

## 3. E2E — pipeline completo (SC-002, SC-003, SC-004; US1/US2)

```bash
# subir API (com Ollama para geração real)
# criar KPI conforme docs/endpoints.md §2 e aguardar PROCESSADO:
curl -s localhost:8080/api/v1/kpis/<id> | jq '
  [.metas[] | has("ano")] | any,           # esperado: false (nenhuma meta com "ano")
  [.metas[].tipo_meta_realizado] | unique,  # esperado: subconjunto de META_PERCENTUAL|META_NUMERICA|META_LOGICA
  .requisitos_gerados.requisitos_nao_funcionais[].categoria
'
```

Esperado: **nenhum** `ano` nas metas; `tipo_meta_realizado` só no domínio; `categoria` com grafia do catálogo (`Seguranca`, …) ou lista de requisitos técnicos sem categoria.

## 4. E2E — coerência de período (FR-008a)

Com Ollama devolvendo período de ano divergente (ou simulado nos testes de serviço):

```bash
curl -s localhost:8080/api/v1/kpis/<id> | jq '.metas[].periodo_referencia'
```

Esperado: prefixo de ano = ano de criação do KPI (fuso SP); sem coluna `ano` para comparar.

## 5. E2E — Gerar Estrutura (inalterado; US2)

Repetir validações 400/404/409 do quickstart da 004 (`specs/004-kpi-metas-ollama/quickstart.md` §6) — contrato de ack inalterado.

## 6. Contrato Postman (Constituição I/IV)

Rodar `scripts/postman_collection.json`: criação, Gerar Estrutura, consultas com asserts novos (meta sem `ano`, domínio de `tipo_meta_realizado`, `categoria` na grafia do catálogo).

## 7. Checagem documental (Constituição IV)

- [x] `docs/dados.md` — sem tabelas de catálogo de req.; `meta` sem `ano`; domínios
- [x] `docs/endpoints.md` — exemplos de meta sem `ano`; FR-008a; `tipo_meta_realizado` no domínio
- [x] `docs/arquitetura.md` — sem `ano` de meta no pipeline
- [x] `docs/testes.md` — testes novos enumerados
- [x] `README.md` — síntese do schema atualizada
- [x] `scripts/schema.sql` / `reset.sql` — DDL e comentários corrigidos
- [x] Nenhuma data ISO em docs; textos em PT-BR

## 8. Resultados da execução (23/11/2026)

Execução completa de §1–§7 em ambiente local (MySQL 8.4.13, Ollama com
`kpi-requirement-generator`):

| Seção | Evidência | Resultado |
|-------|-----------|-----------|
| §1 Recriação (SC-001, FR-012) | `scripts/schema.sql` executado **2×** seguidas + `reset.sql` 2× sem erro; `SHOW TABLES` sem `tipo_requisito`/`categoria_nao_funcional`; `SHOW COLUMNS FROM meta` sem `ano` e com `tipo_meta_realizado`; `requisito_kpi` com `tipo_requisito`/`categoria` e sem `status`/`criado_por`/ids de catálogo; `SHOW INDEX FROM meta` → `uq_meta_kpi_periodo (kpi_id, periodo_referencia)` | ✓ PASS |
| §2 Gates | `gofmt -l .` limpo; `go vet`/`go build` OK; `go test -count=1 -race ./...` todos `ok`; cobertura **86,2%** (≥ 80%) | ✓ PASS |
| §3 Pipeline (SC-002, SC-003, SC-004) | KPI criado (ack 5 campos, `CRIADO`) → `PROCESSADO`; resposta sem chave `ano` em nenhuma meta; `tipo_meta_realizado` ∈ domínio (`META_PERCENTUAL`); técnica sem `categoria`; não funcional com `Desempenho` (grafia do catálogo) | ✓ PASS |
| §4 Período (FR-008a) | `periodo_referencia` com prefixo de ano = ano de criação (2026); regeração com `reset=false` preservou a meta anterior — 2 metas, períodos distintos, zero duplicatas | ✓ PASS |
| §5 Gerar Estrutura | 400 (`ID inválido`), 404 (`KPI não encontrado: 999999`) e ack 200 de exatamente 6 campos — contrato inalterado; timestamps `dd/mm/yyyy HH:mm` | ✓ PASS |
| §6 Coleção Postman (newman 6.2.3) | 16 requests / 40 asserções / **0 falhas**; GET por ID isolado contra KPI `PROCESSADO` com 8 asserções (incluindo as 3 novas: sem `ano`, domínio de `tipo_meta_realizado`, grafia de `categoria`) | ✓ PASS |
| §7 Documental | 7/7 itens marcados acima | ✓ PASS |

**Revalidação pós-troca de modelo (23/11/2026, `llama3.1:8b` + instrução de
JSON no código)**: pipeline reexecutado com `OLLAMA_MODEL=llama3.1:8b`
(modelo base, sem `Modelfile`) e `OLLAMA_TIMEOUT=1200` — KPI 4 retomado de
`Falha Requisitos` → `PROCESSADO` em ~6 min: 3 RT + 2 RNF (categorias
`Seguranca`/`Confiabilidade`, grafia do catálogo) e 3 metas
`2026-01`…`2026-03` (`META_PERCENTUAL`) ✓ PASS.
