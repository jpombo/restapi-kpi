# Testes — Execução, regras de negócio e contratos de fronteira

**Feature**: 006-kpi-tasks-ollama (atualização; base da 005/004/002/003) |
**Data**: 30/11/2026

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

- Esperado: todos os pacotes `ok`, zero falhas, execução em < 60 s.
- Para verbose com nomes dos cenários: adicione `-v`.
- Race detector recomendado em revisão: `-race` (suíte completa:
  `go test -count=1 -race ./...`).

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
  Resultado da medição desta feature (004): **84,9%** (medido em 18/11/2026);
  da feature 005: **86,2%** (medido em 23/11/2026); da feature 006: **86,2%**
  (medido em 30/11/2026).
- Para inspecionar linhas não cobertas:
  `go tool cover -html=coverage.out`.

### Base do denominador e exclusões (clarificações Q1/Q3)

O perfil cobre os pacotes `handlers`, `service`, `database`, `models` e
`ollama` via `-coverpkg` explícito. São **excluídos da base**:

| Excluído | Motivo |
|----------|--------|
| `main` (`main.go`) | bootstrap de composição — não é lógica de negócio |
| `routes/` | mapeamento de rotas declarativo |
| `config/` | carga de configuração de ambiente (testes próprios em `config/config_test.go`) |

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
| RN-02 | KPI + 2 trabalhos em transação única com rollback total | todos os inserts OK → commit | falha em qualquer insert → erro retornado + rollback total (zero linhas efetivadas) | `service.TestCreateKPI_Success` / `service.TestCreateKPI_FalhaInsertKPI_Rollback`, `service.TestCreateKPI_FalhaCommit`, `service.TestCreateKPI_EnfileiraDoisTrabalhosNaMesmaTransacao` |
| RN-03 | Commit só após todas as inserções | commit OK → segue | falha no commit → erro, sem resposta de sucesso | `service.TestCreateKPI_Success` / `service.TestCreateKPI_FalhaCommit` |
| RN-04 | Resposta de sucesso da criação traz os 5 campos (`created_at`, `id`, `nome`, `descricao`, `status = "CRIADO"`) | `CreateKPIResponse` montado pós-commit com status `CRIADO` | — | `service.TestCreateKPI_Success` / `handlers.TestCreateKPI_SemMetasNemFormula_RespostaExatamenteCincoCampos` |
| RN-05 | Geração é assíncrona e não bloqueia a resposta | resposta retorna com o gerador ainda bloqueado | gerador com erro → resposta de criação inalterada e geração disparada | `service.TestCreateKPI_NaoBloqueiaPorOllama` / `service.TestCreateKPI_Success`, `service.TestCreateKPI_NotificacaoBestEffortNaoBloqueia` |
| RN-06 | Falha ao reler indicador pós-commit não invalida o sucesso | relect OK → indicador completo | relect falha → fallback, sucesso preservado | `service.TestCreateKPI_Success` / `service.TestCreateKPI_FalhaRelectIndicador_Sucesso` |
| RN-07 | Interpretação da resposta do Ollama extrai o JSON embutido | JSON em texto livre → requisitos decodificados | sem `{`/`}` → erro; JSON inválido → erro | `service.TestParseRequirementsResponse_ExtraidoDeTexto` / `service.TestParseRequirementsResponse_SemJSON`, `service.TestParseRequirementsResponse_Invalido` |
| RN-08 | Requisitos da etapa REQUISITO são gravados na transação da etapa (tipo/categoria como domínios textuais, sem colunas ociosas) | gravação OK → `CONCLUIDO` + `PROCESSADO` | falha em gravação → rollback da etapa inteira + `Falha Requisitos` | `service.TestEtapa_SucessoRequisitosTransicionaParaProcessado`, `service.TestConverterRequisitos_GravaDominiosSemLookupDeCatalogo`, `service.TestConverterRequisitos_NaoPreencheStatusNemCriadoPor` / `service.TestEtapa_FalhaMetasEspelhaTrabalhoEKPI`, `database.TestSaveRequisito_Success`, `database.TestSaveRequisito_InsereDominiosSemColunasDeCatalogo`, `database.TestSaveRequisito_InsereSemStatusNemCriadoPor` |
| RN-09 | Tipo/categoria de requisito e `tipo_meta_realizado` são domínios textuais: normalização pura (trim + case-insensitive + alias + fallback fixo) **antes** de qualquer INSERT; nada fora do domínio é persistido (FR-005/FR-009/FR-013) | entrada canônica → devolve o valor canônico; alias do vocabulário da IA → mapeado | entrada desconhecida → default (`Confiabilidade`/`META_NUMERICA`) | `service.TestNormalizarCategoria_DominioCanonico`, `service.TestNormalizarCategoria_AliasVocabularioIA`, `service.TestNormalizarCategoria_SemCorrespondenciaUsaDefault`, `service.TestNormalizarCategoria_Deterministica`, `service.TestNormalizarTipoMeta_DominioCanonico`, `service.TestNormalizarTipoMeta_Alias`, `service.TestNormalizarTipoMeta_SemCorrespondenciaUsaDefault` |
| RN-10 | Listagem retorna apenas KPIs ativos, mais recentes primeiro | filtro `ativo = TRUE` + ordenação preservada; `objetivo` em cada item | erro de leitura → erro propagado | `service.TestGetAllKPIs_Success` / `service.TestGetAllKPIs_FalhaQuery`, `service.TestGetAllKPIs_FalhaIteracao` |
| RN-11 | Gerar Estrutura propaga validação/busca/enqueue com erro tipado | enqueue OK → ack de 6 campos | validação inválida → 400; KPI inexistente → 404; claim/cooldown → 409; persistência → 500 | `handlers.TestGerarEstrutura_Sucesso_200AckExato` / `handlers.TestGerarEstrutura_IDNaoNumerico_400`, `handlers.TestGerarEstrutura_KPInexistente_404`, `handlers.TestGerarEstrutura_Conflitos_409`, `service.TestGerarEstrutura_DefesaValidacoesAntesDoBanco` |
| RN-12 | Conversão de entidades para DTOs de resposta | metas convertidas campo a campo na resposta do GET por ID, **sem a chave `ano`** (FR-006/FR-008) | — | `handlers.TestGetKPI_Sucesso`, `handlers.TestGetKPI_MetasSemChaveAno` |
| RN-13 | Validação de campos obrigatórios na fronteira (nome, indicador_id, tipo_meta, periodicidade, objetivo) | payload completo → processo | cada campo ausente → erro PT-BR nomeando o campo (→ 400); JSON inválido/vazio → 400 | `handlers.TestCreateKPI_Sucesso` / `handlers.TestCreateKPI_CamposObrigatorios`, `handlers.TestCreateKPI_SemObjetivo_400`, `handlers.TestCreateKPI_JSONInvalido`, `handlers.TestCreateKPI_BodyVazio` |
| RN-14 | Leituras/persistência usam queries parametrizadas e propagam erro do driver (colunas só as vigentes no schema) | scan OK → dados devolvidos | erro do driver → erro devolvido (nunca dados parciais silenciosos) | `database.TestCreateKPI_Success`, `database.TestGetKPIByID_Success`, `database.TestGetIndicadorByID_Success`, `database.TestGetKPIWithIndicador_Success`, `database.TestSaveRequisito_Success`, `database.TestListarRequisitosPorKPI_SemJoinDeCatalogo`, `database.TestSaveMeta_Success`, `database.TestGetKPIByID_MetasSemColunaAno`, `database.TestListarMetasPorKPITx_SemColunaAno`, `database.TestSaveMeta_InsereSemColunaAno` / `database.TestGetKPIByID_KPINaoEncontrado`, `database.TestGetKPIByID_FalhaQueryMetas`, `database.TestGetIndicadorByID_NaoEncontrado`, `database.TestGetKPIWithIndicador_NaoEncontrado`, `database.TestCreateKPI_FalhaExec`, `database.TestSaveRequisito_FalhaExec`, `database.TestSaveMeta_FalhaExec`, `database.TestGetKPIByID_FalhaIteracaoMetas`, `service.TestGetAllKPIs_FalhaIteracao` |

### 4.1 Regras do pipeline (feature 004 — fila `trabalho_geracao`)

| ID | Regra | Teste(s) |
|----|-------|----------|
| RN-15 | Sequência metas → requisitos, **um trabalho por ciclo** (FR-012); falha de metas **interrompe** (requisitos não rodam); falha de requisitos preserva as metas e retenta só a etapa | `service.TestAgente_UmTrabalhoPorCiclo`, `service.TestAgente_CicloProcessaMetaAntesDeRequisito`, `service.TestAgente_FalhaMetasInterrompeRequisitos`, `service.TestAgente_MetasESucessoRequisito_Processado`, `service.TestAgente_FalhaRequisitos_RetentaApenasRequisito` |
| RN-16 | Elegibilidade por etapa: `PENDENTE` sempre; `FALHA` só após cooldown; `REQUISITO` bloqueado enquanto houver META não concluída (FR-009/FR-017); `PROCESSADO` nunca regenera sozinho; claim por KPI | `service.TestElegivelTrabalho_PendenteSempreElegivel`, `service.TestElegivelTrabalho_FalhaRespeitaCooldown`, `service.TestElegivelTrabalho_EmProcessamentoEConcluidoNaoElegiveis`, `service.TestElegivelTrabalho_RequisitoBloqueadoPorMetaAberta`, `service.TestCooldown_RegrasPuras`, `service.TestElegivel_StatusCRIADO`, `service.TestElegivel_StatusFALHA_Cooldown`, `service.TestElegivel_StatusPROCESSADO`, `service.TestElegivel_StatusDesconhecido`, `service.TestAgente_IgnoraFALHAForaDaJanelaDeCooldown`, `service.TestAgente_ProcessaFALHAAposCooldown`, `service.TestAgente_NuncaRegeneraPROCESSADO`, `service.TestTryClaim_ConcedeUmaVez`, `service.TestTryClaim_KPIsIndependentes`, `service.TestTryClaim_ConcorrenciaExatamenteUmVencedor` |
| RN-17 | Transação por etapa: entrada projeta `Gerando *`, sucesso grava `CONCLUIDO` + status, falha grava `FALHA` + espelha contadores no KPI, reset `DELETE` + INSERT na mesma transação, **sem** `DELETE` por `ano` no merge (FR-006), rollback nunca deixa meio estado (SC-005/SC-009) | `service.TestEtapa_IniciarProjetaStatusPorTipo`, `service.TestEtapa_FalhaMetasEspelhaTrabalhoEKPI`, `service.TestEtapa_SucessoRequisitosTransicionaParaProcessado`, `service.TestEtapa_ResetMetas_DeletaENaMesmaTransacao`, `service.TestEtapa_ResetRequisitos_DeletaENaMesmaTransacao`, `service.TestEtapa_SemReset_NaoEmiteDeletePorAno`, `service.TestPersistirMetas_SemReset_NaoEmiteDeletePorAnoENormalizaTipoMeta`, `service.TestEtapa_ResetMetas_FalhaInsert_RollbackPreservaAntigos`, `database.TestFinalizarEtapaSucesso_ComReset_TudoNaMesmaTransacao`, `database.TestFinalizarEtapaSucesso_SemReset_NaoEmiteDelete`, `database.TestFinalizarEtapaSucesso_FalhaInsert_Rollback`, `database.TestInserirMetaTx_InsereSemColunaAno` |
| RN-18 | Anti-duplicidade (FR-007): dedup em memória por `periodo_referencia`/`codigo` (a coluna `ano` foi removida — FR-006) + merge com existentes no `reset=false` + índices únicos como garantia | `service.TestDedupMetas_DuplicatasPorPeriodoRemovidas`, `service.TestDedupMetas_PeriodoNuloContaNaIdentidade`, `service.TestDedupMetas_MergeComExistentesPreservaAntigosEAgregaDistintos`, `service.TestDedupMetas_SemDuplicatasRetornaTudoIntacto`, `service.TestDedupRequisitos_DuplicatasPorCodigoRemovidas`, `service.TestDedupRequisitos_MergeComExistentesPreservaAntigosEAgregaDistintos`, `database.TestSaveMeta_ComDedup_NuncaDuplicaLinha`, `database.TestSaveRequisito_ComDedup_NuncaDuplicaLinha` |
| RN-19 | Enqueue manual (Gerar Estrutura): `objetivo` informado atualiza o KPI na mesma transação, ausente reusa o gravado; snapshot do trabalho; quantidades da etapa REQUISITO; bloqueio enquanto META em aberto (FR-009/FR-020) | `service.TestGerarEstrutura_ObjetivoInformado_AtualizaKPINaMesmaTransacao`, `service.TestGerarEstrutura_ObjetivoAusente_SnapshotCopiadoSemUpdate`, `service.TestGerarEstrutura_TipoRequisito_EnfileiraQuantidadesNoSnapshot`, `service.TestGerarEstrutura_RequisitoComMetasEmAberto_Bloqueado`, `service.TestGerarEstrutura_ClaimAtivo_409`, `service.TestGerarEstrutura_CooldownAtivo_409` |
| RN-20 | Prompt e parse da etapa META usam o snapshot do trabalho (ou o KPI quando não há trabalho) e toleram texto ao redor do JSON | `service.TestPromptMetas_UsaSnapshotDoTrabalho`, `service.TestPromptMetas_SemTrabalhoUsaKPI`, `service.TestParseMetasResponse_TextoAoRedorETolerado`, `service.TestParseMetasResponse_SemJSONErro` |
| RN-21 | Criação nunca invoca a IA e grava exatamente 2 trabalhos na mesma transação do KPI (FR-001/FR-003) | `service.TestCreateKPI_NuncaInvocaGerador_RetornaStatusCriado`, `service.TestCreateKPI_EnfileiraDoisTrabalhosNaMesmaTransacao`, `database.TestCreateKPI_ColunasNovas_SemColunasRemovidas`, `database.TestInserirTrabalhoTx_TodosOsCamposParametrizados`, `database.TestListarTrabalhosPendentes_FiltrosDeElegibilidade` |
| RN-22 | Retomada e cancelamento: `EM_PROCESSAMENTO → PENDENTE` no start; contexto cancelado aborta em voo sem virar falha de negócio | `service.TestAgente_Run_RetornaAoCancelar`, `service.TestAgente_ContextoCancelado_NaoIniciaProcessamento`, `service.TestAgente_CancelamentoAbortaGeracaoEmVoo` |
| RN-23 | Coerência de período (FR-008a/SC-013): prompt informa `ano_criacao`; a geração realinha o prefixo de ano de `periodo_referencia` ao ano de criação do KPI (fuso SP) **sem gravar `ano`** (FR-006/FR-008); merge com `reset=false` não emite `DELETE` por `ano` | `service.TestPromptMetas_RepassaAnoDeCriacao`, `service.TestGerarMetas_ForaAnoDaCriacaoDoKPI`, `service.TestGerarMetas_RealinhaPeriodoSemGravarAno`, `service.TestEtapa_SemReset_NaoEmiteDeletePorAno`, `models.TestAnoEmSP_UsaFusoDeSaoPaulo`, `models.TestRealinharAnoPeriodo_TrocaPrefixoAno` |
| RN-24 | Prompt da etapa REQUISITO embute a instrução do shape JSON (`requisitos_tecnicos`/`requisitos_nao_funcionais`, categorias do catálogo, sem `kpi_analisado`) antes do JSON do KPI — modelos base sem system prompt customizado (espelho de `instrucaoMetas`; research R9) | `service.TestGerarRequisitos_PromptContemInstrucaoDeFormatoJSON` |

### 4.2 Regras da feature 006 (etapa `TAREFA` + tabela `tarefa`)

| ID | Regra | Sucesso | Falhas | Teste(s) |
|----|-------|---------|--------|----------|
| RN-25 | Geração de tarefas é assíncrona e o Ollama só é chamado na etapa: o endpoint valida as pré-condições na ordem do research R6, grava `GERANDO_TAREFAS` + trabalho `TAREFA` na mesma transação e retorna ack de 5 campos | ack 200 com os 5 campos | 404 inexistente; 409 sem metas / trava / em andamento / cooldown; 500 com rollback (nenhum trabalho gravado); Ollama **nunca** invocado no aceite | `handlers.TestGerarTarefas_Sucesso_200AckExatoCincoCampos`, `handlers.TestGerarTarefas_IDNaoNumerico_400`, `handlers.TestGerarTarefas_KPInexistente_404`, `handlers.TestGerarTarefas_Conflitos_409`, `handlers.TestGerarTarefas_FalhaInesperada_500`, `service.TestGerarTarefas_KPInexistente_404`, `service.TestGerarTarefas_SemMetas_409`, `service.TestGerarTarefas_TravaAtiva_409`, `service.TestGerarTarefas_StatusGerandoTarefas_409`, `service.TestGerarTarefas_ClaimAtivo_409`, `service.TestGerarTarefas_CooldownDaEtapaTarefa_409`, `service.TestGerarTarefas_CooldownDeOutraEtapa_NaoBloqueia`, `service.TestGerarTarefas_Sucesso_EnfileiraTarefaSemChamarOllama`, `service.TestGerarTarefas_FalhaInsert_Rollback` |
| RN-26 | Etapa `TAREFA`: prompt com lista numerada de metas, parse estrito do JSON `{"tarefas":[...]}`, dedup por descrição (existentes do KPI + intra-resposta, primeira ocorrência vence) e persistência atômica — sucesso `PROCESSADO` + `CONCLUIDO` na mesma transação; falha `PROCESSADO` + `ultimo_erro` + trabalho `FALHA` + **0 tarefas**; resposta vazia conclui sem travar; sem metas o Ollama não é acionado | `service.TestExecutarEtapa_Tarefa_PromptNumeradoPersisteEConclui`, `service.TestPersistirTarefas_DedupExistenteEIntraResposta`, `service.TestExecutarEtapa_Tarefa_RespostaVazia_ConcluiSemTravar`, `service.TestEtapa_IniciarProjetaGerandoTarefas`, `service.TestDedupTarefas_*` | `service.TestExecutarEtapa_Tarefa_RespostaForaDoContrato_FalhaSemPersistir`, `service.TestExecutarEtapa_Tarefa_SemMetas_NaoChamaOllama`, `ollama.TestGenerateTasks_StatusErro`, `ollama.TestGenerateTasks_ErroTransporte`, `ollama.TestGenerateTasks_Timeout` |
| RN-27 | Persistência de `tarefa`: transação única (todas ou nenhuma), queries parametrizadas, ordenação por inserção, chave única `uq_tarefa_kpi_descricao` como garantia final e trava derivada `EXISTS` | `database.TestInserirTarefasTx_TransacaoUnicaTodasOuNenhuma`, `database.TestListarTarefasPorKPI_OrdenadoPorInsercao`, `database.TestListarTarefasPorKPITx_UsaTransacaoRecebida`, `database.TestExisteTarefaPorKPI_TravaDerivadaDaPersistencia`, `database.TestInserirTarefasTx_SemParametrizacaoExterna` | `database.TestInserirTarefasTx_FalhaNoMeio_NaoCommita`, `database.TestInserirTarefasTx_ViolaChaveUnica_PropagaErro`, `database.TestListarTarefasPorKPI_FalhaDriver_NaoViraListaParcial`, `database.TestExisteTarefaPorKPI_FalhaDriver_PropagaErro` |
| RN-28 | Elegibilidade/sequência da etapa `TAREFA`: bloqueada **apenas** por trabalho `META` aberto do mesmo KPI (`REQUISITO` aberto não bloqueia); `FALHA` respeita o cooldown 15 min/24 h; retomada genérica re-enfileira `EM_PROCESSAMENTO` (inclusive `TAREFA`) | `service.TestElegivelTrabalho_Tarefa_BloqueadaApenasPorMetaAberta`, `service.TestElegivelTrabalho_Tarefa_FalhaRespeitaCooldown`, `service.TestAgente_Run_RetornaAoCancelar` | — |
| RN-29 | Consulta por ID expõe o campo aditivo `tarefas` (`omitempty`, lista completa em ordem de inserção, 4 campos, `data_criacao` em `dd/mm/aaaa HH:mm`); a **lista** de KPIs não muda | `handlers.TestGetKPI_ComTarefas_CampoPresenteComShapeContrato`, `handlers.TestGetKPI_SemTarefas_CampoOmitido`, `handlers.TestGetAllKPIs_SemCampoTarefas`, `service.TestGetTarefasByKPI_ConverteParaTaskResponse`, `service.TestGetTarefasByKPI_NuncaGerou_RetornaNil`, `models.TestCompleteKPIResponse_Tarefas_OmitidoQuandoVazio` | `handlers.TestGetKPI_FalhaAoBuscarTarefas_500`, `service.TestGetTarefasByKPI_FalhaDriver_PropagaErro` |
| RN-30 | Proteções: `resetMetas=true` com tarefas → 409 **antes** de qualquer transação (metas e tarefas intactas); `generate-structure` durante `GERANDO_TAREFAS` → 409 por status; contrato shapes e constantes (`StatusGerandoTarefas`, `TrabalhoTipoTarefa`, ack de 5 campos) | `service.TestGerarEstrutura_ResetMetasSemTarefas_SegueNormalmente` (segue), `models.TestConstantes_Tarefa_Contrato006`, `models.TestGerarTarefasResponse_AckExatamenteCincoCampos` | `service.TestGerarEstrutura_ResetMetasComTarefas_409`, `service.TestGerarEstrutura_StatusGerandoTarefas_409`, `handlers.TestGerarEstrutura_ResetMetasComTarefas_409` |

Fronteira Ollama da etapa de tarefas (espelho da §5.6):
`ollama.TestGenerateTasks_ContratoRequestEDevolveRespostaCrua`,
`ollama.TestGenerateTasks_UsaTimeoutDoBuilder`,
`ollama.TestGenerateTasks_CancelamentoContexto`.

## 5. Contratos e condicionais de fronteira (FR-003/SC-004)

Por ponto de entrada, os testes validam **apenas** (a) contratos de envio dos
dados e (b) condicionais de tratativa de erros — nenhuma asserção de lógica
interna. Espelho de
[`specs/002-unit-test-coverage/contracts/boundary-contracts.md`](../specs/002-unit-test-coverage/contracts/boundary-contracts.md).

### 5.1 `POST /api/v1/kpis` (criação)

- **Envio**: JSON decodificável; obrigatórios `nome`, `indicador_id`,
  `tipo_meta`, `periodicidade`, `objetivo`; opcional `descricao`. **Não**
  existe mais `metas[]` nem `formula_calculo`/`unidade_medida_kpi` no payload
  (as metas são geradas pela etapa META). Sucesso → 200 com **exatamente os
  5 campos** `created_at, id, nome, descricao, status` (`"CRIADO"`), sem
  `success`/`message`/`kpi`/`metas` (SC-007; a criação nunca chama a IA,
  FR-001).
- **Erros**:

| Falha | Status | Corpo |
|-------|--------|-------|
| Corpo não é JSON válido (vazio/ilegível) | 400 | `success: false`, `error` com `JSON inválido: ...`, `timestamp` |
| Campo obrigatório ausente (cada um, inclusive `objetivo`) | 400 | `error` nomeando: `campo '<nome>' é obrigatório` |
| Serviço reporta indicador inexistente | 404 | mensagem PT-BR do serviço (`indicador com ID 99 não encontrado`) |
| Serviço reporta falha de transação/persistência | 500 | `error` = `O processo apresentou problemas ao inserir os dados: ...` (FR-003/SC-006); detalhe completo também em log |

- **Testes**: `handlers.TestCreateKPI_JSONInvalido`,
  `handlers.TestCreateKPI_BodyVazio`,
  `handlers.TestCreateKPI_CamposObrigatorios`,
  `handlers.TestCreateKPI_SemObjetivo_400`,
  `handlers.TestCreateKPI_ErroServico`,
  `handlers.TestCreateKPI_IndicadorNaoEncontrado_404`,
  `handlers.TestCreateKPI_Sucesso`,
  `handlers.TestCreateKPI_OpcionaisNulos`,
  `handlers.TestCreateKPI_SemMetasNemFormula_RespostaExatamenteCincoCampos`,
  `handlers.TestCreateKPI_RespostaContemStatusCriado`,
  `service.TestCreateKPI_Success`,
  `service.TestCreateKPI_SemMetas`,
  `service.TestCreateKPI_OpcionaisNulos`,
  `service.TestCreateKPI_NuncaInvocaGerador_RetornaStatusCriado`,
  `service.TestCreateKPI_EnfileiraDoisTrabalhosNaMesmaTransacao`,
  `service.TestCreateKPI_NotificacaoBestEffortNaoBloqueia`,
  `service.TestCreateKPI_NaoBloqueiaPorOllama`,
  `database.TestCreateKPI_ColunasNovas_SemColunasRemovidas`,
  `database.TestInserirTrabalhoTx_TodosOsCamposParametrizados`
  (FR-001/FR-003/FR-004/SC-007/SC-011).

### 5.2 `GET /api/v1/kpis`

- **Envio**: sem corpo. Sucesso → 200 `{"success": true, "data": [...],
  "count": N}`; cada item inclui **`objetivo`** (FR-018) e `status` por etapa
  (`CRIADO` \| `Gerando Metas` \| `Falha Metas` \| `Gerando Requisitos` \|
  `Falha Requisitos` \| `GERANDO_TAREFAS` \| `PROCESSADO`);
  `erro_processamento` presente **sempre que houver** `ultimo_erro`
  (`omitempty`; FR-010/FR-018: nos status `Falha *` **e** também em
  `PROCESSADO`/`GERANDO_TAREFAS` após falha da etapa `TAREFA` — feature 006).
  A lista é inalterada pela feature 006: **nenhum item** expõe `tarefas`
  (FR-011).
- **Erros**: serviço falha → 500 com `Erro ao buscar KPIs: ...`.
- **Testes**: `handlers.TestGetAllKPIs_Sucesso`,
  `handlers.TestGetAllKPIs_Vazio`, `handlers.TestGetAllKPIs_ErroServico`,
  `handlers.TestGetAllKPIs_ItensContemStatus`,
  `handlers.TestGetAllKPIs_ItensContemObjetivo`,
  `handlers.TestGetAllKPIs_SemCampoTarefas`.

### 5.3 `GET /api/v1/kpis/{id}`

- **Envio**: `id` numérico na rota. Sucesso → 200 `CompleteKPIResponse` com
  `kpi.objetivo` (FR-018), `kpi.status` por etapa e `kpi.erro_processamento`
  (presente **sempre que houver** `ultimo_erro` — nos status `Falha *` **e**
  também em `PROCESSADO` após falha da etapa `TAREFA`; FR-010/FR-018,
  contracts de tarefas §2) — contrato §4;
  `requisitos_gerados` com o conjunto vigente reconstruído do banco quando
  houver, **omitido** para KPI nunca processado (SC-009) — a lista §5.2 não
  inclui requisitos. **Não contém `kpi_analisado`** (FR-016 — campo removido).
  Campo aditivo **`tarefas`** (FR-011; contracts de tarefas §4): presente com
  a lista completa em ordem de inserção (`id` crescente), **sem paginação**,
  cada item com exatamente `id`, `titulo`, `descricao` e `data_criacao`
  (`dd/mm/aaaa HH:mm`); **omitido** (`omitempty`) enquanto o KPI nunca gerou
  tarefas.
- **Erros**: `id` não numérico → 400 `ID inválido`; KPI inexistente
  (`sql.ErrNoRows`) → 404 iniciando `KPI não encontrado: ...`; falha de
  driver/timeout → 500 `Erro ao buscar KPI: ...` (BL-0010); falha ao ler
  requisitos → 500; falha ao ler tarefas → 500 `Erro ao buscar tarefas: ...`.
- **Testes**: `handlers.TestGetKPI_IDInvalido`,
  `handlers.TestGetKPI_NaoEncontrado`, `handlers.TestGetKPI_FalhaDriver_500`,
  `handlers.TestGetKPI_Sucesso`,
  `handlers.TestGetKPI_ComRequisitos_ConjuntoVigente`,
  `handlers.TestGetKPI_StatusEtapa_GerandoMetas`,
  `handlers.TestGetKPI_FalhaAoBuscarRequisitos_500`,
  `handlers.TestGetKPI_StatusVisivelEDivididoPorStatus`,
  `handlers.TestGetKPI_ComTarefas_CampoPresenteComShapeContrato`,
  `handlers.TestGetKPI_SemTarefas_CampoOmitido`,
  `handlers.TestGetKPI_FalhaAoBuscarTarefas_500`,
  `service.TestGetRequisitosByKPI_SeparaTiposERetornaConjunto`,
  `service.TestGetRequisitosByKPI_SeparaPorTipoRequisitoTextual`,
  `service.TestGetRequisitosByKPI_SemRequisitos_RetornaNil`,
  `service.TestGetRequisitosByKPI_SemResiduoKPIAnalisado`,
  `service.TestGetRequisitosByKPI_FalhaQuery`,
  `service.TestGetKPIWithMetas_Success`,
  `service.TestGetKPIWithMetas_NaoEncontrado`,
  `service.TestGetTarefasByKPI_ConverteParaTaskResponse`,
  `service.TestGetTarefasByKPI_NuncaGerou_RetornaNil`,
  `service.TestGetTarefasByKPI_FalhaDriver_PropagaErro`,
  `database.TestListarRequisitosPorKPI_Success`,
  `database.TestListarRequisitosPorKPI_Vazio`,
  `database.TestListarRequisitosPorKPI_SemJoinDeCatalogo`,
  `database.TestListarRequisitosPorKPI_FalhaQuery`,
  `database.TestListarTarefasPorKPI_OrdenadoPorInsercao`,
  `database.TestListarTarefasPorKPI_SemTarefas_RetornaVazio`,
  `database.TestListarTarefasPorKPI_FalhaDriver_NaoViraListaParcial`,
  `database.TestListarTarefasPorKPITx_UsaTransacaoRecebida`.

### 5.4 `POST /api/v1/kpis/{id}/generate-structure` (Gerar Estrutura)

- **Envio**: corpo JSON com `id` (igual à rota), `tipo` (`meta` \| `requisito`),
  flags `resetMetas`/`resetRequisitos` (default `false`), `objetivo`
  (condicional a `tipo=meta`), `tecnico`/`naotecnico` (condicionais a
  `tipo=requisito`). Sucesso → 200 com **exatamente os 6 campos**
  `success, message, trabalho_id, kpi_id, tipo, status` (`"PENDENTE"`) —
  ack assíncrono (SC-011); o processamento acontece no agente.
- **Erros** (contrato §4):

| Falha | Status | Corpo |
|-------|--------|-------|
| JSON inválido / campo obrigatório ausente / `id` não numérico / `id` divergente da rota / `tipo` ausente ou inválido / campo fora do escopo do `tipo` / resets sem os campos condicionais / META em aberto para `tipo=requisito` | 400 | mensagens PT-BR nomeando a causa (ex.: `campo 'objetivo' é obrigatório`, `informe o objetivo: obrigatório quando resetMetas=true`, `id do corpo difere do id da rota`, `as metas do KPI ainda não foram geradas com sucesso`) |
| KPI inexistente | 404 | `KPI não encontrado: <id>` |
| Claim ativo, cooldown da etapa, status `GERANDO_TAREFAS` ou `resetMetas=true` com tarefas geradas | 409 | `Já há um processamento em andamento para este KPI` / `Novo processamento disponível após <dd/mm/yyyy HH:mm>` / `Não é possível resetar metas: o KPI possui tarefas geradas` (FR-012) |
| Falha de transação/persistência | 500 | envelope padrão; rollback — nenhum trabalho gravado |

- **Testes** (validações 400): `handlers.TestGerarEstrutura_IDNaoNumerico_400`,
  `handlers.TestGerarEstrutura_IDCorpoAusente_400`,
  `handlers.TestGerarEstrutura_IDDivergente_400`,
  `handlers.TestGerarEstrutura_TipoAusenteOuInvalido_400`,
  `handlers.TestGerarEstrutura_ResetMetasSemObjetivo_400`,
  `handlers.TestGerarEstrutura_ResetRequisitosSemQuantidades_400`,
  `handlers.TestGerarEstrutura_TipoMetaComCamposDeRequisito_400`,
  `handlers.TestGerarEstrutura_TipoRequisitoComCamposDeMeta_400`,
  `handlers.TestGerarEstrutura_MetasPendentes_400`;
  **404**: `handlers.TestGerarEstrutura_KPInexistente_404`;
  **409**: `handlers.TestGerarEstrutura_Conflitos_409`,
  `handlers.TestGerarEstrutura_ResetMetasComTarefas_409`;
  **200**: `handlers.TestGerarEstrutura_Sucesso_200AckExato`;
  **serviço** (defesa em profundidade, enqueue, snapshot, bloqueio, 409):
  `service.TestGerarEstrutura_DefesaValidacoesAntesDoBanco`,
  `service.TestGerarEstrutura_ObjetivoInformado_AtualizaKPINaMesmaTransacao`,
  `service.TestGerarEstrutura_ObjetivoAusente_SnapshotCopiadoSemUpdate`,
  `service.TestGerarEstrutura_TipoRequisito_EnfileiraQuantidadesNoSnapshot`,
  `service.TestGerarEstrutura_RequisitoComMetasEmAberto_Bloqueado`,
  `service.TestGerarEstrutura_ClaimAtivo_409`,
  `service.TestGerarEstrutura_CooldownAtivo_409`,
  `service.TestGerarEstrutura_ResetMetasComTarefas_409`,
  `service.TestGerarEstrutura_ResetMetasSemTarefas_SegueNormalmente`,
  `service.TestGerarEstrutura_StatusGerandoTarefas_409`.

### 5.5 `GET /api/v1/health`

- Sucesso → 200 `{"status": "healthy", "service":
  "kpi-requirement-generator"}`; sem ramificações de erro.
- **Testes**: `handlers.TestHealthCheck`.

### 5.6 Fronteira externa — cliente Ollama (`/api/generate`)

- **Envio**: `{"model", "prompt", "stream", "temperature": 0.3}` com
  `Content-Type: application/json`; `prompt` é o KPI/trabalho serializado.
  `GenerateGoals` (etapa META) usa o mesmo builder com `stream: false`.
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
  `ollama.TestGenerateGoals_ContratoRequest`,
  `ollama.TestGenerateGoals_CancelamentoContexto`,
  `ollama.TestGenerateGoals_TimeoutCliente`,
  `ollama.TestGenerateTasks_ContratoRequestEDevolveRespostaCrua`,
  `ollama.TestGenerateTasks_UsaTimeoutDoBuilder`,
  `ollama.TestGenerateTasks_CancelamentoContexto`,
  `ollama.TestGenerateTasks_ErroTransporte`,
  `ollama.TestGenerateTasks_StatusErro`,
  `ollama.TestNewClient_TimeoutPadrao`,
  `ollama.TestNewClientWithTimeout`.
- As duas variantes de stream checam `resp.StatusCode` (status ≠ 200 → erro
  informando status e corpo, como a versão síncrona); ver
  `ollama.TestGenerateRequirementsStream_StatusErro` e §6.

### 5.7 `POST /api/v1/kpis/{id}/generate-tasks` (Gerar Tarefas — feature 006)

- **Envio**: **sem corpo** (apenas o `id` na rota; `Content-Type` não é
  exigido). Sucesso → 200 com **exatamente os 5 campos** `success, message,
  trabalho_id, kpi_id, status` (`"GERANDO_TAREFAS"`) — ack assíncrono; o
  Ollama **não** é chamado nesta requisição (FR-004).
- **Erros** (contracts de tarefas §3, ordem do research R6):

| Falha | Status | Corpo |
|-------|--------|-------|
| `id` não numérico | 400 | `ID inválido` |
| KPI inexistente | 404 | `KPI não encontrado: <id>` |
| Sem metas (`CRIADO`/`Gerando Metas`/`Falha Metas`) | 409 | `KPI possui problemas: nenhuma meta registrada para geração de tarefas` |
| Trava ativa (≥1 tarefa persistida) | 409 | `Tarefas já geradas para este KPI` |
| Em andamento (`GERANDO_TAREFAS` ou claim ocupado) | 409 | `Já há um processamento em andamento para este KPI` |
| Cooldown da etapa `TAREFA` em `FALHA` | 409 | `Novo processamento disponível após <dd/mm/yyyy HH:mm>` |
| Falha inesperada de persistência | 500 | envelope padrão; rollback — nenhum trabalho gravado |

- **Testes**: `handlers.TestGerarTarefas_Sucesso_200AckExatoCincoCampos`,
  `handlers.TestGerarTarefas_IDNaoNumerico_400`,
  `handlers.TestGerarTarefas_KPInexistente_404`,
  `handlers.TestGerarTarefas_Conflitos_409`,
  `handlers.TestGerarTarefas_FalhaInesperada_500`,
  `routes.TestRotaGerarTarefas_RegistradaSobApiV1`,
  `routes.TestRotaGerarTarefas_IDInvalido_400`,
  `routes.TestRotaGerarTarefas_MetodoErrado_NaoEJSON`,
  `models.TestGerarTarefasResponse_AckExatamenteCincoCampos`,
  `models.TestConstantes_Tarefa_Contrato006`
  (FR-001…FR-004/FR-009/FR-013; §4.1 RN-25/RN-30).

## 6. Defeitos descobertos pelos testes (FR-007)

Registro histórico — os testes originalmente **preservavam** o comportamento
defeituoso (caracterização) e as correções entraram depois, com seus casos de
teste passando a asserir o comportamento correto. O registro durável com
evidências é o `.backlog` (não versionado) e a descrição do PR:

1. **Rollback ausente em falha de insert de meta** (BL-0001, corrigido) — o
   `err` do `tx.Exec` dentro do loop era sombreado (`:=`); o `defer` de
   rollback via `err == nil` e não desfazia a transação. Corrigido com
   atribuição ao `err` da função. O teste original (criação com `metas[]`) foi
   aposentado na feature 004; o cenário permanece coberto pelo espelho por
   etapa `service.TestEtapa_ResetMetas_FalhaInsert_RollbackPreservaAntigos`
   e por `service.TestCreateKPI_FalhaInsertKPI_Rollback`.
2. **Aliasing de `PeriodoReferencia` com múltiplas metas** (BL-0002,
   corrigido) — `&metaReq.PeriodoReferencia` apontava para a variável do loop
   (`go 1.21`; sem semântica de variável por iteração): com 2+ metas todas
   recebiam o último período na resposta. Corrigido com cópia local por
   iteração. O teste original foi aposentado com `metas[]` — o cenário de
   identidade/múltiplos períodos hoje é coberto por
   `service.TestDedupMetas_*` (RN-18).
3. **Stream ignorava status HTTP** (BL-0003, corrigido) —
   `GenerateRequirementsStream` e `GenerateRequirementsWithProgress` não
   checavam `resp.StatusCode`; corpo de erro JSON era absorvido e a chamada
   retornava `("", nil)`. Corrigido com o mesmo check da versão síncrona.
   Coberto por `ollama.TestGenerateRequirementsStream_StatusErro` e
   `ollama.TestGenerateRequirementsWithProgress_StatusErro`.
4. **Detalhe dos erros 304 se perdia** (BL-0004, corrigido) — o corpo de um
   304 é descartado pelo HTTP (Go recusa a escrita) e nenhum handler
   registrava a mensagem. Na feature 004 o endpoint síncrono que respondia
   304 foi **aposentado** (`generate-structure` responde 400/404/409/500 com
   corpo); o log em `respondWithError` permanece. Coberto por
   `handlers.TestCreateKPI_ErroServico` e
   `handlers.TestGerarEstrutura_Conflitos_409`.
5. **`rows.Err()` ignorado** (BL-0005, corrigido) — falha de driver no meio do
   resultset devolvia metas/listagem parciais com `err == nil`. Corrigido com
   a checagem após o loop em `database.GetKPIByID` e `service.GetAllKPIs`.
   Coberto por `database.TestGetKPIByID_FalhaIteracaoMetas`
   e `service.TestGetAllKPIs_FalhaIteracao`.
6. **Senha do banco em log** (BL-0006, corrigido) — `config.LoadConfig`
   imprimia `DB_LOCAL` (a credencial) em todo startup. Corrigido com remoção
   do log. Coberto por `config.TestLoadConfig_NaoExpoeSenhaEmLog`.

Defeitos P3 da análise de 11/11/2026 (BL-0007 … BL-0015): todos tratados em
20/11/2026 — BL-0008/0011 obsoletos ou extintos pela 004, BL-0012 corrigido na
003, e BL-0007/0009/0010/0013/0014/0015 corrigidos com testes regressivos
(`config.TestLoadConfig_ValorNaoNumericoUsaDefaultComAviso`,
`database.TestNewDB_PingFalha_PropagaErro`,
`handlers.TestGetKPI_FalhaDriver_500`,
`routes.TestRotaInexistente_ContentTypeNaoEJSON`,
`routes.TestMetodoNaoPermitido_ContentTypeNaoEJSON`,
`ollama.TestGenerateRequirementsWithProgress_ErroTransporteComContexto`);
registro durável em `.backlog` (não versionado).

## 7. Estrutura dos arquivos de teste

| Arquivo | Papel |
|---------|-------|
| `config/config_test.go` | carga de configuração: `TestLoadConfig_NaoExpoeSenhaEmLog`, `TestLoadConfig_FallbackModelVersionado`, `TestLoadConfig_PrecedenciaEnvSobreFallback`, `TestLoadConfig_PrecedenciaProcessoSobreArquivos`, `TestLoadConfig_EnvInvalidoUsaFallback`, `TestLoadConfig_AvisaQuandoModelAusente`, `TestLoadConfig_ValorNaoNumericoUsaDefaultComAviso`, `TestLoadConfig_ValorNumericoValidoSemAviso` |
| `routes/route_test.go` | Content-Type em 404/405 do mux e em respostas do serviço (BL-0014) |
| `service/fakes_test.go` | dublê `RequirementGenerator` com gatilhos independentes por etapa (metas/requisitos/**tarefas** — `tasksResponse`/`tasksErr`/`lastTasksPrompt`) + fábrica sqlmock |
| `service/kpi_service_test.go` | regras RN-01…RN-07, RN-08, RN-12-base + pipeline 004: criação enfileira 2 trabalhos, transações de etapa (RN-17), Gerar Estrutura (RN-19), prompt/parse de metas (RN-20), instrução do prompt de
requisitos (RN-24) e coerência de período (RN-23/FR-008a) + 005: domínios de requisito sem lookup (US1), persistir metas sem `DELETE` por ano e com normalização (US2) + 006: `GerarTarefas` (RN-25), etapa `TAREFA` (RN-26), proteções `resetMetas`/`GERANDO_TAREFAS` (RN-30) e consulta `tarefas` (RN-29); infra `TestMain` (log silenciado) e fixture `TestReqsJSONValido` |
| `service/normalizacao_test.go` | normalização pura de `categoria` e `tipo_meta_realizado` — domínio canônico, alias do vocabulário da IA, default fixo e determinismo (RN-09; FR-005/FR-009/FR-013) |
| `service/dedup_test.go` | anti-duplicidade de metas/requisitos e merge com existentes (RN-18; FR-007) + dedup de **tarefas por descrição** (existentes do KPI + intra-resposta, primeira ocorrência vence — RN-26) |
| `service/retry_test.go` | elegibilidade/cooldown puros de KPI e de trabalho por etapa (RN-16; FR-006/FR-009/FR-013/FR-017) + sequência e cooldown da etapa `TAREFA` (RN-28) |
| `service/claims_test.go` | claims em memória: aquisição, liberação, concorrência (RN-16; FR-017) |
| `service/agent_test.go` | ciclo do agente: sequência metas→requisitos, um trabalho por ciclo, falha interrompe, retomada, cancelamento (RN-15/RN-22; FR-009/FR-011/FR-012) |
| `database/db_test.go` | RN-14 — queries parametrizadas e propagação de erro + colunas novas, fila `trabalho_geracao`, transação por etapa, dedup e NewDB/Ping (BL-0009) + 005: listagem/INSERT de requisito sem JOIN e sem colunas de catálogo/ociosas, metas sem coluna `ano` + 006: `InserirTarefasTx` atômica, `ListarTarefasPorKPI`, trava `ExisteTarefaPorKPI` (RN-27) |
| `handlers/kpi_handler_test.go` | RN-13 + contratos §5.1–§5.5 e §5.7 com dublê `KPIProvider` (criação de 5 campos, Gerar Estrutura, Gerar Tarefas, consultas com `objetivo`, metas sem a chave `ano` — FR-008, campo `tarefas` — FR-011) + 404/500 do GET por ID (BL-0010) |
| `models/models_test.go` | data/hora PT-BR da Constituição VI: `TestFormatDataHoraPTBR_ConverteParaSaoPaulo`, `TestKPIResponse_MarshalJSON_CreatedAtPTBR`, `TestCompleteKPIResponse_MarshalJSON_HerdaCreatedAtPTBR` + round-trip e omitempty de `GeneratedRequirements` (`TestGeneratedRequirements_RoundTrip_TiposNomeados`, `TestGeneratedRequirements_MarshalJSON_OmiteConjuntosVazios`) + fuso/realinhamento de ano (RN-23/FR-008a: `TestAnoEmSP_UsaFusoDeSaoPaulo`, `TestRealinharAnoPeriodo_TrocaPrefixoAno`) + shapes da feature 006 (`TestConstantes_Tarefa_Contrato006`, `TestGerarTarefasResponse_AckExatamenteCincoCampos`, `TestCompleteKPIResponse_Tarefas_OmitidoQuandoVazio`, `TestTaskResponse_MarshalJSON_DataCriacaoPTBR`) |
| `ollama/client_test.go` | contrato §5.6 com `httptest` (requisitos, metas, **tarefas**, streaming e cancelamento de ctx) |

Interfaces estreitas que viabilizam os dublês (sem mudança de comportamento):
`service.RequirementGenerator` e `handlers.KPIProvider`.
