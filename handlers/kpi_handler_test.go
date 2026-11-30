package handlers

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/mux"

	"kpi-requirement-generator/models"
	"kpi-requirement-generator/service"
)

// reDataHoraPTBR valida o formato de data/hora exigido pela Constituição VI
// para valores apresentados pela API (dd/mm/yyyy HH:mm).
var reDataHoraPTBR = regexp.MustCompile(`^\d{2}/\d{2}/\d{4} \d{2}:\d{2}$`)

// ---------------------------------------------------------------------------
// Fake de fronteira: implementa KPIProvider (Constituição, Princípio III)
// ---------------------------------------------------------------------------

type fakeKPIProvider struct {
	createFn         func(*models.CreateKPIRequest) (*models.CreateKPIResponse, error)
	getFn            func(uint) (*models.KPI, []models.Meta, error)
	listFn           func() ([]models.KPIResponse, error)
	reqsFn           func(uint) (*models.GeneratedRequirements, error)
	tarefasFn        func(uint) ([]models.TaskResponse, error)
	gerarEstruturaFn func(*models.GerarEstruturaRequest, uint) (*models.GerarEstruturaResponse, error)
	gerarTarefasFn   func(uint) (*models.GerarTarefasResponse, error)
}

func (f *fakeKPIProvider) CreateKPIWithMetasAndGenerateRequirements(req *models.CreateKPIRequest) (*models.CreateKPIResponse, error) {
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

func (f *fakeKPIProvider) GetAllKPIs() ([]models.KPIResponse, error) {
	if f.listFn == nil {
		panic("GetAllKPIs não deveria ser chamado")
	}
	return f.listFn()
}

func (f *fakeKPIProvider) GetRequisitosByKPI(kpiID uint) (*models.GeneratedRequirements, error) {
	// Sem gatilho configurado o fake devolve nil (KPI nunca processado) —
	// o padrão dos demais métodos é panic, mas aqui o fluxo legitimo de
	// CRIADO precisa passar sem o campo.
	if f.reqsFn == nil {
		return nil, nil
	}
	return f.reqsFn(kpiID)
}

// GetTarefasByKPI segue o mesmo padrão de GetRequisitosByKPI: sem gatilho
// o KPI "nunca gerou tarefas" — o campo `tarefas` fica omitido (FR-011).
func (f *fakeKPIProvider) GetTarefasByKPI(kpiID uint) ([]models.TaskResponse, error) {
	if f.tarefasFn == nil {
		return nil, nil
	}
	return f.tarefasFn(kpiID)
}

func (f *fakeKPIProvider) GerarEstrutura(req *models.GerarEstruturaRequest, rotaID uint) (*models.GerarEstruturaResponse, error) {
	if f.gerarEstruturaFn == nil {
		panic("GerarEstrutura não deveria ser chamado")
	}
	return f.gerarEstruturaFn(req, rotaID)
}

func (f *fakeKPIProvider) GerarTarefas(rotaID uint) (*models.GerarTarefasResponse, error) {
	if f.gerarTarefasFn == nil {
		panic("GerarTarefas não deveria ser chamado")
	}
	return f.gerarTarefasFn(rotaID)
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
	"objetivo": "Reduzir falhas de entrega"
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
// (os handlers são a única saída do detalhe de erro em respostas 304 do
// endpoint de geração e complementam as respostas com corpo).
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	return &buf
}

func successCreateResponse() *models.CreateKPIResponse {
	// Contrato novo da criação (T015/T022): resposta de exatamente 5 campos.
	return &models.CreateKPIResponse{
		ID:        10,
		Nome:      "KPI Teste",
		CreatedAt: time.Now(),
		Status:    "CRIADO",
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
	ts, ok := body["timestamp"].(string)
	if !ok {
		t.Fatalf("resposta de erro deveria conter timestamp")
	}
	// T044 — Constituição VI: data/hora da API em dd/mm/yyyy HH:mm (SP).
	if !reDataHoraPTBR.MatchString(ts) {
		t.Errorf("timestamp %q fora do padrão PT-BR dd/mm/yyyy HH:mm (Constituição VI)", ts)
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
		createFn: func(req *models.CreateKPIRequest) (*models.CreateKPIResponse, error) {
			return nil, errors.New("erro ao inserir KPI: connection refused")
		},
	}
	h := NewKPIHandler(fake).CreateKPIWithMetas
	rec := doRequest(t, h, http.MethodPost, validCreateBody, nil)

	// FR-003/SC-006: falha de transação DEVE devolver mensagem amigável em
	// PT-BR ao chamador (304 não transporta corpo — por isso o 500).
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("esperava 500, obteve %d", rec.Code)
	}
	body := decodeBody(t, rec)
	if body["success"] != false {
		t.Errorf("esperava success=false, obteve %v", body["success"])
	}
	msg, _ := body["error"].(string)
	if !strings.Contains(msg, "O processo apresentou problemas") {
		t.Errorf("erro deveria informar que o processo apresentou problemas (FR-003), obteve %q", msg)
	}
	if !strings.Contains(msg, "connection refused") {
		t.Errorf("erro deveria preservar o detalhe técnico, obteve %q", msg)
	}
	if strings.Contains(msg, `"id"`) {
		t.Errorf("não pode expor ID de registro não confirmado: %q", msg)
	}
	// detalhe também registrado no log (observabilidade)
	if !strings.Contains(logs.String(), "erro ao inserir KPI: connection refused") {
		t.Errorf("detalhe do erro deveria estar no log, obteve %q", logs.String())
	}
	// timestamp do envelope em PT-BR (Constituição VI)
	if ts, _ := body["timestamp"].(string); !reDataHoraPTBR.MatchString(ts) {
		t.Errorf("timestamp %q fora do padrão PT-BR", ts)
	}
}

func TestCreateKPI_IndicadorNaoEncontrado_404(t *testing.T) {
	fake := &fakeKPIProvider{
		createFn: func(req *models.CreateKPIRequest) (*models.CreateKPIResponse, error) {
			return nil, fmt.Errorf("indicador com ID 99 %w", service.ErrIndicadorNaoEncontrado)
		},
	}
	h := NewKPIHandler(fake).CreateKPIWithMetas
	rec := doRequest(t, h, http.MethodPost, validCreateBody, nil)

	// Erro de entrada (indicador inexistente) não é falha de servidor:
	// 404 com a mensagem PT-BR do serviço e sem ID de registro criado.
	if rec.Code != http.StatusNotFound {
		t.Errorf("esperava 404, obteve %d", rec.Code)
	}
	body := decodeBody(t, rec)
	if body["success"] != false {
		t.Errorf("esperava success=false, obteve %v", body["success"])
	}
	msg, _ := body["error"].(string)
	if !strings.Contains(msg, "indicador com ID 99 não encontrado") {
		t.Errorf("mensagem do serviço deveria ser exposta, obteve %q", msg)
	}
}

func TestCreateKPI_Sucesso(t *testing.T) {
	var received *models.CreateKPIRequest
	fake := &fakeKPIProvider{
		createFn: func(req *models.CreateKPIRequest) (*models.CreateKPIResponse, error) {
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
	// Contrato novo (SC-007): 5 campos no topo, sem wrapper.
	if id, ok := body["id"].(float64); !ok || id != 10 {
		t.Errorf("id esperado 10, obteve %v", body["id"])
	}
	if status, _ := body["status"].(string); status != "CRIADO" {
		t.Errorf("status esperado CRIADO, obteve %v", body["status"])
	}
	for _, proibida := range []string{"success", "message", "kpi", "metas"} {
		if _, ok := body[proibida]; ok {
			t.Errorf("chave %q não pode aparecer na criação: %s", proibida, rec.Body.String())
		}
	}
	// contrato: payload decodificado chega íntegro ao serviço
	if received == nil || received.Nome != "KPI Teste" || received.IndicadorID != 1 ||
		received.Objetivo != "Reduzir falhas de entrega" {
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
		"objetivo": "Reduzir falhas"
	}`
	fake := &fakeKPIProvider{
		createFn: func(req *models.CreateKPIRequest) (*models.CreateKPIResponse, error) {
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
// T015 — US1: criação sem metas[], objetivo obrigatório e resposta de 5 campos
// (contracts/kpi-api.md §3, SC-007; FR-001/FR-008)
// ---------------------------------------------------------------------------

func TestCreateKPI_SemObjetivo_400(t *testing.T) {
	// Validação precede o serviço: o fake registra erro em vez de panic para
	// que a falha RED fique explícita na asserção de status (400 esperado).
	fake := &fakeKPIProvider{
		createFn: func(req *models.CreateKPIRequest) (*models.CreateKPIResponse, error) {
			t.Error("serviço não deveria ser chamado com objetivo ausente")
			return successCreateResponse(), nil
		},
	}
	h := NewKPIHandler(fake).CreateKPIWithMetas
	// Request SEM objetivo (demais campos obrigatórios presentes).
	body := `{"nome":"KPI","indicador_id":1,"tipo_meta":"MAIOR","periodicidade":"MENSAL"}`
	rec := doRequest(t, h, http.MethodPost, body, nil)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
	}
	payload := decodeBody(t, rec)
	msg, _ := payload["error"].(string)
	if !strings.Contains(msg, "campo 'objetivo' é obrigatório") {
		t.Errorf("erro deveria citar campo 'objetivo' é obrigatório, obteve %q", msg)
	}
	if payload["success"] != false {
		t.Errorf("esperava success=false, obteve %v", payload["success"])
	}
}

func TestCreateKPI_SemMetasNemFormula_RespostaExatamenteCincoCampos(t *testing.T) {
	fake := &fakeKPIProvider{
		createFn: func(req *models.CreateKPIRequest) (*models.CreateKPIResponse, error) {
			return successCreateResponse(), nil
		},
	}
	h := NewKPIHandler(fake).CreateKPIWithMetas
	// validCreateBody: somente o contrato novo da criação (objetivo; sem
	// campos antigos — FR-001/FR-008).
	rec := doRequest(t, h, http.MethodPost, validCreateBody, nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
	}
	payload := decodeBody(t, rec)

	// SC-007: exatamente as 5 chaves created_at, id, nome, descricao, status
	// — nenhuma outra (sem success/message/kpi/metas).
	espiradas := []string{"created_at", "descricao", "id", "nome", "status"}
	if len(payload) != len(espiradas) {
		t.Errorf("esperava exatamente %d chaves, obteve %d: %s",
			len(espiradas), len(payload), rec.Body.String())
	}
	for _, chave := range espiradas {
		if _, ok := payload[chave]; !ok {
			t.Errorf("chave %q ausente na resposta: %s", chave, rec.Body.String())
		}
	}
	for _, proibida := range []string{"success", "message", "kpi", "metas"} {
		if _, ok := payload[proibida]; ok {
			t.Errorf("chave %q não pode aparecer na criação: %s", proibida, rec.Body.String())
		}
	}

	// created_at em dd/mm/yyyy HH:mm (Constituição VI)
	createdAt, _ := payload["created_at"].(string)
	if !reDataHoraPTBR.MatchString(createdAt) {
		t.Errorf("created_at %q fora do padrão PT-BR dd/mm/yyyy HH:mm", createdAt)
	}
	if status, _ := payload["status"].(string); status != "CRIADO" {
		t.Errorf("status esperado CRIADO, obteve %v", payload["status"])
	}
	if id, ok := payload["id"].(float64); !ok || id != 10 {
		t.Errorf("id esperado 10, obteve %v", payload["id"])
	}
}

// ---------------------------------------------------------------------------
// GET /kpis
// ---------------------------------------------------------------------------

func TestGetAllKPIs_Sucesso(t *testing.T) {
	fake := &fakeKPIProvider{
		listFn: func() ([]models.KPIResponse, error) {
			return []models.KPIResponse{
				{ID: 2, Nome: "KPI B", IndicadorID: 1, CreatedAt: time.Now()},
				{ID: 1, Nome: "KPI A", IndicadorID: 1, CreatedAt: time.Now()},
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

// T038 — cenário 4 da US3 (FR-018): a lista de KPIs expõe o `objetivo`
// de cada registro junto dos demais dados.
func TestGetAllKPIs_ItensContemObjetivo(t *testing.T) {
	fake := &fakeKPIProvider{
		listFn: func() ([]models.KPIResponse, error) {
			return []models.KPIResponse{
				{ID: 2, Nome: "KPI B", IndicadorID: 1,
					Objetivo: "Reduzir atrasos das entregas", CreatedAt: time.Now()},
				{ID: 1, Nome: "KPI A", IndicadorID: 1,
					Objetivo: "Aumentar a satisfação do cliente", CreatedAt: time.Now()},
			}, nil
		},
	}
	h := NewKPIHandler(fake).GetAllKPIs
	rec := doRequest(t, h, http.MethodGet, "", nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d", rec.Code)
	}
	body := decodeBody(t, rec)
	data, _ := body["data"].([]interface{})
	if len(data) != 2 {
		t.Fatalf("esperava 2 itens em data, obteve %d", len(data))
	}
	escolhidos := []string{"Reduzir atrasos das entregas", "Aumentar a satisfação do cliente"}
	for i, esperado := range escolhidos {
		item, _ := data[i].(map[string]interface{})
		if item == nil {
			t.Fatalf("item %d não é objeto: %v", i, data[i])
		}
		if item["objetivo"] != esperado {
			t.Errorf("item %d.objetivo = %v, esperado %q (FR-018)",
				i, item["objetivo"], esperado)
		}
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
			return nil, nil, sql.ErrNoRows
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

// BL-0010 (corrigido): falha de driver/timeout NÃO pode virar 404 —
// indisponibilidade do banco é 500 e aparece nas métricas de 5xx.
func TestGetKPI_FalhaDriver_500(t *testing.T) {
	fake := &fakeKPIProvider{
		getFn: func(id uint) (*models.KPI, []models.Meta, error) {
			return nil, nil, errors.New("dial tcp 127.0.0.1:3306: connect: connection refused")
		},
	}
	h := NewKPIHandler(fake).GetKPI
	rec := doRequest(t, h, http.MethodGet, "", map[string]string{"id": "10"})

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("esperava 500, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	msg, _ := body["error"].(string)
	if !strings.Contains(msg, "Erro ao buscar KPI:") {
		t.Errorf("erro deveria ter prefixo 'Erro ao buscar KPI:', obteve %q", msg)
	}
	if strings.Contains(msg, "KPI não encontrado") {
		t.Errorf("falha de driver não pode ser tratada como não encontrado: %q", msg)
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
				Objetivo: "Reduzir falhas", Ativo: true,
				DataCriacao: time.Now(),
			}
			metas := []models.Meta{
				{ID: 100, KPIID: 10, TipoMetaRealizado: "META_PERCENTUAL"},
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
	// CRIADO (nunca processado): requisitos_gerados omitido (SC-009, T046)
	if _, ok := body["requisitos_gerados"]; ok {
		t.Errorf("requisitos_gerados não deveria aparecer sem conjunto vigente: %v",
			body["requisitos_gerados"])
	}
}

// T021/US2 — FR-008: itens de `metas` em GET /kpis/{id} NÃO incluem a chave
// `ano` (contracts/kpi-api.md §2).
func TestGetKPI_MetasSemChaveAno(t *testing.T) {
	fake := &fakeKPIProvider{
		getFn: func(id uint) (*models.KPI, []models.Meta, error) {
			kpi := &models.KPI{
				ID: 10, IndicadorID: 1, Nome: "KPI Teste",
				Objetivo: "Reduzir falhas", Ativo: true,
				DataCriacao: time.Now(), Status: models.StatusProcessado,
			}
			metas := []models.Meta{
				{ID: 100, KPIID: 10, TipoMetaRealizado: "META_PERCENTUAL"},
				{ID: 101, KPIID: 10, TipoMetaRealizado: "META_NUMERICA"},
			}
			return kpi, metas, nil
		},
	}
	h := NewKPIHandler(fake).GetKPI
	rec := doRequest(t, h, http.MethodGet, "", map[string]string{"id": "10"})

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	metas, ok := body["metas"].([]interface{})
	if !ok || len(metas) != 2 {
		t.Fatalf("esperava 2 metas na resposta, obteve: %v", body["metas"])
	}
	for i, item := range metas {
		m, ok := item.(map[string]interface{})
		if !ok {
			t.Fatalf("meta %d não é objeto: %v", i, item)
		}
		if _, temAno := m["ano"]; temAno {
			t.Errorf("meta %d não pode expor a chave `ano` (FR-008): %v", i, m)
		}
		if tipo, _ := m["tipo_meta_realizado"].(string); tipo != "META_PERCENTUAL" && tipo != "META_NUMERICA" {
			t.Errorf("meta %d com tipo_meta_realizado fora do domínio: %q (FR-009)", i, tipo)
		}
	}
}

func TestGetKPI_ComRequisitos_ConjuntoVigente(t *testing.T) {
	conjunto := &models.GeneratedRequirements{
		RequisitosTecnicos: []models.RequisitoTecnico{
			{Codigo: "REQ-001", Titulo: "Titulo", Descricao: "Descricao",
				Prioridade: "ALTA", ComplexidadeEstimada: "MEDIA"},
		},
		RequisitosNaoFuncionais: []models.RequisitoNaoFuncional{
			{Codigo: "REQ-NF-001", Titulo: "Titulo NF", Descricao: "Descricao NF",
				Categoria: "SEGURANCA", Prioridade: "MEDIA", ComplexidadeEstimada: "BAIXA"},
		},
	}

	fake := &fakeKPIProvider{
		getFn: func(id uint) (*models.KPI, []models.Meta, error) {
			return &models.KPI{
				ID: 10, IndicadorID: 1, Nome: "KPI Teste",
				Objetivo: "Reduzir falhas", Ativo: true,
				DataCriacao: time.Now(), Status: models.StatusProcessado,
			}, nil, nil
		},
		reqsFn: func(id uint) (*models.GeneratedRequirements, error) {
			if id != 10 {
				t.Errorf("ID repassado ao serviço de requisitos: %d, esperado 10", id)
			}
			return conjunto, nil
		},
	}
	h := NewKPIHandler(fake).GetKPI
	rec := doRequest(t, h, http.MethodGet, "", map[string]string{"id": "10"})

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	reqs, _ := body["requisitos_gerados"].(map[string]interface{})
	if reqs == nil {
		t.Fatalf("requisitos_gerados ausente: %s", rec.Body.String())
	}
	// SC-008/FR-016 (T037): kpi_analisado foi REMOVIDO de
	// requisitos_gerados — os dados do KPI estão no próprio `kpi`.
	if _, ok := reqs["kpi_analisado"]; ok {
		t.Errorf("kpi_analisado não deveria aparecer em requisitos_gerados: %v",
			reqs["kpi_analisado"])
	}
	// FR-018/T037: `kpi` expõe o objetivo que baseou o processamento.
	kpi, _ := body["kpi"].(map[string]interface{})
	if kpi == nil {
		t.Fatalf("kpi ausente: %s", rec.Body.String())
	}
	if kpi["objetivo"] != "Reduzir falhas" {
		t.Errorf("kpi.objetivo divergente: %v (FR-018)", kpi["objetivo"])
	}
	tecnicos, _ := reqs["requisitos_tecnicos"].([]interface{})
	if len(tecnicos) != 1 {
		t.Errorf("esperava 1 técnico, obteve %d", len(tecnicos))
	}
	naoFuncionais, _ := reqs["requisitos_nao_funcionais"].([]interface{})
	if len(naoFuncionais) != 1 {
		t.Errorf("esperava 1 não funcional, obteve %d", len(naoFuncionais))
	}
}

// T037 — SC-009: com status de etapa em andamento a consulta reflete o
// valor exato da etapa (metas vs. requisitos) para o chamador.
func TestGetKPI_StatusEtapa_GerandoMetas(t *testing.T) {
	fake := &fakeKPIProvider{
		getFn: func(id uint) (*models.KPI, []models.Meta, error) {
			return &models.KPI{
				ID: 10, IndicadorID: 1, Nome: "KPI Teste",
				Objetivo: "Reduzir falhas", Ativo: true,
				DataCriacao: time.Now(), Status: "Gerando Metas",
			}, nil, nil
		},
	}
	h := NewKPIHandler(fake).GetKPI
	rec := doRequest(t, h, http.MethodGet, "", map[string]string{"id": "10"})

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d", rec.Code)
	}
	body := decodeBody(t, rec)
	kpi, _ := body["kpi"].(map[string]interface{})
	if kpi["status"] != "Gerando Metas" {
		t.Errorf("esperava kpi.status=Gerando Metas, obteve %v (SC-009)", kpi["status"])
	}
	if kpi["objetivo"] != "Reduzir falhas" {
		t.Errorf("kpi.objetivo ausente na etapa em andamento: %v (FR-018)", kpi["objetivo"])
	}
}

// T048 — falha na leitura dos requisitos (banco indisponível) não pode virar
// 200 incompleto nem 404: HTTP 500 com mensagem PT-BR e detalhe no log
// (Constituição III — branch novo de T046 coberto por teste).
func TestGetKPI_FalhaAoBuscarRequisitos_500(t *testing.T) {
	logs := captureLog(t)
	fake := &fakeKPIProvider{
		getFn: func(id uint) (*models.KPI, []models.Meta, error) {
			return &models.KPI{
				ID: 10, IndicadorID: 1, Nome: "KPI Teste",
				Objetivo: "Reduzir falhas", Ativo: true,
				DataCriacao: time.Now(), Status: models.StatusProcessado,
			}, nil, nil
		},
		reqsFn: func(id uint) (*models.GeneratedRequirements, error) {
			return nil, errors.New("banco indisponível")
		},
	}
	h := NewKPIHandler(fake).GetKPI
	rec := doRequest(t, h, http.MethodGet, "", map[string]string{"id": "10"})

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("esperava 500, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	if body["success"] != false {
		t.Errorf("esperava success=false, obteve %v", body["success"])
	}
	msg, _ := body["error"].(string)
	if !strings.Contains(msg, "Erro ao buscar requisitos:") {
		t.Errorf("erro deveria citar a falha de leitura de requisitos, obteve %q", msg)
	}
	if !strings.Contains(logs.String(), "banco indisponível") {
		t.Errorf("detalhe do erro deveria estar no log, obteve %q", logs.String())
	}
}

// ---------------------------------------------------------------------------
// T018 — US2: campo `tarefas` em GET /kpis/{id} (FR-011;
// contracts/kpi-tasks-api.md §4) — aditivo, omitempty, sem paginação
// ---------------------------------------------------------------------------

// getKPIBase monta um KPI de consulta já processado (cenário em que tarefas
// podem existir) para os testes do campo `tarefas`.
func getKPIBase() *models.KPI {
	return &models.KPI{
		ID: 10, IndicadorID: 1, Nome: "KPI Teste",
		Objetivo: "Reduzir falhas", Ativo: true,
		DataCriacao: time.Now(), Status: models.StatusProcessado,
	}
}

// Com tarefas persistidas o campo aparece com os 4 campos do contrato, em
// ordem de persistência (id crescente) e `data_criacao` em dd/mm/yyyy HH:mm.
func TestGetKPI_ComTarefas_CampoPresenteComShapeContrato(t *testing.T) {
	criacao := time.Date(2026, 11, 25, 14, 30, 0, 0, time.UTC)
	fake := &fakeKPIProvider{
		getFn: func(id uint) (*models.KPI, []models.Meta, error) {
			return getKPIBase(), nil, nil
		},
		tarefasFn: func(id uint) ([]models.TaskResponse, error) {
			if id != 10 {
				t.Errorf("ID repassado ao serviço de tarefas: %d, esperado 10", id)
			}
			return []models.TaskResponse{
				{ID: 1, Titulo: "Revisar processo", Descricao: "Revisar o monitoramento", DataCriacao: criacao},
				{ID: 2, Titulo: "Mapear falhas", Descricao: "Mapear os motivos de falha", DataCriacao: criacao},
			}, nil
		},
	}
	h := NewKPIHandler(fake).GetKPI
	rec := doRequest(t, h, http.MethodGet, "", map[string]string{"id": "10"})

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	tarefas, ok := body["tarefas"].([]interface{})
	if !ok {
		t.Fatalf("campo tarefas ausente na resposta: %s", rec.Body.String())
	}
	if len(tarefas) != 2 {
		t.Fatalf("esperava 2 tarefas, obteve %d", len(tarefas))
	}
	esperados := []struct {
		id     float64
		titulo string
	}{
		{1, "Revisar processo"},
		{2, "Mapear falhas"},
	}
	for i, item := range tarefas {
		tarefa, ok := item.(map[string]interface{})
		if !ok {
			t.Fatalf("tarefa %d não é objeto: %v", i, item)
		}
		// Shape exato do contrato §4 — nada além dos 4 campos.
		for chave := range tarefa {
			switch chave {
			case "id", "titulo", "descricao", "data_criacao":
			default:
				t.Errorf("tarefa %d com chave fora do contrato: %q", i, chave)
			}
		}
		if tarefa["id"] != esperados[i].id || tarefa["titulo"] != esperados[i].titulo {
			t.Errorf("tarefa %d divergente: %v", i, tarefa)
		}
		data, _ := tarefa["data_criacao"].(string)
		if !reDataHoraPTBR.MatchString(data) {
			t.Errorf("data_criacao %q fora do padrão PT-BR dd/mm/yyyy HH:mm (Constituição VI)", data)
		}
	}
}

// KPI que nunca gerou tarefas: `omitempty` mantém o campo ausente —
// clientes legados continuam válidos (FR-011).
func TestGetKPI_SemTarefas_CampoOmitido(t *testing.T) {
	fake := &fakeKPIProvider{
		getFn: func(id uint) (*models.KPI, []models.Meta, error) {
			return getKPIBase(), nil, nil
		},
		tarefasFn: func(id uint) ([]models.TaskResponse, error) {
			return nil, nil
		},
	}
	h := NewKPIHandler(fake).GetKPI
	rec := doRequest(t, h, http.MethodGet, "", map[string]string{"id": "10"})

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	if _, ok := body["tarefas"]; ok {
		t.Errorf("tarefas não deveria aparecer quando nunca gerado: %v", body["tarefas"])
	}
}

// Falha de leitura das tarefas (banco indisponível) não vira 200 incompleto:
// 500 com mensagem PT-BR e detalhe no log (espelho do requisito de
// requisitos — T048).
func TestGetKPI_FalhaAoBuscarTarefas_500(t *testing.T) {
	logs := captureLog(t)
	fake := &fakeKPIProvider{
		getFn: func(id uint) (*models.KPI, []models.Meta, error) {
			return getKPIBase(), nil, nil
		},
		tarefasFn: func(id uint) ([]models.TaskResponse, error) {
			return nil, errors.New("banco indisponível")
		},
	}
	h := NewKPIHandler(fake).GetKPI
	rec := doRequest(t, h, http.MethodGet, "", map[string]string{"id": "10"})

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("esperava 500, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	msg, _ := body["error"].(string)
	if !strings.Contains(msg, "Erro ao buscar tarefas:") {
		t.Errorf("erro deveria citar a falha de leitura de tarefas, obteve %q", msg)
	}
	if !strings.Contains(logs.String(), "banco indisponível") {
		t.Errorf("detalhe do erro deveria estar no log, obteve %q", logs.String())
	}
}

// A lista de KPIs é inalterada (FR-011): nenhum item carrega `tarefas`.
func TestGetAllKPIs_SemCampoTarefas(t *testing.T) {
	fake := &fakeKPIProvider{
		listFn: func() ([]models.KPIResponse, error) {
			return []models.KPIResponse{
				{ID: 10, Nome: "KPI A", Status: models.StatusProcessado},
				{ID: 11, Nome: "KPI B", Status: models.StatusCriado},
			}, nil
		},
	}
	h := NewKPIHandler(fake).GetAllKPIs
	rec := doRequest(t, h, http.MethodGet, "", nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d", rec.Code)
	}
	body := decodeBody(t, rec)
	itens, ok := body["data"].([]interface{})
	if !ok || len(itens) != 2 {
		t.Fatalf("esperava 2 itens na lista, obteve: %v", body["data"])
	}
	for i, item := range itens {
		kpi, _ := item.(map[string]interface{})
		if _, tem := kpi["tarefas"]; tem {
			t.Errorf("item %d da lista não pode expor tarefas: %v", i, kpi)
		}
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

// ---------------------------------------------------------------------------
// T013 — US1: status visível nas respostas (FR-010, FR-015, SC-008)
// ---------------------------------------------------------------------------

func TestCreateKPI_RespostaContemStatusCriado(t *testing.T) {
	fake := &fakeKPIProvider{
		createFn: func(req *models.CreateKPIRequest) (*models.CreateKPIResponse, error) {
			return successCreateResponse(), nil
		},
	}
	h := NewKPIHandler(fake).CreateKPIWithMetas
	rec := doRequest(t, h, http.MethodPost, validCreateBody, nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d", rec.Code)
	}
	body := decodeBody(t, rec)
	if body["status"] != "CRIADO" {
		t.Errorf("esperava status=CRIADO, obteve %v (FR-010, SC-008)", body["status"])
	}
	if _, ok := body["erro_processamento"]; ok {
		t.Errorf("erro_processamento não deveria aparecer na criação: %v", body["erro_processamento"])
	}
	// T044 — Constituição VI: created_at em dd/mm/yyyy HH:mm (SP).
	createdAt, _ := body["created_at"].(string)
	if !reDataHoraPTBR.MatchString(createdAt) {
		t.Errorf("created_at %q fora do padrão PT-BR dd/mm/yyyy HH:mm (Constituição VI)", createdAt)
	}
}

func TestGetAllKPIs_ItensContemStatus(t *testing.T) {
	fake := &fakeKPIProvider{
		listFn: func() ([]models.KPIResponse, error) {
			return []models.KPIResponse{
				{ID: 2, Nome: "KPI B", IndicadorID: 1,
					CreatedAt: time.Now(), Status: "CRIADO"},
				{ID: 1, Nome: "KPI A", IndicadorID: 1,
					CreatedAt: time.Now(), Status: "Falha Requisitos",
					ErroProcessamento: "Falha ao gerar requisitos: timeout no Ollama"},
			}, nil
		},
	}
	h := NewKPIHandler(fake).GetAllKPIs
	rec := doRequest(t, h, http.MethodGet, "", nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d", rec.Code)
	}
	body := decodeBody(t, rec)
	data, _ := body["data"].([]interface{})
	if len(data) != 2 {
		t.Fatalf("esperava 2 itens, obteve %d", len(data))
	}
	primeiro, _ := data[0].(map[string]interface{})
	segundo, _ := data[1].(map[string]interface{})
	if primeiro["status"] != "CRIADO" {
		t.Errorf("item 0 sem status CRIADO: %v", primeiro["status"])
	}
	if segundo["status"] != "Falha Requisitos" {
		t.Errorf("item 1 sem status Falha Requisitos: %v", segundo["status"])
	}
	if segundo["erro_processamento"] == nil || segundo["erro_processamento"] == "" {
		t.Errorf("item em falha deveria expor erro_processamento (FR-018): %v", segundo)
	}
}

func TestGetKPI_StatusVisivelEDivididoPorStatus(t *testing.T) {
	fake := &fakeKPIProvider{
		getFn: func(id uint) (*models.KPI, []models.Meta, error) {
			erro := "Falha ao gerar requisitos: timeout no Ollama"
			kpi := &models.KPI{
				ID: 10, IndicadorID: 1, Nome: "KPI Teste",
				Objetivo: "Reduzir falhas", Ativo: true,
				DataCriacao: time.Now(),
				Status:      "Falha Requisitos",
				UltimoErro:  &erro,
			}
			return kpi, nil, nil
		},
	}
	h := NewKPIHandler(fake).GetKPI
	rec := doRequest(t, h, http.MethodGet, "", map[string]string{"id": "10"})

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d", rec.Code)
	}
	body := decodeBody(t, rec)
	kpi, _ := body["kpi"].(map[string]interface{})
	if kpi["status"] != "Falha Requisitos" {
		t.Errorf("esperava kpi.status=Falha Requisitos, obteve %v (FR-015)", kpi["status"])
	}
	if kpi["erro_processamento"] != "Falha ao gerar requisitos: timeout no Ollama" {
		t.Errorf("esperava erro_processamento exposto, obteve %v (FR-018, SC-011)", kpi["erro_processamento"])
	}
}

// ---------------------------------------------------------------------------
// T028 — Gerar Estrutura: contrato do handler (contracts/kpi-api.md §4;
// research R15/R16; FR-013/FR-019; SC-011)
// ---------------------------------------------------------------------------

// gerarEstruturaHandler devolve o handler com fake que FALHA se o serviço
// for chamado — toda validação de 400 deve curto-circuitar antes do enqueue.
func gerarEstruturaHandler(t *testing.T) http.HandlerFunc {
	t.Helper()
	return NewKPIHandler(&fakeKPIProvider{}).GerarEstrutura
}

func assertErro400(t *testing.T, rec *httptest.ResponseRecorder, esperado string) {
	t.Helper()
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	if msg, _ := body["error"].(string); msg != esperado {
		t.Errorf("mensagem divergente: esperava %q, obteve %q", esperado, msg)
	}
	if success, _ := body["success"].(bool); success {
		t.Error("envelope de erro deveria trazer success=false")
	}
}

func TestGerarEstrutura_IDNaoNumerico_400(t *testing.T) {
	h := gerarEstruturaHandler(t)
	rec := doRequest(t, h, http.MethodPost, `{"id":10,"tipo":"meta"}`,
		map[string]string{"id": "abc"})
	assertErro400(t, rec, "ID inválido")
}

func TestGerarEstrutura_IDCorpoAusente_400(t *testing.T) {
	h := gerarEstruturaHandler(t)
	rec := doRequest(t, h, http.MethodPost, `{"tipo":"meta"}`,
		map[string]string{"id": "10"})
	assertErro400(t, rec, "campo 'id' é obrigatório")
}

func TestGerarEstrutura_IDDivergente_400(t *testing.T) {
	h := gerarEstruturaHandler(t)
	rec := doRequest(t, h, http.MethodPost,
		`{"id":99,"tipo":"meta","resetMetas":true,"objetivo":"Novo"}`,
		map[string]string{"id": "10"})
	assertErro400(t, rec, "id do corpo difere do id da rota")
}

func TestGerarEstrutura_TipoAusenteOuInvalido_400(t *testing.T) {
	h := gerarEstruturaHandler(t)

	rec := doRequest(t, h, http.MethodPost, `{"id":10}`,
		map[string]string{"id": "10"})
	assertErro400(t, rec, "campo 'tipo' é obrigatório")

	rec = doRequest(t, h, http.MethodPost, `{"id":10,"tipo":"banana"}`,
		map[string]string{"id": "10"})
	assertErro400(t, rec, "campo 'tipo' inválido: use 'meta' ou 'requisito'")
}

func TestGerarEstrutura_ResetMetasSemObjetivo_400(t *testing.T) {
	h := gerarEstruturaHandler(t)
	rec := doRequest(t, h, http.MethodPost,
		`{"id":10,"tipo":"meta","resetMetas":true}`,
		map[string]string{"id": "10"})
	assertErro400(t, rec,
		"informe o objetivo: obrigatório quando resetMetas=true")
}

func TestGerarEstrutura_ResetRequisitosSemQuantidades_400(t *testing.T) {
	h := gerarEstruturaHandler(t)
	rec := doRequest(t, h, http.MethodPost,
		`{"id":10,"tipo":"requisito","resetRequisitos":true}`,
		map[string]string{"id": "10"})
	assertErro400(t, rec,
		"informe ao menos uma quantidade: tecnico ou naotecnico obrigatórios quando resetRequisitos=true")
}

func TestGerarEstrutura_TipoMetaComCamposDeRequisito_400(t *testing.T) {
	casos := []struct {
		nome, corpo, campo string
	}{
		{"resetRequisitos", `{"id":10,"tipo":"meta","resetRequisitos":true}`, "resetRequisitos"},
		{"tecnico", `{"id":10,"tipo":"meta","tecnico":4}`, "tecnico"},
		{"naotecnico", `{"id":10,"tipo":"meta","naotecnico":2}`, "naotecnico"},
	}
	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			h := gerarEstruturaHandler(t)
			rec := doRequest(t, h, http.MethodPost, tc.corpo,
				map[string]string{"id": "10"})
			assertErro400(t, rec,
				fmt.Sprintf("campo '%s' não se aplica a tipo=meta", tc.campo))
		})
	}
}

func TestGerarEstrutura_TipoRequisitoComCamposDeMeta_400(t *testing.T) {
	casos := []struct {
		nome, corpo, campo string
	}{
		{"objetivo", `{"id":10,"tipo":"requisito","objetivo":"Novo"}`, "objetivo"},
		{"resetMetas", `{"id":10,"tipo":"requisito","resetMetas":true}`, "resetMetas"},
	}
	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			h := gerarEstruturaHandler(t)
			rec := doRequest(t, h, http.MethodPost, tc.corpo,
				map[string]string{"id": "10"})
			assertErro400(t, rec,
				fmt.Sprintf("campo '%s' não se aplica a tipo=requisito", tc.campo))
		})
	}
}

func TestGerarEstrutura_KPInexistente_404(t *testing.T) {
	fake := &fakeKPIProvider{
		gerarEstruturaFn: func(req *models.GerarEstruturaRequest, rotaID uint) (*models.GerarEstruturaResponse, error) {
			return nil, fmt.Errorf("%w: %d", service.ErrKPINaoEncontrado, rotaID)
		},
	}
	h := NewKPIHandler(fake).GerarEstrutura
	rec := doRequest(t, h, http.MethodPost,
		`{"id":999,"tipo":"meta","resetMetas":true,"objetivo":"Novo"}`,
		map[string]string{"id": "999"})

	if rec.Code != http.StatusNotFound {
		t.Fatalf("esperava 404, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	msg, _ := body["error"].(string)
	if !strings.HasPrefix(msg, "KPI não encontrado") {
		t.Errorf("mensagem 404 divergente: %q", msg)
	}
}

func TestGerarEstrutura_MetasPendentes_400(t *testing.T) {
	fake := &fakeKPIProvider{
		gerarEstruturaFn: func(req *models.GerarEstruturaRequest, rotaID uint) (*models.GerarEstruturaResponse, error) {
			return nil, service.ErrMetasPendentes
		},
	}
	h := NewKPIHandler(fake).GerarEstrutura
	rec := doRequest(t, h, http.MethodPost,
		`{"id":10,"tipo":"requisito","resetRequisitos":true,"tecnico":4}`,
		map[string]string{"id": "10"})

	assertErro400(t, rec, "as metas do KPI ainda não foram geradas com sucesso")
}

func TestGerarEstrutura_Conflitos_409(t *testing.T) {
	casos := []struct {
		nome string
		err  error
		msg  string
	}{
		{"claim ativo", service.ErrKPIEmProcessamento,
			"Já há um processamento em andamento para este KPI"},
		{"cooldown", func() error {
			sp, err := time.LoadLocation("America/Sao_Paulo")
			if err != nil {
				t.Fatalf("fuso America/Sao_Paulo indisponível: %v", err)
			}
			return service.NovoCooldownAtivo(
				time.Date(2026, 11, 13, 14, 30, 0, 0, sp))
		}(), "Novo processamento disponível após 13/11/2026 14:30"},
	}
	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			fake := &fakeKPIProvider{
				gerarEstruturaFn: func(req *models.GerarEstruturaRequest, rotaID uint) (*models.GerarEstruturaResponse, error) {
					return nil, tc.err
				},
			}
			h := NewKPIHandler(fake).GerarEstrutura
			rec := doRequest(t, h, http.MethodPost,
				`{"id":10,"tipo":"meta"}`, map[string]string{"id": "10"})

			if rec.Code != http.StatusConflict {
				t.Fatalf("esperava 409, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
			}
			body := decodeBody(t, rec)
			if msg, _ := body["error"].(string); msg != tc.msg {
				t.Errorf("mensagem divergente: esperava %q, obteve %q", tc.msg, msg)
			}
		})
	}
}

// T021/US3 — resetMetas=true para KPI com tarefas → 409 com a mensagem do
// erro tipado (FR-012; contracts §5) e nenhum dado alterado (o serviço
// rejeita antes de qualquer transação).
func TestGerarEstrutura_ResetMetasComTarefas_409(t *testing.T) {
	fake := &fakeKPIProvider{
		gerarEstruturaFn: func(req *models.GerarEstruturaRequest, rotaID uint) (*models.GerarEstruturaResponse, error) {
			if !req.ResetMetas {
				t.Errorf("resetMetas não repassado: %+v", req)
			}
			return nil, service.ErrResetBloqueadoPorTarefas
		},
	}
	h := NewKPIHandler(fake).GerarEstrutura
	rec := doRequest(t, h, http.MethodPost,
		`{"id":10,"tipo":"meta","resetMetas":true,"objetivo":"Novo objetivo"}`,
		map[string]string{"id": "10"})

	if rec.Code != http.StatusConflict {
		t.Fatalf("esperava 409, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	if msg, _ := body["error"].(string); msg != "Não é possível resetar metas: o KPI possui tarefas geradas" {
		t.Errorf("mensagem divergente: %v", body["error"])
	}
}

func TestGerarEstrutura_Sucesso_200AckExato(t *testing.T) {
	fake := &fakeKPIProvider{
		gerarEstruturaFn: func(req *models.GerarEstruturaRequest, rotaID uint) (*models.GerarEstruturaResponse, error) {
			if rotaID != 10 {
				t.Errorf("rotaID divergente: %d", rotaID)
			}
			if req.ID != 10 || req.Tipo != "requisito" || !req.ResetRequisitos {
				t.Errorf("request repassado divergente: %+v", req)
			}
			if req.Tecnico == nil || *req.Tecnico != 4 {
				t.Errorf("tecnico não repassado: %+v", req.Tecnico)
			}
			return &models.GerarEstruturaResponse{
				Success:    true,
				Message:    "Trabalho de geração registrado com sucesso",
				TrabalhoID: 7,
				KPIID:      10,
				Tipo:       "requisito",
				Status:     "PENDENTE",
			}, nil
		},
	}
	h := NewKPIHandler(fake).GerarEstrutura
	rec := doRequest(t, h, http.MethodPost,
		`{"id":10,"tipo":"requisito","resetRequisitos":true,"tecnico":4}`,
		map[string]string{"id": "10"})

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
	}
	payload := decodeBody(t, rec)

	// SC-011 / Constitution I: exatamente os 6 campos do ack.
	chaves := make([]string, 0, len(payload))
	for k := range payload {
		chaves = append(chaves, k)
	}
	sort.Strings(chaves)
	espiradas := []string{"kpi_id", "message", "status", "success", "tipo", "trabalho_id"}
	if len(chaves) != len(espiradas) {
		t.Fatalf("ack deveria ter exatamente 6 campos, obteve %v", chaves)
	}
	for i, k := range espiradas {
		if chaves[i] != k {
			t.Fatalf("campos do ack divergentes: esperava %v, obteve %v", espiradas, chaves)
		}
	}
	if payload["success"] != true ||
		payload["message"] != "Trabalho de geração registrado com sucesso" ||
		payload["trabalho_id"] != float64(7) ||
		payload["kpi_id"] != float64(10) ||
		payload["tipo"] != "requisito" ||
		payload["status"] != "PENDENTE" {
		t.Errorf("valores do ack divergentes: %+v", payload)
	}
}

// ---------------------------------------------------------------------------
// T007 — US1: contrato do handler Gerar Tarefas (FR-001/FR-013;
// contracts/kpi-tasks-api.md §3 — sem corpo de requisição)
// ---------------------------------------------------------------------------

// gerarTarefasHandler monta o handler com o fake do serviço; fn nil deixa o
// fake panicsar — qualquer chamada ao serviço num teste de validação é erro.
func gerarTarefasHandler(t *testing.T, fn func(uint) (*models.GerarTarefasResponse, error)) http.HandlerFunc {
	t.Helper()
	return NewKPIHandler(&fakeKPIProvider{gerarTarefasFn: fn}).GerarTarefas
}

func TestGerarTarefas_Sucesso_200AckExatoCincoCampos(t *testing.T) {
	h := gerarTarefasHandler(t, func(rotaID uint) (*models.GerarTarefasResponse, error) {
		if rotaID != 10 {
			t.Errorf("rotaID repassado divergente: %d", rotaID)
		}
		return &models.GerarTarefasResponse{
			Success:    true,
			Message:    "Geração de tarefas registrada com sucesso",
			TrabalhoID: 17,
			KPIID:      10,
			Status:     models.StatusGerandoTarefas,
		}, nil
	})

	// FR-001: NENHUM corpo de requisição — apenas o id da rota.
	rec := doRequest(t, h, http.MethodPost, "", map[string]string{"id": "10"})
	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
	}
	payload := decodeBody(t, rec)

	chaves := make([]string, 0, len(payload))
	for k := range payload {
		chaves = append(chaves, k)
	}
	sort.Strings(chaves)
	// Constituição I: exatamente os 5 campos do contrato (sem `tipo`).
	espiradas := []string{"kpi_id", "message", "status", "success", "trabalho_id"}
	if len(chaves) != len(espiradas) {
		t.Fatalf("ack deveria ter exatamente 5 campos, obteve %v", chaves)
	}
	for i, k := range espiradas {
		if chaves[i] != k {
			t.Fatalf("campos do ack divergentes: esperava %v, obteve %v", espiradas, chaves)
		}
	}
	if payload["success"] != true ||
		payload["message"] != "Geração de tarefas registrada com sucesso" ||
		payload["trabalho_id"] != float64(17) ||
		payload["kpi_id"] != float64(10) ||
		payload["status"] != "GERANDO_TAREFAS" {
		t.Errorf("valores do ack divergentes: %+v", payload)
	}
}

func TestGerarTarefas_IDNaoNumerico_400(t *testing.T) {
	h := gerarTarefasHandler(t, func(uint) (*models.GerarTarefasResponse, error) {
		t.Error("serviço não deveria ser chamado com id inválido")
		return nil, nil
	})
	rec := doRequest(t, h, http.MethodPost, "", map[string]string{"id": "abc"})
	assertErro400(t, rec, "ID inválido")
}

func TestGerarTarefas_KPInexistente_404(t *testing.T) {
	h := gerarTarefasHandler(t, func(rotaID uint) (*models.GerarTarefasResponse, error) {
		return nil, fmt.Errorf("%w: %d", service.ErrKPINaoEncontrado, rotaID)
	})
	rec := doRequest(t, h, http.MethodPost, "", map[string]string{"id": "999"})

	if rec.Code != http.StatusNotFound {
		t.Fatalf("esperava 404, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
	}
	msg, _ := decodeBody(t, rec)["error"].(string)
	if !strings.HasPrefix(msg, "KPI não encontrado") {
		t.Errorf("mensagem 404 divergente: %q", msg)
	}
}

func TestGerarTarefas_Conflitos_409(t *testing.T) {
	casos := []struct {
		nome string
		err  error
		msg  string
	}{
		{"sem metas", service.ErrSemMetasParaTarefas,
			"KPI possui problemas: nenhuma meta registrada para geração de tarefas"},
		{"trava ativa", service.ErrTarefasJaGeradas,
			"Tarefas já geradas para este KPI"},
		{"em andamento", service.ErrKPIEmProcessamento,
			"Já há um processamento em andamento para este KPI"},
		{"cooldown da etapa tarefa", func() error {
			sp, err := time.LoadLocation("America/Sao_Paulo")
			if err != nil {
				t.Fatalf("fuso America/Sao_Paulo indisponível: %v", err)
			}
			return service.NovoCooldownAtivo(
				time.Date(2026, 11, 13, 14, 30, 0, 0, sp))
		}(), "Novo processamento disponível após 13/11/2026 14:30"},
	}
	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			h := gerarTarefasHandler(t, func(uint) (*models.GerarTarefasResponse, error) {
				return nil, tc.err
			})
			rec := doRequest(t, h, http.MethodPost, "", map[string]string{"id": "10"})

			if rec.Code != http.StatusConflict {
				t.Fatalf("esperava 409, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
			}
			msg, _ := decodeBody(t, rec)["error"].(string)
			if msg != tc.msg {
				t.Errorf("mensagem divergente: esperava %q, obteve %q", tc.msg, msg)
			}
		})
	}
}

func TestGerarTarefas_FalhaInesperada_500(t *testing.T) {
	h := gerarTarefasHandler(t, func(uint) (*models.GerarTarefasResponse, error) {
		return nil, errors.New("banco indisponível")
	})
	rec := doRequest(t, h, http.MethodPost, "", map[string]string{"id": "10"})

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("esperava 500, obteve %d (corpo: %s)", rec.Code, rec.Body.String())
	}
	msg, _ := decodeBody(t, rec)["error"].(string)
	if !strings.HasPrefix(msg, "Erro ao registrar geração de tarefas: ") {
		t.Errorf("mensagem 500 divergente: %q", msg)
	}
}
