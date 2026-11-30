# Dados e persistência

> Projeto **PoC de estudo** — data: 18/11/2026. **Fonte da verdade do
> schema**: `scripts/schema.sql` (atualizado pela feature 005 no mesmo change;
> esta documentação só o descreve).

## Glossário

- **"tabela de trabalhos"** (spec) = tabela **`trabalho_geracao`** (SQL).
- **"trabalhos"** (spec) = linhas de `trabalho_geracao`.

## Tabelas do fluxo

Banco: `restmetas` (MySQL 8.x, `utf8mb4`).

| Tabelas | Papel no fluxo | Populada por |
|---------|----------------|--------------|
| `indicador` | Catálogo de indicadores; FK do KPI | **Manualmente** (a API não insere — exemplo de INSERT comentado no DDL) |
| `kpi` | Indicadores de desempenho + projeção de status por etapa | API (`POST /api/v1/kpis`) |
| `trabalho_geracao` | **Fila de trabalhos** que alimenta o agente (uma linha por execução de etapa) | Criação do KPI (`origem = AUTOMATICA`, 2 linhas) e `POST /kpis/{id}/generate-structure` (`origem = MANUAL`) |
| `meta` | Metas por KPI (período `AAAA-MM`), geradas pela etapa META | Agente em segundo plano (FR-006) |
| `requisito_kpi` | Requisitos gerados por KPI (tipos/categorias como domínios textuais) | Agente em segundo plano, etapa REQUISITO (FR-006) |

> As tabelas de catálogo `tipo_requisito` e `categoria_nao_funcional` foram
> **removidas** (feature 005): tipo e categoria passaram a ser domínios
> textuais gravados direto em `requisito_kpi` (FR-003/FR-011).

## Colunas principais

### indicador

`id` (PK), `nome`, `descricao`, `unidade_medida`.

> Sem registros, a criação de KPI falha: `POST /api/v1/kpis` retorna **404**
> com `"indicador com ID N não encontrado"` (ou **500** com corpo amigável se a
> transação falhar por outro motivo).

### kpi

`id` (PK), `indicador_id` (FK → `indicador`, `ON DELETE RESTRICT`), `nome`,
`descricao`, **`objetivo` (TEXT NOT NULL — NOVO: base da geração de metas,
FR-001; exposto nas consultas, FR-018)**, `ativo` (padrão 1), `data_criacao`
(padrão `NOW()`), `status` (VARCHAR(20), padrão `CRIADO`), `tentativas_falha`
(padrão 0), `ultimo_erro` (`NULL`), `data_ultima_tentativa` (`NULL`).

- **Removidas** (feature 004): `tipo_meta`, `periodicidade` (snapshot vivem no
  trabalho META — FR-007), `formula_calculo`, `unidade_medida_kpi` (FR-008).
- Listagem considera apenas `ativo = TRUE`.
- `status` é a **projeção por etapa** exposta nas consultas (FR-010/FR-018):
  `CRIADO` → `Gerando Metas` → `Gerando Requisitos` → `PROCESSADO`, com
  `Falha Metas`/`Falha Requisitos` nos caminhos de falha (máquina de estados
  completa em `specs/004-kpi-metas-ollama/data-model.md` §2).
- `tentativas_falha`, `ultimo_erro` e `data_ultima_tentativa` permanecem como
  **diagnóstico** (alimentam o campo de contrato `erro_processamento`); a
  **fonte de elegibilidade** do retry migrou para `trabalho_geracao`.
- Índices: `idx_kpi_ativo_criacao (ativo, data_criacao)`, `idx_kpi_indicador
  (indicador_id)`, `idx_kpi_status_tentativa (status, tentativas_falha,
  data_ultima_tentativa)`.

### trabalho_geracao (NOVA — fila do agente)

`id` (PK), `kpi_id` (FK → `kpi`, `ON DELETE CASCADE`), `tipo` (`META` |
`REQUISITO`), `origem` (`AUTOMATICA` | `MANUAL`), `reset` (TINYINT, padrão 0),
`objetivo`, `tipo_meta`, `periodicidade` (snapshot dos inputs da etapa META —
FR-007), `tecnico`, `naotecnico` (quantidades da etapa REQUISITO, `NULL` → o
modelo decide), `status` (`PENDENTE` | `EM_PROCESSAMENTO` | `CONCLUIDO` |
`FALHA`), `tentativas_falha`, `ultimo_erro`, `data_ultima_tentativa`,
`data_criacao`.

- Índice: `idx_trabalho_elegivel (status, tentativas_falha,
  data_ultima_tentativa)` — varredura de elegíveis do agente.
- Retry **por etapa** reutiliza a política de cooldown (`Cooldown`/
  `Elegivel`, FR-017).
- No startup, linhas `EM_PROCESSAMENTO` voltam a `PENDENTE` (retomada,
  FR-011).

### meta

`id` (PK), `kpi_id` (FK → `kpi`), `periodo_referencia` (`AAAA-MM`),
`valor_meta_numerica` (DECIMAL 15,4), `valor_meta_percentual` (DECIMAL 7,4),
`valor_meta_min`, `valor_meta_max`, `tipo_meta_realizado`
(`META_PERCENTUAL` | `META_NUMERICA` | `META_LOGICA`), `observacao`.

- **A coluna `ano` foi removida** (feature 005, FR-006): a única referência
  temporal da meta é `periodo_referencia`.
- **Índice único** `uq_meta_kpi_periodo (kpi_id, periodo_referencia)` —
  identidade lógica da meta (FR-006/FR-007). Em MySQL, `NULL` em índice
  único não colide; o dedup de `periodo_referencia NULL` é garantido pela
  aplicação (`service/dedup.go`).
- **Coerência de período (FR-008a)**: na geração, o prefixo de ano do
  `periodo_referencia` é **realinhado** ao ano de `kpi.data_criacao` em
  `America/Sao_Paulo` (função `models.RealinharAnoPeriodo`); **não há**
  `DELETE` por `ano` no merge — com `reset=false` as existentes são
  preservadas e só as distintas por `periodo_referencia` entram.
- Valores monetários exibidos na documentação em formato brasileiro
  (ex.: `R$ 1.234,56`); no banco, armazenados em DECIMAL.

### requisito_kpi

`id` (PK), `kpi_id` (FK → `kpi`), `tipo_requisito` (domínio `TECNICO` |
`NAO_FUNCIONAL` — FR-003), `codigo`, `titulo`, `descricao`, `categoria`
(domínio textual da grafia do catálogo antigo, `NULL` em técnicos —
FR-011), `prioridade`, `complexidade_estimada`, `data_criacao` (padrão
`NOW()` — instante da geração).

- **Removidas** (feature 005, FR-010): as colunas `status` e `criado_por`.
- **Índice único** `uq_requisito_kpi_codigo (kpi_id, codigo)` — identidade
  lógica do requisito (FR-007); dedup em memória antes do INSERT
  (`service/dedup.go`) + índice como garantia.

### Regras de normalização de domínio (feature 005)

Aplicadas em `service/normalizacao.go` **antes** de qualquer INSERT — a
entrada do modelo é livre e o banco guarda valores canônicos:

| Regra | Entrada livre | Saída canônica |
|-------|---------------|----------------|
| Categoria não funcional (`normalizarCategoria`, FR-005/FR-013) | `seguranca`, `SEGURANCA`, `performance`, `disponibilidade`, … | 7 valores da grafia do catálogo antigo (ex.: `Seguranca`, `Desempenho`) com alias mapeados; default `Confiabilidade` sem correspondência |
| Tipo de meta (`normalizarTipoMeta`, FR-009) | `META`, `meta_percentual`, `percentual`, `numero`, `sim_nao`, … | `META_PERCENTUAL` \| `META_NUMERICA` \| `META_LOGICA`; default `META_NUMERICA` sem correspondência |

> O `tipo_requisito` não passa por normalização: vem da lista de origem na
> resposta do modelo (`RequisitosTecnicos` → `TECNICO`,
> `RequisitosNaoFuncionais` → `NAO_FUNCIONAL` — FR-003).

## Transações e atomicidade

### 1. Criação de KPI + trabalhos (`POST /api/v1/kpis`)

1. Início de transação.
2. `SELECT` do indicador (não encontrado → **rollback** e 404).
3. `INSERT` em `kpi` (nascendo com `status = CRIADO` e o `objetivo`).
4. `INSERT` dos **2 trabalhos** da fila (`tipo = META` e `tipo = REQUISITO`,
   `origem = AUTOMATICA`, com snapshot de `objetivo`/`tipo_meta`/
   `periodicidade`).
5. `Commit` apenas após todas as inserções; depois do commit, notificação
   **best-effort** do agente (a varredura do ticker cobre a perda do aviso).

**Qualquer falha → rollback total**: nenhum KPI, trabalho ou meta órfão fica
no banco.

> A criação **nunca toca no Ollama** (FR-001): as etapas META e REQUISITO são
> processadas depois, pelo agente em segundo plano — ou sob demanda via
> `POST /kpis/{id}/generate-structure`.

### 2. Pipeline por etapa (transação própria por trabalho)

Cada trabalho é processado pelo agente **um por ciclo** (FR-012) numa única
transação:

1. **Entrada**: projeção de status do KPI (`Gerando Metas` ou
   `Gerando Requisitos`) e trabalho `EM_PROCESSAMENTO`.
2. **Reset** (`reset = true`): `DELETE` do conjunto antigo da etapa no KPI —
   na **mesma transação** da escrita dos novos registros (FR-015);
   `reset = false`: INSERT com filtro anti-duplicidade (existentes
   preservados — FR-007); **não há** `DELETE` por `ano` (a coluna foi
   removida — FR-006).
3. **Escrita**: metas ou requisitos novos (dedup em memória antes do INSERT);
   metas têm `periodo_referencia` com o prefixo de ano realinhado ao ano de
   criação do KPI (FR-008a) e `tipo_meta_realizado` normalizado
   (`normalizarTipoMeta`); requisitos têm `tipo_requisito`/`categoria`
   normalizados antes do INSERT.
4. **Sucesso**: `CONCLUIDO` no trabalho + projeção de status do KPI
   (META concluída → `Gerando Requisitos`; REQUISITO concluído → `PROCESSADO`).
5. **Falha** (Ollama, JSON inválido ou persistência): rollback da transação
   inteira — **nunca meio estado visível** (Constituição V) — trabalho
   `FALHA` com `tentativas_falha++`/`ultimo_erro` e KPI em `Falha Metas` ou
   `Falha Requisitos` (espelhando `ultimo_erro`/`tentativas_falha` para o
   campo de contrato `erro_processamento`). Retry só da etapa falha,
   respeitando o cooldown (FR-017).

### 3. Gerar Estrutura (`POST /kpis/{id}/generate-structure`)

1. Validações de entrada **antes de qualquer escrita** (FR-019).
2. Início de transação: com `objetivo` informado (`tipo = meta`), `UPDATE
   kpi.objetivo` + `INSERT` do trabalho `origem = MANUAL` na **mesma
   transação** (FR-020); demais casos, apenas `INSERT`.
3. `Commit` → notificação best-effort do agente; falha → rollback (nenhum
   trabalho gravado) e 500.

## Regras de comportamento

| Regra | Detalhe |
|-------|---------|
| Senhas/credenciais | Somente variáveis de ambiente (`DB_*`, `OLLAMA_*`); nunca em código ou nesta documentação |
| Idempotência de seeds | `CREATE DATABASE/TABLE IF NOT EXISTS` — o DDL pode ser reexecutado duas vezes seguidas sem erro (FR-012) |
| Formato de data/hora | Datas documentadas em dd/mm/aaaa; colunas `DATETIME` com `NOW()` |
| Escopo desta documentação | Somente docs — `scripts/schema.sql` foi alterado pela **feature 005** (mesmo change do código); esta página o descreve |

## Divergências encontradas

Registro obrigatório (regra: **somente reportar**, nunca corrigir nesta
feature). Formato: artefato · item · valor no código · valor no artefato.

| Data | Artefato | Item | Código | Artefato | Ação |
|------|----------|------|--------|----------|------|
| 18/11/2026 | — | Nenhuma divergência de caminhos, métodos, tabelas ou colunas entre `routes/route.go`/`service/`, `scripts/postman_collection.json` e `scripts/schema.sql` | | | Nenhuma |
| 20/11/2026 | — | Nenhuma divergência após a FR-022 da 004 (renomeada FR-008a pela 005; sem mudança de schema; só serviço/tests/docs) | | | Nenhuma |
| 22/11/2026 | — | Nenhuma divergência após a feature 005: `scripts/schema.sql`, código e docs descrevem o mesmo schema (sem catálogos, sem `ano` em `meta`, sem `status`/`criado_por` em `requisito_kpi`) | | | Nenhuma |

## Observações

Não são divergências de artefato; registradas para clareza:

1. A tabela `indicador` vem vazia no DDL (INSERT de exemplo comentado) —
   comportamento documentado em [endpoints.md](./endpoints.md) e no README.
2. O handler valida os 5 campos obrigatórios do payload (`nome`,
   `indicador_id`, `tipo_meta`, `periodicidade`, `objetivo`); `metas[]` não
   existe mais no payload (as metas são geradas pela etapa META) —
   comportamento real documentado em `docs/endpoints.md`.
3. **Validação em runtime**: a criação de KPI retorna 400/404/500 **com
   corpo** (FR-003/SC-006); os documentos de endpoints refletem o código.
