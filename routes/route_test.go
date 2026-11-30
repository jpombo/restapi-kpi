package routes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kpi-requirement-generator/handlers"
	"kpi-requirement-generator/models"
)

// fakeProvider minimal para montar o handler sem serviço real.
type fakeProvider struct{}

func (f *fakeProvider) CreateKPIWithMetasAndGenerateRequirements(*models.CreateKPIRequest) (*models.CreateKPIResponse, error) {
	return nil, nil
}

func (f *fakeProvider) GetKPIWithMetas(uint) (*models.KPI, []models.Meta, error) {
	return nil, nil, nil
}

func (f *fakeProvider) GetRequisitosByKPI(uint) (*models.GeneratedRequirements, error) {
	return nil, nil
}

func (f *fakeProvider) GetTarefasByKPI(uint) ([]models.TaskResponse, error) {
	return nil, nil
}

func (f *fakeProvider) GetAllKPIs() ([]models.KPIResponse, error) {
	return nil, nil
}

func (f *fakeProvider) GerarEstrutura(*models.GerarEstruturaRequest, uint) (*models.GerarEstruturaResponse, error) {
	return nil, nil
}

func (f *fakeProvider) GerarTarefas(rotaID uint) (*models.GerarTarefasResponse, error) {
	return &models.GerarTarefasResponse{
		Success:    true,
		Message:    "Geração de tarefas registrada com sucesso",
		TrabalhoID: 1,
		KPIID:      rotaID,
		Status:     models.StatusGerandoTarefas,
	}, nil
}

// BL-0014 (corrigido): 404 do mux (corpo texto) não pode sair com
// Content-Type application/json — o header só é setado nos responders
// do serviço.
func TestRotaInexistente_ContentTypeNaoEJSON(t *testing.T) {
	router := SetupRoutes(handlers.NewKPIHandler(&fakeProvider{}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/rota-inexistente", nil)
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("esperava 404, obteve %d", rec.Code)
	}
	ct := rec.Header().Get("Content-Type")
	if strings.Contains(ct, "application/json") {
		t.Errorf("404 do mux não pode declarar application/json, obteve %q", ct)
	}
	body := strings.TrimSpace(rec.Body.String())
	if body != "" && body[0] == '{' {
		t.Errorf("corpo do 404 do mux não deveria parecer JSON: %q", body)
	}
}

// BL-0014: método não permitido (mux responde 404/405 conforme config) —
// corpo texto não pode sair com Content-Type application/json.
func TestMetodoNaoPermitido_ContentTypeNaoEJSON(t *testing.T) {
	router := SetupRoutes(handlers.NewKPIHandler(&fakeProvider{}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/kpis", nil)
	router.ServeHTTP(rec, req)

	// gorilla/mux sem MethodNotAllowedHandler responde 404 para método
	// divergente em rota existente; o ponto do BL-0014 é o Content-Type.
	if rec.Code != http.StatusMethodNotAllowed && rec.Code != http.StatusNotFound {
		t.Fatalf("esperava 404/405, obteve %d", rec.Code)
	}
	ct := rec.Header().Get("Content-Type")
	if strings.Contains(ct, "application/json") {
		t.Errorf("resposta do mux não pode declarar application/json, obteve %q (status %d)", ct, rec.Code)
	}
}

// Respostas do serviço (respondWithJSON) continuam com application/json.
func TestRotaServico_ContentTypeJSON(t *testing.T) {
	router := SetupRoutes(handlers.NewKPIHandler(&fakeProvider{}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200 no health, obteve %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("resposta do serviço deveria ser application/json, obteve %q", ct)
	}
}

// T017 — US1: POST /api/v1/kpis/{id}/generate-tasks registrada no
// subrouter /api/v1 (FR-001; contracts §3) e respondendo o ack.
func TestRotaGerarTarefas_RegistradaSobApiV1(t *testing.T) {
	router := SetupRoutes(handlers.NewKPIHandler(&fakeProvider{}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/kpis/42/generate-tasks", nil)
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("ack deveria ser application/json, obteve %q", ct)
	}
	body := strings.TrimSpace(rec.Body.String())
	for _, esperado := range []string{
		`"success":true`, `"kpi_id":42`, `"trabalho_id":1`,
		`"status":"GERANDO_TAREFAS"`,
	} {
		if !strings.Contains(body, esperado) {
			t.Errorf("ack sem %s: %s", esperado, body)
		}
	}
}

// Sem corpo de requisição: id não numérico → 400 "ID inválido" (FR-013).
func TestRotaGerarTarefas_IDInvalido_400(t *testing.T) {
	router := SetupRoutes(handlers.NewKPIHandler(&fakeProvider{}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/kpis/abc/generate-tasks", nil)
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); !strings.Contains(body, "ID inválido") {
		t.Errorf("mensagem 400 divergente: %s", body)
	}
}

// O método GET na rota de geração não existe — mux responde 404/405 sem
// Content-Type application/json (BL-0014).
func TestRotaGerarTarefas_MetodoErrado_NaoEJSON(t *testing.T) {
	router := SetupRoutes(handlers.NewKPIHandler(&fakeProvider{}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/kpis/1/generate-tasks", nil)
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed && rec.Code != http.StatusNotFound {
		t.Fatalf("esperava 404/405, obteve %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); strings.Contains(ct, "application/json") {
		t.Errorf("resposta do mux não pode declarar application/json, obteve %q", ct)
	}
}
