package models

import (
	"encoding/json"
	"testing"
	"time"
)

// spCarrega o fuso exigido pela Constituição VI (garantido em testes pela
// máquina de dev; o runtime tem fallback de offset fixo em FormatDataHoraPTBR).
func spCarrega(t *testing.T) *time.Location {
	t.Helper()
	sp, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatalf("fuso America/Sao_Paulo indisponível: %v", err)
	}
	return sp
}

// T044 — Constituição VI: valores de data/hora apresentados pela API usam
// dd/mm/yyyy HH:mm no fuso America/Sao_Paulo.
func TestFormatDataHoraPTBR_ConverteParaSaoPaulo(t *testing.T) {
	// 13/11/2026 13:00 UTC == 13/11/2026 10:00 em SP (offset -03).
	utc := time.Date(2026, 11, 13, 13, 0, 0, 0, time.UTC)
	if got := FormatDataHoraPTBR(utc); got != "13/11/2026 10:00" {
		t.Errorf("FormatDataHoraPTBR(UTC 13:00) = %q, esperado %q", got, "13/11/2026 10:00")
	}

	// Instante já em SP permanece com o mesmo relógio de parede.
	sp := spCarrega(t)
	local := time.Date(2026, 11, 13, 14, 30, 0, 0, sp)
	if got := FormatDataHoraPTBR(local); got != "13/11/2026 14:30" {
		t.Errorf("FormatDataHoraPTBR(SP 14:30) = %q, esperado %q", got, "13/11/2026 14:30")
	}
}

// T044 — created_at serializado no padrão PT-BR (e não RFC3339), preservando
// os demais campos do DTO (Constituição I — shape definido em models/).
func TestKPIResponse_MarshalJSON_CreatedAtPTBR(t *testing.T) {
	sp := spCarrega(t)
	kpi := KPIResponse{
		ID:            42,
		Nome:          "KPI Teste",
		IndicadorID:   1,
		TipoMeta:      "MAIOR",
		Periodicidade: "MENSAL",
		CreatedAt:     time.Date(2026, 11, 13, 10, 0, 0, 0, sp),
		Status:        StatusCriado,
	}

	b, err := json.Marshal(kpi)
	if err != nil {
		t.Fatalf("marshal falhou: %v", err)
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(b, &payload); err != nil {
		t.Fatalf("unmarshal falhou: %v", err)
	}

	if got := payload["created_at"]; got != "13/11/2026 10:00" {
		t.Errorf("created_at = %v, esperado %q (Constituição VI)", got, "13/11/2026 10:00")
	}
	if payload["status"] != StatusCriado {
		t.Errorf("status = %v, esperado %q", payload["status"], StatusCriado)
	}
	if payload["id"].(float64) != 42 {
		t.Errorf("id = %v, esperado 42", payload["id"])
	}
	if _, ok := payload["erro_processamento"]; ok {
		t.Errorf("erro_processamento não deveria aparecer sem FALHA: %v", payload["erro_processamento"])
	}
}

// T044 — o DTO encaixado em CompleteKPIResponse (criação/consulta) herda a
// serialização PT-BR de created_at.
func TestCompleteKPIResponse_MarshalJSON_HerdaCreatedAtPTBR(t *testing.T) {
	sp := spCarrega(t)
	resp := CompleteKPIResponse{
		KPI: &KPIResponse{
			ID: 10, Nome: "KPI", CreatedAt: time.Date(2026, 11, 8, 10, 0, 0, 0, sp),
			Status: StatusCriado,
		},
		Success: true,
	}

	b, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal falhou: %v", err)
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(b, &payload); err != nil {
		t.Fatalf("unmarshal falhou: %v", err)
	}
	kpi, _ := payload["kpi"].(map[string]interface{})
	if kpi == nil {
		t.Fatalf("objeto kpi ausente: %s", b)
	}
	if got := kpi["created_at"]; got != "08/11/2026 10:00" {
		t.Errorf("kpi.created_at = %v, esperado %q", got, "08/11/2026 10:00")
	}
}

// T046 — os tipos nomeados preservam o shape JSON do contrato (round-trip
// da resposta do Ollama em docs/endpoints.md §5).
func TestGeneratedRequirements_RoundTrip_TiposNomeados(t *testing.T) {
	entrada := `{
		"kpi_analisado": {"id":10,"nome":"KPI","tipo_meta":"MAIOR","periodicidade":"MENSAL"},
		"requisitos_tecnicos": [{"codigo":"REQ-001","titulo":"T","descricao":"D","prioridade":"ALTA","complexidade_estimada":"MEDIA"}],
		"requisitos_nao_funcionais": [{"codigo":"REQ-NF-001","titulo":"T2","descricao":"D2","categoria":"SEGURANCA","prioridade":"MEDIA","complexidade_estimada":"BAIXA"}],
		"metas_sugeridas": [{"periodo_referencia":"2026-01","tipo_meta":"MAIOR","valor":"10","observacao":"o"}],
		"criterios_aceitacao": [{"requisito_codigo":"REQ-001","descricao":"c","metodo_validacao":"teste"}]
	}`

	var reqs GeneratedRequirements
	if err := json.Unmarshal([]byte(entrada), &reqs); err != nil {
		t.Fatalf("unmarshal falhou: %v", err)
	}
	if len(reqs.RequisitosTecnicos) != 1 || reqs.RequisitosTecnicos[0].Codigo != "REQ-001" {
		t.Errorf("tipos nomeados: técnicos divergentes: %+v", reqs.RequisitosTecnicos)
	}
	if len(reqs.RequisitosNaoFuncionais) != 1 || reqs.RequisitosNaoFuncionais[0].Categoria != "SEGURANCA" {
		t.Errorf("tipos nomeados: não funcionais divergentes: %+v", reqs.RequisitosNaoFuncionais)
	}
	if reqs.KPIAnalisado.ID != 10 {
		t.Errorf("kpi_analisado id = %d, esperado 10", reqs.KPIAnalisado.ID)
	}

	out, err := json.Marshal(&reqs)
	if err != nil {
		t.Fatalf("marshal falhou: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(out, &payload); err != nil {
		t.Fatalf("reparse falhou: %v", err)
	}
	for _, chave := range []string{"requisitos_tecnicos", "requisitos_nao_funcionais", "metas_sugeridas", "criterios_aceitacao"} {
		if _, ok := payload[chave]; !ok {
			t.Errorf("chave %q ausente após round-trip: %s", chave, out)
		}
	}
}

// T046 — conjuntos vazios/nulos (ex.: reconstrução a partir do banco, que não
// persiste metas/critérios) são omitidos em vez de serializados como null.
func TestGeneratedRequirements_MarshalJSON_OmiteConjuntosVazios(t *testing.T) {
	reqs := GeneratedRequirements{
		RequisitosTecnicos:      []RequisitoTecnico{{Codigo: "REQ-001"}},
		RequisitosNaoFuncionais: []RequisitoNaoFuncional{},
	}
	out, err := json.Marshal(&reqs)
	if err != nil {
		t.Fatalf("marshal falhou: %v", err)
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(out, &payload); err != nil {
		t.Fatalf("reparse falhou: %v", err)
	}
	if _, ok := payload["metas_sugeridas"]; ok {
		t.Errorf("metas_sugeridas deveria ser omitido quando vazio: %s", out)
	}
	if _, ok := payload["criterios_aceitacao"]; ok {
		t.Errorf("criterios_aceitacao deveria ser omitido quando vazio: %s", out)
	}
	if _, ok := payload["requisitos_tecnicos"]; !ok {
		t.Errorf("requisitos_tecnicos não deveria ser omitido: %s", out)
	}
	if _, ok := payload["requisitos_nao_funcionais"]; !ok {
		t.Errorf("requisitos_nao_funcionais não deveria ser omitido: %s", out)
	}
}
