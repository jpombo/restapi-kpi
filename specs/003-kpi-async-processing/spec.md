# Especificação da Feature: Processamento Assíncrono de KPI e METAS

**Feature Branch**: `003-kpi-async-processing`

**Criado**: 09/11/2026

**Status**: Draft

**Entrada**: Descrição do usuário: "Melhoria nos endpoint de criação de kpi — separar recebimento (persistência imediata + retorno do ID) do processamento Ollama, com coluna de STATUS na tabela KPI (CRIADO, PROCESSADO, FALHA), agente em segundo plano que processa registros CRIADO, retry de FALHA após 15 minutos, encerramento limpo sem processos órfãos, e comportamento equivalente para METAS."

## Clarificações

### Sessão 09/11/2026

- Q: As METAS devem ter sua própria coluna de status e serem processadas pelo agente, ou basta gravá-las imediatamente junto do KPI sem status próprio? → A: Somente persistência imediata junto do KPI, sem coluna de status na tabela de metas (Option A).
- Q: O que fazer com o endpoint manual de geração de requisitos de um KPI existente (POST /api/v1/kpis/{id}/generate-requirements) nesta evolução? → A: Manter, alinhado às mesmas regras: transições de status (CRIADO/PROCESSADO/FALHA) e cooldown de 15 min em FALHA (Option A; cooldown refino na Q3).
- Q: Os registros em FALHA devem ser reprocessados indefinidamente a cada 15 minutos, ou há um limite máximo de tentativas após o qual o KPI permanece em FALHA? → A: Indefinido, com degradação: repetir a cada 15 minutos até 5 tentativas; a partir da 6ª tentativa o reprocessamento passa a ser uma vez ao dia (resposta custom: "A, porém apos 5 tentativas o prazo de reprocessamento será uma vez ao dia").
- Q: Como os KPIs já existentes no banco (criados antes desta evolução, sem valor de status) devem ser tratados na migração? → A: Não haverá tratamento de histórico — os dados atuais do banco devem ser removidos (reset) após a implementação desta spec (resposta custom).
- Q: Qual o prazo esperado para um KPI recém-criado (status CRIADO) ser processado pelo agente quando o Ollama está saudável? → A: Sem prazo fixo — basta que o processamento ocorra automaticamente em algum momento, sem SLA de latência (Option A).

### Sessão 13/11/2026

- Q: Quando o agente ou o endpoint manual gera os requisitos de um KPI que já possui requisitos gravados (retry de FALHA após escrita parcial, ou regeneração via endpoint manual), o que deve acontecer com as linhas antigas de requisitos da tabela `requisito_kpi`? → A: Substituir — apagar os requisitos antigos do KPI na mesma transação antes de inserir o novo conjunto (Option A).
- Q: Como coordenar o endpoint manual `POST /api/v1/kpis/{id}/generate-requirements` com o agente em segundo plano para evitar que o mesmo KPI seja processado duas vezes ao mesmo tempo? → A: Claim atômico por KPI para qualquer origem de geração (agente ou manual); se já houver processamento em andamento, recusar com mensagem amigável PT-BR (Option A).
- Q: Quando um KPI termina em FALHA, o motivo do erro do Ollama deve ficar visível apenas nos logs do servidor ou também ser exposto ao chamador da API? → A: Coluna de erro na tabela `kpi` + expor o motivo nas consultas (lista e por ID) junto com o campo status (Option B).
- Q: Esta evolução deve exigir autenticação/autorização nos endpoints da API, ou a API continua aberta sem autenticação? → A: Não exigir — API permanece sem autenticação (PoC/local); autenticação fica fora do escopo desta feature (Option A).
- Q: Como o reset dos dados atuais do banco (FR-014 — remover KPIs e metas existentes após a implementação) deve ser executado? → A: Script SQL idempotente dedicado em `scripts/`, executado manualmente uma vez pelo operador; a aplicação nunca apaga dados sozinha (Option A).

## Cenários de Usuário e Testes *(obrigatório)*

### User Story 1 - Criação rápida de KPI com retorno imediato do ID (Prioridade: P1)

Como consumidor da API (cliente/sistema integrador), ao enviar um novo KPI pelo endpoint de criação, recebo de volta imediatamente o identificador (ID) do KPI gravado, sem precisar aguardar a geração de requisitos por inteligência artificial. O KPI é persistido no banco com status **CRIADO** (recebido, ainda não processado).

**Por que esta prioridade**: É o objetivo central da evolução — tornar a API responsiva desacoplando entrada de dados de processamento pesado. Sem isso, nenhum dos demais cenários existe.

**Teste independente**: Enviar um POST de criação de KPI com o serviço de IA indisponível e verificar que a chamada retorna o ID criado de forma rápida e com status CRIADO, sem erro relacionado à IA.

**Cenários de aceitação**:

1. **Given** nenhum KPI existente, **When** o consumidor envia um POST válido de criação de KPI (com ou sem metas), **Then** uma nova linha é gravada na tabela KPI com status **CRIADO** e o ID criado é retornado ao chamador.
2. **Given** o serviço de IA (Ollama) está lento ou indisponível, **When** o consumidor envia um POST de criação de KPI, **Then** a resposta com o ID é devolvida sem depender do resultado do processamento da IA.
3. **Given** ocorre uma falha de transação no banco de dados durante a gravação, **When** o consumidor envia um POST de criação de KPI, **Then** o chamador recebe uma mensagem amigável em PT-BR informando que o processo apresentou problemas e nenhum registro parcial é exposto como criado.
4. **Given** um KPI foi criado com sucesso, **When** o consumidor consulta o KPI (por ID ou lista), **Then** o status do KPI é visível e corresponde ao seu estado atual no fluxo de processamento.
5. **Given** um KPI existe com status **CRIADO**, **When** o consumidor consulta esse KPI pelo ID, **Then** a resposta inclui o campo status com o valor **CRIADO**; após o processamento, nova consulta pelo ID retorna **PROCESSADO** (ou **FALHA** em caso de erro).

---

### User Story 2 - Processamento automático em segundo plano (Prioridade: P2)

Como operador do sistema, quero que um processo em segundo plano (executado uma única vez por vez, em singleton) detecte automaticamente os KPIs com status **CRIADO** e os submeta ao Ollama para geração de requisitos, atualizando o status para **PROCESSADO** em caso de sucesso ou **FALHA** em caso de erro — tudo sem bloquear os endpoints de entrada.

**Por que esta prioridade**: É o mecanismo que entrega o valor de negócio (requisitos gerados) após a desacoplamento; sem ele, KPIs ficariam eternamente em CRIADO.

**Teste independente**: Criar um KPI (status CRIADO), deixar o agente executar e verificar que, com o Ollama funcionando, o status muda para PROCESSADO e os requisitos são gerados; com o Ollama com erro, o status muda para FALHA.

**Cenários de aceitação**:

1. **Given** existe um KPI com status **CRIADO**, **When** o agente em segundo plano executa seu ciclo de varredura, **Then** o KPI é enviado ao Ollama para geração de requisitos.
2. **Given** o agente processou um KPI com sucesso, **When** a geração de requisitos conclui sem erros, **Then** o status do KPI é alterado para **PROCESSADO**.
3. **Given** o agente processou um KPI e o Ollama apresentou erro, **When** a falha é registrada, **Then** o status do KPI é alterado para **FALHA** e o erro é logado.
4. **Given** um KPI com status **FALHA** com até 5 tentativas falhas, **When** decorrem 15 minutos desde a última tentativa falha, **Then** o agente volta a considerar esse registro para novo processamento (não antes de 15 minutos).
5. **Given** um KPI com status **FALHA** após 5 tentativas falhas, **When** decorre 1 dia desde a última tentativa falha, **Then** o agente volta a considerar o registro (cadência de 1 vez ao dia).
6. **Given** múltiplos KPIs com status **CRIADO**, **When** o agente executa, **Then** apenas um agente ativo processa os registros (sem processamento duplicado/concorrente do mesmo registro).

---

### User Story 3 - Encerramento limpo sem processos órfãos (Prioridade: P3)

Como operador do sistema, quero que, ao finalizar ou cancelar a execução do projeto, o processo em segundo plano seja encerrado de forma ordenada, sem deixar processos "fantasma" (ghosts) ou órfãos consumindo memória/recursos.

**Por que esta prioridade**: Garante estabilidade operacional em ambientes de desenvolvimento e produção onde o serviço é reiniciado frequentemente; não bloqueia o MVP dos stories anteriores, mas é exigência explícita da evolução.

**Teste independente**: Iniciar e encerrar (ou cancelar) a aplicação várias vezes e verificar que não restam processos de background ativos após o encerramento.

**Cenários de aceitação**:

1. **Given** a aplicação está em execução com o agente ativo, **When** o encerramento é solicitado (finalização ou cancelamento), **Then** o agente para de forma ordenada e nenhum processo filho/órfão permanece ativo.
2. **Given** o agente está no meio do processamento de um KPI, **When** o encerramento é solicitado, **Then** o sistema não deixa registros presos em estado inconsistente sem possibilidade de retomada posterior.

---

### User Story 4 - METAS persistidas sem dependência da IA (Prioridade: P3)

Como consumidor da API, quero que as METAS enviadas junto à criação do KPI sejam gravadas imediatamente no banco de dados, sem depender do processamento do Ollama — seguindo o mesmo princípio de desacoplamento aplicado ao KPI.

**Por que esta prioridade**: Alinha o comportamento das METAS ao do KPI conforme requisito; o valor (dados persistidos corretamente) já flui junto com o KPI, mas o desacoplamento explícito precisa estar garantido e coberto por teste.

**Teste independente**: Enviar criação de KPI com metas tendo o Ollama indisponível e verificar que as metas são gravadas e o ID retornado.

**Cenários de aceitação**:

1. **Given** uma requisição de criação de KPI contendo metas, **When** a requisição é processada, **Then** o KPI e suas metas são gravados em uma transação e o ID é retornado, independentemente do estado do Ollama.
2. **Given** o processamento da IA falha ou ainda não ocorreu, **When** o consumidor consulta os dados gravados, **Then** as metas persistidas permanecem disponíveis e íntegras.

---

### Casos de Borda

- Ollama indisponível ou lento no momento em que o agente tenta processar um KPI em CRIADO → status vira FALHA e a política de retry passa a valer (15 min até 5 tentativas; 1 vez ao dia a partir da 6ª), sem bloquear a API.
- Falha de banco de dados no meio da gravação de KPI + metas → transação revertida, mensagem amigável PT-BR ao chamador, nenhum ID retornado.
- Reinício da aplicação com KPIs em CRIADO ou FALHA → o agente retoma a varredura e processa os pendentes (retomada de estado, sem perder trabalho).
- Dados atuais do banco existentes antes da implementação → serão removidos (reset) após a implementação; não há classificação de status para dados antigos.
- Execução em processo único (premissa do PoC): o agente é singleton por instância da aplicação; a coordenação entre múltiplos processos rodando simultaneamente fica fora do escopo desta feature (ver Premissas).
- Registros em FALHA atingem nova falha → nova FALHA é logada e o intervalo vigente reinicia (15 min até a 5ª tentativa; 1 dia a partir da 6ª).
- Retry de FALHA ou regeneração manual com requisitos já gravados (inclusive escrita parcial anterior) → o conjunto antigo é substituíto na mesma transação da inserção; nunca acumular conjuntos duplicados para o mesmo KPI.
- Chamada manual ao endpoint de geração enquanto o agente processa o mesmo KPI (ou vice-versa) → a segunda geração é recusada com mensagem amigável PT-BR; nenhuma chamada paralela ao Ollama para o mesmo registro.
- Encerramento durante ciclo de varredura → parada ordenada, sem processos órfãos.

## Requisitos *(obrigatório)*

### Requisitos Funcionais

- **FR-001**: O endpoint de criação (POST) de KPI MUST gravar os dados recebidos na tabela KPI com status **CRIADO** e retornar imediatamente o ID criado ao chamador, sem aguardar geração de requisitos via Ollama.
- **FR-002**: A tabela KPI MUST possuir uma coluna de status com os valores possíveis: **CRIADO** (recebido, não processado), **PROCESSADO** (requisitos gerados) e **FALHA** (erro no processamento pelo Ollama).
- **FR-003**: Em caso de erro de transação no banco durante a criação, o sistema MUST retornar ao chamador uma mensagem amigável em PT-BR informando que o processo apresentou problemas, sem expor ID de registro não confirmado.
- **FR-004**: Um processo em segundo plano (agente, conceito de singleton — apenas um ativo por vez) MUST identificar na tabela KPI os registros com status **CRIADO** e submetê-los ao Ollama para geração de requisitos.
- **FR-005**: Após processamento bem-sucedido pelo Ollama, o agente MUST alterar o status do KPI para **PROCESSADO**.
- **FR-006**: Quando o processamento pelo Ollama apresentar erro, o sistema MUST alterar o status para **FALHA**, registrar (logar) a falha e aguardar **15 minutos** antes de nova tentativa de processamento dos registros em FALHA; após **5 tentativas** falhas, a frequência de reprocessamento desses registros MUST passar a ser de **uma vez ao dia** (sem abandono definitivo).
- **FR-007**: Um KPI recém-criado (status CRIADO) MUST ficar disponível para processamento pelo agente automaticamente, sem ação manual obrigatória do chamador.
- **FR-008**: As METAS enviadas na criação MUST ser gravadas no banco de dados sem dependência do processamento do Ollama, seguindo o mesmo princípio de desacoplamento do KPI (entrada persistida e confirmada antes/independentemente de qualquer processamento de IA); a tabela de metas MUST NOT possuir coluna de status nem ser alvo de processamento pelo agente.
- **FR-009**: Ao finalizar ou cancelar o projeto, o sistema MUST encerrar o agente de forma ordenada, sem deixar processos "ghosts" ou órfãos em memória.
- **FR-010**: Os endpoints de consulta de KPI MUST expor o status atual do registro, permitindo ao chamador acompanhar a transição CRIADO → PROCESSADO/FALHA.
- **FR-011**: O processamento em segundo plano MUST ser retomável: KPIs deixados em CRIADO ou FALHA por reinício/cancelamento anterior devem ser processados quando a aplicação voltar a rodar.
- **FR-012**: Apenas um agente ativo por instância da aplicação MUST processar cada registro por vez (trava/claim por KPI), evitando processamento duplicado do mesmo KPI; coordenação entre instâncias múltiplas fica fora do escopo (premissa PoC, ver Premissas).
- **FR-013**: O endpoint manual de geração de requisitos para KPI existente MUST ser mantido e seguir as mesmas regras do agente: transições de status (CRIADO/PROCESSADO/FALHA) e os mesmos intervalos de nova tentativa para registros em FALHA (15 minutos até 5 tentativas; 1 vez ao dia a partir da 6ª).
- **FR-014**: Após a implementação desta feature, os dados atuais do banco (registros existentes de KPI e metas) MUST ser removidos (reset) por meio de um script SQL idempotente dedicado em `scripts/`, executado manualmente uma única vez pelo operador; a aplicação MUST NÃO remover dados automaticamente em sua inicialização.
- **FR-015**: (refinamento de FR-010 para a consulta por ID) O endpoint de consulta de KPI por ID MUST retornar o campo **status** do registro (CRIADO, PROCESSADO ou FALHA) junto com os demais dados do KPI, permitindo ao chamador verificar o estado de processamento de um registro específico.
- **FR-016**: Toda geração de requisitos (agente em segundo plano ou endpoint manual), inclusive retry de FALHA e regeneração de KPI já PROCESSADO, MUST substituir o conjunto anterior de requisitos do KPI: os registros antigos de `requisito_kpi` do KPI devem ser removidos na MESMA transação da inserção do novo conjunto, garantindo idempotência e impedindo duplicação.
- **FR-017**: Toda geração de requisitos MUST adquirir um claim atômico por KPI (trava em memória, por instância) antes de iniciar. Se o KPI já estiver em processamento (por o agente ou por chamada manual anterior), o sistema MUST recusar a nova geração retornando mensagem amigável em PT-BR informando que há processamento em andamento, sem emitir chamada paralela ao Ollama para o mesmo registro; o claim MUST ser liberado ao concluir (sucesso ou falha).
- **FR-018**: Quando o processamento resultar em **FALHA**, o sistema MUST persistir o motivo do erro em uma coluna de erro da tabela `kpi` (além de mantê-lo em log) e os endpoints de consulta (lista e por ID) MUST expor esse motivo junto do campo **status**; a mensagem exposta MUST seguir a comunicação em PT-BR exigida pela constituição.

### Entidades-chave

- **KPI (Indicador de Desempenho)**: Registro de indicador com nome, descrição, tipo de meta, periodicidade, fórmula de cálculo etc. **Novo atributo central desta feature: status de processamento** com ciclo de vida CRIADO → PROCESSADO | FALHA (com retry após 15 min em FALHA) e **coluna de erro de processamento** (motivo em PT-BR exposto nas consultas quando status = FALHA).
- **META**: Meta associada a um KPI (ano, período, valores numéricos/percentuais/min-max, tipo, observação). Persistida junto com o KPI, sem dependência do processamento de IA e **sem coluna de status própria**; acompanha a criação do KPI em transação.
- **Status de processamento**: Domínio restrito de três estados (CRIADO, PROCESSADO, FALHA) aplicado ao KPI; é a base do trabalho do agente em segundo plano.

## Critérios de Sucesso *(obrigatório)*

### Resultados mensuráveis

- **SC-001**: 100% das criações de KPI retornam o ID gravado em menos de 2 segundos, mesmo quando o serviço de IA está indisponível ou lento.
- **SC-002**: 100% das criações de KPI gravam a linha com status CRIADO antes de a resposta ser enviada; nenhuma criação retorna ID sem registro confirmado no banco.
- **SC-003**: 100% dos KPIs com processamento bem-sucedido atingem status PROCESSADO sem intervenção manual.
- **SC-004**: 100% das falhas do Ollama resultam em status FALHA com registro da ocorrência; novas tentativas ocorrem a cada 15 minutos até 5 falhas e, a partir da 6ª, uma vez ao dia, sem abandonar o registro.
- **SC-005**: Após 10 ciclos consecutivos de finalização/cancelamento da aplicação, zero processos de background órfãos permanecem ativos (0 ghost processes).
- **SC-006**: 100% das falhas de transação no banco retornam mensagem amigável em PT-BR e nenhum ID é devolvido ao chamador.
- **SC-007**: 100% das METAS enviadas na criação são persistidas e consultáveis mesmo com o serviço de IA indisponível.
- **SC-008**: Ao consultar um KPI por ID ou lista, o status atual (CRIADO/PROCESSADO/FALHA) é visível em 100% das respostas.
- **SC-009**: 100% dos reprocessamentos (retry de FALHA ou regeneração manual) resultam em exatamente UM conjunto vigente de requisitos por KPI na tabela `requisito_kpi`, sem linhas duplicadas de gerações anteriores.
- **SC-010**: Em cenários de concorrência (agente e endpoint manual atuando sobre o mesmo KPI), 100% das tentativas de geração simultânea são recusadas com mensagem PT-BR e zero chamadas paralelas ao Ollama ocorrem para o mesmo registro.
- **SC-011**: 100% dos KPIs com status FALHA expõem o motivo do erro nas consultas por ID e na lista, e 100% das mensagens de erro expostas seguem a comunicação em PT-BR.
- **SC-012**: O reset dos dados históricos é executável exclusivamente pelo script idempotente em `scripts/`; zero inicializações da aplicação removem dados automaticamente.

## Premissas

- **Metas** (confirmado na Clarificações): não recebem coluna própria de status nem processamento independente pela IA; são gravadas de forma imediata e atômica junto com o KPI. O requisito "comportamento de METAS segue o de KPI" significa *desacoplamento da entrada em relação ao Ollama*, conforme critério do usuário ("recebida e gravada no banco de dados — sem dependência do processamento do Ollama").
- **Registros históricos** (confirmado na Clarificações): não há tratamento de histórico — os dados atuais do banco devem ser removidos (reset) após a implementação; a tabela KPI inicia vazia com a nova coluna de status.
- **Retry em FALHA** (confirmado na Clarificações): repetido a cada 15 minutos até 5 tentativas falhas; a partir da 6ª tentativa o intervalo passa a ser de 1 vez ao dia, indefinidamente até sucesso (nenhum abandono definitivo); cada nova falha reinicia a contagem do intervalo vigente (15 min ou 1 dia conforme o número de tentativas).
- **Agente singleton**: um único ciclo de varredura ativo por instância da aplicação; a coordenação entre instâncias múltiplas simultâneas fica fora do escopo desta feature (PoC assume execução única).
- **Contrato do POST**: além do ID, a resposta DEVE incluir o campo `status` (inicial `CRIADO`); o ID é obrigatório e o retorno não pode aguardar o Ollama.
- **Endpoint manual de geração** de requisitos para KPI existente: mantido e alinhado às mesmas transições de status (CRIADO/PROCESSADO/FALHA) e aos mesmos intervalos de retry (confirmado na Clarificações).
- **Logs** do agente e das falhas em FALHA seguem o padrão de comunicação em PT-BR do projeto.
- **Janela de 15 minutos** conta a partir do registro da falha mais recente do KPI.
- **Sem SLA de processamento** (confirmado na Clarificações): não há prazo fixo para CRIADO → PROCESSADO; a exigência é apenas que o processamento ocorra automaticamente, sem ação manual.
- Temporização de varredura do agente (frequência de ciclo) é detalhe de implementação; a feature exige apenas que registros CRIADO sejam processados automaticamente e FALHA não antes de 15 minutos (e, após a 5ª tentativa, 1 vez ao dia).
- **Autenticação** (confirmado na Clarificações): a API permanece sem autenticação/autorização nesta evolução (ambiente PoC/local); exigir auth é decisão registrada como fora do escopo desta feature.
