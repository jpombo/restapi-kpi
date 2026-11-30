package service

import (
	"log"

	"kpi-requirement-generator/models"
)

// chaveMeta é a identidade lógica de uma meta dentro do KPI: mesmo
// (ano, periodo_referencia) — FR-021, data-model §5.5. `periodo_referencia`
// nulo entra na identidade como vazio (a aplicação filtra o que o índice
// único do MySQL não colide: research R6).
type chaveMeta struct {
	ano     uint
	periodo string
}

// DedupMetas mescla as metas novas às existentes preservando a identidade
// lógica (ano, periodo_referencia) dentro do KPI — regra principal de
// anti-duplicidade (FR-021). Com reset=false o chamador passa os existentes:
// eles são preservados na ordem e apenas as novas distintas são agregadas
// (data-model §5.5). Regra pura, sem I/O; registra em PT-BR o total de
// novas descartadas como duplicatas (existentes repetidos legados são
// silenciosamente consolidados na primeira ocorrência).
func DedupMetas(existentes, novas []models.Meta) []models.Meta {
	indice := make(map[chaveMeta]bool, len(existentes)+len(novas))
	mescladas := make([]models.Meta, 0, len(existentes)+len(novas))
	descartadas := 0

	for _, m := range existentes {
		chave := chaveMeta{ano: m.Ano}
		if m.PeriodoReferencia != nil {
			chave.periodo = *m.PeriodoReferencia
		}
		if indice[chave] {
			continue
		}
		indice[chave] = true
		mescladas = append(mescladas, m)
	}

	for _, m := range novas {
		chave := chaveMeta{ano: m.Ano}
		if m.PeriodoReferencia != nil {
			chave.periodo = *m.PeriodoReferencia
		}
		if indice[chave] {
			descartadas++
			continue
		}
		indice[chave] = true
		mescladas = append(mescladas, m)
	}

	if descartadas > 0 {
		log.Printf("DedupMetas: %d meta(s) descartada(s) como duplicata", descartadas)
	}
	return mescladas
}

// DedupRequisitos mescla os requisitos novos aos existentes preservando a
// identidade lógica (codigo) dentro do KPI — FR-021, data-model §5.5. Mesmo
// contrato de merge de DedupMetas (reset=false) e log PT-BR do total
// descartado. Regra pura, sem I/O.
func DedupRequisitos(existentes, novas []models.RequisitoKPI) []models.RequisitoKPI {
	indice := make(map[string]bool, len(existentes)+len(novas))
	mesclados := make([]models.RequisitoKPI, 0, len(existentes)+len(novas))
	descartados := 0

	for _, r := range existentes {
		if indice[r.Codigo] {
			continue
		}
		indice[r.Codigo] = true
		mesclados = append(mesclados, r)
	}

	for _, r := range novas {
		if indice[r.Codigo] {
			descartados++
			continue
		}
		indice[r.Codigo] = true
		mesclados = append(mesclados, r)
	}

	if descartados > 0 {
		log.Printf("DedupRequisitos: %d requisito(s) descartado(s) como duplicata", descartados)
	}
	return mesclados
}
