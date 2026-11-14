# Dados e persistência

> Projeto **PoC de estudo** — data: 14/11/2026. **Fonte da verdade do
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
| `requisito_kpi` | Requisitos gerados por KPI | Agente em segundo plano (FR-006) ou manualmente via `POST /kpis/{id}/generate-requirements` |

## Colunas principais

### indicador

`id` (PK), `nome`, `descricao`, `unidade_medida`.

> Sem registros, a criação de KPI falha: `POST /api/v1/kpis` retorna **404**
> com `"indicador com ID N não encontrado"` (ou **500** com corpo amigável se a
> transação falhar por outro motivo).

### kpi

`id` (PK), `indicador_id` (FK → `indicador`, `ON DELETE RESTRICT`), `nome`,
`descricao`, `tipo_meta`, `periodicidade`, `formula_calculo`,
`unidade_medida_kpi`, `ativo` (padrão 1), `data_criacao` (padrão `NOW()`),
`status` (padrão `CRIADO`), `tentativas_falha` (padrão 0), `ultimo_erro`
(`NULL`), `data_ultima_tentativa` (`NULL`).

- Listagem considera apenas `ativo = TRUE`.
- `status` percorre `CRIADO → PROCESSADO` (sucesso) ou `CRIADO → FALHA`
  (falha de geração), exposto nas consultas (FR-010/FR-015); `tentativas_falha`
  e `ultimo_erro` alimentam a barreira de cooldown (FR-013).
- Índices: `(ativo, data_criacao)`, `(indicador_id)`,
  `idx_kpi_status_tentativa (status, tentativas_falha, data_ultima_tentativa)`.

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
2. `SELECT` do indicador (não encontrado → **rollback** e 404).
3. `INSERT` em `kpi` (nascendo com `status = CRIADO`).
4. `INSERT` de cada `meta`.
5. `Commit` apenas após todas as inserções.

**Qualquer falha → rollback total**: nenhum KPI ou meta órfão fica no banco.

> A criação **nunca toca no Ollama** (FR-001): os requisitos são gerados depois,
> pelo agente em segundo plano ou pelo endpoint manual abaixo.

### 2. Requisitos gerados (transação própria)

Executada **depois** da criação — pelo agente em segundo plano (FR-006) ou por
`POST /kpis/{id}/generate-requirements`:

1. `DELETE` do conjunto anterior do KPI e `INSERT` de cada requisito técnico
   (`tipo_requisito_id = 1`) na **mesma transação** (FR-016 — substituição
   atômica).
2. Para não funcionais: lookup de `categoria_nao_funcional` por nome e `INSERT`
   (`tipo_requisito_id = 2`).
3. `Commit` → `status = PROCESSADO`; falha → rollback apenas desta transação (o
   KPI permanece) e `status = FALHA` com `tentativas_falha++` e `ultimo_erro`
   (FR-013 — cooldown de nova tentativa).

> No agente, a falha gera apenas log + transição para `FALHA`. No endpoint
> manual, falha de geração/persistência retorna **304** (corpo vazio; detalhe
> apenas no log) ou **409** quando o cooldown/claim barra a nova tentativa.

## Regras de comportamento

| Regra | Detalhe |
|-------|---------|
| Senhas/credenciais | Somente variáveis de ambiente (`DB_*`, `OLLAMA_*`); nunca em código ou nesta documentação |
| Idempotência de seeds | `CREATE DATABASE/TABLE IF NOT EXISTS` — o DDL pode ser reexecutado |
| Formato de data/hora | Datas documentadas em dd/mm/aaaa; colunas `DATETIME` com `NOW()` |
| Escopo desta documentação | Somente docs — `scripts/schema.sql` e código **não foram alterados** por esta documentação; conteúdo sincronizado com a feature 003 |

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
3. **Validação em runtime**: as respostas **304 chegam com corpo vazio**
   (Go/HTTP não permite corpo em 304) — hoje valem apenas para o endpoint de
   geração (`POST /kpis/{id}/generate-requirements`); o detalhe do erro só
   existe no log do serviço. A criação de KPI retorna 404/500 com corpo
   (FR-003/SC-006); os documentos de endpoints refletem o código.
