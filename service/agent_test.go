package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"kpi-requirement-generator/models"
)

// ---------------------------------------------------------------------------
// Helpers de teste do agente
// ---------------------------------------------------------------------------

// pendentesRows monta o resultset de ListarPendentesParaProcessamento.
func pendentesRows(kpis ...models.KPI) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{
		"id", "indicador_id", "nome", "descricao", "tipo_meta", "periodicidade",
		"formula_calculo", "unidade_medida_kpi", "ativo", "data_criacao",
		"status", "tentativas_falha", "ultimo_erro", "data_ultima_tentativa",
	})
	for _, k := range kpis {
		rows = rows.AddRow(k.ID, k.IndicadorID, k.Nome, k.Descricao, k.TipoMeta,
			k.Periodicidade, k.FormulaCalculo, k.UnidadeMedidaKPI, k.Ativo,
			k.DataCriacao, k.Status, k.TentativasFalha, k.UltimoErro,
			k.DataUltimaTentativa)
	}
	return rows
}

// kpiIndicadorRowsStatus monta o resultset de GetKPIWithIndicador com o
// status de processamento desejado.
func kpiIndicadorRowsStatus(kpiID uint, status string, tentativas uint,
	ultimoErro *string, dataUltima *time.Time) *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "indicador_id", "nome", "descricao", "tipo_meta", "periodicidade",
		"formula_calculo", "unidade_medida_kpi", "ativo", "data_criacao",
		"status", "tentativas_falha", "ultimo_erro", "data_ultima_tentativa",
		"i_id", "i_nome", "i_descricao", "i_unidade",
	}).AddRow(kpiID, 1, "KPI Teste", nil, "MAIOR", "MENSAL", nil, nil, true,
		time.Now(), status, tentativas, ultimoErro, dataUltima,
		1, "Indicador X", nil, nil)
}

// expectTransicaoSucesso enfileira as expectativas de sucesso do ciclo:
// Begin → DELETE → INSERTs (via callback) → UPDATE PROCESSADO → Commit.
func expectTransicaoSucesso(mock sqlmock.Sqlmock) {
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM requisito_kpi WHERE kpi_id = \\?").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO requisito_kpi").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery("SELECT id FROM categoria_nao_funcional").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
	mock.ExpectExec("INSERT INTO requisito_kpi").
		WillReturnResult(sqlmock.NewResult(2, 1))
	mock.ExpectExec(`UPDATE kpi SET status = \?, tentativas_falha = 0, ultimo_erro = NULL, data_ultima_tentativa = NOW\(\) WHERE id = \?`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
}

// expectTransicaoFalha enfileira as expectativas de falha do ciclo.
func expectTransicaoFalha(mock sqlmock.Sqlmock) {
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE kpi SET status = \?, tentativas_falha = tentativas_falha \+ 1, ultimo_erro = \?, data_ultima_tentativa = NOW\(\) WHERE id = \?`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
}

func crioKPIPendente() models.KPI {
	return models.KPI{
		ID: 10, IndicadorID: 1, Nome: "KPI Teste", TipoMeta: "MAIOR",
		Periodicidade: "MENSAL", Ativo: true, DataCriacao: time.Now(),
		Status: models.StatusCriado,
	}
}

// ---------------------------------------------------------------------------
// T018 — ciclo do agente: CRIADO → PROCESSADO com claim (SC-003)
// ---------------------------------------------------------------------------

func TestAgente_CicloProcessaCriadoParaProcessado(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newBlockingFakeGenerator()
	gen.response = reqsJSON // resposta válida liberada após waitCalled
	svc := NewKPIService(db, gen)
	agente := NovoKPIAgent(svc)

	mock.ExpectQuery("FROM kpi").WillReturnRows(pendentesRows(crioKPIPendente()))
	mock.ExpectQuery("k.id, k.indicador_id, k.nome").
		WillReturnRows(kpiIndicadorRowsStatus(10, models.StatusCriado, 0, nil, nil))
	expectTransicaoSucesso(mock)

	done := make(chan error, 1)
	go func() { done <- agente.processarCiclo(context.Background()) }()

	// Espera o gerador ser invocado (claim adquirido antes da chamada).
	gen.waitCalled(t)
	gen.releaseGenerator()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("ciclo do agente falhou: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ciclo do agente não concluiu dentro do tempo esperado")
	}
	// ExpectationsWereMet (cleanup) valida a transição PROCESSADO.
}

// ---------------------------------------------------------------------------
// T019/T026 — geração com falha grava FALHA + contador + erro PT-BR
// ---------------------------------------------------------------------------

func TestGeracaoComFalha_TransicionaParaFALHA(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator("", errors.New("ollama fora do ar"))
	svc := NewKPIService(db, gen)

	dataAntiga := time.Now().Add(-2 * time.Hour)
	erroAntigo := "Falha anterior"
	mock.ExpectQuery("k.id, k.indicador_id, k.nome").
		WillReturnRows(kpiIndicadorRowsStatus(10, models.StatusFalha, 1, &erroAntigo, &dataAntiga))
	expectTransicaoFalha(mock)

	_, err := svc.GenerateRequirementsForExistingKPI(10)
	if err == nil {
		t.Fatal("esperava erro propagado da geração")
	}
	// ExpectationsWereMet (cleanup) valida UPDATE de FALHA na transação.
}

// ---------------------------------------------------------------------------
// T020 — FR-016: regeneração substitui o conjunto (DELETE + INSERT, mesmo tx)
// ---------------------------------------------------------------------------

func TestRegeneracao_SubstituiRequisitosNaMesmaTransacao(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator(reqsJSON, nil)
	svc := NewKPIService(db, gen)

	// KPI já PROCESSADO: regeneração manual permitida (FR-016).
	mock.ExpectQuery("k.id, k.indicador_id, k.nome").
		WillReturnRows(kpiIndicadorRowsStatus(10, models.StatusProcessado, 0, nil, nil))
	expectTransicaoSucesso(mock)

	reqs, err := svc.GenerateRequirementsForExistingKPI(10)
	if err != nil {
		t.Fatalf("esperava sucesso na regeneração, obteve: %v", err)
	}
	if reqs == nil || len(reqs.RequisitosTecnicos) != 1 {
		t.Errorf("requisitos divergentes: %+v", reqs)
	}
	// Ordem Begin → DELETE → INSERTs → UPDATE → Commit é imposta pelo sqlmock.
}

// ---------------------------------------------------------------------------
// T022 — barreira de elegibilidade/cooldown com injeção de now (FR-006)
// ---------------------------------------------------------------------------

func TestAgente_IgnoraFALHAForaDaJanelaDeCooldown(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator("", errors.New("não deveria ser chamado"))
	svc := NewKPIService(db, gen)

	fixo := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	agente := NovoKPIAgent(svc)
	agente.now = func() time.Time { return fixo }

	// Última tentativa há 10 min com 1 falha: cooldown de 15 min ainda vale.
	ult := fixo.Add(-10 * time.Minute)
	mock.ExpectQuery("FROM kpi").WillReturnRows(pendentesRows(models.KPI{
		ID: 10, IndicadorID: 1, Nome: "KPI Teste", TipoMeta: "MAIOR",
		Periodicidade: "MENSAL", Ativo: true, DataCriacao: fixo,
		Status: models.StatusFalha, TentativasFalha: 1,
		DataUltimaTentativa: &ult,
	}))

	if err := agente.processarCiclo(context.Background()); err != nil {
		t.Fatalf("ciclo falhou: %v", err)
	}
	select {
	case <-gen.called:
		t.Error("gerador não deveria ser chamado dentro do cooldown (FR-006)")
	default:
	}
	// Apenas a varredura foi executada (nenhuma transação esperada).
}

func TestAgente_ProcessaFALHAAposCooldown(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator("", errors.New("ollama fora do ar"))
	svc := NewKPIService(db, gen)

	fixo := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	agente := NovoKPIAgent(svc)
	agente.now = func() time.Time { return fixo }

	// Última tentativa há 20 min com 1 falha: cooldown de 15 min vencido.
	ult := fixo.Add(-20 * time.Minute)
	mock.ExpectQuery("FROM kpi").WillReturnRows(pendentesRows(models.KPI{
		ID: 10, IndicadorID: 1, Nome: "KPI Teste", TipoMeta: "MAIOR",
		Periodicidade: "MENSAL", Ativo: true, DataCriacao: fixo,
		Status: models.StatusFalha, TentativasFalha: 1,
		DataUltimaTentativa: &ult,
	}))
	mock.ExpectQuery("k.id, k.indicador_id, k.nome").
		WillReturnRows(kpiIndicadorRowsStatus(10, models.StatusFalha, 1, nil, &ult))
	expectTransicaoFalha(mock)

	if err := agente.processarCiclo(context.Background()); err != nil {
		t.Fatalf("ciclo falhou: %v", err)
	}
	gen.waitCalled(t)
	// ExpectationsWereMet valida a transição de falha após o cooldown.
}

func TestAgente_NuncaRegeneraPROCESSADO(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator("", errors.New("não deveria ser chamado"))
	svc := NewKPIService(db, gen)

	agente := NovoKPIAgent(svc)
	agente.now = func() time.Time { return time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC) }

	// Defesa em profundidade: mesmo que a varredura devolva PROCESSADO,
	// a regra pura Elegivel o rejeita (data-model §2).
	mock.ExpectQuery("FROM kpi").WillReturnRows(pendentesRows(models.KPI{
		ID: 10, IndicadorID: 1, Nome: "KPI Teste", TipoMeta: "MAIOR",
		Periodicidade: "MENSAL", Ativo: true,
		Status: models.StatusProcessado,
	}))

	if err := agente.processarCiclo(context.Background()); err != nil {
		t.Fatalf("ciclo falhou: %v", err)
	}
	select {
	case <-gen.called:
		t.Error("agente não deveria regenerar KPI PROCESSADO")
	default:
	}
}

// ---------------------------------------------------------------------------
// T032 — cancelamento do contexto do agente (FR-009)
// ---------------------------------------------------------------------------

func TestAgente_ContextoCancelado_NaoIniciaProcessamento(t *testing.T) {
	db, mock := newMockDB(t)
	gen := newFakeGenerator("", errors.New("não deveria ser chamado"))
	svc := NewKPIService(db, gen)
	agente := NovoKPIAgent(svc)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // shutdown já ocorrido

	// Apenas a varredura roda; nenhum claim, chamada ou transação.
	mock.ExpectQuery("FROM kpi").WillReturnRows(pendentesRows(crioKPIPendente()))

	if err := agente.processarCiclo(ctx); err != nil {
		t.Fatalf("ciclo cancelado não deveria falhar: %v", err)
	}
	select {
	case <-gen.called:
		t.Error("gerador não deveria ser chamado com contexto cancelado")
	default:
	}
}

func TestAgente_Run_RetornaAoCancelar(t *testing.T) {
	db, mock := newMockDB(t)
	// Ciclo inicial (retomada FR-011) roda com a varredura vazia.
	mock.ExpectQuery("FROM kpi").WillReturnRows(pendentesRows())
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

	mock.ExpectQuery("FROM kpi").WillReturnRows(pendentesRows(crioKPIPendente()))
	mock.ExpectQuery("k.id, k.indicador_id, k.nome").
		WillReturnRows(kpiIndicadorRowsStatus(10, models.StatusCriado, 0, nil, nil))
	// SEM transição de status: cancelamento de shutdown não é falha (FR-009).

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
