# Decision: Tarefas acionáveis a partir das metas de um KPI

- **Slug**: create-task
- **Decided**: 2026-11-25
- **Verdict**: go
- **Artifacts reviewed**: intake.md | research.md | problem.md | concept.md

## Scorecard

| Criterion | Rating | Justification |
|-----------|--------|---------------|
| Problem validity | adequate | Problema bem articulado (metas não viram tarefas acionáveis, baseline 0) e confirmado como real pelo solicitante em 25/11/2026, mas sem registro externo de demanda (backlog, issue) no repositório — research.md §Evidence Against. |
| Evidence strength | adequate | Prior art e restrições documentados com alta confiança (pipeline metas→Ollama, fila assíncrona, dedup, Constituição V); a demanda era assumption-driven e passou a ser sustentada pela confirmação do stakeholders — não por evidência externa. |
| Value vs. inaction | adequate | Com demanda confirmada, a inação mantém derivação manual sem rastreabilidade e faz o investimento do pipeline de metas parar no "conhecer"; o custo de construção (appetite medium) é contido frente ao ganho. |
| Feasibility / appetite | strong | Opção B `medium` sobre prior art direto (features 003/004, `trabalho_geracao`, `DedupMetas`) com os 9 assumptions validados pelo usuário — nenhum bloqueio técnico identificado. |
| Strategic fit | adequate | Alinha-se à Constituição I–V (contrato, DDL idempotente, cobertura ≥80%, sincronismo de artefatos, processamento assíncrono idempotente) e ao apetite por Ollama do backlog (BL-0018..0020); ressalva: adiciona superfície de contrato antes de a frente de performance (BL-0020, P2) estar resolvida. |
| Risk posture | adequate | Riscos-chave identificados e mitigados: latência → padrão assíncrono; duplicatas → dedup por descrição; trava → validada como definitiva; hardware → orçamento confirmado. Restam riscos em aberto (política de falha do Ollama, interação com `resetMetas`/exclusão, falha no meio do fluxo de status) — de nível de especificação, não de decisão. |

## Verdict & Rationale

**Go.** O problema é real e agora sustentado pela confirmação do stakeholders (demanda), a evidência de viabilidade é forte (prior art de alto confiança em todos os componentes: prompt/parse via Ollama, fila com claim por KPI, dedup com chave única) e existe conceito recomendado e detalhado — a Opção B, com appetite `medium`. Os ratings `adequate` (não `strong`) em problem validity e evidence strength refletem honestamente que a demanda repousa sobre confirmação do solicitante e não sobre registros externos, e que restam unknowns de especificação — nenhum dos quais bloqueia a decisão, pois todos têm direção definida ou são resolvidos na próxima etapa. Os assumptions validados em 25/11/2026 (itens 5 e 6 com ajustes, fluxo `GERANDO_TAREFAS` → `PROCESSADO`) transformaram os principais riscos do concept em decisões registradas. Nenhum `unknown` no scorecard: todos os critérios estão `adequate` ou `strong`.

## If needs-clarification

não aplicável — veredito go.

## If go — Handoff to `/speckit.specify`

- **Problem**: Metas geradas para um KPI não se convertem em tarefas acionáveis dentro do sistema — o consumidor não recebe ações derivadas das metas e hoje depende de derivação manual fora da ferramenta.
- **Chosen approach**: Opção B — sugestão de tarefas via Ollama no padrão assíncrono existente (enqueue + agente singleton, claim por KPI), com trava única por KPI e exposição no `GET` de detalhe do KPI. Decisões de escopo registradas: KPI sem metas → retorna problema ao chamador e não aciona o Ollama com lista vazia; dedup por descrição da tarefa persistida; status `GERANDO_TAREFAS` antes da chamada ao Ollama, volta para `PROCESSADO` ao concluir.
- **In scope**: novo comportamento de geração de tarefas (endpoint de tarefas, persistência em tabela nova, campo no detalhe do KPI), dedup por descrição, fluxo de status do KPI, atualização sincronizada de `scripts/schema.sql`, `docs/endpoints.md` e `scripts/postman_collection.json` (Constituição IV), cobertura ≥80% (III).
- **Out of scope**: tarefas na lista de KPIs; ciclo de vida de tarefas (snapshot imutável); regeneração/reset de tarefas; alterar o pipeline existente de metas/requisitos; performance do Ollama (BL-0020); integrações externas de gestão de tarefas; Opção A (derivação 1:1).
- **Success metrics**: tarefas obtíveis na consulta de detalhe do KPI (baseline 0 → 1); 0 tarefas duplicadas (dedup por descrição); nenhuma requisição pendurada — sempre sucesso ou erro controlado dentro do timeout (Constituição V); cobertura ≥80% do novo comportamento.
- **Open questions — resolvidas em 25/11/2026 (definidas com o usuário)**:
  1. **Prompt/schema/falha do Ollama** — prompt montado no estilo do exemplo fornecido (metas em lista numerada: `1. **título**: descrição`) + instrução de saída em **JSON `{"tarefas":[{"titulo","descricao"}]}`**; política de falha: fila `trabalho_geracao` + retry por cooldown (15 min/24 h) + `OLLAMA_TIMEOUT`; JSON inválido = falha da etapa (precedente `parseMetasResponse`), nenhum HTTP pendurado.
  2. **Código para "KPI possui problemas"** (sem metas / metas em geração) → **409 Conflict** com mensagem PT-BR (não aciona o Ollama com lista vazia).
  3. **Rechamada com trava ativa** → **409 rejeição tipada** (novo erro tipado `ErrTarefasJaGeradas`; Constituição V "clearly rejected on retry", precedente claim/cooldown).
  4. **`resetMetas=true` com tarefas criadas** → **bloquear o reset com 409**; exclusão do KPI → FK `ON DELETE RESTRICT` nas tarefas (padrão `meta`/`requisito_kpi`); tarefas sobrevivem a mudanças de status (snapshot imutável).
  5. **Falha no meio do processo** → KPI **volta para `PROCESSADO`** e o registro em `trabalho_geracao` **não é marcado `CONCLUIDO`** (fica `FALHA` → retry automático por cooldown, independente do status do KPI — confirmado em `ElegivelTrabalho`); **sucesso** → `GERANDO_TAREFAS` → `PROCESSADO`.
  6. **Contrato no `GET /kpis/{id}`** → campo **`tarefas`** com `omitempty` (omitido quando nunca gerado), **sem paginação**, aditivo (não quebra clientes antigos).
  7. **Auth/códigos** → **sem autenticação** (consistente com as 5 rotas atuais, nenhuma middleware); códigos: `400` validação/JSON inválido/ID inválido · `404` KPI inexistente · `409` sem metas / trava ativa / geração em andamento · `500` falha interna · `200` ack enfileirado; falha do Ollama não é HTTP (assíncrona, via status + `ultimo_erro`).
  - **Nomenclatura de status**: mantida `GERANDO_TAREFAS` (decisão do usuário; nota: diverge da convenção de espaços dos status atuais — consumidores devem tratar valor novo no contrato FR-009..012).
  - **Nenhum open question restante**: as 7 perguntas carregadas estão resolvidas; detalhes de implementação (ex.: shape exato do prompt, DDL da tabela `tarefa`, validação do JSON) pertencem a `/speckit.specify`.
