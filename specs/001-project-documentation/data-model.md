# Fase 1 — Modelo de Dados: Documentação do Projeto restapi-kpi

**Feature**: 001-project-documentation | **Data**: 08/11/2026

Esta feature não altera dados em persistência; o modelo abaixo cobre (a) as
entidades de documentação que serão criadas e (b) as entidades de domínio que a
documentação DEVE descrever, extraídas do código e de `scripts/schema.sql`.

## 1. Entidades de documentação (entregáveis desta feature)

### README.md (raiz)

| Atributo | Regra |
|----------|-------|
| Propósito do projeto | Obrigatório; declara explicitamente "PoC de estudo" (FR-007) |
| Pré-requisitos | Obrigatório (Go 1.21, MySQL 8, Ollama opcional) |
| Configuração | Obrigatório: variáveis de ambiente sem valores secretos (FR-008) |
| Subida do banco | Obrigatório: referência a `scripts/schema.sql` |
| Execução do serviço | Obrigatório (porta 8080) |
| Lista de endpoints | Obrigatório; paridade total com `routes/route.go` (SC-001) |
| Idioma | PT-BR; datas dd/mm/aaaa; valores R$ (FR-009) |

### docs/arquitetura.md

| Atributo | Regra |
|----------|-------|
| 4 fronteiras | Entrada, processamento, persistência, retorno — cada uma com responsabilidade e contratos de saída (FR-002) |
| Diagrama de fluxo | Mermaid textual: entrada → Ollama → MySQL → retorno (FR-012) |
| Camadas | roteamento → handlers → serviço → banco/Ollama (FR-011) |
| Comportamentos assíncrono/síncrono | Obrigatório: criação dispara geração assíncrona; geração para KPI existente é síncrona (FR-004, D6) |

### docs/endpoints.md

| Atributo | Regra |
|----------|-------|
| Cobertura | 100% dos 5 endpoints (SC-001) |
| Por endpoint | método, caminho, propósito, payload de requisição, forma da resposta, códigos de status |
| Paridade | caminhos/métodos/status idênticos a `scripts/postman_collection.json` (SC-004) |

### docs/dados.md

| Atributo | Regra |
|----------|-------|
| Tabelas do fluxo | indicador, kpi, meta, requisito_kpi, categoria_nao_funcional |
| Transações | KPI+metas (atomicidade, rollback); requisitos gerados (transação separada) |
| DDL de referência | aponta para `scripts/schema.sql` como fonte da verdade (FR-005) |
| Divergências | seção de reporte, sem alterar artefatos (clarificação Q1) |

## 2. Entidades de domínio documentadas (existentes — não modificadas)

### indicador

| Campo | Tipo | Regras documentadas |
|-------|------|---------------------|
| id | inteiro não-negativo | PK; referenciado por kpi.indicador_id |
| nome | texto | obrigatório no domínio |
| descricao | texto opcional | — |
| unidade_medida | texto opcional | — |

Validação da API: `indicador_id` obrigatório no request de criação (400 se ausente);
o serviço retorna falha (304) se o indicador não existir.

### kpi

| Campo | Tipo | Regras documentadas |
|-------|------|---------------------|
| id | inteiro não-negativo | PK; identifica o recurso em /kpis/{id} |
| indicador_id | inteiro não-negativo | FK → indicador; obrigatório |
| nome | texto | obrigatório (400 se ausente) |
| descricao | texto opcional | — |
| tipo_meta | texto | obrigatório (400 se ausente) |
| periodicidade | texto | obrigatório (400 se ausente) |
| formula_calculo | texto opcional | — |
| unidade_medida_kpi | texto opcional | — |
| ativo | booleano | listagem considera apenas ativo = verdadeiro |
| data_criacao | data/hora | padrão: agora; formato PT-BR na doc (dd/mm/aaaa) |

### meta

| Campo | Tipo | Regras documentadas |
|-------|------|---------------------|
| kpi_id | inteiro não-negativo | FK → kpi; criada junto com o KPI na mesma transação |
| ano | inteiro | obrigatório no domínio |
| periodo_referencia | texto opcional | — |
| valor_meta_numerica / valor_meta_percentual | número | valores monetários no formato R$ na documentação |
| valor_meta_min / valor_meta_max | número opcional | — |
| tipo_meta_realizado / observacao | texto opcional | — |

### requisito_kpi

| Campo | Tipo | Regras documentadas |
|-------|------|---------------------|
| kpi_id | inteiro não-negativo | FK → kpi |
| tipo_requisito_id | inteiro | 1 = técnico, 2 = não funcional |
| codigo / titulo / descricao | texto | gerados pelo Ollama |
| categoria_nao_funcional_id | inteiro opcional | FK → categoria_nao_funcional; lookup por nome (só tipo 2) |
| prioridade / complexidade_estimada | texto opcional | gerados pelo Ollama |
| status | texto | sempre `APROVADO` na geração |
| criado_por | texto | sempre `OLLAMA_GENERATOR` |
| data_criacao | data/hora | agora |

### categoria_nao_funcional (lookup)

| Campo | Regras documentadas |
|-------|---------------------|
| nome | seed via `scripts/schema.sql`; usado pelo serviço para resolver a categoria |

## 3. Transições de estado documentadas

| Fluxo | Estados | Regra |
|-------|---------|-------|
| Criação de KPI (POST /kpis) | validação → transação (KPI+metas) → commit → resposta 200 → **geração assíncrona** em plano de fundo | falha na transação → rollback total → 304; falha no Ollama → apenas log, não afeta a resposta |
| Geração para KPI existente (POST /kpis/{id}/generate-requirements) | busca KPI → geração síncrona via Ollama → persistência em transação própria → resposta 200 | falha (busca/Ollama/persistência) → 304 |

## 4. Regras de validação da API (extraídas do código)

- JSON inválido → 400 (todos os endpoints com corpo).
- Campos obrigatórios de criação: `nome`, `indicador_id`, `tipo_meta`,
  `periodicidade` → 400 com mensagem PT-BR.
- `id` de rota não numérico → 400.
- KPI inexistente → 404 (consulta) / 304 (geração).
- Falha de persistência na criação → 304.
- Falha interna na listagem → 500.
- Content-Type da resposta: `application/json` (middleware global).
