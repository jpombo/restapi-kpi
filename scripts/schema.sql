-- ============================================================================
-- Schema do banco de dados restmetas (MySQL 8.x)
-- Gerado a partir das structs e queries do projeto restapi-kpi
-- Uso: mysql -u restkpi -p < scripts/schema.sql
-- ============================================================================

CREATE DATABASE IF NOT EXISTS restmetas
    CHARACTER SET utf8mb4
    COLLATE utf8mb4_0900_ai_ci;

USE restmetas;

-- ----------------------------------------------------------------------------
-- indicador: catálogo de indicadores (não populado pela API)
-- ----------------------------------------------------------------------------
CREATE TABLE indicador (
    id             INT UNSIGNED NOT NULL AUTO_INCREMENT,
    nome           VARCHAR(255) NOT NULL,
    descricao      TEXT         NULL,
    unidade_medida VARCHAR(50)  NULL,
    PRIMARY KEY (id)
) ENGINE=InnoDB;

-- ----------------------------------------------------------------------------
-- kpi: indicadores de desempenho
-- ----------------------------------------------------------------------------
CREATE TABLE kpi (
    id                INT UNSIGNED   NOT NULL AUTO_INCREMENT,
    indicador_id      INT UNSIGNED   NOT NULL,
    nome              VARCHAR(255)   NOT NULL,
    descricao         TEXT           NULL,
    tipo_meta         VARCHAR(50)    NOT NULL,
    periodicidade     VARCHAR(30)    NOT NULL,
    formula_calculo   TEXT           NULL,
    unidade_medida_kpi VARCHAR(50)   NULL,
    ativo             TINYINT(1)     NOT NULL DEFAULT 1,
    data_criacao      DATETIME       NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- Feature 003: estado de processamento assíncrono (data-model.md §1.1)
    status            VARCHAR(15)    NOT NULL DEFAULT 'CRIADO',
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
    -- Sustenta a varredura de elegíveis do agente (research R10/R3)
    INDEX idx_kpi_status_tentativa (status, tentativas_falha, data_ultima_tentativa)
) ENGINE=InnoDB;

-- ----------------------------------------------------------------------------
-- meta: metas por KPI (por ano/periodo)
-- ----------------------------------------------------------------------------
CREATE TABLE meta (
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
    INDEX idx_meta_kpi (kpi_id)
) ENGINE=InnoDB;

-- ----------------------------------------------------------------------------
-- tipo_requisito: tipos fixos usados pelo codigo (1=TECNICO, 2=NAO_FUNCIONAL)
-- ----------------------------------------------------------------------------
CREATE TABLE tipo_requisito (
    id          INT UNSIGNED NOT NULL,
    nome        VARCHAR(50)  NOT NULL,
    descricao   VARCHAR(255) NULL,
    PRIMARY KEY (id)
) ENGINE=InnoDB;

-- ----------------------------------------------------------------------------
-- categoria_nao_funcional: lookup por nome (usado pelo gerador Ollama)
-- ----------------------------------------------------------------------------
CREATE TABLE categoria_nao_funcional (
    id    INT UNSIGNED NOT NULL AUTO_INCREMENT,
    nome  VARCHAR(100) NOT NULL,
    PRIMARY KEY (id),
    UNIQUE KEY uq_categoria_nome (nome)
) ENGINE=InnoDB;

-- ----------------------------------------------------------------------------
-- requisito_kpi: requisitos tecnicos e nao funcionais gerados por KPI
-- ----------------------------------------------------------------------------
CREATE TABLE requisito_kpi (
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
    INDEX idx_requisito_kpi (kpi_id)
) ENGINE=InnoDB;

-- ============================================================================
-- Seeds (valores ASCII, sem acentos ou caracteres especiais)
-- ============================================================================

-- IDs 1 e 2 sao fixos no codigo (service/kpi_service.go:269 e :291)
INSERT INTO tipo_requisito (id, nome, descricao) VALUES
    (1, 'TECNICO',       'Requisito tecnico'),
    (2, 'NAO_FUNCIONAL', 'Requisito nao funcional');

-- Categorias usadas pelo lookup de nome (service/kpi_service.go:281)
-- Ajuste os nomes conforme o que o modelo Ollama retorna no campo "categoria"
INSERT INTO categoria_nao_funcional (nome) VALUES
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
