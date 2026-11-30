---

description: "Lista de tarefas de implementação da feature"
---

# Tarefas: Testes Unitários e Portão de Cobertura (Constituição III)

**Entrada**: Documentos de design em `/specs/002-unit-test-coverage/`

**Pré-requisitos**: plan.md, spec.md, research.md, data-model.md,
contracts/boundary-contracts.md, quickstart.md

**Testes**: INCLUÍDOS — testes são a entrega central desta feature (FR-002,
FR-003; usuário pediu explicitamente testes unitários). Cada fase de user
story contém tarefas de teste que devem passar antes do checkpoint.

**Organização**: Tarefas agrupadas por user story para implementação e
validação independentes.

## Formato: `[ID] [P?] [Story] Descrição`

- **[P]**: Paralelizável (arquivos distintos, sem dependências em tarefas incompletas)
- **[Story]**: User story a que pertence (US1, US2, US3)
- Caminhos de arquivo exatos em cada descrição

## Convenções de Caminho

- Testes colocados junto aos pacotes de produção (convenção Go, `_test.go`)
  — nenhum diretório `tests/`
- Pacotes incluídos na base de cobertura: `handlers/`, `service/`,
  `database/`, `models/`, `ollama/` (excluídos `main.go`, `routes/`,
  `config/` — clarificações Q1/Q3)
- Documentação durável: `docs/testes.md`
- Artefatos de processo: `specs/002-unit-test-coverage/`
- Código de produção: apenas refatoração mínima de interfaces estreitas
  (T003/T004), comportamento observável inalterado (FR-010)

## Fase 1: Preparação (infraestrutura compartilhada)

**Propósito**: dependência de teste e linha de base de compilação

- [X] T001 Adicionar a dependência exclusiva de teste `github.com/DATA-DOG/go-sqlmock` executando `go get github.com/DATA-DOG/go-sqlmock@latest` e atualizando `go.mod` e `go.sum` (research D1)
- [X] T002 [P] Registrar a linha de base de build executando `go build ./...` e `go vet ./...` e anotando os resultados nas notas do PR (confirma nenhuma deriva antes do trabalho de testes)

---

## Fase 2: Fundação (pré-requisitos bloqueantes)

**Propósito**: interfaces estreitas de isolação exigidas pelo Princípio III, das
quais TODAS as user stories dependem

**⚠️ CRÍTICO**: Nenhum teste de história começa antes desta fase

- [X] T003 Definir a interface estreita `RequirementGenerator` com o método único `GenerateRequirements(kpiJSON string) (string, error)` em `service/kpi_service.go`, mudando o campo `KPIService` e o parâmetro `NewKPIService` de `*ollama.Client` para a interface (conexão de produção em `main.go` inalterada — `*ollama.Client` a satisfaz naturalmente; research D2)
- [X] T004 [P] Definir a interface estreita `KPIProvider` com os 4 métodos de serviço usados pelos handlers (`CreateKPIWithMetasAndGenerateRequirements`, `GetKPIWithMetas`, `GenerateRequirementsForExistingKPI`, `GetAllKPIs`) em `handlers/kpi_handler.go`, mudando o campo `KPIHandler` e o parâmetro `NewKPIHandler` de `*service.KPIService` para a interface (conexão de produção em `main.go` inalterada — `*service.KPIService` a satisfaz naturalmente; research D4)
- [X] T005 Verificar a fundação: executar `go build ./...` e `go vet ./...` e confirmar que o diff de `main.go` está vazio (FR-010 — nenhuma mudança de comportamento observável; depende de T003, T004)

**Ponto de verificação**: fundação pronta — US1, US2 e US3 podem iniciar

---

## Fase 3: User Story 1 - Regras de negócio internas cobertas por testes (Prioridade: P1) 🎯 MVP

**Objetivo**: exercitar por testes unitários as regras de negócio internas
(criação com transação/rollback, interpretação da resposta do Ollama,
persistência de requisitos, listagem, conversões, propagação de erros de
persistência) com banco e IA fakeados — catálogo `RN-01`…`RN-12`, `RN-14`

**Teste independente**: `go test ./service/... ./database/... -count=1` verde em
ambiente sem MySQL e sem Ollama (quickstart V5)

### Testes da User Story 1

> **NOTA**: os testes são a entrega; escrever primeiro e confirmar que passam
> contra o código atual. Falha = defeito → reportar, não corrigir (FR-007)

- [X] T006 [US1] Criar helpers de teste: fake roteirizado `RequirementGenerator` com controle de resposta/erro e gatilho de bloqueio para cenários assíncronos, além da fábrica sqlmock que monta `database.DB{Conn: mock}` em `service/fakes_test.go` (research D2/D3/D6; depende de T001, T003)
- [X] T007 [US1] Escrever testes do fluxo de criação em `service/kpi_service_test.go` cobrindo RN-01 (indicador ausente → erro antes de qualquer escrita), RN-02 (falha em qualquer insert → rollback total), RN-03 (falha no commit → erro, sem sucesso), RN-04 (sucesso → `CompleteKPIResponse` com `success: true` e mensagem PT-BR), RN-05 (resposta retorna com gerador ainda bloqueado; erro do gerador não altera resposta) e RN-06 (falha ao reler indicador pós-commit → fallback "Indicador não encontrado", sucesso preservado), além dos casos de borda "lista de metas vazia" (criação prossegue sem metas) e "campos opcionais nulos" (sem panic, resposta montada) — RN-05 via gatilho de bloqueio baseado em channel conforme research D6, sem `time.Sleep` (depende de T006)
- [X] T008 [US1] Escrever testes de interpretação da resposta do Ollama em `service/kpi_service_test.go` cobrindo RN-07: JSON embutido em texto livre → requisitos decodificados; sem `{`/`}` → erro "resposta não contém JSON válido"; JSON inválido → erro de decodificação, nada salvo (depende de T006)
- [X] T009 [US1] Escrever testes de persistência de requisitos em `service/kpi_service_test.go` cobrindo RN-08 (transação própria; falha em gravação → erro com código do requisito), RN-09 (categoria ausente → `sql.ErrNoRows` → FK nula, gravação prossegue) e RN-11 (`GenerateRequirementsForExistingKPI`: KPI inexistente → erro; falha de geração → erro; falha de gravação → erro) (depende de T006)
- [X] T010 [US1] Escrever testes de listagem/conversão em `service/kpi_service_test.go` cobrindo RN-10 (`GetAllKPIs` consulta apenas `ativo = TRUE` ordenado por `data_criacao DESC`, erro de leitura propagado) e RN-12 (`convertToMetaResponses` converte campo a campo) (depende de T006)
- [X] T011 [P] [US1] Escrever testes da camada de persistência em `database/db_test.go` cobrindo RN-14: `CreateKPI`, `CreateMeta`, `GetKPIByID`, `GetIndicadorByID`, `GetKPIWithIndicador`, `GetCategoriaNaoFuncionalID` (ErrNoRows → nil,nil), `SaveRequisito`, `SaveMeta` — queries parametrizadas asseridas via sqlmock e erro do driver propagado, nunca dados parciais (depende de T001)
- [X] T012 [US1] Executar o checkpoint `go test ./service/... ./database/... -count=1` e confirmar tudo verde sem serviços externos em execução (quickstart V5)

**Ponto de verificação**: US1 totalmente testada e verificável de forma independente

---

## Fase 4: User Story 2 - Contratos e condicionais de erro nas fronteiras (Prioridade: P2)

**Objetivo**: testes de fronteira que validam APENAS contratos de envio de dados e
condicionais de tratativa de erros — handlers via falso `KPIProvider` e
cliente Ollama via `httptest` (FR-003, `contracts/boundary-contracts.md`)

**Teste independente**: `go test ./handlers/... ./ollama/... -count=1` verde sem
serviços externos (quickstart V4)

### Testes da User Story 2

- [X] T013 [US2] Criar o helper fake `KPIProvider` roteirizado por cenário (payload de sucesso ou erro) em `handlers/kpi_handler_test.go` (research D4; depende de T004)
- [X] T014 [US2] Escrever testes de contrato de `POST /api/v1/kpis` em `handlers/kpi_handler_test.go` conforme `contracts/boundary-contracts.md` §1: JSON inválido/vazio → 400 (`JSON inválido: ...`); cada campo obrigatório ausente (`nome`, `indicador_id`, `tipo_meta`, `periodicidade`) → 400 nomeando o campo; falha de serviço → 304 (`Falha ao inserir dados: ...`); sucesso → 200 com forma de `CompleteKPIResponse` (`kpi`, `metas`, `success: true`, `message`); corpo com campos opcionais nulos (`descricao`, `formula_calculo`, valores de meta) → processado sem panic e contrato de resposta preservado (depende de T013)
- [X] T015 [US2] Escrever os demais testes de contrato de endpoint em `handlers/kpi_handler_test.go` conforme `contracts/boundary-contracts.md` §2–§5: `GET /kpis` 200 `{success,data,count}` / 500; `GET /kpis/{id}` id não numérico → 400 `ID inválido` / não encontrado → 404 / sucesso → 200; `POST /kpis/{id}/generate-requirements` 400 / 304 (`Erro ao gerar requisitos: ...`) / 200 com forma esperada; `GET /health` 200 com `status`/`service` (depende de T013)
- [X] T016 [P] [US2] Escrever testes de contrato do cliente Ollama em `ollama/client_test.go` usando `httptest.NewServer` conforme `contracts/boundary-contracts.md` §6: requisição contém `model`, `prompt`, `stream`, `temperature: 0.3` com `Content-Type: application/json`; 200 + JSON válido → texto devolvido; status ≠ 200 → erro informando status; corpo malformado → erro de decodificação; conexão recusada → erro de chamada; tempo limite excedido (servidor `httptest` lento + cliente com timeout curto) → erro de timeout — sempre erro controlado, sem pânico/travamento (research D5; depende de T001)
- [X] T017 [US2] Executar o checkpoint `go test ./handlers/... ./ollama/... -count=1` e confirmar tudo verde (quickstart V4)

**Ponto de verificação**: US2 totalmente testada; US1 + US2 cobrem as fronteiras e o núcleo

---

## Fase 5: User Story 3 - Portão de cobertura mensurável e executável (Prioridade: P3)

**Objetivo**: portão ≥ 80% mensurável sobre a base definida + documentação
durável com instruções e listas (FR-001, FR-006, FR-008, FR-011)

**Teste independente**: comandos do quickstart V3 reportam `total ≥ 80.0%` sem
`main`/`routes`/`config` no perfil, e V6 encontra `docs/testes.md` completo

### Implementação da User Story 3

- [X] T018 [US3] Criar `docs/testes.md` com instruções de execução (pré-requisitos: sem MySQL/Ollama; `go test ./handlers/... ./service/... ./database/... ./models/... ./ollama/... -count=1`) e instruções de medição de cobertura (`-coverpkg=kpi-requirement-generator/handlers,kpi-requirement-generator/service,kpi-requirement-generator/database,kpi-requirement-generator/models,kpi-requirement-generator/ollama -coverprofile=coverage.out` + `go tool cover -func`), documentando explicitamente as exclusões de base `main` (bootstrap), `routes` (mapeamento de rotas) e `config` (carga de configuração) conforme as clarificações Q1/Q3 (FR-008; research D7/D8)
- [X] T019 [US3] Adicionar o catálogo de regras de negócio `RN-01`…`RN-14` a `docs/testes.md`, cada uma com cenários de sucesso/fracasso e a função `_test.go` exata que a cobre (FR-011, SC-003; conteúdo de `data-model.md` §2, depende de T018)
- [X] T020 [US3] Adicionar a lista de contratos/condicionais de fronteira a `docs/testes.md`, espelhando `specs/002-unit-test-coverage/contracts/boundary-contracts.md` (FR-011, SC-004; depende de T018)
- [X] T021 [US3] Executar o comando do portão de cobertura de T018, confirmar `total ≥ 80.0%` e `grep -c 'main.go\|routes/\|config/' coverage.out` → `0`, e registrar a porcentagem exata nas notas do PR (FR-001, FR-006, SC-001; depende de T012, T017, T018)
- [X] T022 [US3] Se o total < 80%, identificar as declarações não cobertas nos pacotes incluídos via `go tool cover -html=coverage.out` e adicionar testes direcionados nos arquivos `_test.go` correspondentes até ≥ 80% (portão SC-002; depende de T021)

**Ponto de verificação**: portão mensurável atingido e documentado

---

## Fase 6: Polimento e preocupações transversais

**Propósito**: validação ponta a ponta, conformidade e evidências

- [X] T023 [P] Executar todos os cenários de validação do quickstart V1–V7 em `specs/002-unit-test-coverage/quickstart.md` e corrigir qualquer achado no arquivo de teste/doc correspondente (depende de T021, T022)
- [X] T024 [P] Verificar FR-010 executando `git diff main...HEAD -- scripts/ README.md docs/endpoints.md docs/dados.md docs/arquitetura.md` e confirmando zero mudanças no DDL, na coleção do Postman e na documentação da feature 001
- [X] T025 [P] Compilar o relatório de defeitos do FR-007: listar cada defeito descoberto pelos testes (comportamento preservado, não corrigido) no rascunho da descrição do PR — sem correções de código a menos que indispensáveis para o teste existir (depende de T012, T017)
- [X] T026 Portões finais de qualidade: `go build ./...`, `go vet ./...`, suíte completa `go test ./handlers/... ./service/... ./database/... ./models/... ./ollama/... -count=1` verde e verificação por amostragem em PT-BR das mensagens/logs de falha de teste (FR-009) — toda a evidência registrada para o PR (depende de T023, T024, T025)

---

## Dependências e Ordem de Execução

### Dependências entre Fases

- **Preparação (Fase 1)**: sem dependências — inicia imediatamente
- **Fundação (Fase 2)**: depende da Preparação (T001) — BLOQUEIA todas as user stories
- **User Story 1 (Fase 3)**: depende da Fundação (T003/T005)
- **User Story 2 (Fase 4)**: depende da Fundação (T004/T005); independente da US1
- **User Story 3 (Fase 5)**: testes próprios exigem US1+US2 completas (T012, T017); criação do `docs/testes.md` (T018) pode começar após a Fundação
- **Polimento (Fase 6)**: depende de todas as stories desejadas

### Dependências entre User Stories

- **User Story 1 (P1)**: inicia após a Fundação — sem dependência das demais stories
- **User Story 2 (P2)**: inicia após a Fundação — independente da US1 (falso `KPIProvider` não toca o serviço)
- **User Story 3 (P3)**: T018–T020 independentes; T021–T022 dependem de US1+US2

### Dentro de Cada User Story

- Testes escritos e verdes antes do checkpoint da fase
- Helpers/fakes antes dos testes que os usam
- Mesmo arquivo `_test.go` → tarefas sequenciais (sem `[P]`)
- História completa antes da próxima prioridade (ou paralela se houver equipe)

### Oportunidades de Paralelismo

- T002 ∥ T001 (linha de base vs dependência)
- T003 ∥ T004 (arquivos distintos: `service/` vs `handlers/`)
- T011 ∥ T007–T010 (`database/db_test.go` vs `service/*_test.go`)
- T016 ∥ T014–T015 (`ollama/client_test.go` vs `handlers/*_test.go`)
- T023 ∥ T024 ∥ T025 (verificações de diff/quickstart/relatório)

---

## Exemplo paralelo: User Story 1

```bash
# Tarefas paralelas da US1 (arquivos distintos):
Task: "Escrever testes da camada de persistência em database/db_test.go"          # T011
Task: "Escrever testes do fluxo de criação em service/kpi_service_test.go"      # T007 (após T006)

# Sequenciais no mesmo arquivo service/kpi_service_test.go:
# T006 → T007 → T008 → T009 → T010 → T012
```

## Exemplo paralelo: User Story 2

```bash
# Tarefas paralelas da US2 (arquivos distintos):
Task: "Escrever testes de contrato do cliente Ollama em ollama/client_test.go"   # T016
Task: "Escrever testes de contrato de POST /api/v1/kpis em handlers/kpi_handler_test.go"  # T014 (após T013)

# Sequenciais em handlers/kpi_handler_test.go:
# T013 → T014 → T015 → T017
```

---

## Estratégia de Implementação

### MVP primeiro (apenas User Story 1)

1. Completar Fase 1: Preparação
2. Completar Fase 2: Fundação (CRÍTICO — bloqueia todas as stories)
3. Completar Fase 3: User Story 1
4. **PARAR e VALIDAR**: `go test ./service/... ./database/... -count=1` verde sem serviços externos (V5)
5. Demo/entrega parcial se desejado

### Entrega Incremental

1. Preparação + Fundação → base pronta
2. Adicionar US1 → testar independentemente → demo (MVP!)
3. Adicionar US2 → testar independentemente → demo
4. Adicionar US3 → portão ≥ 80% + documentação → mudança completa
5. Polimento → quickstart V1–V7 → evidências do PR

### Estratégia de equipe paralela

Com múltiplos desenvolvedores:

1. Equipe completa Preparação + Fundação juntos
2. Depois da Fundação:
   - Dev A: US1 (`service/`, `database/`)
   - Dev B: US2 (`handlers/`, `ollama/`)
   - Dev C: US3 parcial (`docs/testes.md`, T018–T020)
3. US1+US2 concluídas → T021–T022 (portão de cobertura) → Polimento

---

## Observações

- [P] = arquivos distintos, sem dependências entre tarefas incompletas
- [Story] rastreia a tarefa à user story (US1/US2/US3)
- Cada story é completável e testável de forma independente
- Mensagens de teste em PT-BR, nomes de teste em inglês (FR-009)
- Defeitos descobertos → reporte no PR, nunca correção silenciosa (FR-007)
- Commit após cada tarefa ou grupo lógico
- Pare em qualquer checkpoint para validar a story independentemente
- Evitar: tarefas vagas, conflitos no mesmo arquivo entre stories, dependências cruzadas que quebram a independência
