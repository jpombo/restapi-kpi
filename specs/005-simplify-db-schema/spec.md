# Feature Specification: Simplificação da Estrutura do Banco de Dados

**Feature Branch**: `005-simplify-db-schema`

**Created**: 20/11/2026

**Status**: Draft

**Input**: User description: "O objetivo desta fase é simplificar a estrutura do banco de dados. a estrutura das tabelas abaixo devem ser alteradas: CATEGORIA_NAO_FUNCIONAL: remover a tabela; TIPO_REQUISITO: remover a tabela; META: remover o campo ANO; alterar o campo TIPO_META_REALIZADO para possuir dominio (META_PERCENTUAL, META_NUMERICA, META_LOGICA); REQUISITO_KPI: coluna categoria_nao_funcional_id deve receber o dominio presente na tabela CATEGORIA_NAO_FUNCIONAL; remover a coluna STATUS; coluna tipo_requisito deve receber o dominio presente na tabela tipo_requisito; remover a coluna criado_por."

## Clarifications

### Session 2026-11-20

- Q: Quando a geração devolver um tipo, categoria ou tipo de meta fora dos domínios aceitos, o sistema deve normalizar para um valor válido ou falhar a etapa sem persistir nada? → A: Normalizar conforme a *Regra de normalização de domínio* (alias + fallback) e persistir.
- Q: A coluna de tipo em `requisito_kpi` deve se chamar `tipo_requisito` (recebendo valores como `TECNICO`/`NAO_FUNCIONAL`) ou manter o nome atual `tipo_requisito_id` guardando esses valores de domínio? → A: Renomear para `tipo_requisito` (valores de domínio textual).
- Q: A coluna de categoria em `requisito_kpi` deve manter o nome `categoria_nao_funcional_id` (como no pedido original) ou ser renomeada para `categoria_nao_funcional`, já que guardará nomes de domínio e não um id numérico? → A: **(revista em 20/11/2026)** Renomear para **`categoria`** (valores de domínio textual).
- Q: Com a remoção do campo `ano`, a realinhamento do ano no `periodo_referencia` (regra de coerência com o ano de criação do KPI — hoje **FR-008a**, antes FR-022) deve continuar aplicando-se só ao período, ou essa regra deixa de existir nesta feature? → A: Continuar realinhando o ano de `periodo_referencia` ao ano de criação do KPI quando o modelo retornar um ano diferente (FR-008a, sem a coluna `ano`).
- Q: Qual deve ser a grafia canônica dos valores de domínio de categoria persistidos (ex.: `Seguranca` como no catálogo antigo, `SEGURANCA` como nos exemplos de resposta da API, ou outra)? → A: Grafia do catálogo antigo: `Seguranca`, `Desempenho`, …

## Cenários de Usuário e Testes *(obrigatório)*

### User Story 1 - Simplificar o modelo de dados sem quebrar o fluxo de KPI (Priority: P1)

Como mantenedor do sistema, eu quero que as tabelas de catálogo `CATEGORIA_NAO_FUNCIONAL` e `TIPO_REQUISITO` deixem de existir e que `REQUISITO_KPI` passe a armazenar os domínios diretamente nas colunas de tipo e de categoria, para que o modelo fique mais simples, com menos chaves estrangeiras e consultas mais diretas — sem perder a capacidade de criar KPIs, gerar metas/requisitos e consultá-los.

**Why this priority**: É o núcleo da simplificação pedida; sem ela, as demais mudanças (domínios em `META`, remoção de colunas) não têm efeito prático no modelo.

**Independent Test**: Recriar o schema a partir do artefato canônico e executar o fluxo completo (criar KPI → gerar metas → gerar requisitos → consultar por ID) verificando que requisitos gravam tipo e categoria como valores de domínio e que as tabelas de catálogo não existem mais.

**Acceptance Scenarios**:

1. **Given** o schema atualizado, **When** a base é recriada do zero, **Then** as tabelas `categoria_nao_funcional` e `tipo_requisito` **não** são criadas e `requisito_kpi` contém colunas de domínio para tipo e categoria (FR-001, FR-002).
2. **Given** um KPI em processamento, **When** a etapa REQUISITO persiste os requisitos, **Then** cada requisito técnico grava o domínio de tipo correspondente na coluna `tipo_requisito` e cada requisito não funcional grava o domínio de categoria, **sem** lookup em tabela de catálogo (FR-003).
3. **Given** requisitos gravados com os novos domínios, **When** o cliente consulta `GET /kpis/{id}`, **Then** `requisitos_gerados` continua separando técnicos e não funcionais com os mesmos campos de negócio expostos hoje (código, título, descrição, prioridade, complexidade e, para não funcionais, categoria) (FR-004).
4. **Given** o novo schema, **When** qualquer escrita de requisito usa valores fora dos domínios definidos, **Then** os valores são normalizados para o domínio correspondente antes da gravação — nada fora do domínio é persistido (FR-005).

---

### User Story 2 - Simplificar metas: sem campo ANO e com domínio de tipo_meta_realizado (Priority: P1)

Como mantenedor do sistema, eu quero que `META` não tenha mais o campo `ANO` e que `TIPO_META_REALIZADO` aceite apenas `META_PERCENTUAL`, `META_NUMERICA` ou `META_LOGICA`, para eliminar redundância com `PERIODO_REFERENCIA` e travar o vocabulário do tipo de meta.

**Why this priority**: Impacta diretamente a identidade lógica da meta, a API de consulta e a geração via Ollama; é tão crítica quanto a US1 para o desenho do modelo.

**Independent Test**: Criar/regenerar metas e verificar que nenhuma linha nem resposta de API carrega `ano` como campo próprio, que a identidade da meta continua sem duplicatas por período e que `tipo_meta_realizado` só aceita os três valores do domínio.

**Acceptance Scenarios**:

1. **Given** o schema atualizado, **When** metas são persistidas, **Then** a tabela `meta` **não** possui a coluna `ano` e a identidade única da meta é definida sem ela (FR-006, FR-007).
2. **Given** uma meta persistida, **When** ela é exposta na consulta do KPI, **Then** o payload da meta **não** inclui o campo `ano` (FR-008).
3. **Given** a geração de metas, **When** o resultado é persistido, **Then** `tipo_meta_realizado` só pode ser `META_PERCENTUAL`, `META_NUMERICA` ou `META_LOGICA` — valores fora do domínio são normalizados antes da gravação (FR-009, FR-013).
4. **Given** duas metas para o mesmo KPI e mesmo período, **When** se tenta gravar duplicata lógica, **Then** a duplicata é impedida pela regra de identidade da meta sem depender de `ano` (FR-007).

---

### User Story 3 - Remover colunas ociosas de REQUISITO_KPI (Priority: P2)

Como mantenedor do sistema, eu quero remover `STATUS` e `CRIADO_POR` de `REQUISITO_KPI`, porque são valores constantes na prática e não participam de regras de negócio nem da resposta aos consumidores.

**Why this priority**: Reduz ruído no modelo e nos testes de persistência; não altera o contrato visível da API, por isso é P2.

**Independent Test**: Verificar que novos requisitos são gravados sem essas colunas, que o schema não as declara e que consultas/respostas de requisitos permanecem íntegras.

**Acceptance Scenarios**:

1. **Given** o schema atualizado, **When** um requisito é inserido, **Then** a gravação não inclui `status` nem `criado_por` (FR-010).
2. **Given** requisitos já no novo formato, **When** o cliente consulta o KPI, **Then** a resposta de `requisitos_gerados` é a mesma em termos de campos de negócio expostos hoje, sem depender das colunas removidas (FR-004).

---

### Edge Cases

- Quando a geração (Ollama) devolve categoria ou `tipo_meta_realizado` fora dos domínios → aplicar a *Regra de normalização de domínio* (alias + fallback) e persistir o resultado normalizado; a normalização MUST ser determinística e testável (FR-005, FR-013).
- O que acontece com metas cuja identidade, sem `ano`, dependeria só de `periodo_referencia` nulo? → a regra de identidade/lacuna de período nulo deve permanecer sem reintroduzir duplicatas (comportamento já tratado pela aplicação quando o período é nulo).
- O que acontece se existirem dados históricos com `ano`/`status`/`criado_por`/FKs? → fora de escopo de migração incremental: o ambiente PoC é reconstruído a partir do artefato canônico de schema (sem preservação de histórico).
- E `periodo_referencia` ainda trouxer o ano embutido (ex.: `2026-01`)? → permanece como está; a simplificação remove o campo `ano` dedicado, não reformata o período. Quando o ano embutido em `periodo_referencia` difere do ano de criação do KPI, o ano do período é realinhado ao ano de criação (FR-008a mantida, sem coluna `ano`).

## Requirements *(obrigatório)*

### Functional Requirements

- **FR-001**: O schema MUST **não** conter a tabela `categoria_nao_funcional`.
- **FR-002**: O schema MUST **não** conter a tabela `tipo_requisito`.
- **FR-003**: `requisito_kpi` MUST armazenar o tipo do requisito na coluna **`tipo_requisito`** (renomeada a partir de `tipo_requisito_id`) como valor de domínio oriundo do antigo catálogo `tipo_requisito` (valores `TECNICO` e `NAO_FUNCIONAL`), **sem** chave estrangeira para tabela de catálogo.
- **FR-004**: As respostas de consulta de KPI MUST continuar expor o conjunto de requisitos com os campos de negócio hoje documentados (técnicos e não funcionais, com categoria quando aplicável), sem exigir as tabelas de catálogo removidas.
- **FR-005**: O sistema MUST impedir a persistência de tipo ou categoria de requisito **fora** dos domínios definidos, conforme a *Regra de normalização de domínio* abaixo: a **categoria** recebida fora do domínio MUST ser normalizada antes da gravação; o **tipo** MUST ser impossível de sair do domínio por construção (constantes `TECNICO`/`NAO_FUNCIONAL`), coberto por teste. Nunca persistir texto livre fora do domínio.
- **FR-006**: A tabela `meta` MUST **não** possuir a coluna `ano`.
- **FR-007**: A identidade lógica de uma meta MUST permanecer única por KPI e período **sem** o campo `ano` (sem duplicatas lógicas na geração).
- **FR-008**: O payload de meta nas respostas de consulta MUST **não** incluir o campo `ano`.
- **FR-008a**: Quando o ano embutido em `periodo_referencia` difere do ano de criação do KPI, o sistema MUST realinhar o ano do período ao ano de criação do KPI antes da persistência (mantém a regra FR-022 da feature anterior, agora sem a coluna `ano`).
- **FR-009**: `meta.tipo_meta_realizado` MUST aceitar exclusivamente os valores `META_PERCENTUAL`, `META_NUMERICA` e `META_LOGICA`.
- **FR-010**: A tabela `requisito_kpi` MUST **não** possuir as colunas `status` e `criado_por`.
- **FR-011**: A coluna **`categoria`** (renomeada a partir de `categoria_nao_funcional_id`) em `requisito_kpi` MUST armazenar valores do domínio do antigo catálogo `categoria_nao_funcional` (nomes de categoria em texto com a **grafia do catálogo antigo**, ex.: `Seguranca` — **não** ids numéricos), **sem** chave estrangeira para tabela de catálogo; continua aplicável apenas a requisitos não funcionais.
- **FR-012**: O artefato canônico de schema MUST refletir todas as alterações acima de forma idempotente e reexecutável, permanecendo a fonte da verdade do modelo.
- **FR-013**: A geração de metas via Ollama MUST produzir `tipo_meta_realizado` compatível com o domínio de FR-009; valores incompatíveis MUST ser normalizados conforme a *Regra de normalização de domínio* antes da persistência (nunca gravar fora do domínio).
- **FR-014**: Documentação do modelo de dados e contratos de API MUST ser atualizados no mesmo change que altera o schema (sem divergência entre código, schema e docs).

### Regra de normalização de domínio *(comum a FR-005 e FR-013)*

Entrada → valor persistido (sempre `trim` + case-insensitive; MUST ser determinística e testável; fallback fixo quando não houver correspondência):

| Domínio | Valores canônicos | Alias aceitos | Fallback |
|---------|-------------------|---------------|----------|
| `requisito_kpi.categoria` | `Seguranca`, `Desempenho`, `Confiabilidade`, `Usabilidade`, `Portabilidade`, `Manutenibilidade`, `Compatibilidade` | `PERFORMANCE`→`Desempenho`; `DISPONIBILIDADE`→`Confiabilidade`; `ESCALABILIDADE`→`Portabilidade`; `AUDITABILIDADE`/`INTEGRIDADE`→`Manutenibilidade` | `Confiabilidade` |
| `requisito_kpi.tipo_requisito` | `TECNICO`, `NAO_FUNCIONAL` | não se aplica — valor atribuído por constantes de domínio no código, nunca recebido como texto livre | não se aplica |
| `meta.tipo_meta_realizado` | `META_PERCENTUAL`, `META_NUMERICA`, `META_LOGICA` | `PERCENTUAL`→`META_PERCENTUAL`; `NUMERICA`/`NUMERO`→`META_NUMERICA`; `LOGICA`/`BOOLEANA`/`SIM_NAO`→`META_LOGICA` | `META_NUMERICA` |

Os fallbacks `Confiabilidade` e `META_NUMERICA` são escolhas ratificadas neste change (consistente com a Clarificação Q1: normalizar, nunca falhar a etapa); alterá-los exige mudar esta spec e as tasks T003/T004/T037 no mesmo change.

### Key Entities

- **Requisito de KPI**: registro gerado por KPI com código, título, descrição, prioridade, complexidade; **tipo** (`TECNICO` | `NAO_FUNCIONAL`, coluna `tipo_requisito`) e, para não funcionais, **categoria** (coluna `categoria`, domínio de nomes de categoria em texto), gravados como valores de domínio — sem FK para catálogos; sem `status`/`criado_por`.
- **Meta de KPI**: registro de meta por período de referência com valores numérico/percentual/mín/máx, **tipo de realização** (`META_PERCENTUAL` | `META_NUMERICA` | `META_LOGICA`) e observação; **sem** campo `ano` dedicado; identidade única por KPI + período.
- **Catálogos removidos** (apenas como origem de domínio): `tipo_requisito` e `categoria_nao_funcional` deixam de existir como tabelas; seus valores passam a viver nos domínios das colunas de `requisito_kpi`.

## Success Criteria *(obrigatório)*

### Measurable Outcomes

- **SC-001**: Após a mudança, a recriação limpa da base a partir do artefato canônico **não** contém as tabelas `tipo_requisito` nem `categoria_nao_funcional` (0 tabelas de catálogo removidas presentes).
- **SC-002**: O fluxo completo (criar KPI → gerar metas → gerar requisitos → consultar) completa com sucesso após a simplificação, sem regressão de status do pipeline.
- **SC-003**: 100% das metas persistidas após a mudança apresentam `tipo_meta_realizado` ∈ {`META_PERCENTUAL`, `META_NUMERICA`, `META_LOGICA`} e nenhuma resposta de meta inclui o campo `ano`.
- **SC-004**: 100% dos requisitos persistidos após a mudança gravam tipo e categoria (quando aplicável) como valores de domínio, e 0 registros dependem das colunas removidas `status`/`criado_por`.
- **SC-005**: A duplicata lógica de meta (mesmo KPI + mesmo período) permanece impedida em 100% dos casos de teste de geração sem o campo `ano`.
- **SC-006**: Cobertura de testes do projeto permanece ≥ 80% após a mudança (gate da constituição).

## Assumptions

- Ambiente PoC: o schema é **recriado** a partir do artefato canônico; **não** há migração incremental de dados históricos com as colunas/tabelas removidas.
- `periodo_referencia` permanece como está (inclusive quando embute o ano no texto do período); a simplificação remove apenas o campo `ano` dedicado de `meta`. A coerência de ano do período com a criação do KPI (realinhamento quando o modelo retorna ano diferente) permanece obrigatória (FR-008a).
- Os valores de domínio de categoria usam a **grafia do catálogo antigo** (ex.: `Seguranca`, `Desempenho`, `Confiabilidade`, `Usabilidade`, `Portabilidade`, `Manutenibilidade`, `Compatibilidade`) — fonte canônica do domínio (FR-011); exemplos de resposta da API com outra grafia devem ser alinhados nos docs no mesmo change.
- Requisitos **técnicos** não têm categoria (valor ausente/nulo), como já ocorre hoje.
- `STATUS` e `CRIADO_POR` removidos de `requisito_kpi` eram constantes na prática (`APROVADO`, `OLLAMA_GENERATOR`) e não são expostos como campos de negócio nas respostas atuais de `requisitos_gerados`.
- O contrato de criação de KPI, a fila de trabalhos e o status por etapa do KPI **não** mudam nesta feature.
- Escopo: apenas simplificação estrutural do banco e o alinhamento obrigatório de código/docs/testes; sem novos endpoints.
