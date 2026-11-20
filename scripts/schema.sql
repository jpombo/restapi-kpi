-- ============================================================================
-- Schema do banco de dados restmetas (MySQL 8.x)
-- Feature 004-kpi-metas-ollama — alinhado a data-model.md e contracts/kpi-api.md
-- Uso: mysql -u restkpi -p < scripts/schema.sql
--
-- Idempotência (Constituição II / research R12): as tabelas transacionais
-- (kpi, meta, requisito_kpi, trabalho_geracao) são recriadas do zero a cada
-- execução (DROP IF EXISTS na ordem das chaves + CREATE IF NOT EXISTS); os
-- catálogos (indicador, tipo_requisito, categoria_nao_funcional) são
-- preservados e as seeds usam INSERT IGNORE. Repetir o script sem erro é
-- o contrato (PoC sem histórico a preservar — Assumptions da spec).
-- ============================================================================

CREATE DATABASE IF NOT EXISTS restmetas
    CHARACTER SET utf8mb4
    COLLATE utf8mb4_0900_ai_ci;

USE restmetas;

-- ----------------------------------------------------------------------------
-- Recriação das tabelas transacionais (ordem inversa das FKs)
-- ----------------------------------------------------------------------------
DROP TABLE IF EXISTS requisito_kpi;
DROP TABLE IF EXISTS meta;
DROP TABLE IF EXISTS trabalho_geracao;
DROP TABLE IF EXISTS kpi;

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
-- meta: metas por KPI (por ano/periodo) — geradas pela etapa META
-- uq_meta_kpi_periodo: identidade lógica da meta (FR-021 / research R6).
-- Observação: NULL em índice único não colide no MySQL; o dedup de
-- periodo_referencia NULL é garantido pela aplicação (service/dedup.go).
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS meta (
    id                   INT UNSIGNED    NOT NULL AUTO_INCREMENT,
    kpi_id               INT UNSIGNED    NOT NULL,
    ano                  SMALLINT UNSIGNED NOT NULL,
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
    UNIQUE KEY uq_meta_kpi_periodo (kpi_id, ano, periodo_referencia)
) ENGINE=InnoDB;

-- ----------------------------------------------------------------------------
-- tipo_requisito: tipos fixos usados pelo codigo (1=TECNICO, 2=NAO_FUNCIONAL)
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS tipo_requisito (
    id          INT UNSIGNED NOT NULL,
    nome        VARCHAR(50)  NOT NULL,
    descricao   VARCHAR(255) NULL,
    PRIMARY KEY (id)
) ENGINE=InnoDB;

-- ----------------------------------------------------------------------------
-- categoria_nao_funcional: lookup por nome (usado pelo gerador Ollama)
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS categoria_nao_funcional (
    id    INT UNSIGNED NOT NULL AUTO_INCREMENT,
    nome  VARCHAR(100) NOT NULL,
    PRIMARY KEY (id),
    UNIQUE KEY uq_categoria_nome (nome)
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
-- uq_requisito_kpi_codigo: identidade lógica do requisito (FR-021 / R6)
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS requisito_kpi (
    id                        INT UNSIGNED  NOT NULL AUTO_INCREMENT,
    kpi_id                    INT UNSIGNED  NOT NULL,
    tipo_requisito_id         INT UNSIGNED  NOT NULL,
    codigo                    VARCHAR(30)   NOT NULL,
    titulo                    VARCHAR(255)  NOT NULL,
    descricao                 TEXT          NOT NULL,
    categoria_nao_funcional_id INT UNSIGNED NULL,
    prioridade                VARCHAR(20)   NOT NULL,
    complexidade_estimada     VARCHAR(30)   NOT NULL,
    status                    VARCHAR(30)   NOT NULL DEFAULT 'APROVADO',
    criado_por                VARCHAR(50)   NOT NULL DEFAULT 'OLLAMA_GENERATOR',
    data_criacao              DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    CONSTRAINT fk_requisito_kpi
        FOREIGN KEY (kpi_id) REFERENCES kpi (id)
        ON UPDATE CASCADE
        ON DELETE RESTRICT,
    CONSTRAINT fk_requisito_tipo
        FOREIGN KEY (tipo_requisito_id) REFERENCES tipo_requisito (id)
        ON UPDATE CASCADE
        ON DELETE RESTRICT,
    CONSTRAINT fk_requisito_categoria
        FOREIGN KEY (categoria_nao_funcional_id) REFERENCES categoria_nao_funcional (id)
        ON UPDATE CASCADE
        ON DELETE RESTRICT,
    INDEX idx_requisito_kpi (kpi_id),
    UNIQUE KEY uq_requisito_kpi_codigo (kpi_id, codigo)
) ENGINE=InnoDB;

-- ============================================================================
-- Seeds (valores ASCII, sem acentos ou caracteres especiais; idempotentes)
-- ============================================================================

-- IDs 1 e 2 sao fixos no codigo (service/kpi_service.go)
INSERT IGNORE INTO tipo_requisito (id, nome, descricao) VALUES
    (1, 'TECNICO',       'Requisito tecnico'),
    (2, 'NAO_FUNCIONAL', 'Requisito nao funcional');

-- Categorias usadas pelo lookup de nome (service/kpi_service.go)
-- Ajuste os nomes conforme o que o modelo Ollama retorna no campo "categoria"
INSERT IGNORE INTO categoria_nao_funcional (nome) VALUES
    ('Seguranca'),
    ('Desempenho'),
    ('Confiabilidade'),
    ('Usabilidade'),
    ('Portabilidade'),
    ('Manutenibilidade'),
    ('Compatibilidade');

-- Exemplos de indicadores (a API nao insere nesta tabela)
-- INSERT INTO indicador (nome, descricao, unidade_medida) VALUES
--     ('Exemplo indicador', 'Descricao do exemplo', 'unidade');
