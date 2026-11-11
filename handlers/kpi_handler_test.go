package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/mux"

	"kpi-requirement-generator/models"
)

// ---------------------------------------------------------------------------
// Fake de fronteira: implementa KPIProvider (Constituição, Princípio III)
// ---------------------------------------------------------------------------

type fakeKPIProvider struct {
	createFn func(*models.CreateKPIRequest) (*models.CompleteKPIResponse, error)
	getFn    func(uint) (*models.KPI, []models.Meta, error)
	genFn    func(uint) (*models.GeneratedRequirements, error)
	listFn   func() ([]models.KPIResponse, error)
}

func (f *fakeKPIProvider) CreateKPIWithMetasAndGenerateRequirements(req *models.CreateKPIRequest) (*models.CompleteKPIResponse, error) {
	if f.createFn == nil {
		t := "CreateKPIWithMetasAndGenerateRequirements não deveria ser chamado"
		panic(t)
	}
	return f.createFn(req)
}

func (f *fakeKPIProvider) GetKPIWithMetas(kpiID uint) (*models.KPI, []models.Meta, error) {
	if f.getFn == nil {
		panic("GetKPIWithMetas não deveria ser chamado")
	}
	return f.getFn(kpiID)
}

func (f *fakeKPIProvider) GenerateRequirementsForExistingKPI(kpiID uint) (*models.GeneratedRequirements, error) {
	if f.genFn == nil {
		panic("GenerateRequirementsForExistingKPI não deveria ser chamado")
	}
	return f.genFn(kpiID)
}

func (f *fakeKPIProvider) GetAllKPIs() ([]models.KPIResponse, error) {
	if f.listFn == nil {
		panic("GetAllKPIs não deveria ser chamado")
	}
	return f.listFn()
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

const validCreateBody = `{
	"nome": "KPI Teste",
	"descricao": "Descrição do KPI",
	"indicador_id": 1,
	"tipo_meta": "MAIOR",
	"periodicidade": "MENSAL",
	"metas": [{"ano": 2026, "periodo_referencia": "2026-01", "tipo_meta_realizado": "REAL"}]
}`

func doRequest(t *testing.T, h http.HandlerFunc, method, body string, urlVars map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, "/test", reader)
	if urlVars != nil {
		req = mux.SetURLVars(req, urlVars)
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]interface{} {
	t.Helper()
	var payload map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("corpo da resposta não é JSON válido: %v (corpo: %s)", err, rec.Body.String())
	}
	return payload
}

// captureLog redireciona a saída do log global para validação de observabilidade
// (os handlers são a única saída do detalhe de erro em respostas 304).
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	return &buf
}

func successCreateResponse() *models.CompleteKPIResponse {
	return &models.CompleteKPIResponse{
		KPI: &models.KPIResponse{
			ID: 10, Nome: "KPI Teste", IndicadorID: 1,
			TipoMeta: "MAIOR", Periodicidade: "MENSAL", CreatedAt: time.Now(),
		},
		Metas: []models.MetaResponse{
			{ID: 100, Ano: 2026, TipoMetaRealizado: "REAL"},
		},
		Success: true,
		Message: "KPI e metas criados com sucesso",
	}
}

// ---------------------------------------------------------------------------
// POST /kpis — contrato de entrada e condicionais de erro (FR-003)
// ---------------------------------------------------------------------------

func TestCreateKPI_JSONInvalido(t *testing.T) {
	h := NewKPIHandler(&fakeKPIProvider{}).CreateKPIWithMetas
	rec := doRequest(t, h, http.MethodPost, "{isso não é json", nil)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, obteve %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type esperado application/json, obteve %q", ct)
	}
	body := decodeBody(t, rec)
	if body["success"] != false {
		t.Errorf("esperava success=false, obteve %v", body["success"])
	}
	if msg, _ := body["error"].(string); !strings.Contains(msg, "JSON inválido") {
		t.Errorf("erro deveria citar JSON inválido, obteve %q", msg)
	}
	if _, ok := body["timestamp"]; !ok {
		t.Errorf("resposta de erro deveria conter timestamp")
	}
}

func TestCreateKPI_BodyVazio(t *testing.T) {
	h := NewKPIHandler(&fakeKPIProvider{}).CreateKPIWithMetas
	rec := doRequest(t, h, http.MethodPost, "", nil)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, obteve %d", rec.Code)
	}
	body := decodeBody(t, rec)
	if body["success"] != false {
		t.Errorf("esperava success=false")
	}
}

func TestCreateKPI_CamposObrigatorios(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		errPart string
	}{
		{"sem nome", `{"indicador_id":1,"tipo_meta":"MAIOR","periodicidade":"MENSAL"}`, "campo 'nome' é obrigatório"},
		{"sem indicador_id", `{"nome":"KPI","tipo_meta":"MAIOR","periodicidade":"MENSAL"}`, "campo 'indicador_id' é obrigatório"},
		{"sem tipo_meta", `{"nome":"KPI","indicador_id":1,"periodicidade":"MENSAL"}`, "campo 'tipo_meta' é obrigatório"},
		{"sem periodicidade", `{"nome":"KPI","indicador_id":1,"tipo_meta":"MAIOR"}`, "campo 'periodicidade' é obrigatório"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := NewKPIHandler(&fakeKPIProvider{}).CreateKPIWithMetas
			rec := doRequest(t, h, http.MethodPost, tc.body, nil)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("esperava 400, obteve %d", rec.Code)
			}
			body := decodeBody(t, rec)
			msg, _ := body["error"].(string)
			if !strings.Contains(msg, tc.errPart) {
				t.Errorf("erro deveria conter %q, obteve %q", tc.errPart, msg)
			}
			// fake panic se o serviço fosse chamado: validação precede serviço
		})
	}
}

func TestCreateKPI_ErroServico(t *testing.T) {
	logs := captureLog(t)
	fake := &fakeKPIProvider{
		createFn: func(req *models.CreateKPIRequest) (*models.CompleteKPIResponse, error) {
			return nil, errors.New("indicador com ID 99 não encontrado")
		},
	}
	h := NewKPIHandler(fake).CreateKPIWithMetas
	rec := doRequest(t, h, http.MethodPost, validCreateBody, nil)

	// Condicionais de tratativa de erro: 304 sem corpo (HTTP não transporta
	// corpo em 304) e o detalhe registrado em log (docs/endpoints.md §POST /kpis)
	if rec.Code != http.StatusNotModified {
		t.Errorf("esperava 304, obteve %d", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("304 deveria ter corpo vazio, obteve %q", rec.Body.String())
	}
	if !strings.Contains(logs.String(), "Falha ao inserir dados:") {
		t.Errorf("detalhe do erro deveria estar no log, obteve %q", logs.String())
	}
	if strings.Contains(logs.String(), "Erro ao encode JSON") {
		t.Errorf("não deveria tentar codificar corpo de 304: %q", logs.String())
	}
}

func TestCreateKPI_Sucesso(t *testing.T) {
	var received *models.CreateKPIRequest
	fake := &fakeKPIProvider{
		createFn: func(req *models.CreateKPIRequest) (*models.CompleteKPIResponse, error) {
			received = req
			return successCreateResponse(), nil
		},
	}
	h := NewKPIHandler(fake).CreateKPIWithMetas
	rec := doRequest(t, h, http.MethodPost, validCreateBody, nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	if body["success"] != true {
		t.Errorf("esperava success=true")
	}
	kpi, _ := body["kpi"].(map[string]interface{})
	if kpi == nil || kpi["id"].(float64) != 10 {
		t.Errorf("kpi.id esperado 10, obteve %v", body["kpi"])
	}
	metas, _ := body["metas"].([]interface{})
	if len(metas) != 1 {
		t.Errorf("esperava 1 meta, obteve %d", len(metas))
	}
	if msg, _ := body["message"].(string); msg != "KPI e metas criados com sucesso" {
		t.Errorf("message divergente: %q", msg)
	}
	// contrato: payload decodificado chega íntegro ao serviço
	if received == nil || received.Nome != "KPI Teste" || received.IndicadorID != 1 ||
		len(received.Metas) != 1 || received.Metas[0].Ano != 2026 {
		t.Errorf("request repassado ao serviço divergente: %+v", received)
	}
}

func TestCreateKPI_OpcionaisNulos(t *testing.T) {
	body := `{
		"nome": "KPI",
		"descricao": null,
		"indicador_id": 1,
		"tipo_meta": "MAIOR",
		"periodicidade": "MENSAL",
		"formula_calculo": null,
		"unidade_medida_kpi": null,
		"metas": [{"ano": 2026, "periodo_referencia": "2026-01", "tipo_meta_realizado": "REAL",
			"valor_meta_numerica": null, "valor_meta_percentual": null, "observacao": null}]
	}`
	fake := &fakeKPIProvider{
		createFn: func(req *models.CreateKPIRequest) (*models.CompleteKPIResponse, error) {
			return successCreateResponse(), nil
		},
	}
	h := NewKPIHandler(fake).CreateKPIWithMetas
	rec := doRequest(t, h, http.MethodPost, body, nil)

	if rec.Code != http.StatusOK {
		t.Errorf("esperava 200 com opcionais nulos, obteve %d", rec.Code)
	}
}

// ---------------------------------------------------------------------------
// GET /kpis
// ---------------------------------------------------------------------------

func TestGetAllKPIs_Sucesso(t *testing.T) {
	fake := &fakeKPIProvider{
		listFn: func() ([]models.KPIResponse, error) {
			return []models.KPIResponse{
				{ID: 2, Nome: "KPI B", IndicadorID: 1, TipoMeta: "MAIOR", Periodicidade: "MENSAL", CreatedAt: time.Now()},
				{ID: 1, Nome: "KPI A", IndicadorID: 1, TipoMeta: "MENOR", Periodicidade: "ANUAL", CreatedAt: time.Now()},
			}, nil
		},
	}
	h := NewKPIHandler(fake).GetAllKPIs
	rec := doRequest(t, h, http.MethodGet, "", nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d", rec.Code)
	}
	body := decodeBody(t, rec)
	if body["success"] != true {
		t.Errorf("esperava success=true")
	}
	if body["count"].(float64) != 2 {
		t.Errorf("count esperado 2, obteve %v", body["count"])
	}
	data, _ := body["data"].([]interface{})
	if len(data) != 2 {
		t.Errorf("esperava 2 itens em data, obteve %d", len(data))
	}
}

func TestGetAllKPIs_Vazio(t *testing.T) {
	fake := &fakeKPIProvider{
		listFn: func() ([]models.KPIResponse, error) {
			return nil, nil
		},
	}
	h := NewKPIHandler(fake).GetAllKPIs
	rec := doRequest(t, h, http.MethodGet, "", nil)

	if rec.Code != http.StatusOK {
		t.Errorf("esperava 200, obteve %d", rec.Code)
	}
	body := decodeBody(t, rec)
	if body["count"].(float64) != 0 {
		t.Errorf("count esperado 0, obteve %v", body["count"])
	}
}

func TestGetAllKPIs_ErroServico(t *testing.T) {
	fake := &fakeKPIProvider{
		listFn: func() ([]models.KPIResponse, error) {
			return nil, errors.New("banco indisponível")
		},
	}
	h := NewKPIHandler(fake).GetAllKPIs
	rec := doRequest(t, h, http.MethodGet, "", nil)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("esperava 500, obteve %d", rec.Code)
	}
	body := decodeBody(t, rec)
	msg, _ := body["error"].(string)
	if !strings.Contains(msg, "Erro ao buscar KPIs:") {
		t.Errorf("erro deveria ter prefixo 'Erro ao buscar KPIs:', obteve %q", msg)
	}
}

// ---------------------------------------------------------------------------
// GET /kpis/{id}
// ---------------------------------------------------------------------------

func TestGetKPI_IDInvalido(t *testing.T) {
	h := NewKPIHandler(&fakeKPIProvider{}).GetKPI
	rec := doRequest(t, h, http.MethodGet, "", map[string]string{"id": "abc"})

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, obteve %d", rec.Code)
	}
	body := decodeBody(t, rec)
	if msg, _ := body["error"].(string); msg != "ID inválido" {
		t.Errorf("erro esperado 'ID inválido', obteve %q", msg)
	}
}

func TestGetKPI_NaoEncontrado(t *testing.T) {
	fake := &fakeKPIProvider{
		getFn: func(id uint) (*models.KPI, []models.Meta, error) {
			return nil, nil, errors.New("sql: no rows in result set")
		},
	}
	h := NewKPIHandler(fake).GetKPI
	rec := doRequest(t, h, http.MethodGet, "", map[string]string{"id": "999"})

	if rec.Code != http.StatusNotFound {
		t.Errorf("esperava 404, obteve %d", rec.Code)
	}
	body := decodeBody(t, rec)
	msg, _ := body["error"].(string)
	if !strings.Contains(msg, "KPI não encontrado:") {
		t.Errorf("erro deveria ter prefixo 'KPI não encontrado:', obteve %q", msg)
	}
}

func TestGetKPI_Sucesso(t *testing.T) {
	fake := &fakeKPIProvider{
		getFn: func(id uint) (*models.KPI, []models.Meta, error) {
			if id != 10 {
				t.Errorf("ID repassado ao serviço: %d, esperado 10", id)
			}
			kpi := &models.KPI{
				ID: 10, IndicadorID: 1, Nome: "KPI Teste",
				TipoMeta: "MAIOR", Periodicidade: "MENSAL", Ativo: true,
				DataCriacao: time.Now(),
			}
			metas := []models.Meta{
				{ID: 100, KPIID: 10, Ano: 2026, TipoMetaRealizado: "REAL"},
			}
			return kpi, metas, nil
		},
	}
	h := NewKPIHandler(fake).GetKPI
	rec := doRequest(t, h, http.MethodGet, "", map[string]string{"id": "10"})

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d", rec.Code)
	}
	body := decodeBody(t, rec)
	if body["success"] != true {
		t.Errorf("esperava success=true")
	}
	kpi, _ := body["kpi"].(map[string]interface{})
	if kpi == nil || kpi["id"].(float64) != 10 || kpi["nome"] != "KPI Teste" {
		t.Errorf("kpi divergente: %v", body["kpi"])
	}
	metas, _ := body["metas"].([]interface{})
	if len(metas) != 1 {
		t.Errorf("esperava 1 meta, obteve %d", len(metas))
	}
}

// ---------------------------------------------------------------------------
// POST /kpis/{id}/generate-requirements
// ---------------------------------------------------------------------------

func TestGenerate_IDInvalido(t *testing.T) {
	h := NewKPIHandler(&fakeKPIProvider{}).GenerateRequirementsForKPI
	rec := doRequest(t, h, http.MethodPost, "", map[string]string{"id": "xyz"})

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, obteve %d", rec.Code)
	}
	body := decodeBody(t, rec)
	if msg, _ := body["error"].(string); msg != "ID inválido" {
		t.Errorf("erro esperado 'ID inválido', obteve %q", msg)
	}
}

func TestGenerate_ErroServico(t *testing.T) {
	logs := captureLog(t)
	fake := &fakeKPIProvider{
		genFn: func(id uint) (*models.GeneratedRequirements, error) {
			return nil, errors.New("ollama fora do ar")
		},
	}
	h := NewKPIHandler(fake).GenerateRequirementsForKPI
	rec := doRequest(t, h, http.MethodPost, "", map[string]string{"id": "10"})

	// 304 sem corpo + detalhe no log (único canal — o service não loga)
	if rec.Code != http.StatusNotModified {
		t.Errorf("esperava 304, obteve %d", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("304 deveria ter corpo vazio, obteve %q", rec.Body.String())
	}
	if !strings.Contains(logs.String(), "Erro ao gerar requisitos:") {
		t.Errorf("detalhe do erro deveria estar no log, obteve %q", logs.String())
	}
}

func TestGenerate_Sucesso(t *testing.T) {
	var reqs models.GeneratedRequirements
	if err := json.Unmarshal([]byte(
		`{"kpi_analisado":{"id":10,"nome":"KPI","tipo_meta":"MAIOR","periodicidade":"MENSAL"},`+
			`"requisitos_tecnicos":[{"codigo":"REQ-001","titulo":"T","descricao":"D","prioridade":"ALTA","complexidade_estimada":"MEDIA"}],`+
			`"requisitos_nao_funcionais":[],"metas_sugeridas":[],"criterios_aceitacao":[]}`,
	), &reqs); err != nil {
		t.Fatalf("setup inválido: %v", err)
	}

	fake := &fakeKPIProvider{
		genFn: func(id uint) (*models.GeneratedRequirements, error) {
			if id != 10 {
				t.Errorf("ID repassado: %d, esperado 10", id)
			}
			return &reqs, nil
		},
	}
	h := NewKPIHandler(fake).GenerateRequirementsForKPI
	rec := doRequest(t, h, http.MethodPost, "", map[string]string{"id": "10"})

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	if body["success"] != true {
		t.Errorf("esperava success=true")
	}
	if body["kpi_id"].(float64) != 10 {
		t.Errorf("kpi_id esperado 10, obteve %v", body["kpi_id"])
	}
	requisitos, _ := body["requisitos"].(map[string]interface{})
	if requisitos == nil {
		t.Fatalf("campo requisitos ausente: %s", rec.Body.String())
	}
	tecnicos, _ := requisitos["requisitos_tecnicos"].([]interface{})
	if len(tecnicos) != 1 {
		t.Errorf("esperava 1 requisito técnico, obteve %d", len(tecnicos))
	}
	if msg, _ := body["message"].(string); msg != "Requisitos gerados com sucesso" {
		t.Errorf("message divergente: %q", msg)
	}
}

// ---------------------------------------------------------------------------
// GET /health
// ---------------------------------------------------------------------------

func TestHealthCheck(t *testing.T) {
	h := NewKPIHandler(&fakeKPIProvider{}).HealthCheck
	rec := doRequest(t, h, http.MethodGet, "", nil)

	if rec.Code != http.StatusOK {
		t.Errorf("esperava 200, obteve %d", rec.Code)
	}
	body := decodeBody(t, rec)
	if body["status"] != "healthy" {
		t.Errorf("status esperado 'healthy', obteve %v", body["status"])
	}
	if body["service"] != "kpi-requirement-generator" {
		t.Errorf("service divergente: %v", body["service"])
	}
}
