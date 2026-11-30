# Plano de Implementação: Documentação do Projeto restapi-kpi

**Branch**: `001-project-documentation` | **Data**: 08/11/2026 | **Especificação**: [spec.md](./spec.md)

**Entrada**: Especificação da feature em `/specs/001-project-documentation/spec.md`

## Resumo

Gerar a documentação completa do projeto (README.md na raiz + documentos em
`docs/`) a partir do código atual, evidenciando as quatro fronteiras do sistema
— entrada (endpoints em `routes/route.go`), processamento (chamada ao Ollama),
persistência (transações MySQL) e retorno do status ao chamador — com diagrama
de fluxo textual (Mermaid), referência de endpoints sincronizada com a coleção
de validação e DDL, tudo em PT-BR e declarando o projeto como PoC de estudo.
Abordagem: documentação pura, sem alteração de código de produção; validação
por checklist de paridade (docs × código × artefatos) e execução dos cenários
do quickstart.

## Contexto Técnico

**Linguagem/Versão**: Go 1.21 (código existente, não alterado); documentação em Markdown (PT-BR)

**Dependências primárias**: gorilla/mux (rotas), go-sql-driver/mysql (persistência),
godotenv (configuração), cliente HTTP próprio para Ollama (`ollama/client.go`)

**Persistência**: MySQL 8.x, banco `restmetas` — DDL canônico em `scripts/schema.sql`
(lido apenas como referência; não alterado)

**Testes**: Sem testes unitários no projeto (PoC); validação desta feature via
checklist de qualidade (`checklists/requirements.md`), checklist de paridade
docs × código e execução da coleção de validação em `scripts/postman_collection.json`
(gate da constituição: ≥80% de cobertura aplica-se a código de produção —
esta feature não introduz código)

**Plataforma alvo**: Linux (servidor local `:8080`); máquina de dev antiga
(Ubuntu, 24 GB RAM, Ollama saturando CPU — cenários do quickstart devem tolerar
Ollama indisponível)

**Tipo de projeto**: Web-service (REST) — feature é documentação do existente

**Metas de desempenho**: N/A (documentação); leitor novo monta ambiente em ≤15 min (SC-002),
identifica as 4 fronteiras em ≤10 min (SC-003)

**Restrições**: PT-BR obrigatório (constituição VI); datas dd/mm/aaaa; R$ em
valores monetários; zero alterações em código, coleção e DDL (clarificação Q1);
diagrama em texto versionável (clarificação Q2)

**Escala/Escopo**: 5 endpoints, 4 fronteiras, ~7 tabelas no DDL, 2 entregáveis de
alto nível (README + `docs/`), artifacts da feature apenas em
`specs/001-project-documentation/`

## Verificação da Constituição

*PORTÃO: deve passar antes da pesquisa da Fase 0. Re-check após o design da Fase 1.*

| # | Princípio (constitution v1.1.0) | Status | Evidência no plano |
|---|----------------------------------|--------|--------------------|
| I | Endpoint-Driven Contracts | PASS | Contrato de endpoints (`contracts/endpoints.md`) espelha `routes/route.go`; docs sincronizadas com a coleção de validação |
| II | Data Integrity & Schema Discipline | PASS | DDL apenas referenciado (`scripts/schema.sql`); nenhum SQL/schema alterado; secrets (`.env`) não são documentados com valores |
| III | Test-First with Coverage Gate (80%) | PASS (N/A) | Feature não introduz código de produção; validação por checklists + quickstart; gate de 80% permanece para código |
| IV | Documentation-in-Change | PASS | Esta feature É a entrega de documentação exigida pelo princípio |
| V | Ollama Integration Resilience | PASS | Docs descrevem timeout (`OLLAMA_TIMEOUT`), comportamento assíncrono e falha controlada; quickstart valida cenário sem Ollama |
| VI | PT-BR Localization & Communication | PASS | Toda documentação em PT-BR; datas dd/mm/aaaa; valores em R$ |

**Resultado do portão**: PASS — nenhuma violação; Rastreamento de complexidade vazio.

**Re-check após Fase 1**: PASS — artifacts de design (research, data-model,
contracts, quickstart) em PT-BR, sem alterações de código/schema, contrato de
endpoints paritário com o código.

## Estrutura do Projeto

### Documentação (esta feature)

```text
specs/001-project-documentation/
├── plan.md              # Este arquivo (/speckit.plan)
├── research.md          # Fase 0 saída
├── data-model.md        # Fase 1 saída
├── quickstart.md        # Fase 1 saída
├── contracts/           # Fase 1 saída
│   └── endpoints.md     # Inventário canônico dos 5 endpoints
├── checklists/
│   └── requirements.md  # Checklist de qualidade do spec
└── tasks.md             # Fase 2 saída (comando /speckit.tasks — NÃO criado aqui)
```

### Código-fonte (raiz do repositório)

```text
README.md               # ATUALIZADO — porta de entrada, PoC de estudo (FR-007/FR-008)
docs/                   # CRIADO
├── arquitetura.md      # As 4 fronteiras + diagrama Mermaid (FR-002..FR-006, FR-011/FR-012)
├── endpoints.md        # Referência de endpoints: payloads, respostas, status (FR-003, FR-006)
└── dados.md            # Schema explicado: tabelas do fluxo (FR-005, referência ao DDL)

routes/route.go         # INTACTO — fonte da fronteira de entrada
handlers/               # INTACTO
service/                # INTACTO
ollama/                 # INTACTO
database/               # INTACTO
scripts/schema.sql      # INTACTO (referência)
scripts/postman_collection.json  # INTACTO (referência)
```

**Decisão de estrutura**: Feature de documentação pura. Entregáveis de produto
ficam na raiz (`README.md`) e em `docs/` (novo); artifacts de processo ficam
em `specs/001-project-documentation/`. Nenhum diretório de código fonte é
criado ou modificado — conforme clarificação Q1 (divergências são reportadas,
não corrigidas) e Escopo (Premissas do spec: somente documentação).

## Rastreamento de complexidade

Nenhuma violação de constituição a justificar.
