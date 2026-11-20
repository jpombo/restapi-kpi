---

description: "Lista de tarefas de implementação da feature"
---

# Tarefas: Documentação do Projeto restapi-kpi

**Entrada**: Documentos de design em `/specs/001-project-documentation/`

**Pré-requisitos**: plan.md, spec.md, research.md, data-model.md, contracts/endpoints.md, quickstart.md

**Testes**: NÃO incluídos — a especificação não solicita testes; esta feature é
documental (validação via checklists e cenários do quickstart.md).

**Organização**: Tarefas agrupadas por user story para implementação e
validação independentes.

## Formato: `[ID] [P?] [Story] Descrição`

- **[P]**: Paralelizável (arquivos distintos, sem dependências em tarefas incompletas)
- **[Story]**: User story a que pertence (US1, US2, US3)
- Caminhos de arquivo exatos em cada descrição

## Convenções de Caminho

- Documentação de produto: `README.md` (raiz) e `docs/` (raiz do repositório)
- Artefatos de processo: `specs/001-project-documentation/`
- Código de produção: NÃO alterado (clarificação Q1)

## Fase 1: Preparação (infraestrutura compartilhada)

**Propósito**: inicializar a estrutura de documentação e estabelecer a linha de base

- [X] T001 Criar o diretório `docs/` na raiz do repositório com arquivos de preenchimento `docs/arquitetura.md`, `docs/endpoints.md`, `docs/dados.md`
- [X] T002 [P] Registrar a linha de base de build executando `go build ./...` e `go vet ./...` e anotando os resultados (confirma nenhuma deriva de código antes do trabalho de documentação)

---

## Fase 2: Fundação (pré-requisitos bloqueantes)

**Propósito**: levantar o material factual extraído do código, do qual TODAS as
user stories dependem

**⚠️ CRÍTICO**: Nenhuma escrita de documentação começa antes desta fase

- [X] T003 Extrair o inventário de endpoints (método, caminho, handler, status retornados) de `routes/route.go` e `handlers/kpi_handler.go`, conciliado com `specs/001-project-documentation/contracts/endpoints.md`
- [X] T004 [P] Extrair o inventário de configuração (variáveis `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_LOCAL`, `DB_NAME`, `OLLAMA_URL`, `OLLAMA_MODEL`, `OLLAMA_TIMEOUT`, porta 8080, sem valores secretos) de `config/config.go` e `main.go`
- [X] T005 [P] Extrair o inventário de tabelas e transações (`indicador`, `kpi`, `meta`, `requisito_kpi`, `categoria_nao_funcional`; transação KPI+metas com rollback; transação separada de requisitos) de `scripts/schema.sql` e `service/kpi_service.go`
- [X] T006 [P] Extrair o inventário de comportamento do Ollama (timeout `OLLAMA_TIMEOUT` padrão 600s, geração assíncrona na criação em `service/kpi_service.go`, geração síncrona em `GenerateRequirementsForExistingKPI`, cliente HTTP em `ollama/client.go`) de `service/kpi_service.go` e `ollama/client.go`

**Ponto de verificação**: base factual pronta — US1, US2 e US3 podem iniciar

---

## Fase 3: User Story 1 - Compreensão das fronteiras do sistema (Prioridade: P1) 🎯 MVP

**Objetivo**: documentar as 4 fronteiras (entrada, processamento, persistência,
retorno) com diagrama de fluxo, em `docs/arquitetura.md`

**Teste independente**: leitor consulta apenas `docs/arquitetura.md` e aponta, em
até 10 minutos, cada fronteira com o que entra, o que sai e sua responsabilidade
(SC-003), incluindo o diagrama Mermaid (FR-012)

### Implementação da User Story 1

- [X] T007 [US1] Escrever a seção das quatro fronteiras (Entrada: endpoints de `routes/route.go`; Processamento: chamada Ollama; Persistência: transações MySQL; Retorno: status ao chamador) em `docs/arquitetura.md`
- [X] T008 [US1] Adicionar o diagrama de fluxo Mermaid mostrando a sequência entrada → Ollama → MySQL → retorno do status em `docs/arquitetura.md` (depende de T007)
- [X] T009 [US1] Documentar a arquitetura em camadas (roteamento → handlers → serviço → banco/Ollama) e o fluxo assíncrono (criação dispara geração em segundo plano; resposta refere-se à persistência) versus o fluxo síncrono (`POST /api/v1/kpis/{id}/generate-requirements`) em `docs/arquitetura.md` (depende de T007, baseado em T006)
- [X] T010 [US1] Validar SC-003 realizando a leitura de `docs/arquitetura.md` em até 10 minutos sem consultar o código e registrando o resultado nas notas do cenário V3 de `specs/001-project-documentation/quickstart.md`

**Ponto de verificação**: US1 testável e entregável isoladamente (MVP)

---

## Fase 4: User Story 2 - README do projeto como porta de entrada (Prioridade: P2)

**Objetivo**: gerar `README.md` na raiz com declaração de PoC de estudo e
instruções completas de uso

**Teste independente**: seguir exclusivamente `README.md` em máquina limpa até
serviço respondendo e um endpoint validado em até 15 minutos (SC-002), com
menção explícita de PoC de estudo (SC-005)

### Implementação da User Story 2

- [X] T011 [US2] Escrever a seção de propósito do `README.md` declarando explicitamente o projeto como "PoC de estudo" (Proof of Concept) em PT-BR conforme FR-007
- [X] T012 [US2] Adicionar as seções de pré-requisitos, configuração de ambiente (variáveis de `config/config.go` sem valores secretos), preparação do banco via `scripts/schema.sql` e inicialização do serviço (porta 8080) no `README.md` (depende de T011, T004)
- [X] T013 [US2] Adicionar a tabela de lista de endpoints (método, caminho, propósito) correspondente ao inventário de T003 e link para `docs/endpoints.md` no `README.md` (depende de T011, T003)
- [X] T014 [US2] Validar SC-002/SC-005 realizando o percurso de preparação usando apenas o README e registrando o tempo decorrido e a verificação da menção de PoC nas notas do cenário V5 de `specs/001-project-documentation/quickstart.md`

**Ponto de verificação**: README funcional como porta de entrada, independente de US1/US3

---

## Fase 5: User Story 3 - Referência executável de endpoints e banco (Prioridade: P3)

**Objetivo**: gerar referência detalhada de endpoints (`docs/endpoints.md`) e de
dados (`docs/dados.md`) alinhadas à coleção de validação e ao DDL

**Teste independente**: cada chamada descrita em `docs/endpoints.md` executada
contra o serviço retorna os status documentados; tabelas citadas em
`docs/dados.md` existem em `scripts/schema.sql`

### Implementação da User Story 3

- [X] T015 [P] [US3] Documentar os 5 endpoints com método, caminho, payload de requisição, forma da resposta e status (200/400/404/500/304 conforme `contracts/endpoints.md`) em `docs/endpoints.md`
- [X] T016 [P] [US3] Documentar as tabelas do fluxo (`indicador`, `kpi`, `meta`, `requisito_kpi`, `categoria_nao_funcional`), as duas transações com atomicidade/rollback e a referência a `scripts/schema.sql` como fonte da verdade, além da seção de relatório de divergências (somente relatório, Q1) em `docs/dados.md` (baseado em T005)
- [X] T017 [US3] Adicionar links cruzados entre `README.md`, `docs/arquitetura.md`, `docs/endpoints.md` e `docs/dados.md` (depende de T013, T007, T015, T016)
- [X] T018 [US3] Validar SC-001/SC-004 comparando `docs/endpoints.md` com `routes/route.go` e `scripts/postman_collection.json` e registrando os resultados nas notas do cenário V2 de `specs/001-project-documentation/quickstart.md`

**Ponto de verificação**: todas as user stories independentemente funcionais

---

## Fase 6: Polimento e preocupações transversais

**Propósito**: validação transversal, sincronia e convenções

- [X] T019 [P] Executar o checklist de paridade docs × `routes/route.go` × `README.md` × `scripts/postman_collection.json` (método, caminho, status) e registrar qualquer divergência como somente relatório na descrição do PR conforme SC-001/SC-004 e clarificação Q1
- [X] T020 [P] Executar a verificação de paridade de DDL `docs/dados.md` × `scripts/schema.sql` e registrar qualquer divergência como somente relatório na descrição do PR (sem alterações de artefatos)
- [X] T021 Revisar `README.md` e `docs/` quanto à conformidade PT-BR (FR-009): textos em PT-BR, datas em dd/mm/aaaa, valores em `R$ 1.234,56`, nenhum valor secreto documentado (SC-006)
- [X] T022 Executar os cenários V1–V7 do quickstart em `specs/001-project-documentation/quickstart.md` (serviço no ar, paridade, fronteiras, fluxo completo, README, sem Ollama, PT-BR) e registrar os resultados no PR
- [X] T023 Verificar a rastreabilidade de FR-001 a FR-012 e SC-001 a SC-006 em relação aos documentos entregues e atualizar as notas de `specs/001-project-documentation/checklists/requirements.md` com o status final

---

## Dependências e Ordem de Execução

### Dependências entre Fases

- **Preparação (Fase 1)**: sem dependências — inicia imediatamente
- **Fundação (Fase 2)**: depende da Preparação — BLOQUEIA todas as user stories
- **US1 (Fase 3)**: depende de T003, T006 (Fundação)
- **US2 (Fase 4)**: depende de T003, T004 (Fundação)
- **US3 (Fase 5)**: depende de T003, T005 (Fundação)
- **Polimento (Fase 6)**: depende de US1+US2+US3 (T019–T021 podem iniciar assim que as docs correspondentes existirem; T022/T023 ao final)

### Dependências entre User Stories

- **US1 (P1)**: após a Fundação; sem dependências de outras stories
- **US2 (P2)**: após a Fundação; usa inventário de endpoints (T003), não requer US1/US3 concluídas (link para `docs/endpoints.md` referência caminho que será criado)
- **US3 (P3)**: após a Fundação; independente de US1/US2 (T017 é o único ponto de cruzamento, no fim)

### Dentro de Cada User Story

- Levantamento (Fundação) antes da escrita
- Escrita antes da validação da story
- Checkpoint da story antes de avançar de prioridade

### Oportunidades de Paralelismo

- T004, T005, T006 em paralelo (arquivos distintos)
- T015 e T016 em paralelo (arquivos distintos)
- T019 e T020 em paralelo (artefatos de comparação distintos)
- US1, US2 e US3 podem ser executadas em paralelo após a Fundação (pessoas distintas), pois escrevem arquivos distintos

---

## Exemplo paralelo: User Story 3

```bash
# Lançar juntos (arquivos diferentes, sem dependências compartilhadas):
Task: "T015 Documentar os 5 endpoints ... em docs/endpoints.md"
Task: "T016 Documentar as tabelas do fluxo ... em docs/dados.md"

# Em seguida, sequencialmente:
Task: "T017 Adicionar links cruzados entre README.md e docs/*"
Task: "T018 Validar paridade SC-001/SC-004 ... notas do quickstart V2"
```

---

## Estratégia de Implementação

### MVP primeiro (apenas User Story 1)

1. Completar Fase 1: Preparação
2. Completar Fase 2: Fundação (CRÍTICO — bloqueia tudo)
3. Completar Fase 3: US1 (`docs/arquitetura.md` completo com diagrama)
4. **PARAR E VALIDAR**: cenário V3 do quickstart (SC-003 ≤10 min)
5. Entregar/documentar como MVP das fronteiras

### Entrega Incremental

1. Preparação + Fundação → base factual pronta
2. US1 → validada (V3) → entregável de fronteiras
3. US2 → validada (V5) → porta de entrada pronta
4. US3 → validada (V2/V4) → referência executável pronta
5. Polimento → V1–V7 + paridade + PT-BR → PR com relatório de divergências (somente relatório)

### Estratégia de equipe paralela

1. Equipe completa Preparação + Fundação junto
2. Após a Fundação:
   - Dev A: US1 (`docs/arquitetura.md`)
   - Dev B: US2 (`README.md`)
   - Dev C: US3 (`docs/endpoints.md`, `docs/dados.md`)
3. Polimento coordenado (T017 integra cross-links ao final)

---

## Observações

- [P] = arquivos distintos, sem dependências
- [Story] liga a tarefa à user story para rastreabilidade
- Nenhuma tarefa altera código, `scripts/schema.sql` ou
  `scripts/postman_collection.json` (clarificação Q1: divergências são
  reportadas, não corrigidas)
- Toda documentação em PT-BR, datas dd/mm/aaaa, valores em R$ (constituição VI)
- Commit após cada task ou grupo lógico
- Parar em qualquer checkpoint para validar a story isoladamente
