# Especificação da Feature: Geração de Metas e Requisitos via Ollama a partir do Objetivo

**Feature Branch**: `004-kpi-metas-ollama`

**Criado**: 14/11/2026

**Status**: Draft

**Entrada**: Descrição do usuário: "Geração de Metas através do Ollama — o projeto não receberá mais a lista de metas; o usuário envia um campo 'objetivo' com a descrição do objetivo da KPI; novo template do Ollama gera as metas; endpoint de criação renomeado para 'Criar KPI'; endpoint de geração renomeado para 'Gerar Estrutura' com payload id/reset/tipo/objetivo/tecnico/naotecnico e nova tabela de trabalhos que alimenta o agente; processamento sequencial metas→requisitos com novos status 'Gerando Metas'/'Falha Metas'/'Gerando Requisitos'/'Falha Requisitos' e retentativa sensível à etapa; tipo_meta/periodicidade saem da tabela KPI; formula_calculo/unidade_medida_kpi são removidos do projeto; resposta da criação restrita a create_at, id, nome, descricao, status; GET por ID remove kpi_analisado de requisitos_gerados."

*(Texto original do input; ver Clarificações — payload final usa `resetMetas`/`resetRequisitos` independentes, conforme FR-013.)*

## Clarificações

### Sessão 14/11/2026

- Q: `reset=true` apagava metas **e** requisitos — qual(is) tipo(s) a chamada reprocessa? → A: Não haverá um único `reset`; serão **dois resets independentes**: `resetMetas` e `resetRequisitos`, ambos `true|false`, default `false` (resposta custom). Formalizado em FR-013/FR-015.
- Q: O `objetivo` é legível pelo chamador nas consultas de KPI? → A: Sim — exposto no GET por ID **e** na lista (Option A). Formalizado em FR-018.
- Q: Quando `resetMetas=true`/`resetRequisitos=true`, quais campos de criação passam a ser mandatórios? → A: `resetMetas=true` → `objetivo` mandatório; `resetRequisitos=true` → ao menos um de `tecnico|naotecnico` mandatório; com `resetMetas=false` → `objetivo` opcional: se informado, atualiza o KPI com o novo valor; se ausente, o Ollama recebe o mesmo valor gravado no KPI (resposta custom). Formalizado em FR-019/FR-020.
- Q: Como tratar repetição de gerações (ex.: chamadas com resets em false)? → A: **Regra principal** — as gerações do Ollama não devem permitir metas e requisitos **duplicados** (resposta custom). Formalizado em FR-021.

## Cenários de Usuário e Testes *(obrigatório)*

### User Story 1 - Criar KPI com objetivo e processamento automático em sequência (Prioridade: P1)

Como consumidor da API, ao criar um KPI eu informo apenas os dados de identificação (indicador, nome, descrição) e o **objetivo** — uma descrição livre do que a KPI deve alcançar (ex.: limites, prazos e critérios de controle). Não envio mais a lista de metas. A criação é gravada e confirmada imediatamente; em segundo plano, o Ollama primeiro gera as **metas** a partir do objetivo e, somente em caso de sucesso, gera os **requisitos**. Ao final bem-sucedido dos dois processos, o KPI fica com status **PROCESSADO**.

**Por que esta prioridade**: É a mudança central da feature — a entrada deixa de exigir metas prontas e o pipeline automático metas→requisitos passa a ser orquestrado pela IA. Sem ele, nenhum dos demais cenários existe.

**Teste independente**: Criar um KPI enviando apenas objetivo (sem lista de metas) com o serviço de IA saudável e verificar: resposta imediata com os 5 campos exigidos, progresso dos status "Gerando Metas" → "Gerando Requisitos" → "PROCESSADO", metas persistidas coerentes com o objetivo e requisitos persistidos após as metas.

**Cenários de aceitação**:

1. **Given** a API disponível, **When** o cliente envia uma criação de KPI com objetivo e sem lista de metas, **Then** a resposta retorna imediatamente contendo exatamente `created_at`, `id`, `nome`, `descricao` e `status` (nascendo em `CRIADO`), sem aguardar o processamento (FR-003).
2. **Given** um KPI recém-criado, **When** o agente inicia o processamento, **Then** o status transita para "Gerando Metas" enquanto as metas são geradas a partir do objetivo (FR-012).
3. **Given** as metas geradas com sucesso, **When** o agente prossegue, **Then** o status transita para "Gerando Requisitos" e os requisitos são gerados em seguida (FR-009).
4. **Given** metas e requisitos gerados com sucesso, **When** o segundo processo termina, **Then** o status final é **PROCESSADO** e o KPI possui metas e requisitos (FR-011).
5. **Given** falha na geração de metas, **When** o agente trata o erro, **Then** o status torna-se "Falha Metas", o erro é registrado para retentativa, nenhum requisito é gerado e o processo é interrompido (FR-009).
6. **Given** falha na geração de requisitos, **When** o agente trata o erro, **Then** o status torna-se "Falha Requisitos", as metas geradas são preservadas e o erro é registrado para retentativa (FR-010).

---

### User Story 2 - Gerar estrutura sob demanda com reset e parâmetros (Prioridade: P2)

Como consumidor da API, posso chamar o endpoint **Gerar Estrutura** para um KPI já existente, indicando o que quero gerar (`tipo=meta` ou `tipo=requisito`) e se desejo **resetar** cada conjunto de forma independente (`resetMetas`/`resetRequisitos`, default `false`, que **acrescenta** novos registros sem alterar os existentes e **sem duplicar** os já gravados); obrigatoriedade condicional, atualização/reuso de `objetivo` e rejeições seguem **FR-013/FR-019/FR-020**. A requisição é registrada e alimenta o mesmo agente em segundo plano, reutilizando as regras de retentativa e o processamento sequencial metas→requisitos.

**Por que esta prioridade**: Dá controle sob demanda ao chamador (regeneração parâmetrada e limpeza) além do fluxo automático; depende apenas do pipeline existente, mas acrescenta a tabela de trabalhos e a semântica de reset.

**Teste independente**: Criar um KPI, chamar Gerar Estrutura com `tipo=requisito`, `resetRequisitos=true`, `tecnico=4`, `naotecnico=2` e verificar que os requisitos antigos são removidos e novos registros são gerados conforme as quantidades; chamar com os resets em `false` (default) e verificar acréscimo sem perda dos existentes.

**Cenários de aceitação**:

1. **Given** um KPI existente com metas, **When** o cliente chama Gerar Estrutura com `tipo=meta` e `resetMetas=true`, **Then** as metas existentes são removidas e regeneradas a partir do objetivo (FR-015).
2. **Given** um KPI existente com requisitos, **When** o cliente chama Gerar Estrutura com `tipo=requisito` e `resetRequisitos=true`, **Then** os requisitos existentes são removidos e novos são gerados conforme `tecnico`/`naotecnico` (FR-015).
3. **Given** um KPI com registros existentes, **When** o cliente chama Gerar Estrutura com `resetMetas=false` e/ou `resetRequisitos=false` (default), **Then** os registros existentes daquele conjunto permanecem intactos e os novos são acrescentados (FR-015).
4. **Given** uma chamada com `tipo=meta`, **When** o campo `objetivo` é informado, **Then** ele é utilizado como base da geração de metas; campos exclusivos de requisitos (inclusive `resetRequisitos`) não são aplicáveis e sua combinação é rejeitada (FR-013).
5. **Given** uma chamada com `tipo=requisito`, **When** as quantidades `tecnico`/`naotecnico` são informadas, **Then** a geração respeita essas quantidades; `objetivo`/`resetMetas` não são aplicáveis e sua combinação é rejeitada (FR-013).
6. **Given** um KPI sem trabalho em andamento, **When** a requisição é aceita, **Then** ela é registrada na tabela de trabalhos e processada pelo agente segundo as mesmas regras do fluxo automático (sequência, status e retentativa; FR-014).
7. **Given** uma chamada com `tipo=meta` e `resetMetas=true` **sem** `objetivo`, **When** a requisição é recebida, **Then** ela é rejeitada com mensagem clara informando que o objetivo é mandatório nesse caso (FR-019).
8. **Given** uma chamada com `tipo=requisito` e `resetRequisitos=true` **sem** `tecnico` e **sem** `naotecnico`, **When** a requisição é recebida, **Then** ela é rejeitada com mensagem clara exigindo ao menos uma das quantidades (FR-019).
9. **Given** uma chamada com `tipo=meta` e `resetMetas=false`, **When** o `objetivo` é informado, **Then** o KPI é atualizado com o novo valor antes da geração; **When** o `objetivo` não é informado, **Then** o Ollama recebe o mesmo valor gravado no KPI (FR-020).
10. **Given** um KPI que já possui metas e/ou requisitos gravados, **When** o cliente chama Gerar Estrutura repetidamente com resets em `false`, **Then** nenhum registro duplicado é criado — os conjuntos permanecem sem metas/requisitos repetidos (FR-021).

---

### User Story 3 - Acompanhar a etapa de processamento e consultar o KPI (Prioridade: P3)

Como consumidor da API, ao consultar um KPI por ID eu vejo o status detalhado da etapa atual ou final ("Gerando Metas", "Falha Metas", "Gerando Requisitos", "Falha Requisitos", `CRIADO`, `PROCESSADO`), o campo `objetivo` que baseou o processamento, e o resultado de `requisitos_gerados` **sem o elemento `kpi_analisado`**, que é redundante com os dados do próprio KPI na resposta.

**Por que esta prioridade**: Visibilidade da etapa é o que permite ao chamador reagir corretamente (aguardar, reprocessar) e a limpeza da resposta reduz redundância; depende dos status novos existirem.

**Teste independente**: Consultar um KPI em cada estado e verificar que o status reflete a etapa e que `requisitos_gerados` não contém `kpi_analisado`.

**Cenários de aceitação**:

1. **Given** um KPI com status "Falha Requisitos", **When** o cliente consulta por ID, **Then** a resposta expõe o status da etapa falha (metas preservadas; FR-012).
2. **Given** um KPI processado, **When** o cliente consulta por ID, **Then** `requisitos_gerados` contém o conjunto vigente sem o elemento `kpi_analisado` e a resposta expõe o `objetivo` (FR-016/FR-018).
3. **Given** um KPI em processamento, **When** o cliente consulta por ID, **Then** o status indica a etapa em execução ("Gerando Metas" ou "Gerando Requisitos"; FR-012).
4. **Given** um KPI criado antes do processamento, **When** o cliente consulta a lista de KPIs, **Then** o `objetivo` de cada registro é exposto junto dos demais dados (FR-018).

---

### Casos de Borda

- Ollama indisponível, lento ou retornando resposta inválida em **qualquer** das duas etapas → log + atualização do status para a falha daquela etapa + interrupção, reutilizando as regras de retentativa já existentes (cooldown degradação 15 min até 5 tentativas, depois diário).
- O processo cair enquanto o status é "Gerando Metas"/"Gerando Requisitos" → ao reiniciar, esses estados devem ser elegíveis para retomada (não podem deixar o KPI travado indefinidamente).
- `resetMetas=true`/`resetRequisitos=true` para um KPI que nunca processou aquele conjunto (nada a apagar) → processamento segue normalmente.
- Falha na regeneração com `resetMetas=true`/`resetRequisitos=true` → os registros antigos permanecem **intactos** (a remoção só ocorre na mesma transação dos novos INSERTs, após sucesso da geração); status da etapa em falha e retentativa pelas regras existentes.
- Combinação de `resetMetas` com `tipo=requisito` (ou `resetRequisitos` com `tipo=meta`) → rejeitada com mensagem clara (cada reset pertence ao seu tipo).
- `tipo=requisito` para um KPI cujas metas ainda não foram geradas com sucesso → rejeitado (a sequência exige sucesso da etapa de metas antes dos requisitos).
- Nova chamada a Gerar Estrutura enquanto uma etapa já está **em execução** para o mesmo KPI **ou enquanto existe trabalho do mesmo KPI aguardando cooldown de retentativa** → conflito rejeitado com mensagem amigável (**409**, reuso da coordenação existente).
- Gerar Estrutura para `id` inexistente ou não numérico → rejeição com mensagem clara (não numérico → 400 `"ID inválido"`; inexistente → 404).
- `tecnico`/`naotecnico` ausentes na geração automática (criação do KPI não informa quantidades) → o próprio modelo decide o conjunto de requisitos.
- Criação com `objetivo` vazio, `resetMetas=true` sem `objetivo` ou `resetRequisitos=true` sem `tecnico`/`naotecnico` → rejeição conforme FR-001/FR-019.
- `resetMetas=false` com `objetivo` informado → o KPI é atualizado com o novo valor; sem `objetivo` → reuso do valor gravado no KPI.
- Chamadas repetidas de geração com resets em `false` → **regra principal**: nenhum meta/requisito duplicado pode ser gravado (mesmo registro não se repete dentro do conjunto do KPI).
- Ollama devolve metas ou requisitos repetidos na mesma resposta → duplicatas descartadas na persistência (a geração não resulta em registros duplicados).
- `tipo=meta` em chamada manual sem `tipo_meta`/`periodicidade` (payload não os prevê) → a geração segue normalmente com o `objetivo`; os campos são usados apenas como contexto quando presentes no snapshot do trabalho.
- Dois trabalhos distintos (ex.: `tipo=meta` e `tipo=requisito`) na fila para o mesmo KPI → execução respeita a ordem metas→requisitos.
- Falha ao gravar a criação do KPI (indicador inexistente, erro de persistência) → erro amigável imediato; **KPI e trabalhos são gravados na mesma transação** (rollback atômico: nenhum trabalho é gravado se o KPI falha e nunca fica um KPI `CRIADO` sem trabalhos); a notificação ao agente é best-effort — a varredura do ticker recupera trabalhos `PENDENTE` não notificados.

## Requisitos *(obrigatório)*

### Requisitos Funcionais

- **FR-001**: O endpoint de criação MUST aceitar o campo `objetivo` (descrição livre do objetivo da KPI) como **obrigatório e não-vazio** (ausente ou vazio → rejeição com mensagem clara em PT-BR) e MUST NÃO mais aceitar a lista de `metas`.
- **FR-002**: O endpoint de criação MUST ser renomeado e documentado como **Criar KPI** (sem a remissão a "com Metas").
- **FR-003**: A resposta de criação MUST conter **apenas**: `created_at`, `id`, `nome`, `descricao`, `status`.
- **FR-004**: A criação MUST gravar o KPI e retornar sucesso ou falha imediatamente, sem aguardar nenhum processamento de IA (comportamento já vigente preservado).
- **FR-005**: Após gravado com sucesso, a criação MUST agendar automaticamente o processamento completo: primeiro as **metas** e, em caso de sucesso, os **requisitos**.
- **FR-006**: O sistema MUST prover um **novo serviço de criação de metas** que gera a lista de metas a partir do `objetivo`, usando um **template do Ollama** desenhado para receber o objetivo e devolver as metas (com valores, períodos e demais atributos coerentes com o objetivo). O prompt MUST ser montado a partir do `objetivo` e, quando disponíveis no snapshot do trabalho META, de `tipo_meta`/`periodicidade` como contexto adicional; em regeneração manual sem esses valores, o modelo baseia-se apenas no `objetivo`.
- **FR-007**: `tipo_meta` e `periodicidade` MUST continuar sendo informações de entrada da criação, porém registradas **dentro do processo de metas** (novo) — MUST NÃO existir na tabela de KPI. Na criação, são gravados **como snapshot no Trabalho de Geração da etapa de metas** e não são persistidos em nenhuma outra tabela.
- **FR-008**: `formula_calculo` e `unidade_medida_kpi` MUST ser **removidos do projeto** (código e banco de dados) — não são mais necessários.
- **FR-009**: Os dois processos do Ollama MUST acontecer **em sequência**: metas primeiro; sucesso → requisitos; falha em metas → log, atualização da base e **interrupção do processo** (requisitos não rodam), reutilizando as regras de retentativa existentes.
- **FR-010**: Falha na geração de requisitos MUST resultar em log, atualização da base e interrupção, **preservando as metas** já geradas, também sob as regras de retentativa existentes.
- **FR-011**: Somente com sucesso **dos dois** processos o status do KPI MUST tornar-se **PROCESSADO**.
- **FR-012**: O sistema MUST ter os status novos, além de `CRIADO` e `PROCESSADO`: **"Gerando Metas"** (etapa de metas em execução), **"Falha Metas"** (falha na etapa de metas), **"Gerando Requisitos"** (etapa de requisitos em execução) e **"Falha Requisitos"** (falha na etapa de requisitos).
- **FR-013**: O endpoint de geração MUST ser renomeado para **Gerar Estrutura** e MUST aceitar o payload: `id` (KPI), `tipo` (`meta|requisito`), `resetMetas` (`true|false`, default `false`, válido **apenas** para `tipo=meta`), `resetRequisitos` (`true|false`, default `false`, válido **apenas** para `tipo=requisito`), `objetivo` (existe **apenas** para `tipo=meta`), `tecnico` (existe **apenas** para `tipo=requisito`), `naotecnico` (existe **apenas** para `tipo=requisito`); combinações fora do escopo do `tipo` MUST serem rejeitadas com mensagem clara. O `id` da rota é o **identificador usado pelo servidor**; o corpo MUST conter `id` **idêntico** ao da rota (compatibilidade de contrato) — corpo sem `id` ou com `id` divergente MUST ser rejeitado com mensagem clara. A resposta de sucesso MUST conter **apenas**: `success`, `message`, `trabalho_id`, `kpi_id`, `tipo`, `status`; violações de entrada MUST retornar **400** com mensagem PT-BR, KPI inexistente **404**, trabalho em execução ou em cooldown **409**.
- **FR-014**: O sistema MUST manter uma **tabela de trabalhos** (**`trabalho_geracao`**) que registra as requisições de geração (origem: criação automática ou chamada a Gerar Estrutura) e **alimenta o agente do Ollama** com os registros a serem processados.
- **FR-015**: O sistema MUST suportar **dois resets independentes**: `resetMetas=true` → remover da base todas as metas existentes do KPI e regenerá-las pelo Ollama; `resetRequisitos=true` → remover todos os requisitos existentes do KPI e regenerá-los; com os resets em `false` (default), o sistema MUST acrescentar novos registros **sem alterar** os existentes do conjunto.
- **FR-016**: A consulta de KPI por ID MUST manter o elemento `requisitos_gerados`, mas **remover `kpi_analisado`** dele (redundante com o elemento do KPI na própria resposta).
- **FR-017**: O fluxo de reexecução/retentativa MUST ser **sensível aos status novos**: "Falha Metas" → reprocessa apenas metas (e prossegue para requisitos em caso de sucesso); "Falha Requisitos" → reprocessa apenas requisitos (metas preservadas); "Gerando *" → elegível para retomada após interrupção.
- **FR-018**: As consultas de KPI (lista e por ID) MUST expor o campo `objetivo` ao chamador.
- **FR-019**: As gerações MUST aplicar obrigatoriedade condicional: com `resetMetas=true`, `objetivo` é **mandatório**; com `resetRequisitos=true`, **ao menos um** entre `tecnico` e `naotecnico` é mandatório; violações MUST serem rejeitadas com mensagem clara.
- **FR-020**: Em Gerar Estrutura com `tipo=meta` e `resetMetas=false`, o `objetivo` é **opcional**: se informado, o sistema MUST atualizar o KPI com o novo valor antes da geração; se ausente, MUST enviar ao Ollama o mesmo valor gravado no KPI.
- **FR-021**: **Regra principal de anti-duplicidade**: as gerações do Ollama MUST NÃO permitir metas e requisitos duplicados — **identidade: metas = mesmo `(ano, periodo_referencia)` dentro do KPI; requisitos = mesmo `codigo` dentro do KPI** — registros repetidos (mesmo item já existente no conjunto do KPI, inclusive oriundos da mesma resposta do modelo) MUST serem impedidos na persistência, preservando conjuntos sem duplicatas tanto no fluxo automático quanto em chamadas repetidas com resets em `false`.
- **FR-022**: **Coerência de datas entre KPI, metas e requisitos**: em qualquer geração de metas (automática na criação ou via Gerar Estrutura), o `ano` de cada meta MUST ser o ano de `kpi.data_criacao` no fuso `America/Sao_Paulo` — determinístico, independente do modelo; `periodo_referencia` no formato `AAAA-MM` MUST ter o prefixo de ano realinhado para o mesmo ano de criação (ex.: `2023-07` → `2026-07`); metas existentes cujo `ano` difira do ano de criação MUST serem descartadas no merge com `resetMetas=false` (não preservadas). Requisitos: `data_criacao` MUST refletir o instante da geração (INSERT com `NOW()`), coerente com o KPI criado/posteriormente gerado.

### Entidades-chave *(include if feature involves data)*

- **KPI**: Indicador de desempenho cadastrado pelo usuário. Atributos de entrada: indicador de referência, nome, descrição, `objetivo`, `tipo_meta`, `periodicidade`. Perde `formula_calculo` e `unidade_medida_kpi`; `tipo_meta`/`periodicidade` deixam de ser atributos de armazenamento do KPI. Status acompanha a etapa: `CRIADO`, "Gerando Metas", "Falha Metas", "Gerando Requisitos", "Falha Requisitos", `PROCESSADO`.
- **Meta**: Unidade de meta gerada pela IA a partir do `objetivo` (valores, período/ano e demais atributos). Antes enviada pelo usuário; agora produzida pelo serviço de metas.
- **Requisito**: Requisito técnico ou não funcional gerado pela IA, existente hoje, agora também com quantidades desejadas informáveis (`tecnico`/`naotecnico`) e comportamento de acréscimo quando `resetRequisitos=false`.
- **Trabalho de Geração** (novo; tabela `trabalho_geracao`): Registro que alimenta o agente — a qual KPI processar, qual etapa/tipo, parâmetros (`objetivo`, quantidades) e preferência de reset; origem: criação automática ou Gerar Estrutura.
- **Objetivo**: Descrição livre do que a KPI deve alcançar (limites, prazos, critérios), entrada obrigatória da criação e base da geração de metas.

## Critérios de Sucesso *(obrigatório)*

### Resultados mensuráveis

- **SC-001**: O cliente que cria um KPI recebe a resposta **sem esperar** nenhum processamento de IA — a criação é confirmada mesmo com o Ollama lento ou indisponível.
- **SC-002**: Com o Ollama saudável, **100%** dos KPIs criados com objetivo atingem `PROCESSADO` contendo metas **e** requisitos, nessa ordem.
- **SC-003**: Em falha de metas, **0** requisitos são gerados; após retentativa bem-sucedida, o KPI completa as duas etapas sem intervenção manual.
- **SC-004**: Em falha de requisitos, **100%** das metas geradas permanecem intactas e a retentativa reprocessa **somente** a etapa de requisitos.
- **SC-005**: Após Gerar Estrutura com `resetMetas=true`, **nenhuma** meta antiga permanece na base do KPI; as novas metas são criadas (idem `resetRequisitos=true` para requisitos). Falha na regeneração preserva os registros antigos.
- **SC-006**: Após Gerar Estrutura com resets em `false` (default), **100%** dos registros existentes do conjunto permanecem inalterados e os novos são acrescentados.
- **SC-007**: A resposta de criação contém **exatamente** os 5 campos especificados — nenhum outro.
- **SC-008**: A consulta por ID **nunca** retorna `kpi_analisado` dentro de `requisitos_gerados`.
- **SC-009**: Em qualquer momento, o status consultado identifica a **etapa** correta (metas vs. requisitos) e permite ao chamador distinguir aguardando, em falha ou concluído.
- **SC-010**: Após qualquer sequência de gerações (automáticas, repetidas ou com resets em `false`), existe **0** registro duplicado de metas ou requisitos em cada KPI.
- **SC-011**: **100%** das chamadas que violam a obrigatoriedade condicional (`resetMetas=true` sem `objetivo`; `resetRequisitos=true` sem nenhuma quantidade) são rejeitadas com mensagem clara — nenhuma é processada.
- **SC-012**: Com `resetMetas=false`, **100%** das chamadas que informam `objetivo` refletem o novo valor no KPI (visível nas consultas) e as que omitem usam o valor pré-gravado.
- **SC-013**: **100%** das metas gravadas de um KPI têm `ano` igual ao ano de criação do KPI (fuso SP) e `periodo_referencia` (quando `AAAA-MM`) no mesmo ano — nunca um KPI criado em 2026 com metas de 2023 (FR-022).

## Premissas

- O indicador de referência continua obrigatório na criação; indicador inexistente ou erro de persistência → rejeição imediata com mensagem amigável (comportamento atual preservado) e nenhum trabalho enfileirado.
- O `objetivo` é persistido junto ao KPI para que retentativas automáticas e o serviço de metas possam utilizá-lo sem nova chamada do usuário.
- O nome do campo de data na resposta é o já existente `created_at` (o "create_at" do texto é interpretado como typo do campo corrente, formatado no padrão PT-BR).
- A criação agenda o pipeline completo (metas e depois requisitos); sem quantidades informadas (caso `resetRequisitos=false`), o próprio modelo decide o conjunto de requisitos a gerar.
- O status genérico de falha é substituído pelos status específicos de etapa ("Falha Metas"/"Falha Requisitos") — falhas de processamento ocorrem apenas nessas duas etapas.
- A mesma tabela de trabalhos alimenta o agente independente da origem (criação automática ou Gerar Estrutura); a coordenação contra processamento concorrente reusa a estratégia atual (claim por KPI).
- As regras de retentativa existentes (cooldown com degradação: 15 min até 5 tentativas, depois diário) são reaproveitadas sem alteração de política.
- Alterações de estrutura de dados seguem a prática já adotada no projeto (scripts idempotentes reexecutáveis); dados de exemplo atuais podem ser descartados (mesma prática da feature anterior).
- API permanece sem autenticação (PoC/local), como já decidido em features anteriores.
- Escopo de interface: `GET /kpis` (lista) e demais endpoints não mencionados permanecem inalterados, salvo o que for decorrência direta dos status novos e da remoção de campos.
