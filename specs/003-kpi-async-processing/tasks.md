---

description: "Lista de tarefas da feature 003-kpi-async-processing (processamento assíncrono de KPI/METAS)"
---

# Tarefas: Processamento Assíncrono de KPI e METAS

**Entrada**: Documentos de design em `/specs/003-kpi-async-processing/`

**Pré-requisitos**: plan.md ✓, spec.md ✓, research.md ✓, data-model.md ✓, contracts/ ✓, quickstart.md ✓, `.specify/memory/constitution.md` v1.1.0

**Testes**: **Obrigatórios** — Constituição III (não-negociável): todo comportamento novo nasce com teste vermelho e o gate de cobertura ≥ 80% (`docs/testes.md`) bloqueia a conclusão. Os grupos de teste de cada história devem falhar antes da implementação correspondente.

**Organização**: Tarefas agrupadas por user story (US1–US4) para que cada história possa ser implementada e testada de forma independente.

## Formato: `[ID] [P?] [Story] Descrição`

- **[P]**: Pode rodar em paralelo (arquivos diferentes, sem dependência de tarefas incompletas)
- **[Story]**: User story a que a tarefa pertence (US1–US4)
- Caminhos de arquivo exatos em todas as descrições

## Convenções de Caminho

Projeto Go único na raiz do repositório (`main.go`, `handlers/`, `service/`, `database/`, `models/`, `ollama/`, `scripts/`, `docs/`) — conforme plan.md. Testes são `*_test.go` colados no pacote testado (padrão do repo, sem pasta `tests/`).

---

## Fase 1: Preparação (infraestrutura compartilhada)

**Propósito**: Baseline verificado antes de qualquer mudança

- [X] T001 Verificar baseline verde na branch `003-kpi-async-processing`: rodar `go build ./... && go vet ./... && go test -count=1 ./handlers/... ./service/... ./database/... ./models/... ./ollama/...` e registrar o número de cobertura pelos comandos de `docs/testes.md` (esperado ≥ 80%; último registrado: 90,2%)
- [X] T002 [P] Confirmar que o DDL baseline carrega em um MySQL fresco: rodar `mysql -u restkpi -p < scripts/schema.sql` contra um banco `restmetas` recém-criado, para provar o caminho de rebuild documentado no quickstart.md §1 antes das mudanças de schema

**Ponto de verificação**: Baseline de build/teste/DDL confirmado — mudanças de schema podem começar

---

## Fase 2: Fundação (pré-requisitos bloqueantes)

**Propósito**: Colunas, modelos, regras puras e helpers de que TODAS as histórias dependem

**⚠️ CRÍTICO**: Nenhum trabalho de user story pode começar até esta fase terminar

- [X] T003 [P] Atualizar `scripts/schema.sql`: acrescentar ao `CREATE TABLE kpi` as colunas `status VARCHAR(15) NOT NULL DEFAULT 'CRIADO'`, `tentativas_falha INT UNSIGNED NOT NULL DEFAULT 0`, `ultimo_erro TEXT NULL`, `data_ultima_tentativa DATETIME NULL` e o índice `idx_kpi_status_tentativa (status, tentativas_falha, data_ultima_tentativa)`, com comentários PT-BR conforme Constituição IV (data-model.md §1.1)
- [X] T004 [P] Atualizar `models/models.go`: acrescentar em `KPI` os campos `Status`, `TentativasFalha`, `UltimoErro`, `DataUltimaTentativa` com tags `db:`; acrescentar em `KPIResponse` os campos `Status string \`json:"status"\`` e `ErroProcessamento string \`json:"erro_processamento,omitempty"\`` (data-model.md §3)
- [X] T005 [P] Escrever testes FRACASSANDO para as regras puras de retry em `service/retry_test.go`: `Cooldown(n)` retorna 15 minutos para `n <= 5` e 24 horas para `n >= 6`; `Elegivel` aceita `CRIADO` sempre, aceita `FALHA` somente quando `now >= dataUltimaTentativa + Cooldown(tentativas)` e rejeita `PROCESSADO` (varredor do agente) — com `now` injetado (FR-006, research.md R4)
- [X] T006 Implementar as regras puras de retry em `service/retry.go`: `Cooldown(tentativas uint) time.Duration` (retorna 15 min para `tentativas <= 5` e 24 h para `>= 6`) e `Elegivel(status string, tentativas uint, dataUltimaTentativa, now time.Time) bool`, sem I/O (depende de T005)
- [X] T007 [P] Escrever testes FRACASSANDO para o registro de claims em `service/claims_test.go`: `TryClaim` retorna true uma única vez por `kpiID` e false enquanto ocupado, `Release` libera, e `TryClaim` concorrente de duas goroutines concede exatamente um vencedor — rodar com `-race` (FR-017, research.md R2)
- [X] T008 Implementar o registro de claims em `service/claims.go`: `map[uint32]struct{}` protegido por `sync.Mutex` expondo `TryClaim(kpiID uint32) bool` e `Release(kpiID uint32)` (depende de T007)
- [X] T009 [P] Escrever testes sqlmock FRACASSANDO em `database/db_test.go` para os novos helpers: varredura de elegíveis seleciona as quatro colunas novas com filtros parametrizados; helper de transição de status emite `DELETE FROM requisito_kpi WHERE kpi_id = ?` e depois `UPDATE kpi SET status/tentativas_falha/ultimo_erro/data_ultima_tentativa` dentro de um único `Begin/Commit`; `GetKPIByID` escaneia `status` (estilo RN-14: erro de driver no meio do resultset vira erro) (research.md R3, data-model.md §5)
- [X] T010 Implementar os helpers de banco em `database/db.go`: estender `GetKPIByID`/`CreateKPI` com as colunas novas; adicionar helpers parametrizados para varredura de elegíveis, transição atômica de status com substituição de requisitos e incremento de falha (sem SQL por concatenação de strings — Constituição II) (depende de T003, T004, T009)
- [X] T011 [P] Criar `scripts/reset.sql`: `DELETE FROM` idempotente comentado em PT-BR na ordem de FK `requisito_kpi` → `meta` → `kpi`, executável via `mysql -u restkpi -p < scripts/reset.sql` (FR-014, research.md R9); verificar que roda duas vezes sem erro contra um banco com dados

**Ponto de verificação**: Fundação pronta — a implementação das user stories pode começar

---

## Fase 3: User Story 1 - Criação rápida de KPI com retorno imediato do ID (Prioridade: P1) 🎯 MVP

**Objetivo**: `POST /api/v1/kpis` persiste KPI+METAS com status `CRIADO` e retorna o ID imediatamente, sem aguardar/chamar o Ollama; status visível nas consultas

**Teste independente**: Enviar um POST com o serviço de IA indisponível → 200 em < 2 s com `kpi.id` e `kpi.status = "CRIADO"`; GET por ID/lista mostra `status` (quickstart.md §3)

### Testes da User Story 1 (vermelho primeiro — Constituição III)

- [X] T012 [P] [US1] Escrever testes FRACASSANDO em `service/kpi_service_test.go`: `CreateKPIWithMetasAndGenerateRequirements` NUNCA invoca `RequirementGenerator` (gerador configurado para falhar se chamado) e retorna `Status == "CRIADO"`; a criação com gerador indisponível deve responder em menos de 2 s (timeout `select` de 2 s — SC-001), mantendo verde a asserção existente de não bloqueio (FR-001, SC-002)
- [X] T013 [P] [US1] Escrever testes FRACASSANDO em `handlers/kpi_handler_test.go`: corpo da resposta de criação contém `kpi.status = "CRIADO"`; respostas de `GET /kpis/{id}` e `GET /kpis` contêm `status` (e `erro_processamento` omitido quando não é FALHA) (FR-010, FR-015, SC-008)

### Implementação da User Story 1

- [X] T014 [US1] Remover a goroutine fire-and-forget de `CreateKPIWithMetasAndGenerateRequirements` em `service/kpi_service.go` (linhas atuais ~169–184) para a criação nunca tocar no Ollama; definir/retornar `status = "CRIADO"` no payload de resposta (depende de T012)
- [X] T015 [US1] Estender a query e o scan de `GetAllKPIs` em `service/kpi_service.go` (hoje seleciona apenas `id, nome, descricao, indicador_id, tipo_meta, periodicidade, data_criacao`) para incluir `status` e `ultimo_erro` mapeados aos novos campos de `KPIResponse` (depende de T004, T010, T013)
- [X] T016 [US1] Atualizar os artefatos de contrato: asserts de `status`/`erro_processamento` nos requests de criação/lista/busca em `scripts/postman_collection.json` e documentar os novos campos de resposta em `docs/endpoints.md` (Constituição I/IV; contracts/kpi-api.md §2–4) (depende de T014)
- [X] T017 [US1] Rodar a suíte de testes da história verde: `go test -count=1 -race ./handlers/... ./service/...` e confirmar que os testes do caminho de criação passam sem nenhuma interação com o Ollama (depende de T014, T015, T016)

**Ponto de verificação**: User Story 1 totalmente funcional — criação desacoplada e status observável

---

## Fase 4: User Story 2 - Processamento automático em segundo plano (Prioridade: P2)

**Objetivo**: Agente singleton varre `CRIADO`/`FALHA` elegíveis, gera requisitos com claim, transiciona status (com substituição idempotente e `ultimo_erro`), e o endpoint manual segue as mesmas regras com 409 em conflito/cooldown

**Teste independente**: Criar um KPI (CRIADO) e deixar o agente rodar → vira `PROCESSADO` com exatamente um conjunto de requisitos; quebrar o Ollama → vira `FALHA` com `erro_processamento` em PT-BR; chamada manual durante processamento ou cooldown → HTTP 409 (quickstart.md §4–6)

### Testes da User Story 2 (vermelho primeiro — Constituição III)

- [X] T018 [P] [US2] Escrever testes FRACASSANDO em `service/agent_test.go`: um ciclo do agente seleciona um KPI `CRIADO`, chama o gerador fake (fake bloqueante + `waitCalled`, sem sleeps) e o transiciona para `PROCESSADO` (SC-003)
- [X] T019 [P] [US2] Escrever teste sqlmock FRACASSANDO em `service/kpi_service_test.go`: geração com falha transiciona para `FALHA` incrementando `tentativas_falha`, definindo `ultimo_erro` (PT-BR) e `data_ultima_tentativa` na mesma transação (FR-006, FR-018, SC-004/SC-011)
- [X] T020 [US2] Escrever teste sqlmock FRACASSANDO em `service/kpi_service_test.go`: regeneração de um KPI que já tem requisitos emite `DELETE FROM requisito_kpi WHERE kpi_id = ?` seguido de INSERTs dentro do MESMO `Begin/Commit` — nunca append-only (FR-016, SC-009)
- [X] T021 [P] [US2] Escrever testes FRACASSANDO em `handlers/kpi_handler_test.go`: conflito de claim → HTTP 409 com `Já há um processamento em andamento para este KPI`; `FALHA` dentro do cooldown → HTTP 409 com `Novo processamento disponível após <dd/mm/yyyy HH:mm>` em PT-BR (FR-017, FR-013; contracts/kpi-api.md §5)
- [X] T022 [US2] Escrever teste FRACASSANDO em `service/agent_test.go`: varredura de elegíveis + barreira de cooldown significam que um KPI `FALHA` com `tentativas <= 5` é ignorado antes de 15 minutos e selecionado depois; com `tentativas >= 6` exige 24 h; `PROCESSADO` nunca é selecionado pelo agente (usa injeção de `now` de T006)
- [X] T023 [P] [US2] Escrever teste FRACASSANDO em `ollama/client_test.go`: cancelar o `context.Context` passado a `GenerateRequirements` aborta a request HTTP prontamente (erro retornado, sem hang) (research.md R6)

### Implementação da User Story 2

- [X] T024 [US2] Alterar `GenerateRequirements` em `ollama/client.go` para aceitar `context.Context` e usar `http.NewRequestWithContext`; atualizar a interface `service.RequirementGenerator` em `service/kpi_service.go` e todos os call sites/testes (depende de T023)
- [X] T025 [US2] Acrescentar `DELETE FROM requisito_kpi WHERE kpi_id = ?` no início de `saveGeneratedRequirements` em `service/kpi_service.go`, na mesma transação dos INSERTs (depende de T020)
- [X] T026 [US2] Implementar transições de status atômicas em `service/kpi_service.go` usando os helpers de T010: sucesso → `PROCESSADO` + requisitos substituídos + `ultimo_erro`/`tentativas_falha` limpos; falha → `FALHA` + `tentativas_falha++` + `ultimo_erro` PT-BR + `data_ultima_tentativa = NOW()` (depende de T010, T019)
- [X] T027 [US2] Criar o agente em segundo plano em `service/kpi_agent.go`: goroutine única, `time.Ticker` de 60 s (constante, research.md R14), processamento sequencial dos KPIs elegíveis ordenados por `data_criacao ASC`, claim adquirido antes de cada chamada ao Ollama e liberado em todas as saídas, controlado por `context.Context` (depende de T006, T008, T018, T022)
- [X] T028 [US2] Alinhar `GenerateRequirementsForExistingKPI` em `service/kpi_service.go` às regras do agente (FR-013): adquirir o claim; aplicar a barreira de cooldown APENAS quando `status = FALHA` (`ErrCooldownAtivo` → 409); para `CRIADO` e `PROCESSADO` seguir direto para a geração (FR-016 exige regeneração de `PROCESSADO`); usar as mesmas transições do T026 e a substituição de requisitos (depende de T021, T026)
- [X] T029 [US2] Mapear erros de serviço tipados para HTTP em `handlers/kpi_handler.go`: `ErrKPIEmProcessamento` e `ErrCooldownAtivo` → 409 com mensagem PT-BR via `respondWithError`, preservando todos os códigos existentes (304 incluído) (depende de T021)
- [X] T030 [US2] Ligar o start do agente em `main.go` (start em background; graceful shutdown chega na US3) e atualizar `scripts/postman_collection.json` (cenário 409 no request de geração de requisitos) e `docs/endpoints.md` (seção dos 409) (depende de T027, T029)
- [X] T031 [US2] Rodar a suíte de testes da história verde: `go test -count=1 -race ./handlers/... ./service/... ./ollama/...` — todos os testes FRACASSANDO T018–T023 agora passam (depende de T024–T030)

**Ponto de verificação**: Processamento em segundo plano, retry com degradação, substituição idempotente e coordenação 409 funcionando e testados

---

## Fase 5: User Story 3 - Encerramento limpo sem processos órfãos (Prioridade: P3)

**Objetivo**: SIGINT/SIGTERM encerra servidor + agente de forma ordenada, aborta chamada em voo e não deixa processos fantasma; pendentes são retomados no próximo start

**Teste independente**: Subir a app com KPIs pendentes, `kill -INT` (10 ciclos), verificar zero processos sobrando e que um restart retoma `CRIADO`/`FALHA` (quickstart.md §7; SC-005)

### Testes da User Story 3 (vermelho primeiro — Constituição III)

- [X] T032 [US3] Escrever teste FRACASSANDO em `service/agent_test.go`: cancelar o contexto do agente para o loop em tempo limitado, não inicia novo processamento e libera qualquer claim mantido (FR-009, cenário de aceitação 2 da US3)
- [X] T033 [US3] Escrever teste FRACASSANDO em `service/agent_test.go`: uma geração em andamento contra um fake bloqueante retorna prontamente após o cancelamento do contexto (sem goroutine órfã — asserir com `-race` e canal done, sem sleeps)

### Implementação da User Story 3

- [X] T034 [US3] Refazer `main.go`: `signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)`; iniciar o agente com esse contexto; drenar o agente (WaitChannel/WaitGroup) com timeout limitado; `server.Shutdown(ctx)`; `db.Close()` por último em ordem (depende de T032, T033, T030)
- [X] T035 [US3] Documentar o ciclo de vida em `docs/arquitetura.md` e `README.md`: wiring do agente, tratamento de sinais, ordem de shutdown, comportamento de retomada após restart (Constituição IV) (depende de T034)
- [X] T036 [US3] Executar o cenário §7 do `quickstart.md` de ponta a ponta: 10 ciclos consecutivos de início e encerramento (`kill -INT`/`kill -TERM`) com KPIs pendentes — após cada ciclo, `pgrep` sem processos órfãos (SC-005) e, ao reiniciar, retomada dos registros `CRIADO`/`FALHA` (FR-011) (depende de T034)

**Ponto de verificação**: US1 + US2 + US3 — ciclo de vida limpo sobre o processamento assíncrono funcional

---

## Fase 6: User Story 4 - METAS persistidas sem dependência da IA (Prioridade: P3)

**Objetivo**: KPI + METAS gravados atomicamente e consultáveis mesmo com Ollama indisponível; contrato das METAS explícito em docs/testes

**Teste independente**: POST de KPI com metas com o gerador em erro/ausente → ID retornado, metas persistidas e legíveis; falha de banco → rollback total com mensagem PT-BR (quickstart.md §3; SC-006/SC-007)

### Testes da User Story 4 (vermelho primeiro — Constituição III)

- [X] T037 [P] [US4] Escrever teste FRACASSANDO em `service/kpi_service_test.go`: criação com metas faz commit de KPI+METAS em uma única transação enquanto o gerador nunca é chamado; um erro de banco forçado no meio da transação reverte KPI E metas (zero linhas) e propaga o erro em PT-BR (FR-003, FR-008, SC-006/SC-007) — foco aqui: transação/rollback de KPI+METAS, não duplicar a asserção de status do T012

### Implementação da User Story 4

- [X] T038 [US4] Verificar e finalizar o caminho de criação em `service/kpi_service.go`: nenhum acoplamento residual com geração de IA permanece (T014 removeu a goroutine); fronteiras de transação de KPI+METAS inalteradas e comentadas em PT-BR (depende de T014, T037)
- [X] T039 [US4] Documentar o contrato das METAS: acrescentar a nota de persistência de metas e os asserts do request de criação em `docs/endpoints.md` e `scripts/postman_collection.json` (já existe `metas.length > 0`) (depende de T038)

**Ponto de verificação**: As quatro user stories funcionais de forma independente

---

## Fase 7: Polimento e preocupações transversais

**Propósito**: Gates da constituição e validação ponta a ponta

- [X] T040 [P] Rodar o gate de cobertura completo exatamente como `docs/testes.md`: `go test -count=1 -race -coverpkg=kpi-requirement-generator/{handlers,service,database,models,ollama} -coverprofile=coverage.out ./handlers/... ./service/... ./database/... ./models/... ./ollama/...` e depois `go tool cover -func=coverage.out | tail -n 1` — deve ser ≥ 80,0%; acrescentar testes para qualquer código novo descoberto (depende de todas as fases de história)
- [X] T041 [P] Rodar `gofmt -l .` (esperado sem saída), `go vet ./...` e `go build ./...` (depende de todas as fases de história)
- [X] T042 Executar o guia de validação completo do `quickstart.md` (§1 reset/build → §8 coleção Postman → §9 checklist documental) e corrigir qualquer divergência encontrada (depende de T040, T041)
- [X] T043 Varredura documental da Constituição IV: confirmar que `scripts/schema.sql` (comentários PT-BR), `scripts/reset.sql`, `docs/endpoints.md`, `docs/arquitetura.md`, `docs/testes.md`, `README.md` e `scripts/postman_collection.json` estão mutuamente consistentes com `contracts/kpi-api.md` e cada um cumpre suas obrigações de PT-BR (depende de T042)

---

## Dependências e Ordem de Execução

### Dependências entre Fases

- **Preparação (Fase 1)**: Sem dependências — começa imediatamente
- **Fundação (Fase 2)**: Depende da Preparação — **BLOQUEIA todas as user stories** (T003–T011)
- **US1 (Fase 3)**: Depende da Fundação — MVP, sem dependências de outras histórias
- **US2 (Fase 4)**: Depende da Fundação + US1 (remoção do caminho de criação em T014) — rodar depois da US1
- **US3 (Fase 5)**: Depende da US2 (wiring do agente T030) — não pode anteceder a US2
- **US4 (Fase 6)**: Depende da US1 (T014 — criação desacoplada); independente da US2/US3
- **Polimento (Fase 7)**: Depende da conclusão de todas as histórias

### Dependências entre User Stories

- **US1 (P1)**: Após a Fundação — independente → 🎯 MVP
- **US2 (P2)**: Após a Fundação + US1 (T014) — testável de forma independente assim que concluída
- **US3 (P3)**: Após US2 (wiring do agente T030) — não pode preceder a US2
- **US4 (P3)**: Após US1 (T014) — paralelizável com US2/US3

### Dentro de Cada User Story

- Testes RED primeiro (Constituição III), depois implementação, depois execução verde
- Modelos/helpers antes de serviços; serviços antes de handlers; artefatos (Postman/docs) por último
- História concluída e verde antes de iniciar a próxima prioridade

### Oportunidades de Paralelismo

- Fase 1: T001 ∥ T002
- Fase 2: T003 ∥ T004 ∥ T005 ∥ T007 ∥ T009 ∥ T011 (T006 após T005; T008 após T007; T010 após T003/T004/T009)
- US1: T012 ∥ T013
- US2: T018 ∥ T019 ∥ T021 ∥ T023 (T020 serial após T019 — mesmo arquivo `service/kpi_service_test.go`; T022 serial após T018 — mesmo arquivo `service/agent_test.go`); implementação T024–T030 majoritariamente sequencial (T025 ∥ T026 possível — funções diferentes no mesmo arquivo, serializar para evitar conflitos)
- US3: T032 depois T033 (mesmo arquivo `service/agent_test.go`)
- US4: T037 isolada (pequena)
- Polish: T040 ∥ T041; T043 após T042

---

## Exemplo paralelo: User Story 2

```bash
# Lançar todos os testes RED da US2 juntos (arquivos diferentes, sem deps):
Task: "T018 teste agente CRIADO→PROCESSADO em service/agent_test.go"
Task: "T019 teste sqlmock de persistência de FALHA em service/kpi_service_test.go"
Task: "T021 testes de 409 em handlers/kpi_handler_test.go"
Task: "T023 teste de cancelamento de ctx no Ollama em ollama/client_test.go"

# Depois os follow-ups seriais nos mesmos arquivos:
Task: "T020 teste sqlmock de substituição de requisitos em service/kpi_service_test.go"   # após T019
Task: "T022 teste de elegibilidade/cooldown do agente em service/agent_test.go"           # após T018
```

---

## Estratégia de Implementação

### MVP primeiro (apenas User Story 1)

1. Completar Fase 1: Preparação (T001–T002)
2. Completar Fase 2: Fundação (T003–T011) — CRÍTICO, bloqueia todas as histórias
3. Completar Fase 3: User Story 1 (T012–T017)
4. **PARAR e VALIDAR**: quickstart.md §3 — POST retorna ID+`CRIADO` em < 2 s com Ollama fora; GET expõe `status`
5. Deploy/demo se pronto

### Entrega Incremental

1. Preparação + Fundação → base pronta
2. US1 → testar independentemente → **MVP!**
3. US2 → testar independentemente (quickstart §4–§6) → processamento assíncrono + retries + 409 no ar
4. US3 → testar independentemente (quickstart §7) → ciclo de vida seguro para produção
5. US4 → testar independentemente (quickstart §3 + T037) → contrato das METAS travado
6. Polimento → gates verdes (cobertura ≥ 80%, docs/Postman em sincronia)

### Estratégia de equipe paralela

1. O time completa Preparação + Fundação junto
2. Quando a Fundação terminar:
   - Desenvolvedor A: US1 (depois US2 — sequencial por dependência)
   - Desenvolvedor B: US4 após o T014 da US1 cair (pequena, independente)
3. US3 somente após o wiring do agente da US2 (T030)
4. Todos convergem no Polish (gate de cobertura + quickstart)

---

## Observações

- [P] = arquivos diferentes, sem dependência de tarefas incompletas
- Rótulos [Story] mapeiam tarefas às user stories do spec para rastreabilidade
- Cada user story é completável e testável de forma independente nos seus Checkpoints
- Testes RED devem falhar antes da a tarefa de implementação correspondente ser dada como concluída (Constituição III)
- Commit após cada tarefa ou grupo lógico; parar em qualquer Checkpoint para validar a história
- Evitar: tarefas vagas, edições em `database/db.go` fora da Fase 2 (consolidadas lá), dependências entre histórias além dos vínculos declarados T014→US2/US4 e T030→US3

---

## Fase 8: Convergência

- [X] T044 CRÍTICO Formatar os valores de data/hora apresentados pela API no padrão PT-BR `dd/mm/yyyy` com 24h e fuso `America/Sao_Paulo`: `created_at` (`models/models.go:156`, serializado em RFC3339) e `timestamp` do envelope de erro (`handlers/kpi_handler.go:198`, `time.RFC3339`) violam a Constituição VI; sincronizar `contracts/kpi-api.md`, `docs/endpoints.md` e `scripts/postman_collection.json` na mesma mudança conforme a Constituição VI (contradiz)
- [X] T045 Fazer o `POST /api/v1/kpis` devolver ao chamador mensagem amigável em PT-BR quando a transação de gravação falha: hoje `handlers/kpi_handler.go:57` responde 304 com corpo vazio (304 não transporta corpo — `bodyAllowedForStatus`, linha 186) e o detalhe existe apenas no log (`docs/endpoints.md` §2), contrariando o MUST de retorno da mensagem; revisar código, testes, `contracts/kpi-api.md` §3 e docs mantendo o rollback total e sem ID exposto conforme FR-003, SC-006, US1/AC3 (contradiz)
- [X] T046 Expor `requisitos_gerados` nas consultas conforme exigem `quickstart.md` §4 e `contracts/kpi-api.md` §4: `GET /api/v1/kpis/{id}` nunca popula `CompleteKPIResponse.Requisitos` (`handlers/kpi_handler.go:82`) e `GET /api/v1/kpis` usa `KPIResponse` sem o campo — implementar o retorno do conjunto vigente por KPI (SC-009) ou corrigir os artefatos divergentes, atualizando docs/postman conforme o plano: quickstart §4, contracts/kpi-api.md §4 (faltando)

---

## Fase 9: Convergência

- [X] T047 CRÍTICO Sincronizar `README.md:57`, que afirma que a criação retorna **304** quando o `indicador_id` não existe: o comportamento vigente é **404** com a mensagem PT-BR do serviço (`"indicador com ID N não encontrado"`) e **500** com corpo amigável para falha de transação (`"O processo apresentou problemas ao inserir os dados: ..."`), conforme `docs/endpoints.md` §2 e `contracts/kpi-api.md` §3 — docs do endpoint alterado devem ser entregues na mesma mudança conforme a Constituição IV (contradiz)
- [X] T048 CRÍTICO Adicionar teste de contrato em `handlers/kpi_handler_test.go` para o ramo de erro de `GetRequisitosByKPI` dentro de `GetKPI` (falha de leitura de requisitos → HTTP 500 com `"Erro ao buscar requisitos: ..."`): o ramo introduzido pela T046 não tem cobertura — `reqsFn` do fake nunca retorna erro em nenhum teste de handler — exigindo comportamento novo nascer com teste conforme a Constituição III (parcial)
- [X] T049 CRÍTICO Padronizar as datas de cabeçalho da documentação no formato PT-BR `dd/mm/yyyy` exigido pela Constituição VI: `**Data**: 13/11/2026` → `13/11/2026` em `specs/003-kpi-async-processing/quickstart.md:3` e `specs/003-kpi-async-processing/contracts/kpi-api.md:3`; `**Data**: 08/11/2026` → `08/11/2026` em `docs/testes.md:3` (contradiz)

---

## Fase 10: Convergência

- [X] T050 Completar a lista de testes da `docs/testes.md` §5.3 (`GET /api/v1/kpis/{id}`): o item **Erros** documenta `falha ao ler requisitos → 500`, mas a enumeração **Testes** não cita `handlers.TestGetKPI_FalhaAoBuscarRequisitos_500` (T048) — sincronizar a enumeração com a suíte conforme a Constituição IV (parcial)
- [X] T051 Acrescentar a linha de `models/models_test.go` na tabela "Estrutura dos arquivos de teste" da `docs/testes.md` §7: o arquivo (testes de data/hora PT-BR da Constituição VI e de serialização de `GeneratedRequirements`, T044/T046) é o único `*_test.go` do repo ausente da tabela — sincronizar conforme a Constituição IV (parcial)
