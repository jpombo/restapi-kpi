# Dados e persistência

> Projeto **PoC de estudo** — data: 08/11/2026. **Fonte da verdade do
> schema**: `scripts/schema.sql` (não alterado por esta documentação).

## Tabelas do fluxo

Banco: `restmetas` (MySQL 8.x, `utf8mb4`).

| Tabelas | Papel no fluxo | Populada por |
|---------|----------------|--------------|
| `indicador` | Catálogo de indicadores; FK do KPI | **Manualmente** (a API não insere — exemplo de INSERT comentado no DDL) |
| `kpi` | Indicadores de desempenho | API (`POST /api/v1/kpis`) |
| `meta` | Metas por KPI (ano/período) | API (`POST /api/v1/kpis`) |
| `tipo_requisito` | Lookup: 1 = TÉCNICO, 2 = NÃO FUNCIONAL | Seed do DDL (IDs **fixos no código**) |
| `categoria_nao_funcional` | Lookup por nome para requisitos não funcionais | Seed do DDL (7 categorias) |
| `requisito_kpi` | Requisitos gerados por KPI | API via Ollama (fluxo assíncrono ou síncrono) |

## Colunas principais

### indicador

`id` (PK), `nome`, `descricao`, `unidade_medida`.

> Sem registros, a criação de KPI falha: `POST /api/v1/kpis` retorna **304**
> com `"indicador com ID N não encontrado"`.

### kpi

`id` (PK), `indicador_id` (FK → `indicador`, `ON DELETE RESTRICT`), `nome`,
`descricao`, `tipo_meta`, `periodicidade`, `formula_calculo`,
`unidade_medida_kpi`, `ativo` (padrão 1), `data_criacao` (padrão `NOW()`).

- Listagem considera apenas `ativo = TRUE`.
- Índices: `(ativo, data_criacao)`, `(indicador_id)`.

### meta

`id` (PK), `kpi_id` (FK → `kpi`), `ano`, `periodo_referencia`,
`valor_meta_numerica` (DECIMAL 15,4), `valor_meta_percentual` (DECIMAL 7,4),
`valor_meta_min`, `valor_meta_max`, `tipo_meta_realizado`, `observacao`.

- Valores monetários exibidos na documentação em formato brasileiro
  (ex.: `R$ 1.234,56`); no banco, armazenados em DECIMAL.

### tipo_requisito

`id` (PK, **sem auto-increment** — IDs 1 e 2 fixos no código de
`service/kpi_service.go`), `nome`, `descricao`.

Seed: `(1, 'TECNICO')`, `(2, 'NAO_FUNCIONAL')`.

### categoria_nao_funcional

`id` (PK), `nome` (UNIQUE). Lookup **por nome** no fluxo de geração: se o
modelo Ollama retornar uma categoria fora do seed, `categoria_nao_funcional_id`
fica `NULL` (o requisito ainda é gravado).

### requisito_kpi

`id` (PK), `kpi_id` (FK → `kpi`), `tipo_requisito_id` (FK → `tipo_requisito`),
`codigo`, `titulo`, `descricao`, `categoria_nao_funcional_id` (FK opcional),
`prioridade`, `complexidade_estimada`, `status` (padrão `APROVADO`),
`criado_por` (padrão `OLLAMA_GENERATOR`), `data_criacao` (padrão `NOW()`).

## Transações e atomicidade

### 1. Criação de KPI + metas (`POST /api/v1/kpis`)

1. Início de transação.
2. `SELECT` do indicador (não encontrado → **rollback** e 304).
3. `INSERT` em `kpi`.
4. `INSERT` de cada `meta`.
5. `Commit` apenas após todas as inserções.

**Qualquer falha → rollback total**: nenhum KPI ou meta órfão fica no banco.

### 2. Requisitos gerados (transação separada)

Executada em seguida, após o commit do KPI:

1. `INSERT` de cada requisito técnico (`tipo_requisito_id = 1`).
2. Para não funcionais: lookup de `categoria_nao_funcional` por nome e `INSERT`
   (`tipo_requisito_id = 2`).
3. `Commit`; falha → rollback apenas desta transação (o KPI permanece).

> No fluxo **assíncrono**, esta transação roda após a resposta ao chamador —
> falha aqui gera apenas log. No fluxo **síncrono**, falha aqui retorna 304.

## Regras de comportamento

| Regra | Detalhe |
|-------|---------|
| Senhas/credenciais | Somente variáveis de ambiente (`DB_*`, `OLLAMA_*`); nunca em código ou nesta documentação |
| Idempotência de seeds | `CREATE DATABASE/TABLE IF NOT EXISTS` — o DDL pode ser reexecutado |
| Formato de data/hora | Datas documentadas em dd/mm/aaaa; colunas `DATETIME` com `NOW()` |
| Escopo desta feature | Somente documentação — `scripts/schema.sql` e código **não foram alterados** |

## Divergências encontradas

Registro obrigatório (regra: **somente reportar**, nunca corrigir nesta
feature). Formato: artefato · item · valor no código · valor no artefato.

| Data | Artefato | Item | Código | Artefato | Ação |
|------|----------|------|--------|----------|------|
| 08/11/2026 | — | Nenhuma divergência de caminhos, métodos, tabelas ou colunas entre `routes/route.go`/`service/`, `scripts/postman_collection.json` e `scripts/schema.sql` | | | Nenhuma |

## Observações

Não são divergências de artefato; registradas para clareza:

1. A tabela `indicador` vem vazia no DDL (INSERT de exemplo comentado) —
   comportamento documentado em [endpoints.md](./endpoints.md) e no README.
2. O handler valida apenas os 4 campos obrigatórios do KPI; as tags
   `validate` dos campos de `metas` em `models/models.go` não são aplicadas —
   comportamento real documentado em `docs/endpoints.md`.
3. **Validação em runtime (08/11/2026)**: respostas **304 chegam com corpo
   vazio** (Go/HTTP não permite corpo em 304) — os documentos de endpoints
   foram corrigidos para refletir o código (FR-001/FR-010); o detalhe do erro
   só existe no log do serviço. Nenhum artefato (código, coleção ou DDL) foi
   alterado.
