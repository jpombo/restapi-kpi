# Fase 0 — Pesquisa: Testes Unitários e Portão de Cobertura (Constituição III)

**Feature**: 002-unit-test-coverage | **Data**: 08/11/2026

Nenhum `NEEDS CLARIFICATION` permaneceu no Contexto Técnico; as decisões abaixo
consolidam os pontos que exigiam escolha, todas derivadas do spec, da
constituição (v1.1.0) ou das clarificações Q1–Q4.

## D1 — Stack de testes

- **Decisão**: biblioteca padrão `testing` + `net/http/httptest` +
  `github.com/DATA-DOG/go-sqlmock` (dependência exclusivamente de teste,
  adicionada ao `go.mod` apenas se/ quando necessária).
- **Justificativa**: convenção Go não usa framework de teste; `httptest` é o dublê
  padrão para fronteira HTTP; sqlmock é o dublê padrão do ecossistema para
  `database/sql` — permite exercitar as regras de transação/rollback do
  serviço sem MySQL vivo (FR-004/FR-005).
- **Alternativas consideradas**: framework externo (ex.: testify) — rejeitado:
  dependência extra sem necessidade, mensagens de asserção em PT-BR ficam mais
  simples com stdlib; banco em contêiner — rejeitado: exige serviço vivo,
  viola FR-004/FR-005 e o hardware restrito da constituição.

## D2 — Isolamento da fronteira de IA (Ollama) no serviço

- **Decisão**: interface estreita `RequirementGenerator` no pacote `service`
  com um único método `GenerateRequirements(kpiJSON string) (string, error)`;
  `*ollama.Client` satisfaz a interface sem mudança (adaptador natural);
  testes do serviço injetam um falso com respostas roteirizadas.
- **Justificativa**: Princípio III exige isolamento atrás de interfaces estreitas;
  método único já é o formato da API do cliente; mudança mínima (tipo do
  parâmetro/campo), comportamento observável idêntico (FR-010, Premissas).
- **Alternativas consideradas**: httptest dentro dos testes de serviço —
  rejeitado: acopla testes de regra de negócio à camada HTTP e torna
  determinismo do fluxo assíncrono (goroutine) mais difícil; não testa o
  contrato do próprio cliente (fica em D5).

## D3 — Isolamento da fronteira de banco no serviço

- **Decisão**: fakear no seam nativo `database/sql` com sqlmock, injetado
  em `database.DB{Conn}` (campo público já existente); nenhuma mudança em
  `database/db.go` nem nas queries (parâmetros `?` preservados).
- **Justificativa**: as regras de negócio prioritárias (US1) são a orquestração de
  transação, rollback total, existência do indicador e propagação de erro —
  todas vivem em `service/` sobre `tx.QueryRow/Exec/Commit`; sqlmock roteiriza
  exatamente esses pontos (inclusive `sql.ErrNoRows` e falha de Exec→Rollback)
  sem servidor vivo. `*sql.Rows` e `sql.Result` são concretos e não podem ser
  implementados à mão por um dublê — o seam do driver é o único fakeável.
- **Alternativas consideradas**: interface de domínio (`Store` com métodos
  granulares) — rejeitado: empurraria a regra de transação (o coração da US1)
  para `database/` ou exigiria refatoração grande com risco de mudança de
  comportamento, violando a "refatoração mínima" das Premissas; mock de
  `*database.DB` por herança — impossível em Go (sem herança).

## D4 — Isolamento da fronteira de persistência nos handlers

- **Decisão**: interface estreita `KPIProvider` no pacote `handlers` com os
  4 métodos de serviço usados; `*service.KPIService` satisfaz sem mudança;
  testes de fronteira injetam um falso que devolve respostas/erros roteirizados.
- **Justificativa**: FR-003 exige que testes de fronteira validem **apenas**
  contrato de dados e condicionais de erro — com falso de serviço, o teste do
  handler exercita exclusivamente o mapeamento falha → status/mensagem e a
  forma do corpo, sem duplicar regras de negócio nem montar sqlmock.
- **Alternativas consideradas**: handler testando contra serviço real +
  sqlmock — rejeitado: mistura regra de negócio em teste de fronteira,
  viola o espírito de FR-003 e aumenta custo de manutenção do teste.

## D5 — Testes do cliente Ollama (fronteira externa)

- **Decisão**: `httptest.NewServer` local simulando o endpoint `/api/generate`
  do Ollama para testar `ollama/client.go`: contrato da requisição (model,
  prompt, stream, temperature), decodificação da resposta, status ≠ 200 →
  erro, corpo malformado → erro, servidor indisponível → erro.
- **Justificativa**: US2.8 exige condicionais de erro da fronteira externa sem
  travamento/pânico; `httptest` é servidor de teste local, não Ollama vivo
  (FR-004); valida também os timeouts configurados sem esperar minutos.
- **Alternativas consideradas**: falso injetado no client (interface de
  `http.RoundTripper`) — rejeitado: `RoundTripper` já é interface estreita
  nativa e `httptest` cobre o mesmo caminho com menos código; pular testes do
  client — rejeitado: deixa `ollama/` (incluído na base) sem cobertura e
  descuida do Princípio V.

## D6 — Estratégia para o fluxo assíncrono (goroutine de geração)

- **Decisão**: falso gerador com gatilhos controláveis (canal/`sync.WaitGroup`
  + flag de bloqueio): cenário A — criação retorna sucesso enquanto o gerador
  ainda está bloqueado (prova de não bloqueio); cenário B — gerador retorna
  erro e a resposta de criação permanece a mesma (falha não afeta inserts
  confirmados); sempre com timeout de segurança no teste para falhar rápido em
  vez de pendurar a suíte.
- **Justificativa**: US1.4/US1.5 exigem não-bloqueio e isolamento de falha;
  determinismo sem `time.Sleep` longo preserva o alvo de < 60 s (hardware
  restrito).
- **Alternativas consideradas**: testar só a função síncrona interna —
  rejeitado: não comprova o não-bloqueio da resposta; `time.Sleep` fixo —
  rejeitado: lento e frágil (flakiness).

## D7 — Base de cobertura e comando do portão

- **Decisão**: comando documentado em `docs/testes.md`:
  `go test` sobre `./handlers/... ./service/... ./database/... ./models/... ./ollama/...`
  com `-coverpkg` listando explicitamente os 5 pacotes incluídos e
  `-coverprofile`; total via `go tool cover -func | tail -1` deve ser ≥ 80%.
  Excluídos: `main` (bootstrap), `routes` (mapeamento), `config` (carga de
  configuração) — clarificações Q1/Q3.
- **Justificativa**: `-coverpkg` explícito impede que pacotes excluídos entrem no
  denominador; comando único reproduzível sustenta FR-006/FR-008 e SC-001/
  SC-005; `models` sem funções não afeta o denominador.
- **Alternativas consideradas**: `go test ./...` puro — rejeitado: incluiria
  `main`/`routes`/`config` no denominador, contrariando Q1/Q3; ferramenta de
  terceiros de cobertura — rejeitado: dependência extra, stdlib atende.

## D8 — Local e forma da documentação durável (FR-008/FR-011)

- **Decisão**: `docs/testes.md` contendo (a) instruções de execução e de
  medição de cobertura com a exclusão da base, (b) lista de regras de negócio
  mapeadas com cenários de sucesso/falha e respectivos arquivos de teste,
  (c) lista de contratos e condicionais de erro das fronteiras. Conteúdo
  espelha `specs/002-unit-test-coverage/contracts/boundary-contracts.md`.
- **Justificativa**: clarificação Q4 (opção A) + Princípio IV; artefato em `docs/`
  já é convenção do projeto (arquitetura, endpoints, dados).
- **Alternativas consideradas**: README — rejeitado: denso, já dedicado a
  visão geral; só no PR — rejeitado: não durável (Q4).

## D9 — Tratamento de defeitos e preservação de comportamento

- **Decisão**: testes codificam o comportamento atual (inclusive status 304
  e mensagens PT-BR); defeitos encontrados entram como reporte na descrição
  do PR; correção apenas quando indispensável para o teste existir (FR-007,
  clarificação Q2).
- **Justificativa**: Premissas do spec; evita escopo contaminado por correções
  sem cobertura de contrato.
- **Alternativas consideradas**: corrigir tudo no caminho — rejeitado: amplia
  escopo, quebra FR-010 se alterar status/respostas.

## D10 — Idioma e nomes nos testes

- **Decisão**: nomes de função/teste em inglês (identificador, convenção Go);
  mensagens de falha, `t.Log` e asserções sobre texto da API em PT-BR
  (FR-009, Princípio VI).
- **Justificativa**: Princípio VI distingue identificador × comunicação; mensagens
  da API são PT-BR e devem ser asseridas como estão.
- **Alternativas consideradas**: tudo em inglês — rejeitado: viola Princípio VI
  para comunicação human-facing; tudo em PT-BR — rejeitado: identificadores
  em PT-BR violam a própria constituição.

## Status final

Todos os pontos em aberto do Contexto Técnico resolvidos; nenhum
`NEEDS CLARIFICATION` remanescente. Pronto para Fase 1.
