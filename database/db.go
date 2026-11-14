package database

import (
	"database/sql"
	"fmt"
	"log"

	"kpi-requirement-generator/config"
	"kpi-requirement-generator/models"

	_ "github.com/go-sql-driver/mysql"
)

type DB struct {
	Conn *sql.DB
}

func NewDB(cfg *config.Config) (*DB, error) {
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		cfg.DBUser,
		cfg.DBPassword,
		cfg.DBHost,
		cfg.DBPort,
		cfg.DBName,
	)

	conn, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("erro ao conectar ao banco: %w", err)
	}

	if err = conn.Ping(); err != nil {
		return nil, fmt.Errorf("erro ao pingar banco: %w", err)
	}

	log.Println("Conectado ao banco de dados com sucesso")

	return &DB{Conn: conn}, nil
}

func (db *DB) Close() error {
	return db.Conn.Close()
}

// CreateKPI insere um novo KPI e retorna o ID gerado
func (db *DB) CreateKPI(kpi *models.KPI) (uint, error) {
	query := `
        INSERT INTO kpi 
        (indicador_id, nome, descricao, tipo_meta, periodicidade, 
         formula_calculo, unidade_medida_kpi, ativo, data_criacao,
         status, tentativas_falha)
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, NOW(), 'CRIADO', 0)
    `

	result, err := db.Conn.Exec(
		query,
		kpi.IndicadorID,
		kpi.Nome,
		kpi.Descricao,
		kpi.TipoMeta,
		kpi.Periodicidade,
		kpi.FormulaCalculo,
		kpi.UnidadeMedidaKPI,
		true,
	)

	if err != nil {
		return 0, err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}

	return uint(id), nil
}

// CreateMeta insere uma nova meta
func (db *DB) CreateMeta(meta *models.Meta) error {
	query := `
        INSERT INTO meta 
        (kpi_id, ano, periodo_referencia, valor_meta_numerica, valor_meta_percentual,
         valor_meta_min, valor_meta_max, tipo_meta_realizado, observacao)
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
    `

	_, err := db.Conn.Exec(
		query,
		meta.KPIID,
		meta.Ano,
		meta.PeriodoReferencia,
		meta.ValorMetaNumerica,
		meta.ValorMetaPercentual,
		meta.ValorMetaMin,
		meta.ValorMetaMax,
		meta.TipoMetaRealizado,
		meta.Observacao,
	)

	return err
}

// GetKPIByID busca um KPI completo com suas metas
func (db *DB) GetKPIByID(kpiID uint) (*models.KPI, []models.Meta, error) {
	// Buscar KPI
	kpiQuery := `
        SELECT id, indicador_id, nome, descricao, tipo_meta, periodicidade,
               formula_calculo, unidade_medida_kpi, ativo, data_criacao,
               status, tentativas_falha, ultimo_erro, data_ultima_tentativa
        FROM kpi
        WHERE id = ? AND ativo = TRUE
    `

	var kpi models.KPI
	err := db.Conn.QueryRow(kpiQuery, kpiID).Scan(
		&kpi.ID, &kpi.IndicadorID, &kpi.Nome, &kpi.Descricao, &kpi.TipoMeta,
		&kpi.Periodicidade, &kpi.FormulaCalculo, &kpi.UnidadeMedidaKPI,
		&kpi.Ativo, &kpi.DataCriacao,
		&kpi.Status, &kpi.TentativasFalha, &kpi.UltimoErro, &kpi.DataUltimaTentativa,
	)

	if err != nil {
		return nil, nil, err
	}

	// Buscar metas
	metasQuery := `
        SELECT id, kpi_id, ano, periodo_referencia, valor_meta_numerica,
               valor_meta_percentual, valor_meta_min, valor_meta_max,
               tipo_meta_realizado, observacao
        FROM meta
        WHERE kpi_id = ?
    `

	rows, err := db.Conn.Query(metasQuery, kpiID)
	if err != nil {
		return &kpi, nil, err
	}
	defer rows.Close()

	var metas []models.Meta
	for rows.Next() {
		var meta models.Meta
		err := rows.Scan(
			&meta.ID, &meta.KPIID, &meta.Ano, &meta.PeriodoReferencia,
			&meta.ValorMetaNumerica, &meta.ValorMetaPercentual,
			&meta.ValorMetaMin, &meta.ValorMetaMax,
			&meta.TipoMetaRealizado, &meta.Observacao,
		)
		if err != nil {
			return &kpi, metas, err
		}
		metas = append(metas, meta)
	}

	// RN-14: erro de driver no meio do resultset não pode virar leitura
	// parcial silenciosa.
	if err := rows.Err(); err != nil {
		return &kpi, metas, err
	}

	return &kpi, metas, nil
}

// GetIndicadorByID busca um indicador pelo ID
func (db *DB) GetIndicadorByID(indicadorID uint) (*models.Indicador, error) {
	query := `SELECT id, nome, descricao, unidade_medida FROM indicador WHERE id = ?`

	var indicador models.Indicador
	err := db.Conn.QueryRow(query, indicadorID).Scan(
		&indicador.ID, &indicador.Nome, &indicador.Descricao, &indicador.UnidadeMedida,
	)

	if err != nil {
		return nil, err
	}

	return &indicador, nil
}

// GetKPIWithIndicador busca um KPI pelo ID com seus dados do indicador
func (db *DB) GetKPIWithIndicador(kpiID uint) (*models.KPI, error) {
	query := `
        SELECT 
            k.id, k.indicador_id, k.nome, k.descricao, k.tipo_meta, 
            k.periodicidade, k.formula_calculo, k.unidade_medida_kpi, 
            k.ativo, k.data_criacao,
            k.status, k.tentativas_falha, k.ultimo_erro, k.data_ultima_tentativa,
            i.id AS indicador_id, i.nome AS indicador_nome, 
            i.descricao AS indicador_descricao, i.unidade_medida AS indicador_unidade
        FROM kpi k
        JOIN indicador i ON k.indicador_id = i.id
        WHERE k.id = ? AND k.ativo = TRUE
    `

	row := db.Conn.QueryRow(query, kpiID)

	var kpi models.KPI
	var indicador models.Indicador

	err := row.Scan(
		&kpi.ID, &kpi.IndicadorID, &kpi.Nome, &kpi.Descricao, &kpi.TipoMeta,
		&kpi.Periodicidade, &kpi.FormulaCalculo, &kpi.UnidadeMedidaKPI,
		&kpi.Ativo, &kpi.DataCriacao,
		&kpi.Status, &kpi.TentativasFalha, &kpi.UltimoErro, &kpi.DataUltimaTentativa,
		&indicador.ID, &indicador.Nome, &indicador.Descricao, &indicador.UnidadeMedida,
	)

	if err != nil {
		return nil, err
	}

	kpi.Indicador = &indicador
	return &kpi, nil
}

// GetCategoriaNaoFuncionalID busca o ID da categoria pelo nome
func (db *DB) GetCategoriaNaoFuncionalID(nome string) (*uint, error) {
	query := `SELECT id FROM categoria_nao_funcional WHERE nome = ?`
	var id uint
	err := db.Conn.QueryRow(query, nome).Scan(&id)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &id, nil
}

// RequisitoComCategoria é a linha de requisito_kpi com o nome da categoria
// não funcional resolvido (LEFT JOIN; NULL para requisitos técnicos) — T046.
type RequisitoComCategoria struct {
	TipoRequisitoID      uint
	Codigo               string
	Titulo               string
	Descricao            string
	Categoria            *string
	Prioridade           string
	ComplexidadeEstimada string
}

// ListarRequisitosPorKPI retorna o conjunto vigente de requisitos de um KPI
// em ordem de inserção (SC-009); vazio quando o KPI nunca foi processado.
func (db *DB) ListarRequisitosPorKPI(kpiID uint) ([]RequisitoComCategoria, error) {
	query := `
        SELECT r.tipo_requisito_id, r.codigo, r.titulo, r.descricao,
               c.nome, r.prioridade, r.complexidade_estimada
        FROM requisito_kpi r
        LEFT JOIN categoria_nao_funcional c ON c.id = r.categoria_nao_funcional_id
        WHERE r.kpi_id = ?
        ORDER BY r.id
    `

	rows, err := db.Conn.Query(query, kpiID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var linhas []RequisitoComCategoria
	for rows.Next() {
		var linha RequisitoComCategoria
		if err := rows.Scan(
			&linha.TipoRequisitoID, &linha.Codigo, &linha.Titulo, &linha.Descricao,
			&linha.Categoria, &linha.Prioridade, &linha.ComplexidadeEstimada,
		); err != nil {
			return nil, err
		}
		linhas = append(linhas, linha)
	}

	// RN-14: erro de driver no meio do resultset não pode virar leitura
	// parcial silenciosa.
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return linhas, nil
}

// SaveRequisito salva um requisito no banco
func (db *DB) SaveRequisito(req *models.RequisitoKPI) error {
	query := `
        INSERT INTO requisito_kpi 
        (kpi_id, tipo_requisito_id, codigo, titulo, descricao, 
         categoria_nao_funcional_id, prioridade, complexidade_estimada, 
         status, criado_por)
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    `

	_, err := db.Conn.Exec(
		query,
		req.KPIID,
		req.TipoRequisitoID,
		req.Codigo,
		req.Titulo,
		req.Descricao,
		req.CategoriaNaoFuncionalID,
		req.Prioridade,
		req.ComplexidadeEstimada,
		req.Status,
		req.CriadoPor,
	)

	return err
}

// SaveMeta salva uma meta no banco
func (db *DB) SaveMeta(meta *models.Meta) error {
	query := `
        INSERT INTO meta 
        (kpi_id, ano, periodo_referencia, valor_meta_numerica, valor_meta_percentual,
         valor_meta_min, valor_meta_max, tipo_meta_realizado, observacao)
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
    `

	_, err := db.Conn.Exec(
		query,
		meta.KPIID,
		meta.Ano,
		meta.PeriodoReferencia,
		meta.ValorMetaNumerica,
		meta.ValorMetaPercentual,
		meta.ValorMetaMin,
		meta.ValorMetaMax,
		meta.TipoMetaRealizado,
		meta.Observacao,
	)

	return err
}

// ---------------------------------------------------------------------------
// Helpers do ciclo de vida de processamento (feature 003)
// ---------------------------------------------------------------------------

// ListarPendentesParaProcessamento retorna os candidatos do agente (status
// CRIADO ou FALHA) ordenados por data_criacao ASC. Os filtros são
// parametrizados (Constituição II); a barreira de tempo (15 min / 24 h) é
// aplicada pela regra pura Elegivel no serviço (research R4).
func (db *DB) ListarPendentesParaProcessamento() ([]models.KPI, error) {
	query := `
        SELECT id, indicador_id, nome, descricao, tipo_meta, periodicidade,
               formula_calculo, unidade_medida_kpi, ativo, data_criacao,
               status, tentativas_falha, ultimo_erro, data_ultima_tentativa
        FROM kpi
        WHERE ativo = TRUE AND status IN (?, ?)
        ORDER BY data_criacao ASC
    `

	rows, err := db.Conn.Query(query, models.StatusCriado, models.StatusFalha)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var pendentes []models.KPI
	for rows.Next() {
		var kpi models.KPI
		if err := rows.Scan(
			&kpi.ID, &kpi.IndicadorID, &kpi.Nome, &kpi.Descricao, &kpi.TipoMeta,
			&kpi.Periodicidade, &kpi.FormulaCalculo, &kpi.UnidadeMedidaKPI,
			&kpi.Ativo, &kpi.DataCriacao,
			&kpi.Status, &kpi.TentativasFalha, &kpi.UltimoErro, &kpi.DataUltimaTentativa,
		); err != nil {
			return nil, err
		}
		pendentes = append(pendentes, kpi)
	}

	// RN-14: erro de driver no meio do resultset não pode virar leitura
	// parcial silenciosa.
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return pendentes, nil
}

// FinalizarGeracaoComSucesso conclui uma geração bem-sucedida em UMA
// transação (FR-016, SC-009): substitui o conjunto de requisitos (DELETE dos
// antigos + novos INSERTs via callback) e grava status=PROCESSADO zerando
// tentativas_falha/ultimo_erro e regravando data_ultima_tentativa.
func (db *DB) FinalizarGeracaoComSucesso(kpiID uint, inserirRequisitos func(tx *sql.Tx) error) error {
	tx, err := db.Conn.Begin()
	if err != nil {
		return fmt.Errorf("erro ao iniciar transação: %w", err)
	}

	if _, err := tx.Exec(`DELETE FROM requisito_kpi WHERE kpi_id = ?`, kpiID); err != nil {
		tx.Rollback()
		return fmt.Errorf("erro ao remover requisitos antigos: %w", err)
	}

	if err := inserirRequisitos(tx); err != nil {
		tx.Rollback()
		return fmt.Errorf("erro ao inserir novos requisitos: %w", err)
	}

	if _, err := tx.Exec(`
        UPDATE kpi SET status = ?, tentativas_falha = 0, ultimo_erro = NULL,
               data_ultima_tentativa = NOW()
        WHERE id = ?
    `, models.StatusProcessado, kpiID); err != nil {
		tx.Rollback()
		return fmt.Errorf("erro ao transicionar status para PROCESSADO: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("erro ao commitar transição: %w", err)
	}
	return nil
}

// RegistrarFalhaGeracao grava a falha de geração em UMA transação:
// status=FALHA, tentativas_falha incrementada atomicamente, ultimo_erro (PT-BR)
// e data_ultima_tentativa=NOW() — a janela de retry conta a partir do
// registro da falha mais recente (FR-006, FR-018, Assumptions).
func (db *DB) RegistrarFalhaGeracao(kpiID uint, motivoPTBR string) error {
	tx, err := db.Conn.Begin()
	if err != nil {
		return fmt.Errorf("erro ao iniciar transação: %w", err)
	}

	if _, err := tx.Exec(`
        UPDATE kpi SET status = ?, tentativas_falha = tentativas_falha + 1,
               ultimo_erro = ?, data_ultima_tentativa = NOW()
        WHERE id = ?
    `, models.StatusFalha, motivoPTBR, kpiID); err != nil {
		tx.Rollback()
		return fmt.Errorf("erro ao transicionar status para FALHA: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("erro ao commitar falha: %w", err)
	}
	return nil
}
