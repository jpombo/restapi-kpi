package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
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
		Objetivo:      "Reduzir falhas de entrega",
	}
}

func indicadorRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "nome", "descricao", "unidade_medida"}).
		AddRow(1, "Indicador X", nil, nil)
}

func kpiWithIndicadorRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "indicador_id", "nome", "descricao", "objetivo", "ativo",
		"data_criacao", "status", "tentativas_falha", "ultimo_erro",
		"data_ultima_tentativa",
		"i_id", "i_nome", "i_descricao", "i_unidade",
	}).AddRow(10, 1, "KPI Teste", nil, "Reduzir falhas de entrega", true, time.Now(),
		"CRIADO", 0, nil, nil,
		1, "Indicador X", nil, nil)
}

// reqsJSON é uma resposta válida do Ollama com 1 requisito técnico e
// 1 não funcional (usada nos testes de geração e persistência).
// `kpi_analisado` foi removido do shape (FR-016/T039).
const reqsJSON = `{"requisitos_tecnicos":[{"codigo":"REQ-001","titulo":"Titulo","descricao":"Descricao","prioridade":"ALTA","complexidade_estimada":"MEDIA"}],"requisitos_nao_funcionais":[{"codigo":"REQ-002","titulo":"Titulo 2","descricao":"Descricao 2","categoria":"SEGURANCA","prioridade":"MEDIA","complexidade_estimada":"BAIXA"}],"metas_sugeridas":[],"criterios_aceitacao":[]}`

// metasJSON é uma resposta válida do Ollama para a etapa de metas com
// 1 meta (FR-006; shape exigido pelo parseMetasResponse — sem `ano`).
const metasJSON = `{"metas_sugeridas":[{"periodo_referencia":"2026-01","valor_meta_numerica":10,"valor_meta_percentual":null,"valor_meta_min":null,"valor_meta_max":null,"tipo_meta_realizado":"META","observacao":"Reduzir falhas"}]}`

// ---------------------------------------------------------------------------
// T007 — Regras de negócio da transação de criação (RN-01..RN-06)
// ---------------------------------------------------------------------------

func TestCreateKPI_Success(t *testing.T) {
	db, mock := newMockDB(t)
	// Gerador jamais invocado: a criação é desacoplada da IA (FR-001).
	gen := newFakeGenerator("", errors.New("gerador indisponível"))
	svc := NewKPIService(db, gen)

	// KPI + 2 trabalhos na MESMA transação (FR-004/FR-005; T014).
	expectCriacaoEnfileirandoDoisTrabalhos(mock)

	resp, err := svc.CreateKPIWithMetasAndGenerateRequirements(validCreateRequest())
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if resp.ID != 10 {
		t.Errorf("esperava ID 10, obteve %+v", resp)
	}
	if resp.Nome != "KPI Teste" {
		t.Errorf("nome divergente: %q", resp.Nome)
	}
	// FR-001: a criação nunca aciona o gerador de IA.
	select {
	case <-gen.called:
		t.Error("gerador não deveria ser chamado na criação (FR-001)")
	default:
	}
	if resp.Status != models.StatusCriado {
		t.Errorf("esperava status CRIADO, obteve %q (FR-001)", resp.Status)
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

// BL-0002 (corrigido): cada meta da resposta reflete o próprio período.
func TestCreateKPI_FalhaCommit(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", nil))

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT id FROM indicador WHERE id = \\?").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectExec("INSERT INTO kpi").WillReturnResult(sqlmock.NewResult(10, 1))
	// Os 2 trabalhos entram na mesma transação antes do commit (R17).
	mock.ExpectExec("INSERT INTO trabalho_geracao").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO trabalho_geracao").
		WillReturnResult(sqlmock.NewResult(2, 1))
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

	// KPI + 2 trabalhos na mesma transação (a criação não espera o Ollama).
	expectCriacaoEnfileirandoDoisTrabalhos(mock)

	type result struct {
		resp *models.CreateKPIResponse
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
		if r.resp == nil || r.resp.ID != 10 {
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

	// A criação não grava `meta` (FR-001): apenas KPI + 2 trabalhos.
	expectCriacaoEnfileirandoDoisTrabalhos(mock)

	resp, err := svc.CreateKPIWithMetasAndGenerateRequirements(req)
	if err != nil {
		t.Fatalf("esperava sucesso sem metas, obteve erro: %v", err)
	}
	if resp.Status != models.StatusCriado {
		t.Errorf("esperava status CRIADO na criação, obteve %q", resp.Status)
	}
}

func TestCreateKPI_OpcionaisNulos(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("ok")))

	req := validCreateRequest()
	// Descricao permanece nula (campo opcional da criação)

	expectCriacaoEnfileirandoDoisTrabalhos(mock)

	resp, err := svc.CreateKPIWithMetasAndGenerateRequirements(req)
	if err != nil {
		t.Fatalf("esperava sucesso com opcionais nulos, obteve erro: %v", err)
	}
	if resp.Descricao != nil {
		t.Errorf("esperava descricao nil, obteve %v", *resp.Descricao)
	}
	if resp.ID != 10 {
		t.Errorf("esperava ID 10, obteve %+v", resp)
	}
}

func TestCreateKPI_FalhaRelectIndicador_Sucesso(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("ok")))

	// FR-001: sem relect de indicador — a criação não consulta mais o
	// indicador após o commit (o caminho antigo de geração foi removido).
	expectCriacaoEnfileirandoDoisTrabalhos(mock)

	resp, err := svc.CreateKPIWithMetasAndGenerateRequirements(validCreateRequest())
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if resp == nil || resp.ID != 10 || resp.Status != models.StatusCriado {
		t.Errorf("KPI deveria ser retornado em CRIADO: %+v", resp)
	}
}

// ---------------------------------------------------------------------------
// T008 — Parse da resposta e geração para KPI existente (RN-07, RN-11)
// ---------------------------------------------------------------------------

func TestParseRequirementsResponse_ExtraidoDeTexto(t *testing.T) {
	svc := &KPIService{}
	body := "Texto antes {\"requisitos_tecnicos\":[{\"codigo\":\"REQ-001\",\"titulo\":\"T\",\"descricao\":\"D\",\"prioridade\":\"ALTA\",\"complexidade_estimada\":\"MEDIA\"}],\"requisitos_nao_funcionais\":[],\"metas_sugeridas\":[],\"criterios_aceitacao\":[]} texto depois"

	reqs, err := svc.parseRequirementsResponse(body)
	if err != nil {
		t.Fatalf("esperava extrair JSON do texto, obteve erro: %v", err)
	}
	if len(reqs.RequisitosTecnicos) != 1 || reqs.RequisitosTecnicos[0].Codigo != "REQ-001" {
		t.Errorf("JSON extraído divergente: %+v", reqs.RequisitosTecnicos)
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

// ---------------------------------------------------------------------------
// T010 — Consultas de leitura (RN-10, RN-12)
// ---------------------------------------------------------------------------

func TestGetAllKPIs_Success(t *testing.T) {
	db, mock := newMockDB(t)
	svc := &KPIService{db: db}

	mock.ExpectQuery("WHERE ativo = TRUE").WillReturnRows(
		sqlmock.NewRows([]string{"id", "nome", "descricao", "objetivo", "indicador_id", "data_criacao", "status", "ultimo_erro"}).
			AddRow(2, "KPI B", nil, "Reduzir atrasos", 1, time.Now(), "CRIADO", nil).
			AddRow(1, "KPI A", nil, "Aumentar satisfação", 1, time.Now(), "Falha Requisitos", "Falha ao gerar requisitos: timeout"),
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
	// FR-018/T040: o objetivo acompanha cada item da lista.
	if kpis[0].Objetivo != "Reduzir atrasos" || kpis[1].Objetivo != "Aumentar satisfação" {
		t.Errorf("objetivo divergente na lista: %+v", kpis)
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

	rows := sqlmock.NewRows([]string{"id", "nome", "descricao", "objetivo", "indicador_id", "data_criacao", "status", "ultimo_erro"}).
		AddRow(2, "KPI B", nil, "Reduzir atrasos", 1, time.Now(), "CRIADO", nil).
		AddRow(1, "KPI A", nil, "Aumentar satisfação", 1, time.Now(), "Falha Requisitos", "Falha ao gerar requisitos: timeout")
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

func (g *explodeGenerator) GenerateGoals(context.Context, string) (string, error) {
	g.t.Error("gerador de metas não deveria ser chamado durante a criação de KPI (FR-001)")
	return "", errors.New("não deveria ser chamado")
}

func (g *explodeGenerator) GenerateTasks(context.Context, string) (string, error) {
	g.t.Error("gerador de tarefas não deveria ser chamado durante a criação de KPI (FR-001)")
	return "", errors.New("não deveria ser chamado")
}

func TestCreateKPI_NuncaInvocaGerador_RetornaStatusCriado(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, &explodeGenerator{t: t})

	expectCriacaoEnfileirandoDoisTrabalhos(mock)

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
	if resp == nil {
		t.Fatal("esperava resposta na criação")
	}
	if resp.Status != models.StatusCriado {
		t.Errorf("esperava status CRIADO na criação, obteve %q (FR-001)", resp.Status)
	}
}

// ---------------------------------------------------------------------------
// GetRequisitosByKPI (T046 — requisitos_gerados nas consultas, SC-009)
// ---------------------------------------------------------------------------

func TestGetRequisitosByKPI_SeparaTiposERetornaConjunto(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("não usado")))

	mock.ExpectQuery(`(?s)SELECT r\.tipo_requisito, r\.codigo, r\.titulo, r\.descricao,\s+r\.categoria, r\.prioridade, r\.complexidade_estimada\s+FROM requisito_kpi r WHERE r\.kpi_id = \?`).
		WillReturnRows(sqlmock.NewRows([]string{
			"tipo_requisito", "codigo", "titulo", "descricao",
			"categoria", "prioridade", "complexidade_estimada",
		}).
			AddRow("TECNICO", "REQ-001", "Titulo T", "Descricao T", nil, "ALTA", "MEDIA").
			AddRow("TECNICO", "REQ-003", "Titulo T3", "Descricao T3", nil, "BAIXA", "ALTA").
			AddRow("NAO_FUNCIONAL", "REQ-NF-001", "Titulo NF", "Descricao NF", "Seguranca", "MEDIA", "BAIXA"))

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
	if nf.Codigo != "REQ-NF-001" || nf.Categoria != "Seguranca" {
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
			"tipo_requisito", "codigo", "titulo", "descricao",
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

// T038 — FR-016: o conjunto retornado para as consultas não pode carregar
// nenhum resíduo de `kpi_analisado` (redundante com o objeto `kpi`).
func TestGetRequisitosByKPI_SemResiduoKPIAnalisado(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("não usado")))

	mock.ExpectQuery(`(?s)SELECT r\.tipo_requisito, r\.codigo, r\.titulo, r\.descricao,\s+r\.categoria, r\.prioridade, r\.complexidade_estimada\s+FROM requisito_kpi r WHERE r\.kpi_id = \?`).
		WillReturnRows(sqlmock.NewRows([]string{
			"tipo_requisito", "codigo", "titulo", "descricao",
			"categoria", "prioridade", "complexidade_estimada",
		}).
			AddRow("TECNICO", "REQ-001", "Titulo T", "Descricao T", nil, "ALTA", "MEDIA"))

	reqs, err := svc.GetRequisitosByKPI(10)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if reqs == nil {
		t.Fatal("esperava conjunto de requisitos, obteve nil")
	}

	out, err := json.Marshal(reqs)
	if err != nil {
		t.Fatalf("marshal falhou: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(out, &payload); err != nil {
		t.Fatalf("reparse falhou: %v", err)
	}
	if _, ok := payload["kpi_analisado"]; ok {
		t.Errorf("kpi_analisado não deveria aparecer no conjunto (FR-016): %s", out)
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

// ---------------------------------------------------------------------------
// T014 — US1: criação enfileira os 2 trabalhos na MESMA transação
// (FR-004/FR-005/FR-007, SC-001; research R17)
// ---------------------------------------------------------------------------

// expectCriacaoEnfileirandoDoisTrabalhos enfileira as expectativas da criação
// assíncrona: Begin → indicador → INSERT kpi → 2× INSERT trabalho_geracao
// (META com snapshot; REQUISITO sem quantidades) → Commit único. Não há
// ExpectExec de `meta`: a criação não grava metas (FR-001).
func expectCriacaoEnfileirandoDoisTrabalhos(mock sqlmock.Sqlmock) {
	objetivo := "Reduzir falhas de entrega"
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT id FROM indicador WHERE id = \\?").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectExec("INSERT INTO kpi").WillReturnResult(sqlmock.NewResult(10, 1))
	// META: snapshot de objetivo/tipo_meta/periodicidade, origem AUTOMATICA,
	// reset false, status PENDENTE (FR-007).
	mock.ExpectExec("INSERT INTO trabalho_geracao").
		WithArgs(uint(10), models.TrabalhoTipoMeta, models.TrabalhoOrigemAutomatica,
			false, objetivo, "MAIOR", "MENSAL", nil, nil,
			models.TrabalhoPendente, uint(0), nil, nil).
		WillReturnResult(sqlmock.NewResult(1, 1))
	// REQUISITO: sem quantidades (tecnico/naotecnico nil) e sem snapshot.
	mock.ExpectExec("INSERT INTO trabalho_geracao").
		WithArgs(uint(10), models.TrabalhoTipoRequisito, models.TrabalhoOrigemAutomatica,
			false, nil, nil, nil, nil, nil,
			models.TrabalhoPendente, uint(0), nil, nil).
		WillReturnResult(sqlmock.NewResult(2, 1))
	mock.ExpectCommit()
}

func TestCreateKPI_EnfileiraDoisTrabalhosNaMesmaTransacao(t *testing.T) {
	db, mock := newMockDB(t)
	// FR-001: o gerador jamais é invocado na criação.
	svc := NewKPIService(db, &explodeGenerator{t: t})

	aviso := make(chan struct{}, 1)
	svc.SetNotificador(aviso)

	expectCriacaoEnfileirandoDoisTrabalhos(mock)

	if _, err := svc.CreateKPIWithMetasAndGenerateRequirements(validCreateRequest()); err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}

	// Notificação best-effort ao agente (contracts §3): sinal entregue após
	// o Commit; a varredura do ticker recupera pendentes não notificados.
	select {
	case <-aviso:
	default:
		t.Error("criação deveria notificar o agente (best-effort)")
	}
}

func TestCreateKPI_NotificacaoBestEffortNaoBloqueia(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, &explodeGenerator{t: t})

	// Canal sem buffer: um envio bloqueante penduraria a criação — o
	// best-effort descarta o sinal quando o agente não está ouvindo.
	aviso := make(chan struct{})
	svc.SetNotificador(aviso)

	expectCriacaoEnfileirandoDoisTrabalhos(mock)

	done := make(chan error, 1)
	go func() {
		_, err := svc.CreateKPIWithMetasAndGenerateRequirements(validCreateRequest())
		done <- err
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("esperava sucesso, obteve erro: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("notificação bloqueou a criação (deveria ser best-effort)")
	}
}

// ---------------------------------------------------------------------------
// T017 — US1: transições de status por etapa em UMA transação
// (FR-009..FR-012; data-model §2/§5.7, SC-009)
// ---------------------------------------------------------------------------

// expectIniciarEtapa enfileira as expectativas de início de etapa:
// Begin → trabalho EM_PROCESSAMENTO → projeção de status no KPI → Commit.
func expectIniciarEtapa(mock sqlmock.Sqlmock, trabalhoID, kpiID uint, statusKPI string) {
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE trabalho_geracao SET status = \? WHERE id = \?`).
		WithArgs(models.TrabalhoEmProcessamento, trabalhoID).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE kpi SET status = \? WHERE id = \?`).
		WithArgs(statusKPI, kpiID).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
}

// expectFalhaEtapa enfileira o espelhamento de falha (data-model §5.7):
// trabalho FALHA + contadores/erro e KPI Falha * com os mesmos diagnósticos.
func expectFalhaEtapa(mock sqlmock.Sqlmock, statusKPI string, motivo string, trabalhoID, kpiID uint) {
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE trabalho_geracao SET status = \?, tentativas_falha = tentativas_falha \+ 1, ultimo_erro = \?, data_ultima_tentativa = NOW\(\) WHERE id = \?`).
		WithArgs(models.TrabalhoFalha, motivo, trabalhoID).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE kpi SET status = \?, ultimo_erro = \?, tentativas_falha = tentativas_falha \+ 1 WHERE id = \?`).
		WithArgs(statusKPI, motivo, kpiID).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
}

func TestEtapa_IniciarProjetaStatusPorTipo(t *testing.T) {
	casos := []struct {
		nome      string
		trabalho  *models.TrabalhoGeracao
		statusKPI string
	}{
		{
			nome:      "meta projeta Gerando Metas",
			trabalho:  &models.TrabalhoGeracao{ID: 1, KPIID: 10, Tipo: models.TrabalhoTipoMeta, Status: models.TrabalhoPendente},
			statusKPI: models.StatusGerandoMetas,
		},
		{
			nome:      "requisito projeta Gerando Requisitos",
			trabalho:  &models.TrabalhoGeracao{ID: 2, KPIID: 10, Tipo: models.TrabalhoTipoRequisito, Status: models.TrabalhoPendente},
			statusKPI: models.StatusGerandoRequisitos,
		},
	}

	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			db, mock := newMockDB(t)
			svc := NewKPIService(db, &explodeGenerator{t: t})

			expectIniciarEtapa(mock, tc.trabalho.ID, tc.trabalho.KPIID, tc.statusKPI)

			if err := svc.IniciarEtapa(tc.trabalho); err != nil {
				t.Fatalf("esperava sucesso, obteve: %v", err)
			}
			// ExpectationsWereMet (cleanup) valida os UPDATEs emitidos.
		})
	}
}

func TestEtapa_FalhaMetasEspelhaTrabalhoEKPI(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator(reqsJSON, nil)
	gen.goalsErr = errors.New("ollama fora do ar")
	svc := NewKPIService(db, gen)

	trabalho := &models.TrabalhoGeracao{
		ID: 1, KPIID: 10, Tipo: models.TrabalhoTipoMeta,
		Status: models.TrabalhoPendente, Reset: false,
	}

	// carga do KPI para a montagem do prompt
	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
	// início da etapa → Gerando Metas
	expectIniciarEtapa(mock, 1, 10, models.StatusGerandoMetas)
	// GenerateGoals falha → espelho da falha (§5.7)
	motivo := "Falha ao gerar metas: erro ao chamar Ollama: ollama fora do ar"
	expectFalhaEtapa(mock, models.StatusFalhaMetas, motivo, 1, 10)

	if err := svc.ExecutarEtapa(context.Background(), trabalho); err == nil {
		t.Fatal("esperava erro propagado da etapa de metas")
	}
	// Requisitos interrompidos pela falha de metas (FR-009).
	if gen.reqsCalls() != 0 {
		t.Errorf("gerador de requisitos não deveria ser chamado após falha de metas, obteve %d chamadas",
			gen.reqsCalls())
	}
}

func TestEtapa_SucessoRequisitosTransicionaParaProcessado(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator(reqsJSON, nil)
	svc := NewKPIService(db, gen)

	trabalho := &models.TrabalhoGeracao{
		ID: 2, KPIID: 10, Tipo: models.TrabalhoTipoRequisito,
		Status: models.TrabalhoPendente, Reset: false,
	}

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
	// início da etapa → Gerando Requisitos
	expectIniciarEtapa(mock, 2, 10, models.StatusGerandoRequisitos)

	// conclusão da etapa: conjunto novo + CONCLUIDO + PROCESSADO limpando
	// contadores na MESMA transação (FR-011/FR-012, SC-009)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT id, kpi_id, codigo FROM requisito_kpi`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "kpi_id", "codigo"}))
	// T016 (FR-003): sem lookup em categoria_nao_funcional.
	mock.ExpectExec("INSERT INTO requisito_kpi").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO requisito_kpi").
		WillReturnResult(sqlmock.NewResult(2, 1))
	mock.ExpectExec(`UPDATE trabalho_geracao SET status = \? WHERE id = \?`).
		WithArgs(models.TrabalhoConcluido, uint(2)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE kpi SET status = \?, tentativas_falha = 0, ultimo_erro = NULL, data_ultima_tentativa = NOW\(\) WHERE id = \?`).
		WithArgs(models.StatusProcessado, uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if err := svc.ExecutarEtapa(context.Background(), trabalho); err != nil {
		t.Fatalf("esperava sucesso na etapa de requisitos, obteve: %v", err)
	}
	// ExpectationsWereMet valida o UPDATE de PROCESSADO com contadores limpos.
}

// ---------------------------------------------------------------------------
// T020 — prompt e parse da etapa de metas (FR-006)
// ---------------------------------------------------------------------------

func TestPromptMetas_UsaSnapshotDoTrabalho(t *testing.T) {
	kpi := &models.KPI{ID: 10, Nome: "KPI Teste", Objetivo: "Objetivo do KPI"}
	kpi.Indicador = &models.Indicador{ID: 1, Nome: "Indicador X"}
	objetivo := "Objetivo do snapshot"
	tipo := "PERCENTUAL"
	per := "MENSAL"
	trabalho := &models.TrabalhoGeracao{
		Objetivo: &objetivo, TipoMeta: &tipo, Periodicidade: &per,
	}

	prompt, err := promptMetas(kpi, trabalho)
	if err != nil {
		t.Fatalf("promptMetas falhou: %v", err)
	}
	var pedido models.MetasRequest
	if err := json.Unmarshal([]byte(prompt), &pedido); err != nil {
		t.Fatalf("prompt não é JSON válido: %v", err)
	}
	if pedido.Objetivo != objetivo {
		t.Errorf("objetivo deveria vir do snapshot do trabalho, obteve %q", pedido.Objetivo)
	}
	if pedido.TipoMeta != tipo || pedido.Periodicidade != per {
		t.Errorf("tipo_meta/periodicidade deveriam vir do snapshot, obteve %q/%q",
			pedido.TipoMeta, pedido.Periodicidade)
	}
	if !strings.Contains(pedido.Instrucao, "metas_sugeridas") {
		t.Errorf("instrução deveria fixar o shape metas_sugeridas: %q", pedido.Instrucao)
	}
	if pedido.Indicador.ID != 1 || pedido.Indicador.Nome != "Indicador X" {
		t.Errorf("indicador do KPI não repassado: %+v", pedido.Indicador)
	}
}

// FR-022 — o prompt da etapa META informa ao modelo o ano de criação do KPI
// (fuso America/Sao_Paulo) como referência do campo `ano` de cada meta.
func TestPromptMetas_RepassaAnoDeCriacao(t *testing.T) {
	sp, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatalf("fuso America/Sao_Paulo indisponível: %v", err)
	}
	kpi := &models.KPI{
		ID: 10, Nome: "KPI Teste", Objetivo: "Objetivo do KPI",
		DataCriacao: time.Date(2026, 3, 15, 10, 0, 0, 0, sp),
	}

	prompt, err := promptMetas(kpi, nil)
	if err != nil {
		t.Fatalf("promptMetas falhou: %v", err)
	}
	var pedido models.MetasRequest
	if err := json.Unmarshal([]byte(prompt), &pedido); err != nil {
		t.Fatalf("prompt não é JSON válido: %v", err)
	}
	if pedido.AnoCriacao != 2026 {
		t.Errorf("ano_criacao no prompt = %d, esperado 2026 (FR-022)", pedido.AnoCriacao)
	}
	if !strings.Contains(pedido.Instrucao, "ano_criacao") {
		t.Errorf("instrução deveria referenciar ano_criacao: %q", pedido.Instrucao)
	}
}

// FR-008a — mesmo que o modelo devolva anos divergentes, o serviço realinha
// o prefixo de `periodo_referencia` ao ano de criação do KPI (fuso SP) e não
// grava nenhum `ano` (FR-006).
func TestGerarMetas_ForaAnoDaCriacaoDoKPI(t *testing.T) {
	gen := newFakeGenerator("", nil)
	gen.goalsResponse = `{"metas_sugeridas":[
		{"periodo_referencia":"2099-01","valor_meta_numerica":10,"valor_meta_percentual":null,"valor_meta_min":null,"valor_meta_max":null,"tipo_meta_realizado":"META","observacao":null},
		{"periodo_referencia":"2099-07","valor_meta_numerica":20,"valor_meta_percentual":null,"valor_meta_min":null,"valor_meta_max":null,"tipo_meta_realizado":"META","observacao":null}
	]}`
	svc := NewKPIService(nil, gen)

	sp, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatalf("fuso America/Sao_Paulo indisponível: %v", err)
	}
	kpi := &models.KPI{
		ID: 10, Nome: "KPI Teste", Objetivo: "Objetivo do KPI",
		DataCriacao: time.Date(2026, 3, 15, 10, 0, 0, 0, sp),
	}

	metas, err := svc.gerarMetas(context.Background(), kpi, nil)
	if err != nil {
		t.Fatalf("gerarMetas falhou: %v", err)
	}
	if len(metas) != 2 {
		t.Fatalf("esperava 2 metas, obteve %d", len(metas))
	}
	esperados := []string{"2026-01", "2026-07"}
	for i, m := range metas {
		if m.PeriodoReferencia == nil {
			t.Errorf("meta %d: periodo_referencia nulo", i)
			continue
		}
		if *m.PeriodoReferencia != esperados[i] {
			t.Errorf("meta %d: periodo_referencia = %q, esperado %q (realinhado; FR-008a)",
				i, *m.PeriodoReferencia, esperados[i])
		}
	}
}

func TestPromptMetas_SemTrabalhoUsaKPI(t *testing.T) {
	kpi := &models.KPI{ID: 10, Nome: "KPI Teste", Objetivo: "Objetivo do KPI"}

	prompt, err := promptMetas(kpi, nil)
	if err != nil {
		t.Fatalf("promptMetas falhou: %v", err)
	}
	var pedido models.MetasRequest
	if err := json.Unmarshal([]byte(prompt), &pedido); err != nil {
		t.Fatalf("prompt não é JSON válido: %v", err)
	}
	if pedido.Objetivo != "Objetivo do KPI" {
		t.Errorf("sem trabalho o objetivo vem do KPI, obteve %q", pedido.Objetivo)
	}
	if pedido.TipoMeta != "" || pedido.Periodicidade != "" {
		t.Errorf("sem snapshot os campos de etapa devem ficar vazios, obteve %q/%q",
			pedido.TipoMeta, pedido.Periodicidade)
	}
}

// RN-24 — a etapa REQUISITO embute a instrução do shape JSON no próprio
// prompt (espelho de instrucaoMetas): modelos de base sem system prompt
// customizado (ex.: llama3.1:8b via OLLAMA_MODEL) respondem prosa e quebram
// o parse sem essa instrução.
func TestGerarRequisitos_PromptContemInstrucaoDeFormatoJSON(t *testing.T) {
	gen := newFakeGenerator(
		`{"requisitos_tecnicos":[],"requisitos_nao_funcionais":[]}`, nil)
	svc := NewKPIService(nil, gen)
	kpi := &models.KPI{ID: 7, Nome: "KPI Teste", Objetivo: "Objetivo do KPI"}

	if _, err := svc.gerarRequisitos(context.Background(), kpi, nil); err != nil {
		t.Fatalf("gerarRequisitos falhou: %v", err)
	}

	prompt := gen.lastReqPrompt
	if !strings.Contains(prompt, "requisitos_tecnicos") ||
		!strings.Contains(prompt, "requisitos_nao_funcionais") {
		t.Errorf("prompt deveria instruir o shape JSON de requisitos: %q", prompt)
	}
	if !strings.Contains(prompt, `"objetivo"`) {
		t.Errorf("prompt deveria manter o JSON do KPI: %q", prompt)
	}
	if !strings.Contains(prompt, "Seguranca") {
		t.Errorf("prompt deveria listar as categorias do catálogo: %q", prompt)
	}
}

func TestParseMetasResponse_TextoAoRedorETolerado(t *testing.T) {
	svc := &KPIService{}
	resposta := "Aqui estão as metas:\n" + metasJSON + "\nEspero que ajude!"

	metas, err := svc.parseMetasResponse(resposta)
	if err != nil {
		t.Fatalf("parse falhou com texto ao redor: %v", err)
	}
	if len(metas) != 1 {
		t.Fatalf("esperava 1 meta, obteve %d", len(metas))
	}
	if metas[0].PeriodoReferencia == nil || *metas[0].PeriodoReferencia != "2026-01" {
		t.Errorf("meta divergente: %+v", metas[0])
	}
}

func TestParseMetasResponse_SemJSONErro(t *testing.T) {
	svc := &KPIService{}
	if _, err := svc.parseMetasResponse("resposta sem json nenhum"); err == nil {
		t.Fatal("esperava erro para resposta sem JSON")
	}
}

// ---------------------------------------------------------------------------
// T029 — reset por etapa na execução (FR-015; SC-005/SC-006/SC-010)
// ---------------------------------------------------------------------------

// metasJSONDuplicada traz 3 metas com uma duplicata interna em
// `periodo_referencia`: com reset o filtro anti-duplicidade deve
// descartá-la mesmo sem consultar as existentes (FR-007/SC-010).
const metasJSONDuplicada = `{"metas_sugeridas":[
	{"periodo_referencia":"2026-01","valor_meta_numerica":10,"valor_meta_percentual":null,"valor_meta_min":null,"valor_meta_max":null,"tipo_meta_realizado":"META","observacao":"primeira"},
	{"periodo_referencia":"2026-01","valor_meta_numerica":11,"valor_meta_percentual":null,"valor_meta_min":null,"valor_meta_max":null,"tipo_meta_realizado":"META","observacao":"duplicata"},
	{"periodo_referencia":"2026-02","valor_meta_numerica":12,"valor_meta_percentual":null,"valor_meta_min":null,"valor_meta_max":null,"tipo_meta_realizado":"META","observacao":"distinta"}
]}`

func TestEtapa_ResetMetas_DeletaENaMesmaTransacao(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator("", errors.New("gerador não usado"))
	gen.goalsResponse = metasJSONDuplicada
	svc := NewKPIService(db, gen)

	trabalho := &models.TrabalhoGeracao{
		ID: 1, KPIID: 10, Tipo: models.TrabalhoTipoMeta,
		Origem: models.TrabalhoOrigemManual, Reset: true,
		Status: models.TrabalhoEmProcessamento,
	}

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
	expectIniciarEtapa(mock, 1, 10, models.StatusGerandoMetas)
	mock.ExpectQuery("SELECT status FROM trabalho_geracao").
		WithArgs(uint(10), models.TrabalhoTipoRequisito).
		WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow(models.TrabalhoPendente))
	mock.ExpectBegin()
	// FR-015: DELETE do conjunto antigo ANTES dos INSERTs, na MESMA tx.
	mock.ExpectExec("DELETE FROM meta WHERE kpi_id = \\?").
		WithArgs(uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 2))
	// Sem SELECT de existentes (reset substitui); dedup interno descarta a
	// duplicata da resposta → 2 INSERTs para 3 metas geradas.
	mock.ExpectExec("INSERT INTO meta").WillReturnResult(sqlmock.NewResult(101, 1))
	mock.ExpectExec("INSERT INTO meta").WillReturnResult(sqlmock.NewResult(102, 1))
	mock.ExpectExec(`UPDATE trabalho_geracao SET status = \? WHERE id = \?`).
		WithArgs(models.TrabalhoConcluido, uint(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE kpi SET status = \?, tentativas_falha = 0, ultimo_erro = NULL, data_ultima_tentativa = NOW\(\) WHERE id = \?`).
		WithArgs(models.StatusGerandoRequisitos, uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if err := svc.ExecutarEtapa(context.Background(), trabalho); err != nil {
		t.Fatalf("etapa META com reset falhou: %v", err)
	}
	if gen.reqsCalls() != 0 {
		t.Errorf("etapa de metas não deve invocar o gerador de requisitos")
	}
}

func TestEtapa_ResetRequisitos_DeletaENaMesmaTransacao(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator(reqsJSON, nil)
	svc := NewKPIService(db, gen)

	trabalho := &models.TrabalhoGeracao{
		ID: 2, KPIID: 10, Tipo: models.TrabalhoTipoRequisito,
		Origem: models.TrabalhoOrigemManual, Reset: true,
		Status: models.TrabalhoEmProcessamento,
	}

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
	expectIniciarEtapa(mock, 2, 10, models.StatusGerandoRequisitos)
	mock.ExpectBegin()
	// FR-015: DELETE do conjunto antigo ANTES dos INSERTs, na MESMA tx —
	// sem SELECT de existentes (reset substitui o conjunto inteiro).
	mock.ExpectExec("DELETE FROM requisito_kpi WHERE kpi_id = \\?").
		WithArgs(uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 2))
	// T016 (FR-003): sem lookup em categoria_nao_funcional.
	mock.ExpectExec("INSERT INTO requisito_kpi").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO requisito_kpi").WillReturnResult(sqlmock.NewResult(2, 1))
	mock.ExpectExec(`UPDATE trabalho_geracao SET status = \? WHERE id = \?`).
		WithArgs(models.TrabalhoConcluido, uint(2)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE kpi SET status = \?, tentativas_falha = 0, ultimo_erro = NULL, data_ultima_tentativa = NOW\(\) WHERE id = \?`).
		WithArgs(models.StatusProcessado, uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if err := svc.ExecutarEtapa(context.Background(), trabalho); err != nil {
		t.Fatalf("etapa REQUISITO com reset falhou: %v", err)
	}
}

func TestEtapa_SemReset_NaoEmiteDeletePorAno(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator("", errors.New("gerador não usado"))
	gen.goalsResponse = metasJSON
	svc := NewKPIService(db, gen)

	trabalho := &models.TrabalhoGeracao{
		ID: 1, KPIID: 10, Tipo: models.TrabalhoTipoMeta,
		Origem: models.TrabalhoOrigemAutomatica, Reset: false,
		Status: models.TrabalhoEmProcessamento,
	}

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
	expectIniciarEtapa(mock, 1, 10, models.StatusGerandoMetas)
	mock.ExpectQuery("SELECT status FROM trabalho_geracao").
		WithArgs(uint(10), models.TrabalhoTipoRequisito).
		WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow(models.TrabalhoPendente))
	mock.ExpectBegin()
	// FR-006: NENHUM `DELETE FROM meta WHERE kpi_id = ? AND ano != ?` — a
	// coluna `ano` não existe mais; qualquer DELETE por ano estouraria como
	// chamada inesperada no sqlmock (ordem estrita).
	// SC-006/SC-010: existentes são listados e preservados; apenas as
	// distintas entram (filtro anti-duplicidade por periodo_referencia).
	mock.ExpectQuery("FROM meta").WillReturnRows(
		sqlmock.NewRows([]string{"id", "kpi_id", "periodo_referencia"}).
			AddRow(50, 10, "2026-12"),
	)
	// metasJSON tem 1 meta (2026-01) — distinta da existente (2026-12) → 1 INSERT.
	mock.ExpectExec("INSERT INTO meta").WillReturnResult(sqlmock.NewResult(101, 1))
	mock.ExpectExec(`UPDATE trabalho_geracao SET status = \? WHERE id = \?`).
		WithArgs(models.TrabalhoConcluido, uint(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE kpi SET status = \?, tentativas_falha = 0, ultimo_erro = NULL, data_ultima_tentativa = NOW\(\) WHERE id = \?`).
		WithArgs(models.StatusGerandoRequisitos, uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if err := svc.ExecutarEtapa(context.Background(), trabalho); err != nil {
		t.Fatalf("etapa META sem reset falhou: %v", err)
	}
}

// T049 [Convergence] — SC-005: "Falha na regeneração preserva os registros
// antigos". Regeneração com reset=true cujo INSERT falha deve emitir
// Rollback SEM Commit na MESMA transação do DELETE — os registros antigos
// do conjunto permanecem intactos no banco (spec.md:88/144; Constituição III).
// A ordem imposta pelo sqlmock (Begin → DELETE → INSERT(falha) → Rollback,
// sem ExpectCommit) faz o teste falhar se a implementação commitar.
func TestEtapa_ResetMetas_FalhaInsert_RollbackPreservaAntigos(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator("", errors.New("gerador não usado"))
	gen.goalsResponse = metasJSON
	svc := NewKPIService(db, gen)

	trabalho := &models.TrabalhoGeracao{
		ID: 1, KPIID: 10, Tipo: models.TrabalhoTipoMeta,
		Origem: models.TrabalhoOrigemManual, Reset: true,
		Status: models.TrabalhoEmProcessamento,
	}

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
	expectIniciarEtapa(mock, 1, 10, models.StatusGerandoMetas)
	mock.ExpectQuery("SELECT status FROM trabalho_geracao").
		WithArgs(uint(10), models.TrabalhoTipoRequisito).
		WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow(models.TrabalhoPendente))
	mock.ExpectBegin()
	// DELETE dos antigos acontece ANTES do INSERT — dentro da mesma tx.
	mock.ExpectExec("DELETE FROM meta WHERE kpi_id = \\?").
		WithArgs(uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 2))
	// O INSERT falha (ex.: violação do índice único) — nenhum Commit pode
	// ser emitido; Rollback devolve o conjunto antigo ao banco.
	mock.ExpectExec("INSERT INTO meta").
		WillReturnError(errors.New("Erro1062: entrada duplicada"))
	mock.ExpectRollback()

	err := svc.ExecutarEtapa(context.Background(), trabalho)
	if err == nil {
		t.Fatal("esperava erro quando o INSERT da regeneração falha")
	}
	if !strings.Contains(err.Error(), "erro ao inserir registros da etapa") {
		t.Errorf("erro deveria reportar a falha de INSERT da etapa, obteve: %v", err)
	}
	// sqlmock (ordem estrita): ExpectRollback sem ExpectCommit — se a
	// implementação commitasse, a chamada seria inesperada e o cleanup
	// de ExpectationsWereMet falharia o teste.
}

// ---------------------------------------------------------------------------
// T030 — objetivo informado/ausente no enqueue manual (FR-020; SC-012; R17)
// ---------------------------------------------------------------------------

func TestGerarEstrutura_ObjetivoInformado_AtualizaKPINaMesmaTransacao(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator("", errors.New("gerador não usado"))
	svc := NewKPIService(db, gen)
	objetivo := "Novo objetivo revisado"

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
	mock.ExpectBegin()
	// R17: UPDATE de objetivo na MESMA transação do INSERT do trabalho.
	mock.ExpectExec("UPDATE kpi SET objetivo = \\? WHERE id = \\?").
		WithArgs("Novo objetivo revisado", uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	// Snapshot de tipo_meta/periodicidade copiado do último trabalho META.
	mock.ExpectQuery("SELECT tipo_meta, periodicidade FROM trabalho_geracao").
		WithArgs(uint(10), models.TrabalhoTipoMeta).
		WillReturnRows(sqlmock.NewRows([]string{"tipo_meta", "periodicidade"}).
			AddRow("MAIOR", "MENSAL"))
	mock.ExpectExec("INSERT INTO trabalho_geracao").
		WithArgs(
			uint(10), models.TrabalhoTipoMeta, models.TrabalhoOrigemManual,
			false,
			"Novo objetivo revisado", // snapshot com o valor NOVO
			"MAIOR", "MENSAL",
			nil, nil,
			models.TrabalhoPendente, uint(0), nil, nil,
		).
		WillReturnResult(sqlmock.NewResult(7, 1))
	mock.ExpectCommit()

	ack, err := svc.GerarEstrutura(&models.GerarEstruturaRequest{
		ID: 10, Tipo: "meta", Objetivo: &objetivo,
	}, 10)
	if err != nil {
		t.Fatalf("GerarEstrutura falhou: %v", err)
	}
	if !ack.Success || ack.TrabalhoID != 7 || ack.KPIID != 10 ||
		ack.Tipo != "meta" || ack.Status != "PENDENTE" {
		t.Errorf("ack divergente: %+v", ack)
	}
	if gen.reqsCalls() != 0 || gen.goalsCalls() != 0 {
		t.Errorf("enfileiramento não deve invocar o gerador")
	}
}

func TestGerarEstrutura_ObjetivoAusente_SnapshotCopiadoSemUpdate(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador não usado")))

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
	mock.ExpectBegin()
	// NENHUM UPDATE de objetivo: ausente ⇒ reusa o gravado (FR-020).
	mock.ExpectQuery("SELECT tipo_meta, periodicidade FROM trabalho_geracao").
		WithArgs(uint(10), models.TrabalhoTipoMeta).
		WillReturnRows(sqlmock.NewRows([]string{"tipo_meta", "periodicidade"}).
			AddRow("MAIOR", "MENSAL"))
	mock.ExpectExec("INSERT INTO trabalho_geracao").
		WithArgs(
			uint(10), models.TrabalhoTipoMeta, models.TrabalhoOrigemManual,
			false,
			"Reduzir falhas de entrega", // snapshot copia o valor GRAVADO
			"MAIOR", "MENSAL",
			nil, nil,
			models.TrabalhoPendente, uint(0), nil, nil,
		).
		WillReturnResult(sqlmock.NewResult(8, 1))
	mock.ExpectCommit()

	ack, err := svc.GerarEstrutura(&models.GerarEstruturaRequest{
		ID: 10, Tipo: "meta",
	}, 10)
	if err != nil {
		t.Fatalf("GerarEstrutura falhou: %v", err)
	}
	if ack.TrabalhoID != 8 {
		t.Errorf("trabalho_id divergente: %d", ack.TrabalhoID)
	}
}

func TestGerarEstrutura_TipoRequisito_EnfileiraQuantidadesNoSnapshot(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador não usado")))
	tec, nao := uint(4), uint(2)

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
	// Sequência: última META CONCLUIDO ⇒ enfileiramento liberado (FR-009).
	mock.ExpectQuery("SELECT status FROM trabalho_geracao").
		WithArgs(uint(10), models.TrabalhoTipoMeta).
		WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow(models.TrabalhoConcluido))
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO trabalho_geracao").
		WithArgs(
			uint(10), models.TrabalhoTipoRequisito, models.TrabalhoOrigemManual,
			false,
			nil, nil, nil, // snapshots de META ficam nulos na etapa REQUISITO
			&tec, &nao,
			models.TrabalhoPendente, uint(0), nil, nil,
		).
		WillReturnResult(sqlmock.NewResult(9, 1))
	mock.ExpectCommit()

	ack, err := svc.GerarEstrutura(&models.GerarEstruturaRequest{
		ID: 10, Tipo: "requisito", Tecnico: &tec, Naotecnico: &nao,
	}, 10)
	if err != nil {
		t.Fatalf("GerarEstrutura falhou: %v", err)
	}
	if ack.TrabalhoID != 9 || ack.Tipo != "requisito" {
		t.Errorf("ack divergente: %+v", ack)
	}
}

// ---------------------------------------------------------------------------
// T031 — bloqueio de sequência e conflitos tipados (FR-009/FR-017;
// contracts §4 validação 5 + 409s)
// ---------------------------------------------------------------------------

func TestGerarEstrutura_RequisitoComMetasEmAberto_Bloqueado(t *testing.T) {
	casos := []string{
		models.TrabalhoPendente,
		models.TrabalhoEmProcessamento,
		models.TrabalhoFalha,
	}
	for _, statusMeta := range casos {
		t.Run(statusMeta, func(t *testing.T) {
			db, mock := newMockDB(t)
			svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador não usado")))

			mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
			mock.ExpectQuery("SELECT status FROM trabalho_geracao").
				WithArgs(uint(10), models.TrabalhoTipoMeta).
				WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow(statusMeta))
			// NENHUM Begin/INSERT: a validação de sequência antecede o enqueue.

			_, err := svc.GerarEstrutura(&models.GerarEstruturaRequest{
				ID: 10, Tipo: "requisito",
			}, 10)
			if !errors.Is(err, ErrMetasPendentes) {
				t.Fatalf("esperava ErrMetasPendentes, obteve: %v", err)
			}
		})
	}
}

func TestGerarEstrutura_ClaimAtivo_409(t *testing.T) {
	if !TryClaim(10) {
		t.Fatal("setup: claim deveria estar livre")
	}
	defer Release(10)

	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador não usado")))

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())

	_, err := svc.GerarEstrutura(&models.GerarEstruturaRequest{
		ID: 10, Tipo: "meta",
	}, 10)
	if !errors.Is(err, ErrKPIEmProcessamento) {
		t.Fatalf("esperava ErrKPIEmProcessamento, obteve: %v", err)
	}
}

func TestGerarEstrutura_CooldownAtivo_409(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador não usado")))

	ultima := time.Now().Add(-time.Minute)
	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(
		kpiIndicadorRowsStatus(10, models.StatusFalhaMetas, 1, nil, &ultima),
	)

	_, err := svc.GerarEstrutura(&models.GerarEstruturaRequest{
		ID: 10, Tipo: "meta",
	}, 10)
	if !errors.Is(err, ErrCooldownAtivo) {
		t.Fatalf("esperava ErrCooldownAtivo, obteve: %v", err)
	}
}

func TestGerarEstrutura_DefesaValidacoesAntesDoBanco(t *testing.T) {
	// Sem expectativas no mock: qualquer toque em DB falharia — as validações
	// de T028 devem ser re-executadas no serviço (defesa em profundidade).
	casos := []struct {
		nome     string
		req      *models.GerarEstruturaRequest
		esperado string
	}{
		{"id divergente", &models.GerarEstruturaRequest{ID: 99, Tipo: "meta"},
			"id do corpo difere do id da rota"},
		{"resetMetas sem objetivo", &models.GerarEstruturaRequest{
			ID: 10, Tipo: "meta", ResetMetas: true,
		}, "informe o objetivo: obrigatório quando resetMetas=true"},
		{"tipo inválido", &models.GerarEstruturaRequest{ID: 10, Tipo: "banana"},
			"campo 'tipo' inválido: use 'meta' ou 'requisito'"},
	}
	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			db, mock := newMockDB(t)
			svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador não usado")))

			_, err := svc.GerarEstrutura(tc.req, 10)
			if err == nil || err.Error() != tc.esperado {
				t.Fatalf("esperava %q, obteve: %v", tc.esperado, err)
			}
			_ = mock
		})
	}
}

// ---------------------------------------------------------------------------
// T021 — US3: proteções contra regeneração/reprocessamento (FR-012;
// contracts/kpi-tasks-api.md §5)
// ---------------------------------------------------------------------------

// resetMetas=true para KPI COM tarefas persistidas → 409 com o erro tipado
// ANTES de claim e de qualquer transação: metas e tarefas ficam intactas e
// nenhuma operação atualiza/apaga tarefa (imutabilidade — SC-008).
func TestGerarEstrutura_ResetMetasComTarefas_409(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador não usado")))
	objetivo := "Novo objetivo revisado"

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").
		WillReturnRows(kpiIndicadorRowsStatus(10, models.StatusProcessado, 0, nil, nil))
	expectExisteTarefa(mock, uint(10), true)
	// NENHUM Begin/UPDATE/DELETE: a trava rejeita antes de tocar na
	// transação — sqlmock estouraria com qualquer query não esperada.

	_, err := svc.GerarEstrutura(&models.GerarEstruturaRequest{
		ID: 10, Tipo: "meta", ResetMetas: true, Objetivo: &objetivo,
	}, 10)
	if !errors.Is(err, ErrResetBloqueadoPorTarefas) {
		t.Fatalf("esperava ErrResetBloqueadoPorTarefas, obteve: %v", err)
	}
}

// resetMetas=true para KPI SEM tarefas segue normalmente: a trava é a
// existência de tarefa, não o ato de resetar em si.
func TestGerarEstrutura_ResetMetasSemTarefas_SegueNormalmente(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador não usado")))
	objetivo := "Novo objetivo revisado"

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
	expectExisteTarefa(mock, uint(10), false)
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE kpi SET objetivo = \\? WHERE id = \\?").
		WithArgs("Novo objetivo revisado", uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT tipo_meta, periodicidade FROM trabalho_geracao").
		WithArgs(uint(10), models.TrabalhoTipoMeta).
		WillReturnRows(sqlmock.NewRows([]string{"tipo_meta", "periodicidade"}).
			AddRow("MAIOR", "MENSAL"))
	mock.ExpectExec("INSERT INTO trabalho_geracao").
		WithArgs(
			uint(10), models.TrabalhoTipoMeta, models.TrabalhoOrigemManual,
			true, // reset=true
			"Novo objetivo revisado",
			"MAIOR", "MENSAL",
			nil, nil,
			models.TrabalhoPendente, uint(0), nil, nil,
		).
		WillReturnResult(sqlmock.NewResult(9, 1))
	mock.ExpectCommit()

	ack, err := svc.GerarEstrutura(&models.GerarEstruturaRequest{
		ID: 10, Tipo: "meta", ResetMetas: true, Objetivo: &objetivo,
	}, 10)
	if err != nil {
		t.Fatalf("resetMetas sem tarefas deveria seguir: %v", err)
	}
	if ack.TrabalhoID != 9 {
		t.Errorf("trabalho_id divergente: %d", ack.TrabalhoID)
	}
}

// generate-structure DURANTE GERANDO_TAREFAS → 409 por STATUS, antes da
// trava e do claim — cobre a janela com claim livre entre o aceite da
// geração de tarefas e a retirada do trabalho pelo agente (FR-012).
func TestGerarEstrutura_StatusGerandoTarefas_409(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador não usado")))

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").
		WillReturnRows(kpiIndicadorRowsStatus(10, models.StatusGerandoTarefas, 0, nil, nil))
	// NENHUMA query além da carga do KPI: status rejeita antes da trava
	// (`SELECT EXISTS`) e antes de claim/transação.

	_, err := svc.GerarEstrutura(&models.GerarEstruturaRequest{
		ID: 10, Tipo: "meta",
	}, 10)
	if !errors.Is(err, ErrKPIEmProcessamento) {
		t.Fatalf("esperava ErrKPIEmProcessamento, obteve: %v", err)
	}
}

// ---------------------------------------------------------------------------
// T020 — US2: consulta das tarefas do KPI (FR-011; contracts §4)
// ---------------------------------------------------------------------------

func tarefaRows() *sqlmock.Rows {
	criacao := time.Date(2026, 11, 25, 14, 30, 0, 0, time.UTC)
	return sqlmock.NewRows([]string{
		"id", "kpi_id", "titulo", "descricao", "data_criacao",
	}).
		AddRow(1, 10, "Revisar processo", "Revisar o monitoramento atual", criacao).
		AddRow(2, 10, "Mapear falhas", "Mapear os motivos de falha", criacao)
}

// A consulta devolve a lista completa em ordem de persistência, convertida
// para o shape do campo `tarefas`.
func TestGetTarefasByKPI_ConverteParaTaskResponse(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador não usado")))

	mock.ExpectQuery("FROM tarefa").WithArgs(uint(10)).WillReturnRows(tarefaRows())

	tarefas, err := svc.GetTarefasByKPI(10)
	if err != nil {
		t.Fatalf("GetTarefasByKPI falhou: %v", err)
	}
	if len(tarefas) != 2 {
		t.Fatalf("esperava 2 tarefas, obteve %d", len(tarefas))
	}
	if tarefas[0].ID != 1 || tarefas[0].Titulo != "Revisar processo" ||
		tarefas[0].Descricao != "Revisar o monitoramento atual" ||
		!tarefas[0].DataCriacao.Equal(time.Date(2026, 11, 25, 14, 30, 0, 0, time.UTC)) {
		t.Errorf("tarefa 1 divergente: %+v", tarefas[0])
	}
	if tarefas[1].ID != 2 || tarefas[1].Titulo != "Mapear falhas" {
		t.Errorf("ordem de inserção não preservada: %+v", tarefas[1])
	}
}

// KPI que nunca gerou: nil — o campo `tarefas` fica omitido (omitempty).
func TestGetTarefasByKPI_NuncaGerou_RetornaNil(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador não usado")))

	mock.ExpectQuery("FROM tarefa").WithArgs(uint(10)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "kpi_id", "titulo", "descricao", "data_criacao",
		}))

	tarefas, err := svc.GetTarefasByKPI(10)
	if err != nil {
		t.Fatalf("GetTarefasByKPI falhou: %v", err)
	}
	if tarefas != nil {
		t.Errorf("esperava nil sem tarefas, obteve %+v", tarefas)
	}
}

// Falha de driver é propagada (RN-14 — o handler responde 500, nunca 200
// incompleto).
func TestGetTarefasByKPI_FalhaDriver_PropagaErro(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador não usado")))

	mock.ExpectQuery("FROM tarefa").WithArgs(uint(10)).
		WillReturnError(errors.New("banco indisponível"))

	if _, err := svc.GetTarefasByKPI(10); err == nil {
		t.Fatal("esperava erro de driver propagado")
	}
}

// ---------------------------------------------------------------------------
// T006 — US1: domínios textuais em requisito_kpi (FR-003/FR-004/FR-005;
// cenários 2–4 da US1; research R2/R3/R7)
// ---------------------------------------------------------------------------

// converterRequisitos grava tipo e categoria como valores de domínio e NÃO
// emite nenhuma query a categoria_nao_funcional (FR-001/FR-003): qualquer
// SELECT ao catálogo estoura como chamada inesperada no sqlmock.
func TestConverterRequisitos_GravaDominiosSemLookupDeCatalogo(t *testing.T) {
	db, mock := newMockDB(t)

	mock.ExpectBegin()
	tx, err := db.Conn.Begin()
	if err != nil {
		t.Fatalf("begin falhou: %v", err)
	}

	gerados := &models.GeneratedRequirements{
		RequisitosTecnicos: []models.RequisitoTecnico{
			{Codigo: "REQ-001", Titulo: "T", Descricao: "D", Prioridade: "ALTA", ComplexidadeEstimada: "MEDIA"},
		},
		RequisitosNaoFuncionais: []models.RequisitoNaoFuncional{
			{Codigo: "REQ-NF-001", Titulo: "NF1", Descricao: "D", Categoria: "SEGURANCA", Prioridade: "MEDIA", ComplexidadeEstimada: "BAIXA"},
			{Codigo: "REQ-NF-002", Titulo: "NF2", Descricao: "D", Categoria: "XYZ", Prioridade: "MEDIA", ComplexidadeEstimada: "BAIXA"},
		},
	}

	linhas, err := converterRequisitos(tx, 10, gerados)
	if err != nil {
		t.Fatalf("esperava sucesso sem lookup de catálogo, obteve erro: %v", err)
	}
	mock.ExpectRollback()
	if err := tx.Rollback(); err != nil {
		t.Fatalf("rollback falhou: %v", err)
	}

	if len(linhas) != 3 {
		t.Fatalf("esperava 3 requisitos, obteve %d", len(linhas))
	}
	if linhas[0].TipoRequisito != models.TipoReqTecnico {
		t.Errorf("técnico deveria gravar %q, obteve %q", models.TipoReqTecnico, linhas[0].TipoRequisito)
	}
	if linhas[0].Categoria != nil {
		t.Errorf("técnico não deveria ter categoria, obteve %q", *linhas[0].Categoria)
	}
	if linhas[1].TipoRequisito != models.TipoReqNaoFuncional {
		t.Errorf("não funcional deveria gravar %q, obteve %q", models.TipoReqNaoFuncional, linhas[1].TipoRequisito)
	}
	if linhas[1].Categoria == nil || *linhas[1].Categoria != "Seguranca" {
		t.Errorf("categoria %q deveria normalizar para %q", "SEGURANCA", "Seguranca")
	}
	if linhas[2].Categoria == nil || *linhas[2].Categoria != "Confiabilidade" {
		t.Errorf("categoria desconhecida deveria cair no default %q", "Confiabilidade")
	}
}

// GetRequisitosByKPI separa técnicos × não funcionais pelo switch em
// linha.TipoRequisito textual, mantendo o shape de negócio de hoje (FR-004).
func TestGetRequisitosByKPI_SeparaPorTipoRequisitoTextual(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("não usado")))

	mock.ExpectQuery(`(?s)SELECT r\.tipo_requisito, r\.codigo, r\.titulo, r\.descricao,\s+r\.categoria, r\.prioridade, r\.complexidade_estimada\s+FROM requisito_kpi r WHERE r\.kpi_id = \?`).
		WillReturnRows(sqlmock.NewRows([]string{
			"tipo_requisito", "codigo", "titulo", "descricao",
			"categoria", "prioridade", "complexidade_estimada",
		}).
			AddRow("TECNICO", "REQ-001", "Titulo T", "Descricao T", nil, "ALTA", "MEDIA").
			AddRow("NAO_FUNCIONAL", "REQ-NF-001", "Titulo NF", "Descricao NF", "Seguranca", "MEDIA", "BAIXA"))

	reqs, err := svc.GetRequisitosByKPI(10)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if reqs == nil {
		t.Fatal("esperava conjunto de requisitos, obteve nil")
	}
	if len(reqs.RequisitosTecnicos) != 1 || len(reqs.RequisitosNaoFuncionais) != 1 {
		t.Fatalf("esperava 1 técnico e 1 não funcional, obteve %d/%d",
			len(reqs.RequisitosTecnicos), len(reqs.RequisitosNaoFuncionais))
	}
	tec := reqs.RequisitosTecnicos[0]
	if tec.Codigo != "REQ-001" || tec.Titulo != "Titulo T" || tec.Descricao != "Descricao T" ||
		tec.Prioridade != "ALTA" || tec.ComplexidadeEstimada != "MEDIA" {
		t.Errorf("shape de negócio do técnico divergente: %+v", tec)
	}
	nf := reqs.RequisitosNaoFuncionais[0]
	if nf.Codigo != "REQ-NF-001" || nf.Categoria != "Seguranca" ||
		nf.Prioridade != "MEDIA" || nf.ComplexidadeEstimada != "BAIXA" {
		t.Errorf("shape de negócio do não funcional divergente: %+v", nf)
	}
}

// ---------------------------------------------------------------------------
// T019 — US2: persistirMetas sem DELETE por ano, com normalização de
// tipo_meta_realizado e realinhamento só do periodo_referencia (FR-006/
// FR-008a/FR-009/FR-013; research R4/R6)
// ---------------------------------------------------------------------------

// FR-006: o merge sem reset NÃO emite `DELETE FROM meta WHERE kpi_id = ? AND
// ano != ?` (a coluna deixou de existir); FR-009/FR-013: tipo_meta_realizado
// é normalizado antes do INSERT ("META" → "META_NUMERICA").
func TestPersistirMetas_SemReset_NaoEmiteDeletePorAnoENormalizaTipoMeta(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador não usado")))

	anoCriacao := models.AnoEmSP(time.Now())
	periodo := fmt.Sprintf("%04d-01", anoCriacao)
	periodoRef := strPtr(periodo)

	mock.ExpectBegin()
	tx, err := db.Conn.Begin()
	if err != nil {
		t.Fatalf("falha ao iniciar tx: %v", err)
	}

	// NENHUM ExpectExec de DELETE: qualquer `DELETE ... ano != ?` estoura como
	// chamada inesperada no sqlmock (ordem estrita Begin → SELECT → INSERT).
	mock.ExpectQuery("FROM meta").
		WillReturnRows(sqlmock.NewRows([]string{"id", "kpi_id", "periodo_referencia"}))
	mock.ExpectExec("INSERT INTO meta").
		WithArgs(uint(10), periodoRef, nil, nil, nil, nil, "META_NUMERICA", nil).
		WillReturnResult(sqlmock.NewResult(101, 1))
	mock.ExpectCommit()

	novas := []models.Meta{
		{PeriodoReferencia: periodoRef, TipoMetaRealizado: "META"},
	}
	if err := svc.persistirMetas(tx, 10, anoCriacao, novas, false); err != nil {
		t.Fatalf("persistirMetas falhou: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit falhou: %v", err)
	}
}

// FR-008a: o prefixo de ano de periodo_referencia é realinhado ao ano de
// criação do KPI (fuso SP); FR-006: nenhum `ano` é gravado como campo próprio
// da meta — mesmo que o modelo devolva anos divergentes.
func TestGerarMetas_RealinhaPeriodoSemGravarAno(t *testing.T) {
	gen := newFakeGenerator("", nil)
	gen.goalsResponse = `{"metas_sugeridas":[
		{"ano":2099,"periodo_referencia":"2099-03","valor_meta_numerica":10,"valor_meta_percentual":null,"valor_meta_min":null,"valor_meta_max":null,"tipo_meta_realizado":"META","observacao":null}
	]}`
	svc := NewKPIService(nil, gen)

	sp, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatalf("fuso America/Sao_Paulo indisponível: %v", err)
	}
	kpi := &models.KPI{
		ID: 10, Nome: "KPI Teste", Objetivo: "Objetivo do KPI",
		DataCriacao: time.Date(2026, 3, 15, 10, 0, 0, 0, sp),
	}

	metas, err := svc.gerarMetas(context.Background(), kpi, nil)
	if err != nil {
		t.Fatalf("gerarMetas falhou: %v", err)
	}
	if len(metas) != 1 {
		t.Fatalf("esperava 1 meta, obteve %d", len(metas))
	}
	if metas[0].PeriodoReferencia == nil || *metas[0].PeriodoReferencia != "2026-03" {
		t.Errorf("periodo_referencia = %v, esperado 2026-03 realinhado ao ano de criação (FR-008a)",
			metas[0].PeriodoReferencia)
	}
	// FR-006: a meta serializada não expõe chave `ano` — mesmo que o modelo
	// tenha enviado `"ano":2099` no payload.
	serializada, err := json.Marshal(metas[0])
	if err != nil {
		t.Fatalf("falha ao serializar meta: %v", err)
	}
	if strings.Contains(string(serializada), `"ano"`) {
		t.Errorf("meta não pode serializar a chave `ano` (FR-006): %s", serializada)
	}
}

// ---------------------------------------------------------------------------
// T032 — US3: converterRequisitos/inserirRequisitoTx SEM `status` e
// `criado_por` (FR-010)
// ---------------------------------------------------------------------------

func TestConverterRequisitos_NaoPreencheStatusNemCriadoPor(t *testing.T) {
	db, mock := newMockDB(t)

	mock.ExpectBegin()
	tx, err := db.Conn.Begin()
	if err != nil {
		t.Fatalf("begin falhou: %v", err)
	}

	gerados := &models.GeneratedRequirements{
		RequisitosTecnicos: []models.RequisitoTecnico{
			{Codigo: "REQ-001", Titulo: "T", Descricao: "D", Prioridade: "ALTA", ComplexidadeEstimada: "MEDIA"},
		},
		RequisitosNaoFuncionais: []models.RequisitoNaoFuncional{
			{Codigo: "REQ-NF-001", Titulo: "NF", Descricao: "D", Categoria: "SEGURANCA",
				Prioridade: "MEDIA", ComplexidadeEstimada: "BAIXA"},
		},
	}

	linhas, err := converterRequisitos(tx, 10, gerados)
	if err != nil {
		t.Fatalf("converterRequisitos falhou: %v", err)
	}
	if len(linhas) != 2 {
		t.Fatalf("esperava 2 linhas, obteve %d", len(linhas))
	}
	for _, l := range linhas {
		// FR-010: a linha convertida não pode expor `Status`/`CriadoPor`
		// (antes: campos preenchidos; depois: removidos do modelo — nenhum
		// aparece na serialização).
		serializada, err := json.Marshal(l)
		if err != nil {
			t.Fatalf("falha ao serializar linha: %v", err)
		}
		if strings.Contains(string(serializada), `"Status"`) ||
			strings.Contains(string(serializada), `"CriadoPor"`) {
			t.Errorf("linha %s não pode expor Status/CriadoPor (FR-010): %s",
				l.Codigo, serializada)
		}
	}

	// inserirRequisitoTx: as regex exigem `data_criacao` no fim da lista de
	// colunas — não casa com o SQL antigo que listava status/criado_por.
	mock.ExpectExec(`(?s)INSERT INTO requisito_kpi\s*\(kpi_id, tipo_requisito, codigo, titulo, descricao,\s*prioridade, complexidade_estimada,\s*data_criacao\)`).
		WillReturnResult(sqlmock.NewResult(1, 1))
	if err := inserirRequisitoTx(tx, &linhas[0]); err != nil {
		t.Fatalf("inserirRequisitoTx (técnico) falhou: %v", err)
	}
	mock.ExpectExec(`(?s)INSERT INTO requisito_kpi\s*\(kpi_id, tipo_requisito, codigo, titulo, descricao,\s*categoria, prioridade, complexidade_estimada,\s*data_criacao\)`).
		WillReturnResult(sqlmock.NewResult(2, 1))
	if err := inserirRequisitoTx(tx, &linhas[1]); err != nil {
		t.Fatalf("inserirRequisitoTx (não funcional) falhou: %v", err)
	}

	mock.ExpectRollback()
	if err := tx.Rollback(); err != nil {
		t.Fatalf("rollback falhou: %v", err)
	}
}

// ---------------------------------------------------------------------------
// T008 — US1: Gerar Tarefas — ordem das pré-condições do research R6
// (FR-002/FR-009/FR-013; contracts/kpi-tasks-api.md §3)
// ---------------------------------------------------------------------------

// expectExisteTarefa enfileira a trava derivada da persistência (R3).
func expectExisteTarefa(mock sqlmock.Sqlmock, kpiID uint, existe bool) {
	valor := 0
	if existe {
		valor = 1
	}
	mock.ExpectQuery("SELECT EXISTS").WithArgs(kpiID).
		WillReturnRows(sqlmock.NewRows([]string{"existe"}).AddRow(valor))
}

// expectCooldownTarefa enfileira a leitura da última etapa TAREFA para a
// barreira de cooldown (só o cooldown da PRÓPRIA etapa gera 409 — §5).
func expectCooldownTarefa(mock sqlmock.Sqlmock, kpiID uint, linhas *sqlmock.Rows) {
	mock.ExpectQuery("FROM trabalho_geracao").WithArgs(kpiID, models.TrabalhoTipoTarefa).
		WillReturnRows(linhas)
}

func TestGerarTarefas_KPInexistente_404(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador não usado")))

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnError(sql.ErrNoRows)

	_, err := svc.GerarTarefas(10)
	if !errors.Is(err, ErrKPINaoEncontrado) {
		t.Fatalf("esperava ErrKPINaoEncontrado, obteve: %v", err)
	}
}

// R6 passo 2: estados sem metas bloqueiam ANTES de qualquer outra checagem
// (nenhum SELECT de tarefa, nenhuma transação, nenhum chamada ao Ollama).
func TestGerarTarefas_SemMetas_409(t *testing.T) {
	casos := []string{
		models.StatusCriado,
		models.StatusGerandoMetas,
		models.StatusFalhaMetas,
	}
	for _, status := range casos {
		t.Run(status, func(t *testing.T) {
			db, mock := newMockDB(t)
			gen := newFakeGenerator("", errors.New("gerador não usado"))
			svc := NewKPIService(db, gen)

			mock.ExpectQuery("k.id, k.indicador_id, k.nome").
				WillReturnRows(kpiIndicadorRowsStatus(10, status, 0, nil, nil))

			_, err := svc.GerarTarefas(10)
			if !errors.Is(err, ErrSemMetasParaTarefas) {
				t.Fatalf("esperava ErrSemMetasParaTarefas, obteve: %v", err)
			}
			// FR-002/SC-004: o Ollama NUNCA é acionado com lista vazia.
			if gen.tasksCalls()+gen.reqsCalls()+gen.goalsCalls() != 0 {
				t.Error("gerador não deveria ser chamado sem metas")
			}
			// ExpectationsWereMet: nenhuma query além da carga do KPI.
		})
	}
}

// R6 passo 3: trava derivada da persistência (≥1 tarefa) → 409 antes do
// claim e da transação.
func TestGerarTarefas_TravaAtiva_409(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador não usado")))

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").
		WillReturnRows(kpiIndicadorRowsStatus(10, models.StatusProcessado, 0, nil, nil))
	expectExisteTarefa(mock, uint(10), true)

	_, err := svc.GerarTarefas(10)
	if !errors.Is(err, ErrTarefasJaGeradas) {
		t.Fatalf("esperava ErrTarefasJaGeradas, obteve: %v", err)
	}
	// Nenhum Begin: a trava rejeita antes de tocar na transação.
}

// R6 passo 4: status GERANDO_TAREFAS (janela entre o aceite e a retirada do
// trabalho pelo agente) → 409 por status, sem depender do claim.
func TestGerarTarefas_StatusGerandoTarefas_409(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador não usado")))

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").
		WillReturnRows(kpiIndicadorRowsStatus(10, models.StatusGerandoTarefas, 0, nil, nil))
	expectExisteTarefa(mock, uint(10), false)

	_, err := svc.GerarTarefas(10)
	if !errors.Is(err, ErrKPIEmProcessamento) {
		t.Fatalf("esperava ErrKPIEmProcessamento, obteve: %v", err)
	}
}

// R6 passo 4: claim ocupado por outra geração (agente ou chamada) → 409.
func TestGerarTarefas_ClaimAtivo_409(t *testing.T) {
	if !TryClaim(10) {
		t.Fatal("setup: claim deveria estar livre")
	}
	defer Release(10)

	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador não usado")))

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").
		WillReturnRows(kpiIndicadorRowsStatus(10, models.StatusProcessado, 0, nil, nil))
	expectExisteTarefa(mock, uint(10), false)

	_, err := svc.GerarTarefas(10)
	if !errors.Is(err, ErrKPIEmProcessamento) {
		t.Fatalf("esperava ErrKPIEmProcessamento, obteve: %v", err)
	}
}

// R6 passo 5: cooldown da etapa TAREFA (trabalho TAREFA em FALHA aguardando
// retentativa) → 409 com a hora elegível.
func TestGerarTarefas_CooldownDaEtapaTarefa_409(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador não usado")))

	ultima := time.Now().Add(-time.Minute)
	mock.ExpectQuery("k.id, k.indicador_id, k.nome").
		WillReturnRows(kpiIndicadorRowsStatus(10, models.StatusProcessado, 0, nil, nil))
	expectExisteTarefa(mock, uint(10), false)
	expectCooldownTarefa(mock, uint(10),
		sqlmock.NewRows([]string{"status", "tentativas_falha", "data_ultima_tentativa"}).
			AddRow(models.TrabalhoFalha, 1, ultima))

	_, err := svc.GerarTarefas(10)
	if !errors.Is(err, ErrCooldownAtivo) {
		t.Fatalf("esperava ErrCooldownAtivo, obteve: %v", err)
	}
}

// §5: cooldown de META/REQUISITO NÃO gera 409 neste endpoint — apenas a
// própria etapa TAREFA bloqueia (KPI em Falha Requisitos segue liberado).
func TestGerarTarefas_CooldownDeOutraEtapa_NaoBloqueia(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador não usado")))

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").
		WillReturnRows(kpiIndicadorRowsStatus(10, models.StatusFalhaRequisitos, 3, nil, nil))
	expectExisteTarefa(mock, uint(10), false)
	// Nenhuma etapa TAREFA ainda → barreira de cooldown não engata.
	expectCooldownTarefa(mock, uint(10), sqlmock.NewRows(
		[]string{"status", "tentativas_falha", "data_ultima_tentativa"}))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE kpi SET status = \\? WHERE id = \\?").
		WithArgs(models.StatusGerandoTarefas, uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO trabalho_geracao").
		WillReturnResult(sqlmock.NewResult(21, 1))
	mock.ExpectCommit()

	ack, err := svc.GerarTarefas(10)
	if err != nil {
		t.Fatalf("cooldown de outra etapa não deveria bloquear: %v", err)
	}
	if ack.Status != models.StatusGerandoTarefas || ack.TrabalhoID != 21 {
		t.Errorf("ack divergente: %+v", ack)
	}
}

// Sucesso: transação única (status GERANDO_TAREFAS + enfileiramento TAREFA),
// ack de exatamente 5 campos e NENHUMA chamada ao Ollama (FR-004).
func TestGerarTarefas_Sucesso_EnfileiraTarefaSemChamarOllama(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator("não deveria ser usado", errors.New("gerador não usado"))
	svc := NewKPIService(db, gen)

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").
		WillReturnRows(kpiIndicadorRowsStatus(10, models.StatusProcessado, 0, nil, nil))
	expectExisteTarefa(mock, uint(10), false)
	expectCooldownTarefa(mock, uint(10), sqlmock.NewRows(
		[]string{"status", "tentativas_falha", "data_ultima_tentativa"}))
	mock.ExpectBegin()
	// FR-003: o aceite projeta GERANDO_TAREFAS na MESMA transação do enqueue.
	mock.ExpectExec("UPDATE kpi SET status = \\? WHERE id = \\?").
		WithArgs(models.StatusGerandoTarefas, uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO trabalho_geracao").
		WithArgs(
			uint(10), models.TrabalhoTipoTarefa, models.TrabalhoOrigemManual,
			false,
			nil, nil, nil, nil, nil, // sem snapshot: tarefa lê metas do banco
			models.TrabalhoPendente, uint(0), nil, nil,
		).
		WillReturnResult(sqlmock.NewResult(17, 1))
	mock.ExpectCommit()

	ack, err := svc.GerarTarefas(10)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve: %v", err)
	}
	if !ack.Success || ack.TrabalhoID != 17 || ack.KPIID != 10 ||
		ack.Status != models.StatusGerandoTarefas ||
		ack.Message != "Geração de tarefas registrada com sucesso" {
		t.Errorf("ack divergente: %+v", ack)
	}
	if gen.tasksCalls()+gen.reqsCalls()+gen.goalsCalls() != 0 {
		t.Errorf("endpoint só enfileira — gerador chamado %d vezes", gen.tasksCalls())
	}
}

// Falha no INSERT: rollback total e erro propagado (Constituição V) —
// nenhum commit parcial.
func TestGerarTarefas_FalhaInsert_Rollback(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador não usado")))

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").
		WillReturnRows(kpiIndicadorRowsStatus(10, models.StatusProcessado, 0, nil, nil))
	expectExisteTarefa(mock, uint(10), false)
	expectCooldownTarefa(mock, uint(10), sqlmock.NewRows(
		[]string{"status", "tentativas_falha", "data_ultima_tentativa"}))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE kpi SET status = \\? WHERE id = \\?").
		WithArgs(models.StatusGerandoTarefas, uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO trabalho_geracao").
		WillReturnError(errors.New("banco em manutenção"))
	mock.ExpectRollback()

	_, err := svc.GerarTarefas(10)
	if err == nil {
		t.Fatal("esperava erro de persistência propagado")
	}
	if !strings.Contains(err.Error(), "erro ao enfileirar") {
		t.Errorf("mensagem de erro inesperada: %v", err)
	}
	// ExpectationsWereMet valida o Rollback (sem commit).
}

// ---------------------------------------------------------------------------
// T009 — US1: execução da etapa TAREFA — prompt, parse estrito, dedup e
// transições (FR-003/FR-005/FR-006/FR-008/FR-010; contracts §6)
// ---------------------------------------------------------------------------

// tarefasJSON é uma resposta válida do Ollama para a etapa de tarefas
// (shape exigido por FR-005/contracts §6).
const tarefasJSON = `{"tarefas":[{"titulo":"Revisar processo","descricao":"Revisar o atual processo de falhas"},{"titulo":"Mapear causas","descricao":"Mapear as principais causas de falha"}]}`

// metasPromptRows monta o resultset de ListarMetasPorKPI com 1 meta — base
// do prompt em lista numerada (FR-005).
func metasPromptRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "kpi_id", "periodo_referencia", "valor_meta_numerica",
		"valor_meta_percentual", "valor_meta_min", "valor_meta_max",
		"tipo_meta_realizado", "observacao",
	}).AddRow(1, uint(10), "2026-01", nil, nil, nil, nil,
		"META_NUMERICA", "Reduzir falhas")
}

// expectFalhaEtapaTarefa espelha a falha da etapa TAREFA com motivo livre
// (AnyArg): os testes de parse validam o prefixo PT-BR via erro retornado.
func expectFalhaEtapaTarefa(mock sqlmock.Sqlmock, trabalhoID, kpiID uint) {
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE trabalho_geracao SET status = \?, tentativas_falha = tentativas_falha \+ 1, ultimo_erro = \?, data_ultima_tentativa = NOW\(\) WHERE id = \?`).
		WithArgs(models.TrabalhoFalha, sqlmock.AnyArg(), trabalhoID).
		WillReturnResult(sqlmock.NewResult(0, 1))
	// FR-010: em falha o KPI volta para PROCESSADO (não "Falha Tarefas").
	mock.ExpectExec(`UPDATE kpi SET status = \?, ultimo_erro = \?, tentativas_falha = tentativas_falha \+ 1 WHERE id = \?`).
		WithArgs(models.StatusProcessado, sqlmock.AnyArg(), kpiID).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
}

// Fluxo feliz: prompt em lista numerada → parse → dedup → persistência e
// conclusão PROCESSADO + CONCLUIDO na MESMA transação (SC-009), com a
// projeção GERANDO_TAREFAS no início (FR-003).
func TestExecutarEtapa_Tarefa_PromptNumeradoPersisteEConclui(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator("", nil)
	gen.tasksResponse = tarefasJSON
	svc := NewKPIService(db, gen)

	trabalho := &models.TrabalhoGeracao{
		ID: 5, KPIID: 10, Tipo: models.TrabalhoTipoTarefa,
		Status: models.TrabalhoPendente, Reset: false,
	}

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
	// FR-003: início da etapa projeta GERANDO_TAREFAS (T015).
	expectIniciarEtapa(mock, 5, 10, models.StatusGerandoTarefas)
	mock.ExpectQuery("FROM meta").WithArgs(uint(10)).WillReturnRows(metasPromptRows())

	// Conclusão: dedup na MESMA transação do CONCLUIDO + PROCESSADO.
	mock.ExpectBegin()
	mock.ExpectQuery("FROM tarefa").WithArgs(uint(10)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "kpi_id", "titulo", "descricao", "data_criacao",
		}))
	mock.ExpectExec("INSERT INTO tarefa").
		WithArgs(uint(10), "Revisar processo", "Revisar o atual processo de falhas").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO tarefa").
		WithArgs(uint(10), "Mapear causas", "Mapear as principais causas de falha").
		WillReturnResult(sqlmock.NewResult(2, 1))
	mock.ExpectExec(`UPDATE trabalho_geracao SET status = \? WHERE id = \?`).
		WithArgs(models.TrabalhoConcluido, uint(5)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE kpi SET status = \?, tentativas_falha = 0, ultimo_erro = NULL, data_ultima_tentativa = NOW\(\) WHERE id = \?`).
		WithArgs(models.StatusProcessado, uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if err := svc.ExecutarEtapa(context.Background(), trabalho); err != nil {
		t.Fatalf("esperava sucesso na etapa de tarefas, obteve: %v", err)
	}

	// FR-005: lista numerada com título em negrito + cláusula de JSON.
	if !strings.Contains(gen.lastTasksPrompt, "1. **2026-01**: Reduzir falhas") {
		t.Errorf("prompt sem a lista numerada no estilo definido: %q", gen.lastTasksPrompt)
	}
	if !strings.Contains(gen.lastTasksPrompt, `{"tarefas"`) {
		t.Errorf("prompt sem a cláusula de saída JSON: %q", gen.lastTasksPrompt)
	}
	if gen.tasksCalls() != 1 {
		t.Errorf("esperava exatamente 1 chamada ao Ollama, obteve %d", gen.tasksCalls())
	}
}

// FR-006/contracts §6: qualquer desvio do JSON estrito = falha da etapa com
// ZERO tarefas parciais persistidas (nada de INSERT entre o parse e o fim).
func TestExecutarEtapa_Tarefa_RespostaForaDoContrato_FalhaSemPersistir(t *testing.T) {
	casos := []struct {
		nome     string
		resposta string
	}{
		{"texto sem JSON", "gerador respondeu prosa livre"},
		{"sem a chave tarefas", `{"outras_chaves":[]}`},
		{"descricao ausente", `{"tarefas":[{"titulo":"Só o título"}]}`},
		{"titulo ausente", `{"tarefas":[{"descricao":"Só a descrição"}]}`},
		{"titulo excede 255", `{"tarefas":[{"titulo":"` + strings.Repeat("a", 256) + `","descricao":"D"}]}`},
		{"descricao excede 500", `{"tarefas":[{"titulo":"T","descricao":"` + strings.Repeat("b", 501) + `"}]}`},
		{"tipo errado no campo", `{"tarefas":[{"titulo":123,"descricao":"D"}]}`},
	}
	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			db, mock := newMockDB(t)
			gen := newFakeGenerator("", nil)
			gen.tasksResponse = tc.resposta
			svc := NewKPIService(db, gen)

			trabalho := &models.TrabalhoGeracao{
				ID: 6, KPIID: 10, Tipo: models.TrabalhoTipoTarefa,
				Status: models.TrabalhoPendente, Reset: false,
			}

			mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
			expectIniciarEtapa(mock, 6, 10, models.StatusGerandoTarefas)
			mock.ExpectQuery("FROM meta").WithArgs(uint(10)).WillReturnRows(metasPromptRows())
			// Direto para o espelho de falha: NENHUM SELECT/INSERT de tarefa.
			expectFalhaEtapaTarefa(mock, 6, 10)

			err := svc.ExecutarEtapa(context.Background(), trabalho)
			if err == nil {
				t.Fatal("esperava falha da etapa para resposta fora do contrato")
			}
			if !strings.Contains(err.Error(), "Falha ao gerar tarefas") {
				t.Errorf("erro deveria citar o motivo PT-BR da etapa, obteve: %v", err)
			}
		})
	}
}

// contracts §6: resposta final com 0 tarefas válidas CONCLUI sem travar —
// trabalho CONCLUIDO, KPI PROCESSADO e nenhum INSERT de tarefa.
func TestExecutarEtapa_Tarefa_RespostaVazia_ConcluiSemTravar(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator("", nil)
	gen.tasksResponse = `{"tarefas":[]}`
	svc := NewKPIService(db, gen)

	trabalho := &models.TrabalhoGeracao{
		ID: 7, KPIID: 10, Tipo: models.TrabalhoTipoTarefa,
		Status: models.TrabalhoPendente, Reset: false,
	}

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
	expectIniciarEtapa(mock, 7, 10, models.StatusGerandoTarefas)
	mock.ExpectQuery("FROM meta").WithArgs(uint(10)).WillReturnRows(metasPromptRows())
	mock.ExpectBegin()
	mock.ExpectQuery("FROM tarefa").WithArgs(uint(10)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "kpi_id", "titulo", "descricao", "data_criacao",
		}))
	// NENHUM ExpectExec de INSERT INTO tarefa: um INSERT estouraria como
	// chamada inesperada e desalinhas o UPDATE do CONCLUIDO.
	mock.ExpectExec(`UPDATE trabalho_geracao SET status = \? WHERE id = \?`).
		WithArgs(models.TrabalhoConcluido, uint(7)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE kpi SET status = \?, tentativas_falha = 0, ultimo_erro = NULL, data_ultima_tentativa = NOW\(\) WHERE id = \?`).
		WithArgs(models.StatusProcessado, uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if err := svc.ExecutarEtapa(context.Background(), trabalho); err != nil {
		t.Fatalf("resposta com 0 tarefas deveria concluir sem erro: %v", err)
	}
}

// FR-002 na execução (defesa em profundidade): KPI sem metas NÃO aciona o
// Ollama — falha da etapa com motivo PT-BR.
func TestExecutarEtapa_Tarefa_SemMetas_NaoChamaOllama(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator(tarefasJSON, nil)
	svc := NewKPIService(db, gen)

	trabalho := &models.TrabalhoGeracao{
		ID: 8, KPIID: 10, Tipo: models.TrabalhoTipoTarefa,
		Status: models.TrabalhoPendente, Reset: false,
	}

	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
	expectIniciarEtapa(mock, 8, 10, models.StatusGerandoTarefas)
	mock.ExpectQuery("FROM meta").WithArgs(uint(10)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "kpi_id", "periodo_referencia", "valor_meta_numerica",
			"valor_meta_percentual", "valor_meta_min", "valor_meta_max",
			"tipo_meta_realizado", "observacao",
		}))
	expectFalhaEtapaTarefa(mock, 8, 10)

	err := svc.ExecutarEtapa(context.Background(), trabalho)
	if err == nil {
		t.Fatal("esperava falha da etapa sem metas")
	}
	if !strings.Contains(err.Error(), "nenhuma meta registrada") {
		t.Errorf("erro deveria citar a falta de metas, obteve: %v", err)
	}
	if gen.tasksCalls() != 0 {
		t.Errorf("Ollama não pode ser acionado sem metas (FR-002), obteve %d chamadas",
			gen.tasksCalls())
	}
}

// FR-008/R2 camada 1: existentes do KPI + intra-resposta são descartados —
// apenas as distintas chegam ao INSERT (primeira ocorrência vence).
func TestPersistirTarefas_DedupExistenteEIntraResposta(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, newFakeGenerator("", errors.New("gerador não usado")))

	mock.ExpectBegin()
	tx, err := db.Conn.Begin()
	if err != nil {
		t.Fatalf("begin falhou: %v", err)
	}

	mock.ExpectQuery("FROM tarefa").WithArgs(uint(10)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "kpi_id", "titulo", "descricao", "data_criacao",
		}).AddRow(1, 10, "Existente", "Já existe no banco", time.Now()))
	// Só a nova distinta é inserida — 1 INSERT esperado.
	mock.ExpectExec("INSERT INTO tarefa").
		WithArgs(uint(10), "Nova", "Descrição nova ainda não gravada").
		WillReturnResult(sqlmock.NewResult(2, 1))

	novas := []models.Tarefa{
		{KPIID: 10, Titulo: "Duplicada", Descricao: "Já existe no banco"}, // existente
		{KPIID: 10, Titulo: "Nova", Descricao: "Descrição nova ainda não gravada"},
		{KPIID: 10, Titulo: "Repetida", Descricao: "Descrição nova ainda não gravada"}, // intra
	}
	if err := svc.persistirTarefas(tx, 10, novas); err != nil {
		t.Fatalf("persistirTarefas falhou: %v", err)
	}

	mock.ExpectRollback()
	if err := tx.Rollback(); err != nil {
		t.Fatalf("rollback falhou: %v", err)
	}
}

// ---------------------------------------------------------------------------
// T015 — US1: IniciarEtapa projeta GERANDO_TAREFAS para a etapa TAREFA
// (FR-003; data-model §2)
// ---------------------------------------------------------------------------

func TestEtapa_IniciarProjetaGerandoTarefas(t *testing.T) {
	db, mock := newMockDB(t)
	svc := NewKPIService(db, &explodeGenerator{t: t})

	trabalho := &models.TrabalhoGeracao{
		ID: 5, KPIID: 10, Tipo: models.TrabalhoTipoTarefa,
		Status: models.TrabalhoPendente,
	}
	expectIniciarEtapa(mock, 5, 10, models.StatusGerandoTarefas)

	if err := svc.IniciarEtapa(trabalho); err != nil {
		t.Fatalf("esperava sucesso, obteve: %v", err)
	}
}
