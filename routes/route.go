package routes

import (
	"kpi-requirement-generator/handlers"

	"github.com/gorilla/mux"
)

func SetupRoutes(handler *handlers.KPIHandler) *mux.Router {
	router := mux.NewRouter()

	// BL-0014: sem middleware global de Content-Type — ele marcava 404/405
	// do mux (corpo texto) como application/json. O header é setado apenas
	// nos responders do serviço (handlers.respondWithJSON/respondWithError).
	api := router.PathPrefix("/api/v1").Subrouter()

	// Health check
	api.HandleFunc("/health", handler.HealthCheck).Methods("GET")

	// Rotas de KPI
	api.HandleFunc("/kpis", handler.CreateKPIWithMetas).Methods("POST")
	api.HandleFunc("/kpis", handler.GetAllKPIs).Methods("GET")
	api.HandleFunc("/kpis/{id}", handler.GetKPI).Methods("GET")
	api.HandleFunc("/kpis/{id}/generate-structure", handler.GerarEstrutura).Methods("POST")
	// Feature 006 (FR-001): geração de tarefas — sem corpo, só o id da rota.
	api.HandleFunc("/kpis/{id}/generate-tasks", handler.GerarTarefas).Methods("POST")

	return router
}
