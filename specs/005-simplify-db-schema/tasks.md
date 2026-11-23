# Tarefas: Simplificação da Estrutura do Banco de Dados

**Entrada**: Documentos de design de `/specs/005-simplify-db-schema/`

**Pré-requisitos**: plan.md (obrigatório), spec.md (obrigatório para user stories), research.md, data-model.md, contracts/kpi-api.md, quickstart.md

**Testes**: Incluídos — exigidos pela Constituição III (red-green) e referenciados pelo `quickstart.md` §2.

**Organização**: Tarefas agrupadas por user story para implementação e teste independentes. O DDL canônico (`scripts/schema.sql`) é alterado **por story** (e não de uma vez na Fundação) para que o artefato canônico sempre case com o código daquela story e o teste independente de cada uma passe isoladamente (Assumptions da spec: PoC recria do zero, sem migração incremental).

## Formato: `[ID] [P?] [Story] Descrição`

- **[P]**: Paralelizável (arquivos diferentes, sem dependências entre si)
- **[Story]**: User story dona da tarefa (US1, US2, US3)
- Caminhos exatos em cada descrição

## Convenções de Caminho

- Single project (Go 1.21, module `kpi-requirement-generator`) — estrutura real em `models/`, `handlers/`, `service/`, `database/`, `ollama/`, `routes/`, `scripts/`, `docs/` na raiz do repositório
- Artefatos da spec em `specs/005-simplify-db-schema/`

---

## Fase 1: Preparação (infraestrutura compartilhada)

**Propósito**: Baseline verde antes de qualquer mudança

- [X] T001 [P] Verificar baseline verde na branch `005-simplify-db-schema`: rodar `gofmt -l .`, `go build ./... && go vet ./...` e `go test -count=1 -race ./...`, registrando a cobertura atual pelos comandos de `docs/testes.md` (gate ≥ 80% da Constituição III)
- [X] T002 [P] Confirmar que o DDL baseline carrega em um MySQL fresco: `mysql -u restkpi -p < scripts/schema.sql` contra banco `restmetas` recém-criado e `mysql -u restkpi -p < scripts/reset.sql` (quickstart.md §1) antes das mudanças de schema

**Ponto de verificação**: Baseline de build/teste/DDL confirmado — mudanças podem começar

---

## Fase 2: Fundação (pré-requisitos bloqueantes)

**Propósito**: Vocabulário de domínio e regras puras de normalização compartilhadas pelas stories (FR-005/FR-009/FR-013; research R2/R3/R4)

**⚠️ CRÍTICO**: Nenhum trabalho de user story pode começar até esta fase terminar

- [X] T003 [P] Escrever testes FRACASSANDO em `service/normalizacao_test.go` (arquivo novo) para as funções puras de normalização: `normalizarCategoria` — trim + case-insensitive sobre os 7 valores canônicos do catálogo antigo (`Seguranca`, `Desempenho`, `Confiabilidade`, `Usabilidade`, `Portabilidade`, `Manutenibilidade`, `Compatibilidade`), alias do vocabulário da IA (`PERFORMANCE`→`Desempenho`, `DISPONIBILIDADE`→`Confiabilidade`, `ESCALABILIDADE`→`Portabilidade`, `AUDITABILIDADE`/`INTEGRIDADE`→`Manutenibilidade`) e default fixo `Confiabilidade` sem correspondência; `normalizarTipoMeta` — trim + case-insensitive sobre `META_PERCENTUAL`/`META_NUMERICA`/`META_LOGICA`, alias (`PERCENTUAL`→`META_PERCENTUAL`, `NUMERICA`/`NUMERO`→`META_NUMERICA`, `LOGICA`/`BOOLEANA`/`SIM_NAO`→`META_LOGICA`) e default `META_NUMERICA` (FR-005/FR-009/FR-013; clarificações Q1; research R3/R4)
- [X] T004 Implementar `normalizarCategoria` e `normalizarTipoMeta` como funções puras em `service/normalizacao.go` (tabela de alias versionada no código, determinísticas e testáveis sem MySQL/Ollama — depende de T003)
- [X] T005 [P] Acrescentar em `models/models.go` as constantes de domínio de tipo de requisito `TipoReqTecnico = "TECNICO"` e `TipoReqNaoFuncional = "NAO_FUNCIONAL"` (FR-003; research R2) — aditivo, sem quebrar compilação

**Ponto de verificação**: Fundação pronta — normalização e constantes de domínio disponíveis; a implementação das user stories pode começar

---

## Fase 3: User Story 1 - Simplificar o modelo de dados sem quebrar o fluxo de KPI (Prioridade: P1) 🎯 MVP

**Objetivo**: Remover as tabelas de catálogo `tipo_requisito` e `categoria_nao_funcional`; `requisito_kpi` grava tipo (`TECNICO`|`NAO_FUNCIONAL`) e categoria (nomes do catálogo antigo) como valores de domínio textuais, sem FK, sem lookup — mantendo criação, geração e consulta de KPIs funcionando

**Teste independente**: Recriar o schema (`quickstart.md §1`) e executar o fluxo completo (criar KPI → gerar metas → gerar requisitos → consultar por ID): `SHOW TABLES` não lista os catálogos, requisitos gravam `tipo_requisito`/`categoria` como domínio e `requisitos_gerados` mantém os campos de negócio (SC-001/SC-002/SC-004)

### Testes da User Story 1 (vermelho primeiro — Constituição III)

- [X] T006 [P] [US1] Escrever testes FRACASSANDO em `service/kpi_service_test.go`: `converterRequisitos` grava `TipoRequisito` = `models.TipoReqTecnico` para a lista técnica e `models.TipoReqNaoFuncional` para a não funcional (substituindo os inteiros 1/2), grava `Categoria` normalizada (`"SEGURANCA"` → `"Seguranca"`, desconhecida → `"Confiabilidade"`, técnica com `Categoria` nil) e **não** emite nenhuma consulta a `categoria_nao_funcional` (sqlmock falharia com consulta inesperada); `GetRequisitosByKPI` separa técnicos × não funcionais pelo `switch` em `linha.TipoRequisito` textual com o mesmo shape de negócio de hoje (FR-003/FR-004/FR-005, cenários 2–4 da US1; research R2/R3/R7)
- [X] T007 [P] [US1] Escrever testes FRACASSANDO em `database/db_test.go`: `ListarRequisitosPorKPI` emite `SELECT r.tipo_requisito, ..., r.categoria FROM requisito_kpi r WHERE r.kpi_id = ?` **sem** `LEFT JOIN` de catálogo; `SaveRequisito` insere as colunas `tipo_requisito`/`categoria` e **não** emite `tipo_requisito_id`/`categoria_nao_funcional_id`; remover/adaptar os testes `TestGetCategoriaNaoFuncionalID_*` (função aposentada — FR-003/FR-011; research R7)
- [X] T008 [P] [US1] Escrever teste FRACASSANDO (atualizar mock) em `service/agent_test.go`: o ciclo da etapa REQUISITO **não** espera `SELECT id FROM categoria_nao_funcional` (remover a `ExpectQuery` de catálogo atual da linha ~228) e conclui com os requisitos persistidos como domínio (FR-003, cenário 2)

### Implementação da User Story 1

- [X] T009 [US1] Atualizar `scripts/schema.sql`: remover os `CREATE TABLE`/`INSERT IGNORE` de `tipo_requisito` e `categoria_nao_funcional` e as FKs `fk_requisito_tipo`/`fk_requisito_categoria`; recriar `requisito_kpi` com `tipo_requisito VARCHAR(15) NOT NULL` (valores `TECNICO`|`NAO_FUNCIONAL`) e `categoria VARCHAR(50) NULL` (grafia do catálogo antigo; `NULL` em técnicos) — **mantendo** `status`/`criado_por` até a US3; atualizar o cabeçalho de comentários (FR-001/FR-002/FR-003/FR-011/FR-012; research R1)
- [X] T010 [US1] Atualizar `models/models.go`: na struct `RequisitoKPI` substituir `TipoRequisitoID uint` → `TipoRequisito string \`db:"tipo_requisito"\`` e `CategoriaNaoFuncionalID *uint` → `Categoria *string \`db:"categoria"\`` — mantendo `Status`/`CriadoPor` até a US3 (data-model.md §4)
- [X] T011 [US1] Reescrever `converterRequisitos` e `inserirRequisitoTx` em `service/kpi_service.go`: sem `SELECT id FROM categoria_nao_funcional` (lookup removido), constantes `models.TipoReqTecnico`/`models.TipoReqNaoFuncional` no lugar de 1/2, `normalizarCategoria` nos requisitos não funcionais e INSERT com as colunas novas `tipo_requisito`/`categoria` (depende de T004, T005, T009, T010)
- [X] T012 [US1] Atualizar `GetRequisitosByKPI` em `service/kpi_service.go`: `switch linha.TipoRequisito { case models.TipoReqTecnico: ... case models.TipoReqNaoFuncional: ... }` substituindo os `case 1`/`case 2` (FR-004; research R2/R7)
- [X] T013 [US1] Atualizar `database/db.go`: remover `GetCategoriaNaoFuncionalID`; ajustar `RequisitoComCategoria` (`TipoRequisito string`, `Categoria *string`); `ListarRequisitosPorKPI` sem `LEFT JOIN` (seleciona `r.tipo_requisito` e `r.categoria`); `SaveRequisito` com as colunas novas — mantendo `status`/`criado_por` no INSERT até a US3; SQL apenas parametrizado (FR-010 não se aplica aqui — Constituição II; research R7)
- [X] T014 [P] [US1] Atualizar o comentário de `scripts/reset.sql` (linha ~23): os catálogos `tipo_requisito`/`categoria_nao_funcional` **não** existem mais (serão dropados no recriar); `indicador` permanece preservado — manter idempotente e em PT-BR (research R11)
- [X] T015 [P] [US1] Atualizar `scripts/Modelfile`: trocar a lista de categorias pedidas ao modelo (linhas ~40 e ~64) pela grafia do catálogo antigo — os 7 valores `Seguranca|Desempenho|Confiabilidade|Usabilidade|Portabilidade|Manutenibilidade|Compatibilidade` — para reduzir divergência; a normalização (T004) continua obrigatória (research R9)
- [X] T016 [US1] Recuperar a compilação e as asserções dos testes existentes quebrados pelas mudanças de structs/SQL de T010–T013 em `database/db_test.go`, `service/kpi_service_test.go`, `service/agent_test.go` e `handlers/kpi_handler_test.go` (fixtures com `TipoRequisitoID`, `CategoriaNaoFuncionalID`, `"SEGURANCA"` em id, `ExpectQuery` de catálogo remanescentes), preservando as asserções ainda vigentes; `go build ./... && go vet ./...` verdes ao final (depende de T010–T013)
- [X] T017 [US1] Rodar a suíte da história verde: `go test -count=1 -race ./service/... ./database/... ./handlers/...` cobrindo `service/kpi_service_test.go`, `service/agent_test.go`, `database/db_test.go` e `handlers/kpi_handler_test.go` — testes RED T006–T008 passando (depende de T009–T016)

**Ponto de verificação**: User Story 1 funcional de forma independente — schema sem catálogos, requisitos com domínios textuais, fluxo completo de KPI preservado

---

## Fase 4: User Story 2 - Simplificar metas: sem campo ANO e com domínio de tipo_meta_realizado (Prioridade: P1)

**Objetivo**: `meta` sem a coluna `ano` (identidade única só com `kpi_id`+`periodo_referencia`), payload de meta sem `ano`, `tipo_meta_realizado` restrito aos três valores do domínio com normalização, e FR-008a mantida (realinhamento do ano em `periodo_referencia` ao ano de criação do KPI)

**Teste independente**: Criar/regenerar metas e verificar que nenhuma linha nem resposta de API carrega `ano` como campo próprio, que a identidade da meta continua sem duplicatas por período e que `tipo_meta_realizado` só aceita os três valores do domínio (quickstart.md §1/§3–4; SC-003/SC-005)

### Testes da User Story 2 (vermelho primeiro — Constituição III)

- [X] T018 [P] [US2] Escrever testes FRACASSANDO em `service/dedup_test.go`: `DedupMetas` passa a usar identidade **apenas** por `periodo_referencia` — duas metas do mesmo KPI com o mesmo período mas `Ano` diferente viram duplicata; remover o campo `Ano` dos fixtures (incluindo `TestDedupMetas_DuplicatasPorAnoPeriodoRemovidas` → rebater para período); período `NULL` continua dedupado só pela aplicação como vazio (FR-006/FR-007; research R5)
- [X] T019 [P] [US2] Escrever testes FRACASSANDO em `service/kpi_service_test.go`: `persistirMetas` **não** emite `DELETE FROM meta WHERE kpi_id = ? AND ano != ?`; `normalizarTipoMeta` é aplicado antes do INSERT (valor fora do domínio chega normalizado — ex.: `"META"` → `"META_NUMERICA"`); `realinharPeriodoMeta` realinha só o prefixo de `periodo_referencia` ao ano de criação do KPI (fuso SP) **sem** gravar `ano` (FR-006/FR-008a/FR-009/FR-013; research R4/R6)
- [X] T020 [P] [US2] Escrever testes FRACASSANDO em `database/db_test.go`: SELECT de metas em `GetKPIByID`, `ListarMetasPorKPITx` e INSERTs (`SaveMeta`, `InserirMetaTx`) **não** emitem a coluna `ano` (FR-006; research R7/data-model §6)
- [X] T021 [P] [US2] Escrever teste FRACASSANDO em `handlers/kpi_handler_test.go`: `convertToMetaResponses`/payload de `GET /kpis/{id}` **não** inclui a chave `ano` em nenhum item de `metas` (FR-008; contracts/kpi-api.md §2)

### Implementação da User Story 2

- [X] T022 [US2] Atualizar `scripts/schema.sql`: remover a coluna `ano` de `meta` e substituir o índice único por `uq_meta_kpi_periodo (kpi_id, periodo_referencia)` (FR-006/FR-007; research R1)
- [X] T023 [US2] Atualizar `models/models.go`: remover `Ano` de `Meta` (tags `json:"ano"`/`db:"ano"`) e de `MetaResponse` (`json:"ano"`) — mantendo `MetasRequest.AnoCriacao` (instrução do prompt, FR-008a) e os helpers `AnoEmSP`/`RealinharAnoPeriodo` (data-model.md §4)
- [X] T024 [US2] Atualizar `service/dedup.go`: `chaveMeta` reduzida a `periodo string` (vazio para `NULL`), removendo o campo `ano` e os comentários de identidade antiga (FR-007; research R5)
- [X] T025 [US2] Reescrever o fluxo de metas em `service/kpi_service.go`: substituir `ancorarMetaAnoCriacao` por `realinharPeriodoMeta(m *models.Meta, ano uint)` (chama só `models.RealinharAnoPeriodo` em `PeriodoReferencia` — FR-008a); remover o `DELETE FROM meta WHERE kpi_id = ? AND ano != ?` do merge `reset=false`; aplicar `normalizarTipoMeta` antes de cada INSERT; ajustar as assinaturas de `gerarMetas`/`concluirEtapaMetas`/`persistirMetas` (depende de T004, T022, T023)
- [X] T026 [US2] Atualizar a constante `instrucaoMetas` em `service/kpi_service.go`: remover `ano (number)` do shape JSON pedido, restringir `tipo_meta_realizado` aos três valores do domínio na instrução e manter a orientação de manter `periodo_referencia` no ano de `ano_criacao` (FR-008a/FR-013; research R4/R6/R9)
- [X] T027 [US2] Atualizar `database/db.go`: remover `ano` do SELECT/scan de `GetKPIByID`, do SELECT de `ListarMetasPorKPITx` e dos INSERTs `SaveMeta`/`InserirMetaTx` (FR-006; research R7)
- [X] T028 [US2] Atualizar `handlers/kpi_handler.go`: remover `Ano: m.Ano` de `convertToMetaResponses` (FR-008)
- [X] T029 [US2] Recuperar os testes existentes quebrados pelas mudanças de T022–T028 em `service/kpi_service_test.go`, `service/agent_test.go`, `handlers/kpi_handler_test.go`, `database/db_test.go` e `models/models_test.go`: fixtures `metasJSON`/`Meta{Ano: ...}` sem `ano`, `ExpectQuery`/`ExpectExec` de metas sem a coluna, `TestEtapa_SemReset_DescartaMetasForaDoAnoDeCriacao` → remover ou rebater para asserir a **ausência** do DELETE por ano, `TestGerarMetas_ForaAnoDaCriacaoDoKPI` → rebater para o realinhamento de `periodo_referencia` sem `ano`; **preservar** `models.TestAnoEmSP_UsaFusoDeSaoPaulo`, `models.TestRealinharAnoPeriodo_TrocaPrefixoAno` e `TestPromptMetas_RepassaAnoDeCriacao` (FR-008a mantém `ano_criacao` no payload) (depende de T022–T028)
- [X] T030 [US2] Rodar a suíte da história verde: `go test -count=1 -race ./service/... ./database/... ./handlers/... ./models/...` cobrindo `service/kpi_service_test.go`, `service/dedup_test.go`, `database/db_test.go`, `handlers/kpi_handler_test.go` e `models/models_test.go` — testes RED T018–T021 passando (depende de T022–T029)

**Ponto de verificação**: User Stories 1 E 2 funcionando de forma independente — sem catálogos e sem `ano` em meta, com domínios normalizados

---

## Fase 5: User Story 3 - Remover colunas ociosas de REQUISITO_KPI (Prioridade: P2)

**Objetivo**: Remover `status` e `criado_por` de `requisito_kpi` (valores constantes na prática, não expostos na API) — sem mudança de contrato visível

**Teste independente**: Verificar que novos requisitos são gravados sem essas colunas, que o schema não as declara e que consultas/respostas de requisitos permanecem íntegras (cenários 1–2 da US3; SC-004)

> **Dependência**: executa após a US1 (mesma tabela `requisito_kpi` e mesma struct `RequisitoKPI`)

### Testes da User Story 3 (vermelho primeiro — Constituição III)

- [X] T031 [P] [US3] Escrever teste FRACASSANDO em `database/db_test.go`: `SaveRequisito` **não** emite `status` nem `criado_por` no INSERT (FR-010)
- [X] T032 [P] [US3] Escrever teste FRACASSANDO em `service/kpi_service_test.go`: `converterRequisitos` não preenche `Status`/`CriadoPor` e `inserirRequisitoTx` não os envia ao banco (FR-010)

### Implementação da User Story 3

- [X] T033 [US3] Atualizar `scripts/schema.sql`: remover as colunas `status` e `criado_por` de `requisito_kpi` (FR-010; research R1)
- [X] T034 [US3] Atualizar `models/models.go`: remover `Status` e `CriadoPor` da struct `RequisitoKPI` (data-model.md §4)
- [X] T035 [US3] Remover os campos dos INSERTs em `service/kpi_service.go` (`converterRequisitos`, `inserirRequisitoTx`) e em `database/db.go` (`SaveRequisito`) (FR-010; depende de T033, T034)
- [X] T036 [US3] Recuperar fixtures/testes existentes que referenciam `Status`/`CriadoPor` de requisito (`database/db_test.go`, `service/kpi_service_test.go`) preservando as asserções de shape de negócio (FR-004) e rodar a suíte da história verde: `go test -count=1 -race ./service/... ./database/...` (depende de T031–T035)

**Ponto de verificação**: As três user stories funcionais de forma independente

---

## Fase 6: Polimento e preocupações transversais

**Propósito**: Documentação, contrato, E2E e gates finais transversais (Constituição I/III/IV)

- [X] T037 [P] Atualizar `docs/dados.md`: remover as seções/tabelas `tipo_requisito` e `categoria_nao_funcional`; `meta` sem `ano` com `uq_meta_kpi_periodo (kpi_id, periodo_referencia)` e FR-008a (realinhamento do período, sem DELETE por ano); `requisito_kpi` com `tipo_requisito`/`categoria` como domínios e sem `status`/`criado_por`; documentar as regras de normalização (default `Confiabilidade` e `META_NUMERICA`)
- [X] T038 [P] Atualizar `docs/endpoints.md`: exemplos de meta **sem** `ano` (linhas ~151–153 e nota ~190–191), `tipo_meta_realizado` no domínio (`META_PERCENTUAL` em vez de `MAIOR_MELHOR`), `categoria` na grafia do catálogo (`Seguranca` em vez de `SEGURANCA` — linha ~162), FR-022 → FR-008a e descarte de metas fora do ano (linha ~242)
- [X] T039 [P] Atualizar `docs/arquitetura.md`: pipeline de metas sem `ano` forçado (linhas ~91–94 → realinhamento só do `periodo_referencia`) e requisitos sem lookup de catálogo
- [X] T040 [P] Atualizar `docs/testes.md`: enumerar **todos** os testes novos (normalização em `service/normalizacao_test.go`, dedup por período, realinhamento sem `ano`, persistência/listagem sem colunas removidas, resposta de meta sem `ano`, INSERT de requisito sem `status`/`criado_por`) nas regras correspondentes (RN-17/RN-18/RN-23) e atualizar a tabela de arquivos da §7 — cada teste criado nas tasks anteriores deve aparecer na enumeração (Constituição IV)
- [X] T041 [P] Atualizar `README.md`: síntese do schema sem catálogos e sem `ano` em meta (linhas ~56 e ~103–106), domínios textuais e normalização
- [X] T042 [P] Atualizar `scripts/postman_collection.json`: asserts do `GET /kpis/{id}` — itens de `metas` **sem** propriedade `ano`, `tipo_meta_realizado` ∈ {`META_PERCENTUAL`,`META_NUMERICA`,`META_LOGICA`}, `categoria` na grafia do catálogo; atualizar descrições que mencionem colunas removidas (Constituição I; contracts/kpi-api.md §5)
- [X] T043 Executar E2E do `quickstart.md` §1–§6 com Ollama disponível: recriar schema e **executar `scripts/schema.sql` duas vezes seguidas no mesmo banco sem erro** (idempotência/reexecução — FR-012; `SHOW TABLES`/`SHOW COLUMNS`/`SHOW INDEX` conforme §1), pipeline até `PROCESSADO` sem `ano` nas metas e com domínios válidos (§3), coerência de período (§4), contrato de ack inalterado (§5) e coleção Postman (§6) — registrar resultados (SC-001→SC-005)
- [X] T044 Gate final: `gofmt -l .` limpo; `go vet ./... && go build ./...`; `go test -count=1 -race ./...`; cobertura agregada ≥ 80% (comandos de `docs/testes.md`/quickstart §2); `python3 -c "import json; json.load(open('scripts/postman_collection.json'))"`; nenhum resíduo de `tipo_requisito_id`/`categoria_nao_funcional`/`GetCategoriaNaoFuncionalID`/`criado_por` de requisito/`DELETE.*ano !=`/chave `ano` em payload de meta em código e docs (grep de varredura); datas de docs em `dd/mm/aaaa`; `scripts/schema.sql` casa com a última mudança de persistência (depende de T037–T043)

**Ponto de verificação**: Feature completa com gates da Constituição verdes

---

## Dependências e Ordem de Execução

### Dependências entre Fases

- **Preparação (Fase 1)**: sem dependências — começa imediatamente
- **Fundação (Fase 2)**: depende da Preparação — **BLOQUEIA todas as user stories**
- **User Stories (Fase 3+)**: todas dependem da Fundação
  - Execução recomendada em ordem de prioridade: US1 → US2 → US3
  - US1 e US2 tocam arquivos em comum (`service/kpi_service.go`, `scripts/schema.sql`, `models/models.go`) — execução sequencial recomendada; US3 depende da US1 (mesma tabela/struct)
- **Polish (fase final)**: depende das stories desejadas estarem completas (T040 depende dos testes de todas as stories; T043/T044 do código completo)

### Dependências entre User Stories

- **US1 (P1)**: inicia após a Fundação — sem dependências das outras stories; entrega o MVP
- **US2 (P1)**: inicia após a Fundação — usa `service/kpi_service.go`/`scripts/schema.sql`/`models/models.go` da US1; implementar depois de US1 para evitar conflito nos mesmos arquivos
- **US3 (P2)**: inicia após a US1 — remove colunas que a US1 mantém; mesma tabela `requisito_kpi` e struct `RequisitoKPI`

### Dentro de Cada User Story

- Testes RED escritos e FRACASSANDO antes da implementação (Constituição III)
- DDL (`scripts/schema.sql`) → structs (`models/`) → regras de serviço → banco (`database/`) → handlers → recuperação de testes → suíte verde
- Suíte da história verde antes de avançar (tasks de rodada final de cada fase)

### Oportunidades de Paralelismo

- T001/T002 (Preparação) entre si
- T003/T005 (Fundação — arquivos diferentes: `service/normalizacao_test.go` e `models/models.go`) entre si; T004 depende de T003
- T006/T007/T008 (RED da US1) — todos em arquivos diferentes, juntos
- T014/T015 (`scripts/reset.sql` e `scripts/Modelfile`) entre si após T009
- T018/T019/T020/T021 (RED da US2) — todos em arquivos diferentes, juntos
- T031/T032 (RED da US3) — juntos
- T037–T042 (docs/README/Postman) — todos juntos (arquivos diferentes)
- Tasks `[US*]` com `- [ ]` no mesmo arquivo (`service/kpi_service_test.go`, `database/db_test.go`, `service/kpi_service.go`, `scripts/schema.sql`) **não** são paralelizáveis entre si (conflito de arquivo) — respeitar a ordem

---

## Exemplo paralelo: User Story 1

```bash
# Lançar juntos todos os testes RED da US1 (arquivos diferentes):
Task: "T006 service/kpi_service_test.go — converterRequisitos com domínios sem lookup"
Task: "T007 database/db_test.go — SELECT/INSERT sem JOIN e sem ids de catálogo"
Task: "T008 service/agent_test.go — etapa REQUISITO sem consulta de catálogo"

# Depois, follow-ups seriais nos mesmos arquivos:
Task: "T009 → T010 → T011 → T012 → T013 → T014/T015 (paralelos) → T016 → T017"
```

---

## Estratégia de Implementação

### MVP primeiro (apenas User Story 1)

1. Completar Fase 1: Preparação
2. Completar Fase 2: Fundação (**CRÍTICO** — bloqueia tudo)
3. Completar Fase 3: User Story 1
4. **PARAR E VALIDAR**: testar a US1 independentemente (quickstart §1 + fluxo completo: schema sem catálogos, requisitos com domínios)
5. Demo/deploy se pronto

### Entrega Incremental

1. Preparação + Fundação → base pronta
2. US1 → teste independente → demo (MVP: catálogos removidos, domínios em `requisito_kpi`)
3. US2 → teste independente → demo (meta sem `ano`, domínio de `tipo_meta_realizado`)
4. US3 → teste independente → demo (`status`/`criado_por` removidos)
5. Polimento → gates da Constituição verdes → commit/PR

### Estratégia de equipe paralela

Com múltiplos desenvolvedores:

1. Time completo: Preparação + Fundação
2. Após a Fundação:
   - Dev A: US1 (MVP) — dono de `scripts/schema.sql` (parte de requisitos), `service/kpi_service.go`, `database/db.go`
   - Dev B: RED tests adiantados de US2 em arquivos ainda não tocados (`service/dedup_test.go`, `handlers/kpi_handler_test.go`)
   - Dev C: aguarda Dev A liberar `service/kpi_service.go` para a US2
3. US3 só após a US1 (mesmos arquivos)
4. Stories concluem e integram independentemente

---

## Observações

- `[P]` = arquivos diferentes, sem dependências; tasks no mesmo arquivo **não** são paralelizáveis
- `[Story]` rastreia a task à user story (US1/US2/US3); Preparação/Fundação/Polish sem rótulo
- Toda mensagem nova de API em PT-BR; datas `dd/mm/aaaa` com fuso `America/Sao_Paulo` (Constituição VI)
- SQL sempre parametrizado; `scripts/schema.sql` e `scripts/postman_collection.json` atualizados **na mesma mudança** que o código (Constituição I/II/IV)
- Valores de domínio conforme clarificações da spec: normalizar e persistir (nunca falhar a etapa); categoria na grafia do catálogo antigo; coluna `categoria` (não `categoria_nao_funcional`)
- Cobertura ≥ 80% medida antes de considerar a mudança completa (Constituição III)
- Testar que os testes RED falham antes de implementar; commit por task ou grupo lógico
- Parar em qualquer checkpoint para validar a story independentemente
- Evitar: tasks vagas, conflitos no mesmo arquivo, dependências cross-story que quebrem a independência
