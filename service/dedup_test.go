package service

import (
	"testing"

	"kpi-requirement-generator/models"
)

// --- T018/US2: identidade de meta APENAS por periodo_referencia (FR-006/
// FR-007; research R5) — sem o campo `ano` na identidade nem nos fixtures ---

func TestDedupMetas_DuplicatasPorPeriodoRemovidas(t *testing.T) {
	novas := []models.Meta{
		{KPIID: 7, PeriodoReferencia: strPtr("M1")},
		{KPIID: 7, PeriodoReferencia: strPtr("M1")}, // duplicata exata
		{KPIID: 7, PeriodoReferencia: strPtr("M2")},
		{KPIID: 7, PeriodoReferencia: strPtr("M1")}, // mesmo período (antes distinto só por ano) → duplicata
	}

	mescladas := DedupMetas(nil, novas)

	if len(mescladas) != 2 {
		t.Fatalf("DedupMetas deveria manter 2 metas distintas por período, obteve %d: %+v", len(mescladas), mescladas)
	}
	if mescladas[0].PeriodoReferencia == nil || *mescladas[0].PeriodoReferencia != "M1" {
		t.Fatalf("primeira meta preservada deveria ser M1, obteve %+v", mescladas[0])
	}
	if mescladas[1].PeriodoReferencia == nil || *mescladas[1].PeriodoReferencia != "M2" {
		t.Fatalf("segunda meta preservada deveria ser M2, obteve %+v", mescladas[1])
	}
}

func TestDedupMetas_PeriodoNuloContaNaIdentidade(t *testing.T) {
	// Pesquisa R5/R6: `periodo_referencia` nulo entra na identidade — duas
	// metas sem período são a mesma meta (o índice único do MySQL não colide
	// NULLs, a aplicação precisa filtrar).
	novas := []models.Meta{
		{KPIID: 7, PeriodoReferencia: nil},
		{KPIID: 7, PeriodoReferencia: nil},
		{KPIID: 7, PeriodoReferencia: strPtr("M1")},
	}

	mescladas := DedupMetas(nil, novas)

	if len(mescladas) != 2 {
		t.Fatalf("deveria restar 2 metas (sem período + M1), obteve %d: %+v", len(mescladas), mescladas)
	}
}

func TestDedupMetas_MergeComExistentesPreservaAntigosEAgregaDistintos(t *testing.T) {
	// reset=false: existentes preservados na ordem; só o distinto é agregado
	// (inclusive quando a nova repete um existente ou repete outra nova).
	existentes := []models.Meta{
		{KPIID: 7, PeriodoReferencia: strPtr("M1")},
	}
	novas := []models.Meta{
		{KPIID: 7, PeriodoReferencia: strPtr("M1")}, // já existe
		{KPIID: 7, PeriodoReferencia: strPtr("M2")}, // distinta
		{KPIID: 7, PeriodoReferencia: strPtr("M2")}, // duplicata entre as novas
	}

	mescladas := DedupMetas(existentes, novas)

	if len(mescladas) != 2 {
		t.Fatalf("merge deveria resultar em 2 metas (M1 antiga + M2 nova), obteve %d: %+v", len(mescladas), mescladas)
	}
	if mescladas[0] != existentes[0] {
		t.Fatalf("meta existente M1 deveria ser preservada intacta na 1ª posição, obteve %+v", mescladas[0])
	}
	if mescladas[1].PeriodoReferencia == nil || *mescladas[1].PeriodoReferencia != "M2" {
		t.Fatalf("apenas a nova distinta M2 deveria ser agregada, obteve %+v", mescladas[1])
	}
}

func TestDedupMetas_SemDuplicatasRetornaTudoIntacto(t *testing.T) {
	existentes := []models.Meta{{KPIID: 7, PeriodoReferencia: strPtr("M1")}}
	novas := []models.Meta{{KPIID: 7, PeriodoReferencia: strPtr("M2")}}

	mescladas := DedupMetas(existentes, novas)

	if len(mescladas) != 2 {
		t.Fatalf("sem duplicatas a lista deveria ter 2 metas, obteve %d", len(mescladas))
	}
}

func TestDedupRequisitos_DuplicatasPorCodigoRemovidas(t *testing.T) {
	novas := []models.RequisitoKPI{
		{KPIID: 7, Codigo: "REQ-001", Titulo: "Um"},
		{KPIID: 7, Codigo: "REQ-001", Titulo: "Um (repetido)"},
		{KPIID: 7, Codigo: "REQ-002", Titulo: "Dois"},
	}

	mesclados := DedupRequisitos(nil, novas)

	if len(mesclados) != 2 {
		t.Fatalf("DedupRequisitos deveria manter 2 códigos distintos, obteve %d: %+v", len(mesclados), mesclados)
	}
	if mesclados[0].Titulo != "Um" {
		t.Fatalf("primeira ocorrência do REQ-001 deveria ser preservada, obteve %+v", mesclados[0])
	}
}

func TestDedupRequisitos_MergeComExistentesPreservaAntigosEAgregaDistintos(t *testing.T) {
	existentes := []models.RequisitoKPI{
		{KPIID: 7, Codigo: "REQ-001", Titulo: "Antigo"},
	}
	novas := []models.RequisitoKPI{
		{KPIID: 7, Codigo: "REQ-001", Titulo: "Gerado de novo"},
		{KPIID: 7, Codigo: "REQ-002", Titulo: "Novo"},
		{KPIID: 7, Codigo: "REQ-002", Titulo: "Novo repetido"},
	}

	mesclados := DedupRequisitos(existentes, novas)

	if len(mesclados) != 2 {
		t.Fatalf("merge deveria resultar em 2 requisitos, obteve %d: %+v", len(mesclados), mesclados)
	}
	if mesclados[0].Titulo != "Antigo" {
		t.Fatalf("requisito existente REQ-001 deveria ser preservado intacto, obteve %+v", mesclados[0])
	}
	if mesclados[1].Codigo != "REQ-002" || mesclados[1].Titulo != "Novo" {
		t.Fatalf("apenas o novo distinto REQ-002 deveria ser agregado, obteve %+v", mesclados[1])
	}
}

func strPtr(s string) *string {
	return &s
}
