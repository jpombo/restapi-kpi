package service

import (
	"context"
	"fmt"
	"log"
	"time"
)

// intervaloVarredura do agente em segundo plano (constante — research R14).
const intervaloVarredura = 60 * time.Second

// KPIAgent é o agente singleton por instância da aplicação: varre os KPIs
// elegíveis (CRIADO/FALHA) e gera requisitos com claim atômico por registro
// (FR-004, FR-005, FR-012, FR-017). Não é estado persistido — coordenação
// entre processos fica fora de escopo (Assumptions).
type KPIAgent struct {
	svc *KPIService
	now func() time.Time
}

// NovoKPIAgent cria o agente com a varredura de 60 s.
func NovoKPIAgent(svc *KPIService) *KPIAgent {
	return &KPIAgent{svc: svc, now: time.Now}
}

// Run executa o loop do agente até o context ser cancelado (FR-009:
// encerramento limpo — o cancelamento aborta qualquer geração em voo e o
// loop retorna sem iniciar novo processamento).
func (a *KPIAgent) Run(ctx context.Context) {
	ticker := time.NewTicker(intervaloVarredura)
	defer ticker.Stop()

	log.Printf("Agente de processamento iniciado (varredura a cada %v)", intervaloVarredura)

	// Retomada imediata no start (FR-011): processa pendentes deixados por
	// reinício/cancelamento anterior antes de esperar o primeiro ticker.
	if err := a.processarCiclo(ctx); err != nil {
		log.Printf("Erro no ciclo inicial do agente: %v", err)
	}

	for {
		select {
		case <-ctx.Done():
			log.Println("Agente encerrado: contexto cancelado")
			return
		case <-ticker.C:
			if err := a.processarCiclo(ctx); err != nil {
				log.Printf("Erro no ciclo do agente: %v", err)
			}
		}
	}
}

// processarCiclo executa uma varredura: seleciona candidatos (filtros
// parametrizados no banco), aplica a regra pura de elegibilidade (cooldown
// 15 min / 24 h — FR-006) e processa sequencialmente por data_criacao ASC
// com claim por KPI (FR-017). Chamadas ao Ollama nunca são paralelas para
// o mesmo registro (SC-010) nem entre si (processamento sequencial).
func (a *KPIAgent) processarCiclo(ctx context.Context) error {
	pendentes, err := a.svc.db.ListarPendentesParaProcessamento()
	if err != nil {
		return fmt.Errorf("erro ao listar KPIs pendentes: %w", err)
	}

	agora := a.now()
	for _, kpi := range pendentes {
		// Cancelamento (shutdown): não inicia novo processamento (FR-009).
		if ctx.Err() != nil {
			return nil
		}
		if !Elegivel(kpi.Status, kpi.TentativasFalha, dataOuZero(kpi.DataUltimaTentativa), agora) {
			continue
		}
		if !TryClaim(uint32(kpi.ID)) {
			// Claim ocupado (geração manual em andamento) — pula (FR-017).
			continue
		}
		a.processarKPI(ctx, kpi.ID)
	}
	return nil
}

// processarKPI executa a geração de um KPI com o claim já adquirido,
// liberando-o em todas as saídas (sucesso, falha ou cancelamento).
func (a *KPIAgent) processarKPI(ctx context.Context, kpiID uint) {
	defer Release(uint32(kpiID))

	kpi, err := a.svc.db.GetKPIWithIndicador(kpiID)
	if err != nil {
		log.Printf("Agente: não foi possível carregar o KPI %d: %v", kpiID, err)
		return
	}

	reqs, err := a.svc.generateRequirementsFromKPI(ctx, kpi)
	if err != nil {
		if ctx.Err() != nil {
			// Cancelamento de shutdown não é falha de negócio: sem
			// incremento de tentativas — a retomada acontece no próximo
			// start (FR-011).
			log.Printf("Agente: geração do KPI %d cancelada", kpiID)
			return
		}
		motivo := "Falha ao gerar requisitos: " + err.Error()
		if regErr := a.svc.db.RegistrarFalhaGeracao(kpiID, motivo); regErr != nil {
			log.Printf("Agente: erro ao registrar falha do KPI %d: %v", kpiID, regErr)
			return
		}
		log.Printf("Agente: KPI %d → FALHA (%s)", kpiID, motivo)
		return
	}

	if err := a.svc.finalizarSucesso(kpiID, reqs); err != nil {
		log.Printf("Agente: erro ao concluir geração do KPI %d: %v", kpiID, err)
		return
	}
	log.Printf("Agente: KPI %d → PROCESSADO", kpiID)
}

// dataOuZero converte o ponteiro de data da última tentativa para o valor
// usado pela regra pura (zero = janela sempre vencida).
func dataOuZero(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}
