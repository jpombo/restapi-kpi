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
		// BL-0009: sql.Open já colocou o sql.DB em execução — fechar antes
		// de propagar evita handle/goroutine órfã por inicialização falhada.
		_ = conn.Close()
		return nil, fmt.Errorf("erro ao pingar banco: %w", err)
	}

	log.Println("Conectado ao banco de dados com sucesso")

	return &DB{Conn: conn}, nil
}

func (db *DB) Close() error {
	return db.Conn.Close()
}

// CreateKPI insere um novo KPI e retorna o ID gerado. Colunas alinhadas ao
// schema da feature 004: +objetivo; campos numéricos antigos da criação
// migraram para o snapshot em trabalho_geracao (FR-007/FR-008); status
// nasce 'CRIADO'.
func (db *DB) CreateKPI(kpi *models.KPI) (uint, error) {
	query := `
        INSERT INTO kpi 
        (indicador_id, nome, descricao, objetivo, ativo, data_criacao,
         status, tentativas_falha)
        VALUES (?, ?, ?, ?, ?, NOW(), 'CRIADO', 0)
    `

	result, err := db.Conn.Exec(
		query,
		kpi.IndicadorID,
		kpi.Nome,
		kpi.Descricao,
		kpi.Objetivo,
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

// GetKPIByID busca um KPI completo com suas metas
func (db *DB) GetKPIByID(kpiID uint) (*models.KPI, []models.Meta, error) {
	// Buscar KPI
	kpiQuery := `
        SELECT id, indicador_id, nome, descricao, objetivo, ativo, data_criacao,
               status, tentativas_falha, ultimo_erro, data_ultima_tentativa
        FROM kpi
        WHERE id = ? AND ativo = TRUE
    `

	var kpi models.KPI
	err := db.Conn.QueryRow(kpiQuery, kpiID).Scan(
		&kpi.ID, &kpi.IndicadorID, &kpi.Nome, &kpi.Descricao, &kpi.Objetivo,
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
            k.id, k.indicador_id, k.nome, k.descricao, k.objetivo,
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
		&kpi.ID, &kpi.IndicadorID, &kpi.Nome, &kpi.Descricao, &kpi.Objetivo,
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

// SaveRequisito salva um requisito no banco com anti-duplicidade (INSERT
// IGNORE + índice único uq_requisito_kpi_codigo — research R6/FR-021).
func (db *DB) SaveRequisito(req *models.RequisitoKPI) error {
	query := `
        INSERT IGNORE INTO requisito_kpi 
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

// SaveMeta salva uma meta no banco com anti-duplicidade (INSERT IGNORE +
// índice único uq_meta_kpi_periodo — research R6/FR-021): duplicata é
// ignorada sem erro (0 linhas afetadas); periodo_referencia NULL é dedupado
// pela aplicação (service/dedup.go), pois o MySQL não colide NULL em índice.
func (db *DB) SaveMeta(meta *models.Meta) error {
	query := `
        INSERT IGNORE INTO meta 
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
// Fila de trabalhos e transação por etapa (feature 004 — research R3/R6,
// data-model §1.2/§5)
// ---------------------------------------------------------------------------

// InserirTrabalhoTx grava uma linha em trabalho_geracao dentro da transação
// recebida (research R17: criação enfileira na MESMA transação do KPI;
// Gerar Estrutura compartilha a transação com o UPDATE de objetivo).
// Todos os valores são parametrizados (Constituição II).
func InserirTrabalhoTx(tx *sql.Tx, t *models.TrabalhoGeracao) (uint, error) {
	query := `
        INSERT INTO trabalho_geracao
        (kpi_id, tipo, origem, reset, objetivo, tipo_meta, periodicidade,
         tecnico, naotecnico, status, tentativas_falha, ultimo_erro,
         data_ultima_tentativa)
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    `

	result, err := tx.Exec(
		query,
		t.KPIID,
		t.Tipo,
		t.Origem,
		t.Reset,
		t.Objetivo,
		t.TipoMeta,
		t.Periodicidade,
		t.Tecnico,
		t.Naotecnico,
		t.Status,
		t.TentativasFalha,
		t.UltimoErro,
		t.DataUltimaTentativa,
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

// ListarTrabalhosPendentes varre a fila em ordem de fila (data_criacao ASC)
// retornando trabalhos PENDENTE ou FALHA — a barreira de cooldown e a
// sequência metas→requisitos são aplicadas pelas regras puras do serviço
// (T007; research R4). SQL com filtros parametrizados (Constituição II).
func (db *DB) ListarTrabalhosPendentes() ([]models.TrabalhoGeracao, error) {
	query := `
        SELECT id, kpi_id, tipo, origem, reset, objetivo, tipo_meta,
               periodicidade, tecnico, naotecnico, status, tentativas_falha,
               ultimo_erro, data_ultima_tentativa, data_criacao
        FROM trabalho_geracao
        WHERE status IN (?, ?)
        ORDER BY data_criacao ASC
    `

	rows, err := db.Conn.Query(query, models.TrabalhoPendente, models.TrabalhoFalha)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var trabalhos []models.TrabalhoGeracao
	for rows.Next() {
		var t models.TrabalhoGeracao
		if err := rows.Scan(
			&t.ID, &t.KPIID, &t.Tipo, &t.Origem, &t.Reset, &t.Objetivo,
			&t.TipoMeta, &t.Periodicidade, &t.Tecnico, &t.Naotecnico,
			&t.Status, &t.TentativasFalha, &t.UltimoErro,
			&t.DataUltimaTentativa, &t.DataCriacao,
		); err != nil {
			return nil, err
		}
		trabalhos = append(trabalhos, t)
	}

	// RN-14: erro de driver no meio do resultset não pode virar leitura
	// parcial silenciosa.
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return trabalhos, nil
}

// deleteEtapaSQL devolve o DELETE do conjunto da etapa para o tipo conhecido
// (valores internos apenas — sem SQL vindo de fora; Constituição II).
func deleteEtapaSQL(tipo string) (string, bool) {
	switch tipo {
	case models.TrabalhoTipoMeta:
		return `DELETE FROM meta WHERE kpi_id = ?`, true
	case models.TrabalhoTipoRequisito:
		return `DELETE FROM requisito_kpi WHERE kpi_id = ?`, true
	default:
		return "", false
	}
}

// FinalizarEtapaSucesso conclui uma etapa em UMA transação (data-model §5.7):
//   - reset=true → DELETE do conjunto da etapa do KPI (FR-015);
//   - INSERTs do novo conjunto via callback (anti-duplicidade na aplicação);
//   - UPDATE trabalho_geracao → CONCLUIDO;
//   - UPDATE kpi SET status=<projeção> limpando diagnóstico de falha.
//
// Rollback total em qualquer falha — nunca meio estado visível (Constituição V).
func (db *DB) FinalizarEtapaSucesso(trabalho *models.TrabalhoGeracao, statusKPI string, inserir func(tx *sql.Tx) error) error {
	tx, err := db.Conn.Begin()
	if err != nil {
		return fmt.Errorf("erro ao iniciar transação: %w", err)
	}

	if trabalho.Reset {
		deleteSQL, ok := deleteEtapaSQL(trabalho.Tipo)
		if !ok {
			tx.Rollback()
			return fmt.Errorf("tipo de trabalho desconhecido para reset: %q", trabalho.Tipo)
		}
		if _, err := tx.Exec(deleteSQL, trabalho.KPIID); err != nil {
			tx.Rollback()
			return fmt.Errorf("erro ao remover registros antigos da etapa: %w", err)
		}
	}

	if err := inserir(tx); err != nil {
		tx.Rollback()
		return fmt.Errorf("erro ao inserir registros da etapa: %w", err)
	}

	if _, err := tx.Exec(
		`UPDATE trabalho_geracao SET status = ? WHERE id = ?`,
		models.TrabalhoConcluido, trabalho.ID,
	); err != nil {
		tx.Rollback()
		return fmt.Errorf("erro ao concluir trabalho: %w", err)
	}

	if _, err := tx.Exec(
		`UPDATE kpi SET status = ?, tentativas_falha = 0, ultimo_erro = NULL,
		       data_ultima_tentativa = NOW()
	WHERE id = ?`,
		statusKPI, trabalho.KPIID,
	); err != nil {
		tx.Rollback()
		return fmt.Errorf("erro ao transicionar status do KPI: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("erro ao commitar etapa: %w", err)
	}
	return nil
}

// ListarMetasPorKPITx devolve as metas existentes do KPI dentro da
// transação recebida — base do dedup por (ano, periodo_referencia)
// (FR-021; data-model §5.5).
func ListarMetasPorKPITx(tx *sql.Tx, kpiID uint) ([]models.Meta, error) {
	rows, err := tx.Query(
		`SELECT id, kpi_id, ano, periodo_referencia FROM meta WHERE kpi_id = ?`,
		kpiID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var metas []models.Meta
	for rows.Next() {
		var m models.Meta
		if err := rows.Scan(&m.ID, &m.KPIID, &m.Ano, &m.PeriodoReferencia); err != nil {
			return nil, err
		}
		metas = append(metas, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return metas, nil
}

// ListarRequisitosPorKPITx devolve id/kpi_id/codigo dos requisitos
// existentes do KPI na transação — identidade do DedupRequisitos (FR-021).
func ListarRequisitosPorKPITx(tx *sql.Tx, kpiID uint) ([]models.RequisitoKPI, error) {
	rows, err := tx.Query(
		`SELECT id, kpi_id, codigo FROM requisito_kpi WHERE kpi_id = ?`,
		kpiID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var requisitos []models.RequisitoKPI
	for rows.Next() {
		var r models.RequisitoKPI
		if err := rows.Scan(&r.ID, &r.KPIID, &r.Codigo); err != nil {
			return nil, err
		}
		requisitos = append(requisitos, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return requisitos, nil
}

// InserirMetaTx grava uma meta dentro da transação recebida (parâmetros
// 100% parametrizados — Constituição II).
func InserirMetaTx(tx *sql.Tx, m *models.Meta) error {
	_, err := tx.Exec(`
        INSERT INTO meta
        (kpi_id, ano, periodo_referencia, valor_meta_numerica,
         valor_meta_percentual, valor_meta_min, valor_meta_max,
         tipo_meta_realizado, observacao)
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
    `,
		m.KPIID, m.Ano, m.PeriodoReferencia, m.ValorMetaNumerica,
		m.ValorMetaPercentual, m.ValorMetaMin, m.ValorMetaMax,
		m.TipoMetaRealizado, m.Observacao,
	)
	if err != nil {
		return fmt.Errorf("erro ao inserir meta: %w", err)
	}
	return nil
}

// ReenfileirarTrabalhosInterrompidos devolve trabalhos EM_PROCESSAMENTO →
// PENDENTE (retomada após restart/crash — FR-011/FR-012; research R14).
// Chamado pelo Run do agente antes do primeiro ciclo.
func (db *DB) ReenfileirarTrabalhosInterrompidos() error {
	_, err := db.Conn.Exec(
		`UPDATE trabalho_geracao SET status = ? WHERE status = ?`,
		models.TrabalhoPendente, models.TrabalhoEmProcessamento,
	)
	if err != nil {
		return fmt.Errorf("erro ao reenfileirar trabalhos interrompidos: %w", err)
	}
	return nil
}
