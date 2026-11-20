package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"kpi-requirement-generator/config"
	"kpi-requirement-generator/database"
	"kpi-requirement-generator/handlers"
	"kpi-requirement-generator/ollama"
	"kpi-requirement-generator/routes"
	"kpi-requirement-generator/service"
)

func main() {
	// Carregar configuração
	cfg := config.LoadConfig()

	// Conectar ao banco
	db, err := database.NewDB(cfg)
	if err != nil {
		log.Fatalf("Erro ao conectar ao banco: %v", err)
	}

	// Criar cliente Ollama com timeout
	ollamaClient := ollama.NewClientWithTimeout(cfg.OllamaURL, cfg.OllamaModel, cfg.OllamaTimeout)

	// Criar service
	kpiService := service.NewKPIService(db, ollamaClient)

	// Canal de aviso best-effort: a criação de KPI sinaliza o agente após o
	// Commit para não esperar o próximo tick do ticker (FR-004/FR-012).
	aviso := make(chan struct{}, 1)
	kpiService.SetNotificador(aviso)

	// Criar handler
	kpiHandler := handlers.NewKPIHandler(kpiService)

	// Configurar rotas
	router := routes.SetupRoutes(kpiHandler)

	// Contexto de ciclo de vida ligado aos sinais SIGINT/SIGTERM (FR-009):
	// o mesmo contexto controla o agente e o encerramento do servidor.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Agente de processamento em segundo plano (singleton por instância —
	// FR-004/FR-012), retomando pendentes imediatamente no start (FR-011).
	agenteDone := make(chan struct{})
	go func() {
		service.NovoKPIAgent(kpiService).Run(ctx)
		close(agenteDone)
	}()

	// Configurar servidor
	server := &http.Server{
		Addr:        ":8080",
		Handler:     router,
		ReadTimeout: 30 * time.Second,
		// WriteTimeout precisa cobrir a geração síncrona completa:
		// OLLAMA_TIMEOUT (config, padrão 600 s) + margem. Um valor menor
		// matava a conexão no meio da chamada ao Ollama (socket hang up)
		// antes do timeout do cliente — divergência corrigida no T042.
		WriteTimeout: time.Duration(cfg.OllamaTimeout+60) * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	servidorDone := make(chan error, 1)
	go func() {
		log.Println("Servidor iniciado na porta 8080")
		log.Println("Endpoints disponíveis:")
		log.Println("  POST   /api/v1/kpis                    - Criar KPI com metas (status CRIADO; geração via agente)")
		log.Println("  GET    /api/v1/kpis                    - Listar todos os KPIs")
		log.Println("  GET    /api/v1/kpis/{id}               - Buscar KPI por ID")
		log.Println("  POST   /api/v1/kpis/{id}/generate-structure - Gerar Estrutura (enfileira META/REQUISITO)")
		log.Println("  GET    /api/v1/health                  - Health check")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			servidorDone <- err
			return
		}
		servidorDone <- nil
	}()

	// Aguardar sinal de encerramento ou falha do servidor.
	select {
	case <-ctx.Done():
		log.Println("Sinal de encerramento recebido — iniciando shutdown gracioso")
	case err := <-servidorDone:
		if err != nil {
			log.Printf("Servidor falhou: %v", err)
		}
		stop()
	}

	stop() // impede novas capturas de sinal durante o shutdown

	// 1) Drenar o agente: espera o ciclo em voo concluir (o contexto já está
	//    cancelado — gerações em andamento abortam e claims são liberados),
	//    com timeout limitado para nunca pendurar o shutdown (FR-009).
	select {
	case <-agenteDone:
		log.Println("Agente drenado")
	case <-time.After(5 * time.Second):
		log.Println("Aviso: agente não drenou no tempo limite de 5 s")
	}

	// 2) Encerrar o servidor: espera requisições ativas terminarem.
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("Aviso: falha no shutdown do servidor: %v", err)
	}
	log.Println("Servidor encerrado")

	// 3) Fechar o banco por último (após agente e servidor — nenhum uso
	//    restante da conexão).
	if err := db.Close(); err != nil {
		log.Printf("Aviso: falha ao fechar o banco: %v", err)
	}
	log.Println("Shutdown concluído")
}
