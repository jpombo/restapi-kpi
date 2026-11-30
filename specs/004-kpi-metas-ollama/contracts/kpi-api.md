# Contrato: API KPI (atualizações da feature 004)

**Feature**: `004-kpi-metas-ollama` | **Data**: 14/11/2026
**Base**: contrato existente documentado em `docs/endpoints.md` e executável em `scripts/postman_collection.json`.

> A feature **renomeia o endpoint de geração** (`generate-requirements` → `generate-structure`, nome de exibição **Gerar Estrutura**), torna a criação **assíncrona por completo** (a criação não grava mais `metas[]`) e altera shapes de request/resposta. Envelope de erro existente preservado: `{success:false, error, timestamp}` (`respondWithError`). Mensagens sempre em PT-BR (Constituição VI). **Datas/horas** (`created_at`, `timestamp`) em `dd/mm/yyyy HH:mm`, fuso `America/Sao_Paulo` (Constituição VI).

## 1. Resumo das mudanças

| Endpoint | Mudança |
|---|---|
| `POST /api/v1/kpis` | **Criar KPI**: request −`metas[]` −`formula_calculo` −`unidade_medida_kpi`, +`objetivo` (obrigatório); resposta **reduzida a exatamente 5 campos** (sem wrapper) |
| `POST /api/v1/kpis/{id}/generate-structure` | **Gerar Estrutura** (substitui `generate-requirements`): novo payload com `tipo` + resets independentes + validações condicionais; resposta é **acknowledgement assíncrono** (o processamento ocorre no agente) |
| `GET /api/v1/kpis` | itens incluem `objetivo` |
| `GET /api/v1/kpis/{id}` | `kpi` inclui `objetivo`; `requisitos_gerados` **sem** `kpi_analisado` |
| `GET /api/v1/health` | inalterado |

## 2. Status por etapa (valores do contrato)

| Valor | Significado |
|---|---|
| `CRIADO` | gravado, ainda não iniciou geração |
| `Gerando Metas` | etapa de metas em execução |
| `Falha Metas` | etapa de metas falhou (requisitos **não** rodam; retry da etapa) |
| `Gerando Requisitos` | etapa de requisitos em execução |
| `Falha Requisitos` | etapa de requisitos falhou (metas preservadas; retry só da etapa) |
| `PROCESSADO` | metas **e** requisitos concluídos com sucesso |

O status genérico `FALHA` **não existe mais**. `erro_processamento` continua presente (`omitempty`) quando o status é `Falha *`, com o motivo PT-BR da última falha da etapa.

## 3. `POST /api/v1/kpis` — Criar KPI

Request:

```json
{
  "nome": "Controle de qualidade das entregas do projeto X",
  "descricao": "Acompanhar interrupções pós-entrega em produção",
  "indicador_id": 1,
  "tipo_meta": "MAXIMO",
  "periodicidade": "MENSAL",
  "objetivo": "Obter a quantidade de dias de interrupção após uma entrega em produção e o tempo médio da interrupção (máximo de ocorrências toleradas: 5; máximo de tempo tolerado: 60 minutos); controle até 3 meses após a entrega"
}
```

| Campo | Obrigatório | Observação |
|---|---|---|
| `nome` | sim | |
| `indicador_id` | sim | inexistente → 404 |
| `objetivo` | **sim** | base da geração de metas (FR-001) |
| `tipo_meta`, `periodicidade` | sim | entrada da criação; gravados no trabalho da etapa META, **não** em `kpi` (FR-007) |
| `descricao` | não | |
| ~~`metas[]`~~ | — | **removido** (FR-001) |
| ~~`formula_calculo`, `unidade_medida_kpi`~~ | — | **removidos do projeto** (FR-008) |

Resposta de sucesso (200) — **exatamente** estes 5 campos, nenhum outro (SC-007):

```json
{
  "created_at": "14/11/2026 10:00",
  "id": 42,
  "nome": "Controle de qualidade das entregas do projeto X",
  "descricao": "Acompanhar interrupções pós-entrega em produção",
  "status": "CRIADO"
}
```

- Sem `success`/`message`/`kpi`/`metas` no corpo de sucesso (quebra de contrato intencional — SC-007).
- `descricao` pode ser `null`.
- Efeitos no servidor: grava o KPI (com `objetivo`) **e os trabalhos `META` + `REQUISITO` (origem `AUTOMATICA`) na mesma transação** (atomicidade — research R17) e notifica o agente (best-effort; a varredura do ticker processa `PENDENTE` não notificados) — o agente processa metas e, em seguida, requisitos (FR-005/FR-009).

Erros (envelope inalterado):

| Status | Quando |
|---|---|
| `400` | validação (JSON/`nome`/`indicador_id`/`tipo_meta`/`periodicidade`/`objetivo` ausentes) |
| `404` | `indicador_id` inexistente (`"indicador com ID N não encontrado"`) |
| `500` | falha de transação (`"O processo apresentou problemas ao inserir os dados: ..."`); rollback: nenhum KPI nem trabalho é gravado (research R17) |

## 4. `POST /api/v1/kpis/{id}/generate-structure` — Gerar Estrutura

Request:

```json
{
  "id": 42,
  "tipo": "meta",
  "resetMetas": true,
  "resetRequisitos": false,
  "objetivo": "Descrição atualizada do objetivo",
  "tecnico": 4,
  "naotecnico": 2
}
```

| Campo | Obrigatório | Escopo |
|---|---|---|
| `id` | sim | numérico (não numérico → 400 `"ID inválido"`), deve existir (→ 404); **deve ser igual ao `id` da rota** (rota prevalece: ausente → 400 `"campo 'id' é obrigatório"`; divergente → 400 `"id do corpo difere do id da rota"`; research R16) |
| `tipo` | sim | `meta` \| `requisito` |
| `resetMetas` | não (default `false`) | **apenas** `tipo=meta` |
| `resetRequisitos` | não (default `false`) | **apenas** `tipo=requisito` |
| `objetivo` | condicional | **apenas** `tipo=meta`; **obrigatório quando `resetMetas=true`** (FR-019); com `resetMetas=false` opcional — informado atualiza o KPI, ausente reusa o gravado (FR-020) |
| `tecnico`, `naotecnico` | condicional | **apenas** `tipo=requisito`; **`resetRequisitos=true` exige ao menos um** (FR-019); ausentes com reset `false` → o modelo decide |

Validações (400 — mensagens PT-BR, antes de qualquer enqueue):

1. `tipo=meta` com `resetRequisitos`, `tecnico` ou `naotecnico` → rejeição (campo fora do escopo).
2. `tipo=requisito` com `objetivo` ou `resetMetas` → rejeição (campo fora do escopo).
3. `resetMetas=true` sem `objetivo` → `"informe o objetivo: obrigatório quando resetMetas=true"`.
4. `resetRequisitos=true` sem `tecnico` e sem `naotecnico` → `"informe ao menos uma quantidade: tecnico ou naotecnico obrigatórios quando resetRequisitos=true"`.
5. `tipo=requisito` com etapa de metas pendente/falha → `"as metas do KPI ainda não foram geradas com sucesso"` (FR-009).
6. `id` do corpo ausente ou diferente do `id` da rota → 400 com mensagem PT-BR (research R16).

Resposta de sucesso (200) — **acknowledgement assíncrono**:

```json
{
  "success": true,
  "message": "Trabalho de geração registrado com sucesso",
  "trabalho_id": 7,
  "kpi_id": 42,
  "tipo": "meta",
  "status": "PENDENTE"
}
```

O corpo com as metas/requisitos gerados **não** mais retorna aqui — o resultado é observável via `GET /kpis/{id}` quando o status chegar a `PROCESSADO` (ou `Falha *`).

Erros adicionais:

| Status | Quando |
|---|---|
| `400` | `id` não numérico (`"ID inválido"`) — convenção dos demais endpoints |
| `404` | KPI inexistente (`"KPI não encontrado: ..."`) — *breaking*: o endpoint legado usava 304 sem corpo; ver research R15 |
| `409` | claim ativo (`"Já há um processamento em andamento para este KPI"`) ou cooldown da etapa em `Falha *` (`"Novo processamento disponível após <dd/mm/yyyy HH:mm>"`) |

`resetMetas=true` ⇒ remove as metas do KPI e as regenera; `resetRequisitos=true` ⇒ remove os requisitos e os regenera; resets `false` ⇒ **acrescenta** sem alterar os existentes e **sem duplicar** (FR-015/FR-021). Com `objetivo` informado (`tipo=meta`), o `UPDATE kpi.objetivo` e o INSERT do trabalho ocorrem na **mesma transação** (research R17).

## 5. `GET /api/v1/kpis/{id}` e `GET /api/v1/kpis`

`kpi` (ou cada item de `data[]`) inclui agora `objetivo` (FR-018). Exemplo por ID:

```json
{
  "kpi": {
    "id": 42,
    "nome": "Controle de qualidade das entregas do projeto X",
    "descricao": "Acompanhar interrupções pós-entrega em produção",
    "objetivo": "Obter a quantidade de dias de interrupção após uma entrega ...",
    "created_at": "14/11/2026 10:00",
    "status": "PROCESSADO",
    "erro_processamento": ""
  },
  "requisitos_gerados": {
    "requisitos_tecnicos": [ { "codigo": "REQ-001", "...": "..." } ],
    "requisitos_nao_funcionais": [ { "...": "..." } ]
  },
  "metas": [ { "...": "..." } ]
}
```

- **`kpi_analisado` foi removido** de `requisitos_gerados` (FR-016) — os dados do KPI estão no próprio objeto `kpi`.
- `requisitos_gerados` continua com `omitempty` (ausente enquanto nunca houve geração de requisitos).
- Enquanto `status = Gerando Metas`/`Gerando Requisitos`, o campo reflete a etapa (SC-009).

## 6. Invariantes observáveis

### 6.1 Anti-duplicidade (FR-021)

Após qualquer sequência de gerações (automática, manual, resets `false` repetidos), as consultas **nunca** devem exibir duas metas com o mesmo `(ano, periodo_referencia)` nem dois requisitos com o mesmo `codigo` dentro do mesmo KPI — garantido por dedup na aplicação + índices únicos (ver `data-model.md` §5).

### 6.2 Coerência de datas (FR-022)

Toda meta gravada de um KPI tem `ano` = ano de criação do KPI (fuso `America/Sao_Paulo`) e `periodo_referencia` (formato `AAAA-MM`) no mesmo ano — a geração força o `ano` e realinha o prefixo do período; o merge com `resetMetas=false` descarta existentes fora do ano. `requisito_kpi.data_criacao` é o instante da geração (`NOW()` no INSERT).

## 7. Impacto nos artefatos

- `scripts/postman_collection.json`: request/response de criação novos; rota `generate-structure` com os cenários de validação (400 — §4 itens 1–6 + `id` não numérico) + 404 + 409 + ack; asserts de GET sem `kpi_analisado` e com `objetivo`; cenário E2E (criação → PROCESSADO).
- `scripts/schema.sql`: `kpi` (±colunas, `status VARCHAR(20)`), `trabalho_geracao`, índices únicos.
- Docs: `docs/endpoints.md` (§2 criação, §5 gerar estrutura, §4 consultas), `docs/dados.md` (fluxos), `docs/arquitetura.md` (pipeline), `docs/testes.md` (enumeração), `README.md` (síntese).
