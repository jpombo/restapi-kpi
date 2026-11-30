# Tarefas: Geração de Metas e Requisitos via Ollama a partir do Objetivo

**Entrada**: Documentos de design de `/specs/004-kpi-metas-ollama/`

**Pré-requisitos**: plan.md (obrigatório), spec.md (obrigatório para user stories), research.md, data-model.md, contracts/kpi-api.md, quickstart.md

**Testes**: Incluídos — exigidos pela Constituição III (red-green) e referenciados pelo `quickstart.md` §2.

**Organização**: Tarefas agrupadas por user story para implementação e teste independentes.

## Formato: `[ID] [P?] [Story] Descrição`

- **[P]**: Paralelizável (arquivos diferentes, sem dependências entre si)
- **[Story]**: User story dona da tarefa (US1, US2, US3)
- Caminhos exatos em cada descrição

## Convenções de Caminho

- Single project (Go 1.21, module `kpi-requirement-generator`) — estrutura real em `models/`, `handlers/`, `service/`, `database/`, `ollama/`, `routes/`, `scripts/`, `docs/` na raiz do repositório
- Artefatos da spec em `specs/004-kpi-metas-ollama/`

---

## Fase 1: Preparação (infraestrutura compartilhada)

**Propósito**: Baseline verde antes de qualquer mudança

- [X] T001 Verificar baseline verde na branch atual: rodar `gofmt -l .`, `go build ./... && go vet ./...` e `go test -count=1 -race ./...`, registrando a cobertura atual pelos comandos de `docs/testes.md` (último registro: 89,3%; gate ≥ 80% da Constituição III)
- [X] T002 [P] Confirmar que o DDL baseline carrega em um MySQL fresco: `mysql -u restkpi -p < scripts/schema.sql` contra banco `restmetas` recém-criado e `mysql -u restkpi -p < scripts/reset.sql` (quickstart.md §1) antes das mudanças de schema

**Ponto de verificação**: Baseline de build/teste/DDL confirmado — mudanças de schema podem começar

---

## Fase 2: Fundação (pré-requisitos bloqueantes)

**Propósito**: Schema, structs de domínio, regras puras e banco de que TODAS as histórias dependem

**⚠️ CRÍTICO**: Nenhum trabalho de user story pode começar até esta fase terminar

- [X] T003 [P] Atualizar `scripts/schema.sql`: (a) `CREATE TABLE kpi` — acrescentar `objetivo TEXT NOT NULL`, remover `tipo_meta`, `periodicidade`, `formula_calculo`, `unidade_medida_kpi` e alargar `status VARCHAR(15)` → `VARCHAR(20)`; (b) nova tabela `trabalho_geracao` conforme research.md R3 (colunas `kpi_id` FK CASCADE, `tipo`, `origem`, `reset`, snapshots `objetivo`/`tipo_meta`/`periodicidade`, `tecnico`, `naotecnico`, `status` DEFAULT 'PENDENTE', `tentativas_falha`, `ultimo_erro`, `data_ultima_tentativa`, `data_criacao`, índice `idx_trabalho_elegivel`); (c) índices únicos `uq_meta_kpi_periodo (kpi_id, ano, periodo_referencia)` em `meta` e `uq_requisito_kpi_codigo (kpi_id, codigo)` em `requisito_kpi` — tudo idempotente e comentado em PT-BR (Constituição II/IV; data-model.md §1)
- [X] T004 [P] Atualizar `models/models.go`: na struct `KPI` remover `TipoMeta`, `Periodicidade`, `FormulaCalculo`, `UnidadeMedidaKPI` e adicionar `Objetivo string \`db:"objetivo"\``; substituir as constantes de status por `StatusCriado = "CRIADO"`, `StatusGerandoMetas = "Gerando Metas"`, `StatusFalhaMetas = "Falha Metas"`, `StatusGerandoRequisitos = "Gerando Requisitos"`, `StatusFalhaRequisitos = "Falha Requisitos"`, `StatusProcessado = "PROCESSADO"` **removendo `StatusFalha`**; criar a struct `TrabalhoGeracao` espelho da tabela T003 (data-model.md §2–3; research R2)
- [X] T005 Atualizar os DTOs em `models/models.go`: `CreateKPIRequest` remover `Metas []MetaRequest`, `FormulaCalculo`, `UnidadeMedidaKPI` e adicionar `Objetivo string \`json:"objetivo"\`` (mantendo `TipoMeta`/`Periodicidade` como entrada; **validação obrigatória manual no handler** — T015/T022, sem lib de validação); criar `CreateKPIResponse` com exatamente `created_at` (MarshalJSON PT-BR `dd/mm/yyyy HH:mm` reusando o helper existente), `id`, `nome`, `descricao`, `status` (SC-007); criar `GerarEstruturaRequest` (`id`, `tipo`, `resetMetas`, `resetRequisitos`, `objetivo *string`, `tecnico *uint`, `naotecnico *uint`); criar `GerarEstruturaResponse` (`success`, `message`, `trabalho_id`, `kpi_id`, `tipo`, `status` — Constituição I; contracts/kpi-api.md §4, assertado em T028); `KPIResponse` remover `TipoMeta`/`Periodicidade` (data-model.md §3; contracts/kpi-api.md §3–4)
- [X] T006 [P] Escrever testes FRACASSANDO para as regras puras de elegibilidade da fila em `service/retry_test.go`: trabalho `PENDENTE` é sempre elegível; trabalho `FALHA` só é elegível quando `now >= dataUltimaTentativa + Cooldown(tentativas)` (reuso da política 15 min/24 h); trabalho `REQUISITO` **não** é elegível enquanto existir trabalho `META` do mesmo KPI em `PENDENTE`, `EM_PROCESSAMENTO` ou `FALHA` (FR-009/FR-017; research R4; com `now` injetado)
- [X] T007 Implementar as regras puras em `service/retry.go`: funções sem I/O sobre `TrabalhoGeracao` que avaliam elegibilidade por etapa e sequência metas→requisitos, reusando `Cooldown` existente (depende de T006)
- [X] T008 [P] Escrever testes FRACASSANDO para o helper de anti-duplicidade em `service/dedup_test.go`: metas duplicadas por `(ano, periodo_referencia)` removidas (inclusive `periodo_referencia` nulo); requisitos duplicados por `codigo` removidos; merge com registros existentes preserva os antigos e só agrega os distintos (reset=false) (FR-021, research R6; data-model.md §5.5)
- [X] T009 Implementar `service/dedup.go`: helpers puros `DedupMetas` e `DedupRequisitos` aplicando a identidade lógica e o merge com existentes, logando em PT-BR o total descartado (depende de T008)
- [X] T010 [P] Escrever testes sqlmock FRACASSANDO em `database/db_test.go`: `CreateKPI` insere as colunas novas (`objetivo`, `status` DEFAULT 'CRIADO') e **não** emite colunas removidas; enqueue em `trabalho_geracao` emite INSERT parametrizado com todos os campos; `ListarTrabalhosPendentes` seleciona com filtros de elegibilidade por etapa; transação por etapa emite `DELETE` (quando reset) + INSERTs + `UPDATE trabalho_geracao` + `UPDATE kpi SET status` em um único `Begin/Commit`; INSERT de metas/requisitos com anti-duplicidade (checagem/IGNORE) nunca duplica linha (Constituição II; research R3/R6)
- [X] T011 Implementar os helpers de banco em `database/db.go`: CRUD e varredura de `trabalho_geracao`, `CreateKPI`/`GetKPIByID`/`GetKPIWithIndicador`/`GetAllKPIs` ajustados às colunas novas/removidas (remover `tipo_meta`/`periodicidade`/`formula_calculo`/`unidade_medida_kpi` dos SELECTs/scan), transação por etapa com reset e persistência com dedup — SQL apenas parametrizado (depende de T003, T010)
- [X] T012 [P] Atualizar `scripts/reset.sql` para o novo schema: apagar na ordem de FK `trabalho_geracao` → `requisito_kpi` → `meta` → `kpi`, idempotente e comentado em PT-BR; rodar duas vezes contra banco com dados sem erro
- [X] T013 Recuperar a compilação dos testes existentes quebrados pelas mudanças de structs de T004/T005 (fixtures com `tipo_meta`/`periodicidade`/`formula_calculo`/`unidade_medida_kpi` removidos, `StatusFalha` substituído) preservando as asserções ainda vigentes; `go build ./... && go vet ./...` verdes ao final — as asserções de `kpi_analisado`/`objetivo` ficam para as fases US3 (depende de T004, T005)

**Ponto de verificação**: Fundação pronta — a implementação das user stories pode começar

---

## Fase 3: User Story 1 - Criar KPI com objetivo e processamento automático em sequência (Prioridade: P1) 🎯 MVP

**Objetivo**: `POST /api/v1/kpis` aceita `objetivo` (sem `metas[]`), grava o KPI e retorna resposta de exatamente 5 campos; enfileira trabalhos META+REQUISITO; o agente processa metas → requisitos em sequência com status por etapa (`Gerando Metas` → `Gerando Requisitos` → `PROCESSADO`), falha em metas interrompe, retry por etapa e zero duplicatas

**Teste independente**: POST com Ollama parado → 200 em < 2 s com exatamente `created_at, id, nome, descricao, status="CRIADO"`; com Ollama ok → status percorre `Gerando Metas` → `Gerando Requisitos` → `PROCESSADO` com metas coerentes ao objetivo e requisitos após (quickstart.md §3–4)

### Testes da User Story 1 (vermelho primeiro — Constituição III)

- [X] T014 [P] [US1] Escrever testes FRACASSANDO em `service/kpi_service_test.go`: criação **nunca** invoca o gerador (fake que falharia se chamado), grava o KPI com `objetivo` e **grava exatamente 2 trabalhos na MESMA transação** (`tipo=META` com snapshot de `objetivo`/`tipo_meta`/`periodicidade`, `tipo=REQUISITO` sem quantidades, origem `AUTOMATICA`, reset `false`; Begin/Commit único com o INSERT do kpi — research R17) com notificação best-effort ao agente; a transação de criação não insere `meta` (FR-001/FR-004/FR-005/FR-007, SC-001)
- [X] T015 [P] [US1] Escrever testes FRACASSANDO em `handlers/kpi_handler_test.go`: request **sem** `metas` e sem `formula_calculo`/`unidade_medida_kpi`; sem `objetivo` → 400 com mensagem PT-BR; sucesso → corpo com **exatamente** as 5 chaves `created_at, id, nome, descricao, status` (nenhuma outra — SC-007); `indicador_id` inexistente → 404 com mensagem existente (contracts/kpi-api.md §3)
- [X] T016 [P] [US1] Escrever testes FRACASSANDO em `service/agent_test.go`: com fakes **independentes** para metas e requisitos — o ciclo processa o trabalho META primeiro; falha do fake de metas → status `Falha Metas`, trabalho REQUISITO **não executa** (interrompe); sucesso META seguido de sucesso REQUISITO → status `PROCESSADO` (FR-009/FR-010/FR-011, SC-002/SC-003); **falha do fake de requisitos após metas ok** → status `Falha Requisitos`, as metas persistem intactas e a retentativa seguinte executa **apenas** o trabalho REQUISITO (FR-010/FR-017, SC-004)
- [X] T017 [US1] Escrever testes FRACASSANDO (sqlmock) em `service/kpi_service_test.go`: iniciar etapa emite `UPDATE kpi SET status = 'Gerando Metas'`; falha emite `UPDATE trabalho_geracao SET status='FALHA', tentativas_falha=tentativas_falha+1, ultimo_erro=?, data_ultima_tentativa` **e** `UPDATE kpi SET status='Falha Metas', ultimo_erro=?, tentativas_falha=tentativas_falha+1` (espelhamento — data-model.md §5.7); sucesso da segunda etapa emite `UPDATE kpi SET status='PROCESSADO'` limpando contadores (FR-011/FR-012, SC-009)
- [X] T018 [P] [US1] Escrever teste FRACASSANDO em `ollama/client_test.go`: cancelar o `context.Context` passado a `GenerateGoals` aborta a HTTP request prontamente (erro, sem hang) e o método usa `OLLAMA_TIMEOUT` (Constituição V; research R7)

### Implementação da User Story 1

- [X] T019 [US1] Implementar `GenerateGoals(ctx context.Context, prompt string) (string, error)` em `ollama/client.go` sobre o builder compartilhado (`api/generate`, `Temperature: 0.3`, `Stream: false`, `http.NewRequestWithContext`); estender a interface `service.RequirementGenerator` e os fakes de `service/fakes_test.go` com gatilhos independentes por etapa (depende de T018)
- [X] T020 [US1] Implementar em `service/kpi_service.go` a montagem do prompt de metas (PT-BR: `objetivo` + `tipo_meta` + `periodicidade` + nome/descrição/indicador, pedindo JSON no shape de metas) e o `parseMetasResponse` extraindo o JSON `{...}` da resposta do Ollama (mesmo padrão de `parseRequirementsResponse`) (FR-006; research R7) (depende de T019)
- [X] T021 [US1] Reescrever a criação em `service/kpi_service.go`: transação grava o KPI **e os 2 trabalhos na mesma transação** (sem inserir `meta`; rollback atômico — research R17; notificação best-effort ao agente) e retorna `CreateKPIResponse` com os 5 campos; remover o caminho antigo de inserção de `metas[]` da criação (depende de T011, T014)
- [X] T022 [US1] Atualizar `handlers/kpi_handler.go` para a criação nova: validação de `objetivo` obrigatório (400 PT-BR), resposta reduzida de 5 campos, preservando 404/500 existentes (depende de T015, T021)
- [X] T023 [US1] Refazer `service/kpi_agent.go` para varrer `trabalho_geracao`: PENDENTE sempre + FALHA por cooldown (regras de T007), **bloquear REQUISITO enquanto META não estiver concluído**, claim por KPI mantido, sequência 1 trabalho por ciclo com as transições de T017; no `Run` inicial, re-enfileirar `EM_PROCESSAMENTO → PENDENTE` (retomada) antes do primeiro ticker (FR-012/FR-017; research R4/R14) (depende de T007, T011, T016, T017)
- [X] T024 [US1] Implementar a execução de etapa em `service/kpi_service.go`: META → chamar `GenerateGoals`, persistir metas com `DedupMetas` (reset `true` ⇒ `DELETE FROM meta WHERE kpi_id = ?` na mesma transação); REQUISITO → prompt com `tecnico`/`naotecnico` opcionais + `objetivo` do KPI, persistir com `DedupRequisitos` (reset `true` ⇒ `DELETE FROM requisito_kpi WHERE kpi_id = ?` na mesma transação) (FR-015/FR-021; research R6/R8) (depende de T009, T011, T020)
- [X] T025 [US1] Varredura FR-008 no código: remover resíduos de `formula_calculo`/`unidade_medida_kpi` em `service/`, `handlers/`, `models/KPIRequest` (payload ao Ollama) e `scripts/postman_collection.json`, **preservando** `indicador.unidade_medida` (entidade distinta) — `grep -rn "formula_calculo\|unidade_medida_kpi" --include="*.go"` sem resíduos fora de comentários históricos de docs (depende de T005)
- [X] T026 [US1] Atualizar artefatos de contrato da criação: `scripts/postman_collection.json` (request renomeado **Criar KPI**, sem `metas`, resposta de 5 campos com assert exato, cenário de 400 sem `objetivo`) e `docs/endpoints.md` §2 **renomeado para "Criar KPI"** (sem remissão a "com Metas"; payload/resposta/erros — Constituição I/IV; FR-002; contracts/kpi-api.md §3) (depende de T022)
- [X] T027 [US1] Rodar a suíte da história verde: `go test -count=1 -race ./handlers/... ./service/... ./ollama/... ./database/... ./models/...` — todos os testes RED T014–T018 passando (depende de T019–T026)

**Ponto de verificação**: User Story 1 funcional de forma independente — criação com objetivo + pipeline automático metas→requisitos com status por etapa

---

## Fase 4: User Story 2 - Gerar estrutura sob demanda com reset e parâmetros (Prioridade: P2)

**Objetivo**: `POST /api/v1/kpis/{id}/generate-structure` ("Gerar Estrutura") com `tipo`, `resetMetas`/`resetRequisitos` (independentes, default `false`), obrigatoriedade condicional, atualização/reuso de `objetivo`, ack assíncrono e reuso de claim/cooldown (409)

**Teste independente**: Chamar Gerar Estrutura com `tipo=requisito`, `resetRequisitos=true`, `tecnico=4`, `naotecnico=2` → ack com `trabalho_id` e substituição do conjunto; combinações inválidas → 400; reset `false` repetido → acréscimo sem duplicatas (quickstart.md §6–7)

### Testes da User Story 2 (vermelho primeiro — Constituição III)

- [X] T028 [P] [US2] Escrever testes FRACASSANDO em `handlers/kpi_handler_test.go` (contracts/kpi-api.md §4): `resetMetas=true` sem `objetivo` → 400 `"informe o objetivo: obrigatório quando resetMetas=true"`; `resetRequisitos=true` sem `tecnico`/`naotecnico` → 400 `"informe ao menos uma quantidade: tecnico ou naotecnico obrigatórios quando resetRequisitos=true"`; `tipo=meta` com `resetRequisitos`/`tecnico`/`naotecnico` → 400; `tipo=requisito` com `objetivo`/`resetMetas` → 400; `id` do corpo ausente → 400 `"campo 'id' é obrigatório"`; `id` do corpo ≠ rota → 400 `"id do corpo difere do id da rota"`; `id` não numérico → 400 `"ID inválido"`; KPI inexistente → 404; sucesso → 200 com exatamente `success, message, trabalho_id, kpi_id, tipo, status` (FR-013/FR-019, SC-011; research R15/R16)
- [X] T029 [P] [US2] Escrever testes sqlmock FRACASSANDO em `service/kpi_service_test.go`: `resetMetas=true` emite `DELETE FROM meta WHERE kpi_id = ?` e os INSERTs dentro do MESMO `Begin/Commit` (FR-015, SC-005); com reset `false` **não** emite DELETE — apenas INSERTs com filtro anti-duplicidade (SC-006/SC-010)
- [X] T030 [US2] Escrever testes FRACASSANDO em `service/kpi_service_test.go`: `objetivo` informado com `resetMetas=false` → `UPDATE kpi SET objetivo = ?` na MESMA transação do INSERT do trabalho (research R17) e snapshot do trabalho com o novo valor; `objetivo` ausente → snapshot copia `kpi.objetivo` gravado e **nenhum** UPDATE (FR-020, SC-012)
- [X] T031 [US2] Escrever testes FRACASSANDO em `service/kpi_service_test.go`: `tipo=requisito` rejeitado com mensagem PT-BR enquanto existir trabalho META `PENDENTE`/`EM_PROCESSAMENTO`/`FALHA` para o mesmo KPI (`"as metas do KPI ainda não foram geradas com sucesso"` → **400** — contracts/kpi-api.md §4 validação 5); claim ativo/cooldown → erros tipados já mapeados a 409 (FR-009; data-model.md §5.2)

### Implementação da User Story 2

- [X] T032 [US2] Renomear a rota em `routes/route.go`: `generate-requirements` → `generate-structure` (nome de exibição **Gerar Estrutura**), ajustar o método de handler e todos os call sites/testes afetados (research R1; contracts/kpi-api.md §1) (depende de T028)
- [X] T033 [US2] Implementar o handler `GerarEstrutura` em `handlers/kpi_handler.go`: validações de entrada 400 (condicionais + combinações fora do `tipo`, mensagens PT-BR), 400 para `id` não numérico, 404 para KPI inexistente (research R15), e mapeamento dos erros tipados de serviço para 409 (claim/cooldown) via `respondWithError` (depende de T028, T032)
- [X] T034 [US2] Implementar em `service/kpi_service.go` o registro manual de trabalho: defesa em profundidade das validações de T028, bloqueio de sequência de T031, atualização/reuso de `objetivo` de T030, enqueue com origem `MANUAL` e reset por etapa — tudo respeitando claim por KPI (FR-015/FR-019/FR-020) (depende de T029, T030, T031)
- [X] T035 [US2] Atualizar artefatos: `scripts/postman_collection.json` (rota nova, request com os 7 campos, todos os cenários 400 do §4 — itens 1–6 + `id` não numérico + corpo divergente, 404, 409s, ack) e `docs/endpoints.md` §5 (Gerar Estrutura — Constituição I/IV; contracts/kpi-api.md §4) (depende de T033)
- [X] T036 [US2] Rodar a suíte da história verde: `go test -count=1 -race ./handlers/... ./service/...` — testes RED T028–T031 passando (depende de T032–T035)

**Ponto de verificação**: User Stories 1 E 2 funcionando de forma independente — automático e sob demanda na mesma fila

---

## Fase 5: User Story 3 - Acompanhar a etapa e consultar o KPI (Prioridade: P3)

**Objetivo**: Consultas expõem `objetivo` e status detalhado da etapa; `requisitos_gerados` **sem** `kpi_analisado` (redundante com `kpi`)

**Teste independente**: GET por ID/lista devolve `kpi.objetivo`; `requisitos_gerados` nunca contém `kpi_analisado`; status reflete a etapa (quickstart.md §8)

### Testes da User Story 3 (vermelho primeiro — Constituição III)

- [X] T037 [P] [US3] Escrever testes FRACASSANDO em `handlers/kpi_handler_test.go`: GET por ID — `requisitos_gerados` **não possui** a chave `kpi_analisado` e `kpi` contém `objetivo`; com status `Gerando Metas`/`Falha Requisitos` a resposta expõe o valor da etapa (SC-008/SC-009)
- [X] T038 [US3] Escrever testes FRACASSANDO em `handlers/kpi_handler_test.go` e `service/kpi_service_test.go`: `GET /kpis` devolve `objetivo` em cada item; `GetRequisitosByKPI` retorna o conjunto sem nenhum resíduo de `KPIAnalisado` (FR-016/FR-018, cenário 4 da US3)

### Implementação da User Story 3

- [X] T039 [US3] Remover `KPIAnalisado` de `GeneratedRequirements` em `models/models.go` e a população em `handlers/kpi_handler.go` (linhas atuais ~107–110); ajustar os testes da 003 que referenciam o campo (depende de T037)
- [X] T040 [US3] Acrescentar `Objetivo` ao `KPIResponse` e propagar nos scans/queries de `database/db.go` (`GetKPIByID`, `GetKPIWithIndicador`, `GetAllKPIs` — incluir `objetivo` nos SELECTs/scan, já com as colunas do T011) e nos acessos de `service/kpi_service.go` (depende de T038, T011)
- [X] T041 [US3] Atualizar artefatos de consulta: `scripts/postman_collection.json` (asserts: `objetivo` presente, `has("kpi_analisado") == false`) e `docs/endpoints.md` §4 (Constituição I/IV; contracts/kpi-api.md §5) (depende de T039, T040)
- [X] T042 [US3] Rodar a suíte da história verde: `go test -count=1 -race ./handlers/... ./service/...` — testes RED T037–T038 passando (depende de T039–T041)

**Ponto de verificação**: As três user stories funcionais de forma independente

---

## Fase 6: Polimento e preocupações transversais

**Propósito**: Documentação, E2E e gates finais transversais (Constituição IV + Quality Gates)

- [X] T043 [P] Atualizar `docs/dados.md`: nova tabela `trabalho_geracao`, alterações/remoções de colunas de `kpi`, índices únicos anti-duplicidade, fluxo de transações por etapa e remoção dos resíduos de 304/colunas antigas; incluir glossário ("tabela de trabalhos"/"trabalhos" da spec = tabela `trabalho_geracao`)
- [X] T044 [P] Atualizar `docs/arquitetura.md`: pipeline metas→requisitos (sequência, falha interrompe, retomada), fila que alimenta o agente, status por etapa e novo nome do endpoint
- [X] T045 [P] Atualizar `docs/testes.md`: enumerar **todos** os testes novos na seção do endpoint correspondente (§2 criação, §5 Gerar Estrutura, §4 consultas) e acrescentar os arquivos novos (`service/dedup_test.go`, demais arquivos alterados) na tabela da §7 — lição dos T050/T051 da 003: cada teste criado nas tasks anteriores deve aparecer na enumeração (Constituição IV)
- [X] T046 [P] Atualizar `README.md`: síntese dos endpoints (Criar KPI com `objetivo`, Gerar Estrutura, consultas com `objetivo`), status por etapa e fluxo do agente
- [X] T047 Executar E2E do `quickstart.md` §3–§8 com Ollama disponível: criação (5 campos), pipeline até `PROCESSADO`, falha de metas (`Falha Metas`, 0 requisitos, retry), validações 400, resets/`objetivo`/dedup, GET sem `kpi_analisado` (SC-001→SC-012) — registrar resultados
- [X] T048 Gate final: `gofmt -l .` limpo; `go vet ./... && go build ./...`; `go test -count=1 -race ./...`; cobertura agregada ≥ 80% (comandos de `docs/testes.md`); `python3 -c "import json; json.load(open('scripts/postman_collection.json'))"`; nenhum resíduo de `formula_calculo`/`unidade_medida_kpi`/`kpi_analisado`/`StatusFalha` em código; datas de docs em `dd/mm/yyyy`; `scripts/schema.sql` casa com a última mudança de persistência (depende de T043–T047)

**Ponto de verificação**: Feature completa com gates da Constituição verdes

---

## Dependências e Ordem de Execução

### Dependências entre Fases

- **Preparação (Fase 1)**: sem dependências — começa imediatamente
- **Fundação (Fase 2)**: depende da Preparação — **BLOQUEIA todas as user stories**
- **User Stories (Fase 3+)**: todas dependem da Fundação
  - Execução recomendada em ordem de prioridade: US1 → US2 → US3
  - Com capacidade, US2 e US3 podem avançar em paralelo após US1 (US2/US3 não compartilham arquivos entre si além de `handlers/kpi_handler.go`/`service/kpi_service.go`, onde há dependência sequencial)
- **Polish (fase final)**: depende das stories desejadas estarem completas (T045 depende dos testes de todas as stories; T047/T048 do código completo)

### Dependências entre User Stories

- **US1 (P1)**: inicia após a Fundação — sem dependências das outras stories; entrega o MVP
- **US2 (P2)**: inicia após a Fundação — usa a fila/claim/transações da US1 (mesmos arquivos `service/kpi_service.go`, `routes/route.go`); implementar depois de US1 para evitar conflito nos mesmos arquivos
- **US3 (P3)**: inicia após a Fundação — consulta a base que a US1 popula; `handlers/kpi_handler.go`/`service/kpi_service.go` compartilhados com US1/US2 (ordem sequencial recomendada)

### Dentro de Cada User Story

- Testes RED escritos e FRACASSANDO antes da implementação (Constituição III)
- Structs/entidades → regras de serviço → handlers/rotas → integração → artefatos de contrato
- Suíte da história verde antes de avançar (tasks de rodada final de cada fase)

### Oportunidades de Paralelismo

- T001/T002 (Preparação) entre si
- T003–T005 (schema/models) entre si; T006/T008/T010 (RED de regras/banco) entre si; T012 entre si
- T014–T018 (RED da US1) — todos em arquivos diferentes, juntos
- T028–T031 (RED da US2) — todos juntos
- T037–T038 (RED da US3) — juntos
- T043–T046 (docs) — todos juntos (arquivos diferentes)
- Tasks `[US*]` com `- [ ]` no mesmo arquivo (`service/kpi_service_test.go`) **não** são paralelizáveis entre si (conflito de arquivo) — respeitar a ordem

---

## Exemplo paralelo: User Story 1

```bash
# Lançar juntos todos os testes RED da US1 (arquivos diferentes):
Task: "T014 service/kpi_service_test.go — criação enfileira 2 trabalhos"
Task: "T015 handlers/kpi_handler_test.go — resposta exatamente 5 campos"
Task: "T016 service/agent_test.go — sequência metas→requisitos"
Task: "T017 service/kpi_service_test.go — transições (mesmo arquivo do T014: executar depois)"
Task: "T018 ollama/client_test.go — ctx cancelado em GenerateGoals"

# Depois, follow-ups seriais nos mesmos arquivos:
Task: "T019 → T020 → T021 → T022 → T023 → T024 → T025 → T026 → T027"
```

---

## Estratégia de Implementação

### MVP primeiro (apenas User Story 1)

1. Completar Fase 1: Preparação
2. Completar Fase 2: Fundação (**CRÍTICO** — bloqueia tudo)
3. Completar Fase 3: User Story 1
4. **PARAR E VALIDAR**: testar a US1 independentemente (quickstart §3–§4: criação de 5 campos + pipeline até `PROCESSADO`)
5. Demo/deploy se pronto

### Entrega Incremental

1. Preparação + Fundação → base pronta
2. US1 → teste independente → demo (MVP: criação com objetivo + automação)
3. US2 → teste independente → demo (Gerar Estrutura com resets)
4. US3 → teste independente → demo (consultas limpas)
5. Polimento → gates da Constituição verdes → PR

### Estratégia de equipe paralela

Com múltiplos desenvolvedores:

1. Time completo: Preparação + Fundação
2. Após a Fundação (e US1, dado o compartilhamento de arquivos):
   - Dev A: US1 (MVP)
   - Dev B: T043–T046 (docs já consolidáveis? — apenas após as stories; melhor: Dev B prepara os RED tests adiantados)
   - Dev C: US2 (após A liberar `service/kpi_service.go`)
3. Stories concluem e integram independentemente

---

## Observações

- `[P]` = arquivos diferentes, sem dependências; tasks no mesmo arquivo de teste **não** são paralelizáveis
- `[Story]` rastreia a task à user story (US1/US2/US3); Preparação/Fundação/Polish sem rótulo
- Toda mensagem nova de API em PT-BR; datas `dd/mm/yyyy HH:mm` com fuso `America/Sao_Paulo` (Constituição VI)
- SQL sempre parametrizado; `scripts/schema.sql` e `scripts/postman_collection.json` atualizados **na mesma mudança** que o código (Constituição I/II/IV)
- Cobertura ≥ 80% medida antes de considerar a mudança completa (Constituição III)
- Testar que os testes RED falham antes de implementar; commit por task ou grupo lógico
- Parar em qualquer checkpoint para validar a story independentemente
- Evitar: tasks vagas, conflitos no mesmo arquivo, dependências cross-story que quebrem a independência

---

## Fase 7: Convergência

**Objetivo**: Lacunas fora do escopo de T001–T048 descobertas pela avaliação `/speckit.converge`: cobertura da falha no reset (SC-005), aposentadoria do caminho síncrono antigo (FR-013) e resíduos órfãos do fluxo de criação antigo (Constituição III/IV).

**Teste independente**: Suíte verde após remoções (`go test -count=1 -race ./...`), `grep` sem chamadores para os símbolos aposentados, e o teste de rollback de T049 RED antes / GREEN depois.

- [X] T049 [P] [Convergência] Escrever teste FRACASSANDO em `service/kpi_service_test.go` (após T024/T029 — mesmo arquivo, execução serial): regeneração com `reset=true` cujo INSERT falha → `Rollback` emitido **sem** `Commit`, preservando os registros antigos daquele conjunto (SC-005 "Falha na regeneração preserva os registros antigos", spec.md:88/144; Constituição III)
- [X] T050 [Convergência] Após T032/T033, aposentar o caminho síncrono antigo de geração: remover `GenerateRequirementsForExistingKPI` (service/kpi_service.go), `FinalizarGeracaoComSucesso` (database/db.go) com seus testes em database/db_test.go, `saveGeneratedRequirements`, o handler `GenerateRequirementsForKPI` e a entrada em `KPIProvider` (handlers/kpi_handler.go) — `grep -rn "GenerateRequirementsForExistingKPI\|FinalizarGeracaoComSucesso\|saveGeneratedRequirements\|GenerateRequirementsForKPI" --include="*.go"` sem chamadores (FR-013 repurposa o endpoint; T025 varre apenas `formula_calculo`/`unidade_medida_kpi`); se algum uso sobreviver, documentar a justificativa em vez de remover (depende de T032, T033)
- [X] T051 [Convergência] Varredura de resíduos órfãos do fluxo antigo de criação: remover `models.MetaRequest` (models/models.go — órfã desde T005), `service.convertToMetaResponses` (service/kpi_service.go — só usado por teste desde T013) e `database.CreateMeta` (database/db.go — só `TestCreateMeta_*` desde T013) junto com seus testes órfãos, **sem tocar** em `SaveMeta`/`SaveRequisito` (asserções anti-duplicidade de T010); manter se algum chamador sobreviver — após T021/T024 (a persistência nova usa callbacks `tx`, nunca helpers baseados em `db.Conn`) (depende de T021, T024)
- [X] T052 [Convergência] Formalizar **FR-022/SC-013** (coerência de datas) em `specs/004-kpi-metas-ollama/spec.md`, `contracts/kpi-api.md` §6.2 e `data-model.md` §1.3: `ano` = ano de `kpi.data_criacao` (fuso SP), realinhamento do prefixo de `periodo_referencia`, descarte de metas fora do ano no merge `reset=false`, `data_criacao` dos requisitos via `NOW()`
- [X] T053 [Convergência] Implementar FR-022 em `service/kpi_service.go` + `models/models.go`: helper `RealinharAnoPeriodo`; `gerarMetas` força `ano` e realinha o período; `persistirMetas` emite `DELETE ... AND ano != ?` no merge `reset=false`; ancoramento no INSERT (depende de T052)
- [X] T054 [Convergência] Testes FR-022: `models.TestRealinharAnoPeriodo_TrocaPrefixoAno`, estender `TestGerarMetas_ForaAnoDaCriacaoDoKPI` (ano + prefixo), renomear `TestEtapa_SemReset_*` para asserir o DELETE por ano de criação (depende de T053)
- [X] T055 [Convergência] Sincronizar docs do projeto com FR-022: `README.md` (ciclo de vida), `docs/arquitetura.md` (pipeline), `docs/dados.md` (meta + transação por etapa), `docs/endpoints.md` (efeitos do Gerar Estrutura) e `docs/testes.md` (RN-23 + tabela de arquivos)

**Ponto de verificação**: Lacunas da convergência resolvidas — suíte verde e sem código órfão do fluxo substituído
