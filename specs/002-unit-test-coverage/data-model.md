# Fase 1 — Modelo de Dados: Testes Unitários e Portão de Cobertura

**Feature**: 002-unit-test-coverage | **Data**: 08/11/2026

Esta feature não altera dados em persistência nem contratos de endpoint; o
modelo abaixo cobre (a) as estruturas de suporte aos testes (interfaces
estreitas e dublês), (b) o catálogo de regras de negócio que a suíte deve
exercer (base do FR-011/SC-003) e (c) a entidade resultado do portão de
cobertura (FR-001/SC-001).

## 1. Estruturas de suporte de teste (criadas pela feature)

### Interface `RequirementGenerator` (pacote `service`)

| Atributo | Regra |
|----------|-------|
| Método | `GenerateRequirements(kpiJSON string) (string, error)` — único método (D2) |
| Implementação de produção | `*ollama.Client` satisfaz sem mudança (adaptador natural) |
| Dublê de teste | Falso com resposta/erro roteirizável; gatilho de bloqueio para o cenário assíncrono (D6) |
| Restrição | Não altera comportamento observável da API (FR-010) |

### Interface `KPIProvider` (pacote `handlers`)

| Atributo | Regra |
|----------|-------|
| Métodos | os 4 usados pelo handler: `CreateKPIWithMetasAndGenerateRequirements`, `GetKPIWithMetas`, `GenerateRequirementsForExistingKPI`, `GetAllKPIs` |
| Implementação de produção | `*service.KPIService` satisfaz sem mudança (D4) |
| Dublê de teste | Falso devolvendo resposta de sucesso ou erro roteirizado por cenário — teste de fronteira exercita apenas mapeamento falha → status/mensagem (FR-003) |

### Fiação do falso de banco (testes de `service` e `database`)

| Atributo | Regra |
|----------|-------|
| Seam | `database.DB{Conn: sqlmock.DB()}` — campo público existente, nenhuma mudança em `db.go` (D3) |
| Roteirização | `ExpectBegin/ExpectQuery/ExpectExec/ExpectCommit/ExpectRollback` + erro injetável por chamada (falha no 1º/2º insert, `sql.ErrNoRows`, falha de commit, falha de leitura) |
| Restrição | Nenhum teste abre conexão MySQL real (FR-004/FR-005) |

### Falso de fronteira HTTP do Ollama (testes de `ollama`)

| Atributo | Regra |
|----------|-------|
| Seam | `httptest.NewServer` respondendo `/api/generate` (D5) |
| Roteirização | 200 + JSON válido / 200 + corpo malformado / status 500 / conexão recusada |
| Restrição | Servidor local de teste, nunca Ollama real (FR-004) |

## 2. Catálogo de regras de negócio (inventário preliminar — FR-011/SC-003)

Estrutura de cada entrada (espelhada em `docs/testes.md` na implementação):

| Campo | Regra |
|-------|-------|
| ID | `RN-NN` sequencial |
| Regra | descrição comportamental em PT-BR |
| Caminho de sucesso | cenário Given/When/Then coberto |
| Caminhos de falha | todos os cenários de erro cobertos |
| Arquivo de teste | `_test.go` + nome da função que a cobre |

Inventário extraído do código (`service/kpi_service.go`, `handlers/kpi_handler.go`):

| ID | Regra | Sucesso | Falhas |
|----|-------|---------|--------|
| RN-01 | Criação exige indicador existente antes de qualquer escrita | indicador encontrado → segue para insert | indicador ausente → erro "não encontrado", zero escritas |
| RN-02 | KPI + metas em transação única com rollback total | todos os inserts OK → commit | falha em qualquer insert → rollback total, erro retornado |
| RN-03 | Commit só após todas as inserções | commit OK → segue | falha no commit → erro, sem resposta de sucesso |
| RN-04 | Resposta de sucesso só com `success: true` e mensagem PT-BR | `CompleteKPIResponse` montado pós-commit | — |
| RN-05 | Geração de requisitos é assíncrona e não bloqueia a resposta | resposta retorna com gerador ainda ativo | gerador com erro → resposta de criação inalterada |
| RN-06 | Falha ao reler indicador pós-commit não invalida o sucesso | relect OK → indicador completo | relect falha → fallback "Indicador não encontrado", sucesso preservado |
| RN-07 | Interpretação da resposta do Ollama extrai o JSON embutido | JSON em texto livre → requisitos decodificados | sem `{`/`}` → erro; JSON inválido → erro; nada salvo |
| RN-08 | Requisitos gerados são salvos em transação própria | todas as gravações OK → commit | falha em gravação → erro com código do requisito |
| RN-09 | Requisito não funcional resolve categoria por nome | categoria existe → FK preenchida | categoria ausente → FK nula, gravação prossegue |
| RN-10 | Listagem retorna apenas KPIs ativos, mais recentes primeiro | filtro `ativo = TRUE` + ordenação | erro de leitura → erro propagado |
| RN-11 | Geração para KPI existente propaga falha de busca/geração/gravação | fluxo completo OK → requisitos | KPI inexistente → erro; geração falha → erro; gravação falha → erro |
| RN-12 | Conversão de entidades para DTOs de resposta | metas/KPI convertidos campo a campo | — |
| RN-13 | Validação de campos obrigatórios na fronteira (nome, indicador_id, tipo_meta, periodicidade) | payload completo → processo | campo ausente → erro PT-BR nomeando o campo (→ 400) |
| RN-14 | Leituras de persistência usam queries parametrizadas e propagam erro do driver | scan OK → dados devolvidos | erro do driver → erro devolvido, nunca dados parciais silenciosos |

> RN-13/RN-14 são exercitadas nos testes de fronteira/persistência conforme
> FR-003 (apenas contrato e condicionais) e FR-002 (regra interna de
> propagação). A lista final em `docs/testes.md` referencia os testes
> exatos (FR-011).

## 3. Catálogo de contratos de fronteira (FR-011/SC-004)

Estrutura de cada entrada (inventário completo em
[`contracts/boundary-contracts.md`](./contracts/boundary-contracts.md)):

| Campo | Regra |
|-------|-------|
| Ponto de entrada | endpoint HTTP ou fronteira externa (cliente Ollama) |
| Contrato de envio | corpo/campos aceitos + forma da resposta de sucesso |
| Condicionais de erro | falha → status HTTP → mensagem PT-BR esperada |
| Restrição de teste | apenas estas asserções — nada de lógica interna (FR-003) |

## 4. Entidade: resultado do portão de cobertura (FR-001/FR-006)

| Atributo | Regra |
|----------|-------|
| Artefato | perfil de cobertura gerado por execução (`coverage.out`, gerado localmente, não versionado) |
| Base (denominador) | pacotes `handlers`, `service`, `database`, `models`, `ollama` via `-coverpkg` explícito |
| Exclusões | `main` (bootstrap), `routes` (mapeamento de rotas), `config` (carga de configuração) — Q1/Q3, documentadas em `docs/testes.md` |
| Portão | total ≥ 80% (FR-001); abaixo disso a mudança está bloqueada (SC-001/SC-002) |
| Evidência | número total registrado na descrição do PR (FR-006) |

## 5. Transições de estado

Não há transições de estado de domínio novas (feature de testes). O único
ciclo relevante é o fluxo de trabalho exigido pela constituição:
`red (teste falha) → green (implementação/existente passa) → medição de
cobertura ≥ 80% → documentação atualizada → mudança completa` (Princípio III
+ gates de qualidade).
