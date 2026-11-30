# Idea Research: Endpoint de sugestão de tarefas via Ollama para KPIs

- **Slug**: create-task
- **Created**: 2026-11-25
- **Evidence confidence (overall)**: medium

## Users & Demand

- Nenhum registro de demanda no repositório: a busca por "tarefa"/"task" não encontra nenhum conceito de domínio `tarefa` em `models/`, `database/`, `service/`, `handlers/` ou `routes/` — a capacidade é totalmente inédita — [source: grep no repositório (arquivos *.go, scripts/*.sql)] (confidence: high)
- O gatilho (trigger) da ideia não está registrado — não há item de backlog, issue, spec ou nota de usuário que mencione "sugestão de tarefas" — [source: `.backlog`, `specs/001..005`, `docs/`] (confidence: high) → `[NEEDS CLARIFICATION: quem é o consumidor final das tarefas e qual problema ele resolve hoje]`
- Sinal indireto de demanda de ações de IA: o usuário já pautou melhorias de integração com Ollama em 23/11/2026 (BL-0018/0019/0020, `origem: usuario`) — mostra apetite por novas gerações, mas **não** por tarefas — [source: `.backlog` itens BL-0018..BL-0020] (confidence: medium)

## Prior Art

- **Pipeline metas→requisitos via Ollama (features 003 e 004)** — precedente direto de "chamar Ollama para gerar um conjunto de registros a partir de dados do KPI": prompt montado em `service/kpi_service.go` (`promptMetas`, `instrucaoMetas`), resposta parseada (`parseMetasResponse`), persistida em transação e exposta no `GET /kpis/{id}` — [source: `specs/004-kpi-metas-ollama/spec.md`, `service/kpi_service.go`] (confidence: high)
- **Processamento assíncrono por fila (`trabalho_geracao`) + agente singleton** — precedente de chamada que "pode ocorrer em momento diferente da criação do KPI": `POST /kpis` só enfileira; `POST /kpis/{id}/generate-structure` enfileira sob demanda; o agente varre a cada 60 s e processa com claim por KPI, retry e cooldown — [source: `specs/003-kpi-async-processing/spec.md`, `specs/004-kpi-metas-ollama/research.md` R3/R4, `service/kpi_agent.go`] (confidence: high)
- **Anti-duplicidade existente (FR-021)** — `service/dedup.go` (`DedupMetas` por `periodo_referencia`, `DedupRequisitos` por `codigo`) + chaves únicas no DDL (`uq_meta_kpi_periodo`, `uq_requisito_kpi_codigo`) resolvem exatamente o problema "evitar duplicatas" por identidade lógica dentro do KPI — [source: `service/dedup.go`, `scripts/schema.sql`] (confidence: high)
- **Idempotência/rejeição em retry** — Constituição V exige "processing MUST remain idempotent or clearly rejected on retry"; a aplicação já pratica rejeição tipada em `409` (claim ativo, cooldown) — [source: `.specify/memory/constitution.md` Princípio V, `handlers/kpi_handler.go` `GerarEstrutura`] (confidence: high)
- **Não há precedente de "geração única irreversível"** — todos os endpoints de geração atuais permitem rechamada (com `reset*` e dedup); a trava "uma vez criada, não pode chamar de novo" seria um padrão **novo** no projeto — [source: `docs/endpoints.md` §5 `POST /kpis/{id}/generate-structure`] (confidence: high)

## Market & Context

- Alternativa atual: o projeto não tem nenhuma noção de "tarefa" — o consumidor hoje só recebe metas e requisitos no `GET /kpis/{id}`; não há o que copiar internamente — [source: `models/models.go` (`CompleteKPIResponse`), `docs/endpoints.md` §4] (confidence: high)
- Custo de não fazer nada: dependendo do consumidor final, as tarefas seriam derivadas manualmente das metas — `[NEEDS CLARIFICATION: há consumo humano ou de outro sistema dessas tarefas?]` — [ASSUMPTION]
- Concorrência externa não foi pesquisada nesta etapa (nenhuma busca web executada; input era texto colado) — [ASSUMPTION: não avaliado]

## Data & Constraints

- **Latência/custo do Ollama**: pipeline atual mede ~6–10 min por KPI em E2E (llama3.1:8b, 1,46 tok/s) — uma nova chamada de geração adiciona esse ordem de grandeza à latência do novo endpoint — [source: README §Benchmark, `.backlog` BL-0018/BL-0019] (confidence: high)
- **Hardware limitado**: Constituição V proíbe chamadas paralelas ilimitadas (máquina satura 100% de CPU com Ollama) e exige timeout limitado + erro HTTP controlado, nunca request pendurada ou linha parcialmente gravada — [source: `.specify/memory/constitution.md` Princípio V] (confidence: high)
- **Contrato de API documentado**: Princípio I exige shapes em `models/` + validação em `handlers/`; Princípio IV exige atualizar `scripts/postman_collection.json`, `docs/endpoints.md` e `scripts/schema.sql` na mesma mudança — hoje são 5 endpoints / 16 requisições no Postman, sincronismo verificado em 18/11/2026 — [source: constituição I/IV, `docs/endpoints.md` §Sincronia] (confidence: high)
- **Pré-requisito de dados**: o prompt depende da lista de metas do KPI; metas só existem após a etapa META do agente (status `Gerando Metas` → … → `PROCESSADO`), que é assíncrona — [source: `service/kpi_service.go` `promptMetas`, `specs/004` research R4] (confidence: high)
- **DDL**: nova tabela exige alteração idempotente em `scripts/schema.sql` no mesmo commit (Constituição II) e a FK `kpi ON DELETE RESTRICT` do `meta` implica decisões sobre exclusão — [source: constituição II, `scripts/schema.sql`] (confidence: high)
- **Cobertura ≥ 80% e testes red-green** obrigatórios para novo comportamento (Constituição III) — [source: constituição III] (confidence: high)

## Evidence Against the Idea

- **Demanda não demonstrada**: nenhum registro (backlog, spec, issue) sustenta que alguém precise de "tarefas"; a origem e o gatilho são `[NEEDS CLARIFICATION]` — [source: `.backlog`, `specs/`] (confidence: high)
- **Conflito com o padrão existente de idempotência**: o projeto resolve duplicatas com dedup + reprocessamento (FR-021), enquanto a ideia pede trava única por KPI; a trava pode se tornar fonte de trabalho de suporte (KPI travado sem tarefas úteis, sem como regenerar) — [source: `service/dedup.go`, `specs/004` FR-021] (confidence: medium)
- **Risco de latência**: chamada síncrona ao Ollama de 6–10 min em um endpoint HTTP é a pior experiência já medida no projeto; o `WriteTimeout` do servidor foi ajustado justamente porque a geração síncrona matava a conexão — [source: `main.go` (comentário WriteTimeout), README §Benchmark] (confidence: high)
- **Custo de manutenção de contrato**: mais um endpoint implica Postman + docs + DDL + ≥80% de cobertura; o backlog já tem frente aberta de performance do Ollama (BL-0020, P2) antes de adicionar gerações — [source: `.backlog` BL-0020, constituição IV] (confidence: medium)
- **Estado "já criado" precisa viver em algum lugar**: não há coluna/tabela hoje que marque "tarefas geradas"; ou o `kpi.status` é alargado (quebra de contrato de valores) ou nasce outra tabela — custo não dimensionado — [source: `scripts/schema.sql` §kpi, `specs/004` research R2] (confidence: high)

## Gaps & Open Questions

- [NEEDS CLARIFICATION: quem consome as tarefas e qual o ganho observado esperado (origem/trigger da ideia)]
- [NEEDS CLARIFICATION: chamada síncrona ou fila + agente (padrão `trabalho_geracao`) — a Constituição V e a latência medida sugestão fila, mas a ideia não diz]
- [NEEDS CLARIFICATION: comportamento quando as metas ainda não existem (KPI em `CRIADO`/`Gerando Metas`) — 409, 400 ou espera?]
- [NEEDS CLARIFICATION: resposta do Ollama para tarefas (schema JSON), modelo/prompt e política de falha/retry]
- [NEEDS CLARIFICATION: definição de duplicata e identidade lógica da tarefa (chave única equivalente a `uq_meta_kpi_periodo`)]
- [NEEDS CLARIFICATION: semântica da trava única — código de erro em rechamada, e se há "reset" (como existe em `generate-structure`)]
- [NEEDS CLARIFICATION: o que acontece com tarefas se metas forem regeneradas com `resetMetas=true` ou o KPI mudar de status]
- [NEEDS CLARIFICATION: payload do `GET /kpis/{id}` ganha um campo novo (ex.: `tarefas`) — confirmação de que quebra/estende o contrato atual]

## Sources

- Nenhuma URL externa consultada (input era texto colado; nenhum fetch web executado — nada a registrar sob URL Trust Policy).
- Fontes internas (read-only):
  - `intake.md` deste assessment
  - `.specify/memory/constitution.md` (Princípios I–VI)
  - `routes/route.go`, `handlers/kpi_handler.go`, `service/kpi_service.go`, `service/kpi_agent.go`, `service/dedup.go`, `ollama/client.go`, `models/models.go`, `database/db.go`
  - `scripts/schema.sql`, `scripts/postman_collection.json` (referência de sincronismo)
  - `specs/003-kpi-async-processing/`, `specs/004-kpi-metas-ollama/` (spec, research, contracts)
  - `docs/endpoints.md`, `README.md` (§Benchmark), `.backlog` (BL-0018..BL-0020)
