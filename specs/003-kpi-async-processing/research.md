# Pesquisa: Processamento Assíncrono de KPI e METAS (Fase 0)

**Feature**: `003-kpi-async-processing` | **Data**: 13/11/2026
**Entrada**: `spec.md` (FR-001…FR-018, SC-001…SC-012, Clarificações 09/11/2026 e 13/11/2026), `constitution.md` v1.1.0, exploração do código-fonte.

**NEEDS CLARIFICATION remanescentes no Contexto Técnico**: nenhum. As decisões abaixo resolvem os pontos em aberto extraídos do spec e do estado atual do código.

---

## R1 — Mecanismo do agente em segundo plano

- **Decisão**: goroutine única embarcada no processo (`service/kpi_agent.go`), iniciada pelo `main.go`, com loop `time.Ticker` (intervalo fixo de 60 s) controlado por `context.Context` (`signal.NotifyContext` no main). Processa os KPIs elegíveis **sequencialmente** (1 chamada ao Ollama por ciclo/registro).
- **Justificativa**: o spec exige singleton por instância, retomada automática (FR-011), encerramento ordenado (FR-009) e proíbe paralelismo ilimitado ao Ollama (Constituição V); stdlib Go cobre tudo sem dependência nova; manter no processo respeita a hierarquia de camadas.
- **Alternativas consideradas**:
  - *robfig/cron ou lib de scheduler*: dependência nova sem ganho — não há janela/calendarização, apenas varredura periódica.
  - *Processo/worker separado*: viola a simplicidade do PoC, exigiria deploy, lock entre processos e novo artefato de docs; coordenação multi-instância está fora do escopo (Premissas).
  - *Manter o `go func()` fire-and-forget atual* (`service/kpi_service.go:169`): sem ciclo, sem retry, sem shutdown, falhas só em log — não satisfaz FR-004/FR-006/FR-009.
  - *`golang.org/x/sync/singleflight`*: protege apenas chamadas concorrentes iguais em memória; não cobre o caso manual × agente com mensagens PT-BR nem a janela de cooldown.

## R2 — Coordenação agente × endpoint manual (claim atômico)

- **Decisão**: registro de claims **em processo** no service layer (`service/claims.go`): `map[uint32]struct{}` protegido por `sync.Mutex`, com `TryClaim(kpiID) bool` / `Release(kpiID)`. Toda geração (agente ou manual) adquire o claim antes de chamar o Ollama e libera no fim (sucesso, falha ou cancelamento). Conflito → erro tipado `ErrKPIEmProcessamento` → handler responde **409** com mensagem PT-BR (FR-017, Q2/13/11/2026).
- **Justificativa**: o spec assume execução única (singleton por instância, coordenação entre instâncias fora de escopo — FR-012 e caso de borda ajustados nesta análise); o status sozinho não serve de lock — um KPI em processamento permanece `CRIADO` até o fim da transição; claim em memória é suficiente, testável com fakes e não exige coluna nova. Após restart, claims são perdidos e a retomada (FR-011) reprocessa registros pendentes — comportamento desejado.
- **Alternativas consideradas**:
  - *Coluna `em_processamento` + `UPDATE … WHERE` atômico no MySQL*: funciona multi-instância (fora de escopo) e adiciona coluna/estados extras; crashes deixariam a coluna presa sem mecanismo de expiração.
  - *Advisory locks do MySQL (`GET_LOCK`)*: acoplamento de lock ao dialeto, mais difícil de testar com sqlmock, desnecessário para PoC single-instance.
  - *Apenas o agente verifica o status (Option B do Q2)*: rejeitado pelo usuário; não evita corrida manual × agente.

## R3 — Modelo de dados do ciclo de vida (colunas novas em `kpi`)

- **Decisão**: adicionar em `kpi`:
  - `status VARCHAR(15) NOT NULL DEFAULT 'CRIADO'` — domínio `CRIADO | PROCESSADO | FALHA` (FR-002);
  - `tentativas_falha INT UNSIGNED NOT NULL DEFAULT 0` — contador de falhas (FR-006);
  - `ultimo_erro TEXT NULL` — motivo em PT-BR persistido e exposto nas consultas (FR-018, Q3/13/11/2026);
  - `data_ultima_tentativa DATETIME NULL` — marco da última tentativa (atualizada no início e regravada na falha, para a janela de retry contar a partir do registro da falha mais recente — Premissas);
  - índice `idx_kpi_status_tentativa (status, tentativas_falha, data_ultima_tentativa)` para a varredura do agente.
- **Justificativa**: retry degrada com o tempo decorrido, então o estado precisa sobreviver a restarts (FR-011); contagem e marco temporal são pré-requisito direto de FR-006; o domínio de status é restrito a 3 valores (FR-002) — o claim (R2) não vira 4º estado.
- **Alternativas consideradas**:
  - *Contador/marco em memória*: perdidos no restart — viola FR-011 e a janela de 15 min.
  - *Tabela separada de tentativas de processamento*: normalização desnecessária para PoC; histórico detalhado cabe nos logs.
  - *4º status `PROCESSANDO`*: contradiz FR-002 (domínio de três estados) e criaria estados presos em crash.

## R4 — Política de retry (regras puras)

- **Decisão**: função pura em `service/retry.go`:
  - `Cooldown(tentativas uint) time.Duration`: `tentativas <= 5 → 15 min`; `tentativas >= 6 → 24 h` (FR-006; caso de borda "15 min até a 5ª tentativa; 1 dia a partir da 6ª");
  - `Elegivel(status, tentativas, dataUltimaTentativa, now)`: `status == CRIADO` → elegível sempre; `status == FALHA` → `now ≥ dataUltimaTentativa + Cooldown(tentativas)`; `PROCESSADO` → nunca **no varredor do agente** (o endpoint manual trata `PROCESSADO` como regeneração permitida — FR-016; a barreira de cooldown só se aplica a `FALHA`).
  - A cada falha: `tentativas_falha++`, `ultimo_erro = msg PT-BR`, `data_ultima_tentativa = NOW()` na mesma transição (reinício da contagem do intervalo vigente).
- **Justificativa**: funções puras são testáveis sem DB/relogio (injeção de `now`); centraliza a política única usada por agente **e** endpoint manual (FR-013 — mesmos intervalos, aplicados somente a `FALHA`).
- **Alternativas consideradas**: cálculo espalhado nos handlers/serviço (risco de divergência); tabela de configuração de cooldowns (over-engineering para duas faixas fixas).

## R5 — Encerramento gracioso (FR-009, SC-005)

- **Decisão**: em `main.go`: `ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)` → goroutine do servidor com `server.Shutdown(ctx)` → `agent.Start(ctx)` e aguardar `agent.Done()` (WaitGroup/chan) com timeout de espera — se a chamada Ollama atual não concluir dentro do timeout, o `ctx` cancelado aborta via HTTP e o KPI permanece elegível (status inalterado → retomado no próximo start, FR-011). Ordem: cancelar agente → drenar → `Shutdown` do servidor → `db.Close()`.
- **Justificativa**: hoje `main.go:56` usa `ListenAndServe` puro sem sinal algum — é a mudança necessária para "0 ghost processes" (SC-005) e para não deixar registros presos (US3).
- **Alternativas consideradas**: `panic`/`os.Exit` (deixa órfãos — exatamente o proibido); esperar a conclusão do Ollama sem timeout (pode prender o shutdown por `OLLAMA_TIMEOUT` até 600 s).

## R6 — Propagação de `context.Context` ao Ollama (Constituição V)

- **Decisão**: alterar a assinatura para `GenerateRequirements(ctx context.Context, kpiJSON string) (string, error)` em `ollama/client.go` **e** na interface `service.RequirementGenerator`; usar `http.NewRequestWithContext`. Atualizar call sites e testes existentes.
- **Justificativa**: é o mecanismo padrão do Go para cancelamento (shutdown) e timeouts; sem ele o shutdown não pode abortar a chamada em voo; mantém o cliente como único ponto de integração.
- **Alternativas consideradas**: método novo `GenerateRequirementsWithContext` mantendo o antigo (dois caminhos, código morto); canal paralelo para abortar (não cancela a request HTTP real).

## R7 — Idempotência da geração de requisitos (FR-016, Q1/13/11/2026)

- **Decisão**: `saveGeneratedRequirements` passa a executar, **na mesma transação** e antes dos INSERTs: `DELETE FROM requisito_kpi WHERE kpi_id = ?`. Combine-se com a transição de status (colunas de `kpi`) no mesmo `tx` quando for resultado do agente/manual — ou seja, transição + substituição atômicas.
- **Justificativa**: o código atual só insere (`service/kpi_service.go:277-304`) e duplicaria em retry (Constituição V exige idempotência); "um conjunto vigente por KPI" é verificável por SC-009.
- **Alternativas consideradas**: `TRUNCATE`/upsert por `(kpi_id, codigo)` (não há `UNIQUE` e o shape do conjunto pode mudar); marcar versões antigas como inativas (coluna nova + filtro em toda leitura — mais complexidade para o mesmo resultado); aceitar append (rejeitado na Clarification Q1).

## R8 — Exposição do erro de FALHA (FR-018, Q3/13/11/2026)

- **Decisão**: coluna `ultimo_erro` (R3) preenchida na transição para `FALHA` com mensagem PT-BR (wrap do erro bruto do Ollama/log, ex.: `"Falha ao gerar requisitos: <detalhe>"`); DTOs `KPIResponse`/`CompleteKPIResponse` ganham `status` e `erro_processamento` (json `omitempty`); queries de lista e por-ID passam a selecionar/escanear as colunas novas.
- **Justificativa**: Q3/13/11/2026 decidiu por coluna + exposição nas duas consultas; Constituição VI exige PT-BR na mensagem exposta; torna SC-011 assertável via API em vez de log.
- **Alternativas consideradas**: expor só em log (rejeitado — sem diagnóstico pelo consumidor); campo sem persistir (perdia histórico após falha seguinte).

## R9 — Reset dos dados históricos (FR-014, Q5/13/11/2026)

- **Decisão**: novo `scripts/reset.sql` com `DELETE FROM` na ordem das FKs (`requisito_kpi` → `meta` → `kpi`), comentado em PT-BR, idempotente (repetível), executado **manualmente** uma vez após o deploy (`mysql -u restkpi -p < scripts/reset.sql`). A aplicação nunca apaga dados no startup.
- **Justificativa**: resposta Option A do Q5; `DELETE` respeita FKs sem desabilitar checagens (ao contrário de `TRUNCATE`) e é naturalmente idempotente; artefato em `scripts/` conforme Constituição II/IV.
- **Alternativas consideradas**: truncate automático no startup (destruiria dados a cada restart — rejeitado); só comandos no README (sem artefato executável/auditável); apagar via código Go (mistura operação com runtime, viola o espírito endpoint-driven da Constituição I).

## R10 — Mudança de schema idempotente (MySQL 8)

- **Decisão**: atualizar o `CREATE TABLE kpi` em `scripts/schema.sql` com as colunas novas + índice (fonte da verdade para build fresh, estilo comentado PT-BR já existente). Para o banco já existente, o quickstart documenta o rebuild do schema (ambiente PoC + FR-014 exige reset de dados de qualquer forma): `mysql -u restkpi -p -e "DROP DATABASE IF EXISTS restmetas"` seguido de `mysql -u restkpi -p < scripts/schema.sql`.
- **Justificativa**: Constituição II exige `schema.sql` na mesma mudança e "fresh clone + schema.sql ⇒ serviço rodando"; MySQL 8 não tem `ADD COLUMN IF NOT EXISTS` nativo e o script atual não usa procedures condicionais — manter o estilo existente evita introdução de mecanismos novos; o drop/recreate é seguro porque o reset de dados é requisito da própria spec.
- **Alternativas consideradas**: stored procedure condicional de ALTER (foge do estilo do script, difícil de testar); `scripts/upgrade_003.sql` separado (dois arquivos de DDL para sincronizar — risco de divergência proibido pela Constituição II).

## R11 — Contrato HTTP para conflitos (claim/cooldown)

- **Decisão**: novos erros de serviço tipados (`ErrKPIEmProcessamento`, `ErrCooldownAtivo`) mapeados pelo handler para **409 Conflict** com envelope `{success:false, error:<PT-BR>, timestamp}` (envelope existente em `respondWithError`). O restante dos erros mantém os códigos atuais (304 incluído — comportamento legado preservado). Mensagens: `"Já há um processamento em andamento para este KPI"` e `"Novo processamento disponível após <dd/mm/yyyy HH:mm>"` (PT-BR).
- **Justificativa**: FR-017 exige que o chamador **receba** a mensagem PT-BR — impossível com 304 (body suprimido por `bodyAllowedForStatus`, `handlers/kpi_handler.go:172-180`); 409 é o código semântico para conflito de estado e é testável em `httptest`. Novo cenário documentado no Postman (Constituição I/IV).
- **Alternativas consideradas**: reutilizar 304 (corpo não chega ao cliente — viola o requisito); 400 (indica requisição malformada, não conflito); 503 (indica indisponibilidade do servidor, não do registro).

## R12 — Estratégia de testes e gate de cobertura

- **Decisão**: red-green por comportamento novo usando os seams existentes: `RequirementGenerator` (fake bloqueante + `waitCalled`, sem sleeps), `database.DB{Conn}` + sqlmock para transições/queries, `httptest` para handlers, `httptest.Server` para o cliente Ollama com ctx cancelado. Testes novos: elegibilidade/cooldown (puro, com `now` injetado), claims (concorrência com `-race`), substituição de requisitos (ExpectBegin → DELETE → INSERTs → ExpectCommit), ciclo do agente (fake + canais), shutdown (ctx cancelado libera claim e retorna), 409 nos handlers, scan/DTO com colunas novas. Gate: mesmos comandos de `docs/testes.md`, cobertura ≥ 80%.
- **Justificativa**: Constituição III é não-negociável e o projeto já tem a infra (90,2% registrados); padrões de teste do repo são estáveis e devem ser reaproveitados em vez de introduzir frameworks novos.
- **Alternativas consideradas**: testes de integração com MySQL/Ollama reais (quebram o requisito de rodar sem Ollama/máquina velha — "buildable and testable without Ollama running").

## R13 — Escopo de endpoints e contrato

- **Decisão**: **nenhum endpoint novo**. Mudanças de contrato apenas em payload: `KPIResponse` (+`status`, +`erro_processamento`), criação retorna status `CRIADO`, lista/por-ID expõem status e erro. Atualizar `scripts/postman_collection.json` (asserts nos 5 requests existentes + teste do cenário 409) e `docs/endpoints.md`.
- **Justificativa**: todos os FRs operam sobre os endpoints existentes; Constituição I exige Postman síncrono com qualquer mudança de payload.
- **Alternativas consideradas**: endpoint `POST /kpis/{id}/retry` manual (o spec mantém o endpoint manual de geração já existente — nada a criar); endpoint `GET /kpis/{id}/status` (polling desnecessário — status já vem nas consultas).

## R14 — Intervalo de varredura e carga do agente

- **Decisão**: ticker fixo de 60 s (constante em `service/kpi_agent.go`, documentada), ordenação `data_criacao ASC`, processamento sequencial de todos os elegíveis do ciclo. Sem env var nova.
- **Justificativa**: o spec define a temporalização como detalhe de implementação e não exige SLA (Premissas); 60 s é suficiente para PoC e mantém config re-derivável sem tocar em `config.go`/README de env vars; sequencial respeita Constituição V (CPU da máquina antiga).
- **Alternativas consideradas**: env var `AGENT_SCAN_INTERVAL` (config adicional sem exigência); processar em paralelo com pool limitado (necessidade não demonstrada, risco de CPU).

---

**Resultado Fase 0**: todos os pontos em aberto do Contexto Técnico estão resolvidos; nenhum `NEEDS CLARIFICATION` permanece. Pronto para Fase 1 (design/contratos).
