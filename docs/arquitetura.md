# Arquitetura do restapi-kpi

> Projeto **PoC de estudo** — veja o [README](../README.md) para propósito e
> aviso completo. Data desta documentação: 08/11/2026.

Este documento evidencia as **quatro fronteiras do sistema** e o fluxo de dados
entre elas, sem exigir leitura do código-fonte.

## Visão geral

O restapi-kpi é uma API REST que recebe requisições por endpoints, alimenta a
base de dados `restmetas` (MySQL) com KPIs e metas e, opcionalmente, gera
requisitos por meio do Ollama — retornando ao chamador o **status do
processamento**.

## As quatro fronteiras

| # | Fronteira | Responsabilidade | Onde vive | Entra | Sai |
|---|-----------|------------------|-----------|-------|-----|
| 1 | **Entrada** | Receber as chamadas HTTP dos endpoints, validar o payload e encaminhar ao serviço | `routes/route.go` + `handlers/` | Requisições HTTP (JSON) | Resposta HTTP ao chamador |
| 2 | **Processamento** | Gerar requisitos de KPI por IA (Ollama), com timeout e tratamento de falha | `ollama/client.go` + `service/` | Dados serializados do KPI (JSON) | Requisitos gerados (JSON) ou erro controlado |
| 3 | **Persistência** | Gravar os dados no MySQL em transações atômicas, com rollback em falha | `database/db.go` + `service/` | KPI, metas e requisitos | Linhas gravadas (ou rollback) |
| 4 | **Retorno** | Devolver ao chamador o status do processamento (sucesso/falha) em JSON | `handlers/` | Resultado do serviço | Código HTTP + corpo JSON (200/400/404/500 na criação); geração síncrona mantém **304 com corpo vazio** — detalhes apenas no log |

## Diagrama de fluxo

### Fluxo assíncrono — criação de KPI (`POST /api/v1/kpis`)

A resposta ao chamador refere-se à **persistência** do KPI/metas; a geração de
requisitos segue em segundo plano e não afeta o status retornado.

```mermaid
sequenceDiagram
    participant C as Chamador
    participant E as Entrada (routes/handlers)
    participant P as Persistência (MySQL)
    participant O as Processamento (Ollama)

    C->>E: POST /api/v1/kpis (JSON)
    E->>E: valida payload (nome, indicador_id, tipo_meta, periodicidade)
    E->>P: transação: INSERT kpi + INSERT metas
    alt indicador inexistente
        P-->>E: sql.ErrNoRows
        E-->>C: 404 Not Found (mensagem PT-BR do serviço)
    else falha na transação
        P-->>E: rollback
        E-->>C: 500 Internal Server Error (mensagem amigável + log)
    else sucesso
        P-->>E: commit
        E-->>C: 200 OK (kpi + metas)
        Note over E,O: disparo assíncrono (plano de fundo)
        E->>O: gerar requisitos (timeout OLLAMA_TIMEOUT)
        O-->>E: JSON de requisitos ou erro
        E->>P: transação: INSERT requisito_kpi
        Note over E,P: falha aqui só gera log — resposta já enviada
    end
```

### Fluxo síncrono — geração para KPI existente
(`POST /api/v1/kpis/{id}/generate-requirements`)

```mermaid
sequenceDiagram
    participant C as Chamador
    participant E as Entrada (routes/handlers)
    participant P as Persistência (MySQL)
    participant O as Processamento (Ollama)

    C->>E: POST /api/v1/kpis/{id}/generate-requirements
    E->>P: SELECT kpi + indicador
    P-->>E: dados do KPI (ou não encontrado)
    E->>O: gerar requisitos (síncrono, timeout OLLAMA_TIMEOUT)
    alt Ollama indisponível / timeout / resposta inválida
        O-->>E: erro
        E-->>C: 304 Not Modified (erro ao gerar)
    else sucesso
        O-->>E: JSON de requisitos
        E->>P: transação: INSERT requisito_kpi
        alt falha na persistência
            P-->>E: rollback
            E-->>C: 304 Not Modified
        else sucesso
            P-->>E: commit
            E-->>C: 200 OK (requisitos gerados)
        end
    end
```

### Consultas (sem processamento)

```mermaid
flowchart LR
    C[Chamador] --> E["Entrada<br/>routes/handlers"]
    E --> P["Persistência<br/>MySQL"]
    P --> R["Retorno<br/>200 / 400 / 404 / 500"]
    R --> C
```

- `GET /api/v1/health` — não toca processamento nem persistência.
- `GET /api/v1/kpis` e `GET /api/v1/kpis/{id}` — apenas entrada →
  persistência → retorno.

## Arquitetura em camadas

```
routes/ (roteamento)
   └── handlers/ (HTTP: validação de payload e montagem da resposta)
          └── service/ (orquestração: transações, chamada ao Ollama)
                 ├── database/ (conexão e queries MySQL)
                 └── ollama/   (cliente HTTP ao Ollama com timeout)
```

Regra: nenhum caminho pula a camada imediatamente abaixo (constituição do
projeto, Princípio I). `models/` é compartilhado como estruturas de dados
planas.

## Comportamentos importantes

| Aspecto | Comportamento |
|---------|---------------|
| Timeout do Ollama | Variável `OLLAMA_TIMEOUT` (segundos, padrão 600); cliente HTTP próprio em `ollama/client.go` |
| Timeouts do servidor | Leitura 30 s, escrita 300 s (longo para o Ollama), ocioso 60 s |
| Ollama fora do ar | Criação e consulta de KPI **continuam funcionando**; a geração de requisitos falha apenas em log (assíncrona) ou retorna 304 (síncrona) |
| CPU da máquina de dev | O Ollama pode saturar 100% da CPU em máquinas antigas — evite disparos em massa durante desenvolvimento |
| Atomicidade | KPI + metas numa única transação (rollback total); requisitos gerados em transação separada |
| Status de falha de persistência na criação | HTTP **500** com mensagem amigável PT-BR (`O processo apresentou problemas ao inserir os dados: ...`) e detalhe no log; indicador inexistente → **404**. A geração síncrona mantém **304** (semântica atual do serviço, mantida por ser PoC) |

## Ciclo de vida (agente + shutdown)

O serviço executa um **agente de processamento em segundo plano** (singleton
por instância, `service/kpi_agent.go`) ao lado do servidor HTTP:

- **Start**: `main.go` cria o contexto de ciclo de vida com
  `signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)`
  e inicia `agente.Run(ctx)` numa goroutine. O agente executa **um ciclo
  imediato** (retomada de pendentes — FR-011) e depois varre a cada 60 s.
- **Varredura**: seleciona KPIs com `status IN ('CRIADO','FALHA')` elegíveis
  (cooldown de 15 min até 5 falhas, depois 24 h), adquire o claim em memória,
  gera requisitos via Ollama e transiciona o status em transação única
  (`PROCESSADO` no sucesso, `FALHA` na falha — FR-006/FR-016).
- **Shutdown** (SIGINT/SIGTERM), nesta ordem (FR-009):
  1. cancela o contexto → gerações em voo abortam **sem** virar `FALHA`
     (cancelamento não é falha de negócio) e claims são liberados;
  2. drena o agente com **timeout de 5 s** (nunca pendura o shutdown);
  3. `server.Shutdown(ctx)` com timeout de 10 s (drena requisições ativas);
  4. `db.Close()` **por último** — nenhum uso restante da conexão.
- **Retomada**: ao reiniciar, o ciclo imediato do agente reprocesa os
  registros `CRIADO`/`FALHA` deixados pelo encerramento anterior (FR-011).

## Onde ir a seguir

- [endpoints.md](./endpoints.md) — referência completa dos endpoints
- [dados.md](./dados.md) — tabelas, transações e regras de persistência
- [README](../README.md) — configuração e execução
