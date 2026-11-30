# Pesquisa Técnica: Geração de Metas e Requisitos via Ollama a partir do Objetivo

**Feature**: 004-kpi-metas-ollama | **Data**: 14/11/2026 | **Especificação**: [spec.md](./spec.md)

Nenhum `NEEDS CLARIFICATION` restou no `plan.md` — este documento registra as decisões técnicas derivadas da spec, das clarificações e das restrições da Constituição.

## R1 — Renomeação do endpoint de geração ("Gerar Estrutura")

- **Decisão**: rotas existentes em inglês kebab-case; a rota vira `POST /api/v1/kpis/{id}/generate-structure` e o **nome de exibição** na documentação/Postman passa a ser **Gerar Estrutura**. A rota antiga `generate-requirements` é removida (mudança de contrato da própria spec).
- **Justificativa**: mantém a convenção de paths do projeto (`health`, `generate-requirements` → inglês) enquanto a spec define o nome human-readable em PT-BR (Constituição VI: comunicação PT-BR; identificadores em inglês).
- **Alternativas avaliadas**: manter o path antigo e renomear só o rótulo (rejeitado — a spec pede renomear o endpoint); path PT-BR `/gerar-estrutura` (rejeitado — inconsistente com os demais paths).

## R2 — Valores e armazenamento dos status por etapa

- **Decisão**: gravar e expor exatamente os valores da spec: `CRIADO`, `Gerando Metas`, `Falha Metas`, `Gerando Requisitos`, `Falha Requisitos`, `PROCESSADO`. Coluna `kpi.status` alargada de `VARCHAR(15)` para `VARCHAR(20)` (maior valor: `Gerando Requisitos` = 18 chars). Constantes em `models/` com identificador em inglês e valor PT-BR (`StatusGerandoMetas = "Gerando Metas"` etc.). O status genérico `FALHA` é removido (substituído pelos das etapas — Premissas da spec).
- **Justificativa**: a spec trata esses valores como contrato de API visível; mapear para códigos internos exigiria camada extra sem benefício para PoC.
- **Alternativas avaliadas**: enum interno (ex.: `GOALS_RUNNING`) + tradução na borda (rejeitado — complexidade, dois lugares para manter).

## R3 — Tabela `trabalho_geracao` (fila que alimenta o agente)

- **Decisão**: nova tabela com uma linha por trabalho de etapa:

  ```sql
  CREATE TABLE IF NOT EXISTS trabalho_geracao (
    id                   INT UNSIGNED NOT NULL AUTO_INCREMENT,
    kpi_id               INT UNSIGNED NOT NULL,
    tipo                 VARCHAR(10)  NOT NULL,          -- 'META' | 'REQUISITO'
    origem               VARCHAR(10)  NOT NULL,          -- 'AUTOMATICA' | 'MANUAL'
    reset                TINYINT(1)   NOT NULL DEFAULT 0,
    objetivo             TEXT         NULL,              -- snapshot p/ etapa META
    tipo_meta            VARCHAR(50)  NULL,              -- snapshot p/ etapa META
    periodicidade        VARCHAR(30)  NULL,              -- snapshot p/ etapa META
    tecnico              INT UNSIGNED NULL,              -- p/ etapa REQUISITO
    naotecnico           INT UNSIGNED NULL,              -- p/ etapa REQUISITO
    status               VARCHAR(20)  NOT NULL DEFAULT 'PENDENTE',  -- PENDENTE|EM_PROCESSAMENTO (16 chars)|CONCLUIDO|FALHA
    tentativas_falha     INT UNSIGNED NOT NULL DEFAULT 0,
    ultimo_erro          TEXT         NULL,
    data_ultima_tentativa DATETIME    NULL,
    data_criacao         DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    CONSTRAINT fk_trabalho_kpi FOREIGN KEY (kpi_id) REFERENCES kpi (id) ON UPDATE CASCADE ON DELETE CASCADE,
    INDEX idx_trabalho_elegivel (status, tentativas_falha, data_ultima_tentativa)
  ) ENGINE=InnoDB;
  ```

- **Justificativa**: a spec exige tabela registrando o comportamento e alimentando o agente; o estado de retentativa **por etapa** (FR-017: reprocessar só a etapa errada) precisa viver no trabalho, não em `kpi` — o `Cooldown(tentativas)` existente é reusado como função pura sobre as colunas do trabalho. `kpi.status` permanece como **projeção** para visibilidade do chamador.
- **Alternativas avaliadas**: reaproveitar as colunas de retry de `kpi` (rejeitado — não distinguem a etapa falha); fila em memória (rejeitado — perde trabalhos no restart, sem persistência auditável).

## R4 — Sequência, elegibilidade e retomada do agente

- **Decisão**: o agente varre `trabalho_geracao` em vez de `kpi` (função `ListarTrabalhosPendentes`):
  1. Trabalhos `PENDENTE` são sempre elegíveis; `FALHA` é elegível segundo o cooldown existente (15 min até 5 tentativas, depois 24 h) aplicado às colunas do trabalho.
  2. Trabalho `REQUISITO` só é elegível quando **não existe** trabalho `META` do mesmo KPI em `PENDENTE`, `EM_PROCESSAMENTO` ou `FALHA` (garante a sequência e a interrupção em falha de metas — FR-009/FR-017).
  3. Claim atômico **por KPI** mantido (003) — serializa etapas e evita agente × manual concorrentes.
  4. **Retomada (FR-017)**: na inicialização, trabalhos `EM_PROCESSAMENTO` são re-enfileirados para `PENDENTE` (o claim era em memória; nenhum processo sobrevive ao restart) e `kpi.status` volta ao estado coerente da etapa.
  5. Ao iniciar uma etapa: `kpi.status` → `Gerando *`; falha → trabalho `FALHA` + `kpi.status` → `Falha *` + `tentativas_falha++`/`ultimo_erro`/`data_ultima_tentativa` no trabalho; sucesso da META → libera o REQUISITO; sucesso de ambos os históricos → `PROCESSADO`.
- **Justificativa**: espelha as regras de retentativa/claim já testadas da 003, apenas movendo o elo de decisão para a fila; atende "reexecução sensível aos status novos".
- **Alternativas avaliado**: encadear removendo o trabalho de requisições até o sucesso das metas (rejeitado — perde o registro pendente e complica a retomada); processar etapas em paralelo (rejeitado — spec exige sequência; Constituição V proíbe paralelismo não limitado).

## R5 — Armazenamento de `objetivo`, `tipo_meta` e `periodicidade`

- **Decisão**: `objetivo TEXT NOT NULL` torna-se coluna de `kpi` (base da geração de metas, reuso em retentativas e exposição nas consultas — FR-018). `tipo_meta`/`periodicidade` saem de `kpi` e são gravados **como snapshot no trabalho da etapa META** (FR-007 — "registrados dentro do processo ollama de metas"): o prompt e a auditoria de cada execução usam os valores daquela execução.
- **Justificativa**: o objetivo é atributo estável do KPI (precisa sobreviver a qualquer trabalho); tipo/periodicidade são parâmetros da execução de geração (trabalhos diferentes podem tê-los diferentes).
- **Alternativas avaliadas**: manter em `kpi` com outra semântica (rejeitado — spec proíbe na tabela de KPI); tabela de parâmetros separada (rejeitado — overengineering para PoC).

## R6 — Anti-duplicidade de metas e requisitos (FR-021 — regra principal)

- **Decisão**: duas camadas:
  1. **Aplicação**: dedup em memória antes do INSERT — metas por `(ano, periodo_referencia)` dentro do conjunto do KPI; requisitos por `codigo` dentro do conjunto do KPI; itens já existentes no banco são filtrados quando `reset=false` (merge: existentes + novos distintos).
  2. **Banco**: índices únicos `uq_meta_kpi_periodo (kpi_id, ano, periodo_referencia)` e `uq_requisito_kpi_codigo (kpi_id, codigo)` como garantia final; `INSERT` usa omissão de duplicata controlada (`INSERT IGNORE`/checagem) para que corridas nunca gerem repetidos.
- **Justificativa**: alinha com Constituição V ("retries não duplicam dados"); funciona para resposta do modelo já duplicada, chamadas repetidas do usuário e corrida agente×manual.
- **Alternativas avaliadas**: hash de conteúdo completo (rejeitado — metas idênticas em valores diferentes campos não são o caso; identidade lógica basta); dedup só no banco (rejeitado — mensagens de log/contagem de "novos registros" ficariam obscuras).

## R7 — Template do Ollama para metas

- **Decisão**: novo método em `ollama/client.go` — `GenerateGoals(ctx context.Context, prompt string) (string, error)` — construído sobre o **mesmo** builder de request (`api/generate`, `Temperature: 0.3`, `Stream: false`, timeout via `OLLAMA_TIMEOUT` + `context.Context`), e novo método na interface `RequirementGenerator` (fakes dedicados por etapa). O **template de prompt** (instrução PT-BR pedindo JSON no shape de `metas_sugeridas` + campos `objetivo`, `tipo_meta`, `periodicidade`, nome/descrição do KPI) é montado em `service/` (orquestração) como payload JSON — mesmo padrão do `kpiJSON` atual. O Modelfile versionado (`scripts/Modelfile`) mantém o system base e o nome `kpi-requirement-generator`; a instrução específica de metas vai no prompt da chamada.
- **Justificativa**: Constituição V exige confinamento em `ollama/client.go` com timeout; padronizar o parse (extrai JSON `{...}` da resposta, igual `parseRequirementsResponse`) reusa o caminho já testado.
- **Alternativas avaliadas**: novo modelo/Modelfile para metas (rejeitado — quebra o fluxo de instalação documentado; o system do Modelfile já manda gerar metas); chamar `GenerateRequirements` existente para metas (rejeitado — nome enganoso e fakes/falhas das duas etapas ficariam acoplados).

## R8 — Payload de requisições com quantidades

- **Decisão**: o payload enviado ao Ollama para a etapa REQUISITO passa a incluir `tecnico`/`naotecnico` quando informados no trabalho (parsing: a instrução no prompt pede exatamente N técnicos e M não técnicos) e **sempre** inclui `objetivo` do KPI como contexto do produto. Sem quantidades (criação automática ou chamada sem os campos com `resetRequisitos=false`), o prompt não impõe limite — o modelo decide (Assumption da spec).
- **Justificativa**: a spec faz `tecnico`/`naotecnico` serem opcionais; o objetivo é a informação central do produto e enriquece os requisitos.
- **Alternativas avaliadas**: exigir quantidades sempre (rejeitado — quebra a criação automática); não enviar objetivo para requisitos (rejeitado — perde contexto; a spec só restringe o payload do endpoint, não o interno).

## R9 — Validação condicional no endpoint Gerar Estrutura

- **Decisão**: validação em `handlers/` (entrada) + blindagem em `service/` (defesa em profundidade), mensagens PT-BR:
  - `tipo=meta`: `objetivo` **obrigatório** se `resetMetas=true`; `resetRequisitos`, `tecnico`, `naotecnico` → rejeição (campo fora do escopo).
  - `tipo=requisito`: ao menos um de `tecnico|naotecnico` **obrigatório** se `resetRequisitos=true`; `objetivo`, `resetMetas` → rejeição.
  - `resetMetas=false` + `objetivo` informado → atualiza `kpi.objetivo` na transação de abertura do trabalho; ausente → usa o valor gravado.
  - `tipo=requisito` exige metas já concluídas para o KPI (bloqueia se existe trabalho META elegível/falho) — sequência FR-009.
  - Requisição duplicada em andamento (claim/cooldown) → 409 com envelope PT-BR (padrão 003).
- **Justificativa**: FR-013/FR-019/FR-020 — erros cedo evitam trabalhos inválidos na fila; dupla validação protege contra chamadas internas futuras.
- **Alternativas avaliadas**: validar só no service (rejeitado — Constituição I pede validação em `handlers` antes de persistir); validação só por documentação (rejeitado — não testável).

## R10 — Respostas: criação reduzida, consultas, remoção de `kpi_analisado`

- **Decisão**: novo struct `CreateKPIResponse` (`created_at, id, nome, descricao, status` exatamente — SC-007) com `MarshalJSON` PT-BR reusando o helper de data existente. `KPIResponse` (consultas) ganha `objetivo` e **mantém** os campos restantes que a spec não removeu (incluindo `status`/`erro_processamento`). `GeneratedRequirements` perde o campo `KPIAnalisado`/`kpi_analisado` por completo (o parse da resposta do Ollama não o utiliza; JSON do modelo com campos desconhecidos é ignorado). `CompleteKPIResponse` mantém a lógica `omitempty` de `requisitos_gerados`.
- **Justificativa**: SC-007/SC-008/FR-016/FR-018; remover o campo do struct (e não só não populá-lo) evita resíduo morto e testes órfãos.
- **Alternativas avaliadas**: DTO separado só para resposta de criação mantendo `CreateKPIRequest` (rejeitado — a resposta nunca foi o request; struct dedicado é mais limpo); `json:"-"` no `kpi_analisado` (rejeitado — deixa código morto).

## R11 — Remoção de `formula_calculo` e `unidade_medida_kpi`

- **Decisão**: remoção em todo o projeto na mesma mudança: struct `KPI`, `KPIRequest` (payload ao Ollama), `CreateKPIRequest`, validações, queries/colunas de `kpi` no DDL, payload/respostas do Postman e docs (`endpoints`, `dados`, README). `unidade_medida` do **indicador** (entidade separada) permanece.
- **Justificativa**: FR-008 ("código e banco"); Constituição II exige DDL sincronizado.
- **Alternativas avaliadas**: manter como deprecated (rejeitado — spec diz remover).

## R12 — Migração e dados históricos

- **Decisão**: DDL alterado in-place de forma idempotente (recriação do schema PoC); `scripts/reset.sql` atualizado para o novo estado (drop/criação alinhados). Sem migração de dados históricos — mesma prática da 003 (`Premissas`: dados de exemplo podem ser descartados). Remoção de colunas `tipo_meta`/`periodicidade`/`formula_calculo`/`unidade_medida_kpi` de `kpi` é **drop efetivo** na recriação (ambiente reconstruído do zero).
- **Justificativa**: Constituição II (DDL idempotente, fonte única) + precedente aprovado na 003.
- **Alternativas avaliadas**: scripts de migração versionados com ALTER (rejeitado — PoC sem histórico a preservar; custo sem benefício).

## R13 — Escopo de testes e gate de cobertura

- **Decisão**: fases de teste por comportamento — (a) validação condicional do Gerar Estrutura, (b) criação sem metas + enfileiramento, (c) dedup em memória + índices (sqlmock), (d) sequência/eligibilidade/retomada do agente, (e) transições de status por etapa, (f) parse do template de metas, (g) remoção de `kpi_analisado` e shape da resposta de criação, (h) contrato Postman. Fakes estreitos (`RequirementGenerator` com `GenerateRequirements` + `GenerateGoals` independentes) — falha de uma etapa testável sem a outra.
- **Justificativa**: Constituição III red-green + ≥ 80%; docs `testes.md` enumerados na mesma mudança (Constituição IV — lição do T050/T051).
- **Alternativas avaliadas**: E2E com Ollama real no gate (rejeitado — hardware limitado; 003 já valida sem Ollama).

## R14 — Intervalo de varredura e carga do agente

- **Decisão**: manter o intervalo de ticker da 003 (`intervaloVarredura` existente) e o processamento de **1 trabalho por ciclo com claim por KPI** — a fila nova não muda a política de carga; trabalhos de um mesmo KPI nunca rodam em paralelo; sequencial metas→requisitos garante 1 chamada Ollama por vez.
- **Justificativa**: Constituição V (sem paralelismo não limitado, hardware antigo); sem SLA (003).
- **Alternativas avaliadas**: worker pool por trabalho (rejeitado — quebra sequência e saturaria CPU).

## R15 — Status codes de erro da Gerar Estrutura (análise `/speckit.analyze`, I1)

- **Decisão**: `id` não numérico → **400 `"ID inválido"`** (preserva a convenção usada por `GET/PUT/DELETE /kpis/{id}` e pelo antigo `generate-requirements`); KPI inexistente → **404** com corpo padrão (o legado respondia **304** sem corpo; como a resposta nova é ack JSON assíncrono, 304 deixaria de transportar erro observável). *Breaking change documentado* em `docs/endpoints.md` §5.
- **Justificativa**: Constituição I exige contrato preciso e coerente com os demais endpoints; 304 sem corpo era a solução do endpoint síncrono, incompatível com o ack JSON.
- **Alternativas avaliadas**: manter 304 p/ inexistente (rejeitado — não transporta a mensagem PT-BR do envelope); 404 p/ id não numérico (rejeitado — quebra a convenção do resto da API).

## R16 — Precedência do `id` de rota × corpo (análise `/speckit.analyze`, A1)

- **Decisão**: o `id` da **rota** prevalece como identificador do recurso; o `id` do corpo (exigido pela spec no payload) deve ser **igual** ao da rota. Ausente no corpo → 400 `"campo 'id' é obrigatório"`; divergente → 400 `"id do corpo difere do id da rota"`. Nenhuma chamada é despachada com divergência silenciosa.
- **Justificativa**: dois portadores do mesmo valor sem regra geram comportamento indefinido (A1 da análise); validação barata e testável (Constituição I).
- **Alternativas avaliadas**: remover `id` do corpo (rejeitado — a spec exige o campo no payload); ignorar o corpo divergente (rejeitado — esconde erro do chamador).

## R17 — Atomicidade da criação × gravação dos trabalhos (análise `/speckit.analyze`, U3)

- **Decisão**: KPI e os 2 trabalhos `META`/`REQUISITO` são gravados na **mesma transação** (rollback atômico: nunca existe KPI `CRIADO` sem trabalhos por falha de gravação). A **notificação** ao agente (sinalização para ciclo imediato) é **best-effort**: qualquer trabalho `PENDENTE` não notificado é processado pela **varredura do ticker** no próximo ciclo. Mesma regra na Gerar Estrutura: `UPDATE kpi.objetivo` + INSERT do trabalho na mesma transação (FR-020).
- **Justificativa**: caso de borda da spec (criação falha → nenhum trabalho gravado) generalizado para pós-commit; elimina o estado órfão `CRIADO` sem fila.
- **Alternativas avaliadas**: enqueue pós-commit com retry (rejeitado — a janela de KPI órfão persiste, complexidade sem necessidade); fila em memória (rejeitado — R3).
