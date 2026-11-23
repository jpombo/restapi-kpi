# Referência de endpoints

> Projeto **PoC de estudo** — data: 18/11/2026. Fonte autoritativa em
> conflitos: o código (`routes/route.go` + `handlers/`); esta referência e a
> coleção de validação derivam dele.

**Base URL**: `http://localhost:8080/api/v1` · **Content-Type**:
`application/json` nas respostas do serviço (setado em `respondWithJSON`/
`respondWithError`; erros 404/405 do próprio mux saem em texto puro — BL-0014).

Todas as mensagens de erro e observações estão em PT-BR; valores de data/hora
exibidos (inclusive os campos das respostas `created_at` e `timestamp`) no
formato `dd/mm/aaaa HH:mm` com fuso `America/Sao_Paulo` (Constituição VI).

## Índice

| # | Método | Caminho | Propósito |
|---|--------|---------|-----------|
| 1 | GET | `/health` | Health check |
| 2 | POST | `/kpis` | Criar KPI |
| 3 | GET | `/kpis` | Listar KPIs ativos |
| 4 | GET | `/kpis/{id}` | Buscar KPI por ID |
| 5 | POST | `/kpis/{id}/generate-structure` | Gerar Estrutura (enfileiramento assíncrono) |

---

## 1. GET /health

- **Fronteiras**: apenas entrada → retorno (sem persistência nem Ollama).
- **Requisição**: sem corpo.

**200 OK**:

```json
{ "status": "healthy", "service": "kpi-requirement-generator" }
```

---

## 2. POST /kpis — Criar KPI

- **Fronteiras**: entrada e persistência (transação). A criação **não chama
  a IA**: grava o KPI e enfileira os trabalhos `META` + `REQUISITO` na
  **mesma transação** (FR-003/FR-004), notificando o agente em segundo
  plano após o Commit. O registro nasce com `status = "CRIADO"` (FR-001,
  FR-002).
- **Requisição**: corpo JSON.

| Campo | Obrigatório | Tipo | Descrição |
|-------|-------------|------|-----------|
| `nome` | Sim | texto | Nome do KPI |
| `indicador_id` | Sim | inteiro | FK para `indicador` (deve existir) |
| `tipo_meta` | Sim | texto | Ex.: `PERCENTUAL`; gravado no trabalho da etapa META |
| `periodicidade` | Sim | texto | Ex.: `MENSAL`; gravado no trabalho da etapa META |
| `objetivo` | Sim | texto | Base da geração de metas (FR-001) |
| `descricao` | Não | texto | — |

> **Enfileiramento atômico (FR-003/FR-004)**: KPI e os 2 trabalhos de
> geração são gravados na **mesma transação** — um erro em qualquer passo
> reverte tudo (rollback total, zero linhas efetivadas). Após o Commit o
> agente recebe um aviso best-effort; a varredura do ticker cobre a
> eventual perda desse aviso.

**Exemplo de requisição**:

```json
{
  "nome": "Taxa de Conversao de Leads",
  "descricao": "Percentual de leads que se tornam clientes",
  "indicador_id": 1,
  "tipo_meta": "PERCENTUAL",
  "periodicidade": "MENSAL",
  "objetivo": "Monitorar a conversão de leads em clientes ao longo do mês, com meta mínima de 25% e acompanhamento mensal"
}
```

**Respostas**:

| Status | Quando |
|--------|--------|
| **200 OK** | KPI e trabalhos persistidos; corpo **exatamente** com os 5 campos `created_at` (`dd/mm/aaaa HH:mm`), `id`, `nome`, `descricao`, `status` (`"CRIADO"`) — sem `success`/`message`/`kpi`/`metas` (SC-007); `descricao` pode ser `null` |
| **400 Bad Request** | JSON inválido ou campo obrigatório ausente (`"campo 'nome' é obrigatório"`, `"campo 'objetivo' é obrigatório"`, `"JSON inválido: ..."`). Corpo: `{ "success": false, "error": "...", "timestamp": "dd/mm/aaaa HH:mm" }` |
| **404 Not Found** | `indicador_id` inexistente (`"indicador com ID 99 não encontrado"` — entrada do cliente, mensagem PT-BR do serviço) |
| **500 Internal Server Error** | Falha de transação/persistência. Corpo: `{ "success": false, "error": "O processo apresentou problemas ao inserir os dados: ...", "timestamp": "dd/mm/aaaa HH:mm" }` — mensagem amigável em PT-BR (FR-003/SC-006), detalhe técnico completo também no **log do serviço**; nenhum ID de registro não confirmado é exposto |

> Este endpoint **não** dispara a geração: `status` nasce `CRIADO` e o
> agente em segundo plano processa a etapa META e, em seguida, a etapa
> REQUISITO — ver `status`/`erro_processamento` nas consultas §3/§4.

---

## 3. GET /kpis

- **Fronteiras**: entrada → persistência → retorno.
- **Requisição**: sem corpo. Lista apenas KPIs com `ativo = true`, ordenados
  por criação decrescente.

**200 OK**:

```json
{
  "success": true,
  "data": [
    {
      "id": 1,
      "nome": "Taxa de Conversao de Leads",
      "descricao": "Percentual de leads que se tornam clientes",
      "objetivo": "Monitorar a conversão de leads em clientes ao longo do mês, com meta mínima de 25%",
      "indicador_id": 1,
      "created_at": "08/11/2026 10:00",
      "status": "CRIADO"
    }
  ],
  "count": 1
}
```

> Cada item inclui `objetivo` (FR-018) e `status` por etapa (`CRIADO` \|
> `Gerando Metas` \| `Falha Metas` \| `Gerando Requisitos` \|
> `Falha Requisitos` \| `PROCESSADO`) e `erro_processamento` (presente
> **apenas** quando `status = "Falha *"` — `omitempty`; FR-010, FR-018).

**Resultado vazio** (nenhum KPI ativo):

```json
{ "success": true, "data": null, "count": 0 }
```

| Status | Quando |
|--------|--------|
| **200 OK** | Sempre que a consulta executa (inclusive vazia) |
| **500 Internal Server Error** | Falha interna de leitura no banco |

---

## 4. GET /kpis/{id}

- **Fronteiras**: entrada → persistência → retorno.
- **Parâmetro de rota**: `id` (inteiro).

**200 OK** — corpo `CompleteKPIResponse`:

```json
{
  "kpi": { "id": 1, "nome": "...", "indicador_id": 1,
           "objetivo": "Monitorar a conversão de leads em clientes ...",
           "created_at": "08/11/2026 10:00",
           "status": "Falha Requisitos",
           "erro_processamento": "Falha ao gerar requisitos: timeout no Ollama" },
  "metas": [
    { "id": 1, "periodo_referencia": "2026-01",
      "valor_meta_percentual": 25.5, "tipo_meta_realizado": "META_PERCENTUAL",
      "observacao": "Meta inicial do período" }
  ],
  "requisitos_gerados": {
    "requisitos_tecnicos": [
      { "codigo": "REQ-001", "titulo": "...", "descricao": "...",
        "prioridade": "ALTA", "complexidade_estimada": "MEDIA" }
    ],
    "requisitos_nao_funcionais": [
      { "codigo": "REQ-NF-001", "titulo": "...", "descricao": "...",
        "categoria": "Seguranca", "prioridade": "MEDIA",
        "complexidade_estimada": "BAIXA" }
    ]
  },
  "success": true
}
```

| Status | Quando |
|--------|--------|
| **200 OK** | KPI encontrado (com lista de metas) |
| **400 Bad Request** | `id` não numérico (`"ID inválido"`) |
| **404 Not Found** | KPI inexistente (`"KPI não encontrado: ..."` — apenas `sql.ErrNoRows`) |
| **500 Internal Server Error** | falha de leitura/driver/timeout ao buscar o KPI (`"Erro ao buscar KPI: ..."`) — indisponibilidade do banco **não** vira 404 |

> `kpi.objetivo` sempre presente (FR-018) — é a base que orquestrou as
> gerações; `kpi.status` reflete a etapa (`Gerando Metas`/`Falha Metas`/
> `Gerando Requisitos`/`Falha Requisitos`/`CRIADO`/`PROCESSADO` — SC-009)
> e `erro_processamento` expõe o motivo em PT-BR da última falha quando
> `status = "Falha *"` (FR-018), omitido nos demais estados.
>
> `requisitos_gerados` (SC-009): presente por ID sempre que houver conjunto
> vigente no banco (`PROCESSADO` garante a presença; `CRIADO`, nunca
> processado, omite o campo). **Não contém `kpi_analisado`** (FR-016 —
> removido por ser redundante com o objeto `kpi`). `metas_sugeridas`/
> `criterios_aceitacao` não são persistidos e ficam ausentes. A **lista**
> (`GET /kpis`) não inclui requisitos (shape `KPIResponse`).
>
> Cada meta traz `periodo_referencia` com o prefixo de ano coerente com a
> data de criação do KPI (fuso SP — FR-008a/SC-013): o ano do período é
> realinhado na geração; **não há campo `ano`** no payload (FR-006/FR-008) —
> nunca um KPI criado em 2026 com metas de 2023.

---

## 5. POST /kpis/{id}/generate-structure — Gerar Estrutura

- **Fronteiras**: entrada → persistência (enfileiramento) → retorno. O
  processamento **não** acontece aqui: o endpoint registra UM trabalho de
  geração na fila `trabalho_geracao` (`origem = MANUAL`) e devolve um
  acknowledgement assíncrono — o agente em segundo plano executa a etapa
  (FR-013/FR-015; contracts/kpi-api.md §4). Substitui o antigo
  `generate-requirements` síncrono.
- **Requisição**: corpo JSON.

| Campo | Obrigatório | Escopo |
|-------|-------------|--------|
| `id` | Sim | numérico (não numérico → 400 `"ID inválido"`); deve existir (→ 404); deve ser **igual ao `id` da rota** (ausente → 400 `"campo 'id' é obrigatório"`; divergente → 400 `"id do corpo difere do id da rota"`) |
| `tipo` | Sim | `meta` \| `requisito` |
| `resetMetas` | Não (default `false`) | **apenas** `tipo=meta`; `true` exige `objetivo` |
| `resetRequisitos` | Não (default `false`) | **apenas** `tipo=requisito`; `true` exige `tecnico` ou `naotecnico` |
| `objetivo` | Condicional | **apenas** `tipo=meta`; obrigatório quando `resetMetas=true`; com reset `false`: informado atualiza o KPI, ausente reusa o gravado (FR-020) |
| `tecnico`, `naotecnico` | Condicional | **apenas** `tipo=requisito`; ao menos um quando `resetRequisitos=true` |

**Exemplo de requisição**:

```json
{
  "id": 42,
  "tipo": "requisito",
  "resetRequisitos": true,
  "tecnico": 4,
  "naotecnico": 2
}
```

**Respostas**:

| Status | Quando |
|--------|--------|
| **200 OK** | Acknowledgement: `{ "success": true, "message": "Trabalho de geração registrado com sucesso", "trabalho_id": N, "kpi_id": N, "tipo": "requisito", "status": "PENDENTE" }` — exatamente os 6 campos (SC-011); o corpo com metas/requisitos gerados **não** retorna aqui |
| **400 Bad Request** | validações de entrada **antes de qualquer enqueue** (mensagens PT-BR): campo fora do escopo do `tipo` (`"campo 'X' não se aplica a tipo=..."`), `resetMetas=true` sem `objetivo` (`"informe o objetivo: obrigatório quando resetMetas=true"`), `resetRequisitos=true` sem quantidades (`"informe ao menos uma quantidade: tecnico ou naotecnico obrigatórios quando resetRequisitos=true"`), `tipo` ausente/inválido, `id` ausente/divergente/não numérico (`"ID inválido"`), e etapa de metas em aberto para `tipo=requisito` (`"as metas do KPI ainda não foram geradas com sucesso"` — FR-009) |
| **404 Not Found** | KPI inexistente (`"KPI não encontrado: <id>"` — research R15; o endpoint legado respondia 304 sem corpo) |
| **409 Conflict** | claim ativo (`"Já há um processamento em andamento para este KPI"` — FR-017) ou cooldown da etapa em `Falha *` (`"Novo processamento disponível após <dd/mm/yyyy HH:mm>"` — FR-013) |
| **500 Internal Server Error** | falha de transação/persistência (envelope padrão); rollback: nenhum trabalho é gravado |

> **Efeitos no servidor** (research R17): com `objetivo` informado
> (`tipo=meta`), o `UPDATE kpi.objetivo` e o INSERT do trabalho ocorrem na
> **mesma transação**. `reset=true` ⇒ o `DELETE` do conjunto antigo da etapa
> acontece na transação de conclusão quando o agente processar o trabalho;
> `reset=false` ⇒ acréscimo com filtro anti-duplicidade (FR-015/FR-021) e,
> no caso de metas, realinhamento do prefixo de ano de `periodo_referencia`
> ao ano de criação do KPI (FR-008a) — sem `DELETE` por `ano`. Após o Commit
> o agente é notificado (best-effort; a varredura do
> ticker cobre a eventual perda do aviso).

> O resultado é observável via `GET /kpis/{id}` quando o status chegar a
> `PROCESSADO` (ou `Falha *`).

---

## Sincronia

| Artefato | Situação (18/11/2026) |
|----------|------------------------|
| Código (`routes/route.go`) | 5 endpoints |
| Coleção `scripts/postman_collection.json` | 16 requisições — caminhos e métodos coincidentes |
| Esta referência | 5 endpoints — caminhos, métodos e status coincidentes com o código |

Ver seção "Divergências encontradas" em [dados.md](./dados.md) para o registro
completo de qualquer desvio (somente reportado; nenhum artefato alterado).
