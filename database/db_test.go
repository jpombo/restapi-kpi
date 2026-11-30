package database

import (
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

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
// CreateKPI / CreateMeta (RN-14: queries parametrizadas asseridas)
// ---------------------------------------------------------------------------

func TestCreateKPI_Success(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectExec("INSERT INTO kpi").
		WillReturnResult(sqlmock.NewResult(10, 1))

	id, err := db.CreateKPI(&models.KPI{
		IndicadorID:   1,
		Nome:          "KPI Teste",
		TipoMeta:      "MAIOR",
		Periodicidade: "MENSAL",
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

	_, err := db.CreateKPI(&models.KPI{IndicadorID: 1, Nome: "X"})
	if err == nil {
		t.Fatal("esperava erro na falha do insert")
	}
}

func TestCreateMeta_Success(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectExec("INSERT INTO meta").WillReturnResult(sqlmock.NewResult(100, 1))

	if err := db.CreateMeta(&models.Meta{KPIID: 10, Ano: 2026}); err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
}

func TestCreateMeta_FalhaExec(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectExec("INSERT INTO meta").WillReturnError(errors.New("coluna inválida"))

	if err := db.CreateMeta(&models.Meta{KPIID: 10}); err == nil {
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
			"id", "indicador_id", "nome", "descricao", "tipo_meta", "periodicidade",
			"formula_calculo", "unidade_medida_kpi", "ativo", "data_criacao",
		}).AddRow(10, 1, "KPI Teste", nil, "MAIOR", "MENSAL", nil, nil, true, time.Now()),
	)
	mock.ExpectQuery("FROM meta").WillReturnRows(
		sqlmock.NewRows([]string{
			"id", "kpi_id", "ano", "periodo_referencia", "valor_meta_numerica",
			"valor_meta_percentual", "valor_meta_min", "valor_meta_max",
			"tipo_meta_realizado", "observacao",
		}).AddRow(100, 10, 2026, "2026-01", 42.0, nil, nil, nil, "REAL", nil),
	)

	kpi, metas, err := db.GetKPIByID(10)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if kpi.ID != 10 || kpi.IndicadorID != 1 || !kpi.Ativo {
		t.Errorf("KPI divergente: %+v", kpi)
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
			"id", "indicador_id", "nome", "descricao", "tipo_meta", "periodicidade",
			"formula_calculo", "unidade_medida_kpi", "ativo", "data_criacao",
		}).AddRow(10, 1, "KPI Teste", nil, "MAIOR", "MENSAL", nil, nil, true, time.Now()),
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
			"id", "indicador_id", "nome", "descricao", "tipo_meta", "periodicidade",
			"formula_calculo", "unidade_medida_kpi", "ativo", "data_criacao",
		}).AddRow(10, 1, "KPI Teste", nil, "MAIOR", "MENSAL", nil, nil, true, time.Now()),
	)
	metas := sqlmock.NewRows([]string{
		"id", "kpi_id", "ano", "periodo_referencia", "valor_meta_numerica",
		"valor_meta_percentual", "valor_meta_min", "valor_meta_max",
		"tipo_meta_realizado", "observacao",
	}).
		AddRow(100, 10, 2026, "2026-01", 42.0, nil, nil, nil, "REAL", nil).
		AddRow(101, 10, 2026, "2026-02", 43.0, nil, nil, nil, "REAL", nil)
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
			"id", "indicador_id", "nome", "descricao", "tipo_meta", "periodicidade",
			"formula_calculo", "unidade_medida_kpi", "ativo", "data_criacao",
			"i_id", "i_nome", "i_descricao", "i_unidade",
		}).AddRow(10, 1, "KPI Teste", nil, "MAIOR", "MENSAL", nil, nil, true, time.Now(),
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
// GetCategoriaNaoFuncionalID
// ---------------------------------------------------------------------------

func TestGetCategoriaNaoFuncionalID_Success(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery("SELECT id FROM categoria_nao_funcional").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))

	id, err := db.GetCategoriaNaoFuncionalID("SEGURANCA")
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if id == nil || *id != 7 {
		t.Errorf("esperava ID 7, obteve %+v", id)
	}
}

func TestGetCategoriaNaoFuncionalID_Ausente(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery("SELECT id FROM categoria_nao_funcional").
		WillReturnError(sql.ErrNoRows)

	id, err := db.GetCategoriaNaoFuncionalID("INEXISTENTE")
	if err != nil {
		t.Fatalf("categoria ausente não é erro, obteve: %v", err)
	}
	if id != nil {
		t.Errorf("esperava nil, obteve %+v", *id)
	}
}

func TestGetCategoriaNaoFuncionalID_FalhaQuery(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery("SELECT id FROM categoria_nao_funcional").
		WillReturnError(errors.New("conexão perdida"))

	_, err := db.GetCategoriaNaoFuncionalID("SEGURANCA")
	if err == nil {
		t.Fatal("esperava erro na falha da query")
	}
}

// ---------------------------------------------------------------------------
// SaveRequisito / SaveMeta
// ---------------------------------------------------------------------------

func TestSaveRequisito_Success(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectExec("INSERT INTO requisito_kpi").WillReturnResult(sqlmock.NewResult(1, 1))

	if err := db.SaveRequisito(&models.RequisitoKPI{
		KPIID: 10, TipoRequisitoID: 1, Codigo: "REQ-001",
		Titulo: "T", Descricao: "D", Prioridade: "ALTA",
		ComplexidadeEstimada: "MEDIA", Status: "APROVADO", CriadoPor: "TEST",
	}); err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
}

func TestSaveRequisito_FalhaExec(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectExec("INSERT INTO requisito_kpi").WillReturnError(errors.New("constraint"))

	if err := db.SaveRequisito(&models.RequisitoKPI{KPIID: 10}); err == nil {
		t.Fatal("esperava erro na falha do insert")
	}
}

func TestSaveMeta_Success(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectExec("INSERT INTO meta").WillReturnResult(sqlmock.NewResult(100, 1))

	if err := db.SaveMeta(&models.Meta{KPIID: 10, Ano: 2026}); err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
}

func TestSaveMeta_FalhaExec(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectExec("INSERT INTO meta").WillReturnError(errors.New("coluna inválida"))

	if err := db.SaveMeta(&models.Meta{KPIID: 10}); err == nil {
		t.Fatal("esperava erro na falha do insert")
	}
}
