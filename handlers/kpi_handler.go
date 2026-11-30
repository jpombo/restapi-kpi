package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"kpi-requirement-generator/models"
	"kpi-requirement-generator/service"

	"github.com/gorilla/mux"
)

// KPIProvider isola a fronteira do serviço atrás de uma interface estreita
// (Constituição, Princípio III) para fake nos testes de contrato.
type KPIProvider interface {
	CreateKPIWithMetasAndGenerateRequirements(req *models.CreateKPIRequest) (*models.CreateKPIResponse, error)
	GetKPIWithMetas(kpiID uint) (*models.KPI, []models.Meta, error)
	GetAllKPIs() ([]models.KPIResponse, error)
	GetRequisitosByKPI(kpiID uint) (*models.GeneratedRequirements, error)
	GetTarefasByKPI(kpiID uint) ([]models.TaskResponse, error)
	GerarEstrutura(req *models.GerarEstruturaRequest, rotaID uint) (*models.GerarEstruturaResponse, error)
	GerarTarefas(rotaID uint) (*models.GerarTarefasResponse, error)
}

type KPIHandler struct {
	kpiService KPIProvider
}

func NewKPIHandler(kpiService KPIProvider) *KPIHandler {
	return &KPIHandler{
		kpiService: kpiService,
	}
}

// CreateKPIWithMetas handler para criar KPI e enfileirar o pipeline
// (a geração de metas/requisitos via Ollama não acontece aqui — FR-001).
// A resposta tem exatamente os 5 campos created_at, id, nome, descricao,
// status (SC-007; contracts/kpi-api.md §3).
func (h *KPIHandler) CreateKPIWithMetas(w http.ResponseWriter, r *http.Request) {
	var req models.CreateKPIRequest

	// Decodificar JSON
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "JSON inválido: "+err.Error())
		return
	}

	// Validar campos obrigatórios
	if err := validateRequest(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Processar KPI (insere KPI + 2 trabalhos na mesma transação)
	result, err := h.kpiService.CreateKPIWithMetasAndGenerateRequirements(&req)
	if err != nil {
		// Entrada inválida (indicador inexistente) → 404 com a mensagem do
		// serviço; falha de transação/persistência → 500 com mensagem amigável
		// em PT-BR e detalhe no log (FR-003, SC-006). Nenhum ID de registro
		// não confirmado é exposto. 304 não poderia transportar o corpo.
		if errors.Is(err, service.ErrIndicadorNaoEncontrado) {
			respondWithError(w, http.StatusNotFound, err.Error())
			return
		}
		respondWithError(w, http.StatusInternalServerError,
			"O processo apresentou problemas ao inserir os dados: "+err.Error())
		return
	}

	// Sucesso nos inserts - retorna HTTP 200 com os dados
	respondWithJSON(w, http.StatusOK, result)
}

// GetKPI handler para buscar um KPI por ID
func (h *KPIHandler) GetKPI(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	idStr := vars["id"]

	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "ID inválido")
		return
	}

	kpi, metas, err := h.kpiService.GetKPIWithMetas(uint(id))
	if err != nil {
		// BL-0010: só sql.ErrNoRows é "não encontrado"; falha de driver/
		// timeout é 500 — senão indisponibilidade do banco vira 404 e some
		// das métricas de erro 5xx.
		if errors.Is(err, sql.ErrNoRows) {
			respondWithError(w, http.StatusNotFound, "KPI não encontrado: "+err.Error())
			return
		}
		respondWithError(w, http.StatusInternalServerError,
			"Erro ao buscar KPI: "+err.Error())
		return
	}

	// Conjunto vigente de requisitos (SC-009): presente por ID sempre que
	// houver no banco; omitido quando o KPI nunca foi processado (T046).
	reqs, err := h.kpiService.GetRequisitosByKPI(uint(id))
	if err != nil {
		respondWithError(w, http.StatusInternalServerError,
			"Erro ao buscar requisitos: "+err.Error())
		return
	}

	response := models.CompleteKPIResponse{
		KPI:     convertToKPIResponse(kpi),
		Metas:   convertToMetaResponses(metas),
		Success: true,
	}
	// FR-016/T039: requisitos_gerados não carrega mais kpi_analisado —
	// os dados do KPI estão no próprio objeto `kpi`.
	if reqs != nil {
		response.Requisitos = reqs
	}

	// T020/US2 — campo aditivo `tarefas` (FR-011; contracts/
	// kpi-tasks-api.md §4): presente apenas quando o KPI já gerou
	// (omitempty), lista completa em ordem de persistência, sem paginação.
	tarefas, err := h.kpiService.GetTarefasByKPI(uint(id))
	if err != nil {
		respondWithError(w, http.StatusInternalServerError,
			"Erro ao buscar tarefas: "+err.Error())
		return
	}
	response.Tarefas = tarefas

	respondWithJSON(w, http.StatusOK, response)
}

// GerarEstrutura handler do endpoint homônimo (contracts/kpi-api.md §4;
// research R15/R16): valida a entrada (400 PT-BR), despacha o
// enfileiramento manual para o serviço e mapeia os erros tipados —
// 404 inexistente, 400 sequência de metas, 409 claim/cooldown/resetMetas
// com tarefas (FR-012; contracts de tarefas §5).
func (h *KPIHandler) GerarEstrutura(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.ParseUint(vars["id"], 10, 32)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "ID inválido")
		return
	}

	var req models.GerarEstruturaRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "JSON inválido: "+err.Error())
		return
	}

	// Validações de entrada (contracts §4 itens 1–4 e 6) antes de qualquer
	// chamada de serviço — mesma fonte única de mensagens (T034).
	if err := service.ValidarGerarEstrutura(&req, uint(id)); err != nil {
		respondWithError(w, http.StatusBadRequest, err.Error())
		return
	}

	ack, err := h.kpiService.GerarEstrutura(&req, uint(id))
	if err != nil {
		switch {
		case errors.Is(err, service.ErrKPINaoEncontrado):
			respondWithError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, service.ErrMetasPendentes):
			respondWithError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, service.ErrKPIEmProcessamento),
			errors.Is(err, service.ErrCooldownAtivo),
			errors.Is(err, service.ErrResetBloqueadoPorTarefas):
			respondWithError(w, http.StatusConflict, err.Error())
		default:
			respondWithError(w, http.StatusInternalServerError,
				"Erro ao registrar trabalho de geração: "+err.Error())
		}
		return
	}

	respondWithJSON(w, http.StatusOK, ack)
}

// GerarTarefas handler do endpoint homônimo (FR-001; contracts/
// kpi-tasks-api.md §3; research R6): SEM corpo de requisição — apenas o id
// da rota. Mapeia os erros tipados do serviço no switch de `errors.Is`
// (precedente do GerarEstrutura): 404 inexistente, 409 sem metas / trava /
// em andamento / cooldown, 500 falha inesperada — mensagens PT-BR.
func (h *KPIHandler) GerarTarefas(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.ParseUint(vars["id"], 10, 32)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "ID inválido")
		return
	}

	ack, err := h.kpiService.GerarTarefas(uint(id))
	if err != nil {
		switch {
		case errors.Is(err, service.ErrKPINaoEncontrado):
			respondWithError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, service.ErrSemMetasParaTarefas),
			errors.Is(err, service.ErrTarefasJaGeradas),
			errors.Is(err, service.ErrKPIEmProcessamento),
			errors.Is(err, service.ErrCooldownAtivo):
			respondWithError(w, http.StatusConflict, err.Error())
		default:
			respondWithError(w, http.StatusInternalServerError,
				"Erro ao registrar geração de tarefas: "+err.Error())
		}
		return
	}

	respondWithJSON(w, http.StatusOK, ack)
}

// GetAllKPIs handler para listar todos os KPIs
func (h *KPIHandler) GetAllKPIs(w http.ResponseWriter, r *http.Request) {
	kpis, err := h.kpiService.GetAllKPIs()
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Erro ao buscar KPIs: "+err.Error())
		return
	}

	respondWithJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"data":    kpis,
		"count":   len(kpis),
	})
}

// HealthCheck handler
func (h *KPIHandler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	respondWithJSON(w, http.StatusOK, map[string]interface{}{
		"status":  "healthy",
		"service": "kpi-requirement-generator",
	})
}

// validateRequest valida os campos obrigatórios. `objetivo` é o último
// check: os testes legados de campos obrigatórios omitem todos — a ordem
// preserva a mensagem específica de cada campo (T015/T022).
func validateRequest(req *models.CreateKPIRequest) error {
	if req.Nome == "" {
		return fmt.Errorf("campo 'nome' é obrigatório")
	}

	if req.IndicadorID == 0 {
		return fmt.Errorf("campo 'indicador_id' é obrigatório")
	}

	if req.TipoMeta == "" {
		return fmt.Errorf("campo 'tipo_meta' é obrigatório")
	}

	if req.Periodicidade == "" {
		return fmt.Errorf("campo 'periodicidade' é obrigatório")
	}

	if req.Objetivo == "" {
		return fmt.Errorf("campo 'objetivo' é obrigatório")
	}

	return nil
}

// Funções auxiliares
func respondWithJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// 304/204 não transportam corpo (Go descartaria o payload); o detalhe
	// fica em log via respondWithError (docs/endpoints.md §POST /kpis).
	if !bodyAllowedForStatus(status) {
		return
	}
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("Erro ao encode JSON: %v", err)
	}
}

func bodyAllowedForStatus(status int) bool {
	switch {
	case status >= 100 && status <= 199:
		return false
	case status == http.StatusNoContent, status == http.StatusNotModified:
		return false
	}
	return true
}

func respondWithError(w http.ResponseWriter, status int, message string) {
	// Sempre registra em log: em 304 o corpo é descartado pelo HTTP e sem
	// esta linha a causa da falha se perderia por completo.
	log.Printf("Erro HTTP %d: %s", status, message)
	respondWithJSON(w, status, map[string]interface{}{
		"success":   false,
		"error":     message,
		"timestamp": models.FormatDataHoraPTBR(time.Now()),
	})
}

func convertToKPIResponse(kpi *models.KPI) *models.KPIResponse {
	resp := &models.KPIResponse{
		ID:          kpi.ID,
		Nome:        kpi.Nome,
		Descricao:   kpi.Descricao,
		Objetivo:    kpi.Objetivo,
		IndicadorID: kpi.IndicadorID,
		CreatedAt:   kpi.DataCriacao,
		Status:      kpi.Status,
	}
	// FR-018: motivo em PT-BR exposto apenas quando houver (omitempty).
	if kpi.UltimoErro != nil {
		resp.ErroProcessamento = *kpi.UltimoErro
	}
	return resp
}

func convertToMetaResponses(metas []models.Meta) []models.MetaResponse {
	var responses []models.MetaResponse
	for _, m := range metas {
		responses = append(responses, models.MetaResponse{
			ID:                  m.ID,
			PeriodoReferencia:   m.PeriodoReferencia,
			ValorMetaNumerica:   m.ValorMetaNumerica,
			ValorMetaPercentual: m.ValorMetaPercentual,
			ValorMetaMin:        m.ValorMetaMin,
			ValorMetaMax:        m.ValorMetaMax,
			TipoMetaRealizado:   m.TipoMetaRealizado,
			Observacao:          m.Observacao,
		})
	}
	return responses
}
