package service

import (
	"context"
	"fmt"
	"log"
	"time"

	"kpi-requirement-generator/models"
)

// intervaloVarredura do agente em segundo plano (constante — research R14).
const intervaloVarredura = 60 * time.Second

// KPIAgent é o agente singleton por instância da aplicação: varre a fila
// trabalho_geracao (PENDENTE sempre + FALHA por cooldown — T007) e processa
// UM trabalho elegível por ciclo em ordem de fila, com claim atômico por
// KPI e a sequência metas → requisitos (FR-009, FR-012, FR-017).
// Não é estado persistido — coordenação entre processos fica fora de
// escopo (Assumptions).
type KPIAgent struct {
	svc *KPIService
	now func() time.Time
}

// NovoKPIAgent cria o agente com a varredura de 60 s.
func NovoKPIAgent(svc *KPIService) *KPIAgent {
	return &KPIAgent{svc: svc, now: time.Now}
}

// Run executa o loop do agente até o context ser cancelado (FR-009:
// encerramento limpo). Antes do primeiro ciclo re-enfileira trabalhos
// EM_PROCESSAMENTO deixados por reinício anterior (retomada — FR-011/FR-012;
// research R14) e reage tanto ao ticker quanto ao aviso best-effort da
// criação (contracts §3).
func (a *KPIAgent) Run(ctx context.Context) {
	if err := a.svc.db.ReenfileirarTrabalhosInterrompidos(); err != nil {
		log.Printf("Erro ao reenfileirar trabalhos interrompidos: %v", err)
	}

	ticker := time.NewTicker(intervaloVarredura)
	defer ticker.Stop()
	aviso := a.svc.Notificador()

	log.Printf("Agente de processamento iniciado (varredura a cada %v)", intervaloVarredura)

	// Retomada imediata no start: processa pendentes antes de esperar o
	// primeiro ticker (FR-011).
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
		case <-aviso:
			// Criação enfileirou novos trabalhos: varre sem esperar o
			// ticker (sinais descartados são recuperados no próximo tick).
			if err := a.processarCiclo(ctx); err != nil {
				log.Printf("Erro no ciclo do agente: %v", err)
			}
		}
	}
}

// processarCiclo varre a fila e processa UM trabalho elegível por ciclo
// (FR-012), em ordem de fila (data_criacao ASC), com claim por KPI
// (FR-017) e a regra pura de sequência metas → requisitos (FR-009).
// Chamadas ao Ollama nunca são paralelas para o mesmo registro (SC-010).
func (a *KPIAgent) processarCiclo(ctx context.Context) error {
	trabalhos, err := a.svc.db.ListarTrabalhosPendentes()
	if err != nil {
		return fmt.Errorf("erro ao listar trabalhos de geração: %w", err)
	}

	ponteiros := make([]*models.TrabalhoGeracao, len(trabalhos))
	for i := range trabalhos {
		ponteiros[i] = &trabalhos[i]
	}
	metasDoKPI := filtrarMetas(ponteiros)
	agora := a.now()

	for _, t := range ponteiros {
		// Cancelamento (shutdown): não inicia novo processamento (FR-009).
		if ctx.Err() != nil {
			return nil
		}
		if !ElegivelTrabalho(t, agora, metasDoKPI) {
			continue
		}
		if !TryClaim(uint32(t.KPIID)) {
			// Claim ocupado (geração manual em andamento) — pula (FR-017).
			continue
		}
		a.processarTrabalho(ctx, t)
		// FR-012: um trabalho por ciclo — o REQUISITO só roda no ciclo
		// seguinte, após a projeção de status das metas.
		break
	}
	return nil
}

// filtrarMetas devolve os trabalhos META do sweep: ElegivelTrabalho usa o
// conjunto para manter REQUISITO bloqueado enquanto metas não concluírem
// (FR-009). Trabalhos de outros KPIs são filtrados na regra pura.
func filtrarMetas(trabalhos []*models.TrabalhoGeracao) []*models.TrabalhoGeracao {
	var metas []*models.TrabalhoGeracao
	for _, t := range trabalhos {
		if t != nil && t.Tipo == models.TrabalhoTipoMeta {
			metas = append(metas, t)
		}
	}
	return metas
}

// processarTrabalho executa a etapa com o claim já adquirido, liberando-o
// em todas as saídas (sucesso, falha ou cancelamento — FR-017).
func (a *KPIAgent) processarTrabalho(ctx context.Context, t *models.TrabalhoGeracao) {
	defer Release(uint32(t.KPIID))
	if err := a.svc.ExecutarEtapa(ctx, t); err != nil {
		log.Printf("Agente: etapa %s do KPI %d falhou: %v", t.Tipo, t.KPIID, err)
	}
}

// dataOuZero converte o ponteiro de data da última tentativa para o valor
// usado pela regra pura (zero = janela sempre vencida).
func dataOuZero(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}
