-- ============================================================================
-- Schema do banco de dados restmetas (MySQL 8.x)
-- Features 005-simplify-db-schema e 006-kpi-tasks-ollama — alinhado a
-- data-model.md, contracts/kpi-api.md e contracts/kpi-tasks-api.md
-- Uso: mysql -u restkpi -p < scripts/schema.sql
--
-- Idempotência (Constituição II / research R1): as tabelas transacionais
-- (tarefa, kpi, meta, requisito_kpi, trabalho_geracao) são recriadas do zero a cada
-- execução (DROP IF EXISTS na ordem das chaves + CREATE IF NOT EXISTS) e os
-- catálogos removidos pela feature 005 (tipo_requisito, categoria_nao_funcional)
-- são dropados se ainda existirem em bases antigas. O catálogo indicador é
-- preservado (seeds com INSERT IGNORE). Repetir o script sem erro é o
-- contrato (PoC sem histórico a preservar — Assumptions da spec).
-- ============================================================================

CREATE DATABASE IF NOT EXISTS restmetas
    CHARACTER SET utf8mb4
    COLLATE utf8mb4_0900_ai_ci;

USE restmetas;

-- ----------------------------------------------------------------------------
-- Recriação das tabelas transacionais (ordem inversa das FKs)
-- ----------------------------------------------------------------------------
-- Feature 006: `tarefa` é dropada PRIMEIRA (na ordem das FKs — ela referencia
-- `kpi`, que só pode cair depois).
DROP TABLE IF EXISTS tarefa;
DROP TABLE IF EXISTS requisito_kpi;
DROP TABLE IF EXISTS meta;
DROP TABLE IF EXISTS trabalho_geracao;
DROP TABLE IF EXISTS kpi;

-- Feature 005: catálogos de domínio removidos (FR-001/FR-002) — o DROP
-- garante a remoção em bases antigas; bases novas nunca os criam. Os
-- valores passam a viver nos domínios das colunas de requisito_kpi.
DROP TABLE IF EXISTS categoria_nao_funcional;
DROP TABLE IF EXISTS tipo_requisito;

-- ----------------------------------------------------------------------------
-- indicador: catálogo de indicadores (não populado pela API)
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS indicador (
    id             INT UNSIGNED NOT NULL AUTO_INCREMENT,
    nome           VARCHAR(255) NOT NULL,
    descricao      TEXT         NULL,
    unidade_medida VARCHAR(50)  NULL,
    PRIMARY KEY (id)
) ENGINE=InnoDB;

-- ----------------------------------------------------------------------------
-- kpi: indicadores de desempenho
-- Feature 004: +objetivo (TEXT NOT NULL, base da geração de metas — FR-001);
-- -tipo_meta/-periodicidade (snapshot no trabalho META — FR-007);
-- -formula_calculo/-unidade_medida_kpi (removidos do projeto — FR-008);
-- status alargado para VARCHAR(20) (maior valor: "Gerando Requisitos").
-- Feature 006: +valor transitório GERANDO_TAREFAS (15 chars — cabe).
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS kpi (
    id                INT UNSIGNED   NOT NULL AUTO_INCREMENT,
    indicador_id      INT UNSIGNED   NOT NULL,
    nome              VARCHAR(255)   NOT NULL,
    descricao         TEXT           NULL,
    objetivo          TEXT           NOT NULL,
    ativo             TINYINT(1)     NOT NULL DEFAULT 1,
    data_criacao      DATETIME       NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- Estados por etapa (data-model.md §2; R2): CRIADO | Gerando Metas |
    -- Falha Metas | Gerando Requisitos | Falha Requisitos | PROCESSADO
    status            VARCHAR(20)    NOT NULL DEFAULT 'CRIADO',
    tentativas_falha  INT UNSIGNED   NOT NULL DEFAULT 0,
    ultimo_erro       TEXT           NULL,
    data_ultima_tentativa DATETIME   NULL,
    PRIMARY KEY (id),
    CONSTRAINT fk_kpi_indicador
        FOREIGN KEY (indicador_id) REFERENCES indicador (id)
        ON UPDATE CASCADE
        ON DELETE RESTRICT,
    INDEX idx_kpi_ativo_criacao (ativo, data_criacao),
    INDEX idx_kpi_indicador (indicador_id),
    -- Sustenta a leitura por status das projeções (data-model §1.1)
    INDEX idx_kpi_status_tentativa (status, tentativas_falha, data_ultima_tentativa)
) ENGINE=InnoDB;

-- ----------------------------------------------------------------------------
-- meta: metas por KPI (por periodo_referencia) — geradas pela etapa META
-- Feature 005: coluna `ano` removida (FR-006) — periodo_referencia é a
-- única referência temporal; o realinhamento de ano (FR-008a) acontece na
-- aplicação sobre o prefixo AAAA-MM.
-- uq_meta_kpi_periodo: identidade lógica da meta (FR-007/FR-021 / R5/R6).
-- Observação: NULL em índice único não colide no MySQL; o dedup de
-- periodo_referencia NULL é garantido pela aplicação (service/dedup.go).
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS meta (
    id                   INT UNSIGNED    NOT NULL AUTO_INCREMENT,
    kpi_id               INT UNSIGNED    NOT NULL,
    periodo_referencia   VARCHAR(20)     NULL,
    valor_meta_numerica  DECIMAL(15,4)   NULL,
    valor_meta_percentual DECIMAL(7,4)   NULL,
    valor_meta_min       DECIMAL(15,4)   NULL,
    valor_meta_max       DECIMAL(15,4)   NULL,
    tipo_meta_realizado  VARCHAR(30)     NOT NULL,
    observacao           TEXT            NULL,
    PRIMARY KEY (id),
    CONSTRAINT fk_meta_kpi
        FOREIGN KEY (kpi_id) REFERENCES kpi (id)
        ON UPDATE CASCADE
        ON DELETE RESTRICT,
    INDEX idx_meta_kpi (kpi_id),
    UNIQUE KEY uq_meta_kpi_periodo (kpi_id, periodo_referencia)
) ENGINE=InnoDB;

-- ----------------------------------------------------------------------------
-- trabalho_geracao: fila de trabalhos que alimenta o agente (research R3)
-- Uma linha por execução de etapa (META|REQUISITO); snapshot dos inputs da
-- etapa META (objetivo/tipo_meta/periodicidade — FR-007/R5) e quantidades
-- da etapa REQUISITO; retry POR ETAPA reusando Cooldown (FR-017).
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS trabalho_geracao (
    id                   INT UNSIGNED NOT NULL AUTO_INCREMENT,
    kpi_id               INT UNSIGNED NOT NULL,
    tipo                 VARCHAR(10)  NOT NULL,          -- 'META' | 'REQUISITO'
    origem               VARCHAR(10)  NOT NULL,          -- 'AUTOMATICA' | 'MANUAL'
    reset                TINYINT(1)   NOT NULL DEFAULT 0,
    objetivo             TEXT         NULL,              -- snapshot p/ etapa META
    tipo_meta            VARCHAR(50)  NULL,              -- snapshot p/ etapa META
    periodicidade        VARCHAR(30)  NULL,              -- snapshot p/ etapa META
    tecnico              INT UNSIGNED NULL,              -- p/ etapa REQUISITO
    naotecnico           INT UNSIGNED NULL,              -- p/ etapa REQUISITO
    -- PENDENTE|EM_PROCESSAMENTO (16 chars)|CONCLUIDO|FALHA — VARCHAR(20) p/ folga
    status               VARCHAR(20)  NOT NULL DEFAULT 'PENDENTE',
    tentativas_falha     INT UNSIGNED NOT NULL DEFAULT 0,
    ultimo_erro          TEXT         NULL,
    data_ultima_tentativa DATETIME    NULL,
    data_criacao         DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    CONSTRAINT fk_trabalho_kpi FOREIGN KEY (kpi_id) REFERENCES kpi (id)
        ON UPDATE CASCADE
        ON DELETE CASCADE,
    -- Varredura de elegíveis do agente (espelhe idx_kpi_status_tentativa)
    INDEX idx_trabalho_elegivel (status, tentativas_falha, data_ultima_tentativa)
) ENGINE=InnoDB;

-- ----------------------------------------------------------------------------
-- requisito_kpi: requisitos tecnicos e nao funcionais gerados por KPI
-- Feature 005: tipo_requisito e categoria são domínios textuais sem FK
-- (FR-003/FR-011); as tabelas de catálogo deixaram de existir (FR-001/FR-002).
-- uq_requisito_kpi_codigo: identidade lógica do requisito (FR-021 / R6)
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS requisito_kpi (
    id                        INT UNSIGNED  NOT NULL AUTO_INCREMENT,
    kpi_id                    INT UNSIGNED  NOT NULL,
    tipo_requisito            VARCHAR(15)   NOT NULL,  -- 'TECNICO' | 'NAO_FUNCIONAL'
    codigo                    VARCHAR(30)   NOT NULL,
    titulo                    VARCHAR(255)  NOT NULL,
    descricao                 TEXT          NOT NULL,
    categoria                 VARCHAR(50)   NULL,      -- grafia do catálogo antigo; NULL em técnicos
    prioridade                VARCHAR(20)   NOT NULL,
    complexidade_estimada     VARCHAR(30)   NOT NULL,
    data_criacao              DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    CONSTRAINT fk_requisito_kpi
        FOREIGN KEY (kpi_id) REFERENCES kpi (id)
        ON UPDATE CASCADE
        ON DELETE RESTRICT,
    INDEX idx_requisito_kpi (kpi_id),
    UNIQUE KEY uq_requisito_kpi_codigo (kpi_id, codigo)
) ENGINE=InnoDB;

-- ----------------------------------------------------------------------------
-- tarefa: sugestões de tarefas geradas pelo Ollama a partir das metas
-- Feature 006-suggest-tasks (data-model.md §Tabela `tarefa`; research R8).
-- Lista plana por KPI (sem vínculo com `meta`); snapshot imutável — a coluna
-- `data_criacao` nunca é atualizada e não há ciclo de vida.
-- uq_tarefa_kpi_descricao: identidade lógica da tarefa = `descricao` dentro
-- do KPI (FR-008). VARCHAR(500) em utf8mb4: 500*4 + 4 = 2004 bytes < 3072
-- (limite da chave única InnoDB) — permite igualdade exata sem prefixo.
-- fk_tarefa_kpi ON DELETE RESTRICT: exclusão do KPI bloqueada enquanto
-- houver tarefas (FR-012) — sem endpoint de DELETE hoje.
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS tarefa (
    id            INT UNSIGNED  NOT NULL AUTO_INCREMENT,
    kpi_id        INT UNSIGNED  NOT NULL,
    titulo        VARCHAR(255)  NOT NULL,
    descricao     VARCHAR(500)  NOT NULL,
    data_criacao  DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    CONSTRAINT fk_tarefa_kpi
        FOREIGN KEY (kpi_id) REFERENCES kpi (id)
        ON UPDATE CASCADE
        ON DELETE RESTRICT,
    INDEX idx_tarefa_kpi (kpi_id),
    UNIQUE KEY uq_tarefa_kpi_descricao (kpi_id, descricao)
) ENGINE=InnoDB;

-- ============================================================================
-- Seeds (valores ASCII, sem acentos ou caracteres especiais; idempotentes)
-- ============================================================================

-- Exemplos de indicadores (a API nao insere nesta tabela)
-- INSERT INTO indicador (nome, descricao, unidade_medida) VALUES
--     ('Exemplo indicador', 'Descricao do exemplo', 'unidade');
