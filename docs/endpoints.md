# Referência de endpoints

> Projeto **PoC de estudo** — data: 08/11/2026. Fonte autoritativa em
> conflitos: o código (`routes/route.go` + `handlers/`); esta referência e a
> coleção de validação derivam dele.

**Base URL**: `http://localhost:8080/api/v1` · **Content-Type**:
`application/json` (respostas, por middleware global).

Todas as mensagens de erro e observações estão em PT-BR; datas no formato
dd/mm/aaaa quando exibidas em documentação.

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

- **Fronteiras**: entrada, persistência (transação) e processamento
  (**assíncrono** — dispara após a resposta; o status retornado refere-se à
  persistência).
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
| **200 OK** | KPI e metas persistidos; corpo: `{ "kpi": {...}, "metas": [...], "success": true, "message": "KPI e metas criados com sucesso" }` |
| **400 Bad Request** | JSON inválido ou campo obrigatório ausente (`"campo 'nome' é obrigatório"`, `"JSON inválido: ..."`). Corpo: `{ "success": false, "error": "...", "timestamp": "..." }` |
| **304 Not Modified** | Falha de persistência: `indicador_id` inexistente ou erro de transação. **Corpo vazio** — HTTP 304 não transporta corpo; o detalhe do erro (`"Falha ao inserir dados: ..."`) aparece apenas no **log do serviço** |

> A geração de requisitos via Ollama acontece **depois** da resposta, em plano
> de fundo. Seu sucesso/falha não altera o status acima.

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
      "created_at": "2026-11-08T10:00:00Z"
    }
  ],
  "count": 1
}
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
           "periodicidade": "MENSAL", "created_at": "2026-11-08T10:00:00Z" },
  "metas": [
    { "id": 1, "ano": 2026, "periodo_referencia": "2026-01",
      "valor_meta_percentual": 25.5, "tipo_meta_realizado": "MAIOR_MELHOR",
      "observacao": "Meta inicial do ano" }
  ],
  "success": true
}
```

| Status | Quando |
|--------|--------|
| **200 OK** | KPI encontrado (com lista de metas) |
| **400 Bad Request** | `id` não numérico (`"ID inválido"`) |
| **404 Not Found** | KPI inexistente (`"KPI não encontrado: ..."`) |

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
    ],
    "metas_sugeridas": [],
    "criterios_aceitacao": []
  },
  "message": "Requisitos gerados com sucesso"
}
```

| Status | Quando |
|--------|--------|
| **200 OK** | Requisitos gerados e persistidos |
| **400 Bad Request** | `id` não numérico (`"ID inválido"`) |
| **304 Not Modified** | KPI inexistente, Ollama indisponível/timeout, resposta do Ollama sem JSON válido ou falha na persistência. **Corpo vazio** (HTTP 304); detalhe do erro (`"Erro ao gerar requisitos: ..."`) apenas no **log do serviço** |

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
