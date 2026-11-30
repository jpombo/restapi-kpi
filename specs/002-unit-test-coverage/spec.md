# Especificação da Feature: Testes Unitários e Portão de Cobertura (Constituição III)

**Feature Branch**: `002-unit-test-coverage`

**Criado**: 08/11/2026

**Status**: Draft

**Entrada**: Descrição do usuário: "adicione testes unitários ao projeto para que o mesmo respeite a regra definida no documento de contitution relacionado a cobertura de testes, priorizar as regras de negocio interna ao projeto de api e valide nas fronteiras apenas os contratos de envio dos dados e condicionais de tratativa de erros;"

## Clarificações

### Sessão 08/11/2026

- Q: Qual deve ser a base de cálculo do portão de cobertura de 80% — todo o
  repositório, ou apenas os pacotes com regras de negócio e fronteiras?
  → A: Projeto inteiro, exceto bootstrap/inicialização e carga de configuração,
  com a exclusão documentada (opção B).
- Q: Quando um teste revelar um defeito no comportamento atual do código, o
  que esta feature deve fazer com ele? → A: Reportar sempre na descrição do
  PR; corrigir somente quando indispensável para tornar o código testável
  (opção B).
- Q: O mapeamento de rotas (qual caminho/método expõe qual manipulador) deve
  ser tratado como fronteira testada ou como parte do bootstrap excluído do
  cálculo? → A: Bootstrap excluído — o alinhamento de rotas entra na exclusão
  junto com a inicialização (opção B).
- Q: As listas usadas para verificar os critérios (regras de negócio
  mapeadas e contratos/condicionais de fronteira) devem virar um artefato
  documentado no repositório ou ficar apenas na descrição do PR? → A:
  Artefato durável em `docs/`, incluindo também as instruções de execução e
  medição de cobertura (opção A).

## Cenários de Usuário e Testes *(obrigatório)*

### User Story 1 - Regras de negócio internas cobertas por testes (Prioridade: P1)

Como desenvolvedor e revisor do projeto, preciso que as regras de negócio
internas da API — a orquestração de criação de KPI com metas, as regras de
transação e falha, o tratamento da resposta do Ollama e a montagem das
respostas — sejam exercitadas por testes unitários, para que refatorações não
quebrem silenciosamente a pipeline de ingestão de dados.

Esta história prioriza a camada interna de processamento (regras de negócio),
onde mora o risco real de regressão. As dependências externas (banco e Ollama)
são substituídas por dublês, de modo que os testes exercitem apenas a lógica
própria do projeto.

**Por que esta prioridade**: é o cerne do que a Constituição (Princípio III) exige —
80% de cobertura só tem valor se cobrirem as regras de negócio; sem ela, as
demais histórias não protegem a lógica interna.

**Teste independente**: Pode ser validada isoladamente ao executar a suíte de
testes da camada de processamento sem nenhum serviço externo ativo e observar
que os cenários de sucesso e de falha das regras de negócio passam.

**Cenários de aceitação**:

1. **Given** um pedido de criação de KPI válido com indicador existente,
   **When** a criação é processada com todas as inserções bem-sucedidas,
   **Then** a transação é confirmada, a resposta de sucesso é montada com o
   KPI criado, suas metas e a flag de sucesso verdadeira.
2. **Given** um pedido de criação cujo indicador referenciado não existe,
   **When** a criação é processada,
   **Then** um erro indicando indicador não encontrado é retornado antes de
   qualquer gravação e nada é persistido.
3. **Given** uma falha em qualquer gravação durante a criação (KPI ou meta),
   **When** o erro ocorre,
   **Then** a transação é desfeita por completo (rollback), nenhuma linha
   parcial permanece e um erro é retornado ao chamador.
4. **Given** um KPI criado com sucesso,
   **When** a geração de requisitos via Ollama é disparada,
   **Then** ela ocorre sem bloquear a resposta de sucesso ao chamador e uma
   falha do Ollama não altera o resultado já confirmado dos inserts.
5. **Given** uma resposta do Ollama contendo JSON envolvido em texto livre,
   **When** a resposta é interpretada,
   **Then** o JSON é extraído e convertido nos requisitos correspondentes.
6. **Given** uma resposta do Ollama sem JSON ou com JSON inválido,
   **When** a resposta é interpretada,
   **Then** um erro de parse é retornado e nenhum requisito é salvo.
7. **Given** requisitos gerados válidos,
   **When** eles são persistidos,
   **Then** falha em qualquer gravação de requisito aborta a gravação dos
   requisitos daquela leva com erro claro.
8. **Given** um KPI existente ou inexistente,
   **When** as operações de consulta e listagem são executadas,
   **Then** os dados retornados refletem exatamente o estado simulado no
   dublê do banco, incluindo a ausência de KPIs inativos na listagem.

---

### User Story 2 - Contratos e condicionais de erro nas fronteiras (Prioridade: P2)

Como revisor de contratos da API, preciso que os testes nos pontos de
fronteira (recebimento das requisições HTTP e chamada ao serviço externo de
IA) validem **apenas** duas coisas: (a) os contratos de envio dos dados —
corpo decodificável, campos obrigatórios presentes e forma da resposta
devolvida — e (b) as condicionais de tratativa de erros — qual falha produz
qual status HTTP e qual mensagem. Nada além disso: sem asserções sobre
detalhes internos de implementação nas fronteiras.

**Por que esta prioridade**: protege o contrato público sem duplicar a cobertura da
camada interna; mantém os testes de fronteira estáveis e livres de acoplamento
à implementação.

**Teste independente**: Pode ser validada ao submeter requisições de teste com
corpos válidos, corpos inválidos, campos ausentes e IDs inválidos, verificando
apenas status, presença dos campos obrigatórios da resposta e mensagens de
erro.

**Cenários de aceitação**:

1. **Given** uma requisição de criação com corpo que não é JSON válido,
   **When** o corpo é processado,
   **Then** a resposta é um erro com status 400, indicador de falha
   verdadeiro e mensagem explicando JSON inválido.
2. **Given** uma requisição de criação omitindo qualquer campo obrigatório
   (nome, indicador, tipo de meta ou periodicidade),
   **When** a validação é executada,
   **Then** a resposta é status 400 com mensagem indicando o campo ausente.
3. **Given** uma rota com identificador não numérico,
   **When** o identificador é interpretado,
   **Then** a resposta é status 400 com mensagem de ID inválido.
4. **Given** uma falha de persistência reportada pela camada de processamento,
   **When** o resultado é devolvido ao chamador HTTP,
   **Then** a resposta é status 304 com mensagem de falha ao inserir dados.
5. **Given** a busca de um KPI inexistente,
   **When** a consulta falha por ausência de registro,
   **Then** a resposta é status 404 com mensagem de KPI não encontrado.
6. **Given** uma geração de requisitos que falha,
   **When** o erro chega à fronteira HTTP,
   **Then** a resposta é status 304 com mensagem de erro na geração.
7. **Given** requisições bem-sucedidas (criação, busca, listagem, health
   check),
   **When** as respostas são produzidas,
   **Then** o status é 200 e o corpo contém a forma de dados esperada pelo
   contrato (indicador de sucesso, dados do KPI, metas, listagem ou status de
   saúde).
8. **Given** o serviço externo de IA indisponível, lento ou retornando status
   de erro,
   **When** a chamada é feita pela fronteira externa,
   **Then** um erro controlado é retornado — nunca um travamento, pânico ou
   resposta parcial.
9. **Given** o banco indisponível ou com erro de comunicação,
   **When** a persistência é tentada,
   **Then** o erro é propagado e o chamador recebe falha, nunca sucesso
   parcial.

---

### User Story 3 - Portão de cobertura mensurável e executável (Prioridade: P3)

Como revisor do repositório, preciso poder medir a cobertura de testes antes
de considerar qualquer mudança completa e obter resultado ≥ 80%, sabendo
exatamente como reproduzir a medição, conforme o Princípio III da Constituição.

**Por que esta prioridade**: sem o portão mensurável, não há forma objetiva de
confirmar compliance; porém ele só tem valor depois que as histórias 1 e 2
existirem.

**Teste independente**: Pode ser validada executando a medição de cobertura em
clone limpo e confirmando o percentual ≥ 80% com todos os testes verdes.

**Cenários de aceitação**:

1. **Given** a suíte de testes completa implementada, **When** a medição de
   cobertura é executada em ambiente limpo, **Then** o resultado reportado é
   de 80% ou mais sobre a base de cálculo definida (FR-001).
2. **Given** o resultado da medição, **When** ele é inferior a 80%,
   **Then** a mudança é considerada incompleta e bloqueada (regra da
   Constituição).
3. **Given** um clone fresco do repositório sem MySQL nem Ollama em execução,
   **When** seguem-se as instruções documentadas,
   **Then** a suíte inteira executa, compila e termina com sucesso.

---

### Casos de Borda

- Resposta do Ollama com texto antes e depois do JSON → o JSON ainda é
  extraído corretamente.
- Resposta do Ollama vazia, sem `{`/`}`, ou JSON truncado → erro de parse
  controlado, sem gravação de requisitos.
- Falha na gravação da primeira meta após o KPI já inserido → rollback
  completo, incluindo o KPI.
- Falha no commit da transação → erro retornado, sem resposta de sucesso.
- Indicador ausente → erro antes de qualquer escrita.
- Falha do Ollama após inserts já confirmados → a criação permanece
  bem-sucedida; a falha da geração é registrada sem afetar o retorno.
- Lista de metas vazia → criação prossegue conforme regra atual (nenhuma
  meta inserida, resposta montada sem metas).
- Campos opcionais nulos (descrição, fórmula, valores de meta) → contratos
  preservados sem panic por ponteiro nulo.
- Corpo da requisição vazio ou só espaços → tratado como JSON inválido (400).
- Dublê do banco sinalizando erro de comunicação → erro propagado, nunca
  sucesso parcial.

## Requisitos *(obrigatório)*

### Requisitos Funcionais

- **FR-001**: A suíte de testes do projeto DEVE atingir no mínimo 80% de
  cobertura de código, conforme o Princípio III da Constituição; a base de
  cálculo é o projeto inteiro, exceto bootstrap/inicialização, mapeamento de
  rotas e carga de configuração (exclusão documentada); resultado inferior
  bloqueia a conclusão da mudança.
- **FR-002**: As regras de negócio internas do projeto (camada de
  processamento/orquestração) DEVEM ser priorizadas: cada regra de negócio
  identificada deve ter cenários de sucesso e de falha exercitados pelos
  testes.
- **FR-003**: Nas fronteiras (entrada HTTP e chamada externa de IA), os
  testes DEVEM validar somente: (a) contratos de envio dos dados —
  decodificação do corpo, campos obrigatórios e forma da resposta — e (b)
  condicionais de tratativa de erros — qual falha resulta em qual status e
  mensagem. Asserções sobre detalhes internos de implementação são proibidas
  nas fronteiras.
- **FR-004**: As dependências externas (banco de dados e serviço de IA)
  DEVEM ser isoladas por dublês nos testes unitários, conforme o Princípio
  III; nenhum teste pode exigir servidor externo vivo.
- **FR-005**: A suíte DEVE executar em ambiente limpo, sem MySQL e sem
  Ollama em execução, respeitando a restrição de hardware do projeto.
- **FR-006**: A cobertura DEVE ser medida antes de considerar a mudança
  completa; a medição e seu resultado fazem parte da evidência de conclusão.
- **FR-007**: O comportamento atual do código é a especificação para os
  testes; defeitos descobertos DEVEM ser reportados (descrição do PR), não
  corrigidos nesta feature, salvo quando a correção for indispensável para
  tornar o código testável.
- **FR-008**: As instruções para executar os testes e medir a cobertura
  (incluindo a exclusão da base de cálculo) DEVEM ser documentadas na mesma
  mudança (Princípio IV da Constituição), em artefato durável do
  repositório.
- **FR-009**: Mensagens e comunicação human-facing geradas pelos testes
  DEVEM estar em PT-BR, com identificadores de código em inglês, conforme o
  Princípio VI.
- **FR-010**: Esta feature NÃO altera contratos de endpoint, payloads,
  comportamento observável da API nem o DDL; a coleção de validação e o
  script de esquema permanecem inalterados.
- **FR-011**: DEVEM existir, em artefato durável do repositório, a lista das
  regras de negócio mapeadas (com cenários de sucesso e falha) e a lista de
  contratos e condicionais de erro das fronteiras, para que revisores
  possam revalidar SC-003 e SC-004.

### Entidades-chave

- **Regra de negócio (testável)**: cada regra interna de orquestração,
  transação, validação de existência, interpretação de resposta externa e
  montagem de resultado, com seus caminhos de sucesso e falha.
- **Contrato de fronteira**: forma dos dados enviados e recebidos nos pontos
  de entrada/saída (corpo da requisição, campos obrigatórios, forma da
  resposta) e o mapeamento falha → status/mensagem.
- **Resultado de cobertura**: percentual medido sobre a base definida em
  FR-001, usado como portão de conclusão (≥ 80%).

## Critérios de Sucesso *(obrigatório)*

### Resultados mensuráveis

- **SC-001**: A medição de cobertura do projeto (base: projeto inteiro,
  exceto bootstrap/inicialização, mapeamento de rotas e carga de configuração)
  reporta ≥ 80% com a suíte completa em execução.
- **SC-002**: 100% dos testes passam em ambiente limpo (sem MySQL e sem
  Ollama ativos), de ponta a ponta, em uma única execução.
- **SC-003**: Todas as regras de negócio identificadas na camada interna
  possuem ao menos um cenário de sucesso e um cenário de falha automatizados
  (cobertura funcional das regras = 100% das regras mapeadas).
- **SC-004**: Em revisão, os testes de fronteira contêm exclusivamente
  asserções de contrato de dados e de condicionais de erro (nenhuma asserção
  de lógica interna) — verificável inspecionando-os contra a lista de
  contratos e condicionais documentada no repositório (FR-011).
- **SC-005**: Um clone fresco do repositório, seguindo apenas a documentação
  atualizada, consegue executar a suíte e a medição de cobertura sem passos
  não documentados.
- **SC-006**: As verificações de qualidade do projeto (compilação, análise
  estática, testes e cobertura) passam todas na mesma mudança, sem regressão
  do comportamento observável da API.

## Premissas

- A meta de 80% é medida sobre o projeto inteiro, exceto
  bootstrap/inicialização, mapeamento de rotas e carga de configuração —
  exclusão documentada junto às instruções de medição — e não apenas sobre os
  arquivos novos.
- "Testes unitários" significa testes rápidos, isolados e sem rede, banco ou
  serviço de IA reais; testes de integração com serviços vivos estão fora do
  escopo desta feature.
- Refatorações mínimas para isolar as dependências externas atrás de
  interfaces estreitas são permitidas (inclusive exigidas pelo Princípio
  III), desde que sem alterar o comportamento observável da API.
- Os caminhos atuais do código — inclusive o status 304 usado para falhas de
  persistência — são tratados como comportamento a ser preservado e
  documentado pelos testes, não como bug a corrigir.
- Nenhuma mudança de endpoint, payload ou DDL será feita; portanto a coleção
  Postman e o script de esquema permanecem intactos.
- A medição de cobertura usa a ferramenta nativa do ecossistema de
  linguagem do projeto, sem adicionar infraestrutura de CI nesta feature.
- As prioridades das histórias refletem a ordem pedida: regras de negócio
  internas (P1), fronteiras com contratos/erros (P2), portão de cobertura
  (P3).
