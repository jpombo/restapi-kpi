package database

import (
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"kpi-requirement-generator/config"
	"kpi-requirement-generator/models"
)

func newMock(t *testing.T) (*DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("falha ao criar sqlmock: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("expectativas do sqlmock não atendidas: %v", err)
		}
	})
	return &DB{Conn: db}, mock
}

// ---------------------------------------------------------------------------
// CreateKPI (RN-14: queries parametrizadas asseridas)
// ---------------------------------------------------------------------------

func TestCreateKPI_Success(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectExec("INSERT INTO kpi").
		WillReturnResult(sqlmock.NewResult(10, 1))

	id, err := db.CreateKPI(&models.KPI{
		IndicadorID: 1,
		Nome:        "KPI Teste",
		Objetivo:    "Reduzir falhas",
	})
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if id != 10 {
		t.Errorf("esperava ID 10, obteve %d", id)
	}
}

func TestCreateKPI_FalhaExec(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectExec("INSERT INTO kpi").WillReturnError(errors.New("constraint violation"))

	_, err := db.CreateKPI(&models.KPI{IndicadorID: 1, Nome: "X", Objetivo: "Y"})
	if err == nil {
		t.Fatal("esperava erro na falha do insert")
	}
}

// ---------------------------------------------------------------------------
// GetKPIByID
// ---------------------------------------------------------------------------

func TestGetKPIByID_Success(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery("WHERE id = \\? AND ativo = TRUE").WillReturnRows(
		sqlmock.NewRows([]string{
			"id", "indicador_id", "nome", "descricao", "objetivo", "ativo",
			"data_criacao", "status", "tentativas_falha", "ultimo_erro",
			"data_ultima_tentativa",
		}).AddRow(10, 1, "KPI Teste", nil, "Reduzir falhas", true, time.Now(),
			"CRIADO", 0, nil, nil),
	)
	mock.ExpectQuery("FROM meta").WillReturnRows(
		sqlmock.NewRows([]string{
			"id", "kpi_id", "periodo_referencia", "valor_meta_numerica",
			"valor_meta_percentual", "valor_meta_min", "valor_meta_max",
			"tipo_meta_realizado", "observacao",
		}).AddRow(100, 10, "2026-01", 42.0, nil, nil, nil, "META_NUMERICA", nil),
	)

	kpi, metas, err := db.GetKPIByID(10)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if kpi.ID != 10 || kpi.IndicadorID != 1 || !kpi.Ativo {
		t.Errorf("KPI divergente: %+v", kpi)
	}
	if kpi.Status != "CRIADO" || kpi.TentativasFalha != 0 || kpi.UltimoErro != nil {
		t.Errorf("colunas de processamento divergentes: status=%q tentativas=%d ultimoErro=%v",
			kpi.Status, kpi.TentativasFalha, kpi.UltimoErro)
	}
	if len(metas) != 1 || metas[0].ID != 100 {
		t.Errorf("metas divergentes: %+v", metas)
	}
}

func TestGetKPIByID_KPINaoEncontrado(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery("WHERE id = \\? AND ativo = TRUE").WillReturnError(sql.ErrNoRows)

	_, _, err := db.GetKPIByID(999)
	if err != sql.ErrNoRows {
		t.Fatalf("esperava sql.ErrNoRows, obteve: %v", err)
	}
}

func TestGetKPIByID_FalhaQueryMetas(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery("WHERE id = \\? AND ativo = TRUE").WillReturnRows(
		sqlmock.NewRows([]string{
			"id", "indicador_id", "nome", "descricao", "objetivo", "ativo",
			"data_criacao", "status", "tentativas_falha", "ultimo_erro",
			"data_ultima_tentativa",
		}).AddRow(10, 1, "KPI Teste", nil, "Reduzir falhas", true, time.Now(),
			"CRIADO", 0, nil, nil),
	)
	mock.ExpectQuery("FROM meta").WillReturnError(errors.New("banco indisponível"))

	kpi, _, err := db.GetKPIByID(10)
	if err == nil {
		t.Fatal("esperava erro na query de metas")
	}
	if kpi == nil || kpi.ID != 10 {
		t.Errorf("KPI parcial deveria ser retornado: %+v", kpi)
	}
}

// RN-14: falha de driver no meio do resultset de metas não pode virar leitura
// parcial silenciosa (rows.Err() deve ser propagado).
func TestGetKPIByID_FalhaIteracaoMetas(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery("WHERE id = \\? AND ativo = TRUE").WillReturnRows(
		sqlmock.NewRows([]string{
			"id", "indicador_id", "nome", "descricao", "objetivo", "ativo",
			"data_criacao", "status", "tentativas_falha", "ultimo_erro",
			"data_ultima_tentativa",
		}).AddRow(10, 1, "KPI Teste", nil, "Reduzir falhas", true, time.Now(),
			"CRIADO", 0, nil, nil),
	)
	metas := sqlmock.NewRows([]string{
		"id", "kpi_id", "periodo_referencia", "valor_meta_numerica",
		"valor_meta_percentual", "valor_meta_min", "valor_meta_max",
		"tipo_meta_realizado", "observacao",
	}).
		AddRow(100, 10, "2026-01", 42.0, nil, nil, nil, "META_NUMERICA", nil).
		AddRow(101, 10, "2026-02", 43.0, nil, nil, nil, "META_NUMERICA", nil)
	metas.RowError(1, errors.New("conexão perdida no meio do resultset"))
	mock.ExpectQuery("FROM meta").WillReturnRows(metas)

	_, _, err := db.GetKPIByID(10)
	if err == nil {
		t.Fatal("esperava erro quando a iteração de metas falha (rows.Err)")
	}
	if !strings.Contains(err.Error(), "conexão perdida") {
		t.Errorf("erro deveria reportar a causa da iteração, obteve: %v", err)
	}
}

// ---------------------------------------------------------------------------
// GetIndicadorByID
// ---------------------------------------------------------------------------

func TestGetIndicadorByID_Success(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery("SELECT id, nome, descricao, unidade_medida FROM indicador").
		WillReturnRows(
			sqlmock.NewRows([]string{"id", "nome", "descricao", "unidade_medida"}).
				AddRow(1, "Indicador X", nil, nil),
		)

	ind, err := db.GetIndicadorByID(1)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if ind.ID != 1 || ind.Nome != "Indicador X" {
		t.Errorf("indicador divergente: %+v", ind)
	}
	if ind.Descricao != nil || ind.UnidadeMedida != nil {
		t.Errorf("campos opcionais deveriam ser nil: %+v", ind)
	}
}

func TestGetIndicadorByID_NaoEncontrado(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery("SELECT id, nome, descricao, unidade_medida FROM indicador").
		WillReturnError(sql.ErrNoRows)

	_, err := db.GetIndicadorByID(999)
	if err != sql.ErrNoRows {
		t.Fatalf("esperava sql.ErrNoRows, obteve: %v", err)
	}
}

// ---------------------------------------------------------------------------
// GetKPIWithIndicador
// ---------------------------------------------------------------------------

func TestGetKPIWithIndicador_Success(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(
		sqlmock.NewRows([]string{
			"id", "indicador_id", "nome", "descricao", "objetivo", "ativo",
			"data_criacao", "status", "tentativas_falha", "ultimo_erro",
			"data_ultima_tentativa",
			"i_id", "i_nome", "i_descricao", "i_unidade",
		}).AddRow(10, 1, "KPI Teste", nil, "Reduzir falhas", true, time.Now(),
			"CRIADO", 0, nil, nil,
			1, "Indicador X", nil, nil),
	)

	kpi, err := db.GetKPIWithIndicador(10)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if kpi.Indicador == nil {
		t.Fatal("indicador deveria estar preenchido no JOIN")
	}
	if kpi.Indicador.ID != 1 || kpi.Indicador.Nome != "Indicador X" {
		t.Errorf("indicador divergente: %+v", kpi.Indicador)
	}
	if kpi.ID != 10 || kpi.Nome != "KPI Teste" {
		t.Errorf("KPI divergente: %+v", kpi)
	}
	if kpi.Status != "CRIADO" {
		t.Errorf("esperava status CRIADO, obteve %q", kpi.Status)
	}
}

func TestGetKPIWithIndicador_NaoEncontrado(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnError(sql.ErrNoRows)

	_, err := db.GetKPIWithIndicador(999)
	if err != sql.ErrNoRows {
		t.Fatalf("esperava sql.ErrNoRows, obteve: %v", err)
	}
}

// ---------------------------------------------------------------------------
// SaveRequisito / SaveMeta
// ---------------------------------------------------------------------------

func TestSaveRequisito_Success(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectExec("INSERT IGNORE INTO requisito_kpi").WillReturnResult(sqlmock.NewResult(1, 1))

	if err := db.SaveRequisito(&models.RequisitoKPI{
		KPIID: 10, TipoRequisito: models.TipoReqTecnico, Codigo: "REQ-001",
		Titulo: "T", Descricao: "D", Prioridade: "ALTA",
		ComplexidadeEstimada: "MEDIA",
	}); err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
}

func TestSaveRequisito_FalhaExec(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectExec("INSERT IGNORE INTO requisito_kpi").WillReturnError(errors.New("constraint"))

	if err := db.SaveRequisito(&models.RequisitoKPI{KPIID: 10}); err == nil {
		t.Fatal("esperava erro na falha do insert")
	}
}

func TestSaveMeta_Success(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectExec("INSERT IGNORE INTO meta").WillReturnResult(sqlmock.NewResult(100, 1))

	if err := db.SaveMeta(&models.Meta{KPIID: 10, TipoMetaRealizado: "META_NUMERICA"}); err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
}

func TestSaveMeta_FalhaExec(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectExec("INSERT IGNORE INTO meta").WillReturnError(errors.New("coluna inválida"))

	if err := db.SaveMeta(&models.Meta{KPIID: 10}); err == nil {
		t.Fatal("esperava erro na falha do insert")
	}
}

// ---------------------------------------------------------------------------
// ListarRequisitosPorKPI (T046 — requisitos_gerados nas consultas)
// ---------------------------------------------------------------------------

func TestListarRequisitosPorKPI_Success(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery(`(?s)SELECT r\.tipo_requisito, r\.codigo, r\.titulo, r\.descricao,\s+r\.categoria, r\.prioridade, r\.complexidade_estimada\s+FROM requisito_kpi r WHERE r\.kpi_id = \?`).
		WillReturnRows(sqlmock.NewRows([]string{
			"tipo_requisito", "codigo", "titulo", "descricao",
			"categoria", "prioridade", "complexidade_estimada",
		}).
			AddRow("TECNICO", "REQ-001", "Titulo T", "Descricao T", nil, "ALTA", "MEDIA").
			AddRow("NAO_FUNCIONAL", "REQ-NF-001", "Titulo NF", "Descricao NF", "Seguranca", "MEDIA", "BAIXA"))

	linhas, err := db.ListarRequisitosPorKPI(10)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if len(linhas) != 2 {
		t.Fatalf("esperava 2 linhas, obteve %d", len(linhas))
	}
	if linhas[0].TipoRequisito != "TECNICO" || linhas[0].Codigo != "REQ-001" || linhas[0].Categoria != nil {
		t.Errorf("linha técnica divergente: %+v", linhas[0])
	}
	if linhas[1].TipoRequisito != "NAO_FUNCIONAL" || linhas[1].Categoria == nil || *linhas[1].Categoria != "Seguranca" {
		t.Errorf("linha não funcional divergente: %+v", linhas[1])
	}
}

func TestListarRequisitosPorKPI_Vazio(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery("FROM requisito_kpi").
		WillReturnRows(sqlmock.NewRows([]string{
			"tipo_requisito", "codigo", "titulo", "descricao",
			"categoria", "prioridade", "complexidade_estimada",
		}))

	linhas, err := db.ListarRequisitosPorKPI(10)
	if err != nil {
		t.Fatalf("esperava sucesso sem linhas, obteve erro: %v", err)
	}
	if len(linhas) != 0 {
		t.Errorf("esperava 0 linhas (KPI nunca processado), obteve %d", len(linhas))
	}
}

func TestListarRequisitosPorKPI_FalhaQuery(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery("FROM requisito_kpi").WillReturnError(errors.New("banco indisponível"))

	if _, err := db.ListarRequisitosPorKPI(10); err == nil {
		t.Fatal("esperava erro na falha da query")
	}
}

// ---------------------------------------------------------------------------
// Feature 004-kpi-metas-ollama — fila trabalho_geracao e anti-duplicidade
// (T010; research R3/R6; data-model §1.2/§5)
// ---------------------------------------------------------------------------

// recordingMatcher adapta uma função ao QueryMatcher do sqlmock registrando o
// SQL REAL emitido (2º argumento — a convenção do sqlmock é
// Match(expectedSQL, actualSQL)) antes de delegar ao matcher regexp padrão.
type recordingMatcher struct {
	fn        func(expectedSQL, actualSQL string) error
	consultas *[]string
}

func (m recordingMatcher) Match(expectedSQL, actualSQL string) error {
	*m.consultas = append(*m.consultas, actualSQL)
	return m.fn(expectedSQL, actualSQL)
}

// newMockComRegistro cria um sqlmock que registra o SQL real emitido além de
// aplicar o matcher regex padrão — permite asserir presença/ausência de
// colunas no INSERT (T010: CreateKPI sem resíduos das colunas removidas).
func newMockComRegistro(t *testing.T) (*DB, sqlmock.Sqlmock, *[]string) {
	t.Helper()
	var consultas []string
	matcher := recordingMatcher{
		fn:        sqlmock.QueryMatcherRegexp.Match,
		consultas: &consultas,
	}
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(matcher))
	if err != nil {
		t.Fatalf("falha ao criar sqlmock: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("expectativas do sqlmock não atendidas: %v", err)
		}
	})
	return &DB{Conn: db}, mock, &consultas
}

// T010: CreateKPI insere as colunas novas (objetivo, status DEFAULT 'CRIADO')
// e NÃO emite nenhuma coluna removida por FR-008/FR-007.
func TestCreateKPI_ColunasNovas_SemColunasRemovidas(t *testing.T) {
	db, mock, consultas := newMockComRegistro(t)

	mock.ExpectExec("INSERT INTO kpi").WillReturnResult(sqlmock.NewResult(10, 1))

	id, err := db.CreateKPI(&models.KPI{
		IndicadorID: 1,
		Nome:        "KPI Teste",
		Objetivo:    "Reduzir falhas de entrega",
	})
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if id != 10 {
		t.Errorf("esperava ID 10, obteve %d", id)
	}
	if len(*consultas) == 0 {
		t.Fatal("nenhum SQL registrado")
	}
	sql := (*consultas)[0]
	if !strings.Contains(sql, "objetivo") {
		t.Errorf("INSERT deveria gravar a coluna objetivo: %s", sql)
	}
	if !strings.Contains(sql, "CRIADO") {
		t.Errorf("INSERT deveria registrar status DEFAULT 'CRIADO': %s", sql)
	}
	for _, removida := range []string{"tipo_meta", "periodicidade", "formula_calculo", "unidade_medida_kpi"} {
		if strings.Contains(sql, removida) {
			t.Errorf("INSERT não pode emitir a coluna removida %q (FR-007/FR-008): %s", removida, sql)
		}
	}
}

// T010: enqueue na fila emite INSERT parametrizado com TODOS os campos da
// tabela trabalho_geracao (research R3) — nenhum valor fixo no SQL.
func TestInserirTrabalhoTx_TodosOsCamposParametrizados(t *testing.T) {
	db, mock := newMock(t)

	objetivo := "Reduzir falhas"
	tipoMeta := "MAXIMO"
	periodicidade := "MENSAL"
	tecnico := uint(4)
	naotecnico := uint(2)

	trabalho := &models.TrabalhoGeracao{
		KPIID:         10,
		Tipo:          models.TrabalhoTipoMeta,
		Origem:        models.TrabalhoOrigemManual,
		Reset:         true,
		Objetivo:      &objetivo,
		TipoMeta:      &tipoMeta,
		Periodicidade: &periodicidade,
		Tecnico:       &tecnico,
		Naotecnico:    &naotecnico,
		Status:        models.TrabalhoPendente,
	}

	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO trabalho_geracao").
		WithArgs(uint(10), "META", "MANUAL", true,
			&objetivo, &tipoMeta, &periodicidade, &tecnico, &naotecnico,
			"PENDENTE", uint(0), nil, nil).
		WillReturnResult(sqlmock.NewResult(7, 1))
	mock.ExpectCommit()

	tx, err := db.Conn.Begin()
	if err != nil {
		t.Fatalf("falha ao iniciar tx: %v", err)
	}
	id, err := InserirTrabalhoTx(tx, trabalho)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if id != 7 {
		t.Errorf("esperava trabalho ID 7, obteve %d", id)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("falha ao commitar: %v", err)
	}
}

// T010: a varredura do agente seleciona trabalhos com filtros de
// elegibilidade por etapa (status PENDENTE/FALHA) em ordem de fila (R4).
func TestListarTrabalhosPendentes_FiltrosDeElegibilidade(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery(`(?s)SELECT.*FROM trabalho_geracao.*status IN \(\?, \?\).*ORDER BY data_criacao ASC`).
		WithArgs("PENDENTE", "FALHA").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "kpi_id", "tipo", "origem", "reset", "objetivo", "tipo_meta",
			"periodicidade", "tecnico", "naotecnico", "status", "tentativas_falha",
			"ultimo_erro", "data_ultima_tentativa", "data_criacao",
		}).
			AddRow(1, 10, "META", "AUTOMATICA", false, "Objetivo A", "MAXIMO",
				"MENSAL", nil, nil, "PENDENTE", 0, nil, nil, time.Now()).
			AddRow(2, 10, "REQUISITO", "AUTOMATICA", false, nil, nil,
				nil, nil, nil, "FALHA", 2, "Falha Metas: timeout", time.Now(), time.Now()))

	trabalhos, err := db.ListarTrabalhosPendentes()
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if len(trabalhos) != 2 {
		t.Fatalf("esperava 2 trabalhos, obteve %d", len(trabalhos))
	}
	if trabalhos[0].Tipo != "META" || trabalhos[0].Status != "PENDENTE" {
		t.Errorf("trabalho 0 divergente: %+v", trabalhos[0])
	}
	if trabalhos[1].Tipo != "REQUISITO" || trabalhos[1].TentativasFalha != 2 {
		t.Errorf("trabalho 1 divergente: %+v", trabalhos[1])
	}
	if trabalhos[0].Objetivo == nil || *trabalhos[0].Objetivo != "Objetivo A" {
		t.Errorf("snapshot de objetivo divergente: %+v", trabalhos[0].Objetivo)
	}
}

// T010: transação por etapa com reset emite DELETE + INSERTs + UPDATE do
// trabalho + UPDATE da projeção do KPI em um ÚNICO Begin/Commit (R17/§5.7).
func TestFinalizarEtapaSucesso_ComReset_TudoNaMesmaTransacao(t *testing.T) {
	db, mock := newMock(t)

	trabalho := &models.TrabalhoGeracao{ID: 7, KPIID: 10, Tipo: models.TrabalhoTipoMeta, Reset: true}

	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM meta WHERE kpi_id = \\?").
		WithArgs(uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 3))
	mock.ExpectExec("INSERT INTO meta").WillReturnResult(sqlmock.NewResult(100, 1))
	mock.ExpectExec("UPDATE trabalho_geracao SET status = \\?").
		WithArgs("CONCLUIDO", uint(7)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE kpi SET status = \\?").
		WithArgs("Gerando Requisitos", uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := db.FinalizarEtapaSucesso(trabalho, "Gerando Requisitos", func(tx *sql.Tx) error {
		_, e := tx.Exec("INSERT INTO meta (kpi_id) VALUES (?)", uint(10))
		return e
	})
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
}

// T010: sem reset a transação NÃO emite DELETE (existentes preservados —
// FR-015/FR-021): apenas INSERTs + UPDATEs + commit.
func TestFinalizarEtapaSucesso_SemReset_NaoEmiteDelete(t *testing.T) {
	db, mock := newMock(t)

	trabalho := &models.TrabalhoGeracao{ID: 7, KPIID: 10, Tipo: models.TrabalhoTipoRequisito, Reset: false}

	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO requisito_kpi").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("UPDATE trabalho_geracao SET status = \\?").
		WithArgs("CONCLUIDO", uint(7)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE kpi SET status = \\?").
		WithArgs("PROCESSADO", uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := db.FinalizarEtapaSucesso(trabalho, "PROCESSADO", func(tx *sql.Tx) error {
		_, e := tx.Exec("INSERT INTO requisito_kpi (kpi_id) VALUES (?)", uint(10))
		return e
	})
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
}

// T010: falha em qualquer passo da transação da etapa → rollback completo
// (nunca meio estado visível — Constituição V).
func TestFinalizarEtapaSucesso_FalhaInsert_Rollback(t *testing.T) {
	db, mock := newMock(t)

	trabalho := &models.TrabalhoGeracao{ID: 7, KPIID: 10, Tipo: models.TrabalhoTipoMeta, Reset: true}

	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM meta WHERE kpi_id = \\?").
		WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectExec("INSERT INTO meta").
		WillReturnError(errors.New("constraint violation"))
	mock.ExpectRollback()

	err := db.FinalizarEtapaSucesso(trabalho, "Gerando Requisitos", func(tx *sql.Tx) error {
		_, e := tx.Exec("INSERT INTO meta (kpi_id) VALUES (?)", uint(10))
		return e
	})
	if err == nil {
		t.Fatal("esperava erro propagado da transação")
	}
}

// T010: INSERT com anti-duplicidade (INSERT IGNORE + índices únicos —
// research R6) nunca estoura erro nem duplica linha quando o registro já
// existe (linhas afetadas 0).
func TestSaveMeta_ComDedup_NuncaDuplicaLinha(t *testing.T) {
	db, mock := newMock(t)

	// Resultado com 0 linhas afetadas simula o IGNORE encontrando duplicata.
	mock.ExpectExec("INSERT IGNORE INTO meta").
		WillReturnResult(sqlmock.NewResult(0, 0))

	if err := db.SaveMeta(&models.Meta{KPIID: 10, TipoMetaRealizado: "META_NUMERICA"}); err != nil {
		t.Fatalf("duplicidade ignorada não pode virar erro: %v", err)
	}
}

func TestSaveRequisito_ComDedup_NuncaDuplicaLinha(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectExec("INSERT IGNORE INTO requisito_kpi").
		WillReturnResult(sqlmock.NewResult(0, 0))

	err := db.SaveRequisito(&models.RequisitoKPI{
		KPIID: 10, TipoRequisito: models.TipoReqTecnico, Codigo: "REQ-001",
		Titulo: "T", Descricao: "D", Prioridade: "ALTA",
		ComplexidadeEstimada: "MEDIA",
	})
	if err != nil {
		t.Fatalf("duplicidade ignorada não pode virar erro: %v", err)
	}
}

// BL-0009 (corrigido): Ping inacessível → erro propagado e conexão fechada
// antes de retornar (handle não fica órfão). O caminho de erro do NewDB é
// exercitado com host/porta recusados.
func TestNewDB_PingFalha_PropagaErro(t *testing.T) {
	cfg := &config.Config{
		DBUser:     "restkpi",
		DBPassword: "x",
		DBHost:     "127.0.0.1",
		DBPort:     1, // porta fechada → connection refused no Ping
		DBName:     "restmetas",
	}

	db, err := NewDB(cfg)
	if err == nil {
		if db != nil {
			_ = db.Close()
		}
		t.Fatal("esperava erro de Ping com host/porta inacessíveis")
	}
	if db != nil {
		t.Errorf("NewDB não deveria devolver handle em caso de erro: %+v", db)
	}
	if !strings.Contains(err.Error(), "pingar banco") {
		t.Errorf("erro deveria citar o Ping, obteve: %v", err)
	}
}

// ---------------------------------------------------------------------------
// T007 — US1: queries de requisito sem JOIN de catálogo e com domínios
// textuais (FR-003/FR-011; research R7)
// ---------------------------------------------------------------------------

// ListarRequisitosPorKPI emite SELECT direto de tipo_requisito/categoria —
// a regex falha contra o SQL antigo (LEFT JOIN categoria_nao_funcional).
func TestListarRequisitosPorKPI_SemJoinDeCatalogo(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery(`(?s)SELECT r\.tipo_requisito, r\.codigo, r\.titulo, r\.descricao,\s+r\.categoria, r\.prioridade, r\.complexidade_estimada\s+FROM requisito_kpi r WHERE r\.kpi_id = \?`).
		WillReturnRows(sqlmock.NewRows([]string{
			"tipo_requisito", "codigo", "titulo", "descricao",
			"categoria", "prioridade", "complexidade_estimada",
		}).
			AddRow("TECNICO", "REQ-001", "Titulo T", "Descricao T", nil, "ALTA", "MEDIA").
			AddRow("NAO_FUNCIONAL", "REQ-NF-001", "Titulo NF", "Descricao NF", "Seguranca", "MEDIA", "BAIXA"))

	linhas, err := db.ListarRequisitosPorKPI(10)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if len(linhas) != 2 {
		t.Fatalf("esperava 2 linhas, obteve %d", len(linhas))
	}
	if linhas[0].TipoRequisito != "TECNICO" || linhas[0].Codigo != "REQ-001" || linhas[0].Categoria != nil {
		t.Errorf("linha técnica divergente: %+v", linhas[0])
	}
	if linhas[1].TipoRequisito != "NAO_FUNCIONAL" || linhas[1].Categoria == nil || *linhas[1].Categoria != "Seguranca" {
		t.Errorf("linha não funcional divergente: %+v", linhas[1])
	}
}

// SaveRequisito insere as colunas de domínio novas; a regex não casa com o
// SQL antigo (tipo_requisito_id/categoria_nao_funcional_id) nem com as
// colunas removidas `status`/`criado_por` (FR-010).
func TestSaveRequisito_InsereDominiosSemColunasDeCatalogo(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectExec(`(?s)INSERT IGNORE INTO requisito_kpi\s*\(kpi_id, tipo_requisito, codigo, titulo, descricao,\s*categoria, prioridade, complexidade_estimada\)`).
		WillReturnResult(sqlmock.NewResult(1, 1))

	if err := db.SaveRequisito(&models.RequisitoKPI{
		KPIID: 10, TipoRequisito: models.TipoReqNaoFuncional, Codigo: "REQ-NF-001",
		Titulo: "T", Descricao: "D", Prioridade: "ALTA",
		ComplexidadeEstimada: "MEDIA",
	}); err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
}

// ---------------------------------------------------------------------------
// T020 — US2: queries de meta SEM a coluna `ano` (FR-006; research R7)
// ---------------------------------------------------------------------------

// reAnoColuna detecta a palavra `ano` como coluna no SQL emitido (a regex falha
// contra o SELECT/INSERT antigos que ainda listavam `ano`).
var reAnoColuna = regexp.MustCompile(`\bano\b`)

// GetKPIByID: SELECT de metas sem `ano` — a regex não casa com o SQL antigo
// (`id, kpi_id, ano, periodo_referencia, ...`).
func TestGetKPIByID_MetasSemColunaAno(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery("WHERE id = \\? AND ativo = TRUE").WillReturnRows(
		sqlmock.NewRows([]string{
			"id", "indicador_id", "nome", "descricao", "objetivo", "ativo",
			"data_criacao", "status", "tentativas_falha", "ultimo_erro",
			"data_ultima_tentativa",
		}).AddRow(10, 1, "KPI Teste", nil, "Reduzir falhas", true, time.Now(),
			"CRIADO", 0, nil, nil),
	)
	mock.ExpectQuery(`(?s)SELECT id, kpi_id, periodo_referencia, valor_meta_numerica,\s+valor_meta_percentual, valor_meta_min, valor_meta_max,\s+tipo_meta_realizado, observacao\s+FROM meta\s+WHERE kpi_id = \?`).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "kpi_id", "periodo_referencia", "valor_meta_numerica",
			"valor_meta_percentual", "valor_meta_min", "valor_meta_max",
			"tipo_meta_realizado", "observacao",
		}).AddRow(100, 10, "2026-01", 42.0, nil, nil, nil, "META_NUMERICA", nil))

	kpi, metas, err := db.GetKPIByID(10)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if kpi.ID != 10 {
		t.Errorf("KPI divergente: %+v", kpi)
	}
	if len(metas) != 1 || metas[0].ID != 100 || metas[0].ValorMetaNumerica == nil {
		t.Errorf("metas divergentes: %+v", metas)
	}
}

// ListarMetasPorKPITx: SELECT de identidade da meta sem `ano` (FR-006).
func TestListarMetasPorKPITx_SemColunaAno(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectBegin()
	tx, err := db.Conn.Begin()
	if err != nil {
		t.Fatalf("falha ao iniciar tx: %v", err)
	}
	mock.ExpectQuery(`(?s)SELECT id, kpi_id, periodo_referencia FROM meta WHERE kpi_id = \?`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "kpi_id", "periodo_referencia"}).
			AddRow(50, 10, "2026-01"))

	metas, err := ListarMetasPorKPITx(tx, 10)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if len(metas) != 1 || metas[0].ID != 50 {
		t.Fatalf("metas divergentes: %+v", metas)
	}
	mock.ExpectCommit()
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit falhou: %v", err)
	}
}

// SaveMeta: INSERT de metas sem `ano` na lista de colunas (FR-006).
func TestSaveMeta_InsereSemColunaAno(t *testing.T) {
	db, mock, consultas := newMockComRegistro(t)

	mock.ExpectExec(`(?s)INSERT IGNORE INTO meta\s*\(kpi_id, periodo_referencia, valor_meta_numerica,\s*valor_meta_percentual, valor_meta_min, valor_meta_max,\s*tipo_meta_realizado, observacao\)`).
		WillReturnResult(sqlmock.NewResult(100, 1))

	if err := db.SaveMeta(&models.Meta{
		KPIID: 10, TipoMetaRealizado: "META_NUMERICA",
	}); err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if len(*consultas) == 0 {
		t.Fatal("nenhum SQL registrado")
	}
	if reAnoColuna.MatchString((*consultas)[0]) {
		t.Errorf("INSERT de meta não pode emitir a coluna `ano` (FR-006): %s", (*consultas)[0])
	}
}

// InserirMetaTx: INSERT da etapa sem `ano` (FR-006).
func TestInserirMetaTx_InsereSemColunaAno(t *testing.T) {
	db, mock, consultas := newMockComRegistro(t)

	mock.ExpectBegin()
	tx, err := db.Conn.Begin()
	if err != nil {
		t.Fatalf("falha ao iniciar tx: %v", err)
	}
	mock.ExpectExec(`(?s)INSERT INTO meta\s*\(kpi_id, periodo_referencia, valor_meta_numerica,\s*valor_meta_percentual, valor_meta_min, valor_meta_max,\s*tipo_meta_realizado, observacao\)`).
		WillReturnResult(sqlmock.NewResult(101, 1))

	if err := InserirMetaTx(tx, &models.Meta{
		KPIID: 10, TipoMetaRealizado: "META_NUMERICA",
	}); err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	mock.ExpectCommit()
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit falhou: %v", err)
	}
	if len(*consultas) == 0 {
		t.Fatal("nenhum SQL registrado")
	}
	if reAnoColuna.MatchString((*consultas)[0]) {
		t.Errorf("INSERT de meta não pode emitir a coluna `ano` (FR-006): %s", (*consultas)[0])
	}
}

// ---------------------------------------------------------------------------
// T031 — US3: SaveRequisito SEM `status` e `criado_por` (FR-010)
// ---------------------------------------------------------------------------

// reColunasOciosas detecta as colunas removidas de requisito_kpi no SQL.
var reColunasOciosas = regexp.MustCompile(`\b(status|criado_por)\b`)

func TestSaveRequisito_InsereSemStatusNemCriadoPor(t *testing.T) {
	db, mock, consultas := newMockComRegistro(t)

	mock.ExpectExec(`(?s)INSERT IGNORE INTO requisito_kpi\s*\(kpi_id, tipo_requisito, codigo, titulo, descricao,\s*categoria, prioridade, complexidade_estimada\)`).
		WillReturnResult(sqlmock.NewResult(1, 1))

	if err := db.SaveRequisito(&models.RequisitoKPI{
		KPIID: 10, TipoRequisito: models.TipoReqNaoFuncional, Codigo: "REQ-NF-001",
		Titulo: "T", Descricao: "D", Prioridade: "ALTA",
		ComplexidadeEstimada: "MEDIA",
	}); err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if len(*consultas) == 0 {
		t.Fatal("nenhum SQL registrado")
	}
	if reColunasOciosas.MatchString((*consultas)[0]) {
		t.Errorf("INSERT de requisito não pode emitir `status`/`criado_por` (FR-010): %s",
			(*consultas)[0])
	}
}

// ---------------------------------------------------------------------------
// T005 — US1: helpers de persistência da tabela `tarefa`
// (feature 006; data-model §Tabela `tarefa`; research R2/R3/R8)
// ---------------------------------------------------------------------------

func tarefasFixture() []models.Tarefa {
	return []models.Tarefa{
		{KPIID: 10, Titulo: "Revisar processo", Descricao: "Revisar o atual processo de falhas"},
		{KPIID: 10, Titulo: "Mapear causas", Descricao: "Mapear as principais causas de falha"},
	}
}

// mustBegin abre a transação do mock após ExpectBegin já registrado —
// os helpers testados recebem *sql.Tx como parâmetro (mesmo seam das
// demais transações do projeto).
func mustBegin(t *testing.T, db *DB) *sql.Tx {
	t.Helper()
	tx, err := db.Conn.Begin()
	if err != nil {
		t.Fatalf("falha ao abrir transação no mock: %v", err)
	}
	return tx
}

func TestInserirTarefasTx_TransacaoUnicaTodasOuNenhuma(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectBegin()
	for range tarefasFixture() {
		mock.ExpectExec("INSERT INTO tarefa").
			WillReturnResult(sqlmock.NewResult(1, 1))
	}
	tx := mustBegin(t, db)
	if err := InserirTarefasTx(tx, tarefasFixture()); err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	// O commit é do chamador (FinalizarEtapaSucesso) — a helper só grava.
	mock.ExpectCommit()
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit falhou: %v", err)
	}
}

func TestInserirTarefasTx_FalhaNoMeio_NaoCommita(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectBegin()
	// 1ª linha grava; 2ª falha (ex.: chave única) — o helper propaga o erro
	// e NÃO commita: o rollback é do chamador (FinalizarEtapaSucesso).
	mock.ExpectExec("INSERT INTO tarefa").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO tarefa").
		WillReturnError(errors.New("Error 1062: Duplicate entry for key 'uq_tarefa_kpi_descricao'"))

	err := InserirTarefasTx(mustBegin(t, db), tarefasFixture())
	if err == nil {
		t.Fatal("esperava erro quando a 2ª inserção falha")
	}
	if !strings.Contains(err.Error(), "erro ao inserir tarefa") {
		t.Errorf("mensagem de erro inesperada: %v", err)
	}
}

func TestInserirTarefasTx_ViolaChaveUnica_PropagaErro(t *testing.T) {
	// Camada 2 do dedup (research R2): a chave única é a garantia final —
	// a violação precisa chegar ao chamador para o rollback total.
	db, mock := newMock(t)

	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO tarefa").
		WillReturnError(errors.New("Error 1062: Duplicate entry for key 'uq_tarefa_kpi_descricao'"))

	err := InserirTarefasTx(mustBegin(t, db), tarefasFixture()[:1])
	if err == nil {
		t.Fatal("esperava erro de violação de uq_tarefa_kpi_descricao")
	}
}

func TestInserirTarefasTx_SemParametrizacaoExterna(t *testing.T) {
	db, mock, consultas := newMockComRegistro(t)

	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO tarefa").
		WillReturnResult(sqlmock.NewResult(1, 1))
	tx := mustBegin(t, db)
	if err := InserirTarefasTx(tx, tarefasFixture()[:1]); err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	mock.ExpectCommit()
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit falhou: %v", err)
	}
	if len(*consultas) == 0 {
		t.Fatal("nenhum SQL registrado")
	}
	// Constituição II: valores entram por placeholder `?`, nunca interpolados.
	if strings.Contains((*consultas)[0], "Revisar o atual processo") {
		t.Errorf("INSERT de tarefa interpola valores em vez de parametrizar: %s", (*consultas)[0])
	}
}

func TestListarTarefasPorKPI_OrdenadoPorInsercao(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery("FROM tarefa").WithArgs(uint(10)).WillReturnRows(
		sqlmock.NewRows([]string{"id", "kpi_id", "titulo", "descricao", "data_criacao"}).
			AddRow(3, 10, "Tarefa A", "Descricao A", time.Now()).
			AddRow(4, 10, "Tarefa B", "Descricao B", time.Now()),
	)

	tarefas, err := db.ListarTarefasPorKPI(10)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if len(tarefas) != 2 {
		t.Fatalf("esperava 2 tarefas, obteve %d", len(tarefas))
	}
	if tarefas[0].ID != 3 || tarefas[0].Titulo != "Tarefa A" {
		t.Errorf("1ª tarefa divergente: %+v", tarefas[0])
	}
	if tarefas[1].ID != 4 || tarefas[1].KPIID != 10 {
		t.Errorf("2ª tarefa divergente: %+v", tarefas[1])
	}
}

func TestListarTarefasPorKPI_SemTarefas_RetornaVazio(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery("FROM tarefa").WithArgs(uint(10)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "kpi_id", "titulo", "descricao", "data_criacao",
		}))

	tarefas, err := db.ListarTarefasPorKPI(10)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if len(tarefas) != 0 {
		t.Errorf("KPI sem tarefas deveria devolver lista vazia, obteve %d", len(tarefas))
	}
}

func TestListarTarefasPorKPI_FalhaDriver_NaoViraListaParcial(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery("FROM tarefa").WillReturnError(errors.New("banco indisponível"))

	if _, err := db.ListarTarefasPorKPI(10); err == nil {
		t.Fatal("esperava erro de driver propagado (RN-14)")
	}
}

func TestListarTarefasPorKPITx_UsaTransacaoRecebida(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectBegin()
	tx := mustBegin(t, db)
	mock.ExpectQuery("FROM tarefa").WithArgs(uint(10)).WillReturnRows(
		sqlmock.NewRows([]string{"id", "kpi_id", "titulo", "descricao", "data_criacao"}).
			AddRow(1, 10, "A", "Descricao A", time.Now()),
	)

	tarefas, err := ListarTarefasPorKPITx(tx, 10)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if len(tarefas) != 1 || tarefas[0].Descricao != "Descricao A" {
		t.Errorf("resultado inesperado: %+v", tarefas)
	}
	mock.ExpectRollback()
	_ = tx.Rollback()
}

func TestExisteTarefaPorKPI_TravaDerivadaDaPersistencia(t *testing.T) {
	db, mock := newMock(t)

	// ≥1 linha persistida engata a trava (research R3).
	mock.ExpectQuery("SELECT EXISTS").WithArgs(uint(10)).
		WillReturnRows(sqlmock.NewRows([]string{"existe"}).AddRow(1))
	existe, err := db.ExisteTarefaPorKPI(10)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if !existe {
		t.Error("com tarefas persistidas a trava deveria estar engatada")
	}

	// 0 linhas não engata (semântica decidida em 25/11/2026).
	mock.ExpectQuery("SELECT EXISTS").WithArgs(uint(10)).
		WillReturnRows(sqlmock.NewRows([]string{"existe"}).AddRow(0))
	existe, err = db.ExisteTarefaPorKPI(10)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if existe {
		t.Error("sem tarefas a trava não deveria estar engatada")
	}
}

func TestExisteTarefaPorKPI_FalhaDriver_PropagaErro(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery("SELECT EXISTS").WillReturnError(errors.New("banco indisponível"))

	if _, err := db.ExisteTarefaPorKPI(10); err == nil {
		t.Fatal("esperava erro de driver propagado")
	}
}
