# Checklist de Requisitos de Documentação: Documentação do Projeto restapi-kpi

**Propósito**: Validar a qualidade dos requisitos de documentação escritos em
spec.md, plan.md e tasks.md — completude, clareza, consistência, critérios de
aceitação mensuráveis e cobertura de cenários (testes unitários da escrita de
requisitos, NÃO verificação de implementação)
**Criado**: 08/11/2026
**Feature**: [spec.md](../spec.md)

**Nota**: Este checklist personalizado é gerado pelo comando `/speckit.checklist` com base no contexto e nos requisitos da feature.
**Responsabilidade pela revisão**: Este checklist é um artefato de revisão de qualidade de requisitos de propriedade do revisor. Marque um item `[x]` somente quando o revisor determinar que o critério de qualidade de requisito está satisfeito.
**Semântica dos marcadores**: `[x]` significa que o critério foi revisado e está satisfeito quanto à qualidade de requisitos. Não significa que o trabalho de implementação esteja completo.

**Escopo (Q1: A)**: Completude + Consistência/Sincronização + PT-BR · **Profundidade (Q2: B)**:
Padrão (30 itens) · **Público (Q3: A)**: revisor em PR

## Completude dos Requisitos

- [x] CHK001 As quatro fronteiras do sistema (entrada, processamento, persistência, retorno) estão cada uma especificada com sua responsabilidade e o que cruza para dentro/para fora? [Completude, Spec §FR-002]
- [x] CHK002 Os requisitos de conteúdo do README estão totalmente enumerados (propósito, pré-requisitos, configuração, subida do banco, execução, lista de endpoints, aviso de PoC)? [Completude, Spec §FR-007/FR-008]
- [x] CHK003 Requisitos de documentação estão definidos para os dois fluxos de geração — assíncrono na criação e síncrono na geração para KPI existente? [Completude, Spec §FR-004]
- [x] CHK004 Requisitos de documentação de códigos de status estão definidos para sucesso E falha em cada endpoint (200/400/404/500/304)? [Completude, Spec §FR-006]
- [x] CHK005 A estrutura do entregável de documentação está especificada (README.md na raiz + docs/arquitetura.md, docs/endpoints.md, docs/dados.md)? [Completude, Spec §Premissas]
- [x] CHK006 O formato e o local de registro das divergências estão especificados (somente relatório: onde e como anotar)? [Lacuna, Spec §FR-010]

## Clareza dos Requisitos

- [x] CHK007 "evidenciar as fronteiras" está transformado em resultados mensuráveis para o leitor em vez de ficar como meta abstrata? [Clareza, Spec §SC-003]
- [x] CHK008 Os requisitos PT-BR estão quantificados (datas dd/mm/aaaa, valores `R$ 1.234,56`, exclusão de identificadores de código)? [Clareza, Spec §FR-009]
- [x] CHK009 O requisito de formato de diagrama é específico (diagrama de fluxo em texto versionável, Mermaid) em vez de "incluir um diagrama"? [Clareza, Spec §FR-012]
- [x] CHK010 Os time-boxes estão declarados como números testáveis (≤15 min de preparação via README, ≤10 min de leitura das fronteiras) com condições claras de início/término? [Clareza, Spec §SC-002/SC-003]

## Consistência dos Requisitos

- [x] CHK011 Os requisitos de documentação de endpoints são consistentes entre a lista do README, docs/endpoints.md e o contrato (mesmos caminhos, métodos e status)? [Consistência, Spec §FR-003/SC-001]
- [x] CHK012 A regra de somente relatar divergências está declarada de forma idêntica em FR-010, Casos de Borda e Premissas (sem regra concorrente)? [Consistência, Spec §Clarificações Q1]
- [x] CHK013 As descrições dos fluxos assíncrono e síncrono devem ser consistentes entre docs/arquitetura.md e docs/endpoints.md? [Consistência, Spec §FR-004]
- [x] CHK014 A semântica de status documentada (304 em falha de persistência) é consistente com a declaração de escopo "nenhuma alteração de API"? [Consistência, Spec §Premissas]

## Qualidade dos Critérios de Aceitação

- [x] CHK015 SC-001 (paridade 100% de endpoints) pode ser verificada objetivamente, dado um procedimento de comparação e lista de fontes definidos? [Mensurabilidade, Spec §SC-001]
- [x] CHK016 A fonte autoritativa está especificada para quando documentação e coleção de validação discordam (quem prevalece)? [Ambiguidade, Spec §SC-004]
- [x] CHK017 SC-005 ("1 de 1 revisores identifica a PoC") pode ser verificada objetivamente, ou o critério é subjetivo como está escrito? [Mensurabilidade, Spec §SC-005]

## Cobertura de Cenários

- [x] CHK018 Os requisitos do cenário principal estão completos para as três user stories (fronteiras, preparação via README, referência executável)? [Cobertura, Spec §User Stories 1–3]
- [x] CHK019 Requisitos de fluxo alternativo estão especificados — resposta 200 imediata com geração continuando em segundo plano? [Cobertura, Spec §FR-004]
- [x] CHK020 Requisitos de cenário de exceção estão especificados para documentação de Ollama indisponível (criação segue, geração retorna 304)? [Cobertura, Spec §Casos de Borda]

## Cobertura de Casos de Borda

- [x] CHK021 O caso de borda "endpoint presente no código mas ausente da coleção de validação (ou vice-versa)" está tratado nos requisitos? [Caso de borda, Spec §SC-004]
- [x] CHK022 Requisitos estão definidos para documentar respostas de resultado vazio (listagem sem KPIs: forma da resposta)? [Lacuna, Spec §FR-006]
- [x] CHK023 O caso de borda "documentação e código divergem" está resolvido em um requisito com ação definida, não apenas uma nota de processo? [Caso de borda, Spec §Casos de Borda]

## Requisitos Não Funcionais

- [x] CHK024 Requisitos de configuração sem segredos estão especificados (variáveis documentadas sem valores de senha)? [Lacuna, Spec §Premissas]
- [x] CHK025 Requisitos de PT-BR/localização são exigidos para TODOS os entregáveis (README e cada arquivo de docs/), sem exceção declarada? [Consistência, Spec §FR-009]
- [x] CHK026 Restrições de hardware/Ollama (CPU saturada, timeout `OLLAMA_TIMEOUT`) devem ser refletidas nos pré-requisitos e cenários documentados? [Completude, Spec §Premissas / plan.md]

## Dependências e Premissas

- [x] CHK027 A premissa "coleção Postman e DDL existentes são a base de comparação" está sinalizada como dependência validada (e se divergirem)? [Premissa, Spec §Premissas]
- [x] CHK028 A interpretação de "router.go" (da descrição do usuário) como `routes/route.go` está explicitamente documentada como premissa resolvida? [Premissa, Spec §Premissas]
- [x] CHK029 Está declarado de forma inequívoca nos requisitos de documentação se Ollama é pré-requisito obrigatório ou dependência opcional? [Dependência, Lacuna, Spec §FR-004]

## Ambiguidades e Conflitos

- [x] CHK030 A precedência está explícita entre "manter em sincronia" (FR-010) e "somente reportar divergências" (Q1) — isto é, sincronia é meta de escrita, não permissão de correção? [Conflito, Spec §FR-010 / Clarificações Q1]

## Observações

- Marque itens `[x]` somente após a revisão confirmar que o critério de qualidade de requisito está satisfeito
- Deixe itens desmarcados quando ainda exigirem clarificação, correção ou avaliação do revisor
- O `/speckit.implement` lê o estado das caixas do checklist como portão e não deve modificar os marcadores
- O `checklists/requirements.md` tem um ciclo de vida próprio mantido por `/speckit.specify` e `/speckit.clarify`
- Itens marcados `[Gap]` apontam requisito ausente no spec — correspondem a decisões de implementação ou novas rodadas de clarify/specify
- Itens `[Ambiguity]`/`[Conflict]` devem ser resolvidos no spec antes do gate de PR
- Tratamento de cenários de recuperação (rollback) não se aplica: a feature não muta estado — o "recuperação" equivalente é o registro de divergências (CHK006, CHK023)
- Itens numerados sequencialmente (CHK001–CHK030) para referência em revisão
