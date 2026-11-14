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
			"status", "tentativas_falha", "ultimo_erro", "data_ultima_tentativa",
		}).AddRow(10, 1, "KPI Teste", nil, "MAIOR", "MENSAL", nil, nil, true, time.Now(), "CRIADO", 0, nil, nil),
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
			"id", "indicador_id", "nome", "descricao", "tipo_meta", "periodicidade",
			"formula_calculo", "unidade_medida_kpi", "ativo", "data_criacao",
			"status", "tentativas_falha", "ultimo_erro", "data_ultima_tentativa",
		}).AddRow(10, 1, "KPI Teste", nil, "MAIOR", "MENSAL", nil, nil, true, time.Now(), "CRIADO", 0, nil, nil),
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
			"status", "tentativas_falha", "ultimo_erro", "data_ultima_tentativa",
		}).AddRow(10, 1, "KPI Teste", nil, "MAIOR", "MENSAL", nil, nil, true, time.Now(), "CRIADO", 0, nil, nil),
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
			"status", "tentativas_falha", "ultimo_erro", "data_ultima_tentativa",
			"i_id", "i_nome", "i_descricao", "i_unidade",
		}).AddRow(10, 1, "KPI Teste", nil, "MAIOR", "MENSAL", nil, nil, true, time.Now(),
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

// ---------------------------------------------------------------------------
// Helpers do ciclo de vida (feature 003 — data-model.md §1.1/§2)
// ---------------------------------------------------------------------------

// Varredura de elegíveis: seleciona as quatro colunas novas com filtros
// parametrizados (Constituição II) e ordena por data_criacao ASC (R10).
func TestListarPendentesParaProcessamento(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery(`(?s)SELECT.*status, tentativas_falha, ultimo_erro, data_ultima_tentativa.*FROM kpi.*status IN \(\?, \?\).*ORDER BY data_criacao ASC`).
		WithArgs("CRIADO", "FALHA").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "indicador_id", "nome", "descricao", "tipo_meta", "periodicidade",
			"formula_calculo", "unidade_medida_kpi", "ativo", "data_criacao",
			"status", "tentativas_falha", "ultimo_erro", "data_ultima_tentativa",
		}).
			AddRow(10, 1, "KPI A", nil, "MAIOR", "MENSAL", nil, nil, true, time.Now(),
				"CRIADO", 0, nil, nil).
			AddRow(11, 1, "KPI B", nil, "MAIOR", "MENSAL", nil, nil, true, time.Now(),
				"FALHA", 3, "Falha ao gerar requisitos: timeout no Ollama", time.Now()))

	pendentes, err := db.ListarPendentesParaProcessamento()
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if len(pendentes) != 2 {
		t.Fatalf("esperava 2 pendentes, obteve %d", len(pendentes))
	}
	if pendentes[0].Status != "CRIADO" || pendentes[0].TentativasFalha != 0 {
		t.Errorf("pendente 0 divergente: %+v", pendentes[0])
	}
	if pendentes[1].Status != "FALHA" || pendentes[1].TentativasFalha != 3 {
		t.Errorf("pendente 1 divergente: %+v", pendentes[1])
	}
	if pendentes[1].UltimoErro == nil || !strings.Contains(*pendentes[1].UltimoErro, "PT-BR") &&
		!strings.Contains(*pendentes[1].UltimoErro, "Falha ao gerar") {
		t.Errorf("ultimo_erro deveria ser preservado: %v", pendentes[1].UltimoErro)
	}
}

func TestListarPendentesParaProcessamento_FalhaQuery(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery("FROM kpi").WillReturnError(errors.New("banco indisponível"))

	if _, err := db.ListarPendentesParaProcessamento(); err == nil {
		t.Fatal("esperava erro na falha da query")
	}
}

// Sucesso: DELETE dos requisitos antigos + INSERTs do novo conjunto + UPDATE
// do status — tudo em um único Begin/Commit (FR-016, SC-009).
func TestFinalizarGeracaoComSucesso_SubstituiRequisitosETransiciona(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM requisito_kpi WHERE kpi_id = \\?").
		WithArgs(uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectExec("INSERT INTO requisito_kpi").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`UPDATE kpi SET status = \?, tentativas_falha = 0, ultimo_erro = NULL, data_ultima_tentativa = NOW\(\) WHERE id = \?`).
		WithArgs("PROCESSADO", uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := db.FinalizarGeracaoComSucesso(10, func(tx *sql.Tx) error {
		_, e := tx.Exec("INSERT INTO requisito_kpi (kpi_id) VALUES (?)", uint(10))
		return e
	})
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
}

// Falha: incrementa tentativas_falha, grava ultimo_erro (PT-BR) e regrava
// data_ultima_tentativa — base da janela de retry (FR-006, FR-018).
func TestRegistrarFalhaGeracao_IncrementaERegistraErro(t *testing.T) {
	db, mock := newMock(t)

	motivo := "Falha ao gerar requisitos: timeout no Ollama"

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE kpi SET status = \?, tentativas_falha = tentativas_falha \+ 1, ultimo_erro = \?, data_ultima_tentativa = NOW\(\) WHERE id = \?`).
		WithArgs("FALHA", motivo, uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if err := db.RegistrarFalhaGeracao(10, motivo); err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
}

// Erro em qualquer passo da transição → rollback completo (SC-006/SC-007).
func TestFinalizarGeracaoComSucesso_FalhaExec_Rollback(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM requisito_kpi WHERE kpi_id = \\?").
		WillReturnError(errors.New("constraint violation"))
	mock.ExpectRollback()

	err := db.FinalizarGeracaoComSucesso(10, func(tx *sql.Tx) error {
		t.Fatal("callback de INSERT não deveria ser chamado após falha no DELETE")
		return nil
	})
	if err == nil {
		t.Fatal("esperava erro propagado da transação")
	}
}

func TestRegistrarFalhaGeracao_FalhaExec_Rollback(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectBegin()
	mock.ExpectExec("UPDATE kpi SET status").
		WillReturnError(errors.New("conexão perdida"))
	mock.ExpectRollback()

	if err := db.RegistrarFalhaGeracao(10, "Falha ao gerar requisitos: x"); err == nil {
		t.Fatal("esperava erro propagado da transação")
	}
}

// ---------------------------------------------------------------------------
// ListarRequisitosPorKPI (T046 — requisitos_gerados nas consultas)
// ---------------------------------------------------------------------------

func TestListarRequisitosPorKPI_Success(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery(`(?s)FROM requisito_kpi.*LEFT JOIN categoria_nao_funcional.*WHERE r\.kpi_id = \?`).
		WillReturnRows(sqlmock.NewRows([]string{
			"tipo_requisito_id", "codigo", "titulo", "descricao",
			"categoria", "prioridade", "complexidade_estimada",
		}).
			AddRow(1, "REQ-001", "Titulo T", "Descricao T", nil, "ALTA", "MEDIA").
			AddRow(2, "REQ-NF-001", "Titulo NF", "Descricao NF", "SEGURANCA", "MEDIA", "BAIXA"))

	linhas, err := db.ListarRequisitosPorKPI(10)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if len(linhas) != 2 {
		t.Fatalf("esperava 2 linhas, obteve %d", len(linhas))
	}
	if linhas[0].TipoRequisitoID != 1 || linhas[0].Codigo != "REQ-001" || linhas[0].Categoria != nil {
		t.Errorf("linha técnica divergente: %+v", linhas[0])
	}
	if linhas[1].TipoRequisitoID != 2 || linhas[1].Categoria == nil || *linhas[1].Categoria != "SEGURANCA" {
		t.Errorf("linha não funcional divergente: %+v", linhas[1])
	}
}

func TestListarRequisitosPorKPI_Vazio(t *testing.T) {
	db, mock := newMock(t)

	mock.ExpectQuery("FROM requisito_kpi").
		WillReturnRows(sqlmock.NewRows([]string{
			"tipo_requisito_id", "codigo", "titulo", "descricao",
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
