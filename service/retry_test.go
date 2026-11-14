package service

import (
	"testing"
	"time"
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

	// Até 5 tentativas: 15 min (FR-006).
	if Elegivel("FALHA", 3, ult, ult.Add(14*time.Minute+59*time.Second)) {
		t.Fatal("FALHA (3 tentativas) antes de 15 min não deveria ser elegível")
	}
	if !Elegivel("FALHA", 3, ult, ult.Add(15*time.Minute)) {
		t.Fatal("FALHA (3 tentativas) exatos 15 min deveria ser elegível")
	}

	// A partir da 6ª: 1 vez ao dia (FR-006).
	if Elegivel("FALHA", 6, ult, ult.Add(15*time.Minute)) {
		t.Fatal("FALHA (6 tentativas) após 15 min não deveria ser elegível")
	}
	if Elegivel("FALHA", 6, ult, ult.Add(23*time.Hour+59*time.Minute)) {
		t.Fatal("FALHA (6 tentativas) antes de 24 h não deveria ser elegível")
	}
	if !Elegivel("FALHA", 6, ult, ult.Add(24*time.Hour)) {
		t.Fatal("FALHA (6 tentativas) exatos 24 h deveria ser elegível")
	}

	// Defesa: FALHA sem data registrada é elegível (janela desde sempre vencida).
	if !Elegivel("FALHA", 2, time.Time{}, time.Now()) {
		t.Fatal("FALHA sem data de última tentativa deveria ser elegível")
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
