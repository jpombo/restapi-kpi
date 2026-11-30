# restapi-kpi

> **Este projeto é uma PoC de estudo (Proof of Concept).**
> Não usar em produção. Propósito: praticar integração de API REST com MySQL e
> geração de requisitos via IA (Ollama).

API REST que recebe requisições nos endpoints, alimenta uma base de dados MySQL
(KPIs, metas, requisitos e tarefas) e usa o Ollama para gerar **metas, requisitos
e tarefas de software a partir do `objetivo` do KPI** — em pipeline assíncrono
(fila `trabalho_geracao` + agente em segundo plano), expondo ao chamador o
**status por etapa** do processamento.

## Pré-requisitos

| Item | Obrigatório? | Observação |
|------|--------------|------------|
| Go 1.21+ | **Sim** | Compilação e execução do serviço |
| MySQL 8.x | **Sim** | Banco `restmetas` (DDL em `scripts/schema.sql`) |
| Ollama | Não (opcional) | Sem ele, **criação e consulta de KPI funcionam normalmente**; a geração em segundo plano falha de forma controlada → status `Falha Metas`/`Falha Requisitos` (ou `PROCESSADO` + `erro_processamento` na etapa de tarefas) com retry após o cooldown. Modelo padrão: `llama3.1:8b` — alternativa `phi4-mini` via `OLLAMA_MODEL` (ver [Benchmark de modelos](#benchmark-de-modelos-ollama)) |

> **Nota de hardware**: o Ollama pode consumir 100% da CPU em máquinas antigas.
> Durante o desenvolvimento, valide os endpoints sem Ollama antes de subi-lo.

## Configuração

O serviço lê variáveis de ambiente (arquivo `.env` na raiz, opcional).
Abaixo apenas os **nomes** das variáveis — valores (senhas/credenciais) ficam
fora do versionamento:

| Variável | Descrição |
|----------|-----------|
| `DB_HOST` | Host do MySQL |
| `DB_PORT` | Porta do MySQL |
| `DB_USER` | Usuário do MySQL |
| `DB_LOCAL` | Senha do MySQL — o caractere `_` é interpretado como `&` |
| `DB_NAME` | Nome do banco (`restmetas`) |
| `OLLAMA_URL` | URL base do Ollama |
| `OLLAMA_MODEL` | Nome do modelo a usar — padrão `llama3.1:8b` (gravado em `scripts/ollama.env`); alternativa: `phi4-mini` |
| `OLLAMA_TIMEOUT` | Timeout do Ollama em segundos (padrão: 1200) |

> **Fallback versionado**: `OLLAMA_MODEL` também está gravado em
> [`scripts/ollama.env`](scripts/ollama.env), versionado no repositório —
> `.env` não é. `config.LoadConfig` lê esse arquivo quando `.env` não define
> a variável, com precedência: **variável de processo > `.env` >
> `scripts/ollama.env`**. Um `.env` inválido é rejeitado por inteiro (log
> denuncia o arquivo) e o fallback assume; sem modelo definido o serviço
> sobe com aviso em log.

## Banco de dados

```bash
mysql -u <usuario> -p < scripts/schema.sql
```

O script cria o banco `restmetas` e as tabelas — **sem** os catálogos
`tipo_requisito` e `categoria_nao_funcional`: `requisito_kpi` grava
`tipo_requisito` (`TECNICO` \| `NAO_FUNCIONAL`) e `categoria` (nomes do catálogo
antigo, ex.: `Seguranca`) como domínios textuais, sem FK; `meta` não tem a
coluna `ano` (identidade por `kpi_id` + `periodo_referencia`). Valores fora do
domínio são **normalizados** antes da gravação (defaults `Confiabilidade` e
`META_NUMERICA`). A tabela **`tarefa`** guarda as sugestões geradas a partir
das metas (FK `kpi_id ON DELETE RESTRICT` + `UNIQUE (kpi_id, descricao)` para o
anti-duplicidade).

> A tabela `indicador` **não é populada pela API**. Insira ao menos um
> indicador manualmente antes de criar KPIs — a criação retorna **404** com
> mensagem PT-BR se o `indicador_id` não existir (falha de transação retorna
> **500** com mensagem amigável).

## Modelo do Ollama

O modelo usado pelas etapas de geração é definido por `OLLAMA_MODEL`
(precedência: variável de processo > `.env` > `scripts/ollama.env`):

- **Padrão**: `llama3.1:8b` — gravado em [`scripts/ollama.env`](scripts/ollama.env)
  (versionado).
- **Alternativa**: `phi4-mini` — para usar, basta definir `OLLAMA_MODEL=phi4-mini`
  no `.env` (ou trocar o valor em `scripts/ollama.env`); nenhum código muda.
  **Risco**: geração descontrolada (bench: 1 timeout em 1 execução) —
  `OLLAMA_TIMEOUT` (padrão 1200 s) encerra a chamada e a etapa vira falha
  controlada com retry.

> O contrato JSON das duas etapas de geração é instruído **no código**
> (`instrucaoMetas` e `instrucaoRequisitos` em `service/kpi_service.go`),
> e não em system prompt de modelo — por isso modelos base como
> `llama3.1:8b` funcionam sem `ollama create` do `Modelfile`.

Para recriar do zero uma máquina com o mesmo comportamento de prompt do projeto
há o [`scripts/Modelfile`](scripts/Modelfile) — receita **opcional** do modelo
customizado `kpi-requirement-generator`, derivada da **mesma base do padrão**
(`llama3.1:8b`): SYSTEM de disciplina de JSON e qualidade (o contrato de cada
etapa vem do código, sem formatos conflitantes), parâmetros `temperature 0.3`,
`top_k 40`, `top_p 0.9`, `num_ctx 4096` e `repeat_penalty 1.1`, **sem**
template/stops próprios — herda os nativos do llama3.1:8b (o ChatML e os
stops `</s>`/`USER:`/`ASSISTANT:` da antiga base `mistral:7b-instruct-q4_0`
degradavam a geração):

```bash
ollama create kpi-requirement-generator -f scripts/Modelfile
```

Para usar esse modelo customizado, aponte `OLLAMA_MODEL=kpi-requirement-generator`
— o `Modelfile` define **como** o modelo é feito, o `ollama.env`/`.env` define
**qual** modelo a API chama.

## Benchmark de modelos (Ollama)

**Data**: 23/11/2026 — comparação dos modelos locais com um único prompt de
teste (3 requisitos + 2 metas, limite 0–5 falhas, 3 meses), `temperature 0.3`,
`num_ctx 4096`, execução sequencial (sem paralelismo — Constituição V), 2
execuções por modelo. Modelo customizado `kpi-requirement-generator` não
participou (era o modelo em uso na data do teste).

| Modelo | Tempo por resposta | Velocidade | Conformidade com o prompt |
|---|---|---|---|
| **phi4-mini** | ~2 min | **2,24 tok/s** | ✓ 2/2 — 3 req + 2 metas em PT-BR; **1ª tentativa de run estourou timeout de 900 s** (geração sem fim), retry normal |
| **llama3.1:8b** | ~3,5 min | 1,46 tok/s | ✓ 2/2 — perfeito: 3 req + 2 metas, PT-BR, restrições 0–5 e 3 meses replicadas fielmente |
| kpi-requirement-generator-fast | ~2–5 min | ~1,5 tok/s | ✗/~ não obedeceu o prompt genérico (run 1: JSON em inglês, sem metas; run 2: JSON no formato do app) |
| qwen2.5-coder:14b | ~5–6,5 min | 0,83 tok/s | ✓ 2/2 — qualidade boa, o mais lento (14B numa CPU antiga) |

**Conclusão**: `llama3.1:8b` é o **padrão** pela combinação qualidade +
robustez (100% conforme, sem anomalias); `phi4-mini` é a alternativa
**rápida** (~2× mais tokens/s) com o risco de geração descontrolada
mitigado pelo `OLLAMA_TIMEOUT` (1200 s → falha controlada + retry por etapa).
Modelos `qwen2.5-coder:14b`, `kpi-requirement-generator-fast` e
`mistral:7b-instruct-q4_0` (base antiga do Modelfile) foram removidos do
Ollama local (23/11/2026); `kpi-requirement-generator` é recriável pelo
[`scripts/Modelfile`](scripts/Modelfile).

> Trocar `OLLAMA_MODEL` altera o **comportamento de geração** do pipeline
> (qualidade e formato do JSON retornado são do modelo) — unit tests não são
> afetados (dublês, sem Ollama), mas valide o E2E (criar KPI → `PROCESSADO`)
> após qualquer troca.

## Executando o serviço

```bash
go run main.go
```

O serviço sobe na porta **8080** e loga os endpoints disponíveis no início da
execução.

### Ciclo de vida e encerramento

- **Agente em segundo plano**: um singleton varre a fila `trabalho_geracao`
  (retomada imediata no start e varredura a cada 60 s) e processa **um
  trabalho por ciclo**, na sequência **metas → requisitos** — e a etapa
  **tarefas** (sob demanda, via `generate-tasks`), que só roda quando não há
  etapa de metas em aberto. A criação de KPI **nunca** chama o Ollama: ela
  grava o KPI + os 2 trabalhos numa única transação e o agente executa as
  etapas depois.
- **Status por etapa**: `CRIADO` → `Gerando Metas` → `Gerando Requisitos` →
  `PROCESSADO`, com `Falha Metas`/`Falha Requisitos` nos caminhos de falha —
  visíveis nas consultas (`erro_processamento` expõe o motivo em PT-BR).
  A geração de tarefas projeta o transitório `GERANDO_TAREFAS` e volta a
  `PROCESSADO` em sucesso **e** em falha. Retry é **por etapa**, após
  cooldown (15 min até 5 falhas; 24 h da 6ª em diante).
- **Coerência de período (FR-008a)**: `periodo_referencia` (`AAAA-MM`) tem o
  prefixo de ano realinhado na geração ao ano de criação do KPI (fuso
  `America/Sao_Paulo`; ex.: `2023-07` → `2026-07`) — `meta` **não** tem coluna
  `ano` e o merge com `reset=false` preserva as metas existentes por período.
  Requisitos usam `data_criacao` do instante da geração.
- **Encerramento gracioso** (`Ctrl+C` / `SIGTERM`): cancela o contexto →
  drena o agente (timeout 5 s) → `server.Shutdown` (timeout 10 s) → fecha o
  banco **por último**. Gerações em andamento abortam sem virar falha de
  negócio e os claims são liberados.
- **Retomada**: ao reiniciar, trabalhos `EM_PROCESSAMENTO` voltam a
  `PENDENTE` e os pendentes são reprocesados pelo ciclo inicial do agente
  (FR-011).

## Endpoints

| Método | Caminho | Propósito |
|--------|---------|-----------|
| GET | `/api/v1/health` | Health check |
| POST | `/api/v1/kpis` | Criar KPI com `objetivo` (payload de 5 campos; grava KPI + 2 trabalhos numa transação e responde com exatamente 5 campos, `status = CRIADO`) |
| GET | `/api/v1/kpis` | Listar KPIs ativos (cada item com `objetivo` e `status` por etapa) |
| GET | `/api/v1/kpis/{id}` | Buscar KPI com metas, `objetivo`, status por etapa, requisitos vigentes (sem `kpi_analisado`) e o campo aditivo **`tarefas`** (presente só quando o KPI já gerou; lista completa, sem paginação) |
| POST | `/api/v1/kpis/{id}/generate-structure` | Gerar Estrutura (Gerar metas/requisitos sob demanda com `reset*`; enfileira e responde ack assíncrono) |
| POST | `/api/v1/kpis/{id}/generate-tasks` | Gerar Tarefas (sem corpo; enfileira a etapa `TAREFA` e responde ack assíncrono de 5 campos com `status = GERANDO_TAREFAS`) |

Referência completa (payloads, respostas e códigos de status):
[docs/endpoints.md](docs/endpoints.md).

### Geração de tarefas (feature 006)

- **Fluxo**: `POST .../generate-tasks` (sem corpo) → pré-condições em PT-BR
  (400/404/409) → grava `GERANDO_TAREFAS` + trabalho `TAREFA` numa única
  transação → ack imediato (o Ollama **não** é chamado na requisição). O
  agente monta o prompt com a lista de metas, exige JSON
  `{"tarefas":[{"titulo":"...","descricao":"..."}]}`, deduplica **por
  descrição** e persiste a tabela `tarefa` em transação única — sucesso e
  falha devolvem o KPI a `PROCESSADO` (a falha expõe `erro_processamento` e
  grava **0 tarefas**).
- **Proteções**: rechamada com tarefas já gravadas → 409 (trava derivada da
  persistência); `resetMetas=true` para KPI com tarefas → 409; a FK
  `ON DELETE RESTRICT` impede excluir o KPI com tarefas; tarefas são
  snapshot imutável (nenhuma operação as atualiza ou apaga).

## Validação

- Coleção de chamadas de validação: `scripts/postman_collection.json`
- DDL do banco: `scripts/schema.sql`
- Limpeza de dados da PoC (ordem das FKs): `scripts/reset.sql`
- Configuração versionada do Ollama: `scripts/ollama.env`
- Definição do modelo Ollama (recriação): `scripts/Modelfile`

## Estrutura do projeto

```
main.go        # bootstrap: config, banco, cliente Ollama, agente, rotas, servidor + shutdown gracioso
routes/        # fronteira de entrada: roteamento dos endpoints
handlers/      # HTTP: validação de payload e respostas
service/       # orquestração: transações e chamada ao Ollama
database/      # conexão e queries MySQL
ollama/        # cliente HTTP ao Ollama (timeout configurável)
models/        # estruturas compartilhadas
config/        # carregamento de variáveis de ambiente
scripts/       # DDL (schema.sql), config do Ollama (ollama.env), Modelfile e coleção Postman
docs/          # documentação detalhada
```

## Documentação

- [docs/arquitetura.md](docs/arquitetura.md) — as 4 fronteiras do sistema e
  diagramas de fluxo
- [docs/endpoints.md](docs/endpoints.md) — referência dos endpoints
- [docs/dados.md](docs/dados.md) — tabelas, transações e persistência
