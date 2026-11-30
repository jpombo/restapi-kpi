package service

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"kpi-requirement-generator/database"
)

// fakeGenerator implementa RequirementGenerator com resposta/erro
// roteirizáveis e gatilho de bloqueio para cenários assíncronos (research D6).
// Metas e requisitos têm gatilhos INDEPENDENTES (goalsResponse/goalsErr vs
// response/err) — FR-006/FR-014, SC-003.
type fakeGenerator struct {
	response string
	err      error
	release  chan struct{} // se non-nil, bloqueia até ser fechado
	called   chan struct{} // sinaliza a primeira chamada
	once     sync.Once
	relOnce  sync.Once

	goalsResponse string
	goalsErr      error
	goalsN        atomic.Int32
	reqsN         atomic.Int32

	// Gatilho independente da etapa TAREFA (feature 006; FR-005) —
	// lastTasksPrompt captura o prompt para asserções de formato.
	tasksResponse   string
	tasksErr        error
	tasksN          atomic.Int32
	lastTasksPrompt string

	// lastReqPrompt captura o prompt da última chamada de requisitos
	// (asserções de conteúdo do prompt — RN-24).
	lastReqPrompt string
}

func newFakeGenerator(response string, err error) *fakeGenerator {
	return &fakeGenerator{
		response: response,
		err:      err,
		called:   make(chan struct{}),
	}
}

func newBlockingFakeGenerator() *fakeGenerator {
	f := newFakeGenerator("", nil)
	f.release = make(chan struct{})
	return f
}

func (f *fakeGenerator) GenerateRequirements(ctx context.Context, kpiJSON string) (string, error) {
	f.reqsN.Add(1)
	f.lastReqPrompt = kpiJSON
	f.once.Do(func() { close(f.called) })
	if f.release != nil {
		select {
		case <-f.release:
		case <-ctx.Done():
			// Cancelamento (shutdown) aborta a geração em voo (FR-009).
			return "", ctx.Err()
		}
	}
	return f.response, f.err
}

// GenerateGoals é o gatilho independente da etapa de metas (FR-006).
func (f *fakeGenerator) GenerateGoals(ctx context.Context, prompt string) (string, error) {
	f.goalsN.Add(1)
	f.once.Do(func() { close(f.called) })
	if f.release != nil {
		select {
		case <-f.release:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	return f.goalsResponse, f.goalsErr
}

// GenerateTasks é o gatilho da etapa TAREFA (FR-004/FR-005): o endpoint
// só enfileira — a chamada acontece exclusivamente no agente.
func (f *fakeGenerator) GenerateTasks(ctx context.Context, prompt string) (string, error) {
	f.tasksN.Add(1)
	f.lastTasksPrompt = prompt
	f.once.Do(func() { close(f.called) })
	if f.release != nil {
		select {
		case <-f.release:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	return f.tasksResponse, f.tasksErr
}

// goalsCalls/reqsCalls/tasksCalls expõem o número de invocações por etapa
// (SC-003).
func (f *fakeGenerator) goalsCalls() int { return int(f.goalsN.Load()) }

func (f *fakeGenerator) tasksCalls() int { return int(f.tasksN.Load()) }

func (f *fakeGenerator) reqsCalls() int { return int(f.reqsN.Load()) }

// releaseGenerator abre o gatilho de bloqueio de forma idempotente.
func (f *fakeGenerator) releaseGenerator() {
	if f.release != nil {
		f.relOnce.Do(func() { close(f.release) })
	}
}

// waitCalled aguarda o gerador ser invocado, com timeout de segurança
// para a suíte não pendurar (research D6 — sem sleeps fixos).
func (f *fakeGenerator) waitCalled(t *testing.T) {
	t.Helper()
	select {
	case <-f.called:
	case <-time.After(2 * time.Second):
		t.Fatal("gerador não foi chamado dentro do tempo esperado")
	}
}

// newMockDB cria um banco fakeado no seam database/sql (research D3) e
// garante que as expectativas sejam verificadas ao fim do teste.
func newMockDB(t *testing.T) (*database.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("falha ao criar sqlmock: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("expectativas do sqlmock não atendidas: %v", err)
		}
	})
	return &database.DB{Conn: db}, mock
}
