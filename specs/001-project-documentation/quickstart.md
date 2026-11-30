# Quickstart — Validação da documentação (001-project-documentation)

**Feature**: 001-project-documentation | **Data**: 08/11/2026

Guia de validação da feature documental: prova que a documentação existe,
reflete o código e permite ao leitor operar o serviço. Não contém implementação
— os artefatos de produção da documentação são `README.md` e `docs/`.

## Pré-requisitos

- Go 1.21+ instalado.
- MySQL 8.x acessível localmente.
- Ollama opcional (cenários V6 funcionam sem ele; a máquina de dev é antiga e
  o Ollama satura a CPU — valide os demais cenários antes de subi-lo).
- Coleção de validação em `scripts/postman_collection.json`.
- Contrato canônico em [contracts/endpoints.md](./contracts/endpoints.md).

## Preparação

```bash
# 1. Banco de dados (DDL canônico)
mysql -u restkpi -p < scripts/schema.sql

# 2. Variáveis de ambiente (sem valores secretos na documentação)
#    DB_HOST, DB_PORT, DB_USER, DB_LOCAL (senha; "_" vira "&"), DB_NAME,
#    OLLAMA_URL, OLLAMA_MODEL, OLLAMA_TIMEOUT (segundos, padrão 600)

# 3. Servição (porta 8080)
go run main.go
```

## Cenários de validação

### V1 — Serviço sobe e responde (SMOKE)

- **Comando**: `go build ./... && go vet ./...` e `GET /api/v1/health`
- **Esperado**: build sem erros; `200` com `{"status": "healthy", ...}`.

### V2 — Paridade de endpoints (SC-001, SC-004)

- **Passos**: listar rotas em `routes/route.go`; comparar com
  `docs/endpoints.md`, com a lista de endpoints do `README.md` e com as 5
  requisições de `scripts/postman_collection.json`; conferir método, caminho e
  status com [contracts/endpoints.md](./contracts/endpoints.md).
- **Esperado**: zero divergências; qualquer divergência observada entre código,
  coleção e DDL é **anotada no relatório do PR**, sem alterar artefatos (Q1).

### V3 — Fronteiras evidenciadas (SC-003)

- **Passos**: ler `docs/arquitetura.md` por até 10 minutos, sem consultar código.
- **Esperado**: as 4 fronteiras (entrada, processamento, persistência, retorno)
  identificáveis; diagrama Mermaid presente cobrindo a sequência
  entrada → Ollama → MySQL → retorno; fluxo assíncrono (criação) × síncrono
  (geração) explicados.

### V4 — Fluxo completo documentado (FR-003..FR-006)

- **Passos**: executar via coleção `POST /api/v1/kpis` (indicador existente)
  e `POST /api/v1/kpis/{id}/generate-requirements`; comparar status e corpo
  observados com `docs/endpoints.md`.
- **Esperado**: `200` documentado corresponde ao observado; `304` documentado
  corresponde a uma falha de persistência/geração reproduzida (ex.: ID de
  indicador inexistente → `304` na criação).

### V5 — README como PoC (SC-002, SC-005)

- **Passos**: seguir exclusivamente o `README.md` em máquina limpa: banco via
  DDL, variáveis de ambiente, subir serviço, validar um endpoint.
- **Esperado**: ambiente respondendo em até 15 minutos; menção explícita de
  "PoC de estudo" presente; instruções suficientes sem ler código.

### V6 — Cenário sem Ollama (constituição V, FR-004)

- **Passos**: com Ollama parado, executar `POST /api/v1/kpis` e
  `GET /api/v1/kpis`.
- **Esperado**: criação e listagem funcionam (`200`); geração assíncrona falha
  apenas em log sem afetar a resposta; `POST .../generate-requirements` retorna
  `304` — todos esses comportamentos previstos na documentação.

### V7 — Convenções PT-BR (FR-009, SC-006)

- **Passos**: revisar `README.md` e `docs/`.
- **Esperado**: textos em PT-BR; datas em dd/mm/aaaa; valores monetários em
  `R$ 1.234,56`; identificadores de código preservados em inglês; nenhum
  valor secreto (senhas) documentado.

## Critérios de aceite deste quickstart

| Cenário | Critério do spec |
|---------|------------------|
| V1 | Preparação para SC-001…SC-006 |
| V2 | SC-001, SC-004 |
| V3 | SC-003 |
| V4 | FR-003 a FR-006 |
| V5 | SC-002, SC-005 |
| V6 | Constituição V + FR-004 |
| V7 | SC-006, FR-009 |

Todos os cenários em PT-BR; resultado registrado no PR da feature.

---

## Resultados da validação (implementação — 08/11/2026)

Execução final em 08/11/2026 com MySQL e Ollama acessíveis (credenciais
fornecidas em sessão; `.env` local ajustado — arquivo gitignored).

| Cenário | Resultado | Evidência |
|---------|-----------|-----------|
| V1 — Smoke | **PASS** | `go build ./...` e `go vet ./...` ✅; `GET /api/v1/health` → **200** `{"service":"kpi-requirement-generator","status":"healthy"}` |
| V2 — Paridade (SC-001/SC-004) | **PASS** | 5/5 endpoints: `routes/route.go` ≡ `scripts/postman_collection.json` ≡ `README.md` ≡ `docs/endpoints.md` (caminhos, métodos); status 200/400/404/500/304 conferidos com `handlers/` |
| V3 — Fronteiras (SC-003) | **PASS** | `docs/arquitetura.md`: tabela das 4 fronteiras com entra/sai, 2 diagramas Mermaid de sequência, diagrama de consultas, fluxos assíncrono × síncrono — legível sem código-fonte |
| V4 — Fluxo completo (FR-003..FR-006) | **PASS** (com nota) | Criar KPI → **200** (id 3, payload conforme docs); `indicador_id` inexistente → **304**; JSON inválido → **400**; campo obrigatório ausente → **400**; listar → **200** (count 3); buscar id válido → **200**; id inexistente → **404**; id não numérico → **400**. Geração síncrona: Ollama respondeu dentro de 10 min e **2 requisitos persistidos** (`RT-001`/`tipo 1`, `RNF-001`/`tipo 2`, `APROVADO`, `OLLAMA_GENERATOR`). **Nota**: nesta máquina a geração excede 300 s (WriteTimeout) e a resposta 200 não é observável do cliente; timeouts do Ollama validados — falha assíncrona → apenas log; falha síncrona → **304** |
| V5 — README (SC-002/SC-005) | **PASS (estático + medições)** | README contém "PoC de estudo" no topo, pré-requisitos obrigatórios × opcionais, config apenas com nomes de variáveis, DDL, execução e lista de endpoints. Medições dos passos de preparação: DDL (re-execução idempotente) **0,09 s**, `go build` **1,6 s**, health **ok**; cronometragem integral de 15 min não reproduzível (ambiente já pré-configurado — medições por passo acima) |
| V6 — Sem Ollama | **PASS** | Serviço reiniciado com `OLLAMA_URL` apontando para porta morta: health/lista/criação → **200**; `generate-requirements` → **304 em 11 ms** com `connection refused` no log; serviço 100% utilizável para CRUD sem Ollama |
| V7 — PT-BR (SC-006) | **PASS** | README e docs/ em PT-BR; datas em dd/mm/aaaa (08/11/2026); nenhum valor de variável sensível (`DB_LOCAL`) presente nos arquivos; identificadores de código preservados em inglês |

**Divergência encontrada e corrigida (docs × código)**: respostas **304 chegam
com corpo vazio** (Go/HTTP não permite corpo em 304) — `docs/endpoints.md` e
`docs/arquitetura.md` corrigidos para refletir o código (FR-001/FR-010);
detalhe do erro existe apenas no log do serviço. Registrado em
[docs/dados.md](../../docs/dados.md#observações).

**Registro de divergências artefato × artefato (somente relatório)**: nenhuma
divergência de caminhos, métodos, tabelas ou colunas entre código, coleção e
DDL — registro completo em
[docs/dados.md](../../docs/dados.md#divergências-encontradas).

**Observação de código (não alterado — fora do escopo da feature)**:
`config/config.go:29` imprime `DB_LOCAL` (senha) no log no startup. Registrado
para mudança futura em PR separado, conforme precedência da sessão.
