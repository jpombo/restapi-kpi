# Referência de endpoints

> Projeto **PoC de estudo** — data: 08/11/2026. Fonte autoritativa em
> conflitos: o código (`routes/route.go` + `handlers/`); esta referência e a
> coleção de validação derivam dele.

**Base URL**: `http://localhost:8080/api/v1` · **Content-Type**:
`application/json` (respostas, por middleware global).

Todas as mensagens de erro e observações estão em PT-BR; valores de data/hora
exibidos (inclusive os campos das respostas `created_at` e `timestamp`) no
formato `dd/mm/aaaa HH:mm` com fuso `America/Sao_Paulo` (Constituição VI).

## Índice

| # | Método | Caminho | Propósito |
|---|--------|---------|-----------|
| 1 | GET | `/health` | Health check |
| 2 | POST | `/kpis` | Criar KPI com metas |
| 3 | GET | `/kpis` | Listar KPIs ativos |
| 4 | GET | `/kpis/{id}` | Buscar KPI por ID |
| 5 | POST | `/kpis/{id}/generate-requirements` | Gerar requisitos (síncrono) |

---

## 1. GET /health

- **Fronteiras**: apenas entrada → retorno (sem persistência nem Ollama).
- **Requisição**: sem corpo.

**200 OK**:

```json
{ "status": "healthy", "service": "kpi-requirement-generator" }
```

---

## 2. POST /kpis

- **Fronteiras**: entrada e persistência (transação). A criação **não chama
  a IA**: o registro nasce com `status = "CRIADO"` e o processamento de
  requisitos fica a cargo do agente em segundo plano ou do endpoint manual
  de geração (FR-001, FR-002).
- **Requisição**: corpo JSON.

| Campo | Obrigatório | Tipo | Descrição |
|-------|-------------|------|-----------|
| `nome` | Sim | texto | Nome do KPI |
| `indicador_id` | Sim | inteiro | FK para `indicador` (deve existir) |
| `tipo_meta` | Sim | texto | Ex.: `PERCENTUAL` |
| `periodicidade` | Sim | texto | Ex.: `MENSAL` |
| `descricao` | Não | texto | — |
| `formula_calculo` | Não | texto | — |
| `unidade_medida_kpi` | Não | texto | Ex.: `%` |
| `metas` | Não | lista | Metas do KPI (ver abaixo) |

Cada item de `metas`:

| Campo | Obrigatório | Tipo |
|-------|-------------|------|
| `ano` | Sim* | inteiro |
| `tipo_meta_realizado` | Sim* | texto (ex.: `MAIOR_MELHOR`) |
| `periodo_referencia` | Não | texto (ex.: `2026-01`) |
| `valor_meta_numerica` / `valor_meta_percentual` / `valor_meta_min` / `valor_meta_max` | Não | número |
| `observacao` | Não | texto |

\* Validado apenas pela presença dos 4 campos obrigatórios do KPI no handler;
as validações dos campos de `metas` não são aplicadas pela API hoje
(observação de implementação).

> **Persistência das metas (FR-003, FR-008, SC-006/SC-007)**: as metas são
> gravadas na **mesma transação** do KPI — um erro em qualquer `INSERT`
> reverte KPI **e** metas (rollback total, zero linhas efetivadas). A
> resposta **200** ecoa em `metas[]` exatamente o conjunto persistido
> (campos do request: `ano`, `periodo_referencia`, valores e
> `tipo_meta_realizado`).

**Exemplo de requisição**:

```json
{
  "nome": "Taxa de Conversao de Leads",
  "descricao": "Percentual de leads que se tornam clientes",
  "indicador_id": 1,
  "tipo_meta": "PERCENTUAL",
  "periodicidade": "MENSAL",
  "formula_calculo": "(leads_convertidos / leads_totais) * 100",
  "unidade_medida_kpi": "%",
  "metas": [
    {
      "ano": 2026,
      "periodo_referencia": "2026-01",
      "valor_meta_percentual": 25.5,
      "tipo_meta_realizado": "MAIOR_MELHOR",
      "observacao": "Meta inicial do ano"
    }
  ]
}
```

**Respostas**:

| Status | Quando |
|--------|--------|
| **200 OK** | KPI e metas persistidos; corpo: `{ "kpi": {..., "status": "CRIADO"}, "metas": [...], "success": true, "message": "KPI e metas criados com sucesso" }` — `kpi.status` sempre presente; `erro_processamento` omitido |
| **400 Bad Request** | JSON inválido ou campo obrigatório ausente (`"campo 'nome' é obrigatório"`, `"JSON inválido: ..."`). Corpo: `{ "success": false, "error": "...", "timestamp": "dd/mm/aaaa HH:mm" }` |
| **404 Not Found** | `indicador_id` inexistente (`"indicador com ID 99 não encontrado"` — entrada do cliente, mensagem PT-BR do serviço) |
| **500 Internal Server Error** | Falha de transação/persistência. Corpo: `{ "success": false, "error": "O processo apresentou problemas ao inserir os dados: ...", "timestamp": "dd/mm/aaaa HH:mm" }` — mensagem amigável em PT-BR (FR-003/SC-006), detalhe técnico completo também no **log do serviço**; nenhum ID de registro não confirmado é exposto |

> Este endpoint **não** dispara geração de requisitos: `kpi.status` permanece
> `CRIADO` até que o agente em segundo plano (ou o endpoint manual §5)
> processe o registro — ver `status`/`erro_processamento` nas consultas §3/§4.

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
      "indicador_id": 1,
      "tipo_meta": "PERCENTUAL",
      "periodicidade": "MENSAL",
      "created_at": "08/11/2026 10:00",
      "status": "CRIADO"
    }
  ],
  "count": 1
}

> Cada item inclui `status` (`CRIADO` \| `PROCESSADO` \| `FALHA`) e
> `erro_processamento` (presente **apenas** quando `status = "FALHA"` —
> `omitempty`; FR-010, FR-018).
```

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
  "kpi": { "id": 1, "nome": "...", "indicador_id": 1, "tipo_meta": "PERCENTUAL",
           "periodicidade": "MENSAL", "created_at": "08/11/2026 10:00",
           "status": "FALHA",
           "erro_processamento": "Falha ao gerar requisitos: timeout no Ollama" },
  "metas": [
    { "id": 1, "ano": 2026, "periodo_referencia": "2026-01",
      "valor_meta_percentual": 25.5, "tipo_meta_realizado": "MAIOR_MELHOR",
      "observacao": "Meta inicial do ano" }
  ],
  "requisitos_gerados": {
    "kpi_analisado": { "id": 1, "nome": "...", "tipo_meta": "PERCENTUAL",
                       "periodicidade": "MENSAL" },
    "requisitos_tecnicos": [
      { "codigo": "REQ-001", "titulo": "...", "descricao": "...",
        "prioridade": "ALTA", "complexidade_estimada": "MEDIA" }
    ],
    "requisitos_nao_funcionais": [
      { "codigo": "REQ-NF-001", "titulo": "...", "descricao": "...",
        "categoria": "SEGURANCA", "prioridade": "MEDIA",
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
| **404 Not Found** | KPI inexistente (`"KPI não encontrado: ..."`) |

> `kpi.status` sempre presente (FR-015); `erro_processamento` expõe o motivo
> em PT-BR da última falha quando `status = "FALHA"` (FR-018) e é omitido
> nos demais estados.
>
> `requisitos_gerados` (SC-009): presente por ID sempre que houver conjunto
> vigente no banco (`PROCESSADO` garante a presença; `CRIADO`, nunca
> processado, omite o campo). `metas_sugeridas`/`criterios_aceitacao` não são
> persistidos e ficam ausentes. A **lista** (`GET /kpis`) não inclui
> requisitos (shape `KPIResponse`).

---

## 5. POST /kpis/{id}/generate-requirements

- **Fronteiras**: entrada, processamento (**síncrono**), persistência,
  retorno — fluxo completo numa única requisição.
- **Parâmetro de rota**: `id` (inteiro). Sem corpo.

**200 OK**:

```json
{
  "success": true,
  "kpi_id": 1,
  "requisitos": {
    "kpi_analisado": { "id": 1, "nome": "...", "tipo_meta": "PERCENTUAL",
                       "periodicidade": "MENSAL" },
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
  "message": "Requisitos gerados com sucesso"
}
```

> `metas_sugeridas`/`criterios_aceitacao` aparecem apenas quando presentes
> na saída do Ollama (`omitempty` — conjuntos vazios são omitidos); os
> requisitos persistidos em `requisitos_tecnicos`/`requisitos_nao_funcionais`
> retornam integralmente.

| Status | Quando |
|--------|--------|
| **200 OK** | Requisitos gerados e persistidos; o conjunto anterior é **substituído** na mesma transação (FR-016) |
| **400 Bad Request** | `id` não numérico (`"ID inválido"`) |
| **409 Conflict** | Conflito de processamento (corpo no envelope padrão): claim ativo → `"Já há um processamento em andamento para este KPI"` (FR-017); `status = FALHA` dentro do cooldown → `"Novo processamento disponível após <dd/mm/yyyy HH:mm>"` (FR-013/FR-006) |
| **304 Not Modified** | KPI inexistente, Ollama indisponível/timeout, resposta do Ollama sem JSON válido ou falha na persistência. **Corpo vazio** (HTTP 304); detalhe do erro (`"Erro ao gerar requisitos: ..."`) apenas no **log do serviço** |

> As regras deste endpoint espelham o agente em segundo plano (FR-013):
> a barreira de cooldown aplica-se **apenas** a `FALHA`; `CRIADO` e
> `PROCESSADO` seguem direto para a geração.

> Sem Ollama em execução, este endpoint retorna **304** — os demais endpoints
> continuam funcionais.

---

## Sincronia

| Artefato | Situação (08/11/2026) |
|----------|------------------------|
| Código (`routes/route.go`) | 5 endpoints |
| Coleção `scripts/postman_collection.json` | 5 requisições — caminhos e métodos coincidentes |
| Esta referência | 5 endpoints — caminhos, métodos e status coincidentes com o código |

Ver seção "Divergências encontradas" em [dados.md](./dados.md) para o registro
completo de qualquer desvio (somente reportado; nenhum artefato alterado).
