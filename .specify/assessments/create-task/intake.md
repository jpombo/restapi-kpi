# Idea Intake: Endpoint de sugestão de tarefas via Ollama para KPIs

- **Slug**: create-task
- **Created**: 2026-11-25
- **Source**: pasted text
- **Type**: new-capability

## Idea (as captured)

> "Construir um novo endpoint, que ira solicitar ao ollama a sugestão de tarefas, para que o ollama possa processar esta requisição ele deverá receber a lista de metas, geradas para o kpi; Os parametros que o endpoint deve receber será apenas o kpi; será necessário criar uma nova tabela para persistir as tarefas; o endpoint de tarefas poderá ser executado em momentos direferentes do endpoint de criação do KPI; as tarefas (quando criadas), devem ser devolvidas no endpoint de get<kpi> (não é necessário retorna-las no endpoint de lista de KPI); ter um controle para evitar tarefas duplicadas; uma vez criada as tarefas o kpi não deve permitir novas chamadas ao endpoint de tarefas"

## Restated

Propon-se um novo endpoint, recebendo apenas o KPI como parâmetro, que envia a lista de metas desse KPI ao Ollama para obter uma sugestão de tarefas e as persiste em uma nova tabela. Essas tarefas passariam a ser devolvidas pelo endpoint de consulta de um KPI específico, com proteção contra duplicatas e contra novas gerações após a primeira criação.

## Origin & Context

- **Raised by**: usuário (sessão interativa do OpenCode)
- **Trigger**: [NEEDS CLARIFICATION: o que motivou a ideia — demanda de usuário final, feedback, backlog, decisão estratégica?]

## First-Glance Unknowns

- [NEEDS CLARIFICATION: qual é o formato/schema exato das "metas" geradas para o KPI que devem ser enviadas ao Ollama]
- [NEEDS CLARIFICATION: como o Ollama deve ser chamado (endpoint, modelo, prompt, formato de resposta esperado) e o que fazer quando o Ollama falha ou retorna resposta inválida]
- [NEEDS CLARIFICATION: definição de "tarefa duplicada" — duplicata dentro da mesma resposta do Ollama, entre execuções, ou duplicata por conteúdo vindo do KPI]
- [NEEDS CLARIFICATION: o que exatamente impede novas chamadas após a criação das tarefas — o estado é por KPI, e como esse estado é armazenado (campo na tabela de KPI, tabela de controle ou flag)]
- [NEEDS CLARIFICATION: comportamento esperado em caso de chamada repetida ao endpoint de tarefas — erro 409, idempotência, ou resposta com as tarefas existentes]
- [NEEDS CLARIFICATION: o endpoint de tarefas é síncrono (responde com as tarefas criadas) ou aceita processamento assíncrono, dado que pode ser chamado em momento diferente da criação do KPI]
- [NEEDS CLARIFICATION: o que acontece se o KPI não possuir nenhuma meta registrada]
- [NEEDS CLARIFICATION: o schema da nova tabela de tarefas e o que acontece com tarefas já criadas quando o KPI é atualizado ou excluído]
- [NEEDS CLARIFICATION: autenticação/autorização e códigos de erro do novo endpoint, e se a lista de tarefas no `get<kpi>` tem paginação ou limite]
