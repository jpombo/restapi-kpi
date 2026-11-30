# Especificação da Feature: Documentação do Projeto restapi-kpi

**Feature Branch**: `001-project-documentation`

**Criado**: 08/11/2026

**Status**: Draft

**Entrada**: Descrição do usuário: "Criar documentação do projeto, utilizar o código atual do projeto, evidenciar as fronteiras do projeto entrada: chamadas dos endpoints (router.go), processamento: chamada do Ollama, persistencia dos dados (salvar dados no MySQL) e por fim retornar para o chamador o status do processamento, por favor também gere/atualize o README.MD do projeto (mencionando que o mesmo é uma PoC de estudo)"

## Clarificações

### Sessão 08/11/2026

- Q: Quando a escrita da documentação revelar divergências entre o código, a
  coleção de validação (`scripts/postman_collection.json`) e o DDL
  (`scripts/schema.sql`), o que esta feature deve fazer? → A: Somente reportar
  as divergências na documentação/PR, sem alterar código, coleção ou DDL.
- Q: A documentação das quatro fronteiras do sistema deve incluir um diagrama
  visual de fluxo além do texto? → A: Diagrama de fluxo em texto versionável
  (ex.: Mermaid) embutido na documentação.
- Q: Quando o spec diz que a documentação deve "ser mantida em sincronia" com
  código, coleção e DDL (FR-010), e ao mesmo tempo que divergências devem
  apenas ser reportadas sem corrigir artefatos, qual é a precedência entre as
  duas regras? → A: Sincronia = doc reflete o código; divergência
  artefato×código é reportada, nunca corrigida nesta feature.
- Q: O Ollama deve ser documentado como pré-requisito obrigatório para rodar o
  projeto, ou como dependência opcional cuja ausência não impede o serviço de
  funcionar? → A: Opcional — serviço roda sem ele; README documenta o que
  funciona e o que retorna 304.
- Q: Quando a documentação e a coleção de validação divergirem sobre um
  endpoint, qual fonte é a autoritativa para o critério de aceite SC-004?
  → A: Código (`routes/route.go` + handlers) — implementação real; coleção e
  doc derivam dele.
- Q: Onde e em que formato as divergências encontradas entre código, coleção e
  DDL devem ser registradas? → A: Descrição do PR + seção "Divergências
  encontradas" em `docs/dados.md`.
- Q: O critério SC-005 ("1 de 1 revisores identifica a natureza de PoC sem
  perguntar") é verificável de forma objetiva, ou deve ser reformulado em algo
  mensurável? → A: Reformular: README contém menção explícita de "PoC de
  estudo" + aviso de propósito de estudo em seção visível (verificável por
  leitura).

## Cenários de Usuário e Testes *(obrigatório)*

### User Story 1 - Compreensão das fronteiras do sistema (Prioridade: P1)

Como novo desenvolvedor ou revisor do projeto, eu preciso de uma documentação
que evidencie as quatro fronteiras do sistema, para entender rapidamente onde
cada responsabilidade começa e termina:

1. **Entrada**: chamadas dos endpoints (definição das rotas).
2. **Processamento**: chamada ao Ollama para gerar requisitos.
3. **Persistência**: gravação dos dados no MySQL (transações).
4. **Retorno**: resposta ao chamador com o status do processamento.

**Por que esta prioridade**: sem esse mapa, nenhum outro documento é útil; é a base
para onboarding, revisões e para manter a separação de camadas exigida pela
constituição do projeto.

**Teste independente**: pode ser testada isoladamente abrindo apenas o documento
de arquitetura/fronteiras e verificando que um leitor consegue apontar, para
cada fronteira, o que entra, o que sai e qual é a responsabilidade, sem ler o
código-fonte.

**Cenários de aceitação**:

1. **Given** a documentação de fronteiras existe, **When** o leitor consulta a
   seção de entrada, **Then** ele encontra todos os endpoints expostos com
   método, caminho e propósito.
2. **Given** a documentação de fronteiras existe, **When** o leitor consulta a
   seção de processamento, **Then** ele entende que a geração de requisitos é
   feita via Ollama, que pode ser assíncrona e está sujeita a timeout.
3. **Given** a documentação de fronteiras existe, **When** o leitor consulta a
   seção de persistência, **Then** ele encontra as transações de gravação (KPI,
   metas, requisitos) e a regra de rollback em caso de falha.
4. **Given** a documentação de fronteiras existe, **When** o leitor consulta a
   seção de retorno, **Then** ele encontra os status retornados ao chamador
   para sucesso e para falha de persistência.

---

### User Story 2 - README do projeto como porta de entrada (Prioridade: P2)

Como visitante do repositório, eu preciso de um README.md atualizado que
declare que o projeto é uma PoC de estudo e que me permita entender o propósito,
subir o ambiente e validar os endpoints usando apenas o conteúdo do README.

**Por que esta prioridade**: o README é a primeira (e por vezes única) fonte consultada;
ele também é exigido pela constituição do projeto (Princípio IV).

**Teste independente**: pode ser testada seguindo exclusivamente as instruções do
README em uma máquina limpa até ter o serviço respondendo e um endpoint
validado via coleção Postman.

**Cenários de aceitação**:

1. **Given** o repositório está aberto, **When** o leitor abre o README.md,
   **Then** ele lê explicitamente que o projeto é uma Proof of Concept (PoC) de
   estudo.
2. **Given** o README está completo, **When** o leitor segue o passo a passo de
   configuração, **Then** ele consegue preparar banco, variáveis de ambiente e
   subir o serviço.
3. **Given** o README está completo, **When** o leitor consulta a lista de
   endpoints, **Then** ela corresponde aos endpoints existentes no código.

---

### User Story 3 - Referência executável de endpoints e banco (Prioridade: P3)

Como quem valida o projeto, eu preciso de uma referência de endpoints (payloads,
respostas, códigos de status) alinhada à coleção Postman e ao DDL do banco,
para reproduzir as validações sem inspecionar o código.

**Por que esta prioridade**: depende das fronteiras já documentadas (P1) e completa o
pacote de documentação, mas o sistema já é utilizável sem ela.

**Teste independente**: pode ser testada executando cada chamada descrita na
referência contra o serviço em execução e obtendo os resultados esperados.

**Cenários de aceitação**:

1. **Given** a referência de endpoints existe, **When** o leitor executa a
   chamada de criação de KPI descrita, **Then** o serviço responde com o status
   documentado e o corpo corresponde ao documentado.
2. **Given** a referência existe, **When** ocorre falha de persistência,
   **Then** a documentação prevê o mesmo código de status retornado pelo
   serviço.
3. **Given** a referência existe, **When** o leitor compara com
   `scripts/postman_collection.json`, **Then** não há divergência de caminhos,
   métodos ou códigos de status.

---

### Casos de Borda

- O que acontece quando a documentação e o código divergem? A documentação deve
  ser tratada como desatualizada: a mudança de endpoint/schemas exige atualização
  documental no mesmo commit (constituição, Princípio IV).
- O que acontece quando o Ollama está indisponível ou lento? A documentação deve
  prever e explicar esse cenário (timeout, falha assíncrona sem afetar os inserts).
- O que acontece quando a geração de requisitos é assíncrona? O retorno ao
  chamador ocorre antes da conclusão; a documentação deve deixar claro que o
  status imediato refere-se à persistência do KPI/metas, não à geração.
- O que acontece quando a coleção Postman ou o DDL mudam sem a documentação?
  A revisão de PR deve bloquear a mudança (gates de qualidade da constituição).

## Requisitos *(obrigatório)*

### Requisitos Funcionais

- **FR-001**: A documentação MUST ser gerada a partir do código atual do
  projeto (não de suposições), refletindo rotas, camadas e fluxos reais.
- **FR-002**: A documentação MUST evidenciar as quatro fronteiras do sistema:
  entrada (endpoints/rotas), processamento (chamada ao Ollama), persistência
  (gravação no MySQL) e retorno do status ao chamador.
- **FR-003**: A fronteira de entrada MUST listar todos os endpoints existentes
  com método HTTP, caminho, propósito e códigos de status retornados.
- **FR-004**: A fronteira de processamento MUST descrever que a geração de
  requisitos é feita via Ollama, incluindo comportamento assíncrono na criação
  de KPI, chamada síncrona na geração para KPI existente e tratamento de
  timeout/indisponibilidade. As descrições dos dois fluxos (assíncrono e
  síncrono) MUST ser consistentes entre `docs/arquitetura.md` e
  `docs/endpoints.md`.
- **FR-005**: A fronteira de persistência MUST descrever as transações de
  gravação (KPI + metas; requisitos gerados), a atomicidade e o rollback em
  caso de falha.
- **FR-006**: A fronteira de retorno MUST documentar o que o chamador recebe em
  sucesso e em falha, incluindo o código de status HTTP aplicado a cada caso,
  bem como a forma da resposta em resultado vazio (ex.: listagem sem KPIs
  retorna lista vazia com `count: 0`).
- **FR-007**: O arquivo README.md MUST ser gerado/atualizado e MUST declarar
  explicitamente que o projeto é uma PoC de estudo.
- **FR-008**: O README MUST conter: propósito do projeto, pré-requisitos,
  configuração (variáveis de ambiente), subida do banco via script DDL,
  execução do serviço e lista de endpoints. Os pré-requisitos MUST distinguir
  o que é obrigatório (Go, MySQL) do que é opcional (Ollama), documentando
  explicitamente o que funciona sem Ollama (criação e consulta de KPI) e o que
  retorna falha controlada (geração de requisitos → 304), incluindo a nota de
  que o Ollama pode saturar 100% da CPU em máquinas antigas de dev. A seção de
  configuração MUST documentar apenas os nomes das variáveis de ambiente,
  nunca valores (senhas ou credenciais).
- **FR-009**: Toda a documentação MUST ser escrita em PT-BR, com datas no
  formato dd/mm/aaaa e valores monetários em R$ (formato brasileiro), conforme
  a constituição do projeto.
- **FR-010**: A documentação MUST ser mantida em sincronia com
  `scripts/postman_collection.json` e `scripts/schema.sql` (caminhos, métodos,
  payloads e schema). Precedência: sincronia é obrigação de escrita da
  documentação — a doc reflete o código como está. Divergências encontradas
  entre código, coleção e DDL MUST ser reportadas na documentação/PR; esta
  feature MUST NOT alterar código, coleção Postman nem DDL para corrigi-las,
  mesmo que a divergência permaneça após a entrega. O registro das
  divergências MUST ser feito na descrição do PR e na seção "Divergências
  encontradas" de `docs/dados.md`, no formato: artefato, item divergente,
  valor no código e valor no artefato.
- **FR-011**: A arquitetura em camadas (roteamento → handlers → serviço →
  banco/Ollama) MUST estar descrita de forma que um leitor consiga associar cada
  fronteira a sua responsabilidade, sem exigir leitura de código.
- **FR-012**: A documentação das fronteiras MUST incluir um diagrama de fluxo
  em texto versionável (ex.: Mermaid) evidenciando a sequência entrada
  (endpoints) → processamento (Ollama) → persistência (MySQL) → retorno do
  status ao chamador.

### Entidades-chave *(include if feature involves data)*

- **Documento de arquitetura/fronteiras**: descreve as 4 fronteiras do sistema,
  o fluxo de dados entre elas e os contratos de entrada/saída de cada uma.
- **README.md**: porta de entrada do repositório; propósito, preparação, endpoints,
  aviso de PoC.
- **Referência de endpoints**: método, caminho, payload, resposta e status por
  endpoint; espelha a coleção Postman.
- **Referência de dados (schema)**: espelha o DDL em `scripts/schema.sql`,
  explicando as tabelas envolvidas no fluxo (indicador, kpi, meta,
  requisito_kpi).

## Critérios de Sucesso *(obrigatório)*

### Resultados mensuráveis

- **SC-001**: 100% dos endpoints existentes no código aparecem documentados com
  método, caminho, propósito e status — zero endpoints faltantes ao comparar a
  documentação com o código.
- **SC-002**: Um novo desenvolvedor consegue, usando apenas o README, subir o
  ambiente e validar um endpoint com sucesso em até 15 minutos.
- **SC-003**: As 4 fronteiras (entrada, processamento, persistência, retorno)
  são identificáveis na documentação por um leitor sem conhecimento prévio do
  código, em leitura de até 10 minutos.
- **SC-004**: 100% dos caminhos/métodos/status descritos na documentação
  coincidem com a coleção de validação de endpoints fornecida com o projeto
  (zero divergências em comparação). Fonte autoritativa em conflitos: o código
  (`routes/route.go` + handlers); divergências da coleção ou da documentação
  em relação ao código entram no relatório de achados (somente relatório).
- **SC-005**: O README contém menção explícita de "PoC de estudo" e um aviso
  de propósito de estudo em seção visível (topo do documento) — verificável
  objetivamente por leitura, sem depender de opinião de revisor.
- **SC-006**: Toda a documentação é escrita em PT-BR (100% dos textos,
  excluindo identificadores de código), verificado por revisão.

## Premissas

- A documentação será escrita em PT-BR conforme o Princípio VI da constituição
  (comunicação do projeto); os títulos de seção do template em inglês são
  mantidos apenas por compatibilidade com o fluxo Spec Kit.
- "router.go" na descrição refere-se ao arquivo de rotas existente no projeto
  (`routes/route.go`), que define o roteamento dos endpoints.
- A documentação será composta por um README.md na raiz (porta de entrada) e
  pelos documentos complementares em uma pasta `docs/`: `docs/arquitetura.md`
  (fronteiras e diagrama), `docs/endpoints.md` (referência de endpoints) e
  `docs/dados.md` (referência de dados), mantendo o README conciso.
- A coleção Postman (`scripts/postman_collection.json`) e o DDL
  (`scripts/schema.sql`) já existentes são a base de comparação para sincronia;
  divergências encontradas devem ser reportadas, não silenciosamente corrigidas
  fora do escopo documental.
- Semântica de status atual do serviço é mantida como está (inclusive o uso de
  HTTP 304 para falha de persistência); a documentação descreve o comportamento
  real, sem propor alteração de API nesta feature.
- Escopo desta feature é somente documentação: nenhum código de produção,
  teste ou configuração de deploy é alterado.
