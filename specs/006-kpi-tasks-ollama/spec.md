# Especificação da Feature: Sugestão de Tarefas via Ollama a partir das Metas do KPI

**Feature Branch**: `006-kpi-tasks-ollama`

**Criado**: 25/11/2026

**Status**: Draft

**Entrada**: Descrição do usuário: "Endpoint de tarefas para KPIs: ao ser acionado para um KPI com metas processadas, o sistema envia a lista de metas ao Ollama e persiste as tarefas sugeridas (título + descrição), que passam a ser devolvidas na consulta de detalhe do KPI (não na lista de KPIs); trava única impede nova chamada após a criação, dedup por descrição evita tarefas repetidas, status do KPI transita GERANDO_TAREFAS → PROCESSADO, KPI sem metas retorna problema ao chamador sem acionar o Ollama."

*(Input vazio na invocação — descrição derivada do handoff do assessment `create-task` (`.specify/assessments/create-task/decision.md`, verdict GO de 25/11/2026).)*

## Clarificações

### Sessão 25/11/2026

- Q: Qual o formato de saída esperado do Ollama para as tarefas? → A: **JSON estrito** `{"tarefas":[{"titulo":"...","descricao":"..."}]}`, instruído no prompt; o prompt é montado no estilo do exemplo fornecido (metas em lista numerada: `1. **título**: descrição`). Formalizado em FR-005/FR-006.
- Q: Qual o código HTTP para "KPI possui problemas" (sem metas / metas em geração)? → A: **409 Conflict** com mensagem PT-BR; o Ollama **nunca** é acionado com lista vazia de metas. Formalizado em FR-002.
- Q: Comportamento em rechamada com a trava ativa (tarefas já criadas)? → A: **409 rejeição tipada** (Constituição V — "clearly rejected on retry"). Formalizado em FR-009.
- Q: O que acontece com as tarefas criadas quando o KPI passa por `resetMetas=true`? → A: **bloquear o reset com 409**; tarefas são snapshot imutável e sobrevivem a mudanças de status; exclusão do KPI permanece bloqueada enquanto houver tarefas. Formalizado em FR-012.
- Q: Qual o status quando a geração falha no meio? → A: KPI **volta para `PROCESSADO`** e o registro na fila de trabalhos **não é concluído** (fica disponível para retentativa por cooldown); sucesso → `GERANDO_TAREFAS` → `PROCESSADO`. Formalizado em FR-003/FR-010.
- Q: Nomenclatura dos novos valores de status? → A: mantido **`GERANDO_TAREFAS`** (decisão do usuário; diverge da convenção de espaços dos status atuais — valor novo no contrato de status).
- Q: Contrato do campo de tarefas na consulta por ID? → A: campo **`tarefas`**, omitido quando nunca gerado, **sem paginação**, aditivo (não quebra clientes antigos). Formalizado em FR-011.
- Q: Autenticação e códigos de erro? → A: **sem autenticação** (consistente com os endpoints atuais); códigos: 400 validação/ID inválido, 404 KPI inexistente, 409 sem metas/trava/em geração, 500 falha interna, 200 ack. Formalizado em FR-013.
- Q: Como o consumidor descobre que a geração de tarefas falhou, se o status volta para `PROCESSADO`? → A: Expor o motivo da falha na consulta do KPI pelo campo **`erro_processamento`** já existente (coluna `ultimo_erro`; presente apenas quando houver; precedente da feature 004). Formalizado em FR-010.
- Q: Qual a URL do endpoint que aciona a geração de tarefas? → A: **`POST /api/v1/kpis/{id}/generate-tasks`** (mesmo padrão da rota existente `generate-structure`, sob o subrouter `/api/v1`). Formalizado em FR-001.
- Q: O que acontece ao acionar a geração enquanto a anterior ainda está no período de espera de retentativa (cooldown)? → A: **409** com mensagem de tentativa em espera — mesmo comportamento do endpoint de geração existente; cooldown = espera da **etapa de tarefas** (`TAREFA`). Formalizado em FR-013.
- Q: Se o Ollama concluir com sucesso mas sugerir zero tarefas, a trava engata? → A: **Não** — a trava engata somente após persistir **ao menos uma tarefa**; 0 tarefas libera nova tentativa. Formalizado em FR-009.
- Q: A tarefa deve manter vínculo com a meta de origem ou é lista plana? → A: **Lista plana por KPI** — sem vínculo individual tarefa→meta; metas e tarefas aparecem juntas na consulta por ID (correlação pelo consumidor). Formalizado em FR-007.

## Cenários de Usuário e Testes *(obrigatório)*

### User Story 1 - Gerar tarefas de um KPI sob demanda (Prioridade: P1)

Como consumidor da API, eu aciono a geração de tarefas de um KPI já existente (recebendo confirmação imediata) para que, em segundo plano, a lista de metas desse KPI seja enviada ao Ollama e as tarefas sugeridas — cada uma com título e descrição — sejam persistidas sem duplicatas. Durante o processo o KPI exibe o status `GERANDO_TAREFAS` e, ao concluir, volta para `PROCESSADO`. Só é possível gerar tarefas para um KPI que possui metas; se ele não tem metas ou já tem tarefas, a chamada é rejeitada com clareza.

**Por que esta prioridade**: É o núcleo da feature — sem a geração sob demanda não existem tarefas para consultar nem proteções a exercer; todos os demais cenários dependem dela.

**Teste independente**: Criar um KPI, processá-lo até possuir metas, acionar a geração de tarefas e verificar: resposta imediata de confirmação, status `GERANDO_TAREFAS` durante o processamento, volta para `PROCESSADO` ao final e tarefas (título + descrição) disponíveis na consulta por ID.

**Cenários de aceitação**:

1. **Given** um KPI processado com metas, **When** o cliente aciona a geração de tarefas, **Then** a resposta é imediata (confirmação do registro) e o status do KPI transita para `GERANDO_TAREFAS` antes da chamada ao Ollama (FR-001/FR-003/FR-004).
2. **Given** o Ollama devolvendo tarefas válidas, **When** a geração conclui com sucesso, **Then** as tarefas são persistidas, o status do KPI volta para `PROCESSADO` e as tarefas aparecem na consulta por ID (FR-003/FR-007).
3. **Given** um KPI sem metas (nunca processado, em geração de metas ou com falha de metas), **When** o cliente aciona a geração de tarefas, **Then** a resposta é **409** com mensagem PT-BR informando que o KPI possui problemas e **nenhuma** chamada ao Ollama é feita com lista vazia (FR-002).
4. **Given** um KPI que já possui tarefas criadas, **When** o cliente aciona a geração novamente, **Then** a resposta é **409** com rejeição tipada (trava única) e nada é gerado (FR-009).
5. **Given** uma resposta do Ollama que contém tarefa cuja **descrição já existe** para o KPI (inclusive repetida na própria resposta), **When** a persistência ocorre, **Then** a tarefa repetida é **descartada** e só a primeira é gravada (FR-008).
6. **Given** falha do Ollama ou resposta inválida, **When** a etapa é tratada, **Then** o status do KPI volta para `PROCESSADO`, o registro na fila não é concluído (retentativa por cooldown), **zero** tarefas parciais são gravadas e nenhum HTTP fica pendurado (FR-006/FR-010).

---

### User Story 2 - Consultar as tarefas junto do KPI (Prioridade: P2)

Como consumidor da API, ao consultar um KPI por ID eu recebo também a lista de tarefas sugeridas para ele, quando existirem; quando o KPI nunca gerou tarefas, o campo não aparece na resposta. A lista de KPIs permanece exatamente como hoje, sem tarefas.

**Por que esta prioridade**: É por aqui que o consumidor obtém o valor (tarefas acionáveis junto do KPI); depende da P1 existir, mas é um acréscimo de leitura isolado e de baixa superfície.

**Teste independente**: Consultar por ID um KPI com tarefas e verificar o campo presente e correto; consultar um KPI sem tarefas e verificar o campo ausente; consultar a lista e verificar que nada mudou.

**Cenários de aceitação**:

1. **Given** um KPI com tarefas geradas, **When** o cliente consulta por ID, **Then** a resposta contém o campo `tarefas` com título e descrição de cada tarefa, sem paginação (FR-011).
2. **Given** um KPI que nunca gerou tarefas, **When** o cliente consulta por ID, **Then** o campo `tarefas` é omitido da resposta (FR-011).
3. **Given** qualquer conjunto de KPIs, **When** o cliente consulta a lista, **Then** a resposta da lista é **inalterada** — nenhuma tarefa é retornada nela (FR-011).
4. **Given** um cliente que consome a consulta por ID atual, **When** a resposta passa a incluir `tarefas`, **Then** o consumo anterior continua funcionando sem quebra (campo aditivo) (FR-011).

---

### User Story 3 - Proteger as tarefas contra regeneração e reprocessamento (Prioridade: P3)

Como consumidor da API, eu sei que as tarefas são definitivas: elas não podem ser geradas duas vezes, não são afetadas por reprocessamentos de metas (que são bloqueados enquanto houver tarefas) e permanecem disponíveis mesmo quando o KPI muda de status. Chamadas concorrentes ou em etapa errada recebem rejeição clara, nunca dados corrompidos.

**Por que esta prioridade**: É a garantia de integridade que evita suporte e perda de dados; pressupõe a P1 (tarefas existentes) para ser exercitada, mas seus caminhos são testáveis de forma isolada.

**Teste independente**: Gerar tarefas para um KPI e verificar que: nova geração → 409, `resetMetas` → 409 (metas e tarefas intactas), tentativa de exclusão do KPI → rejeição, e que o campo `tarefas` continua íntegro após mudanças de status.

**Cenários de aceitação**:

1. **Given** um KPI com tarefas, **When** o cliente solicita reset de metas, **Then** a solicitação é rejeitada com **409** e nem as metas nem as tarefas são alteradas (FR-012).
2. **Given** um KPI com tarefas, **When** tenta-se excluir o KPI, **Then** a exclusão é rejeitada (integridade referencial preservada) (FR-012).
3. **Given** um KPI com tarefas em qualquer status, **When** o KPI passa por mudanças de status (ex.: nova geração de requisitos), **Then** as tarefas permanecem intactas — são snapshot imutável (FR-007/FR-012).
4. **Given** um KPI com a etapa de tarefas em execução (após `IniciarEtapa`), **When** o cliente consulta o KPI ou aciona outra geração, **Then** a consulta reflete `GERANDO_TAREFAS` e a chamada concorrente é rejeitada com **409** — nunca duas gerações simultâneas para o mesmo KPI (FR-003/FR-012/FR-013).

---

### Casos de Borda

- Ollama indisponível, lento ou CPU-saturado → retentativa pela fila existente com cooldown (15 min até 5 tentativas, depois diária); nenhum HTTP pendurado; nenhum dado parcial gravado.
- Ollama devolve JSON inválido ou sem os campos `titulo`/`descricao` → falha da etapa (tratada como falha de geração), sem persistir nada.
- Ollama devolve tarefas repetidas na mesma resposta → duplicatas descartadas na persistência (dedup por descrição).
- Processo cai enquanto o status é `GERANDO_TAREFAS` → o registro interrompido é re-enfileirado na reinicialização (retomada) e a geração completa sem intervenção manual; o KPI nunca fica preso em `GERANDO_TAREFAS`.
- Duas chamadas simultâneas à geração de tarefas do mesmo KPI → apenas uma prossegue; a outra recebe 409.
- Ollama conclui com sucesso mas devolve **lista vazia de tarefas** → 0 tarefas persistidas, trava **não** engata e nenhuma falha é registrada; o consumidor pode acionar nova tentativa.
- Chamada à geração de tarefas durante qualquer outra geração em andamento para o mesmo KPI (metas/requisitos) → 409 (coordenação existente por KPI) *(FR-013)*.
- Chamada à geração enquanto a tentativa anterior está em espera de retentativa da etapa de tarefas (cooldown) → 409, mesmo padrão do endpoint de geração existente *(FR-013; Clarificação 25/11)*.
- KPI com falha de requisitos mas com metas presentes → geração de tarefas permitida (a pré-condição é lista de metas não vazia e nenhuma geração em andamento).
- KPI `CRIADO`, "Gerando Metas" ou "Falha Metas" → 409 "KPI possui problemas" (sem metas), Ollama não é acionado.
- ID não numérico → 400 "ID inválido"; ID inexistente → 404.
- Falha de persistência durante a gravação das tarefas → rollback atômico: ou todas as tarefas da etapa são gravadas ou nenhuma.
- Exclusão/reset tentados enquanto `GERANDO_TAREFAS` → 409 (etapa em andamento) *(FR-012)*.

## Requisitos *(obrigatório)*

### Requisitos Funcionais

- **FR-001**: O sistema MUST dispor de um novo comportamento de **geração de tarefas** acionado pela rota **`POST /api/v1/kpis/{id}/generate-tasks`** (apenas o ID do KPI como parâmetro — nenhum corpo de requisição), documentado como **Gerar Tarefas**, com resposta de sucesso no padrão do ack já existente (`success`, `message`, `trabalho_id`, `kpi_id`, `status`).
- **FR-002**: A geração MUST exigir **lista de metas não vazia** para o KPI: sem metas (KPI `CRIADO`, "Gerando Metas" ou "Falha Metas") → **409** com mensagem PT-BR informando que o KPI possui problemas, e o Ollama MUST NÃO ser acionado com lista vazia.
- **FR-003**: Ao aceitar a chamada, o sistema MUST alterar o status do KPI para **`GERANDO_TAREFAS`** antes de enviar a requisição ao Ollama e, ao concluir o processo com sucesso, MUST retornar o status para **`PROCESSADO`**. `GERANDO_TAREFAS` é (re)projeto por `IniciarEtapa` no início da execução da etapa; entre o aceite e esse início, a fila única pode executar outra etapa do mesmo KPI e projetar transitoriamente seu próprio status (integridade preservada pelo claim por KPI).
- **FR-004**: A chamada MUST ser **assíncrona**: resposta de confirmação imediata, processamento em segundo plano pela mesma fila/agente de geração já existente — a requisição HTTP MUST NUNCA aguardar o Ollama nem ficar pendurada. Enquanto existir trabalho `META` aberto para o mesmo KPI, a etapa `TAREFA` MUST aguardar na fila (sem chamada ao Ollama); trabalho `REQUISITO` aberto NÃO bloqueia a etapa.
- **FR-005**: O prompt enviado ao Ollama MUST ser montado a partir da **lista de metas do KPI** no estilo definido pelo usuário (metas em lista numerada com título em negrito e descrição) e MUST instruir a saída em **JSON** `{"tarefas":[{"titulo":"...","descricao":"..."}]}`.
- **FR-006**: A resposta do Ollama MUST ser validada como JSON estrito contendo, ao menos, `titulo` e `descricao` em cada tarefa; resposta inválida MUST resultar em falha da etapa (retentativa pelas regras existentes de cooldown) com **zero** tarefas parciais persistidas.
- **FR-007**: O sistema MUST persistir as tarefas sugeridas como nova entidade **Tarefa**, vinculada ao KPI, com título, descrição e data de criação, comportando-se como **snapshot imutável** — sem ciclo de vida próprio (sem status, atribuição ou conclusão). As tarefas MUST formar uma **lista plana por KPI**, sem vínculo individual com metas de origem.
- **FR-008**: **Anti-duplicidade por descrição**: antes de persistir, o sistema MUST verificar se já existe tarefa daquele KPI com a **mesma descrição**; existindo (inclusive repetida na própria resposta do modelo), a tarefa MUST ser descartada.
- **FR-009**: **Trava única**: uma vez criadas tarefas para um KPI, nova chamada à geração MUST ser rejeitada com **409** e mensagem tipada em PT-BR (rejeição clara em retry, conforme governança do projeto); a trava MUST engatar **somente após persistir ao menos uma tarefa** — resposta concluída com **zero tarefas NÃO** engata a trava (nova tentativa liberada).
- **FR-010**: Em falha no meio do processo, o status do KPI MUST voltar para **`PROCESSADO`** e o registro na fila de trabalhos MUST NÃO ser concluído (permanece elegível para retentativa por cooldown); a retentativa bem-sucedida MUST redefinir `GERANDO_TAREFAS` e concluir em `PROCESSADO`. O motivo da falha MUST ser exposto ao consumidor na consulta do KPI pelo campo **`erro_processamento`** já existente (coluna `kpi.ultimo_erro`, precedente da feature 004; presente apenas quando houver).
- **FR-011**: A consulta de KPI por ID MUST expor o campo **`tarefas`** quando existirem tarefas, MUST omiti-lo quando o KPI nunca gerou tarefas, MUST retornar a lista completa **sem paginação**, e a consulta de lista de KPIs MUST permanecer **inalterada** (nenhuma tarefa); o campo MUST ser aditivo (consumidores atuais continuam válidos).
- **FR-012**: **Proteções**: `resetMetas=true` para um KPI com tarefas MUST ser rejeitado com **409** (metas e tarefas intactas); a exclusão do KPI MUST permanecer bloqueada enquanto existirem tarefas (integridade referencial); tarefas MUST sobreviver a quaisquer mudanças de status do KPI; `generate-structure` (qualquer tipo) para um KPI em `GERANDO_TAREFAS` MUST ser rejeitado com **409** — verificação por `status`, não apenas por claim (janela entre o aceite e a retirada do trabalho pelo agente).
- **FR-013**: O contrato de erros MUST seguir: **400** validação/ID inválido, **404** KPI inexistente, **409** sem metas / trava ativa / geração em andamento para o mesmo KPI / cooldown de retentativa da **etapa de tarefas** (trabalho `TAREFA` em `FALHA` aguardando — cooldown de `META`/`REQUISITO` não gera 409 neste endpoint), **500** falha interna, **200** na confirmação aceita; mensagens em PT-BR. A API MUST permanecer **sem autenticação** (consistente com os endpoints atuais).
- **FR-014**: Os valores novos de contrato (`GERANDO_TAREFAS`, campo `tarefas`, códigos 409) MUST ser refletidos na documentação de endpoints e na coleção de requisições do projeto na mesma mudança (governança de sincronismo de artefatos).

### Entidades-chave *(include if feature involves data)*

- **Tarefa** *(nova)*: Ação sugerida pela IA a partir das metas de um KPI. Atributos: título, descrição, data de criação, vínculo com o KPI. Imutável (sem ciclo de vida); única por descrição dentro do KPI; **sem vínculo individual com metas** (lista plana por KPI — correlação com as metas na mesma consulta).
- **KPI**: Ganha o status transitório `GERANDO_TAREFAS` e passa a expor as tarefas na consulta por ID. Pré-condição de geração de tarefas: possuir metas.
- **Meta**: Passa a ser a **entrada** da geração de tarefas (a lista de metas é o que alimenta o prompt).
- **Trabalho de Geração** *(existente)*: Ganha uma nova etapa (tarefas) alimentando o mesmo agente, com as mesmas regras de retentativa e coordenação por KPI já vigentes.

## Critérios de Sucesso *(obrigatório)*

### Resultados mensuráveis

- **SC-001**: O cliente que aciona a geração de tarefas recebe a resposta **sem esperar** o processamento de IA — a confirmação acontece mesmo com o Ollama lento ou indisponível.
- **SC-002**: Com o serviço de IA saudável (**definição operacional**: `OLLAMA_URL` acessível e respondendo JSON válido), **100%** dos KPIs com metas que acionam a geração terminam com tarefas persistidas e status de volta a `PROCESSADO`, sem intervenção manual — validado pelos cenários do `quickstart.md` executados em T030.
- **SC-003**: Após qualquer sequência de gerações (inicial, repetidas, concorrentes ou pós-falha), existem **0** tarefas duplicadas (mesma descrição) em cada KPI.
- **SC-004**: **100%** das chamadas para KPI sem metas, com trava ativa ou com geração em andamento são rejeitadas com **409** e **nenhuma** delas resulta em chamada ao Ollama.
- **SC-005**: Em falha de geração, **0** tarefas parciais ficam gravadas, o KPI retorna a `PROCESSADO`, o motivo da falha fica visível na consulta do consumidor e a retentativa automática conclui a geração sem intervenção.
- **SC-006**: Durante toda a **execução da etapa de tarefas** (de `IniciarEtapa` até a conclusão), **100%** das consultas ao KPI refletem `GERANDO_TAREFAS` (validado no passo 4 do `quickstart.md`, executado em T030) e, ao final, **100%** refletem `PROCESSADO`.
- **SC-007**: O campo `tarefas` está presente em **100%** das consultas por ID de KPIs com tarefas e ausente em 100% dos demais; a lista de KPIs permanece **idêntica** ao comportamento atual.
- **SC-008**: **100%** das tentativas de reset de metas ou exclusão de um KPI com tarefas são rejeitadas, preservando **100%** dos dados de metas e tarefas.

## Premissas

- A demanda foi confirmada pelo solicitante em 25/11/2026 (assessment `create-task`; não há registro externo de demanda no repositório).
- O consumidor aceita tarefas como **snapshot imutável** (sem status, responsável ou conclusão) e aceita processamento assíncrono (**sem SLA de latência** — decisão 003 mantida; ordem de grandeza de minutos, como o pipeline atual — o único critério verificável é o ack imediato de SC-001).
- A **trava única é definitiva**: não existe "reset de tarefas" neste escopo (regra nova em relação aos endpoints atuais, que permitem rechamada).
- A geração reutiliza a fila/agente existente **sem alterar** o pipeline de metas/requisitos; a coordenação contra concorrência reusa a estratégia atual (claim por KPI).
- O prompt segue o estilo do exemplo fornecido pelo usuário; o formato de saída é JSON (substituindo o exemplo de texto livre originalmente cotado).
- O formato do ack segue o padrão do endpoint de geração existente (`success`, `message`, `trabalho_id`, `kpi_id`, `status`) — default adotado por convenção de contrato.
- KPI com falha de requisitos mas com metas presentes é elegível para geração de tarefas (pré-condição = metas não vazias + nenhuma geração em andamento).
- Nomenclatura `GERANDO_TAREFAS` mantida por decisão do usuário, divergindo da convenção de espaços dos status atuais; consumidores devem tratar o valor novo.
- API permanece sem autenticação (PoC/local), como nas features anteriores.
- **Fora de escopo**: tarefas na lista de KPIs; ciclo de vida de tarefas (atribuição/status/conclusão); regeneração/reset de tarefas; alterações no pipeline de metas/requisitos; performance do Ollama (BL-0020); integrações com ferramentas externas de gestão de tarefas.
- Alterações de estrutura de dados seguem a prática do projeto (scripts idempotentes reexecutáveis); documentação, coleção de requisições e DDL mudam na mesma mudança (governança).
