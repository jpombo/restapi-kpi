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
//   - FALHA: elegível quando now >= dataUltimaTentativa + Cooldown(tentativas);
//   - PROCESSADO e status desconhecido: nunca elegível para o agente.
func Elegivel(status string, tentativas uint, dataUltimaTentativa, now time.Time) bool {
	switch status {
	case models.StatusCriado:
		return true
	case models.StatusFalha:
		return !now.Before(dataUltimaTentativa.Add(Cooldown(tentativas)))
	default:
		return false
	}
}
