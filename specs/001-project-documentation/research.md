# Phase 0 — Research: Documentação do Projeto restapi-kpi

**Feature**: 001-project-documentation | **Data**: 2026-11-08

Nenhum `NEEDS CLARIFICATION` permaneceu no Technical Context; as decisões abaixo
consolidam os pontos que exigiam escolha, todas derivadas do spec, da
constituição (v1.1.0) ou das clarificações Q1/Q2.

## D1 — Localização dos documentos de produto

- **Decision**: README.md na raiz (porta de entrada, conciso) + pasta `docs/`
  com os documentos de aprofundamento (`arquitetura.md`, `endpoints.md`,
  `dados.md`).
- **Rationale**: FR-007/FR-008 exigem README como porta de entrada; FR-001–FR-006
  exigem profundidade que deixaria o README denso. Padrão comum de repositórios
  Go mantém README curto e docs separados.
- **Alternatives considered**: tudo no README (rejeitado: violaria SC-002 ao
  inviabilizar leitura rápida); wiki externo (rejeitado: sai do repositório,
  quebra Princípio IV de documentação no mesmo commit).

## D2 — Formato do diagrama de fluxo

- **Decision**: Mermaid textual embutido em `docs/arquitetura.md` (clarificação
  Q2, opção A).
- **Rationale**: versionável em git, diffável, renderiza no GitHub sem
  ferramenta externa, sustenta SC-003 (identificação das 4 fronteiras ≤10 min).
- **Alternatives considered**: apenas texto (rejeitado: perde visão de fluxo);
  imagem PNG/SVG gerada (rejeitado: binário não diffável, ferramenta extra,
  dessincroniza do código).

## D3 — Tratamento de divergências encontradas

- **Decision**: Somente reportar (clarificação Q1, opção A) — anotar em seção
  própria da documentação ou no corpo do PR; não alterar código, coleção nem DDL.
- **Rationale**: escopo da feature é documental (Assumptions do spec); mudar
  artefatos seria trabalho de código sem cobertura de testes associada.
- **Alternatives considered**: corrigir coleção/DDL automaticamente (rejeitado:
  fora de escopo); refletir artefato divergente sem reportar (rejeitado:
  silenciaria a divergência, violando SC-004).

## D4 — Método de validação de paridade (docs × código × artefatos)

- **Decision**: Checklist de paridade executado manualmente no quickstart:
  listar endpoints de `routes/route.go` e comparar com `docs/endpoints.md`,
  README e `scripts/postman_collection.json`; comparar tabelas citadas em
  `docs/dados.md` com `scripts/schema.sql`.
- **Rationale**: o projeto não tem testes automatizados (PoC); a constituição
  exige gates verificáveis — checklist executável é o gate possível sem criar
  infraestrutura de teste (escopo desta feature é só documentação).
- **Alternatives considered**: teste Go que faz parse das fontes (rejeitado:
  introduz código de teste para uma feature documental, ampliando escopo);
  validação só por revisão humana (rejeitado: não é mensurável para SC-001/SC-004).

## D5 — Semântica de status documentada (inclusive HTTP 304)

- **Decision**: documentar o comportamento real: 200 no sucesso, 304 em falha
  de persistência (criação e geração), 400 validação, 404 não encontrado,
  500 falha interna de leitura — conforme `handlers/kpi_handler.go`.
- **Rationale**: Assumptions do spec preservam a semântica atual; o documento
  deve descrever o sistema como é, e divergências de semântica (se julgadas
  problemáticas) entram como reporte, não mudança.
- **Alternatives considered**: "corrigir" 304 → 4xx/5xx na doc (rejeitado:
  doc mentiria sobre o sistema); alterar o código (rejeitado: fora de escopo).

## D6 — Comportamento assíncrono × síncrono da geração

- **Decision**: documentar os dois fluxos distintos: criação de KPI dispara
  geração de requisitos em goroutine (status imediato = persistência do
  KPI/metas); geração para KPI existente é síncrona (status = geração completa).
- **Rationale**: FR-004/FR-006 e edge case "retorno assíncrono" do spec; é o
  ponto mais contraintuitivo para o leitor e exclarece SC-003.
- **Alternatives considered**: descrever como uniformemente síncrono (rejeitado:
  falso); omitir (rejeitado: viola FR-004).

## D7 — Idioma e formatação

- **Decision**: PT-BR integral (constituição VI); datas dd/mm/aaaa; R$ para
  valores monetários; identificadores de código em inglês preservados como no
  código-fonte.
- **Rationale**: Princípio VI da constituição; FR-009.
- **Alternatives considered**: inglês para alcance técnico (rejeitado: viola
  constituição).

## Status final

Todos os pontos em aberto do Technical Context resolvidos; nenhum
`NEEDS CLARIFICATION` remanescente. Pronto para Phase 1.
