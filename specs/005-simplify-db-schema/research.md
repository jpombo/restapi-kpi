# Pesquisa Técnica: Simplificação da Estrutura do Banco de Dados

**Feature**: 005-simplify-db-schema | **Data**: 20/11/2026 | **Especificação**: [spec.md](./spec.md)

Nenhum `NEEDS CLARIFICATION` restou no `plan.md`. Este documento registra as decisões técnicas derivadas da spec, das clarificações (sessão 20/11/2026) e da Constituição.

## R1 — DDL: remoção de catálogos e novas formas de `meta`/`requisito_kpi`

- **Decisão**: em `scripts/schema.sql`:
  - **DROP** de `tipo_requisito` e `categoria_nao_funcional` (e seeds associados); remoção das FKs `fk_requisito_tipo` e `fk_requisito_categoria`.
  - `meta` recriada **sem** `ano`; `uq_meta_kpi_periodo (kpi_id, periodo_referencia)`.
  - `requisito_kpi` recriada com `tipo_requisito VARCHAR(15) NOT NULL` (valores `TECNICO`|`NAO_FUNCIONAL`), `categoria VARCHAR(50) NULL` (grafia do catálogo antigo), **sem** `status`/`criado_por`; mantém `uq_requisito_kpi_codigo`.
  - Mantém o padrão atual: transacionais com `DROP TABLE IF EXISTS` + `CREATE TABLE IF NOT EXISTS`; `indicador` e `trabalho_geracao` inalterados. **Sem** `ALTER TABLE` incremental (PoC recria do zero — Assumptions da spec).
- **Justificativa**: Constituição II (DDL canônico idempotente, mesmo change do código); spec proíbe tabelas de catálogo e colunas removidas.
- **Alternativas avaliadas**: `ALTER` sobre base existente (rejeitado — sem migração histórica na spec); manter tabelas vazias só com seeds (rejeitado — FR-001/FR-002 proíbem a existência da tabela).

## R2 — Domínio de tipo de requisito e determinação do valor

- **Decisão**: coluna `tipo_requisito` textual; constantes em `models/`:
  `TipoReqTecnico = "TECNICO"`, `TipoReqNaoFuncional = "NAO_FUNCIONAL"`.
  O valor **não** vem do texto livre do modelo: a listagem do Ollama já separa `requisitos_tecnicos` × `requisitos_nao_funcionais` — `converterRequisitos` grava `TECNICO` para a lista técnica e `NAO_FUNCIONAL` para a não funcional (substituindo os inteiros 1/2 e o `switch` em `GetRequisitosByKPI`).
- **Justificativa**: FR-003/FR-005; elimina a semântica de IDs fixos do catálogo removido.
- **Alternativas avaliadas**: inferir tipo por prefixo de código (`RT-`/`RNF-`) (rejeitado — frágil); manter IDs 1/2 em coluna numérica (rejeitado — spec pede domínio textual do catálogo).

## R3 — Domínio de categoria e normalização determinística

- **Decisão**: domínio canônico = grafia do catálogo antigo:
  `Seguranca`, `Desempenho`, `Confiabilidade`, `Usabilidade`, `Portabilidade`, `Manutenibilidade`, `Compatibilidade`.
  Função pura `normalizarCategoria(input string) string` em `service/`:
  1. trim + comparação **case-insensitive** com cada valor do domínio (ex.: `SEGURANCA` → `Seguranca`);
  2. mapa de alias para vocabulário do Modelfile/IA (ex.: `PERFORMANCE`→`Desempenho`, `DISPONIBILIDADE`→`Confiabilidade`, `ESCALABILIDADE`→`Portabilidade`, `AUDITABILIDADE`/`INTEGRIDADE`→`Manutenibilidade` — tabela fixa versionada no código);
  3. sem correspondência → **default fixo `Confiabilidade`** (neutro, determinístico, testado; documentado em docs no mesmo change).
  Técnicos: `categoria` sempre `NULL`.
- **Justificativa**: FR-005 + clarificação “normalizar e persistir”; normalização deve ser determinística e testável sem Ollama (Constituição III).
- **Alternativas avaliadas**: falhar a etapa (rejeitado — clarificação escolheu normalizar); aceitar texto livre (rejeitado — FR-005); `NULL` para desconhecido em não funcional (rejeitado — FR-011 espera valor de domínio em NF); descartar o requisito (rejeitado — quebraria a contagem da etapa).

## R4 — Domínio de `tipo_meta_realizado` e normalização

- **Decisão**: domínio exato: `META_PERCENTUAL`, `META_NUMERICA`, `META_LOGICA`.
  `normalizarTipoMeta(s string) string` (função pura):
  - case-insensitive + trim;
  - alias: `PERCENTUAL`/`%`/`META_PERCENTUAL` → `META_PERCENTUAL`; `NUMERICA`/`NUMERICA`/`NUMERO`/`META_NUMERICA` → `META_NUMERICA`; `LOGICA`/`BOOLEANA`/`SIM_NAO`/`INTERVALO`/`META_LOGICA` → `META_LOGICA`;
  - **default** (sem match): `META_NUMERICA` (mais genérico para metas numéricas/percentuais do prompt atual).
  Prompt da etapa META (`instrucaoMetas`) passa a pedir **apenas** um dos três valores e **remove** o campo `ano` do shape JSON.
- **Justificativa**: FR-009/FR-013 + clarificação de normalização; prompt alinhado reduz a carga de normalização.
- **Alternativas avaliadas**: falhar a etapa (rejeitado — clarificação); mapear `MAIOR_MELHOR` etc. sem default (rejeitado — sem match restaria inválido).

## R5 — Identidade de meta e dedup sem `ano`

- **Decisão**: `chaveMeta` em `service/dedup.go` passa a ser **apenas** `periodo string` (vazio para `NULL`). Índice único `uq_meta_kpi_periodo (kpi_id, periodo_referencia)`. Dedup em memória e `INSERT IGNORE` permanecem; período `NULL` continua dedupado só pela aplicação (MySQL não colide `NULL` em índice único — comportamento já documentado).
- **Justificativa**: FR-006/FR-007; mantém Constituição V (retries não duplicam).
- **Alternativas avaliadas**: identidade por hash de valores numéricos (rejeitado — overengineering; período basta).

## R6 — FR-022 sem coluna `ano` (realinhamento só do período)

- **Decisão**:
  - `ancorarMetaAnoCriacao` → vira `realinharPeriodoMeta(m *models.Meta, ano uint)`: só chama `models.RealinharAnoPeriodo` em `PeriodoReferencia` (usa `models.AnoEmSP(kpi.DataCriacao)`).
  - **Remover** `DELETE FROM meta WHERE kpi_id = ? AND ano != ?` no merge `reset=false` (coluna inexiste; sem legado a descartar no PoC recriado).
  - Prompt: manter instrução de manter `periodo_referencia` no ano de criação (via `ano_criacao` no payload **ou** só na instrução); **remover** `ano (number)` do shape pedido e do struct `Meta`.
- **Justificativa**: clarificação Q4 (FR-008a); Constituição II (código não assume coluna ausente do DDL).
- **Alternativas avaliadas**: manter coluna `ano` oculta só no banco (rejeitado — FR-006).

## R7 — Queries e leitura de requisitos sem JOIN de catálogo

- **Decisão**:
  - `ListarRequisitosPorKPI`: `SELECT r.tipo_requisito, r.codigo, r.titulo, r.descricao, r.categoria, r.prioridade, r.complexidade_estimada FROM requisito_kpi r WHERE r.kpi_id = ?` — **sem** `LEFT JOIN`.
  - `GetRequisitosByKPI`: `switch` em `TipoRequisito == "TECNICO"` / `"NAO_FUNCIONAL"` em vez de `1`/`2`.
  - Remover `SELECT id FROM categoria_nao_funcional` (lookup) de `converterRequisitos` e de `database` (se existir caminho legado).
  - INSERTs: colunas novas; **sem** `status`, `criado_por`, `tipo_requisito_id`, `categoria_nao_funcional_id`.
- **Justificativa**: FR-001–004, FR-010–011; reduz I/O e dependência de catálogo.
- **Alternativas**: view virtual no MySQL (rejeitado — esconde a simplificação).

## R8 — Contrato de API (`GET /kpis/{id}`)

- **Decisão**: `MetaResponse` **sem** `ano` (FR-008). `requisitos_gerados` mantém os mesmos campos de negócio (`categoria` como string de domínio nos NF). Exemplos em `docs/endpoints.md` e asserts Postman: `tipo_meta_realizado` ∈ domínio; `categoria` com grafia do catálogo (ex.: `Seguranca`); sem chave `ano` nas metas. Envelope de erro e demais endpoints **inalterados** (spec: sem mudança de contrato de criação/fila/status).
- **Justificativa**: Constituição I (Postman/docs no mesmo change); FR-004/FR-008/FR-014.
- **Alternativas**: manter `ano` calculado só na resposta (rejeitado — FR-008 proíbe o campo no payload).

## R9 — Prompt Ollama e Modelfile

- **Decisão**:
  - `instrucaoMetas`: pedir `periodo_referencia` `AAAA-MM`, valores numéricos/percentuais e `tipo_meta_realizado` restrito aos três do domínio; **sem** campo `ano` no JSON.
  - `scripts/Modelfile`: atualizar a lista de categorias pedidas para a grafia do catálogo (7 valores) para reduzir divergência; a normalização (R3) continua obrigatória mesmo com o prompt alinhado.
  - Chamadas continuam confinadas em `ollama/client.go` com timeout (Constituição V) — **sem** mudança de transporte.
- **Justificativa**: FR-013; reduz erro do modelo sem depender só do pós-processamento.
- **Alternativas**: modelo novo (rejeitado — quebra instalação documentada).

## R10 — Testes e gate de cobertura

- **Decisão**:
  - Novos testes de unidade puros: `normalizarCategoria`, `normalizarTipoMeta`, `DedupMetas` só por período, `realinharPeriodoMeta`.
  - Atualizar sqlmock: INSERT/SELECT sem colunas removidas; sem `ExpectQuery` de catálogo; sem `DELETE ... ano`.
  - Handlers: resposta de meta sem `ano`.
  - Manter cobertura agregada ≥ 80% (gate atual já ≥ 80% nos pacotes principais).
- **Justificativa**: Constituição III.
- **Alternativas**: cobertura só em service (rejeitado — gate é do projeto).

## R11 — Artefatos auxiliares

- **Decisão**: `scripts/reset.sql` — atualizar comentário (catálogos de requisito/categoria **não** existem mais; `indicador` permanece). `README.md` e `docs/arquitetura.md` — remover menções a `ano` da meta e a tabelas de catálogo no fluxo de requisitos.
- **Justificativa**: Constituição IV.
