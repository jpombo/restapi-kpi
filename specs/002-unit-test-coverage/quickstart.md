# Quickstart — Validação da feature 002-unit-test-coverage

**Feature**: 002-unit-test-coverage | **Data**: 08/11/2026

Guia de validação ponta a ponta da suíte de testes e do portão de cobertura.
Não inclui código de implementação nem os testes em si (isso fica em
`tasks.md`/implementação); serve para provar que a feature cumpre o spec.

## Pré-requisitos

- Go 1.21+ instalado (o projeto já compila com ele).
- **MySQL parado/ausente** e **Ollama parado/ausente** — a suíte NÃO pode
  usá-los (FR-004/FR-005). Se estiverem rodando, pode deixar: nenhum teste
  deve conectá-los.
- Clone do repositório na branch da feature.

## Cenário V1 — Compilação e análise estática (gate de qualidade)

```bash
go build ./...
go vet ./...
```

**Esperado**: ambos sem saída de erro (SC-006).

## Cenário V2 — Suíte completa sem serviços externos (SC-002, FR-005)

```bash
go test ./handlers/... ./service/... ./database/... ./models/... ./ollama/... -count=1
```

**Esperado**: todos os pacotes `ok` (ou `no test files` apenas para
`models`), zero falhas, execução em < 60 s, sem nenhuma tentativa de conexão
MySQL/Ollama (falha imediata se algum teste tentar: nenhum serviço está
disponível).

## Cenário V3 — Portão de cobertura ≥ 80% (FR-001, SC-001)

```bash
go test \
  -count=1 \
  -coverpkg=kpi-requirement-generator/handlers,kpi-requirement-generator/service,kpi-requirement-generator/database,kpi-requirement-generator/models,kpi-requirement-generator/ollama \
  -coverprofile=coverage.out \
  ./handlers/... ./service/... ./database/... ./models/... ./ollama/...

go tool cover -func=coverage.out | tail -n 1
```

**Esperado**:

- Linha `total` com percentual **≥ 80.0%**;
- o perfil NÃO contém `main`, `routes` nem `config` (exclusões Q1/Q3 —
  verifique com `grep -c 'main.go\|routes/\|config/' coverage.out` → `0`);
- resultado registrado na descrição do PR (FR-006).

Se o total ficar abaixo de 80%: a mudança está **bloqueada** (SC-002).

## Cenário V4 — Contratos e condicionais de erro preservados (FR-003, SC-004)

```bash
go test ./handlers/... -v
go test ./ollama/... -v
```

**Esperado**: cenários verdes cobrindo — cada campo obrigatório ausente →
400; JSON inválido → 400; ID não numérico → 400; falha de serviço → 304;
KPI inexistente → 404; falha de leitura → 500; sucesso → 200 com forma do
corpo; cliente Ollama: status ≠ 200 / corpo malformado / conexão recusada →
erro controlado. Detalhe exato das asserções:
[`contracts/boundary-contracts.md`](./contracts/boundary-contracts.md).

## Cenário V5 — Regras de negócio internas (FR-002, SC-003)

```bash
go test ./service/... -v
go test ./database/... -v
```

**Esperado**: todos os cenários de sucesso e falha das regras `RN-01`…`RN-14`
verdes (catálogo em [`data-model.md`](./data-model.md) §2); em particular:
indicador ausente → erro sem escrita; falha em insert → rollback total;
geração assíncrona não bloqueia e falha não altera resposta; parse com JSON
embutido/som/inválido; transação de requisitos com falha propagada.

## Cenário V6 — Documentação durável (FR-008, FR-011, SC-005)

```bash
test -f docs/testes.md && echo OK
grep -c 'RN-' docs/testes.md
grep -c 'go test' docs/testes.md
```

**Esperado**:

- `docs/testes.md` existe;
- contém a lista de regras de negócio (`RN-` ≥ 14 ocorrências) e a lista de
  contratos/condicionais de fronteira;
- contém os comandos de execução e de medição de cobertura **com a exclusão
  da base** (bootstrap/rotas/config) documentada;
- um leitor consegue rodar V2 e V3 apenas com esse documento (SC-005).

## Cenário V7 — Nada proibido foi alterado (FR-010)

```bash
git diff --stat main...HEAD -- scripts/ docs/endpoints.md docs/dados.md docs/arquitetura.md README.md
```

**Esperado**: sem alterações nos artefatos de contrato/DDL/documentação da
feature 001 e sem mudança em `scripts/postman_collection.json` e
`scripts/schema.sql`. Defeitos encontrados nos testes aparecem apenas como
reporte na descrição do PR (FR-007).

## Resultado esperado da validação

| Cenário | Critério de aceite coberto |
|---------|----------------------------|
| V1 | SC-006 |
| V2 | SC-002, FR-005 |
| V3 | SC-001, SC-002 (portão), FR-001, FR-006 |
| V4 | SC-004, FR-003 |
| V5 | SC-003, FR-002 |
| V6 | SC-005, FR-008, FR-011 |
| V7 | FR-010, FR-007 |
