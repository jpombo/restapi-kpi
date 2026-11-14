package service

import (
	"errors"
	"fmt"
	"time"

	"kpi-requirement-generator/models"
)

// ErrKPIEmProcessamento: claim ativo no mesmo KPI (agente ou chamada
// anterior) — HTTP 409 (FR-017, contracts §5).
var ErrKPIEmProcessamento = errors.New("Já há um processamento em andamento para este KPI")

// ErrCooldownAtivo é o alvo sentinela para a barreira de retry de FALHA
// (FR-013). A mensagem completa (com o horário) está em cooldownError.
var ErrCooldownAtivo = errors.New("Novo processamento disponível")

// ErrIndicadorNaoEncontrado sinaliza referência inválida no request de criação
// (entrada do cliente, não falha de servidor) — HTTP 404 no handler de criação
// (FR-003/SC-006, T045).
var ErrIndicadorNaoEncontrado = errors.New("não encontrado")

// cooldownError carrega o instante em que a nova tentativa fica elegível.
type cooldownError struct {
	ate time.Time
}

// Error formata a mensagem PT-BR exigida pelo contrato:
// "Novo processamento disponível após <dd/mm/yyyy HH:mm>" (dd/mm/yyyy HH:mm no
// fuso America/Sao_Paulo — Constituição VI).
func (e *cooldownError) Error() string {
	return fmt.Sprintf("Novo processamento disponível após %s",
		models.FormatDataHoraPTBR(e.ate))
}

// Is permite errors.Is(err, ErrCooldownAtivo).
func (e *cooldownError) Is(target error) bool {
	return target == ErrCooldownAtivo
}

// NovoCooldownAtivo constrói o erro de cooldown com o horário elegível.
func NovoCooldownAtivo(ate time.Time) error {
	return &cooldownError{ate: ate}
}
