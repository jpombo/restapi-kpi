# Pesquisa de Implementação: Sugestão de Tarefas via Ollama (006-kpi-tasks-ollama)

- **Data**: 25/11/2026
- **Entrada**: `spec.md` (todas as Clarificações resolvidas — 0 markers pendentes)
- **Escopo**: resolver as decisões técnicas abertas antes do design da Fase 1. Nenhum `NEEDS CLARIFICATION` restante na spec.

---

## R1 — Formato do prompt e saída do Ollama

- **Decision**: Novo método `GenerateTasks(ctx, prompt)` em `ollama/client.go` sobre o **mesmo builder/transporte** já usado por `GenerateGoals`/`GenerateRequirements` (timeout `OLLAMA_TIMEOUT`, context). O prompt é montado no `service/` no estilo validado pelo usuário — bloco "Metas" em lista numerada (`1. **título**: descrição`) — mais cláusula explícita de saída: apenas JSON `{"tarefas":[{"titulo":"...","descricao":"..."}]}`. A resposta é decodificada com `json.Unmarshal` estrito: objeto com array `tarefas` não vazio de itens com `titulo` e `descricao` não vazios; qualquer desvio = erro de parse.
- **Rationale**: precedente direto `parseMetasResponse`/`GenerateGoals` (feature 004) — contrato JSON validado, sem parsing de texto livre (o exemplo markdown original do usuário foi substituído pela decisão de JSON na Clarificação de 25/11/2026). Reuso do builder garante timeout e conformidade com a Constituição V sem código novo de transporte.
- **Alternatives considered**: (a) parser do formato texto livre "Tarefa N: + bullets" — rejeitado: frágil a variações do modelo, sem validação possível; (b) método isolado com próprio `http.Client` — rejeitado: violaria o confinamento de `ollama/client.go` (Constituição V).

## R2 — Anti-duplicidade por descrição (duas camadas)

- **Decision**: (1) **camada de aplicação**: antes de persistir, `SELECT` das tarefas existentes do KPI + filtro em memória (mesmo padrão de `DedupMetas`/`DedupRequisitos` em `service/dedup.go`), descartando descrições já gravadas **e** repetidas dentro da própria resposta do modelo (primeira ocorrência vence); (2) **camada de DDL**: `UNIQUE KEY uq_tarefa_kpi_descricao (kpi_id, descricao)` na tabela `tarefa` com `descricao VARCHAR(500)` (`utf8mb4`: 500×4+4 = 2004 bytes < limite de 3072 bytes do InnoDB para chave única).
- **Rationale**: é exatamente a arquitetura de duas camadas já adotada pelo FR-021 (dedup em memória + índices únicos), com identidade lógica definida pelo usuário = **descrição** dentro do KPI; `VARCHAR(500)` comporta a soma dos bullets do exemplo (~100–300 chars) e permite chave única completa (prefixo de índice não serviria para igualdade exata).
- **Alternatives considered**: (a) dedup só por aplicação — rejeitado: perde a garantia em escritas concorrentes; (b) `TEXT` + dedup só por aplicação — rejeitado: `TEXT` não aceita chave única sem prefixo; (c) dedup por `titulo` — rejeitado: a definição acordada é por descrição.

## R3 — Trava única: estado derivado da persistência

- **Decision**: a trava **não** usa coluna/flag nova: "já existe geração" = `EXISTS (SELECT 1 FROM tarefa WHERE kpi_id = ?)` — ≥1 linha persistida engata a trava; 0 linhas não engata (semântica decidida em 25/11/2026). A verificação acontece no serviço, na mesma transação do enfileiramento, e produz o erro tipado de rechamada.
- **Rationale**: derivar da persistência torna o estado **impossível de divergir** (não há flag para esquecer em rollback) e implementa exatamente a regra "uma vez **criada as tarefas**…"; rejeição em 409 satisfaz a Constituição V ("clearly rejected on retry") com o precedente de `ErrKPIEmProcessamento`/`ErrCooldownAtivo`.
- **Alternatives considered**: (a) coluna `tarefas_geradas` em `kpi` — rejeitado: estado duplicado passível de dessincronização, alarga contrato do KPI (risco apontado no assess); (b) linha na fila com status `CONCLUIDO` como trava — rejeitado: não cobre o caso "0 tarefas" (trabalho concluído sem tarefas) e mistura fila com estado de negócio; (c) 200 idempotente na rechamada — rejeitado na Clarificação (409).

## R4 — Integração com a fila e o agente (tipo `TAREFA`)

- **Decision**: o endpoint enfileira um registro em `trabalho_geracao` com `tipo='TAREFA'` (`VARCHAR(10)` comporta), `origem='MANUAL'`, `reset=0`, **sem snapshot** (os inputs — as metas — são lidos na execução). Alterações no agente: (a) `IniciarEtapa` projeta `GERANDO_TAREFAS` para `tipo=TAREFA` (hoje só projeta "Gerando Metas"/"Gerando Requisitos"); (b) `ElegivelTrabalho` bloqueia `TAREFA` apenas enquanto existir trabalho `META` aberto do mesmo KPI (a meta é a entrada da etapa); trabalho `REQUISITO` aberto NÃO bloqueia `TAREFA` — cooldown/etapa de requisitos não interfere em `generate-tasks` (alinha com spec L96/L149); (c) `ListarTrabalhosPendentes`/ciclo inalterados (1 trabalho por ciclo, claim por KPI); (d) `ReenfileirarTrabalhosInterrompidos` cobre `EM_PROCESSAMENTO` de qualquer tipo (retomada já é genérica). Interação conhecida: com fila única, um `TAREFA` pode aguardar atrás de um `REQUISITO`/`META` — nesse intervalo o KPI pode exibir transitoriamente outra status antes de `GERANDO_TAREFAS`; a serialização por claim preserva a integridade.
- **Rationale**: reutiliza 100% da infraestrutura de fila/retry/cooldown/claim provada nas features 003/004 — a Opção B escolhida no assess; nenhuma mudança de política de retentativa; 1 trabalho por ciclo preserva a orçamento de hardware (Constituição V).
- **Alternatives considered**: (a) endpoint síncrono chamando o Ollama — rejeitado: 6–10 min de latência mataria a conexão (`WriteTimeout` já ajustado por isso) e violaria a assincronia validada; (b) fila separada de tarefas — rejeitado: superfície nova sem ganho (mesmas regras de retry/claim); (c) processar tarefas no mesmo ciclo das metas — rejeitado: desnecessário e concorreria pelo claim.

## R5 — Fluxo de status (`GERANDO_TAREFAS` ↔ `PROCESSADO`)

- **Decision**: transições:
  - aceite do endpoint (transação única: valida pré-condições → grava `status='GERANDO_TAREFAS'` → enfileira `TAREFA`) → ack 200;
  - **sucesso** da etapa → `FinalizarEtapaSucesso(..., StatusProcessado, ...)` com inserção das tarefas na mesma transação → `PROCESSADO`;
  - **falha** da etapa → nova projeção: `kpi.status='PROCESSADO'` + `kpi.ultimo_erro=<motivo PT-BR>` (expõe o motivo no campo `erro_processamento` já existente — coluna `ultimo_erro`, Clarificação 25/11) + `trabalho.status='FALHA'` + `tentativas_falha`/`data_ultima_tentativa` (retry por cooldown via `ElegivelTrabalho` — independente do status do KPI, confirmado no código).
  - Durante a etapa, consultas refletem `GERANDO_TAREFAS`; chamadas concorrentes (gerar estrutura/tarefas) recebem 409 pelo claim/status.
- **Rationale**: implementa literalmente as Clarificações 25/11 (sucesso/falha voltam a `PROCESSADO`; motivo visível; registro não concluído na falha); não introduz valor novo de status de falha (não há `FALHA_TAREFAS` — decisão do usuário); reusa o mecanismo de `ultimo_erro`/`erro_processamento` da feature 004 (FR-018).
- **Alternatives considered**: (a) status `Falha Tarefas` — rejeitado na Clarificação (usuário escolheu voltar a `PROCESSADO`); (b) falha sem gravar `ultimo_erro` — rejeitado: consumidor não distinguiria "nunca gerado" de "geração falhou" (SC-005).

## R6 — Pré-condições e contrato de erros (409 distintos)

- **Decision**: ordem de verificação no serviço (mensagem PT-BR própria para cada caso):
  1. ID não numérico → **400** `"ID inválido"`; KPI inexistente → **404** `ErrKPINaoEncontrado`;
  2. **sem metas** (não processado / `Gerando Metas` / `Falha Metas` — equivalente a lista vazia) → **409** `"KPI possui problemas: nenhuma meta registrada para geração de tarefas"` — o Ollama **nunca** é acionado (reuso da semântica de `ErrMetasPendentes`, elevada de 400→409 por decisão do usuário);
  3. **trava** (≥1 tarefa persistida) → **409** `"Tarefas já geradas para este KPI"` (novo `ErrTarefasJaGeradas`);
  4. **em andamento** (`GERANDO_TAREFAS` ou claim ocupado) → **409** `ErrKPIEmProcessamento` (mensagem já existente);
  5. **cooldown** (trabalho `TAREFA` em FALHA aguardando) → **409** `ErrCooldownAtivo` (mensagem já existente);
  6. `resetMetas=true` com tarefas → **409** (novo `ErrResetBloqueadoPorTarefas`).
  Sucesso → **200** com ack. Erros inesperados → **500** com mensagem amigável PT-BR (padrão `respondWithError`).
- **Rationale**: mapeamento 1:1 com as Clarificações e com o precedente do `GerarEstrutura` (switch de `errors.Is` no handler); mensagens já existentes são reaproveitadas para não divergir de contrato.
- **Alternatives considered**: (b) 400 para "sem metas" (precedente `ErrMetasPendentes`) — rejeitado: usuário escolheu 409; (c) corpo com enum de código de erro — rejeitado: nenhum endpoint atual usa enum (consistência).

## R7 — Contrato do `GET /api/v1/kpis/{id}` e da resposta de tarefas

- **Decision**: `CompleteKPIResponse` ganha `Tarefas []TaskResponse \`json:"tarefas,omitempty"\`` — omitido quando nunca gerado, lista completa sem paginação; `TaskResponse = {id, titulo, descricao, data_criacao}` com `data_criacao` no formato PT-BR já usado pelas datas de resposta (`FormatDataHoraPTBR`). O ack de geração = `{success, message, trabalho_id, kpi_id, status}` (mesmos campos do `GerarEstruturaResponse`, sem `tipo`).
- **Rationale**: Clarificações 25/11 (campo aditivo `tarefas`, omitempty, sem paginação; ack por convenção); `omitempty` espelha `requisitos_gerados` (omitido quando nunca gerado) e mantém respostas de KPIs sem tarefas idênticas às atuais.
- **Alternatives considered**: (a) campo sempre presente (`[]`) — rejeitado: muda o payload atual de todo KPI sem tarefas (quebra estética do contrato, embora não funcional); (b) paginação — rejeitado: nenhum endpoint pagina hoje e o volume é PoC.

## R8 — Persistência e DDL da tabela `tarefa`

- **Decision**: em `scripts/schema.sql` (na mesma mudança, idempotente):

```sql
DROP TABLE IF EXISTS tarefa;
-- (na ordem: tarefa antes de kpi)
CREATE TABLE IF NOT EXISTS tarefa (
    id          INT UNSIGNED NOT NULL AUTO_INCREMENT,
    kpi_id      INT UNSIGNED NOT NULL,
    titulo      VARCHAR(255) NOT NULL,
    descricao   VARCHAR(500) NOT NULL,
    data_criacao DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    CONSTRAINT fk_tarefa_kpi FOREIGN KEY (kpi_id) REFERENCES kpi (id)
        ON UPDATE CASCADE ON DELETE RESTRICT,
    INDEX idx_tarefa_kpi (kpi_id),
    UNIQUE KEY uq_tarefa_kpi_descricao (kpi_id, descricao)
) ENGINE=InnoDB;
```

- **Rationale**: espelha o padrão das tabelas `meta`/`requisito_kpi` (FK RESTRICT, índice por KPI + chave única de identidade lógica); `DROP IF EXISTS` na ordem inversa das FKs mantém o reexecutável do PoC (Constituição II); FK RESTRICT implementa "exclusão do KPI bloqueada enquanto houver tarefas" sem endpoint de exclusão (não existe DELETE hoje).
- **Alternatives considered**: (a) coluna de flag de trava em `kpi` — rejeitado (R3); (b) `ON DELETE CASCADE` — rejeitado: destruiria tarefas silenciosamente (spec exige bloqueio); (c) FK para `meta` (tarefa→meta) — rejeitado: lista plana decidida (sem vínculo individual).

## R9 — Orçamento de hardware e concorrência

- **Decision**: nenhuma mudança de paralelismo: a etapa `TAREFA` roda pelo agente (1 trabalho por ciclo, claim por KPI), compartilhando o mesmo limite das demais gerações; endpoint só enfileira (nunca chama Ollama); varredura de 60 s inalterada. Custo adicional = 1 chamada de Ollama **por geração manual** (não automática em massa): só há chamada quando o consumidor aciona o endpoint, e a trava impede repetição.
- **Rationale**: Constituição V (sem paralelismo ilimitado, CPU satura) + validação do assumption "orçamento de hardware" em 25/11/2026; carga só sob demanda é o cenário de menor impacto possível.
- **Alternatives considered**: (a) geração automática de tarefas junto ao `PROCESSADO` — rejeitado: spec exige acionamento explícito em momento diferente da criação; (b) chamadas paralelas de tarefas para vários KPIs — rejeitado: violaria a Constituição V.

## R10 — Cobertura de teste e isolamento

- **Decision**: fronteiras estreitas já existentes são reaproveitadas: Ollama atrás da interface de serviço (fake devolve JSON válido/inválido/vazio), MySQL via sqlmock (novo padrão de insert/lista/`EXISTS` de tarefa), handler via `httptest` com provider fake. Cenários red-green: 409 de cada pré-condição, transição de status em sucesso/falha, dedup (existente + intra-resposta), trava com ≥1 e com 0 tarefas, `resetMetas` bloqueado, campo `tarefas` presente/ausente.
- **Rationale**: Constituição III (red-green, ≥ 80%, fakes sem servidor vivo) — mesmos mecanismos das features 003/004, zero dependência nova.
- **Alternatives considered**: teste E2E com Ollama real — mantido apenas como validação manual opcional no `quickstart.md`, nunca como gate (ambiente sem Ollama deve construir/testar — Constituição, Additional Constraints).
