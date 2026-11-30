package service

import (
	"testing"
	"time"

	"kpi-requirement-generator/models"
)

func TestCooldown_RegrasPuras(t *testing.T) {
	casos := []struct {
		nome       string
		tentativas uint
		esperado   time.Duration
	}{
		{"0 tentativas usa janela de 15 min", 0, 15 * time.Minute},
		{"1 tentativa usa janela de 15 min", 1, 15 * time.Minute},
		{"5 tentativas usa janela de 15 min", 5, 15 * time.Minute},
		{"6 tentativas muda para 24 h", 6, 24 * time.Hour},
		{"7 tentativas mantém 24 h", 7, 24 * time.Hour},
		{"muitas tentativas mantém 24 h", 1000, 24 * time.Hour},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := Cooldown(c.tentativas); got != c.esperado {
				t.Fatalf("Cooldown(%d) = %v, esperado %v", c.tentativas, got, c.esperado)
			}
		})
	}
}

func TestElegivel_StatusCRIADO(t *testing.T) {
	// FR-011: CRIADO sempre elegível (inclusive sem tentativa anterior).
	if !Elegivel("CRIADO", 0, time.Time{}, time.Now()) {
		t.Fatal("CRIADO sem data de tentativa deveria ser elegível")
	}
	if !Elegivel("CRIADO", 7, time.Now(), time.Now()) {
		t.Fatal("CRIADO deveria ser elegível mesmo com tentativas anteriores")
	}
}

func TestElegivel_StatusFALHA_Cooldown(t *testing.T) {
	ult := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)

	// Estados falhos por etapa (T004): Falha Metas e Falha Requisitos.
	for _, status := range []string{models.StatusFalhaMetas, models.StatusFalhaRequisitos} {
		// Até 5 tentativas: 15 min (FR-006).
		if Elegivel(status, 3, ult, ult.Add(14*time.Minute+59*time.Second)) {
			t.Fatalf("%s (3 tentativas) antes de 15 min não deveria ser elegível", status)
		}
		if !Elegivel(status, 3, ult, ult.Add(15*time.Minute)) {
			t.Fatalf("%s (3 tentativas) exatos 15 min deveria ser elegível", status)
		}

		// A partir da 6ª: 1 vez ao dia (FR-006).
		if Elegivel(status, 6, ult, ult.Add(15*time.Minute)) {
			t.Fatalf("%s (6 tentativas) após 15 min não deveria ser elegível", status)
		}
		if Elegivel(status, 6, ult, ult.Add(23*time.Hour+59*time.Minute)) {
			t.Fatalf("%s (6 tentativas) antes de 24 h não deveria ser elegível", status)
		}
		if !Elegivel(status, 6, ult, ult.Add(24*time.Hour)) {
			t.Fatalf("%s (6 tentativas) exatos 24 h deveria ser elegível", status)
		}

		// Defesa: falha sem data registrada é elegível (janela sempre vencida).
		if !Elegivel(status, 2, time.Time{}, time.Now()) {
			t.Fatalf("%s sem data de última tentativa deveria ser elegível", status)
		}
	}
}

func TestElegivel_StatusPROCESSADO(t *testing.T) {
	// Varredor do agente nunca regenera PROCESSADO (data-model §2).
	if Elegivel("PROCESSADO", 0, time.Time{}, time.Now()) {
		t.Fatal("PROCESSADO nunca deveria ser elegível para o agente")
	}
	if Elegivel("PROCESSADO", 9, time.Now().Add(-48*time.Hour), time.Now()) {
		t.Fatal("PROCESSADO antigo não deveria ser elegível para o agente")
	}
}

func TestElegivel_StatusDesconhecido(t *testing.T) {
	if Elegivel("", 0, time.Time{}, time.Now()) {
		t.Fatal("status vazio não deveria ser elegível")
	}
	if Elegivel("QUALQUER", 1, time.Time{}, time.Now()) {
		t.Fatal("status desconhecido não deveria ser elegível")
	}
}

// --- T006: regras puras de elegibilidade da fila trabalho_geracao ---

func TestElegivelTrabalho_PendenteSempreElegivel(t *testing.T) {
	agora := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)

	// META PENDENTE: sempre elegível, mesmo sem tentativa anterior.
	meta := &models.TrabalhoGeracao{Tipo: models.TrabalhoTipoMeta, Status: models.TrabalhoPendente}
	if !ElegivelTrabalho(meta, agora, nil) {
		t.Fatal("trabalho META PENDENTE deveria ser sempre elegível")
	}

	// REQUISITO PENDENTE com META do mesmo KPI já concluída: elegível.
	req := &models.TrabalhoGeracao{KPIID: 7, Tipo: models.TrabalhoTipoRequisito, Status: models.TrabalhoPendente}
	metasConcluidas := []*models.TrabalhoGeracao{
		{KPIID: 7, Tipo: models.TrabalhoTipoMeta, Status: models.TrabalhoConcluido},
	}
	if !ElegivelTrabalho(req, agora, metasConcluidas) {
		t.Fatal("trabalho REQUISITO PENDENTE com META concluída deveria ser elegível")
	}
}

func TestElegivelTrabalho_FalhaRespeitaCooldown(t *testing.T) {
	ult := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	agora := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)

	novoFalha := func(tentativas uint, data *time.Time) *models.TrabalhoGeracao {
		return &models.TrabalhoGeracao{
			Tipo:                models.TrabalhoTipoMeta,
			Status:              models.TrabalhoFalha,
			TentativasFalha:     tentativas,
			DataUltimaTentativa: data,
		}
	}

	// Até 5 tentativas: janela de 15 min (reuso da política de Cooldown).
	if ElegivelTrabalho(novoFalha(3, &ult), ult.Add(14*time.Minute+59*time.Second), nil) {
		t.Fatal("META FALHA (3 tentativas) antes de 15 min não deveria ser elegível")
	}
	if !ElegivelTrabalho(novoFalha(3, &ult), ult.Add(15*time.Minute), nil) {
		t.Fatal("META FALHA (3 tentativas) exatos 15 min deveria ser elegível")
	}

	// A partir da 6ª tentativa: janela de 24 h.
	if ElegivelTrabalho(novoFalha(6, &ult), ult.Add(15*time.Minute), nil) {
		t.Fatal("META FALHA (6 tentativas) após 15 min não deveria ser elegível")
	}
	if ElegivelTrabalho(novoFalha(6, &ult), ult.Add(23*time.Hour+59*time.Minute), nil) {
		t.Fatal("META FALHA (6 tentativas) antes de 24 h não deveria ser elegível")
	}
	if !ElegivelTrabalho(novoFalha(6, &ult), ult.Add(24*time.Hour), nil) {
		t.Fatal("META FALHA (6 tentativas) exatos 24 h deveria ser elegível")
	}

	// Defesa: falha sem data registrada é elegível (janela sempre vencida).
	if !ElegivelTrabalho(novoFalha(2, nil), agora, nil) {
		t.Fatal("META FALHA sem data de última tentativa deveria ser elegível")
	}
}

func TestElegivelTrabalho_EmProcessamentoEConcluidoNaoElegiveis(t *testing.T) {
	agora := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)

	for _, status := range []string{models.TrabalhoEmProcessamento, models.TrabalhoConcluido} {
		w := &models.TrabalhoGeracao{Tipo: models.TrabalhoTipoMeta, Status: status}
		if ElegivelTrabalho(w, agora, nil) {
			t.Fatalf("trabalho em status %q não deveria ser elegível", status)
		}
	}
}

func TestElegivelTrabalho_RequisitoBloqueadoPorMetaAberta(t *testing.T) {
	agora := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)

	novoRequisito := func(kpiID uint) *models.TrabalhoGeracao {
		return &models.TrabalhoGeracao{KPIID: kpiID, Tipo: models.TrabalhoTipoRequisito, Status: models.TrabalhoPendente}
	}

	// Enquanto existir META do mesmo KPI em aberto (PENDENTE/EM_PROCESSAMENTO/FALHA),
	// o REQUISITO não é elegível — sequência metas→requisitos (FR-009/FR-017).
	for _, statusMeta := range []string{models.TrabalhoPendente, models.TrabalhoEmProcessamento, models.TrabalhoFalha} {
		metas := []*models.TrabalhoGeracao{
			{KPIID: 7, Tipo: models.TrabalhoTipoMeta, Status: statusMeta},
		}
		if ElegivelTrabalho(novoRequisito(7), agora, metas) {
			t.Fatalf("REQUISITO do KPI 7 não deveria ser elegível com META em %q", statusMeta)
		}
	}

	// META em FALHA com cooldown já vencido ainda bloqueia o REQUISITO:
	// a etapa de metas não foi concluída, então a de requisitos não pode rodar.
	metaFalhaVencida := &models.TrabalhoGeracao{
		KPIID:               7,
		Tipo:                models.TrabalhoTipoMeta,
		Status:              models.TrabalhoFalha,
		TentativasFalha:     1,
		DataUltimaTentativa: ptrTime(agora.Add(-48 * time.Hour)),
	}
	if ElegivelTrabalho(novoRequisito(7), agora, []*models.TrabalhoGeracao{metaFalhaVencida}) {
		t.Fatal("REQUISITO não deveria ser elegível com META em FALHA (cooldown vencido)")
	}

	// META do mesmo KPI concluída: REQUISITO liberado.
	metasOk := []*models.TrabalhoGeracao{
		{KPIID: 7, Tipo: models.TrabalhoTipoMeta, Status: models.TrabalhoConcluido},
	}
	if !ElegivelTrabalho(novoRequisito(7), agora, metasOk) {
		t.Fatal("REQUISITO deveria ser elegível com META do mesmo KPI concluída")
	}

	// META de OUTRO KPI em aberto não bloqueia este REQUISITO.
	outraMeta := []*models.TrabalhoGeracao{
		{KPIID: 99, Tipo: models.TrabalhoTipoMeta, Status: models.TrabalhoPendente},
	}
	if !ElegivelTrabalho(novoRequisito(7), agora, outraMeta) {
		t.Fatal("META de outro KPI não deveria bloquear o REQUISITO do KPI 7")
	}

	// A própria META segue avaliada apenas pelo cooldown — a sequência não se aplica a ela.
	metaAbertaAlheia := &models.TrabalhoGeracao{
		KPIID:  7,
		Tipo:   models.TrabalhoTipoMeta,
		Status: models.TrabalhoPendente,
	}
	if !ElegivelTrabalho(metaAbertaAlheia, agora, []*models.TrabalhoGeracao{metaAbertaAlheia}) {
		t.Fatal("META PENDENTE deveria permanecer elegível independentemente da sequência")
	}
}

func ptrTime(t time.Time) *time.Time {
	return &t
}

// ---------------------------------------------------------------------------
// T015 — US1: elegibilidade da etapa TAREFA (FR-004; research R4) —
// bloqueio APENAS com META aberto do mesmo KPI; REQUISITO aberto não bloqueia
// ---------------------------------------------------------------------------

func TestElegivelTrabalho_Tarefa_BloqueadaApenasPorMetaAberta(t *testing.T) {
	agora := time.Now()
	tarefa := &models.TrabalhoGeracao{
		ID: 9, KPIID: 10, Tipo: models.TrabalhoTipoTarefa,
		Status: models.TrabalhoPendente,
	}
	metaAberta := &models.TrabalhoGeracao{
		ID: 1, KPIID: 10, Tipo: models.TrabalhoTipoMeta,
		Status: models.TrabalhoPendente,
	}
	metaConcluida := &models.TrabalhoGeracao{
		ID: 1, KPIID: 10, Tipo: models.TrabalhoTipoMeta,
		Status: models.TrabalhoConcluido,
	}
	requisitoAberto := &models.TrabalhoGeracao{
		ID: 2, KPIID: 10, Tipo: models.TrabalhoTipoRequisito,
		Status: models.TrabalhoPendente,
	}
	metaOutroKPI := &models.TrabalhoGeracao{
		ID: 3, KPIID: 99, Tipo: models.TrabalhoTipoMeta,
		Status: models.TrabalhoPendente,
	}

	casos := []struct {
		nome  string
		metas []*models.TrabalhoGeracao
		livre bool
	}{
		{"sem META no sweep → elegível", nil, true},
		{"META aberta do mesmo KPI → aguarda na fila", []*models.TrabalhoGeracao{metaAberta}, false},
		{"META concluída não bloqueia", []*models.TrabalhoGeracao{metaConcluida}, true},
		{"REQUISITO aberto NÃO bloqueia (FR-004)", []*models.TrabalhoGeracao{requisitoAberto}, true},
		{"META de outro KPI não bloqueia", []*models.TrabalhoGeracao{metaOutroKPI}, true},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := ElegivelTrabalho(tarefa, agora, c.metas); got != c.livre {
				t.Errorf("ElegivelTrabalho(TAREFA, %v) = %v, esperado %v", c.metas, got, c.livre)
			}
		})
	}
}

func TestElegivelTrabalho_Tarefa_FalhaRespeitaCooldown(t *testing.T) {
	ultima := time.Now().Add(-10 * time.Minute)
	falha := &models.TrabalhoGeracao{
		ID: 9, KPIID: 10, Tipo: models.TrabalhoTipoTarefa,
		Status: models.TrabalhoFalha, TentativasFalha: 1,
		DataUltimaTentativa: &ultima,
	}

	if ElegivelTrabalho(falha, ultima.Add(14*time.Minute), nil) {
		t.Error("TAREFA em FALHA dentro do cooldown de 15 min não pode ser elegível")
	}
	if !ElegivelTrabalho(falha, ultima.Add(15*time.Minute), nil) {
		t.Error("TAREFA em FALHA com cooldown vencido deveria ser elegível")
	}
}
