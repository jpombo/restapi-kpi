package service

import "testing"

// Testes da Regra de normalização de domínio (spec FR-005/FR-009/FR-013;
// clarificações Q1; research R3/R4) — funções puras em service/normalizacao.go.

func TestNormalizarCategoria_DominioCanonico(t *testing.T) {
	casos := map[string]string{
		"Seguranca":        "Seguranca",
		"SEGURANCA":        "Seguranca",
		"  desempenho  ":   "Desempenho",
		"CONFIABILIDADE":   "Confiabilidade",
		"Usabilidade":      "Usabilidade",
		"PORTABILIDADE":    "Portabilidade",
		"manutenibilidade": "Manutenibilidade",
		"Compatibilidade":  "Compatibilidade",
	}
	for entrada, esperado := range casos {
		if obtido := normalizarCategoria(entrada); obtido != esperado {
			t.Errorf("normalizarCategoria(%q) = %q; esperado %q", entrada, obtido, esperado)
		}
	}
}

func TestNormalizarCategoria_AliasVocabularioIA(t *testing.T) {
	casos := map[string]string{
		"PERFORMANCE":     "Desempenho",
		"DISPONIBILIDADE": "Confiabilidade",
		"ESCALABILIDADE":  "Portabilidade",
		"AUDITABILIDADE":  "Manutenibilidade",
		"INTEGRIDADE":     "Manutenibilidade",
	}
	for entrada, esperado := range casos {
		if obtido := normalizarCategoria(entrada); obtido != esperado {
			t.Errorf("normalizarCategoria(%q) = %q; esperado alias %q", entrada, obtido, esperado)
		}
	}
}

func TestNormalizarCategoria_SemCorrespondenciaUsaDefault(t *testing.T) {
	// Fallback fixo documentado na spec (Regra de normalização de domínio).
	for _, entrada := range []string{"", "   ", "XYZ", "Segurana", "segurança"} {
		if obtido := normalizarCategoria(entrada); obtido != "Confiabilidade" {
			t.Errorf("normalizarCategoria(%q) = %q; esperado default %q", entrada, obtido, "Confiabilidade")
		}
	}
}

func TestNormalizarTipoMeta_DominioCanonico(t *testing.T) {
	casos := map[string]string{
		"META_PERCENTUAL": "META_PERCENTUAL",
		"meta_numerica":   "META_NUMERICA",
		" META_LOGICA ":   "META_LOGICA",
		"META_NUMERICA":   "META_NUMERICA",
	}
	for entrada, esperado := range casos {
		if obtido := normalizarTipoMeta(entrada); obtido != esperado {
			t.Errorf("normalizarTipoMeta(%q) = %q; esperado %q", entrada, obtido, esperado)
		}
	}
}

func TestNormalizarTipoMeta_Alias(t *testing.T) {
	casos := map[string]string{
		"PERCENTUAL": "META_PERCENTUAL",
		"NUMERICA":   "META_NUMERICA",
		"NUMERO":     "META_NUMERICA",
		"LOGICA":     "META_LOGICA",
		"BOOLEANA":   "META_LOGICA",
		"SIM_NAO":    "META_LOGICA",
	}
	for entrada, esperado := range casos {
		if obtido := normalizarTipoMeta(entrada); obtido != esperado {
			t.Errorf("normalizarTipoMeta(%q) = %q; esperado alias %q", entrada, obtido, esperado)
		}
	}
}

func TestNormalizarTipoMeta_SemCorrespondenciaUsaDefault(t *testing.T) {
	// Fallback fixo documentado na spec (Regra de normalização de domínio).
	for _, entrada := range []string{"", "   ", "MAIOR_MELHOR", "META", "INTERVALO"} {
		if obtido := normalizarTipoMeta(entrada); obtido != "META_NUMERICA" {
			t.Errorf("normalizarTipoMeta(%q) = %q; esperado default %q", entrada, obtido, "META_NUMERICA")
		}
	}
}

func TestNormalizarCategoria_Deterministica(t *testing.T) {
	// FR-005: normalização MUST ser determinística e testável sem MySQL/Ollama.
	for i := 0; i < 100; i++ {
		if obtido := normalizarCategoria("PERFORMANCE"); obtido != "Desempenho" {
			t.Fatalf("normalização instável na execução %d: %q", i, obtido)
		}
	}
}
