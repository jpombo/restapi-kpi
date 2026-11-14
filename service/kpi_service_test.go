package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"kpi-requirement-generator/models"
)

func TestMain(m *testing.M) {
	log.SetOutput(io.Discard)
	os.Exit(m.Run())
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func validCreateRequest() *models.CreateKPIRequest {
	return &models.CreateKPIRequest{
		Nome:          "KPI Teste",
		IndicadorID:   1,
		TipoMeta:      "MAIOR",
		Periodicidade: "MENSAL",
		Metas: []models.MetaRequest{
			{
				Ano:               2026,
				PeriodoReferencia: "2026-01",
				TipoMetaRealizado: "REAL",
			},
		},
	}
}

func indicadorRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "nome", "descricao", "unidade_medida"}).
		AddRow(1, "Indicador X", nil, nil)
}

func kpiWithIndicadorRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "indicador_id", "nome", "descricao", "tipo_meta", "periodicidade",
		"formula_calculo", "unidade_medida_kpi", "ativo", "data_criacao",
		"status", "tentativas_falha", "ultimo_erro", "data_ultima_tentativa",
		"i_id", "i_nome", "i_descricao", "i_unidade",
	}).AddRow(10, 1, "KPI Teste", nil, "MAIOR", "MENSAL", nil, nil, true, time.Now(),
		"CRIADO", 0, nil, nil,
		1, "Indicador X", nil, nil)
}

// reqsJSON é uma resposta válida do Ollama com 1 requisito técnico e
// 1 não funcional (usada nos testes de geração e persistência).
const reqsJSON = `{"kpi_analisado":{"id":10,"nome":"KPI Teste","tipo_meta":"MAIOR","periodicidade":"MENSAL"},"requisitos_tecnicos":[{"codigo":"REQ-001","titulo":"Titulo","descricao":"Descricao","prioridade":"ALTA","complexidade_estimada":"MEDIA"}],"requisitos_nao_funcionais":[{"codigo":"REQ-002","titulo":"Titulo 2","descricao":"Descricao 2","categoria":"SEGURANCA","prioridade":"MEDIA","complexidade_estimada":"BAIXA"}],"metas_sugeridas":[],"criterios_aceitacao":[]}`

// ---------------------------------------------------------------------------
// T007 — Regras de negócio da transação de criação (RN-01..RN-06)
// ---------------------------------------------------------------------------

func TestCreateKPI_Success(t *testing.T) {
	db, mock := newMockDB(t)
	// Gerador jamais invocado: a criação é desacoplada da IA (FR-001).
	gen := newFakeGenerator("", errors.New("gerador indisponível"))
	svc := NewKPIService(db, gen)

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT id FROM indicador WHERE id = \\?").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectExec("INSERT INTO kpi").WillReturnResult(sqlmock.NewResult(10, 1))
	mock.ExpectExec("INSERT INTO meta").WillReturnResult(sqlmock.NewResult(100, 1))
	mock.ExpectCommit()

	resp, err := svc.CreateKPIWithMetasAndGenerateRequirements(validCreateRequest())
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if !resp.Success {
		t.Errorf("esperava success=true, obteve false")
	}
	if resp.Message != "KPI e metas criados com sucesso" {
		t.Errorf("mensagem inesperada: %q", resp.Message)
	}
	if resp.KPI == nil || resp.KPI.ID != 10 {
		t.Errorf("esperava KPI com ID 10, obteve %+v", resp.KPI)
	}
	if resp.KPI.IndicadorID != 1 || resp.KPI.Nome != "KPI Teste" {
		t.Errorf("campos do KPI divergentes: %+v", resp.KPI)
	}
	if len(resp.Metas) != 1 {
		t.Fatalf("esperava 1 meta, obteve %d", len(resp.Metas))
	}
	if resp.Metas[0].Ano != 2026 || resp.Metas[0].PeriodoReferencia == nil ||
		*resp.Metas[0].PeriodoReferencia != "2026-01" {
		t.Errorf("meta divergente: %+v", resp.Metas[0])
	}
	// FR-001: a criação nunca aciona o gerador de IA.
	select {
	case <-gen.called:
		t.Error("gerador não deveria ser chamado na criação (FR-001)")
	default:
	}
	if resp.KPI.Status != "CRIADO" {
		t.Errorf("esperava status CRIADO, obteve %q", resp.KPI.Status)
	}
}

func TestCreateKPI_IndicadorNaoEncontrado(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator("", errors.New("nunca deve ser chamado"))
	svc := NewKPIService(db, gen)

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT id FROM indicador WHERE id = \\?").
		WillReturnError(sql.ErrNoRows)
	// RN-01: nenhuma escrita — apenas rollback após a falha da validação
	mock.ExpectRollback()

	resp, err := svc.CreateKPIWithMetasAndGenerateRequirements(validCreateRequest())
	if err == nil {
		t.Fatal("esperava erro quando indicador não existe")
	}
	if !strings.Contains(err.Error(), "não encontrado") {
		t.Errorf("mensagem de erro inesperada: %v", err)
	}
	// T045 — erro tipado para o handler distinguir 404 (entrada) de 500
	// (falha de transação) e devolver a mensagem PT-BR ao chamador (FR-003).
	if !errors.Is(err, ErrIndicadorNaoEncontrado) {
		t.Errorf("erro deveria envolver ErrIndicadorNaoEncontrado, obteve: %v", err)
	}
	if resp != nil {
		t.Errorf("esperava resposta nil, obteve %+v", resp)
	}
}

func TestCreateKPI_FalhaInsertKPI_Rollback(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", nil))

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT id FROM indicador WHERE id = \\?").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectExec("INSERT INTO kpi").WillReturnError(errors.New("constraint violation"))
	mock.ExpectRollback()

	resp, err := svc.CreateKPIWithMetasAndGenerateRequirements(validCreateRequest())
	if err == nil {
		t.Fatal("esperava erro na falha do insert do KPI")
	}
	if !strings.Contains(err.Error(), "erro ao inserir KPI") {
		t.Errorf("mensagem de erro inesperada: %v", err)
	}
	if resp != nil {
		t.Errorf("esperava resposta nil, obteve %+v", resp)
	}
}

func TestCreateKPI_FalhaInsertMeta_Rollback(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", nil))

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT id FROM indicador WHERE id = \\?").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectExec("INSERT INTO kpi").WillReturnResult(sqlmock.NewResult(10, 1))
	mock.ExpectExec("INSERT INTO meta").WillReturnError(errors.New("coluna desconhecida"))
	// BL-0001 (corrigido): o `err` da transação recebe a falha do insert e o
	// defer executa o rollback total antes de retornar.
	mock.ExpectRollback()

	resp, err := svc.CreateKPIWithMetasAndGenerateRequirements(validCreateRequest())
	if err == nil {
		t.Fatal("esperava erro na falha do insert da meta")
	}
	if !strings.Contains(err.Error(), "erro ao inserir meta") {
		t.Errorf("mensagem de erro inesperada: %v", err)
	}
	if resp != nil {
		t.Errorf("esperava resposta nil, obteve %+v", resp)
	}
}

// BL-0002 (corrigido): cada meta da resposta reflete o próprio período.
func TestCreateKPI_MultiplasMetas_PeriodosIndependentes(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador indisponível")))

	req := validCreateRequest()
	req.Metas = []models.MetaRequest{
		{Ano: 2026, PeriodoReferencia: "2026-01", TipoMetaRealizado: "REAL"},
		{Ano: 2026, PeriodoReferencia: "2026-07", TipoMetaRealizado: "REAL"},
		{Ano: 2027, PeriodoReferencia: "2027-01", TipoMetaRealizado: "REAL"},
	}

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT id FROM indicador WHERE id = \\?").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectExec("INSERT INTO kpi").WillReturnResult(sqlmock.NewResult(10, 1))
	for range req.Metas {
		mock.ExpectExec("INSERT INTO meta").WillReturnResult(sqlmock.NewResult(100, 1))
	}
	mock.ExpectCommit()

	resp, err := svc.CreateKPIWithMetasAndGenerateRequirements(req)
	if err != nil {
		t.Fatalf("esperava sucesso com 3 metas, obteve erro: %v", err)
	}
	if len(resp.Metas) != len(req.Metas) {
		t.Fatalf("esperava %d metas, obteve %d", len(req.Metas), len(resp.Metas))
	}
	for i, m := range resp.Metas {
		if m.PeriodoReferencia == nil {
			t.Fatalf("meta %d com periodo_referencia nil", i)
		}
		if *m.PeriodoReferencia != req.Metas[i].PeriodoReferencia {
			t.Errorf("meta %d: periodo divergente, esperado %q, obteve %q",
				i, req.Metas[i].PeriodoReferencia, *m.PeriodoReferencia)
		}
	}
}

func TestCreateKPI_FalhaCommit(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", nil))

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT id FROM indicador WHERE id = \\?").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectExec("INSERT INTO kpi").WillReturnResult(sqlmock.NewResult(10, 1))
	mock.ExpectExec("INSERT INTO meta").WillReturnResult(sqlmock.NewResult(100, 1))
	// RN-03: falha no commit propaga erro
	// (database/sql marca a tx como fechada após a tentativa de commit;
	// o rollback deferido vira ErrTxDone e não chega ao driver — sem ExpectRollback)
	mock.ExpectCommit().WillReturnError(errors.New("deadlock"))

	resp, err := svc.CreateKPIWithMetasAndGenerateRequirements(validCreateRequest())
	if err == nil {
		t.Fatal("esperava erro quando o commit falha")
	}
	if !strings.Contains(err.Error(), "erro ao commitar") {
		t.Errorf("mensagem de erro inesperada: %v", err)
	}
	if resp != nil {
		t.Errorf("esperava resposta nil, obteve %+v", resp)
	}
}

func TestCreateKPI_NaoBloqueiaPorOllama(t *testing.T) {
	db, mock := newMockDB(t)
	// RN-05a: o gerador bloqueia; a resposta deve sair mesmo assim
	gen := newBlockingFakeGenerator()
	gen.err = errors.New("bloqueado até o teste liberar")
	svc := NewKPIService(db, gen)
	t.Cleanup(gen.releaseGenerator)

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT id FROM indicador WHERE id = \\?").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectExec("INSERT INTO kpi").WillReturnResult(sqlmock.NewResult(10, 1))
	mock.ExpectExec("INSERT INTO meta").WillReturnResult(sqlmock.NewResult(100, 1))
	mock.ExpectCommit()

	type result struct {
		resp *models.CompleteKPIResponse
		err  error
	}
	done := make(chan result, 1)
	go func() {
		resp, err := svc.CreateKPIWithMetasAndGenerateRequirements(validCreateRequest())
		done <- result{resp, err}
	}()

	select {
	case r := <-done:
		if r.err != nil {
			t.Fatalf("esperava sucesso sem esperar o Ollama, obteve erro: %v", r.err)
		}
		if r.resp == nil || !r.resp.Success {
			t.Fatalf("resposta de sucesso esperada, obteve %+v", r.resp)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("criação bloqueou esperando o gerador (RN-05 violada)")
	}

	// FR-001: o gerador jamais é invocado no caminho de criação.
	select {
	case <-gen.called:
		t.Error("gerador não deveria ser chamado na criação (FR-001)")
	default:
	}
}

func TestCreateKPI_SemMetas(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("ok")))

	req := validCreateRequest()
	req.Metas = nil

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT id FROM indicador WHERE id = \\?").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectExec("INSERT INTO kpi").WillReturnResult(sqlmock.NewResult(10, 1))
	// sem ExpectExec de meta
	mock.ExpectCommit()

	resp, err := svc.CreateKPIWithMetasAndGenerateRequirements(req)
	if err != nil {
		t.Fatalf("esperava sucesso sem metas, obteve erro: %v", err)
	}
	if len(resp.Metas) != 0 {
		t.Errorf("esperava 0 metas, obteve %d", len(resp.Metas))
	}
}

func TestCreateKPI_OpcionaisNulos(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("ok")))

	req := validCreateRequest()
	// Descricao, FormulaCalculo e UnidadeMedidaKPI permanecem nil;
	// meta sem valores numéricos/percentuais/observação
	req.Metas[0].ValorMetaNumerica = nil
	req.Metas[0].ValorMetaPercentual = nil
	req.Metas[0].Observacao = nil

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT id FROM indicador WHERE id = \\?").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectExec("INSERT INTO kpi").WillReturnResult(sqlmock.NewResult(10, 1))
	mock.ExpectExec("INSERT INTO meta").WillReturnResult(sqlmock.NewResult(100, 1))
	mock.ExpectCommit()

	resp, err := svc.CreateKPIWithMetasAndGenerateRequirements(req)
	if err != nil {
		t.Fatalf("esperava sucesso com opcionais nulos, obteve erro: %v", err)
	}
	if !resp.Success {
		t.Errorf("esperava success=true")
	}
	if resp.KPI.Descricao != nil {
		t.Errorf("esperava descricao nil, obteve %v", *resp.KPI.Descricao)
	}
	if resp.Metas[0].ValorMetaNumerica != nil {
		t.Errorf("esperava valor_meta_numerica nil")
	}
}

func TestCreateKPI_FalhaRelectIndicador_Sucesso(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("ok")))

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT id FROM indicador WHERE id = \\?").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectExec("INSERT INTO kpi").WillReturnResult(sqlmock.NewResult(10, 1))
	mock.ExpectExec("INSERT INTO meta").WillReturnResult(sqlmock.NewResult(100, 1))
	mock.ExpectCommit()
	// FR-001: sem relect de indicador — a criação não consulta mais o
	// indicador após o commit (o caminho antigo de geração foi removido).

	resp, err := svc.CreateKPIWithMetasAndGenerateRequirements(validCreateRequest())
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if !resp.Success {
		t.Errorf("esperava success=true")
	}
	if resp.KPI == nil || resp.KPI.ID != 10 || resp.KPI.Status != "CRIADO" {
		t.Errorf("KPI deveria ser retornado em CRIADO: %+v", resp.KPI)
	}
}

// ---------------------------------------------------------------------------
// T008 — Parse da resposta e geração para KPI existente (RN-07, RN-11)
// ---------------------------------------------------------------------------

func TestParseRequirementsResponse_ExtraidoDeTexto(t *testing.T) {
	svc := &KPIService{}
	body := "Texto antes {\"kpi_analisado\":{\"id\":1,\"nome\":\"N\",\"tipo_meta\":\"T\",\"periodicidade\":\"P\"},\"requisitos_tecnicos\":[],\"requisitos_nao_funcionais\":[],\"metas_sugeridas\":[],\"criterios_aceitacao\":[]} texto depois"

	reqs, err := svc.parseRequirementsResponse(body)
	if err != nil {
		t.Fatalf("esperava extrair JSON do texto, obteve erro: %v", err)
	}
	if reqs.KPIAnalisado.ID != 1 || reqs.KPIAnalisado.Nome != "N" {
		t.Errorf("JSON extraído divergente: %+v", reqs.KPIAnalisado)
	}
}

func TestParseRequirementsResponse_SemJSON(t *testing.T) {
	svc := &KPIService{}
	_, err := svc.parseRequirementsResponse("resposta sem chaves")
	if err == nil {
		t.Fatal("esperava erro quando não há JSON")
	}
	if !strings.Contains(err.Error(), "não contém JSON válido") {
		t.Errorf("mensagem de erro inesperada: %v", err)
	}
}

func TestParseRequirementsResponse_Invalido(t *testing.T) {
	svc := &KPIService{}
	_, err := svc.parseRequirementsResponse("{isso não é json válido}")
	if err == nil {
		t.Fatal("esperava erro de decodificação")
	}
	if !strings.Contains(err.Error(), "erro ao decodificar JSON") {
		t.Errorf("mensagem de erro inesperada: %v", err)
	}
}

func TestGenerateForExisting_Success(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator(reqsJSON, nil)
	svc := NewKPIService(db, gen)

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
	// FR-016: substituição do conjunto + transição de status em um tx só
	expectTransicaoSucesso(mock)

	reqs, err := svc.GenerateRequirementsForExistingKPI(10)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if len(reqs.RequisitosTecnicos) != 1 || reqs.RequisitosTecnicos[0].Codigo != "REQ-001" {
		t.Errorf("requisitos técnicos divergentes: %+v", reqs.RequisitosTecnicos)
	}
	if len(reqs.RequisitosNaoFuncionais) != 1 {
		t.Errorf("esperava 1 requisito não funcional, obteve %d", len(reqs.RequisitosNaoFuncionais))
	}
}

func TestGenerateForExisting_KPINaoEncontrado(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator(reqsJSON, nil))

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnError(sql.ErrNoRows)

	_, err := svc.GenerateRequirementsForExistingKPI(999)
	if err == nil {
		t.Fatal("esperava erro para KPI inexistente")
	}
	if !strings.Contains(err.Error(), "KPI não encontrado") {
		t.Errorf("mensagem de erro inesperada: %v", err)
	}
}

func TestGenerateForExisting_FalhaGeracao(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("ollama fora do ar")))

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
	// FR-006/FR-018: a falha transiciona para FALHA na mesma transação
	expectTransicaoFalha(mock)

	_, err := svc.GenerateRequirementsForExistingKPI(10)
	if err == nil {
		t.Fatal("esperava erro quando o gerador falha")
	}
	if !strings.Contains(err.Error(), "erro ao chamar Ollama") {
		t.Errorf("mensagem de erro inesperada: %v", err)
	}
}

func TestGenerateForExisting_FalhaSave(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator(reqsJSON, nil))

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM requisito_kpi WHERE kpi_id = \\?").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO requisito_kpi").WillReturnError(errors.New("constraint"))
	mock.ExpectRollback()

	_, err := svc.GenerateRequirementsForExistingKPI(10)
	if err == nil {
		t.Fatal("esperava erro quando a persistência falha")
	}
	if !strings.Contains(err.Error(), "erro ao salvar requisitos") {
		t.Errorf("mensagem de erro inesperada: %v", err)
	}
}

// ---------------------------------------------------------------------------
// T009 — Persistência de requisitos (RN-08, RN-09)
// ---------------------------------------------------------------------------

func TestSaveGeneratedRequirements_Success(t *testing.T) {
	db, mock := newMockDB(t)
	svc := &KPIService{db: db}

	reqs, err := svc.parseRequirementsResponse(reqsJSON)
	if err != nil {
		t.Fatalf("setup inválido: %v", err)
	}

	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO requisito_kpi").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery("SELECT id FROM categoria_nao_funcional").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
	mock.ExpectExec("INSERT INTO requisito_kpi").WillReturnResult(sqlmock.NewResult(2, 1))
	mock.ExpectCommit()
	// sem ExpectRollback pós-commit (ErrTxDone no driver)

	tx, err := db.Conn.Begin()
	if err != nil {
		t.Fatalf("falha ao iniciar tx: %v", err)
	}
	if err := svc.saveGeneratedRequirements(tx, 10, reqs); err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("falha ao commitar: %v", err)
	}
}

func TestSaveGeneratedRequirements_FalhaExec(t *testing.T) {
	db, mock := newMockDB(t)
	svc := &KPIService{db: db}

	reqs, err := svc.parseRequirementsResponse(reqsJSON)
	if err != nil {
		t.Fatalf("setup inválido: %v", err)
	}

	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO requisito_kpi").WillReturnError(errors.New("coluna inválida"))
	mock.ExpectRollback()

	tx, err := db.Conn.Begin()
	if err != nil {
		t.Fatalf("falha ao iniciar tx: %v", err)
	}
	err = svc.saveGeneratedRequirements(tx, 10, reqs)
	if err == nil {
		t.Fatal("esperava erro na falha do insert")
	}
	_ = tx.Rollback() // falhou antes do commit — rollback pós-erro
	// RN-08: erro identifica o requisito pelo código
	if !strings.Contains(err.Error(), "REQ-001") {
		t.Errorf("erro deveria citar o código do requisito: %v", err)
	}
}

func TestSaveGeneratedRequirements_CategoriaAusente(t *testing.T) {
	db, mock := newMockDB(t)
	svc := &KPIService{db: db}

	reqs, err := svc.parseRequirementsResponse(reqsJSON)
	if err != nil {
		t.Fatalf("setup inválido: %v", err)
	}

	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO requisito_kpi").WillReturnResult(sqlmock.NewResult(1, 1))
	// RN-09: categoria inexistente → categoria_nao_funcional_id nulo, grava mesmo assim
	mock.ExpectQuery("SELECT id FROM categoria_nao_funcional").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectExec("INSERT INTO requisito_kpi").WillReturnResult(sqlmock.NewResult(2, 1))
	mock.ExpectCommit()
	// sem ExpectRollback pós-commit (ErrTxDone no driver)

	// A transação é de quem chama (FR-016): o helper só insere nela.
	tx, err := db.Conn.Begin()
	if err != nil {
		t.Fatalf("falha ao iniciar tx: %v", err)
	}
	if err := svc.saveGeneratedRequirements(tx, 10, reqs); err != nil {
		t.Fatalf("esperava sucesso com categoria ausente, obteve erro: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("falha ao commitar: %v", err)
	}
}

func TestSaveGeneratedRequirements_FalhaCategoria(t *testing.T) {
	db, mock := newMockDB(t)
	svc := &KPIService{db: db}

	reqs, err := svc.parseRequirementsResponse(reqsJSON)
	if err != nil {
		t.Fatalf("setup inválido: %v", err)
	}

	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO requisito_kpi").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery("SELECT id FROM categoria_nao_funcional").
		WillReturnError(errors.New("conexão perdida"))
	mock.ExpectRollback()

	tx, err := db.Conn.Begin()
	if err != nil {
		t.Fatalf("falha ao iniciar tx: %v", err)
	}
	err = svc.saveGeneratedRequirements(tx, 10, reqs)
	if err == nil {
		t.Fatal("esperava erro na falha da busca de categoria")
	}
	if !strings.Contains(err.Error(), "erro ao buscar categoria") {
		t.Errorf("mensagem de erro inesperada: %v", err)
	}
	_ = tx.Rollback() // falhou antes do commit — rollback pós-erro
}

// ---------------------------------------------------------------------------
// T010 — Consultas de leitura (RN-10, RN-12)
// ---------------------------------------------------------------------------

func TestGetAllKPIs_Success(t *testing.T) {
	db, mock := newMockDB(t)
	svc := &KPIService{db: db}

	mock.ExpectQuery("WHERE ativo = TRUE").WillReturnRows(
		sqlmock.NewRows([]string{"id", "nome", "descricao", "indicador_id", "tipo_meta", "periodicidade", "data_criacao", "status", "ultimo_erro"}).
			AddRow(2, "KPI B", nil, 1, "MAIOR", "MENSAL", time.Now(), "CRIADO", nil).
			AddRow(1, "KPI A", nil, 1, "MENOR", "ANUAL", time.Now(), "FALHA", "Falha ao gerar requisitos: timeout"),
	)

	kpis, err := svc.GetAllKPIs()
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	// RN-10: apenas ativos, ordenados (mock preserva ordem das linhas)
	if len(kpis) != 2 {
		t.Fatalf("esperava 2 KPIs, obteve %d", len(kpis))
	}
	if kpis[0].Nome != "KPI B" || kpis[1].Nome != "KPI A" {
		t.Errorf("ordem dos KPIs divergente: %+v", kpis)
	}
}

func TestGetAllKPIs_FalhaQuery(t *testing.T) {
	db, mock := newMockDB(t)
	svc := &KPIService{db: db}

	mock.ExpectQuery("WHERE ativo = TRUE").WillReturnError(errors.New("banco indisponível"))

	_, err := svc.GetAllKPIs()
	if err == nil {
		t.Fatal("esperava erro quando a query falha")
	}
}

// RN-14: falha de driver no meio do resultset não pode virar listagem parcial
// silenciosa (rows.Err() deve ser propagado).
func TestGetAllKPIs_FalhaIteracao(t *testing.T) {
	db, mock := newMockDB(t)
	svc := &KPIService{db: db}

	rows := sqlmock.NewRows([]string{"id", "nome", "descricao", "indicador_id", "tipo_meta", "periodicidade", "data_criacao", "status", "ultimo_erro"}).
		AddRow(2, "KPI B", nil, 1, "MAIOR", "MENSAL", time.Now(), "CRIADO", nil).
		AddRow(1, "KPI A", nil, 1, "MENOR", "ANUAL", time.Now(), "FALHA", "Falha ao gerar requisitos: timeout")
	rows.RowError(1, errors.New("conexão perdida no meio do resultset"))
	mock.ExpectQuery("WHERE ativo = TRUE").WillReturnRows(rows)

	kpis, err := svc.GetAllKPIs()
	if err == nil {
		t.Fatal("esperava erro quando a iteração falha (rows.Err)")
	}
	if kpis != nil {
		t.Errorf("não deveria devolver listagem parcial: %+v", kpis)
	}
}

func TestGetKPIWithMetas_Success(t *testing.T) {
	db, mock := newMockDB(t)
	svc := &KPIService{db: db}

	mock.ExpectQuery("WHERE id = \\? AND ativo = TRUE").WillReturnRows(
		sqlmock.NewRows([]string{
			"id", "indicador_id", "nome", "descricao", "tipo_meta", "periodicidade",
			"formula_calculo", "unidade_medida_kpi", "ativo", "data_criacao",
			"status", "tentativas_falha", "ultimo_erro", "data_ultima_tentativa",
		}).AddRow(10, 1, "KPI Teste", nil, "MAIOR", "MENSAL", nil, nil, true, time.Now(),
			"CRIADO", 0, nil, nil),
	)
	mock.ExpectQuery("FROM meta").WillReturnRows(
		sqlmock.NewRows([]string{
			"id", "kpi_id", "ano", "periodo_referencia", "valor_meta_numerica",
			"valor_meta_percentual", "valor_meta_min", "valor_meta_max",
			"tipo_meta_realizado", "observacao",
		}).AddRow(100, 10, 2026, "2026-01", 42.0, nil, nil, nil, "REAL", nil),
	)

	kpi, metas, err := svc.GetKPIWithMetas(10)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if kpi.ID != 10 || kpi.Nome != "KPI Teste" {
		t.Errorf("KPI divergente: %+v", kpi)
	}
	if len(metas) != 1 || metas[0].ValorMetaNumerica == nil || *metas[0].ValorMetaNumerica != 42.0 {
		t.Errorf("metas divergentes: %+v", metas)
	}
}

func TestGetKPIWithMetas_NaoEncontrado(t *testing.T) {
	db, mock := newMockDB(t)
	svc := &KPIService{db: db}

	mock.ExpectQuery("WHERE id = \\? AND ativo = TRUE").WillReturnError(sql.ErrNoRows)

	_, _, err := svc.GetKPIWithMetas(999)
	if err != sql.ErrNoRows {
		t.Fatalf("esperava sql.ErrNoRows, obteve: %v", err)
	}
}

func TestConvertToMetaResponses(t *testing.T) {
	periodo := "2026-01"
	num := 42.5
	pct := 10.0
	min := 1.0
	max := 50.0
	obs := "observação"

	metas := []models.Meta{
		{
			ID: 1, KPIID: 10, Ano: 2026,
			PeriodoReferencia:   &periodo,
			ValorMetaNumerica:   &num,
			ValorMetaPercentual: &pct,
			ValorMetaMin:        &min,
			ValorMetaMax:        &max,
			TipoMetaRealizado:   "REAL",
			Observacao:          &obs,
		},
		{ID: 2, KPIID: 10, Ano: 2027, TipoMetaRealizado: "META"},
	}

	responses := convertToMetaResponses(metas)
	if len(responses) != 2 {
		t.Fatalf("esperava 2 respostas, obteve %d", len(responses))
	}
	if responses[0].ID != 1 || responses[0].PeriodoReferencia == nil ||
		*responses[0].PeriodoReferencia != "2026-01" {
		t.Errorf("primeira resposta divergente: %+v", responses[0])
	}
	if responses[0].ValorMetaNumerica == nil || *responses[0].ValorMetaNumerica != 42.5 {
		t.Errorf("valor numérico divergente: %+v", responses[0])
	}
	// RN-12: campos nulos preservados como nil
	if responses[1].PeriodoReferencia != nil || responses[1].ValorMetaNumerica != nil {
		t.Errorf("campos opcionais deveriam ser nil: %+v", responses[1])
	}
	if responses[1].TipoMetaRealizado != "META" {
		t.Errorf("tipo_meta_realizado divergente: %+v", responses[1])
	}
}

// Garante que a resposta do fake serializa como esperado nos testes de handler.
func TestReqsJSONValido(t *testing.T) {
	var reqs models.GeneratedRequirements
	if err := json.Unmarshal([]byte(reqsJSON), &reqs); err != nil {
		t.Fatalf("constante reqsJSON inválida: %v", err)
	}
}

// ---------------------------------------------------------------------------
// T012 — US1: criação desacoplada do Ollama (FR-001, SC-001/SC-002)
// ---------------------------------------------------------------------------

// explodeGenerator falha o teste se invocado — a criação NUNCA pode tocar no
// gerador de IA (FR-001).
type explodeGenerator struct{ t *testing.T }

func (g *explodeGenerator) GenerateRequirements(context.Context, string) (string, error) {
	g.t.Error("gerador não deveria ser chamado durante a criação de KPI (FR-001)")
	return "", errors.New("não deveria ser chamado")
}

func TestCreateKPI_NuncaInvocaGerador_RetornaStatusCriado(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, &explodeGenerator{t: t})

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT id FROM indicador WHERE id = \\?").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectExec("INSERT INTO kpi").WillReturnResult(sqlmock.NewResult(10, 1))
	mock.ExpectExec("INSERT INTO meta").WillReturnResult(sqlmock.NewResult(100, 1))
	mock.ExpectCommit()

	inicio := time.Now()
	resp, err := svc.CreateKPIWithMetasAndGenerateRequirements(validCreateRequest())
	decorrido := time.Since(inicio)

	if err != nil {
		t.Fatalf("esperava sucesso mesmo com gerador indisponível, obteve erro: %v", err)
	}
	// SC-001: resposta em menos de 2 s (não pode aguardar o Ollama).
	if decorrido >= 2*time.Second {
		t.Errorf("criação demorou %v — deveria responder em menos de 2 s (SC-001)", decorrido)
	}
	// FR-001: registro nasce em CRIADO; SC-002: sem interação com o Ollama.
	if resp.KPI == nil {
		t.Fatal("esperava KPI na resposta")
	}
	if resp.KPI.Status != "CRIADO" {
		t.Errorf("esperava status CRIADO na criação, obteve %q (FR-001)", resp.KPI.Status)
	}
}

// ---------------------------------------------------------------------------
// T037 — Atomicidade KPI+METAS numa única transação (FR-003, FR-008,
// SC-006/SC-007): commit conjunto ou rollback total (zero linhas) — sem
// acoplamento com IA e com propagação de erro em PT-BR.
// ---------------------------------------------------------------------------

func TestCreateKPI_TransacaoUnica_KPIMetasAtomicas(t *testing.T) {
	t.Run("sucesso: KPI e todas as metas commitam na mesma transação sem tocar no gerador", func(t *testing.T) {
		db, mock := newMockDB(t)
		svc := NewKPIService(db, &explodeGenerator{t: t}) // FR-001: IA proibida

		req := validCreateRequest()
		req.Metas = []models.MetaRequest{
			{Ano: 2026, PeriodoReferencia: "2026-01", TipoMetaRealizado: "REAL"},
			{Ano: 2026, PeriodoReferencia: "2026-07", TipoMetaRealizado: "REAL"},
			{Ano: 2027, PeriodoReferencia: "2027-01", TipoMetaRealizado: "REAL"},
		}

		// Uma única transação cobre validação + KPI + as 3 metas.
		mock.ExpectBegin()
		mock.ExpectQuery("SELECT id FROM indicador WHERE id = \\?").
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
		mock.ExpectExec("INSERT INTO kpi").WillReturnResult(sqlmock.NewResult(10, 1))
		for range req.Metas {
			mock.ExpectExec("INSERT INTO meta").WillReturnResult(sqlmock.NewResult(100, 1))
		}
		mock.ExpectCommit() // único commit — SC-006

		resp, err := svc.CreateKPIWithMetasAndGenerateRequirements(req)
		if err != nil {
			t.Fatalf("esperava sucesso, obteve: %v", err)
		}
		if resp == nil || len(resp.Metas) != 3 {
			t.Fatalf("esperava resposta com 3 metas, obteve %+v", resp)
		}
		// ExpectationsWereMet no cleanup do newMockDB prova que não houve
		// Begin/Commit extras (nada fora da transação única).
	})

	t.Run("erro no meio da transação: reverte KPI e metas (zero linhas) e propaga PT-BR", func(t *testing.T) {
		db, mock := newMockDB(t)
		svc := NewKPIService(db, &explodeGenerator{t: t})

		req := validCreateRequest()
		req.Metas = []models.MetaRequest{
			{Ano: 2026, PeriodoReferencia: "2026-01", TipoMetaRealizado: "REAL"},
			{Ano: 2026, PeriodoReferencia: "2026-07", TipoMetaRealizado: "REAL"},
		}

		mock.ExpectBegin()
		mock.ExpectQuery("SELECT id FROM indicador WHERE id = \\?").
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
		mock.ExpectExec("INSERT INTO kpi").WillReturnResult(sqlmock.NewResult(10, 1))
		mock.ExpectExec("INSERT INTO meta").WillReturnResult(sqlmock.NewResult(100, 1))
		// 2ª meta falha no meio do caminho: KPI e 1ª meta já escritas na tx.
		mock.ExpectExec("INSERT INTO meta").WillReturnError(errors.New("constraint FK"))
		mock.ExpectRollback() // rollback total — SC-007 (zero linhas efetivadas)

		resp, err := svc.CreateKPIWithMetasAndGenerateRequirements(req)
		if err == nil {
			t.Fatal("esperava erro propagado quando a 2ª meta falha")
		}
		if !strings.Contains(err.Error(), "erro ao inserir meta") {
			t.Errorf("erro deveria ser PT-BR e identificar a falha da meta: %v", err)
		}
		if resp != nil {
			t.Errorf("com rollback não pode haver resposta de sucesso, obteve %+v", resp)
		}
		// ExpectationsWereMet: se o código fizesse Commit após a falha,
		// o mock falharia (não há ExpectCommit registrado).
	})
}

// ---------------------------------------------------------------------------
// GetRequisitosByKPI (T046 — requisitos_gerados nas consultas, SC-009)
// ---------------------------------------------------------------------------

func TestGetRequisitosByKPI_SeparaTiposERetornaConjunto(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("não usado")))

	mock.ExpectQuery(`(?s)FROM requisito_kpi.*LEFT JOIN categoria_nao_funcional`).
		WillReturnRows(sqlmock.NewRows([]string{
			"tipo_requisito_id", "codigo", "titulo", "descricao",
			"categoria", "prioridade", "complexidade_estimada",
		}).
			AddRow(1, "REQ-001", "Titulo T", "Descricao T", nil, "ALTA", "MEDIA").
			AddRow(1, "REQ-003", "Titulo T3", "Descricao T3", nil, "BAIXA", "ALTA").
			AddRow(2, "REQ-NF-001", "Titulo NF", "Descricao NF", "SEGURANCA", "MEDIA", "BAIXA"))

	reqs, err := svc.GetRequisitosByKPI(10)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if reqs == nil {
		t.Fatal("esperava conjunto de requisitos, obteve nil")
	}
	if len(reqs.RequisitosTecnicos) != 2 {
		t.Errorf("esperava 2 técnicos, obteve %d", len(reqs.RequisitosTecnicos))
	}
	if reqs.RequisitosTecnicos[0].Codigo != "REQ-001" ||
		reqs.RequisitosTecnicos[0].Prioridade != "ALTA" ||
		reqs.RequisitosTecnicos[0].ComplexidadeEstimada != "MEDIA" {
		t.Errorf("técnico divergente: %+v", reqs.RequisitosTecnicos[0])
	}
	if len(reqs.RequisitosNaoFuncionais) != 1 {
		t.Fatalf("esperava 1 não funcional, obteve %d", len(reqs.RequisitosNaoFuncionais))
	}
	nf := reqs.RequisitosNaoFuncionais[0]
	if nf.Codigo != "REQ-NF-001" || nf.Categoria != "SEGURANCA" {
		t.Errorf("não funcional divergente: %+v", nf)
	}
	// metas/critérios não são persistidos — conjuntos vazios serializam
	// omitidos (omitempty) em vez de null (T046)
	out, err := json.Marshal(reqs)
	if err != nil {
		t.Fatalf("marshal falhou: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(out, &payload); err != nil {
		t.Fatalf("reparse falhou: %v", err)
	}
	if _, ok := payload["metas_sugeridas"]; ok {
		t.Errorf("metas_sugeridas não persistido não deveria aparecer: %s", out)
	}
}

func TestGetRequisitosByKPI_SemRequisitos_RetornaNil(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("não usado")))

	mock.ExpectQuery("FROM requisito_kpi").
		WillReturnRows(sqlmock.NewRows([]string{
			"tipo_requisito_id", "codigo", "titulo", "descricao",
			"categoria", "prioridade", "complexidade_estimada",
		}))

	reqs, err := svc.GetRequisitosByKPI(10)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if reqs != nil {
		t.Errorf("KPI nunca processado deveria retornar nil (campo omitido), obteve %+v", reqs)
	}
}

func TestGetRequisitosByKPI_FalhaQuery(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("não usado")))

	mock.ExpectQuery("FROM requisito_kpi").WillReturnError(errors.New("banco indisponível"))

	if _, err := svc.GetRequisitosByKPI(10); err == nil {
		t.Fatal("esperava erro na falha da query")
	}
}
