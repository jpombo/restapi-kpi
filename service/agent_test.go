package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"kpi-requirement-generator/models"
)

// kpiIndicadorRowsStatus monta o resultset de GetKPIWithIndicador com o
// status de processamento desejado.
func kpiIndicadorRowsStatus(kpiID uint, status string, tentativas uint,
	ultimoErro *string, dataUltima *time.Time) *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "indicador_id", "nome", "descricao", "objetivo", "ativo",
		"data_criacao", "status", "tentativas_falha", "ultimo_erro",
		"data_ultima_tentativa",
		"i_id", "i_nome", "i_descricao", "i_unidade",
	}).AddRow(kpiID, 1, "KPI Teste", nil, "Reduzir falhas", true,
		time.Now(), status, tentativas, ultimoErro, dataUltima,
		1, "Indicador X", nil, nil)
}

// ---------------------------------------------------------------------------
// T023 — um trabalho por ciclo (FR-012) sobre a fila trabalho_geracao
// ---------------------------------------------------------------------------

func TestAgente_UmTrabalhoPorCiclo(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator(reqsJSON, nil)
	gen.goalsResponse = metasJSON
	svc := NewKPIService(db, gen)
	agente := NovoKPIAgent(svc)

	// Sweep com META de dois KPIs: apenas o primeiro é processado no ciclo
	// (FR-012 — um trabalho por ciclo; o segundo espera o próximo).
	meta10 := trabalhoMetaPendente()
	meta20 := trabalhoMetaPendente()
	meta20.ID = 3
	meta20.KPIID = 20
	mock.ExpectQuery("FROM trabalho_geracao").
		WillReturnRows(trabalhosRows(meta10, meta20))
	expectEtapaMetaSucesso(mock)

	if err := agente.processarCiclo(context.Background()); err != nil {
		t.Fatalf("ciclo do agente falhou: %v", err)
	}
	if gen.goalsCalls() != 1 {
		t.Errorf("esperava exatamente 1 chamada de metas no ciclo, obteve %d", gen.goalsCalls())
	}
	if gen.reqsCalls() != 0 {
		t.Errorf("requisitos não deveriam rodar no mesmo ciclo das metas, obteve %d", gen.reqsCalls())
	}
	// ExpectationsWereMet (cleanup) valida a etapa única; o claim do KPI 20
	// jamais foi adquirido.
	if !TryClaim(20) {
		t.Error("claim do segundo KPI não deveria ter sido adquirido")
	} else {
		Release(20)
	}
}

// ---------------------------------------------------------------------------
// T022 — barreira de elegibilidade/cooldown com injeção de now (FR-006)
// ---------------------------------------------------------------------------

func TestAgente_IgnoraFALHAForaDaJanelaDeCooldown(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator(reqsJSON, nil)
	gen.goalsResponse = metasJSON
	svc := NewKPIService(db, gen)

	fixo := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	agente := NovoKPIAgent(svc)
	agente.now = func() time.Time { return fixo }

	// REQUISITO em FALHA há 10 min com 1 tentativa: cooldown de 15 min
	// ainda vale (FR-006/FR-017) — sem META aberta no sweep.
	ult := fixo.Add(-10 * time.Minute)
	reqFalha := trabalhoRequisitoPendente()
	reqFalha.Status = models.TrabalhoFalha
	reqFalha.TentativasFalha = 1
	reqFalha.DataUltimaTentativa = &ult
	mock.ExpectQuery("FROM trabalho_geracao").WillReturnRows(trabalhosRows(reqFalha))

	if err := agente.processarCiclo(context.Background()); err != nil {
		t.Fatalf("ciclo falhou: %v", err)
	}
	if gen.goalsCalls() != 0 || gen.reqsCalls() != 0 {
		t.Errorf("etapa não deveria rodar dentro do cooldown (FR-006): metas=%d requisitos=%d",
			gen.goalsCalls(), gen.reqsCalls())
	}
	// Apenas a varredura foi executada (nenhuma transação esperada).
}

func TestAgente_ProcessaFALHAAposCooldown(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator(reqsJSON, nil)
	svc := NewKPIService(db, gen)

	fixo := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	agente := NovoKPIAgent(svc)
	agente.now = func() time.Time { return fixo }

	// Última tentativa há 20 min com 1 falha: cooldown de 15 min vencido —
	// o REQUISITO (sem META aberta) é reprocessado e conclui (SC-004).
	ult := fixo.Add(-20 * time.Minute)
	reqFalha := trabalhoRequisitoPendente()
	reqFalha.Status = models.TrabalhoFalha
	reqFalha.TentativasFalha = 1
	reqFalha.DataUltimaTentativa = &ult
	mock.ExpectQuery("FROM trabalho_geracao").WillReturnRows(trabalhosRows(reqFalha))
	expectEtapaRequisitoSucesso(mock)

	if err := agente.processarCiclo(context.Background()); err != nil {
		t.Fatalf("ciclo falhou: %v", err)
	}
	if gen.reqsCalls() != 1 {
		t.Errorf("esperava 1 tentativa de requisitos após o cooldown, obteve %d", gen.reqsCalls())
	}
	// ExpectationsWereMet valida a transição PROCESSADO após o cooldown.
}

func TestAgente_NuncaRegeneraPROCESSADO(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator(reqsJSON, nil)
	gen.goalsResponse = metasJSON
	svc := NewKPIService(db, gen)

	agente := NovoKPIAgent(svc)
	agente.now = func() time.Time { return time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC) }

	// Defesa em profundidade: mesmo que a varredura devolva CONCLUIDO,
	// a regra pura ElegivelTrabalho o rejeita (data-model §5.2).
	reqConcl := trabalhoRequisitoPendente()
	reqConcl.Status = models.TrabalhoConcluido
	mock.ExpectQuery("FROM trabalho_geracao").WillReturnRows(trabalhosRows(reqConcl))

	if err := agente.processarCiclo(context.Background()); err != nil {
		t.Fatalf("ciclo falhou: %v", err)
	}
	if gen.goalsCalls() != 0 || gen.reqsCalls() != 0 {
		t.Errorf("agente não deveria regenerar trabalho CONCLUIDO: metas=%d requisitos=%d",
			gen.goalsCalls(), gen.reqsCalls())
	}
}

// ---------------------------------------------------------------------------
// T016 — US1: pipeline metas → requisitos na fila trabalho_geracao
// (FR-009..FR-012, FR-017; SC-002..SC-004; fakes independentes por etapa)
// ---------------------------------------------------------------------------

// trabalhosRows monta o resultset de ListarTrabalhosPendentes.
func trabalhosRows(ts ...models.TrabalhoGeracao) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{
		"id", "kpi_id", "tipo", "origem", "reset", "objetivo", "tipo_meta",
		"periodicidade", "tecnico", "naotecnico", "status", "tentativas_falha",
		"ultimo_erro", "data_ultima_tentativa", "data_criacao",
	})
	for _, t := range ts {
		rows = rows.AddRow(t.ID, t.KPIID, t.Tipo, t.Origem, t.Reset, t.Objetivo,
			t.TipoMeta, t.Periodicidade, t.Tecnico, t.Naotecnico, t.Status,
			t.TentativasFalha, t.UltimoErro, t.DataUltimaTentativa, t.DataCriacao)
	}
	return rows
}

func trabalhoMetaPendente() models.TrabalhoGeracao {
	objetivo := "Reduzir falhas de entrega"
	tipoMeta := "MAIOR"
	periodicidade := "MENSAL"
	return models.TrabalhoGeracao{
		ID: 1, KPIID: 10, Tipo: models.TrabalhoTipoMeta,
		Origem: models.TrabalhoOrigemAutomatica, Reset: false,
		Objetivo: &objetivo, TipoMeta: &tipoMeta, Periodicidade: &periodicidade,
		Status: models.TrabalhoPendente, DataCriacao: time.Now(),
	}
}

func trabalhoRequisitoPendente() models.TrabalhoGeracao {
	return models.TrabalhoGeracao{
		ID: 2, KPIID: 10, Tipo: models.TrabalhoTipoRequisito,
		Origem: models.TrabalhoOrigemAutomatica, Reset: false,
		Status: models.TrabalhoPendente, DataCriacao: time.Now(),
	}
}

// expectEtapaMetaSucesso enfileira o ciclo completo de sucesso da etapa META:
// carga do KPI → início (Gerando Metas) → status pós-metas → DELETE das
// metas fora do ano de criação (FR-022) + INSERT do conjunto + CONCLUIDO +
// projeção Gerando Requisitos (REQUISITO PENDENTE).
func expectEtapaMetaSucesso(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
	expectIniciarEtapa(mock, 1, 10, models.StatusGerandoMetas)
	mock.ExpectQuery("SELECT status FROM trabalho_geracao").
		WithArgs(uint(10), models.TrabalhoTipoRequisito).
		WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow(models.TrabalhoPendente))
	mock.ExpectBegin()
	// FR-022: sem reset, descarta legado fora do ano de criação antes do merge.
	mock.ExpectExec("DELETE FROM meta WHERE kpi_id = \\? AND ano != \\?").
		WithArgs(uint(10), models.AnoEmSP(time.Now())).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("FROM meta").
		WillReturnRows(sqlmock.NewRows([]string{"id", "kpi_id", "ano", "periodo_referencia"}))
	mock.ExpectExec("INSERT INTO meta").WillReturnResult(sqlmock.NewResult(100, 1))
	mock.ExpectExec(`UPDATE trabalho_geracao SET status = \? WHERE id = \?`).
		WithArgs(models.TrabalhoConcluido, uint(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE kpi SET status = \?, tentativas_falha = 0, ultimo_erro = NULL, data_ultima_tentativa = NOW\(\) WHERE id = \?`).
		WithArgs(models.StatusGerandoRequisitos, uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
}

// expectEtapaRequisitoSucesso enfileira o ciclo de sucesso da etapa REQUISITO:
// carga → início (Gerando Requisitos) → INSERTs do conjunto → CONCLUIDO →
// PROCESSADO limpando contadores (FR-011/FR-012, SC-009).
func expectEtapaRequisitoSucesso(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
	expectIniciarEtapa(mock, 2, 10, models.StatusGerandoRequisitos)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT id, kpi_id, codigo FROM requisito_kpi`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "kpi_id", "codigo"}))
	mock.ExpectQuery("SELECT id FROM categoria_nao_funcional").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
	mock.ExpectExec("INSERT INTO requisito_kpi").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO requisito_kpi").WillReturnResult(sqlmock.NewResult(2, 1))
	mock.ExpectExec(`UPDATE trabalho_geracao SET status = \? WHERE id = \?`).
		WithArgs(models.TrabalhoConcluido, uint(2)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE kpi SET status = \?, tentativas_falha = 0, ultimo_erro = NULL, data_ultima_tentativa = NOW\(\) WHERE id = \?`).
		WithArgs(models.StatusProcessado, uint(10)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
}

// SC-002: o ciclo processa o trabalho META primeiro; REQUISITO só roda em
// ciclo seguinte (1 trabalho por ciclo + sequência metas→requisitos).
func TestAgente_CicloProcessaMetaAntesDeRequisito(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator(reqsJSON, nil)
	gen.goalsResponse = metasJSON
	svc := NewKPIService(db, gen)
	agente := NovoKPIAgent(svc)

	mock.ExpectQuery("FROM trabalho_geracao").
		WillReturnRows(trabalhosRows(trabalhoMetaPendente(), trabalhoRequisitoPendente()))
	expectEtapaMetaSucesso(mock)

	if err := agente.processarCiclo(context.Background()); err != nil {
		t.Fatalf("ciclo falhou: %v", err)
	}
	if gen.goalsCalls() != 1 {
		t.Errorf("esperava 1 chamada de GenerateGoals, obteve %d", gen.goalsCalls())
	}
	if gen.reqsCalls() != 0 {
		t.Errorf("REQUISITO não pode rodar antes da META concluir (FR-009), obteve %d chamadas",
			gen.reqsCalls())
	}
}

// SC-003: falha na etapa de metas → status Falha Metas e o trabalho
// REQUISITO não executa (processo interrompido — FR-010).
func TestAgente_FalhaMetasInterrompeRequisitos(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator(reqsJSON, nil) // requisitos ok, mas jamais chamados
	gen.goalsErr = errors.New("ollama fora do ar")
	svc := NewKPIService(db, gen)
	agente := NovoKPIAgent(svc)

	mock.ExpectQuery("FROM trabalho_geracao").
		WillReturnRows(trabalhosRows(trabalhoMetaPendente(), trabalhoRequisitoPendente()))
	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
	expectIniciarEtapa(mock, 1, 10, models.StatusGerandoMetas)
	motivo := "Falha ao gerar metas: erro ao chamar Ollama: ollama fora do ar"
	expectFalhaEtapa(mock, models.StatusFalhaMetas, motivo, 1, 10)

	if err := agente.processarCiclo(context.Background()); err != nil {
		t.Fatalf("ciclo falhou: %v", err)
	}
	if gen.goalsCalls() != 1 {
		t.Errorf("esperava 1 tentativa de metas, obteve %d", gen.goalsCalls())
	}
	if gen.reqsCalls() != 0 {
		t.Errorf("REQUISITO não pode executar após falha de metas (FR-010), obteve %d chamadas",
			gen.reqsCalls())
	}
}

// SC-002/SC-009: sucesso META seguido de sucesso REQUISITO → PROCESSADO.
func TestAgente_MetasESucessoRequisito_Processado(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator(reqsJSON, nil)
	gen.goalsResponse = metasJSON
	svc := NewKPIService(db, gen)
	agente := NovoKPIAgent(svc)

	// ciclo 1: META conclui → Gerando Requisitos
	mock.ExpectQuery("FROM trabalho_geracao").
		WillReturnRows(trabalhosRows(trabalhoMetaPendente(), trabalhoRequisitoPendente()))
	expectEtapaMetaSucesso(mock)

	// ciclo 2: apenas REQUISITO segue na varredura (META CONCLUIDO) → PROCESSADO
	mock.ExpectQuery("FROM trabalho_geracao").
		WillReturnRows(trabalhosRows(trabalhoRequisitoPendente()))
	expectEtapaRequisitoSucesso(mock)

	if err := agente.processarCiclo(context.Background()); err != nil {
		t.Fatalf("ciclo 1 falhou: %v", err)
	}
	if err := agente.processarCiclo(context.Background()); err != nil {
		t.Fatalf("ciclo 2 falhou: %v", err)
	}
	if gen.goalsCalls() != 1 || gen.reqsCalls() != 1 {
		t.Errorf("esperava exatamente 1 chamada por etapa, obteve metas=%d requisitos=%d",
			gen.goalsCalls(), gen.reqsCalls())
	}
}

// SC-004: falha de requisitos após metas ok → Falha Requisitos com as metas
// preservadas; a retentativa seguinte executa APENAS o trabalho REQUISITO
// (FR-010/FR-017).
func TestAgente_FalhaRequisitos_RetentaApenasRequisito(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator(reqsJSON, nil)
	gen.goalsResponse = metasJSON
	svc := NewKPIService(db, gen)
	agente := NovoKPIAgent(svc)

	fixo := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	agente.now = func() time.Time { return fixo }

	// ciclo 1: META conclui com sucesso
	mock.ExpectQuery("FROM trabalho_geracao").
		WillReturnRows(trabalhosRows(trabalhoMetaPendente(), trabalhoRequisitoPendente()))
	expectEtapaMetaSucesso(mock)

	// ciclo 2: REQUISITO falha → Falha Requisitos (metas não são tocadas)
	mock.ExpectQuery("FROM trabalho_geracao").
		WillReturnRows(trabalhosRows(trabalhoRequisitoPendente()))
	mock.ExpectQuery("k.id, k.indicador_id, k.nome").WillReturnRows(kpiWithIndicadorRows())
	expectIniciarEtapa(mock, 2, 10, models.StatusGerandoRequisitos)
	motivo := "Falha ao gerar requisitos: erro ao chamar Ollama: ollama indisponível"
	expectFalhaEtapa(mock, models.StatusFalhaRequisitos, motivo, 2, 10)

	// ciclo 3: cooldown de 15 min vencido (última tentativa há 20 min) →
	// somente o REQUISITO é reprocessado
	falhaAntiga := fixo.Add(-20 * time.Minute)
	reqFalha := trabalhoRequisitoPendente()
	reqFalha.Status = models.TrabalhoFalha
	reqFalha.TentativasFalha = 1
	reqFalha.DataUltimaTentativa = &falhaAntiga
	mock.ExpectQuery("FROM trabalho_geracao").
		WillReturnRows(trabalhosRows(reqFalha))
	expectEtapaRequisitoSucesso(mock)

	if err := agente.processarCiclo(context.Background()); err != nil {
		t.Fatalf("ciclo 1 falhou: %v", err)
	}
	// Gatilho de falha APENAS enquanto o ciclo 2 roda (setup intercalado:
	// senão o nil do ciclo 3 já estaria valendo).
	gen.err = errors.New("ollama indisponível")
	if err := agente.processarCiclo(context.Background()); err != nil {
		t.Fatalf("ciclo 2 falhou: %v", err)
	}
	gen.err = nil
	if err := agente.processarCiclo(context.Background()); err != nil {
		t.Fatalf("ciclo 3 falhou: %v", err)
	}
	if gen.goalsCalls() != 1 {
		t.Errorf("metas não podem ser regeradas na retentativa de requisitos, obteve %d chamadas",
			gen.goalsCalls())
	}
	if gen.reqsCalls() != 2 {
		t.Errorf("esperava 2 tentativas de requisitos (falha + retry), obteve %d", gen.reqsCalls())
	}
}

// ---------------------------------------------------------------------------
// T032 — cancelamento do contexto do agente (FR-009)
// ---------------------------------------------------------------------------

func TestAgente_ContextoCancelado_NaoIniciaProcessamento(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator(reqsJSON, nil)
	gen.goalsResponse = metasJSON
	svc := NewKPIService(db, gen)
	agente := NovoKPIAgent(svc)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // shutdown já ocorrido

	// Apenas a varredura roda; nenhum claim, chamada ou transação.
	mock.ExpectQuery("FROM trabalho_geracao").
		WillReturnRows(trabalhosRows(trabalhoMetaPendente()))

	if err := agente.processarCiclo(ctx); err != nil {
		t.Fatalf("ciclo cancelado não deveria falhar: %v", err)
	}
	if gen.goalsCalls() != 0 || gen.reqsCalls() != 0 {
		t.Errorf("gerador não deveria ser chamado com contexto cancelado: metas=%d requisitos=%d",
			gen.goalsCalls(), gen.reqsCalls())
	}
}

func TestAgente_Run_RetornaAoCancelar(t *testing.T) {
	db, mock := newMockDB(t)
	// Retomada (FR-011): EM_PROCESSAMENTO → PENDENTE antes do 1º ciclo.
	mock.ExpectExec(`UPDATE trabalho_geracao SET status = \? WHERE status = \?`).
		WithArgs(models.TrabalhoPendente, models.TrabalhoEmProcessamento).
		WillReturnResult(sqlmock.NewResult(0, 0))
	// Ciclo inicial (retomada FR-011) roda com a varredura vazia.
	mock.ExpectQuery("FROM trabalho_geracao").WillReturnRows(trabalhosRows())
	svc := NewKPIService(db, newFakeGenerator("", errors.New("n/a")))
	agente := NovoKPIAgent(svc)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		agente.Run(ctx)
		close(done)
	}()

	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run não retornou após o cancelamento do contexto")
	}
}

// ---------------------------------------------------------------------------
// T033 — cancelamento aborta a geração em voo e libera o claim (FR-009)
// ---------------------------------------------------------------------------

func TestAgente_CancelamentoAbortaGeracaoEmVoo(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newBlockingFakeGenerator()
	svc := NewKPIService(db, gen)
	agente := NovoKPIAgent(svc)

	mock.ExpectQuery("FROM trabalho_geracao").
		WillReturnRows(trabalhosRows(trabalhoMetaPendente()))
	mock.ExpectQuery("k.id, k.indicador_id, k.nome").
		WillReturnRows(kpiWithIndicadorRows())
	// A etapa inicia (EM_PROCESSAMENTO + Gerando Metas) antes da chamada
	// em voo; o cancelamento NÃO emite falha/CONCLUIDO (FR-009).
	expectIniciarEtapa(mock, 1, 10, models.StatusGerandoMetas)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- agente.processarCiclo(ctx) }()

	// Geração em andamento (fake bloqueante) e então cancelamento.
	gen.waitCalled(t)
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("ciclo cancelado não deveria falhar: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancelamento não abortou a geração em voo (hang)")
	}

	// Claim liberado em todas as saídas (FR-017).
	if !TryClaim(10) {
		t.Error("claim deveria estar liberado após o cancelamento")
	} else {
		Release(10)
	}
}
