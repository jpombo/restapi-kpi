# restapi-kpi

> **Este projeto é uma PoC de estudo (Proof of Concept).**
> Não usar em produção. Propósito: praticar integração de API REST com MySQL e
> geração de requisitos via IA (Ollama).

API REST que recebe requisições nos endpoints, alimenta uma base de dados MySQL
(KPIs, metas e requisitos) e usa o Ollama para gerar requisitos de software a
partir dos KPIs — retornando ao chamador o status do processamento.

## Pré-requisitos

| Item | Obrigatório? | Observação |
|------|--------------|------------|
| Go 1.21+ | **Sim** | Compilação e execução do serviço |
| MySQL 8.x | **Sim** | Banco `restmetas` (DDL em `scripts/schema.sql`) |
| Ollama | Não (opcional) | Sem ele, **criação e consulta de KPI funcionam normalmente**; apenas a geração de requisitos falha de forma controlada (HTTP 304) ou em log. Modelo usado: `kpi-requirement-generator` (recriável com `scripts/Modelfile`) |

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
| `OLLAMA_MODEL` | Nome do modelo a usar — valor preservado em `scripts/ollama.env` |
| `OLLAMA_TIMEOUT` | Timeout do Ollama em segundos (padrão: 600) |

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

O script cria o banco `restmetas`, as tabelas e os seeds necessários
(`tipo_requisito` com IDs fixos 1 e 2, categorias não funcionais).

> A tabela `indicador` **não é populada pela API**. Insira ao menos um
> indicador manualmente antes de criar KPIs — a criação retorna **404** com
> mensagem PT-BR se o `indicador_id` não existir (falha de transação retorna
> **500** com mensagem amigável).

## Modelo do Ollama

A definição completa do modelo que gera requisitos está versionada em
[`scripts/Modelfile`](scripts/Modelfile) — extraída de
`ollama show kpi-requirement-generator`: base `mistral:7b-instruct-q4_0`,
prompt de sistema, template de chat e parâmetros (`temperature 0.3`,
`top_k 40`, `top_p 0.9`, `num_ctx 4096`, `repeat_penalty 1.1`, stops).

Para recuperar o mesmo comportamento numa máquina nova (ou após perder o
modelo):

```bash
ollama create kpi-requirement-generator -f scripts/Modelfile
```

O nome criado deve ser igual ao de `OLLAMA_MODEL` (`scripts/ollama.env`) —
o `Modelfile` define **como** o modelo é feito, o `ollama.env` define **qual**
modelo a API chama.

## Executando o serviço

```bash
go run main.go
```

O serviço sobe na porta **8080** e loga os endpoints disponíveis no início da
execução.

### Ciclo de vida e encerramento

- **Agente em segundo plano**: um singleton processa KPIs `CRIADO`/`FALHA`
  (retomada imediata no start e varredura a cada 60 s). A criação de KPI
  **nunca** chama o Ollama — a geração é feita pelo agente ou pelo endpoint
  síncrono.
- **Encerramento gracioso** (`Ctrl+C` / `SIGTERM`): cancela o contexto →
  drena o agente (timeout 5 s) → `server.Shutdown` (timeout 10 s) → fecha o
  banco **por último**. Gerações em andamento abortam sem marcar `FALHA` e
  os claims são liberados.
- **Retomada**: ao reiniciar, registros `CRIADO`/`FALHA` pendentes são
  reprocesados automaticamente pelo ciclo inicial do agente (FR-011).

## Endpoints

| Método | Caminho | Propósito |
|--------|---------|-----------|
| GET | `/api/v1/health` | Health check |
| POST | `/api/v1/kpis` | Criar KPI com metas (`status = CRIADO`; geração via agente) |
| GET | `/api/v1/kpis` | Listar KPIs ativos |
| GET | `/api/v1/kpis/{id}` | Buscar KPI com metas por ID |
| POST | `/api/v1/kpis/{id}/generate-requirements` | Gerar requisitos (síncrono) para KPI existente |

Referência completa (payloads, respostas e códigos de status):
[docs/endpoints.md](docs/endpoints.md).

## Validação

- Coleção de chamadas de validação: `scripts/postman_collection.json`
- DDL do banco: `scripts/schema.sql`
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
