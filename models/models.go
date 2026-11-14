package models

import (
	"encoding/json"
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
	TipoMeta            string     `db:"tipo_meta"`
	Periodicidade       string     `db:"periodicidade"`
	FormulaCalculo      *string    `db:"formula_calculo"`
	UnidadeMedidaKPI    *string    `db:"unidade_medida_kpi"`
	Ativo               bool       `db:"ativo"`
	DataCriacao         time.Time  `db:"data_criacao"`
	Status              string     `db:"status"`
	TentativasFalha     uint       `db:"tentativas_falha"`
	UltimoErro          *string    `db:"ultimo_erro"`
	DataUltimaTentativa *time.Time `db:"data_ultima_tentativa"`
	Indicador           *Indicador `db:"-"`
}

// Status possíveis do processamento de um KPI (FR-002).
const (
	StatusCriado     = "CRIADO"
	StatusProcessado = "PROCESSADO"
	StatusFalha      = "FALHA"
)

// Estrutura para envio ao Ollama
type KPIRequest struct {
	ID               uint    `json:"id"`
	Nome             string  `json:"nome"`
	Descricao        *string `json:"descricao"`
	TipoMeta         string  `json:"tipo_meta"`
	Periodicidade    string  `json:"periodicidade"`
	FormulaCalculo   *string `json:"formula_calculo"`
	UnidadeMedidaKPI *string `json:"unidade_medida_kpi"`
	Indicador        struct {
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
type GeneratedRequirements struct {
	KPIAnalisado struct {
		ID            uint   `json:"id"`
		Nome          string `json:"nome"`
		TipoMeta      string `json:"tipo_meta"`
		Periodicidade string `json:"periodicidade"`
	} `json:"kpi_analisado"`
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
	ID                      uint      `db:"id"`
	KPIID                   uint      `db:"kpi_id"`
	TipoRequisitoID         uint      `db:"tipo_requisito_id"`
	Codigo                  string    `db:"codigo"`
	Titulo                  string    `db:"titulo"`
	Descricao               string    `db:"descricao"`
	CategoriaNaoFuncionalID *uint     `db:"categoria_nao_funcional_id"`
	Prioridade              string    `db:"prioridade"`
	ComplexidadeEstimada    string    `db:"complexidade_estimada"`
	Status                  string    `db:"status"`
	CriadoPor               string    `db:"criado_por"`
	DataCriacao             time.Time `db:"data_criacao"`
}

type Meta struct {
	ID                  uint     `db:"id"`
	KPIID               uint     `db:"kpi_id"`
	Ano                 uint     `db:"ano"`
	PeriodoReferencia   *string  `db:"periodo_referencia"`
	ValorMetaNumerica   *float64 `db:"valor_meta_numerica"`
	ValorMetaPercentual *float64 `db:"valor_meta_percentual"`
	ValorMetaMin        *float64 `db:"valor_meta_min"`
	ValorMetaMax        *float64 `db:"valor_meta_max"`
	TipoMetaRealizado   string   `db:"tipo_meta_realizado"`
	Observacao          *string  `db:"observacao"`
}

// DTO para receber KPI via JSON
type CreateKPIRequest struct {
	Nome             string        `json:"nome" validate:"required"`
	Descricao        *string       `json:"descricao"`
	IndicadorID      uint          `json:"indicador_id" validate:"required"`
	TipoMeta         string        `json:"tipo_meta" validate:"required"`
	Periodicidade    string        `json:"periodicidade" validate:"required"`
	FormulaCalculo   *string       `json:"formula_calculo"`
	UnidadeMedidaKPI *string       `json:"unidade_medida_kpi"`
	Metas            []MetaRequest `json:"metas"`
}

type MetaRequest struct {
	Ano                 uint     `json:"ano" validate:"required"`
	PeriodoReferencia   string   `json:"periodo_referencia"`
	ValorMetaNumerica   *float64 `json:"valor_meta_numerica"`
	ValorMetaPercentual *float64 `json:"valor_meta_percentual"`
	ValorMetaMin        *float64 `json:"valor_meta_min"`
	ValorMetaMax        *float64 `json:"valor_meta_max"`
	TipoMetaRealizado   string   `json:"tipo_meta_realizado" validate:"required"`
	Observacao          *string  `json:"observacao"`
}

// DTO para resposta da API
type KPIResponse struct {
	ID                uint           `json:"id"`
	Nome              string         `json:"nome"`
	Descricao         *string        `json:"descricao"`
	IndicadorID       uint           `json:"indicador_id"`
	TipoMeta          string         `json:"tipo_meta"`
	Periodicidade     string         `json:"periodicidade"`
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

type MetaResponse struct {
	ID                  uint     `json:"id"`
	Ano                 uint     `json:"ano"`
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
	Success    bool                   `json:"success"`
	Message    string                 `json:"message,omitempty"`
}
