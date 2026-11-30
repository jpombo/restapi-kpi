# Problem Definition: Metas de KPI não se convertem em tarefas acionáveis

- **Slug**: create-task
- **Created**: 2026-11-25
- **Inputs used**: intake.md | research.md

## Problem Statement

O sistema gera e persiste metas e requisitos para cada KPI, mas não existe qualquer noção de "tarefa": quem precisa agir sobre essas metas (consumidor humano ou outro sistema) não recebe do sistema uma lista de ações derivadas delas, e essa tradução — se acontece — é feita manualmente e fora da ferramenta [ASSUMPTION; NEEDS CLARIFICATION: quem consome as tarefas]. Isso importa agora porque o pipeline de geração de metas via Ollama já opera (com 6–10 min por KPI) e produz um volume de metas que passa a exigir acompanhamento da execução, sem que o retorno do investimento em geração vá além do "conhecer as metas".

## Affected Users & Stakeholders

- **Users**: consumidor das metas de um KPI (humano ou sistema) que precisa converter metas em ações executáveis — hoje não recebe tarefas do sistema e precisa derivá-las manualmente [ASSUMPTION] — [NEEDS CLARIFICATION: quem é exatamente esse consumidor e qual problema ele resolve hoje; nenhum registro de demanda foi encontrado no repositório — research.md §Users & Demand].
- **Stakeholders**: quem levantou a ideia (sessão interativa do OpenCode) — tem interesse em avançar integrações com Ollama (sinal indireto: BL-0018..BL-0020) e decide sobre o escopo; [NEEDS CLARIFICATION: gatilho/origem da ideia].
- **Stakeholders**: mantenedor do projeto (autor da Constituição) — poder de decisão sobre mudanças de contrato de API (Princípios I e IV), limites de latência/paralelismo (Princípio V) e cobertura de testes (Princípio III).
- **Stakeholders**: consumidores atuais do `GET /kpis/{id}` — qualquer extensão do payload de detalhe do KPI os afeta (contrato hoje com 5 endpoints / 16 requisições no Postman).

## Goals

- Metas de um KPI puderem ser convertidas em tarefas rastreáveis dentro do sistema, sem derivar as tarefas manualmente fora da ferramenta.
- O consumidor obter as tarefas associadas a um KPI quando consulta esse KPI em detalhe.
- Evitar trabalho repetido: não gerar tarefas duplicadas para o mesmo KPI.
- Não regredir o comportamento existente: pipeline atual de metas/requisitos e endpoints existentes continuam funcionando.

## Non-Goals

- Retornar tarefas na listagem de KPIs (a ideia exclui explicitamente o endpoint de lista).
- Alterar o pipeline existente de geração de metas e requisitos (a ideia não o propõe).
- Resolver a performance do Ollama (frente já aberta no backlog como BL-0020, P2) — é um problema paralelo, não este.
- Integrar com ferramentas externas de gestão de tarefas (não mencionado na ideia; se necessário, levantar antes da especificação).

## Success Metrics

- Um KPI com metas processadas possui tarefas obtíveis via consulta de detalhe do KPI (baseline: 0 — o conceito "tarefa" não existe em `models/`, `database/`, `service/`, `handlers/` ou `routes/`).
- Nenhuma tarefa duplicada para o mesmo KPI após tentativas repetidas de geração (baseline: N/A — sem geração de tarefas hoje; definição de duplicata pendente: [NEEDS CLARIFICATION: identidade lógica da tarefa]).
- Consumidor de KPIs processados não precisa mais derivar tarefas manualmente fora do sistema (baseline: 100% manual [ASSUMPTION; a confirmar com o consumidor real]).
- Toda chamada relacionada a tarefas responde dentro de timeout com sucesso ou erro controlado — nenhuma requisição pendurada (baseline: novo comportamento; exigência da Constituição V, hoje praticada nos endpoints de geração).
- Cobertura de testes ≥ 80% para o novo comportamento (baseline: exigência constitucional III, métrica de entrega).

## Cost of Inaction

Se nada for construído, as metas geradas continuam sem virar ações dentro do sistema: o consumidor segue derivando tarefas manualmente [ASSUMPTION] — sem rastreabilidade entre tarefa e meta e sujeito a repetição — ou simplesmente não obtém as tarefas, e o retorno do pipeline de metas (6–10 min de geração por KPI) para no nível do "conhecer as metas" e não alcança a execução. Por outro lado, research.md registra que a demanda não está demonstrada em nenhum registro (backlog, spec, issue): se o consumidor final não existir, o custo de inaction é ~zero — o que torna a validação do consumidor parte central do custo de prosseguir sem ela.

## Open Questions

- [NEEDS CLARIFICATION: quem é o consumidor final das tarefas (humano ou sistema) e qual problema ele resolve hoje — origem/gatilho da ideia]
- [NEEDS CLARIFICATION: formato/schema das metas do KPI enviadas ao gerador e o que caracteriza uma "tarefa" — relação tarefa↔meta]
- [NEEDS CLARIFICATION: definição de "tarefa duplicada" e identidade lógica da tarefa — escopo: dentro da mesma geração, entre gerações, ou por conteúdo]
- [NEEDS CLARIFICATION: semântica da trava única por KPI — comportamento em rechamada (erro 409, idempotência ou retorno das tarefas existentes) e se existe caminho de regeneração]
- [NEEDS CLARIFICATION: comportamento esperado quando o KPI não possui metas ou elas ainda estão sendo geradas]
- [NEEDS CLARIFICATION: destino das tarefas quando as metas são regeneradas (`resetMetas=true`), o KPI muda de status ou é excluído]
- [NEEDS CLARIFICATION: como as tarefas são entregues (campo novo no `GET /kpis/{id}`), se há limite/paginação e confirmação de extensão/quebra do contrato atual]
- [NEEDS CLARIFICATION: latência aceitável para o consumidor — o pipeline medido leva 6–10 min; o que o consumidor experimenta quando o gerador falha ou demora]
- [NEEDS CLARIFICATION: se as tarefas precisam de ciclo de vida próprio (status, responsável, conclusão) ou são um snapshot imutável]
- [NEEDS CLARIFICATION: autenticação/autorização e códigos de erro dos novos comportamentos]
