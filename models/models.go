package models

import (
	"encoding/json"
	"fmt"
	"time"
)

// zonaSP é o fuso horário exigido pela Constituição VI para valores de
// data/hora apresentados pela API (America/Sao_Paulo). Sem DST desde 2019;
// se o tzdata do sistema estiver indisponível, cai para o offset fixo -03
// (suficiente para os instantes correntes tratados pela API).
var zonaSP = func() *time.Location {
	if loc, err := time.LoadLocation("America/Sao_Paulo"); err == nil {
		return loc
	}
	return time.FixedZone("America/Sao_Paulo", -3*60*60)
}()

// FormatDataHoraPTBR formata um instante no padrão PT-BR dd/mm/yyyy HH:mm
// no fuso America/Sao_Paulo (Constituição VI).
func FormatDataHoraPTBR(t time.Time) string {
	return t.In(zonaSP).Format("02/01/2006 15:04")
}

// AnoEmSP devolve o ano do instante no fuso America/Sao_Paulo — mesma base
// de tempo da apresentação de datas (Constituição VI). É o ano usado para
// realinhar o prefixo de `periodo_referencia` das metas na data de criação
// do KPI (FR-008a).
func AnoEmSP(t time.Time) uint {
	return uint(t.In(zonaSP).Year())
}

// RealinharAnoPeriodo troca o prefixo de ano de um `periodo_referencia` no
// formato AAAA-MM para o ano informado (FR-008a). Períodos fora do formato
// (ex.: "MENSAL") ou com menos de 5 caracteres são devolvidos inalterados.
func RealinharAnoPeriodo(periodo string, ano uint) string {
	if len(periodo) < 5 || periodo[4] != '-' {
		return periodo
	}
	for i := 0; i < 4; i++ {
		if periodo[i] < '0' || periodo[i] > '9' {
			return periodo
		}
	}
	return fmt.Sprintf("%04d-%s", ano, periodo[5:])
}

// Estruturas para o banco de dados
type Indicador struct {
	ID            uint    `db:"id"`
	Nome          string  `db:"nome"`
	Descricao     *string `db:"descricao"`
	UnidadeMedida *string `db:"unidade_medida"`
}

type KPI struct {
	ID                  uint       `db:"id"`
	IndicadorID         uint       `db:"indicador_id"`
	Nome                string     `db:"nome"`
	Descricao           *string    `db:"descricao"`
	Objetivo            string     `db:"objetivo"`
	Ativo               bool       `db:"ativo"`
	DataCriacao         time.Time  `db:"data_criacao"`
	Status              string     `db:"status"`
	TentativasFalha     uint       `db:"tentativas_falha"`
	UltimoErro          *string    `db:"ultimo_erro"`
	DataUltimaTentativa *time.Time `db:"data_ultima_tentativa"`
	Indicador           *Indicador `db:"-"`
}

// Status possíveis do processamento de um KPI — valores exatos do contrato
// de API por etapa (FR-009..FR-012; research R2). O status genérico FALHA
// foi removido (substituído pelos das etapas).
const (
	StatusCriado            = "CRIADO"
	StatusGerandoMetas      = "Gerando Metas"
	StatusFalhaMetas        = "Falha Metas"
	StatusGerandoRequisitos = "Gerando Requisitos"
	StatusFalhaRequisitos   = "Falha Requisitos"
	StatusGerandoTarefas    = "GERANDO_TAREFAS" // feature 006 (FR-003)
	StatusProcessado        = "PROCESSADO"
)

// Constantes da fila trabalho_geracao (research R3; data-model §1.2).
const (
	TrabalhoTipoMeta         = "META"
	TrabalhoTipoRequisito    = "REQUISITO"
	TrabalhoTipoTarefa       = "TAREFA" // feature 006 (FR-004; research R4)
	TrabalhoOrigemAutomatica = "AUTOMATICA"
	TrabalhoOrigemManual     = "MANUAL"
	TrabalhoPendente         = "PENDENTE"
	TrabalhoEmProcessamento  = "EM_PROCESSAMENTO"
	TrabalhoConcluido        = "CONCLUIDO"
	TrabalhoFalha            = "FALHA"
)

// Domínio textual de requisito_kpi.tipo_requisito (FR-003; research R2) —
// substitui os inteiros 1/2 do catálogo tipo_requisito removido.
const (
	TipoReqTecnico      = "TECNICO"
	TipoReqNaoFuncional = "NAO_FUNCIONAL"
)

// TrabalhoGeracao é o espelho Go da tabela trabalho_geracao (fila que
// alimenta o agente — research R3): uma linha por execução de etapa, com
// snapshot dos inputs da etapa META e retry por etapa (FR-017).
type TrabalhoGeracao struct {
	ID                  uint       `db:"id"`
	KPIID               uint       `db:"kpi_id"`
	Tipo                string     `db:"tipo"`
	Origem              string     `db:"origem"`
	Reset               bool       `db:"reset"`
	Objetivo            *string    `db:"objetivo"`
	TipoMeta            *string    `db:"tipo_meta"`
	Periodicidade       *string    `db:"periodicidade"`
	Tecnico             *uint      `db:"tecnico"`
	Naotecnico          *uint      `db:"naotecnico"`
	Status              string     `db:"status"`
	TentativasFalha     uint       `db:"tentativas_falha"`
	UltimoErro          *string    `db:"ultimo_erro"`
	DataUltimaTentativa *time.Time `db:"data_ultima_tentativa"`
	DataCriacao         time.Time  `db:"data_criacao"`
}

// Estrutura para envio ao Ollama (payload das etapas do pipeline):
// `objetivo` do snapshot do KPI/trabalho e os limites opcionais
// tecnico/naotecnico da etapa REQUISITO (FR-007/FR-008/FR-014; R8).
// Campos numéricos da criação antiga não são mais enviados (FR-008) —
// indicador.unidade_medida é entidade distinta e permanece.
type KPIRequest struct {
	ID            uint    `json:"id"`
	Nome          string  `json:"nome"`
	Descricao     *string `json:"descricao"`
	Objetivo      string  `json:"objetivo"`
	TipoMeta      string  `json:"tipo_meta,omitempty"`
	Periodicidade string  `json:"periodicidade,omitempty"`
	Tecnico       *uint   `json:"tecnico,omitempty"`
	Naotecnico    *uint   `json:"naotecnico,omitempty"`
	Indicador     struct {
		ID            uint    `json:"id"`
		Nome          string  `json:"nome"`
		UnidadeMedida *string `json:"unidade_medida"`
	} `json:"indicador"`
}

// Estrutura de resposta do Ollama
type OllamaResponse struct {
	Response string `json:"response"`
}

// RequisitoTecnico é um requisito técnico gerado (types nomeados para
// permitir construção/testes fora do pacote — T046; shape JSON inalterado).
type RequisitoTecnico struct {
	Codigo               string `json:"codigo"`
	Titulo               string `json:"titulo"`
	Descricao            string `json:"descricao"`
	Prioridade           string `json:"prioridade"`
	ComplexidadeEstimada string `json:"complexidade_estimada"`
}

// RequisitoNaoFuncional é um requisito não funcional gerado (T046).
type RequisitoNaoFuncional struct {
	Codigo               string `json:"codigo"`
	Titulo               string `json:"titulo"`
	Descricao            string `json:"descricao"`
	Categoria            string `json:"categoria"`
	Prioridade           string `json:"prioridade"`
	ComplexidadeEstimada string `json:"complexidade_estimada"`
}

// Estrutura dos requisitos gerados. MetasSugeridas/CriteriosAceitacao não são
// persistidos no banco (apenas os requisitos em requisito_kpi) — com omitempty
// a reconstrução a partir da base os omite em vez de serializar null (T046).
// `kpi_analisado` foi removido (FR-016/T039): os dados do KPI estão no
// próprio objeto `kpi` da resposta.
type GeneratedRequirements struct {
	RequisitosTecnicos      []RequisitoTecnico      `json:"requisitos_tecnicos"`
	RequisitosNaoFuncionais []RequisitoNaoFuncional `json:"requisitos_nao_funcionais"`
	MetasSugeridas          []struct {
		PeriodoReferencia string `json:"periodo_referencia"`
		TipoMeta          string `json:"tipo_meta"`
		Valor             string `json:"valor"`
		Observacao        string `json:"observacao"`
	} `json:"metas_sugeridas,omitempty"`
	CriteriosAceitacao []struct {
		RequisitoCodigo string `json:"requisito_codigo"`
		Descricao       string `json:"descricao"`
		MetodoValidacao string `json:"metodo_validacao"`
	} `json:"criterios_aceitacao,omitempty"`
}

type RequisitoKPI struct {
	ID                   uint      `db:"id"`
	KPIID                uint      `db:"kpi_id"`
	TipoRequisito        string    `db:"tipo_requisito"` // domínio 'TECNICO'|'NAO_FUNCIONAL' (FR-003)
	Codigo               string    `db:"codigo"`
	Titulo               string    `db:"titulo"`
	Descricao            string    `db:"descricao"`
	Categoria            *string   `db:"categoria"` // domínio do catálogo antigo; NULL em técnicos (FR-011)
	Prioridade           string    `db:"prioridade"`
	ComplexidadeEstimada string    `db:"complexidade_estimada"`
	DataCriacao          time.Time `db:"data_criacao"`
}

// Meta é a linha da tabela `meta` e também o shape das metas sugeridas
// pelo Ollama na etapa de metas (FR-006): as tags json alimentam o
// parseMetasResponse (`metas_sugeridas`); id/kpi_id são atribuídos pela
// aplicação e ignorados na resposta do modelo. A coluna `ano` foi removida
// (FR-006) — periodo_referencia é a única referência temporal.
type Meta struct {
	ID                  uint     `json:"-" db:"id"`
	KPIID               uint     `json:"-" db:"kpi_id"`
	PeriodoReferencia   *string  `json:"periodo_referencia" db:"periodo_referencia"`
	ValorMetaNumerica   *float64 `json:"valor_meta_numerica" db:"valor_meta_numerica"`
	ValorMetaPercentual *float64 `json:"valor_meta_percentual" db:"valor_meta_percentual"`
	ValorMetaMin        *float64 `json:"valor_meta_min" db:"valor_meta_min"`
	ValorMetaMax        *float64 `json:"valor_meta_max" db:"valor_meta_max"`
	TipoMetaRealizado   string   `json:"tipo_meta_realizado" db:"tipo_meta_realizado"`
	Observacao          *string  `json:"observacao" db:"observacao"`
}

// Tarefa é o espelho Go da tabela `tarefa` (feature 006; data-model
// §Tabela `tarefa`): sugestão persistida a partir das metas do KPI,
// snapshot imutável (sem ciclo de vida) e lista plana por KPI — sem
// vínculo individual com `meta` (FR-007).
type Tarefa struct {
	ID          uint      `db:"id"`
	KPIID       uint      `db:"kpi_id"`
	Titulo      string    `db:"titulo"`
	Descricao   string    `db:"descricao"`
	DataCriacao time.Time `db:"data_criacao"`
}

// TaskResponse é o item do campo `tarefas` de GET /api/v1/kpis/{id}
// (FR-011; contracts/kpi-tasks-api.md §4) — 4 campos, sem paginação.
type TaskResponse struct {
	ID          uint      `json:"id"`
	Titulo      string    `json:"titulo"`
	Descricao   string    `json:"descricao"`
	DataCriacao time.Time `json:"data_criacao"`
}

// MarshalJSON serializa data_criacao no padrão PT-BR dd/mm/yyyy HH:mm com
// fuso America/Sao_Paulo (Constituição VI) — mesmo mecanismo de
// KPIResponse; os demais campos seguem as tags originais (Constituição I).
func (t TaskResponse) MarshalJSON() ([]byte, error) {
	type Alias TaskResponse // evita recursão sobre o próprio MarshalJSON
	return json.Marshal(&struct {
		DataCriacao string `json:"data_criacao"`
		Alias
	}{
		DataCriacao: FormatDataHoraPTBR(t.DataCriacao),
		Alias:       Alias(t),
	})
}

// MetasRequest é o payload da etapa de metas ao Ollama (FR-006; research
// R7): instrução em PT-BR + objetivo (snapshot do trabalho) + inputs do
// KPI, pedindo JSON no shape de `metas_sugeridas`.
type MetasRequest struct {
	Instrucao     string  `json:"instrucao"`
	Objetivo      string  `json:"objetivo"`
	AnoCriacao    uint    `json:"ano_criacao"`
	TipoMeta      string  `json:"tipo_meta,omitempty"`
	Periodicidade string  `json:"periodicidade,omitempty"`
	Nome          string  `json:"nome"`
	Descricao     *string `json:"descricao"`
	Indicador     struct {
		ID            uint    `json:"id"`
		Nome          string  `json:"nome"`
		UnidadeMedida *string `json:"unidade_medida"`
	} `json:"indicador"`
}

// DTO para receber KPI via JSON (criação — sem metas[]: o pipeline é
// assíncrono via trabalho_geracao; FR-001/FR-007). A validação de
// `objetivo` é manual no handler (T015/T022 — sem lib de validação).
// BL-0013: sem tags `validate:` — não há biblioteca de validação; as tags
// seriam metadado morto (a validação real é validateRequest no handler).
type CreateKPIRequest struct {
	Nome          string  `json:"nome"`
	Descricao     *string `json:"descricao"`
	IndicadorID   uint    `json:"indicador_id"`
	TipoMeta      string  `json:"tipo_meta"`
	Periodicidade string  `json:"periodicidade"`
	Objetivo      string  `json:"objetivo"`
}

// CreateKPIResponse é a resposta da criação: exatamente os 5 campos
// created_at, id, nome, descricao, status (SC-007; contracts/kpi-api.md §3),
// sem wrapper success/message (quebra de contrato intencional da spec).
type CreateKPIResponse struct {
	CreatedAt time.Time `json:"created_at"`
	ID        uint      `json:"id"`
	Nome      string    `json:"nome"`
	Descricao *string   `json:"descricao"`
	Status    string    `json:"status"`
}

// MarshalJSON serializa created_at no padrão PT-BR dd/mm/yyyy HH:mm com
// fuso America/Sao_Paulo (Constituição VI), reusando o helper existente;
// os demais campos seguem as tags originais (Constituição I).
func (r CreateKPIResponse) MarshalJSON() ([]byte, error) {
	type Alias CreateKPIResponse // evita recursão sobre o próprio MarshalJSON
	return json.Marshal(&struct {
		CreatedAt string `json:"created_at"`
		Alias
	}{
		CreatedAt: FormatDataHoraPTBR(r.CreatedAt),
		Alias:     Alias(r),
	})
}

// GerarEstruturaRequest é o payload do endpoint Gerar Estrutura
// (contracts/kpi-api.md §4): resets independentes por etapa e parâmetros
// condicionais ao tipo. `id` deve ser igual ao da rota (research R16).
type GerarEstruturaRequest struct {
	ID              uint    `json:"id"`
	Tipo            string  `json:"tipo"`
	ResetMetas      bool    `json:"resetMetas"`
	ResetRequisitos bool    `json:"resetRequisitos"`
	Objetivo        *string `json:"objetivo"`
	Tecnico         *uint   `json:"tecnico"`
	Naotecnico      *uint   `json:"naotecnico"`
}

// GerarEstruturaResponse é o acknowledgement assíncrono do Gerar Estrutura
// (Constituição I — shape definido em models/; contracts/kpi-api.md §4):
// o processamento ocorre no agente, não na requisição.
type GerarEstruturaResponse struct {
	Success    bool   `json:"success"`
	Message    string `json:"message"`
	TrabalhoID uint   `json:"trabalho_id"`
	KPIID      uint   `json:"kpi_id"`
	Tipo       string `json:"tipo"`
	Status     string `json:"status"`
}

// GerarTarefasResponse é o acknowledgement assíncrono do endpoint Gerar
// Tarefas (FR-001; contracts/kpi-tasks-api.md §3) — os mesmos 5 campos do
// ack de Gerar Estrutura, SEM `tipo`: exatamente success, message,
// trabalho_id, kpi_id e status (Constituição I).
type GerarTarefasResponse struct {
	Success    bool   `json:"success"`
	Message    string `json:"message"`
	TrabalhoID uint   `json:"trabalho_id"`
	KPIID      uint   `json:"kpi_id"`
	Status     string `json:"status"`
}

// DTO para resposta da API (consultas — expõe objetivo, FR-018)
type KPIResponse struct {
	ID                uint           `json:"id"`
	Nome              string         `json:"nome"`
	Descricao         *string        `json:"descricao"`
	Objetivo          string         `json:"objetivo"`
	IndicadorID       uint           `json:"indicador_id"`
	CreatedAt         time.Time      `json:"created_at"`
	Status            string         `json:"status"`
	ErroProcessamento string         `json:"erro_processamento,omitempty"`
	Metas             []MetaResponse `json:"metas,omitempty"`
}

// MarshalJSON serializa created_at no padrão PT-BR dd/mm/yyyy HH:mm com fuso
// America/Sao_Paulo exigido pela Constituição VI (em vez do RFC3339 padrão do
// time.Time); os demais campos seguem as tags originais (Constituição I).
func (k KPIResponse) MarshalJSON() ([]byte, error) {
	type Alias KPIResponse // evita recursão sobre o próprio MarshalJSON
	return json.Marshal(&struct {
		CreatedAt string `json:"created_at"`
		Alias
	}{
		CreatedAt: FormatDataHoraPTBR(k.CreatedAt),
		Alias:     Alias(k),
	})
}

// MetaResponse é o item de meta de GET /kpis/{id} — sem `ano` (FR-008;
// contracts/kpi-api.md §2).
type MetaResponse struct {
	ID                  uint     `json:"id"`
	PeriodoReferencia   *string  `json:"periodo_referencia"`
	ValorMetaNumerica   *float64 `json:"valor_meta_numerica,omitempty"`
	ValorMetaPercentual *float64 `json:"valor_meta_percentual,omitempty"`
	ValorMetaMin        *float64 `json:"valor_meta_min,omitempty"`
	ValorMetaMax        *float64 `json:"valor_meta_max,omitempty"`
	TipoMetaRealizado   string   `json:"tipo_meta_realizado"`
	Observacao          *string  `json:"observacao"`
}

// DTO para resposta completa (incluindo requisitos gerados)
type CompleteKPIResponse struct {
	KPI        *KPIResponse           `json:"kpi"`
	Requisitos *GeneratedRequirements `json:"requisitos_gerados,omitempty"`
	Metas      []MetaResponse         `json:"metas"`
	// Tarefas é aditivo e omitido quando o KPI nunca gerou (FR-011;
	// contracts/kpi-tasks-api.md §4) — lista completa, sem paginação.
	Tarefas []TaskResponse `json:"tarefas,omitempty"`
	Success bool           `json:"success"`
	Message string         `json:"message,omitempty"`
}
