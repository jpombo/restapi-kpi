package service

import (
	"log"

	"kpi-requirement-generator/models"
)

// chaveMeta é a identidade lógica de uma meta dentro do KPI: apenas
// `periodo_referencia` (FR-006/FR-007; research R5). `periodo_referencia`
// nulo entra na identidade como vazio (a aplicação filtra o que o índice
// único do MySQL não colide: research R6).
type chaveMeta struct {
	periodo string
}

// DedupMetas mescla as metas novas às existentes preservando a identidade
// lógica (periodo_referencia) dentro do KPI — regra principal de
// anti-duplicidade (FR-007). Com reset=false o chamador passa os existentes:
// eles são preservados na ordem e apenas as novas distintas são agregadas
// (data-model §5.5). Regra pura, sem I/O; registra em PT-BR o total de
// novas descartadas como duplicatas (existentes repetidos legados são
// silenciosamente consolidados na primeira ocorrência).
func DedupMetas(existentes, novas []models.Meta) []models.Meta {
	indice := make(map[chaveMeta]bool, len(existentes)+len(novas))
	mescladas := make([]models.Meta, 0, len(existentes)+len(novas))
	descartadas := 0

	for _, m := range existentes {
		chave := chaveMeta{}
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
		chave := chaveMeta{}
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

// DedupTarefas filtra as tarefas NOVAS contra as já persistidas do KPI e
// contra si mesmas — identidade lógica = `descricao` dentro do KPI
// (FR-008; research R2; data-model §5.5). Devolve apenas as novas que
// passam no filtro, na ordem de chegada; primeira ocorrência vence na
// própria resposta. Regra pura, sem I/O — as existentes são a base de
// comparação (SELECT do chamador), não o resultado. Camada 1 do dedup em
// duas camadas: a chave única `uq_tarefa_kpi_descricao` é a garantia final
// (camada 2, no insert). Registra em PT-BR o total de descartadas.
func DedupTarefas(existentes, novas []models.Tarefa) []models.Tarefa {
	indice := make(map[string]bool, len(existentes)+len(novas))
	filtradas := make([]models.Tarefa, 0, len(novas))
	descartadas := 0

	for _, t := range existentes {
		indice[t.Descricao] = true
	}

	for _, t := range novas {
		if indice[t.Descricao] {
			descartadas++
			continue
		}
		indice[t.Descricao] = true
		filtradas = append(filtradas, t)
	}

	if descartadas > 0 {
		log.Printf("DedupTarefas: %d tarefa(s) descartada(s) como duplicata", descartadas)
	}
	return filtradas
}
