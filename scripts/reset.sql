-- ---------------------------------------------------------------------------
-- scripts/reset.sql — Reset idempotente dos dados históricos (FR-014, Q5)
--
-- Execução:  mysql -u restkpi -p < scripts/reset.sql
-- Apaga APENAS dados (nunca schema); repetível: rodar duas vezes sem erro.
-- Ordem respeita as chaves estrangeiras
--   (tarefa → trabalho_geracao → requisito_kpi → meta → kpi).
-- A aplicação NUNCA executa este script no startup (research.md R9).
-- ---------------------------------------------------------------------------

-- Banco alvo (mesmo padrão do schema.sql; torna o script autocontido)
USE restmetas;

-- 1. Tarefas sugeridas (FK para kpi — feature 006; RESTRICT exige vir
--    antes da exclusão dos KPIs)
DELETE FROM tarefa;

-- 2. Trabalhos de geração (FK para kpi — ON DELETE CASCADE)
DELETE FROM trabalho_geracao;

-- 3. Requisitos gerados (FK para kpi; sem FK para meta)
DELETE FROM requisito_kpi;

-- 4. Metas do KPI (FK para kpi)
DELETE FROM meta;

-- 5. KPIs (catálogo indicador preservado; tipo_requisito/categoria_nao_funcional
--    não existem mais — feature 005, os valores vivem em requisito_kpi)
DELETE FROM kpi;
