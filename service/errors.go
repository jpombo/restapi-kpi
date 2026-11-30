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

// ErrKPINaoEncontrado sinaliza recurso inexistente na Gerar Estrutura —
// HTTP 404 com corpo padrão (research R15; contracts §4).
var ErrKPINaoEncontrado = errors.New("KPI não encontrado")

// ErrMetasPendentes bloqueia enfileiramento de REQUISITO enquanto a etapa
// META não concluiu com sucesso (FR-009; contracts §4 validação 5) —
// HTTP 400 no handler.
var ErrMetasPendentes = errors.New("as metas do KPI ainda não foram geradas com sucesso")

// ErrSemMetasParaTarefas: geração de tarefas acionada para KPI sem metas
// (FR-002; research R6 passo 2) — HTTP 409; o Ollama nunca é acionado com
// lista vazia.
var ErrSemMetasParaTarefas = errors.New("KPI possui problemas: nenhuma meta registrada para geração de tarefas")

// ErrTarefasJaGeradas: trava única derivada da persistência — ≥1 tarefa
// gravada rejeita nova chamada (FR-009; research R3) — HTTP 409.
var ErrTarefasJaGeradas = errors.New("Tarefas já geradas para este KPI")

// ErrResetBloqueadoPorTarefas: resetMetas=true para KPI com tarefas —
// tarefas são snapshot imutável (FR-012; contracts §5) — HTTP 409.
var ErrResetBloqueadoPorTarefas = errors.New("Não é possível resetar metas: o KPI possui tarefas geradas")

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
