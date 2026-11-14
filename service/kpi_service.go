package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"kpi-requirement-generator/database"
	"kpi-requirement-generator/models"
)

// RequirementGenerator isola a fronteira externa do Ollama atrás de uma
// interface estreita (Constituição, Princípio III) para fake em testes.
type RequirementGenerator interface {
	GenerateRequirements(ctx context.Context, kpiJSON string) (string, error)
}

type KPIService struct {
	db           *database.DB
	ollamaClient RequirementGenerator
}

func NewKPIService(db *database.DB, ollamaClient RequirementGenerator) *KPIService {
	return &KPIService{
		db:           db,
		ollamaClient: ollamaClient,
	}
}

// CreateKPIWithMetasAndGenerateRequirements cria KPI, metas (sem chamar
// Ollama — FR-001). Erros tipados: ErrIndicadorNaoEncontrado (entrada) ou
// falha de transação (rollback completo; FR-003, SC-006).
func (s *KPIService) CreateKPIWithMetasAndGenerateRequirements(req *models.CreateKPIRequest) (*models.CompleteKPIResponse, error) {
	log.Printf("Iniciando criação do KPI: %s", req.Nome)

	// Iniciar transação
	tx, err := s.db.Conn.Begin()
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação: %w", err)
	}

	// Garantir rollback em caso de erro
	defer func() {
		if err != nil {
			tx.Rollback()
			log.Printf("Transação cancelada (rollback): %v", err)
		}
	}()

	// 1. Validar se indicador existe
	var indicadorID int
	err = tx.QueryRow("SELECT id FROM indicador WHERE id = ?", req.IndicadorID).Scan(&indicadorID)
	if err != nil {
		if err == sql.ErrNoRows {
			// sentinela permite ao handler responder 404 (entrada inválida)
			// em vez de 500 (falha de servidor) — FR-003/SC-006
			return nil, fmt.Errorf("indicador com ID %d %w", req.IndicadorID, ErrIndicadorNaoEncontrado)
		}
		return nil, fmt.Errorf("erro ao verificar indicador: %w", err)
	}

	// 2. Inserir KPI
	kpiQuery := `
        INSERT INTO kpi 
        (indicador_id, nome, descricao, tipo_meta, periodicidade, 
         formula_calculo, unidade_medida_kpi, ativo, data_criacao)
        VALUES (?, ?, ?, ?, ?, ?, ?, TRUE, NOW())
    `

	result, err := tx.Exec(
		kpiQuery,
		req.IndicadorID,
		req.Nome,
		req.Descricao,
		req.TipoMeta,
		req.Periodicidade,
		req.FormulaCalculo,
		req.UnidadeMedidaKPI,
	)

	if err != nil {
		return nil, fmt.Errorf("erro ao inserir KPI: %w", err)
	}

	kpiID, err := result.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("erro ao obter ID do KPI: %w", err)
	}

	log.Printf("KPI criado com ID: %d", kpiID)

	// 3. Inserir metas
	var metasCriadas []models.Meta
	for _, metaReq := range req.Metas {
		metaQuery := `
            INSERT INTO meta 
            (kpi_id, ano, periodo_referencia, valor_meta_numerica, valor_meta_percentual,
             valor_meta_min, valor_meta_max, tipo_meta_realizado, observacao)
            VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
        `

		// Atribuição a `err` (variável da função, sem `:=`) para que o defer
		// de rollback enxergue a falha da transação (BL-0001).
		_, err = tx.Exec(
			metaQuery,
			kpiID,
			metaReq.Ano,
			metaReq.PeriodoReferencia,
			metaReq.ValorMetaNumerica,
			metaReq.ValorMetaPercentual,
			metaReq.ValorMetaMin,
			metaReq.ValorMetaMax,
			metaReq.TipoMetaRealizado,
			metaReq.Observacao,
		)

		if err != nil {
			return nil, fmt.Errorf("erro ao inserir meta: %w", err)
		}

		// Cópia local: com go 1.21 a variável de range é única por loop;
		// apontar para o campo de metaReq faria todas as metas da resposta
		// compartilharem o período da última (BL-0002).
		periodo := metaReq.PeriodoReferencia

		metasCriadas = append(metasCriadas, models.Meta{
			KPIID:               uint(kpiID),
			Ano:                 metaReq.Ano,
			PeriodoReferencia:   &periodo,
			ValorMetaNumerica:   metaReq.ValorMetaNumerica,
			ValorMetaPercentual: metaReq.ValorMetaPercentual,
			ValorMetaMin:        metaReq.ValorMetaMin,
			ValorMetaMax:        metaReq.ValorMetaMax,
			TipoMetaRealizado:   metaReq.TipoMetaRealizado,
			Observacao:          metaReq.Observacao,
		})
	}

	log.Printf("%d metas inseridas", len(metasCriadas))

	// 4. COMMIT da transação (apenas após todas as inserções bem-sucedidas)
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("erro ao commitar transação: %w", err)
	}

	log.Printf("Transação commitada com sucesso para KPI %d", kpiID)

	// 5. A criação NUNCA toca no Ollama (FR-001): o registro nasce em CRIADO
	//    e o processamento é delegado ao agente em segundo plano (US2) ou ao
	//    endpoint manual de geração — sem goroutine de geração aqui.
	// 6. Montar resposta de sucesso
	response := &models.CompleteKPIResponse{
		KPI: &models.KPIResponse{
			ID:            uint(kpiID),
			Nome:          req.Nome,
			Descricao:     req.Descricao,
			IndicadorID:   req.IndicadorID,
			TipoMeta:      req.TipoMeta,
			Periodicidade: req.Periodicidade,
			CreatedAt:     time.Now(),
			Status:        models.StatusCriado,
		},
		Metas:   convertToMetaResponses(metasCriadas),
		Success: true,
		Message: "KPI e metas criados com sucesso",
	}

	log.Printf("KPI %s criado com sucesso!", req.Nome)
	return response, nil
}

// generateRequirementsFromKPI prepara os dados e chama o Ollama
func (s *KPIService) generateRequirementsFromKPI(ctx context.Context, kpi *models.KPI) (*models.GeneratedRequirements, error) {
	// Preparar request para Ollama
	kpiRequest := &models.KPIRequest{
		ID:               kpi.ID,
		Nome:             kpi.Nome,
		Descricao:        kpi.Descricao,
		TipoMeta:         kpi.TipoMeta,
		Periodicidade:    kpi.Periodicidade,
		FormulaCalculo:   kpi.FormulaCalculo,
		UnidadeMedidaKPI: kpi.UnidadeMedidaKPI,
	}

	if kpi.Indicador != nil {
		kpiRequest.Indicador.ID = kpi.Indicador.ID
		kpiRequest.Indicador.Nome = kpi.Indicador.Nome
		kpiRequest.Indicador.UnidadeMedida = kpi.Indicador.UnidadeMedida
	}

	kpiJSON, err := json.Marshal(kpiRequest)
	if err != nil {
		return nil, fmt.Errorf("erro ao serializar KPI: %w", err)
	}

	log.Printf("Enviando para Ollama: %s", string(kpiJSON))

	// Chamar Ollama com timeout maior
	response, err := s.ollamaClient.GenerateRequirements(ctx, string(kpiJSON))
	if err != nil {
		return nil, fmt.Errorf("erro ao chamar Ollama: %w", err)
	}

	// Parse da resposta
	requirements, err := s.parseRequirementsResponse(response)
	if err != nil {
		return nil, fmt.Errorf("erro ao parsear resposta: %w", err)
	}

	return requirements, nil
}

// parseRequirementsResponse extrai o JSON da resposta do Ollama
func (s *KPIService) parseRequirementsResponse(response string) (*models.GeneratedRequirements, error) {
	inicio := strings.Index(response, "{")
	fim := strings.LastIndex(response, "}")

	if inicio == -1 || fim == -1 {
		return nil, fmt.Errorf("resposta não contém JSON válido")
	}

	jsonStr := response[inicio : fim+1]

	var requirements models.GeneratedRequirements
	if err := json.Unmarshal([]byte(jsonStr), &requirements); err != nil {
		return nil, fmt.Errorf("erro ao decodificar JSON: %w\nResposta: %s", err, jsonStr)
	}

	return &requirements, nil
}

// saveGeneratedRequirements insere o novo conjunto de requisitos dentro da
// transação recebida (FR-016: os INSERTs compartilham a transação com o
// DELETE dos antigos e com a transição de status — ver
// database.FinalizarGeracaoComSucesso).
func (s *KPIService) saveGeneratedRequirements(tx *sql.Tx, kpiID uint, requirements *models.GeneratedRequirements) error {
	// Salvar requisitos técnicos
	for _, req := range requirements.RequisitosTecnicos {
		_, err := tx.Exec(`
            INSERT INTO requisito_kpi 
            (kpi_id, tipo_requisito_id, codigo, titulo, descricao, 
             prioridade, complexidade_estimada, status, criado_por, data_criacao)
            VALUES (?, 1, ?, ?, ?, ?, ?, 'APROVADO', 'OLLAMA_GENERATOR', NOW())
        `, kpiID, req.Codigo, req.Titulo, req.Descricao, req.Prioridade, req.ComplexidadeEstimada)

		if err != nil {
			return fmt.Errorf("erro ao salvar requisito técnico %s: %w", req.Codigo, err)
		}
	}

	// Salvar requisitos não funcionais
	for _, req := range requirements.RequisitosNaoFuncionais {
		// Buscar ID da categoria
		var categoriaID *uint
		err := tx.QueryRow("SELECT id FROM categoria_nao_funcional WHERE nome = ?", req.Categoria).Scan(&categoriaID)
		if err != nil && err != sql.ErrNoRows {
			return fmt.Errorf("erro ao buscar categoria: %w", err)
		}

		_, err = tx.Exec(`
            INSERT INTO requisito_kpi 
            (kpi_id, tipo_requisito_id, codigo, titulo, descricao, 
             categoria_nao_funcional_id, prioridade, complexidade_estimada, 
             status, criado_por, data_criacao)
            VALUES (?, 2, ?, ?, ?, ?, ?, ?, 'APROVADO', 'OLLAMA_GENERATOR', NOW())
        `, kpiID, req.Codigo, req.Titulo, req.Descricao, categoriaID, req.Prioridade, req.ComplexidadeEstimada)

		if err != nil {
			return fmt.Errorf("erro ao salvar requisito não funcional %s: %w", req.Codigo, err)
		}
	}

	return nil
}

// finalizarSucesso conclui a geração bem-sucedida em uma única transação:
// substitui o conjunto de requisitos e grava status=PROCESSADO limpando
// diagnóstico de falha (FR-016, SC-009/SC-011).
func (s *KPIService) finalizarSucesso(kpiID uint, requirements *models.GeneratedRequirements) error {
	return s.db.FinalizarGeracaoComSucesso(kpiID, func(tx *sql.Tx) error {
		return s.saveGeneratedRequirements(tx, kpiID, requirements)
	})
}

// registrarFalha grava a transição para FALHA com contador incrementado e
// motivo em PT-BR na mesma transação (FR-006, FR-018).
func (s *KPIService) registrarFalha(kpiID uint, causa error) error {
	motivo := "Falha ao gerar requisitos: " + causa.Error()
	return s.db.RegistrarFalhaGeracao(kpiID, motivo)
}

// GenerateRequirementsForExistingKPI gera requisitos para um KPI existente
// seguindo as MESMAS regras do agente (FR-013): claim atômico, barreira de
// cooldown apenas para FALHA e transições idênticas (FR-016).
func (s *KPIService) GenerateRequirementsForExistingKPI(kpiID uint) (*models.GeneratedRequirements, error) {
	// Buscar KPI e indicador (inclui status de processamento)
	kpi, err := s.db.GetKPIWithIndicador(kpiID)
	if err != nil {
		return nil, fmt.Errorf("KPI não encontrado: %w", err)
	}

	// Claim atômico por KPI (FR-017): recusa se o agente ou outra chamada
	// anterior estiver processando o mesmo registro.
	if !TryClaim(uint32(kpiID)) {
		return nil, ErrKPIEmProcessamento
	}
	defer Release(uint32(kpiID))

	// Barreira de cooldown APENAS para FALHA (FR-013): CRIADO e PROCESSADO
	// seguem direto — PROCESSADO permite regeneração (FR-016).
	if kpi.Status == models.StatusFalha {
		ultima := dataOuZero(kpi.DataUltimaTentativa)
		agora := time.Now()
		if !Elegivel(kpi.Status, kpi.TentativasFalha, ultima, agora) {
			return nil, NovoCooldownAtivo(ultima.Add(Cooldown(kpi.TentativasFalha)))
		}
	}

	// Gerar requisitos via Ollama (o caminho manual não é cancelado pelo
	// shutdown: o http.Server drena as requisições ativas antes de encerrar)
	requirements, err := s.generateRequirementsFromKPI(context.Background(), kpi)
	if err != nil {
		// Mesma transição de falha do agente: FALHA + tentativas++ + erro
		// PT-BR + data da tentativa (FR-006, FR-018).
		if regErr := s.registrarFalha(kpiID, err); regErr != nil {
			return nil, fmt.Errorf("erro ao gerar requisitos: %v (falha ao registrar transição: %v)", err, regErr)
		}
		return nil, err
	}

	// Sucesso: substituição idempotente do conjunto + status PROCESSADO.
	if err := s.finalizarSucesso(kpiID, requirements); err != nil {
		return nil, fmt.Errorf("erro ao salvar requisitos: %w", err)
	}

	return requirements, nil
}

// GetKPIWithMetas busca KPI e suas metas
func (s *KPIService) GetKPIWithMetas(kpiID uint) (*models.KPI, []models.Meta, error) {
	return s.db.GetKPIByID(kpiID)
}

// GetRequisitosByKPI retorna o conjunto vigente de requisitos do KPI
// reconstruído a partir do banco (SC-009): tipo_requisito_id 1 = técnico,
// 2 = não funcional (com categoria resolvida). Retorna nil quando o KPI
// nunca foi processado — o campo requisitos_gerados fica omitido (T046).
// MetasSugeridas/CriteriosAceitacao não são persistidos (omitempty no DTO).
func (s *KPIService) GetRequisitosByKPI(kpiID uint) (*models.GeneratedRequirements, error) {
	linhas, err := s.db.ListarRequisitosPorKPI(kpiID)
	if err != nil {
		return nil, fmt.Errorf("erro ao buscar requisitos do KPI %d: %w", kpiID, err)
	}
	if len(linhas) == 0 {
		return nil, nil
	}

	reqs := &models.GeneratedRequirements{
		RequisitosTecnicos:      []models.RequisitoTecnico{},
		RequisitosNaoFuncionais: []models.RequisitoNaoFuncional{},
	}
	for _, linha := range linhas {
		switch linha.TipoRequisitoID {
		case 1: // requisito técnico (saveGeneratedRequirements)
			reqs.RequisitosTecnicos = append(reqs.RequisitosTecnicos, models.RequisitoTecnico{
				Codigo:               linha.Codigo,
				Titulo:               linha.Titulo,
				Descricao:            linha.Descricao,
				Prioridade:           linha.Prioridade,
				ComplexidadeEstimada: linha.ComplexidadeEstimada,
			})
		case 2: // requisito não funcional
			categoria := ""
			if linha.Categoria != nil {
				categoria = *linha.Categoria
			}
			reqs.RequisitosNaoFuncionais = append(reqs.RequisitosNaoFuncionais, models.RequisitoNaoFuncional{
				Codigo:               linha.Codigo,
				Titulo:               linha.Titulo,
				Descricao:            linha.Descricao,
				Categoria:            categoria,
				Prioridade:           linha.Prioridade,
				ComplexidadeEstimada: linha.ComplexidadeEstimada,
			})
		}
	}

	return reqs, nil
}

// GetAllKPIs busca todos os KPIs ativos
func (s *KPIService) GetAllKPIs() ([]models.KPIResponse, error) {
	query := `
        SELECT id, nome, descricao, indicador_id, tipo_meta, periodicidade,
               data_criacao, status, ultimo_erro
        FROM kpi
        WHERE ativo = TRUE
        ORDER BY data_criacao DESC
    `

	rows, err := s.db.Conn.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var kpis []models.KPIResponse
	for rows.Next() {
		var kpi models.KPIResponse
		var ultimoErro *string
		err := rows.Scan(
			&kpi.ID, &kpi.Nome, &kpi.Descricao, &kpi.IndicadorID,
			&kpi.TipoMeta, &kpi.Periodicidade, &kpi.CreatedAt,
			&kpi.Status, &ultimoErro,
		)
		if err != nil {
			return nil, err
		}
		if ultimoErro != nil {
			kpi.ErroProcessamento = *ultimoErro
		}
		kpis = append(kpis, kpi)
	}

	// RN-14: erro de driver no meio do resultset não pode virar listagem
	// parcial silenciosa.
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return kpis, nil
}

// Funções auxiliares
func convertToMetaResponses(metas []models.Meta) []models.MetaResponse {
	var responses []models.MetaResponse
	for _, m := range metas {
		responses = append(responses, models.MetaResponse{
			ID:                  m.ID,
			Ano:                 m.Ano,
			PeriodoReferencia:   m.PeriodoReferencia,
			ValorMetaNumerica:   m.ValorMetaNumerica,
			ValorMetaPercentual: m.ValorMetaPercentual,
			ValorMetaMin:        m.ValorMetaMin,
			ValorMetaMax:        m.ValorMetaMax,
			TipoMetaRealizado:   m.TipoMetaRealizado,
			Observacao:          m.Observacao,
		})
	}
	return responses
}
