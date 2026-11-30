package service

import "strings"

// Regra de normalização de domínio da spec (FR-005/FR-013; research R3/R4).
// Funções puras: trim + case-insensitive, tabela de alias versionada no
// código e fallback fixo — determinísticas e testáveis sem MySQL/Ollama
// (Constituição III).

// normalizarCategoria converte entrada livre para o domínio canônico da
// categoria (grafia do catálogo antigo): 7 valores canônicos, alias do
// vocabulário da IA e default `Confiabilidade` sem correspondência.
func normalizarCategoria(entrada string) string {
	normalizada := strings.ToLower(strings.TrimSpace(entrada))

	categorias := []string{
		"Seguranca",
		"Desempenho",
		"Confiabilidade",
		"Usabilidade",
		"Portabilidade",
		"Manutenibilidade",
		"Compatibilidade",
	}
	for _, categoria := range categorias {
		if normalizada == strings.ToLower(categoria) {
			return categoria
		}
	}

	aliasCategoria := map[string]string{
		"performance":     "Desempenho",
		"disponibilidade": "Confiabilidade",
		"escalabilidade":  "Portabilidade",
		"auditabilidade":  "Manutenibilidade",
		"integridade":     "Manutenibilidade",
	}
	if canonica, ok := aliasCategoria[normalizada]; ok {
		return canonica
	}

	return "Confiabilidade"
}

// normalizarTipoMeta converte entrada livre para o domínio de
// meta.tipo_meta_realizado (FR-009): os três valores canônicos, alias
// aceitos e default `META_NUMERICA` sem correspondência.
func normalizarTipoMeta(entrada string) string {
	normalizada := strings.ToLower(strings.TrimSpace(entrada))

	switch normalizada {
	case "meta_percentual", "percentual":
		return "META_PERCENTUAL"
	case "meta_numerica", "numerica", "numero":
		return "META_NUMERICA"
	case "meta_logica", "logica", "booleana", "sim_nao":
		return "META_LOGICA"
	}

	return "META_NUMERICA"
}
