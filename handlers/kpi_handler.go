package handlers

import (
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
	CreateKPIWithMetasAndGenerateRequirements(req *models.CreateKPIRequest) (*models.CompleteKPIResponse, error)
	GetKPIWithMetas(kpiID uint) (*models.KPI, []models.Meta, error)
	GenerateRequirementsForExistingKPI(kpiID uint) (*models.GeneratedRequirements, error)
	GetAllKPIs() ([]models.KPIResponse, error)
	GetRequisitosByKPI(kpiID uint) (*models.GeneratedRequirements, error)
}

type KPIHandler struct {
	kpiService KPIProvider
}

func NewKPIHandler(kpiService KPIProvider) *KPIHandler {
	return &KPIHandler{
		kpiService: kpiService,
	}
}

// CreateKPIWithMetas handler para criar KPI e metas em uma única transação
// (a geração de requisitos via Ollama não acontece aqui — FR-001).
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

	// Processar KPI (insere KPI + metas na mesma transação)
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
		respondWithError(w, http.StatusNotFound, "KPI não encontrado: "+err.Error())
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
	if reqs != nil {
		reqs.KPIAnalisado.ID = kpi.ID
		reqs.KPIAnalisado.Nome = kpi.Nome
		reqs.KPIAnalisado.TipoMeta = kpi.TipoMeta
		reqs.KPIAnalisado.Periodicidade = kpi.Periodicidade
		response.Requisitos = reqs
	}

	respondWithJSON(w, http.StatusOK, response)
}

// GenerateRequirementsForKPI handler para gerar requisitos para um KPI existente
func (h *KPIHandler) GenerateRequirementsForKPI(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	idStr := vars["id"]

	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "ID inválido")
		return
	}

	requirements, err := h.kpiService.GenerateRequirementsForExistingKPI(uint(id))
	if err != nil {
		// Conflitos de processamento (claim/cooldown) → 409 com a mensagem
		// PT-BR do serviço (contracts §5, FR-017/FR-013); demais falhas
		// mantêm o 304 histórico com detalhe no log.
		if errors.Is(err, service.ErrKPIEmProcessamento) || errors.Is(err, service.ErrCooldownAtivo) {
			respondWithError(w, http.StatusConflict, err.Error())
			return
		}
		respondWithError(w, http.StatusNotModified, "Erro ao gerar requisitos: "+err.Error())
		return
	}

	respondWithJSON(w, http.StatusOK, map[string]interface{}{
		"success":    true,
		"kpi_id":     id,
		"requisitos": requirements,
		"message":    "Requisitos gerados com sucesso",
	})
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

// validateRequest valida os campos obrigatórios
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
		ID:            kpi.ID,
		Nome:          kpi.Nome,
		Descricao:     kpi.Descricao,
		IndicadorID:   kpi.IndicadorID,
		TipoMeta:      kpi.TipoMeta,
		Periodicidade: kpi.Periodicidade,
		CreatedAt:     kpi.DataCriacao,
		Status:        kpi.Status,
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
			Ano:                 m.Ano,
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
