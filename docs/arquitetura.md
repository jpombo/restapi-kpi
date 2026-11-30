# Arquitetura do restapi-kpi

> Projeto **PoC de estudo** — veja o [README](../README.md) para propósito e
> aviso completo. Data desta documentação: 30/11/2026.

Este documento evidencia as **quatro fronteiras do sistema** e o fluxo de dados
entre elas, sem exigir leitura do código-fonte.

## Visão geral

O restapi-kpi é uma API REST que recebe requisições por endpoints, alimenta a
base de dados `restmetas` (MySQL) com KPIs e enfileira **trabalhos de geração**
(`trabalho_geracao`). Um **agente em segundo plano** executa o pipeline
**metas → requisitos** e, sob demanda, a etapa **tarefas** por meio do
Ollama, projetando o `status` por etapa no KPI e devolvendo ao chamador o
estado do processamento nas consultas.

## As quatro fronteiras

| # | Fronteira | Responsabilidade | Onde vive | Entra | Sai |
|---|-----------|------------------|-----------|-------|-----|
| 1 | **Entrada** | Receber as chamadas HTTP dos endpoints, validar o payload e encaminhar ao serviço | `routes/route.go` + `handlers/` | Requisições HTTP (JSON) | Resposta HTTP ao chamador |
| 2 | **Processamento** | Gerar metas, requisitos e tarefas de KPI por IA (Ollama), com timeout e tratamento de falha, etapa a etapa | `ollama/client.go` + `service/` | Snapshot do trabalho (JSON) | Metas, requisitos ou tarefas gerados (JSON) ou erro controlado |
| 3 | **Persistência** | Gravar dados e a fila de trabalhos em transações atômicas por etapa, com rollback em falha | `database/db.go` + `service/` | KPI, trabalhos, metas e requisitos | Linhas gravadas (ou rollback) |
| 4 | **Retorno** | Devolver ao chamador o estado do processamento (status por etapa) em JSON | `handlers/` | Resultado do serviço | Código HTTP + corpo JSON (200/400/404/409/500 conforme o endpoint — `docs/endpoints.md`) |

## Diagrama de fluxo

### 1. Criação de KPI (`POST /api/v1/kpis`) — enfileira, não gera

A resposta ao chamador refere-se à **persistência** do KPI e dos dois
trabalhos; as gerações seguem em segundo plano e não afetam o status
retornado. A criação **nunca chama o Ollama** (FR-001).

```mermaid
sequenceDiagram
    participant C as Chamador
    participant E as Entrada (routes/handlers)
    participant P as Persistência (MySQL)
    participant A as Agente (service/)

    C->>E: POST /api/v1/kpis (JSON)
    E->>E: valida payload (nome, indicador_id, tipo_meta, periodicidade, objetivo)
    E->>P: transação: INSERT kpi + INSERT trabalho META + INSERT trabalho REQUISITO
    alt indicador inexistente
        P-->>E: sql.ErrNoRows
        E-->>C: 404 Not Found (mensagem PT-BR do serviço)
    else falha na transação
        P-->>E: rollback
        E-->>C: 500 Internal Server Error (mensagem amigável + log)
    else sucesso
        P-->>E: commit
        E-->>C: 200 OK (exatamente 5 campos: created_at, id, nome, descricao, status="CRIADO")
        E->>A: notificação best-effort (ticker de 60 s cobre a perda)
    end
```

### 2. Pipeline automático metas → requisitos (agente em segundo plano)

O agente varre a fila `trabalho_geracao`, processa **um trabalho por ciclo**
(FR-012) e projeta o `status` do KPI a cada transição (FR-009/FR-010):

```mermaid
sequenceDiagram
    participant A as Agente (service/)
    participant P as Persistência (MySQL)
    participant O as Processamento (Ollama)

    loop a cada 60 s (e ciclo imediato no start)
        A->>P: SELECT trabalho PENDENTE/FALHA elegível (cooldown por etapa)
        alt existe trabalho elegível
            P-->>A: 1 trabalho (o mais antigo)
            A->>P: tx: status KPI → "Gerando Metas"|"Gerando Requisitos"|"GERANDO_TAREFAS"; trabalho EM_PROCESSAMENTO
            A->>O: gerar metas, requisitos ou tarefas (timeout OLLAMA_TIMEOUT)
            alt sucesso
                O-->>A: JSON (dedup antes do INSERT)
                A->>P: tx: DELETE opcional (reset) + INSERT conjunto + trabalho CONCLUIDO + status do KPI
            else falha (Ollama/JSON/persistência)
                O-->>A: erro
                A->>P: tx rollback: trabalho FALHA (contadores) + KPI "Falha Metas"|"Falha Requisitos" ou PROCESSADO (tarefas)
            end
        end
    end
```

- Sucesso da META → próximo trabalho `REQUISITO` (`Gerando Requisitos`);
  sucesso do REQUISITO → `PROCESSADO`.
- Falha **interrompe** o pipeline (requisitos não rodam); o retry é **só da
  etapa falha**, após o cooldown (FR-017).
- Reset manual (`Gerar Estrutura` com `reset=true`) re-enfileira a etapa e o
  `DELETE` do conjunto antigo acontece na transação de conclusão.
- **Coerência de período (FR-008a)**: na conclusão da META, o prefixo de ano
  de `periodo_referencia` é realinhado ao ano de criação do KPI (fuso SP);
  não há coluna `ano` nem `DELETE` por `ano` — no merge com `reset=false`
  apenas as distintas por `periodo_referencia` são inseridas. Requisitos são
  gravados com `tipo_requisito`/`categoria` como domínios textuais
  (FR-003/FR-011) — **sem lookup em tabela de catálogo**.
- **Contrato JSON no prompt**: a instrução de shape das duas etapas é
  embutida no próprio prompt pelo serviço (`instrucaoMetas` e
  `instrucaoRequisitos` em `service/kpi_service.go`) — não depende de
  system prompt de modelo customizado, então modelos base (ex.:
  `llama3.1:8b`) funcionam via `OLLAMA_MODEL` sem `ollama create`
  (`scripts/Modelfile` é só uma receita opcional; ver README
  "Modelo do Ollama").
- **Etapa TAREFA (feature 006)**: enfileirada apenas pelo endpoint
  `Gerar Tarefas` (abaixo, `origem = MANUAL`) e executada pelo mesmo agente
  (mesmo ciclo, mesmo claim por KPI). Ela é elegível apenas quando **não**
  existe trabalho `META` aberto do mesmo KPI — trabalho `REQUISITO` aberto
  **não** bloqueia. Sucesso grava as tarefas deduplicadas + `CONCLUIDO` +
  status `PROCESSADO` na **mesma transação**; falha (JSON inválido,
  transporte, persistência) grava **0 tarefas** (rollback), deixa o
  trabalho em `FALHA` (cooldown) e devolve o KPI a `PROCESSADO` com o
  motivo PT-BR em `ultimo_erro` (`erro_processamento`).

### 3. Gerar Estrutura (`POST /api/v1/kpis/{id}/generate-structure`)

```mermaid
sequenceDiagram
    participant C as Chamador
    participant E as Entrada (routes/handlers)
    participant P as Persistência (MySQL)
    participant A as Agente (service/)

    C->>E: POST /kpis/{id}/generate-structure (JSON)
    E->>E: validações FR-019 (id, tipo, resets, escopo por tipo)
    alt id inexistente
        E-->>C: 404 KPI não encontrado
    else status GERANDO_TAREFAS ou claim ativo
        E-->>C: 409 "Já há um processamento em andamento para este KPI"
    else resetMetas=true com tarefas geradas
        E-->>C: 409 "Não é possível resetar metas: o KPI possui tarefas geradas"
    else cooldown da etapa em Falha *
        E-->>C: 409 "Novo processamento disponível após dd/mm/aaaa HH:mm"
    else válido
        E->>P: tx: [UPDATE kpi.objetivo se informado] + INSERT trabalho (origem=MANUAL)
        alt falha na transação
            P-->>E: rollback
            E-->>C: 500 (nenhum trabalho gravado)
        else sucesso
            P-->>E: commit
            E-->>C: 200 ack (6 campos: success, message, trabalho_id, kpi_id, tipo, status)
            E->>A: notificação best-effort
        end
    end
```

Substitui o antigo endpoint síncrono `generate-requirements` (removido pela
feature 004). O resultado é observável via `GET /kpis/{id}` quando o status
chegar a `PROCESSADO` (ou `Falha *`).

### 4. Gerar Tarefas (`POST /api/v1/kpis/{id}/generate-tasks`)

```mermaid
sequenceDiagram
    participant C as Chamador
    participant E as Entrada (routes/handlers)
    participant P as Persistência (MySQL)
    participant A as Agente (service/)
    participant O as Processamento (Ollama)

    C->>E: POST /kpis/{id}/generate-tasks (sem corpo)
    E->>P: carga do KPI + pré-condições (sem metas / trava / status / cooldown)
    alt alguma pré-condição violada
        E-->>C: 409 Conflict (mensagem PT-BR específica) — Ollama nunca acionado
    else aceito
        E->>P: tx: status KPI → "GERANDO_TAREFAS" + INSERT trabalho TAREFA (origem=MANUAL)
        E-->>C: 200 ack (5 campos: success, message, trabalho_id, kpi_id, status)
        E->>A: notificação best-effort
        A->>P: INICIA ETAPA: trabalho EM_PROCESSAMENTO + KPI "GERANDO_TAREFAS"
        A->>O: prompt com a lista de metas → GenerateTasks (timeout)
        alt sucesso
            O-->>A: {"tarefas":[...]}
            A->>P: tx: parse estrito → dedup por descrição → INSERT tarefa* + trabalho CONCLUIDO + KPI PROCESSADO
        else falha
            O-->>A: erro / JSON inválido
            A->>P: rollback (0 tarefas) + trabalho FALHA + KPI PROCESSADO com ultimo_erro
        end
    end
```

- **Trava única**: qualquer tarefa persistida rejeita a rechamada com 409
  `"Tarefas já geradas para este KPI"` — a trava é derivada da própria
  persistência (`EXISTS` na tabela `tarefa`), sem coluna extra em `kpi`.
- **Anti-duplicidade por descrição**: além do índice único
  `uq_tarefa_kpi_descricao`, o serviço filtra as descrições já existentes
  no KPI e as repetidas na própria resposta (primeira ocorrência vence).
- **Imutabilidade**: `tarefa` é snapshot — nenhuma operação existente a
  atualiza ou apaga; `resetMetas` é bloqueado com 409 enquanto houver
  tarefas e a FK `ON DELETE RESTRICT` impede a exclusão do KPI.

### 5. Consultas (sem processamento)

```mermaid
flowchart LR
    C[Chamador] --> E["Entrada<br/>routes/handlers"]
    E --> P["Persistência<br/>MySQL"]
    P --> R["Retorno<br/>200 / 400 / 404 / 500"]
    R --> C
```

- `GET /api/v1/health` — não toca processamento nem persistência.
- `GET /api/v1/kpis` e `GET /api/v1/kpis/{id}` — apenas entrada →
  persistência → retorno; expõem `objetivo` e o `status` por etapa.
- `GET /api/v1/kpis/{id}` expõe ainda os conjuntos `requisitos_gerados` e
  o campo aditivo **`tarefas`** (omissão `omitempty` — presente apenas
  quando o KPI gerou tarefas; lista completa, sem paginação). A **lista**
  (`GET /api/v1/kpis`) segue inalterada, sem tarefas.

## Arquitetura em camadas

```
routes/ (roteamento)
   └── handlers/ (HTTP: validação de payload e montagem da resposta)
          └── service/ (orquestração: transações por etapa, fila, chamada ao Ollama)
                 ├── database/ (conexão e queries MySQL)
                 └── ollama/   (cliente HTTP ao Ollama com timeout)
```

Regra: nenhum caminho pula a camada imediatamente abaixo (constituição do
projeto, Princípio I). `models/` é compartilhado como estruturas de dados
planas.

## Comportamentos importantes

| Aspecto | Comportamento |
|---------|---------------|
| Timeout do Ollama | Variável `OLLAMA_TIMEOUT` (segundos, padrão 1200); cliente HTTP próprio em `ollama/client.go` |
| Timeouts do servidor | Leitura 30 s, escrita 300 s (longo para o Ollama), ocioso 60 s |
| Ollama fora do ar | Criação e consulta de KPI **continuam funcionando**; a etapa em andamento falha de forma controlada → status `Falha Metas`/`Falha Requisitos` (ou `PROCESSADO` + `erro_processamento` na etapa de tarefas) + retry por etapa após o cooldown |
| CPU da máquina de dev | O Ollama pode saturar 100% da CPU em máquinas antigas — evite disparos em massa durante desenvolvimento |
| Atomicidade | Criação: KPI + 2 trabalhos numa única transação (rollback total); pipeline: **uma transação por etapa** — sucesso grava conjunto + `CONCLUIDO` + status, falha grava `FALHA` + `Falha *` (tarefas: `FALHA` + KPI de volta a `PROCESSADO`) — nunca meio estado visível |
| Escrita de tarefas | A geração de tarefas persiste o conjunto em **uma transação única** (todas ou nenhuma linha); dedup em duas camadas (filtro em memória + chave única `uq_tarefa_kpi_descricao`) |
| Status de falha de persistência na criação | HTTP **500** com mensagem amigável PT-BR (`O processo apresentou problemas ao inserir os dados: ...`) e detalhe no log; indicador inexistente → **404**; payload inválido → **400** |

## Ciclo de vida (agente + shutdown)

O serviço executa um **agente de processamento em segundo plano** (singleton
por instância, `service/kpi_agent.go`) ao lado do servidor HTTP:

- **Start**: `main.go` cria o contexto de ciclo de vida com
  `signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)`
  e inicia `agente.Run(ctx)` numa goroutine. O agente executa **um ciclo
  imediato** (retomada — FR-011) e depois varre a cada 60 s.
- **Varredura**: seleciona da fila `trabalho_geracao` os trabalhos
  `PENDENTE`/`FALHA` elegíveis (cooldown de 15 min até 5 falhas, depois
 24 h — por etapa), adquire o claim em memória, executa a etapa via Ollama e
  transiciona trabalho + status do KPI em transação única (`CONCLUIDO`/
  `PROCESSADO` no sucesso, `FALHA`/`Falha *` na falha — FR-006/FR-009/FR-016).
  **Um trabalho por ciclo** (FR-012); nunca há REQUISITO elegível enquanto a
  META do mesmo KPI não concluiu (FR-009) — e a etapa `TAREFA` segue a mesma
  regra de sequência, bloqueada **apenas** por trabalho `META` aberto (um
  `REQUISITO` aberto não impede a geração de tarefas).
- **Shutdown** (SIGINT/SIGTERM), nesta ordem (FR-009):
  1. cancela o contexto → gerações em voo abortam **sem** virar falha de
     negócio e claims são liberados;
  2. drena o agente com **timeout de 5 s** (nunca pendura o shutdown);
  3. `server.Shutdown(ctx)` com timeout de 10 s (drena requisições ativas);
  4. `db.Close()` **por último** — nenhum uso restante da conexão.
- **Retomada**: ao reiniciar, trabalhos `EM_PROCESSAMENTO` voltam a
  `PENDENTE` e o ciclo imediato reprocesa os pendentes deixados pelo
  encerramento anterior (FR-011); o status do KPI é re-derivado da etapa.

## Onde ir a seguir

- [endpoints.md](./endpoints.md) — referência completa dos endpoints
- [dados.md](./dados.md) — tabelas, transações e regras de persistência
- [README](../README.md) — configuração e execução
