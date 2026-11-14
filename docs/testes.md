# Testes — Execução, regras de negócio e contratos de fronteira

**Feature**: 002-unit-test-coverage | **Data**: 08/11/2026

Guia durável de execução e medição da suíte de testes unitários do projeto
`restapi-kpi` (FR-008, FR-011). Um leitor consegue rodar a suíte e medir o
portão de cobertura apenas com este documento (SC-005).

## 1. Pré-requisitos

- Go 1.21+ instalado.
- **MySQL e Ollama NÃO são necessários** — nenhum teste abre conexão com
  serviços externos (FR-004/FR-005); os dublês cobrem banco (`sqlmock`) e
  fronteira HTTP (`httptest`).
- Executar a partir da raiz do repositório.

## 2. Como executar a suíte

```bash
go test ./handlers/... ./service/... ./database/... ./models/... ./ollama/... -count=1
```

- Esperado: todos os pacotes `ok` (ou `no test files` apenas para `models`),
  zero falhas, execução em < 60 s.
- Para verbose com nomes dos cenários: adicione `-v`.
- Race detector recomendado em revisão: `-race`.

## 3. Como medir o portão de cobertura (≥ 80%)

```bash
go test \
  -count=1 \
  -coverpkg=kpi-requirement-generator/handlers,kpi-requirement-generator/service,kpi-requirement-generator/database,kpi-requirement-generator/models,kpi-requirement-generator/ollama \
  -coverprofile=coverage.out \
  ./handlers/... ./service/... ./database/... ./models/... ./ollama/...

go tool cover -func=coverage.out | tail -n 1
```

- **Portão**: percentual `total` **≥ 80.0%** (FR-001); abaixo disso a mudança
  está bloqueada (SC-001/SC-002).
- **Evidência**: o número exato é registrado na descrição do PR (FR-006).
  Resultado da medição desta feature: **90.2%** (base abaixo).
- Para inspecionar linhas não cobertas:
  `go tool cover -html=coverage.out`.

### Base do denominador e exclusões (clarificações Q1/Q3)

O perfil cobre os pacotes `handlers`, `service`, `database`, `models` e
`ollama` via `-coverpkg` explícito. São **excluídos da base**:

| Excluído | Motivo |
|----------|--------|
| `main` (`main.go`) | bootstrap de composição — não é lógica de negócio |
| `routes/` | mapeamento de rotas declarativo |
| `config/` | carga de configuração de ambiente |

Verificação de que as exclusões não vazam no perfil:

```bash
grep -c 'main.go\|routes/\|config/' coverage.out   # esperado: 0
```

O arquivo `coverage.out` é gerado localmente e **não é versionado**.

## 4. Catálogo de regras de negócio (RN-01 … RN-14)

Cada regra lista o caminho de sucesso, os caminhos de falha e a função de
teste exata que a cobre (FR-011, SC-003). Mensagens de falha dos testes em
PT-BR (FR-009).

| ID | Regra | Sucesso | Falhas | Teste(s) |
|----|-------|---------|--------|----------|
| RN-01 | Criação exige indicador existente antes de qualquer escrita | indicador encontrado → segue para insert | indicador ausente → erro "não encontrado", zero escritas | `service.TestCreateKPI_Success` / `service.TestCreateKPI_IndicadorNaoEncontrado` |
| RN-02 | KPI + metas em transação única com rollback total | todos os inserts OK → commit | falha no insert do KPI → rollback total; falha no insert de meta → erro retornado + rollback total | `service.TestCreateKPI_Success` / `service.TestCreateKPI_FalhaInsertKPI_Rollback`, `service.TestCreateKPI_FalhaInsertMeta_Rollback` |
| RN-03 | Commit só após todas as inserções | commit OK → segue | falha no commit → erro, sem resposta de sucesso | `service.TestCreateKPI_Success` / `service.TestCreateKPI_FalhaCommit` |
| RN-04 | Resposta de sucesso só com `success: true` e mensagem PT-BR | `CompleteKPIResponse` montado pós-commit com mensagem "KPI e metas criados com sucesso" | — | `service.TestCreateKPI_Success` |
| RN-05 | Geração de requisitos é assíncrona e não bloqueia a resposta | resposta retorna com o gerador ainda bloqueado (`TestCreateKPI_NaoBloqueiaPorOllama`) | gerador com erro → resposta de criação inalterada e geração disparada | `service.TestCreateKPI_NaoBloqueiaPorOllama` / `service.TestCreateKPI_Success` (RN-05b) |
| RN-06 | Falha ao reler indicador pós-commit não invalida o sucesso | relect OK → indicador completo | relect falha → fallback, sucesso preservado | `service.TestCreateKPI_Success` / `service.TestCreateKPI_FalhaRelectIndicador_Sucesso` |
| RN-07 | Interpretação da resposta do Ollama extrai o JSON embutido | JSON em texto livre → requisitos decodificados | sem `{`/`}` → erro; JSON inválido → erro | `service.TestParseRequirementsResponse_ExtraidoDeTexto` / `service.TestParseRequirementsResponse_SemJSON`, `service.TestParseRequirementsResponse_Invalido` |
| RN-08 | Requisitos gerados são salvos em transação própria | todas as gravações OK → commit | falha em gravação → erro com código do requisito | `service.TestSaveGeneratedRequirements_Success` / `service.TestSaveGeneratedRequirements_FalhaExec` |
| RN-09 | Requisito não funcional resolve categoria por nome | categoria existe → FK preenchida | categoria ausente → FK nula, gravação prossegue; erro de busca → erro | `service.TestSaveGeneratedRequirements_Success` / `service.TestSaveGeneratedRequirements_CategoriaAusente`, `service.TestSaveGeneratedRequirements_FalhaCategoria` |
| RN-10 | Listagem retorna apenas KPIs ativos, mais recentes primeiro | filtro `ativo = TRUE` + ordenação preservada | erro de leitura → erro propagado | `service.TestGetAllKPIs_Success` / `service.TestGetAllKPIs_FalhaQuery` |
| RN-11 | Geração para KPI existente propaga falha de busca/geração/gravação | fluxo completo OK → requisitos | KPI inexistente → erro; geração falha → erro; gravação falha → erro | `service.TestGenerateForExisting_Success` / `service.TestGenerateForExisting_KPINaoEncontrado`, `service.TestGenerateForExisting_FalhaGeracao`, `service.TestGenerateForExisting_FalhaSave` |
| RN-12 | Conversão de entidades para DTOs de resposta | metas convertidas campo a campo, nulos preservados | — | `service.TestConvertToMetaResponses` |
| RN-13 | Validação de campos obrigatórios na fronteira (nome, indicador_id, tipo_meta, periodicidade) | payload completo → processo | cada campo ausente → erro PT-BR nomeando o campo (→ 400); JSON inválido/vazio → 400 | `handlers.TestCreateKPI_Sucesso` / `handlers.TestCreateKPI_CamposObrigatorios`, `handlers.TestCreateKPI_JSONInvalido`, `handlers.TestCreateKPI_BodyVazio` |
| RN-14 | Leituras/persistência usam queries parametrizadas e propagam erro do driver | scan OK → dados devolvidos | erro do driver → erro devolvido (nunca dados parciais silenciosos) | `database.TestCreateKPI_Success`, `database.TestGetKPIByID_Success`, `database.TestGetIndicadorByID_Success`, `database.TestGetKPIWithIndicador_Success`, `database.TestGetCategoriaNaoFuncionalID_Success`, `database.TestSaveRequisito_Success`, `database.TestSaveMeta_Success` / `database.TestGetKPIByID_KPINaoEncontrado`, `database.TestGetKPIByID_FalhaQueryMetas`, `database.TestGetIndicadorByID_NaoEncontrado`, `database.TestGetKPIWithIndicador_NaoEncontrado`, `database.TestGetCategoriaNaoFuncionalID_Ausente`, `database.TestGetCategoriaNaoFuncionalID_FalhaQuery`, `database.TestCreateKPI_FalhaExec`, `database.TestCreateMeta_FalhaExec`, `database.TestSaveRequisito_FalhaExec`, `database.TestSaveMeta_FalhaExec`, `database.TestGetKPIByID_FalhaIteracaoMetas`, `service.TestGetAllKPIs_FalhaIteracao` |

Adicional: a montagem completa de `GenerateRequirementsForExistingKPI`
orquestrando RN-07/08/09 é exercida por
`service.TestGenerateForExisting_Success`.

## 5. Contratos e condicionais de fronteira (FR-003/SC-004)

Por ponto de entrada, os testes validam **apenas** (a) contratos de envio dos
dados e (b) condicionais de tratativa de erros — nenhuma asserção de lógica
interna. Espelho de
[`specs/002-unit-test-coverage/contracts/boundary-contracts.md`](../specs/002-unit-test-coverage/contracts/boundary-contracts.md).

### 5.1 `POST /api/v1/kpis`

- **Envio**: JSON decodificável; obrigatórios `nome`, `indicador_id`,
  `tipo_meta`, `periodicidade`; opcionais `descricao`, `formula_calculo`,
  `unidade_medida_kpi`, `metas[]` (nulos aceitos). Sucesso → 200 com
  `CompleteKPIResponse` (`kpi` com `status = "CRIADO"`, `metas[]` ecoando o
  conjunto persistido, `success: true`, `message` PT-BR;
  `requisitos_gerados` **ausente** — a criação nunca chama a IA, FR-001).
- **Erros**:

| Falha | Status | Corpo |
|-------|--------|-------|
| Corpo não é JSON válido (vazio/ilegível) | 400 | `success: false`, `error` com `JSON inválido: ...`, `timestamp` |
| Campo obrigatório ausente (cada um) | 400 | `error` nomeando: `campo '<nome>' é obrigatório` |
| Serviço reporta indicador inexistente | 404 | mensagem PT-BR do serviço (`indicador com ID 99 não encontrado`) |
| Serviço reporta falha de transação/persistência | 500 | `error` = `O processo apresentou problemas ao inserir os dados: ...` (FR-003/SC-006); detalhe completo também em log |

- **Testes**: `handlers.TestCreateKPI_JSONInvalido`,
  `handlers.TestCreateKPI_BodyVazio`,
  `handlers.TestCreateKPI_CamposObrigatorios`,
  `handlers.TestCreateKPI_ErroServico`,
  `handlers.TestCreateKPI_IndicadorNaoEncontrado_404`,
  `handlers.TestCreateKPI_Sucesso`,
  `handlers.TestCreateKPI_OpcionaisNulos`,
  `handlers.TestCreateKPI_RespostaContemStatusCriado`,
  `service.TestCreateKPI_NuncaInvocaGerador_RetornaStatusCriado`,
  `service.TestCreateKPI_TransacaoUnica_KPIMetasAtomicas` (FR-008/SC-006/SC-007).

### 5.2 `GET /api/v1/kpis`

- **Envio**: sem corpo. Sucesso → 200 `{"success": true, "data": [...],
  "count": N}`; cada item inclui `status` e `erro_processamento` presente
  **⇔** `status = "FALHA"` (contrato §1/§4, SC-011).
- **Erros**: serviço falha → 500 com `Erro ao buscar KPIs: ...`.
- **Testes**: `handlers.TestGetAllKPIs_Sucesso`,
  `handlers.TestGetAllKPIs_Vazio`, `handlers.TestGetAllKPIs_ErroServico`,
  `handlers.TestGetAllKPIs_ItensContemStatus`.

### 5.3 `GET /api/v1/kpis/{id}`

- **Envio**: `id` numérico na rota. Sucesso → 200 `CompleteKPIResponse` com
  `kpi.status` e `kpi.erro_processamento` (⇔ `FALHA`) — contrato §4;
  `requisitos_gerados` com o conjunto vigente reconstruído do banco quando
  houver (`kpi_analisado` preenchido do KPI buscado), **omitido** para KPI
  nunca processado (SC-009, T046) — a lista §5.2 não inclui requisitos.
- **Erros**: `id` não numérico → 400 `ID inválido`; KPI inexistente → 404
  iniciando `KPI não encontrado: ...`; falha ao ler requisitos → 500.
- **Testes**: `handlers.TestGetKPI_IDInvalido`,
  `handlers.TestGetKPI_NaoEncontrado`, `handlers.TestGetKPI_Sucesso`,
  `handlers.TestGetKPI_ComRequisitos_ConjuntoVigente`,
  `handlers.TestGetKPI_FalhaAoBuscarRequisitos_500`,
  `handlers.TestGetKPI_StatusVisivelEDivididoPorStatus`,
  `service.TestGetRequisitosByKPI_SeparaTiposERetornaConjunto`,
  `service.TestGetRequisitosByKPI_SemRequisitos_RetornaNil`,
  `database.TestListarRequisitosPorKPI_Success` (+ `_Vazio`, `_FalhaQuery`).

### 5.4 `POST /api/v1/kpis/{id}/generate-requirements`

- **Envio**: `id` numérico na rota, sem corpo. Sucesso → 200
  `{"success": true, "kpi_id": N, "requisitos": {...}, "message":
  "Requisitos gerados com sucesso"}` — o conjunto anterior é **substituído**
  na mesma transação do `status` (FR-016).
- **Conflito (409, contrato §5)**: claim ativo →
  `Já há um processamento em andamento para este KPI`;
  `status = FALHA` antes do cooldown (15 min até 5 tentativas; 24 h da 6ª em
  diante) → `Novo processamento disponível após <dd/mm/yyyy HH:mm>`;
  corpo no envelope padrão `{success:false, error, timestamp}`.
- **Erros**: `id` não numérico → 400 `ID inválido`; demais falhas de serviço
  → 304 de corpo vazio com detalhe `Erro ao gerar requisitos: ...` em log.
- **Testes**: `handlers.TestGenerate_IDInvalido`,
  `handlers.TestGenerate_ErroServico`, `handlers.TestGenerate_Sucesso`,
  `handlers.TestGenerate_ConflitoClaim_409`,
  `handlers.TestGenerate_CooldownAtivo_409`,
  `service.TestRegeneracao_SubstituiRequisitosNaMesmaTransacao`.

### 5.5 `GET /api/v1/health`

- Sucesso → 200 `{"status": "healthy", "service":
  "kpi-requirement-generator"}`; sem ramificações de erro.
- **Testes**: `handlers.TestHealthCheck`.

### 5.6 Fronteira externa — cliente Ollama (`/api/generate`)

- **Envio**: `{"model", "prompt", "stream", "temperature": 0.3}` com
  `Content-Type: application/json`; `prompt` é o KPI serializado.
- **Resposta**: 200 + `{"response": "<texto>"}` → devolve texto; streaming
  decodifica sequência `{"response","done"}`.
- **Erros** (sempre erro controlado — sem pânico/travamento):

| Falha | Comportamento |
|-------|---------------|
| Status HTTP ≠ 200 | erro informando `status <código>` |
| Corpo/fluxo não decodificável | erro de decodificação |
| Servidor fora do ar | erro de chamada |
| Tempo limite excedido | erro de timeout (timeout configurável no seam `HTTPClient`) |
| Contexto cancelado (shutdown) | aborta a request em voo com o erro do contexto (FR-009) |

- **Testes**: `ollama.TestGenerateRequirements_ContratoRequest`,
  `ollama.TestGenerateRequirements_StatusErro`,
  `ollama.TestGenerateRequirements_RespostaMalformada`,
  `ollama.TestGenerateRequirements_ServidorIndisponivel`,
  `ollama.TestGenerateRequirements_Timeout`,
  `ollama.TestGenerateRequirements_CancelamentoContexto`,
  `ollama.TestGenerateRequirementsStream_Sucesso`,
  `ollama.TestGenerateRequirementsStream_RespostaMalformada`,
  `ollama.TestGenerateRequirementsStream_StatusErro`,
  `ollama.TestGenerateRequirementsWithProgress_Sucesso`,
  `ollama.TestGenerateRequirementsWithProgress_StatusErro`,
  `ollama.TestNewClient_TimeoutPadrao`,
  `ollama.TestNewClientWithTimeout`.
- As duas variantes de stream checam `resp.StatusCode` (status ≠ 200 → erro
  informando status e corpo, como a versão síncrona); ver
  `ollama.TestGenerateRequirementsStream_StatusErro` e §6.

## 6. Defeitos descobertos pelos testes (FR-007)

Registro histórico — os testes originalmente **preservavam** o comportamento
defeituoso (caracterização) e as correções entraram depois, com seus casos de
teste passando a asserir o comportamento correto. O registro durável com
evidências é o `.backlog` (não versionado) e a descrição do PR:

1. **Rollback ausente em falha de insert de meta** (BL-0001, corrigido) — o
   `err` do `tx.Exec` dentro do loop era sombreado (`:=`); o `defer` de
   rollback via `err == nil` e não desfazia a transação. Corrigido com
   atribuição ao `err` da função. Coberto por
   `service.TestCreateKPI_FalhaInsertMeta_Rollback` (erro retornado **e**
   `ExpectRollback`).
2. **Aliasing de `PeriodoReferencia` com múltiplas metas** (BL-0002,
   corrigido) — `&metaReq.PeriodoReferencia` apontava para a variável do loop
   (`go 1.21`; sem semântica de variável por iteração): com 2+ metas todas
   recebiam o último período na resposta. Corrigido com cópia local por
   iteração. Coberto por
   `service.TestCreateKPI_MultiplasMetas_PeriodosIndependentes` (N = 3).
3. **Stream ignorava status HTTP** (BL-0003, corrigido) —
   `GenerateRequirementsStream` e `GenerateRequirementsWithProgress` não
   checavam `resp.StatusCode`; corpo de erro JSON era absorvido e a chamada
   retornava `("", nil)`. Corrigido com o mesmo check da versão síncrona.
   Coberto por `ollama.TestGenerateRequirementsStream_StatusErro` e
   `ollama.TestGenerateRequirementsWithProgress_StatusErro`.
4. **Detalhe dos erros 304 se perdia** (BL-0004, corrigido) — o corpo de um
   304 é descartado pelo HTTP (Go recusa a escrita) e nenhum handler
   registrava a mensagem: em `POST /kpis/{id}/generate-requirements` a causa
   da falha não aparecia nem no corpo nem no log (contrariava
   `docs/endpoints.md` §erros). Corrigido com log em `respondWithError` +
   supressão da tentativa de encode em status sem corpo. Coberto por
   `handlers.TestCreateKPI_ErroServico` e `handlers.TestGenerate_ErroServico`
   (corpo vazio **e** detalhe em log).
5. **`rows.Err()` ignorado** (BL-0005, corrigido) — falha de driver no meio do
   resultset devolvia metas/listagem parciais com `err == nil`, violando
   RN-14. Corrigido com a checagem após o loop em `database.GetKPIByID` e
   `service.GetAllKPIs`. Coberto por `database.TestGetKPIByID_FalhaIteracaoMetas`
   e `service.TestGetAllKPIs_FalhaIteracao`.
6. **Senha do banco em log** (BL-0006, corrigido) — `config.LoadConfig`
   imprimia `DB_LOCAL` (a credencial) em todo startup. Corrigido com remoção
   do log. Coberto por `config.TestLoadConfig_NaoExpoeSenhaEmLog`.

Defeitos menores (P3) descobertos na mesma análise estão registrados como
`status: aberto` em `.backlog` (BL-0007 … BL-0015) e não afetam a suíte.

## 7. Estrutura dos arquivos de teste

| Arquivo | Papel |
|---------|-------|
| `service/fakes_test.go` | dublê `RequirementGenerator` (resposta/erro/bloqueio/ctx) + fábrica sqlmock |
| `service/kpi_service_test.go` | regras RN-01 … RN-12 (núcleo de negócio) + transações 003 |
| `service/retry_test.go` | elegibilidade/cooldown puros (FR-006, FR-013) |
| `service/claims_test.go` | claims em memória: aquisição, liberação, concorrência (FR-017) |
| `service/agent_test.go` | ciclo do agente: retomada, transições, cancelamento (FR-006/FR-009/FR-011) |
| `database/db_test.go` | RN-14 — queries parametrizadas e propagação de erro + pendentes/falha 003 |
| `handlers/kpi_handler_test.go` | RN-13 + contratos §5.1–§5.5 com dublê `KPIProvider` |
| `models/models_test.go` | data/hora PT-BR da Constituição VI (`FormatDataHoraPTBR`, `MarshalJSON`) + round-trip e omitempty de `GeneratedRequirements` (T044/T046) |
| `ollama/client_test.go` | contrato §5.6 com `httptest` (inclui cancelamento de ctx) |

Interfaces estreitas que viabilizam os dublês (sem mudança de comportamento):
`service.RequirementGenerator` e `handlers.KPIProvider`.
