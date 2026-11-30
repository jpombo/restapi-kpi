package service

import (
	"time"

	"kpi-requirement-generator/models"
)

// Cooldown retorna o intervalo mínimo antes da nova tentativa de processamento
// de um KPI em FALHA: 15 minutos até 5 tentativas e 24 horas a partir da 6ª
// (FR-006, FR-013). Regra pura, sem I/O.
func Cooldown(tentativas uint) time.Duration {
	if tentativas <= 5 {
		return 15 * time.Minute
	}
	return 24 * time.Hour
}

// Elegivel responde se o varredor do agente deve tentar processar o KPI dado
// o seu status de processamento (regra pura, data-model §2):
//   - CRIADO: sempre elegível (retomada, FR-011);
//   - Falha Metas / Falha Requisitos (estado falho da etapa — T004): elegível
//     quando now >= dataUltimaTentativa + Cooldown(tentativas);
//   - PROCESSADO, EM_PROCESSAMENTO e status desconhecido: nunca elegível.
func Elegivel(status string, tentativas uint, dataUltimaTentativa, now time.Time) bool {
	switch status {
	case models.StatusCriado:
		return true
	case models.StatusFalhaMetas, models.StatusFalhaRequisitos:
		return !now.Before(dataUltimaTentativa.Add(Cooldown(tentativas)))
	default:
		return false
	}
}

// ElegivelTrabalho avalia as regras puras de elegibilidade de um trabalho da
// fila `trabalho_geracao` para o varredor do agente (FR-009/FR-017; research
// R4; data-model §5.2), sem I/O:
//   - etapa: PENDENTE é sempre elegível; FALHA é elegível quando
//     agora >= dataUltimaTentativa + Cooldown(tentativas) (mesma política de
//     15 min/24 h do KPI); EM_PROCESSAMENTO e CONCLUIDO nunca são elegíveis;
//   - sequência: um REQUISITO ou uma TAREFA só é elegível quando não existe
//     trabalho META do mesmo KPI em PENDENTE, EM_PROCESSAMENTO ou FALHA
//     (metas → demais etapas; FR-004 — REQUISITO aberto não bloqueia TAREFA).
//
// `metasDoKPI` são os trabalhos META do mesmo KPI (restringidos pelo chamador;
// metas de outros KPIs são ignoradas). Para um trabalho META a sequência não
// se aplica — passe nil.
func ElegivelTrabalho(t *models.TrabalhoGeracao, agora time.Time, metasDoKPI []*models.TrabalhoGeracao) bool {
	if t == nil {
		return false
	}

	switch t.Status {
	case models.TrabalhoPendente:
		// sempre elegível por etapa
	case models.TrabalhoFalha:
		if agora.Before(dataOuZero(t.DataUltimaTentativa).Add(Cooldown(t.TentativasFalha))) {
			return false
		}
	default:
		return false
	}

	if (t.Tipo == models.TrabalhoTipoRequisito || t.Tipo == models.TrabalhoTipoTarefa) &&
		temMetaAberta(t.KPIID, metasDoKPI) {
		return false
	}
	return true
}

// temMetaAberta responde se existe algum trabalho META (do mesmo kpiID) em
// PENDENTE, EM_PROCESSAMENTO ou FALHA — a etapa de metas ainda não concluiu.
// A checagem de tipo é defesa em profundidade: mesmo com a lista do sweep
// contendo outra etapa, apenas META bloqueia (FR-004 — REQUISITO/TAREFA
// abertos não contam como meta em aberto).
func temMetaAberta(kpiID uint, metas []*models.TrabalhoGeracao) bool {
	for _, m := range metas {
		if m == nil || m.KPIID != kpiID || m.Tipo != models.TrabalhoTipoMeta {
			continue
		}
		switch m.Status {
		case models.TrabalhoPendente, models.TrabalhoEmProcessamento, models.TrabalhoFalha:
			return true
		}
	}
	return false
}
