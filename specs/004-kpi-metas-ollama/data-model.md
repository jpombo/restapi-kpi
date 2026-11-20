# Modelo de Dados: Geração de Metas e Requisitos via Ollama a partir do Objetivo

**Feature**: 004-kpi-metas-ollama | **Data**: 14/11/2026 | **Especificação**: [spec.md](./spec.md)

Fonte da verdade do schema: `scripts/schema.sql` (atualizado na mesma mudança — Constituição II).

**Glossário**: a "tabela de trabalhos" da spec = tabela `trabalho_geracao` (SQL); "trabalhos" = linhas de `trabalho_geracao` (T1 da análise `/speckit.analyze`).

## 1. Entidades

### 1.1 `kpi` (ALTERAÇÃO)

| Coluna | Tipo | Mudança | Observação |
|--------|------|---------|------------|
| `id` | INT UNSIGNED PK AI | — | |
| `indicador_id` | INT UNSIGNED FK → `indicador` (RESTRICT) | — | obrigatório (Premissas) |
| `nome` | VARCHAR(255) NOT NULL | — | |
| `descricao` | TEXT NULL | — | exposta na resposta de criação |
| `objetivo` | TEXT NOT NULL | **NOVA** | base da geração de metas; exposta nas consultas (FR-018) |
| `ativo` | TINYINT(1) DEFAULT 1 | — | |
| `data_criacao` | DATETIME DEFAULT CURRENT_TIMESTAMP | — | vira `created_at` na resposta (PT-BR) |
| `status` | VARCHAR(20) NOT NULL DEFAULT 'CRIADO' | **alargada** | valores por etapa (§2) |
| `tentativas_falha`, `ultimo_erro`, `data_ultima_tentativa` | (existentes) | mantidas | projeção de diagnóstico; **fonte de elegibilidade** migra para `trabalho_geracao` |
| `tipo_meta` | — | **REMOVIDA** | vai para snapshot do trabalho META (FR-007) |
| `periodicidade` | — | **REMOVIDA** | vai para snapshot do trabalho META (FR-007) |
| `formula_calculo` | — | **REMOVIDA** | FR-008 |
| `unidade_medida_kpi` | — | **REMOVIDA** | FR-008 |

Índices: `(ativo, data_criacao)`, `(indicador_id)`, `idx_kpi_status_tentativa` (mantido — leitura por status).

### 1.2 `trabalho_geracao` (NOVA — fila do agente)

Ver definição DDL em `research.md` §R3. Resumo semântico:

| Coluna | Papel |
|--------|-------|
| `kpi_id` FK (CASCADE) | dono do trabalho |
| `tipo` (`META`\|`REQUISITO`) | qual etapa processar |
| `origem` (`AUTOMATICA`\|`MANUAL`) | criação automática × Gerar Estrutura |
| `reset` (bool, default 0) | substituir (`true`) vs. acrescentar (`false`) o conjunto da etapa |
| `objetivo`, `tipo_meta`, `periodicidade` | **snapshot dos inputs da etapa META** (FR-007/R5) — objetivo copiado do KPI no enqueue (ou atualizado no enqueue quando informado — FR-020) |
| `tecnico`, `naotecnico` | quantidades da etapa REQUISITO (nullable → modelo decide) |
| `status` (`PENDENTE`\|`EM_PROCESSAMENTO`\|`CONCLUIDO`\|`FALHA`) | ciclo de vida do trabalho |
| `tentativas_falha`, `ultimo_erro`, `data_ultima_tentativa` | política de retry **por etapa** (reuso de `Cooldown`) |
| `data_criacao` | ordem/fila |
| `idx_trabalho_elegivel (status, tentativas_falha, data_ultima_tentativa)` | varredura do agente (espelha R10 da 003) |

### 1.3 `meta` (ALTERAÇÃO — anti-duplicidade e coerência de datas)

- Sem mudança de colunas. **Novo índice único**: `uq_meta_kpi_periodo (kpi_id, ano, periodo_referencia)` — identidade lógica da meta (FR-021/R6).
- Nota: em MySQL, `NULL` em coluna de índice único não colide; o dedup de `periodo_referencia NULL` é garantido pela camada de aplicação (R6).
- **Coerência de datas (FR-022/SC-013)**: `ano` = ano de `kpi.data_criacao` em `America/Sao_Paulo`; `periodo_referencia` `AAAA-MM` tem o prefixo de ano realinhado na geração; no merge com `reset=false`, metas existentes com `ano` divergente do ano de criação são descartadas (`DELETE` prévio).

### 1.4 `requisito_kpi` (ALTERAÇÃO — anti-duplicidade)

- Sem mudança de colunas. **Novo índice único**: `uq_requisito_kpi_codigo (kpi_id, codigo)`.
- `tipo_requisito_id` 1 = TÉCNICO, 2 = NÃO FUNCIONAL (inalterado, IDs fixos no código).

### 1.5 `indicador`, `tipo_requisito`, `categoria_nao_funcional` (sem alteração)

- `tipo_meta`/`periodicidade` **não** existem em `indicador` — com a remoção de `kpi.tipo_meta`, os valores passam a existir apenas nos trabalhos e nas metas geradas.

## 2. Máquina de estados — `kpi.status` (projeção) × `trabalho_geracao.status`

Valores de `kpi.status` (contrato de API — exatamente a spec):

```text
                    ┌──────────────────────────────────────────────────┐
                    │             (enfileira META + REQUISITO)         │
                    ▼                                                  │
                 CRIADO ──(inicia META)──► Gerando Metas ──(falha)──► Falha Metas
                    ▲                           │                         │
                    │                           │ sucesso META            │ retry elegível
                    │                           ▼                         │ (cooldown)
                    │                    Gerando Requisitos ──(falha)──► Falha Requisitos
                    │                           │                         │
                    │                           │ sucesso REQUISITO       │ retry elegível
                    │                           ▼                         │
                    └──(reset manual volta a │ PROCESSADO ◄──────────────┘──(nova etapa manual)
                        processar a etapa)───┘        │
                                                  (Falha * → retenta só
                                                   a etapa falha — FR-017)
```

Regras de transição (FR-009/010/011/012/017):

| De | Evento | Para |
|----|--------|------|
| `CRIADO` | trabalho META inicia | `Gerando Metas` |
| `Gerando Metas` | META conclui | `Gerando Requisitos` (próximo trabalho) |
| `Gerando Metas` | META falha | `Falha Metas` (processo **interrompido** — reqs não rodam) |
| `Gerando Requisitos` | REQUISITO conclui (ambos os históricos OK) | `PROCESSADO` |
| `Gerando Requisitos` | REQUISITO falha | `Falha Requisitos` (metas preservadas) |
| `Falha Metas` | retry elegível | `Gerando Metas` (só a etapa de metas) |
| `Falha Requisitos` | retry elegível | `Gerando Requisitos` (só a etapa de requisições) |
| `Gerando *` | restart do processo | etapa re-enfileirada (`EM_PROCESSAMENTO`→`PENDENTE`); status re-derivado da etapa (retomada) |
| `PROCESSADO` | Gerar Estrutura `tipo=meta` | `Gerando Metas` (após sucesso → `PROCESSADO` pois reqs existem) |
| `PROCESSADO` | Gerar Estrutura `tipo=requisito` (com metas OK) | `Gerando Requisitos` (após sucesso → `PROCESSADO`) |

Ciclo de vida do trabalho: `PENDENTE → EM_PROCESSAMENTO → CONCLUIDO | FALHA`; `FALHA` volta a `PENDENTE` quando o cooldown libera (reuso de `Elegivel`/`Cooldown`); startup marca `EM_PROCESSAMENTO → PENDENTE`.

## 3. Modelos de domínio (`models/models.go`)

| Struct | Mudança |
|--------|---------|
| `KPI` | −`TipoMeta`, −`Periodicidade`, −`FormulaCalculo`, −`UnidadeMedidaKPI`; +`Objetivo string \`db:"objetivo"\`` |
| `CreateKPIRequest` | −`Metas []MetaRequest`, −`FormulaCalculo`, −`UnidadeMedidaKPI`; +`Objetivo string \`json:"objetivo"\`` (sem tags `validate:` — BL-0013; validação manual no handler; `TipoMeta`/`Periodicidade` continuam **no payload** de entrada) |
| `CreateKPIResponse` (NOVO) | `created_at` (PT-BR via helper existente), `id`, `nome`, `descricao`, `status` — exatamente 5 campos (SC-007) |
| `GerarEstruturaRequest` (NOVO) | `id uint`, `tipo string`, `resetMetas bool`, `resetRequisitos bool`, `objetivo *string`, `tecnico *uint`, `naotecnico *uint` |
| `GeneratedRequirements` | **−`KPIAnalisado`/`kpi_analisado`** (FR-016); demais campos inalterados |
| `KPIResponse` | +`Objetivo` (FR-018); −`TipoMeta`, −`Periodicidade` (não existem mais em `kpi`); `metas`/`status`/`erro_processamento` inalterados |
| `KPIRequest` (payload Ollama) | −`FormulaCalculo`, −`UnidadeMedidaKPI`; +`Objetivo`; +`Tecnico`/`Naotecnico` opcionais (etapa reqs) |
| constantes de status | `StatusCriado`, `StatusProcessado` mantidos; **−`StatusFalha`**; +`StatusGerandoMetas`, `StatusFalhaMetas`, `StatusGerandoRequisitos`, `StatusFalhaRequisitos` (valores PT-BR) |
| `TrabalhoGeracao` (NOVO) | espelho Go da tabela §1.2 |
| `MetaRequest`/`Meta`/`MetaResponse` | inalterados (agora preenchidos pela geração) |

## 4. Relacionamentos (resumo)

```text
indicador 1 ──── * kpi 1 ──── * meta            (meta: índice único kpi_id+ano+periodo)
                   │  │
                   │  └────── * requisito_kpi   (índice único kpi_id+codigo)
                   │
                   └───────── * trabalho_geracao (NOVO; FK cascade; 1 linha por etapa/execução)
```

## 5. Regras de consistência

1. **Sequência** (FR-009): nunca existe trabalho REQUISITO elegível enquanto houver trabalho META do mesmo KPI não concluído (`PENDENTE`/`EM_PROCESSAMENTO`/`FALHA`).
2. **Bloqueio de entrada** (R9): `tipo=requisito` no Gerar Estrutura só é aceito quando não há trabalho META elegível/falho e existem metas concluídas.
3. **Obrigatoriedade condicional** (FR-019): `resetMetas=true` ⇒ `objetivo` obrigatório; `resetRequisitos=true` ⇒ `tecnico|naotecnico` ≥ 1; violações rejeitadas **antes** do enqueue.
4. **`objetivo`** (FR-020): `resetMetas=false` + `objetivo` informado ⇒ `kpi.objetivo` atualizado na mesma transação do enqueue; ausente ⇒ snapshot do trabalho copia o valor gravado.
5. **Reset por etapa** (FR-015): `reset=true` no trabalho ⇒ `DELETE` do conjunto da etapa no KPI **na mesma transação** da escrita dos novos registros; `reset=false` ⇒ INSERT com filtro anti-duplicidade (existentes preservados).
6. **Anti-duplicidade** (FR-021): dedup em memória antes do INSERT **+** índices únicos como garantia; resposta do modelo com repetições é filtrada sem erro (log do total descartado).
7. **Transação por etapa**: sucesso da etapa grava registros + `CONCLUIDO` no trabalho + projeção de status do KPI; falha grava `FALHA` + contadores no trabalho + `Falha *` no KPI **e espelha `ultimo_erro`/`tentativas_falha` em `kpi`** (mantém o campo de contrato `erro_processamento` das consultas) — nunca meio estado visível (Constituição V).
8. **`PROCESSADO`** somente quando existe trabalho `CONCLUIDO` das duas etapas (histórico) — crie metas manualmente sem reqs nunca deixa o KPI `PROCESSADO`.
