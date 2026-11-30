# Concept: Tarefas acionáveis a partir das metas de um KPI

- **Slug**: create-task
- **Created**: 2026-11-25
- **Recommended option**: Option B — Sugestão de tarefas via Ollama no padrão assíncrono existente (decisão do usuário em 25/11/2026 — ver Decision)

## Options

### Option A — Derivação determinística meta→tarefa (sem IA)
- **Sketch**: Quando o consumidor consulta um KPI que já possui metas processadas, ele também vê uma lista de tarefas: cada meta vira automaticamente uma tarefa, derivada no próprio sistema — sem chamada ao Ollama, sem fila nova e sem latência adicional. A derivação é determinística (a mesma meta produz a mesma tarefa), o que torna duplicatas impossíveis por construção e dispensa qualquer estado de "já gerado" ou trava única: não há o que regenerar. As tarefas são persistidas para que possam ser consultadas junto do KPI e evoluídas no futuro.
- **Appetite**: small (dias)
- **Trade-offs**: Ganhos — menor superfície de todas (tabela nova + campo no detalhe do KPI), latência zero, modo de falha inexistente, duplicatas resolvidas por identidade única em vez de trava, não toca no pipeline assíncrono existente. Sacrifícios — não entrega o valor de "sugestão" por IA da ideia original: as tarefas são triviais (uma por meta), sem enriquecimento de conteúdo; se o consumidor esperar tarefas mais elaboradas, a opção decepciona. Riscos/unknowns — valor real das tarefas 1:1 não validado; escalar para IA depois reutiliza persistência e contrato, mas exige retrabalho parcial.
- **Rabbit holes**: decidir ciclo de vida das tarefas (editar/concluir/atribuir) — pergunta aberta que pode inflar escopo; persistência vs. derivação na leitura; tamanho e semântica do campo novo no payload de detalhe do KPI.

### Option B — Sugestão de tarefas via Ollama no padrão assíncrono existente
- **Sketch**: O consumidor dispara (ou o pipeline enfileira) a geração de tarefas de um KPI; o sistema monta o prompt com as metas, chama o Ollama, persiste as tarefas sugeridas e as devolve na consulta de detalhe do KPI. Segue o padrão já provado no projeto (enqueue + agente singleton, claim por KPI, retry e cooldown) para não pendurar requisição, com dedup por identidade lógica e trava única que impede nova geração após a primeira criação — a visão original da ideia.
- **Appetite**: medium (semanas)
- **Trade-offs**: Ganhos — tarefas enriquecidas pela IA (o valor pedido na ideia), reutiliza prior art direto (features 003/004: prompt, parse, persistência, exposição no GET) e a infraestrutura de fila já existente. Sacrifícios — muito mais superfície (contrato, DDL, testes ≥80%, Postman/docs); o consumidor espera na ordem de 6–10 min; a trava única é um padrão **novo** no projeto (todo endpoint atual permite rechamada), criando risco de suporte (KPI travado sem tarefas úteis, sem regeneração). Riscos/unknowns — demanda não demonstrada; interações com `resetMetas` e exclusão; política de falha do Ollama; semântica da trava em rechamada (409 vs. idempotência).
- **Rabbit holes**: semântica da trava única e eventual "reset"; destino das tarefas quando metas são regeneradas; schema/ciclo de vida da tabela de tarefas; política de falha/retry do Ollama; latência e experiência do consumidor; contrato do `GET` de detalhe (limite/paginação).

### Option C — Validar a demanda antes de construir (fazer nada agora)
- **Sketch**: Nenhum código novo. Registra-se a dúvida no backlog e busca-se ativamente o consumidor final das tarefas e o ganho observado que ele hoje tem (hoje: 100% manual [ASSUMPTION]). Com a resposta, retoma-se a decisão com Opção A ou B — ou encerra-se a ideia se não houver consumidor.
- **Appetite**: small (dias de esforço, mas depende do tempo de resposta do consumidor)
- **Trade-offs**: Ganhos — evita construir sobre demanda não demonstrada (evidência registrada: nenhum backlog, spec ou issue menciona "tarefas"); custo quase zero. Sacrifícios — se a demanda for real, a derivação manual continua até a validação terminar; nenhuma métrica de sucesso é atingida neste ciclo. Riscos/unknowns — consumidor pode não existir ou não ser identificável, adiando a decisão indefinidamente.
- **Rabbit holes**: validação sem critério de parada; ficar preso em `[NEEDS CLARIFICATION]` sem consumidor para responder.

## Recommendation

**Opção A — derivação determinística meta→tarefa (sem IA).**

Motivo: é a menor coisa que resolve integralmente os goals e métricas do `problem.md` — tarefas rastreáveis obtíveis na consulta do KPI (baseline 0 → 1), zero duplicatas por construção, nenhuma requisição pendurada (Constituição V satisfeita trivialmente) e nenhuma regressão do pipeline existente — ao menor appetite (`small`), enquanto o maior risco do projeto (demanda não demonstrada, research.md §Evidence Against the Idea) afeta igualmente as Opções B e C. A Opção B é a escalada natural se a validação indicar que o valor está no enriquecimento por IA: persistência, dedup e o campo no detalhe do KPI são superfície comum reutilizável. Se nenhum consumidor for identificado, o caminho vira a Opção C — nesta ordem, a decisão não se perde: constrói-se barato, mede-se, e só então se decide se vale pagar por IA.

## Decision (25/11/2026)

- **Escopo escolhido**: **Opção B** — sugestão de tarefas via Ollama no padrão assíncrono existente (a análise técnica acima recomenda A; o usuário optou por B, preservando o escopo inicial da ideia).
- **Detalhes de escopo registrados na validação dos assumptions**:
  - **KPI sem metas**: retornar ao chamador que o KPI possui problemas; **não acionar o Ollama com lista vazia de metas** (código de erro exato a especificar).
  - **Não-duplicidade**: pesquisar pela **descrição da tarefa** antes de persistir; existindo tarefa persistida com a mesma descrição, desconsiderar.
  - **Status do KPI**: ao acionar o endpoint de tarefas, antes de enviar a requisição ao Ollama, alterar o status do KPI para `GERANDO_TAREFAS`; após a conclusão do processo, retornar o status para `PROCESSADO`.
- **Próximo passo**: `/speckit.assess.decide slug=create-task` (pesar a Opção B contra o custo de inação com os assumptions validados abaixo).

## Out of Scope (for the recommended option)

- Retornar tarefas no endpoint de lista de KPIs (excluído pela ideia).
- Alterar o comportamento do pipeline existente de geração de metas/requisitos (a Opção B reutiliza a infraestrutura de fila, sem mudar a etapa META).
- Ciclo de vida de tarefas além do snapshot imutável: status, atribuição, conclusão ou edição (validado em 25/11/2026).
- Regeneração/reset de tarefas — a trava única é definitiva (validado em 25/11/2026).
- Derivação determinística meta→tarefa sem IA (Opção A, descartada na decisão).
- Resolver a performance do Ollama (BL-0020, P2).
- Integração com ferramentas externas de gestão de tarefas.

## Assumptions to Validate

Validados pelo usuário em 25/11/2026 (decisão: Opção B):

- [VALIDADO] Existe um consumidor real das tarefas e o ganho observado de tê-las — usuário confirma a demanda.
- [VALIDADO] O consumidor valoriza sugestões enriquecidas pelo Ollama (não uma tradução literal das metas) — substitui o assumption original de derivação 1:1, superado pela escolha da Opção B.
- [VALIDADO] O consumidor aceita tarefas como snapshot imutável, sem ciclo de vida próprio (status, atribuição, conclusão, edição).
- [VALIDADO] O payload do `GET /kpis/{id}` aceita um campo novo sem quebra de contrato inaceitável (Constituição I/IV: Postman, docs e DDL sincronizados).
- [VALIDADO com ajuste] KPI sem metas processadas → **retornar ao chamador que o KPI possui problemas** e **não acionar o Ollama com lista vazia de metas** (código de erro exato a especificar).
- [VALIDADO com ajuste] Não-duplicidade por **descrição da tarefa**: antes de persistir, pesquisar se já existe tarefa persistida com a mesma descrição; se existir, desconsiderar.
- [VALIDADO] Latência assíncrona aceita: o consumidor aceita obter as tarefas via processamento assíncrono (ordem de 6–10 min, padrão `trabalho_geracao` + agente) ou com rejeição tipada enquanto processa.
- [VALIDADO] Trava sem reset aceita: uma vez criadas as tarefas, não há regeneração (padrão novo no projeto).
- [VALIDADO] Orçamento de hardware: uma geração adicional de Ollama por KPI cabe no orçamento da máquina (Constituição V).
