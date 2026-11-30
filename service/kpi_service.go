package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"kpi-requirement-generator/database"
	"kpi-requirement-generator/models"
)

// RequirementGenerator isola a fronteira externa do Ollama atrás de uma
// interface estreita (Constituição, Princípio III) para fake em testes.
// As três etapas do pipeline (metas → requisitos → tarefas) têm gatilhos
// independentes nos fakes (FR-006/FR-014; research R7/R1).
type RequirementGenerator interface {
	GenerateRequirements(ctx context.Context, kpiJSON string) (string, error)
	GenerateGoals(ctx context.Context, prompt string) (string, error)
	GenerateTasks(ctx context.Context, prompt string) (string, error)
}

type KPIService struct {
	db           *database.DB
	ollamaClient RequirementGenerator
	// notificador é o canal de aviso ao agente após o Commit da criação
	// (contracts §3): best-effort, nunca bloqueia a resposta.
	notificador chan struct{}
}

func NewKPIService(db *database.DB, ollamaClient RequirementGenerator) *KPIService {
	return &KPIService{
		db:           db,
		ollamaClient: ollamaClient,
	}
}

// SetNotificador registra o canal de aviso consumido pelo Run do agente.
func (s *KPIService) SetNotificador(ch chan struct{}) {
	s.notificador = ch
}

// Notificador devolve o canal de aviso para o select do agente (nil quando
// ausente — select em canal nil nunca dispara; apenas o ticker opera).
func (s *KPIService) Notificador() <-chan struct{} {
	return s.notificador
}

// notificarAgente sinaliza novos trabalhos de forma best-effort: envio não
// bloqueante e indiferente a canal nil/cheio (Constituição V) — sinais
// perdidos são recuperados pela varredura do ticker.
func (s *KPIService) notificarAgente() {
	if s.notificador == nil {
		return
	}
	select {
	case s.notificador <- struct{}{}:
	default:
	}
}

// CreateKPIWithMetasAndGenerateRequirements cria o KPI e enfileira os 2
// trabalhos do pipeline (META com snapshot + REQUISITO) na MESMA transação
// (FR-004/FR-005/FR-007; research R17) — sem chamar Ollama (FR-001) e sem
// inserir `meta` (a geração roda no agente). Erros tipados:
// ErrIndicadorNaoEncontrado (entrada) ou falha de transação (rollback
// completo; FR-003, SC-006). Resposta de exatamente 5 campos (SC-007).
func (s *KPIService) CreateKPIWithMetasAndGenerateRequirements(req *models.CreateKPIRequest) (*models.CreateKPIResponse, error) {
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

	// 2. Inserir KPI (colunas novas da feature 004: objetivo; status nasce
	//    'CRIADO' pelo DEFAULT da tabela — FR-001).
	kpiQuery := `
        INSERT INTO kpi 
        (indicador_id, nome, descricao, objetivo, ativo, data_criacao)
        VALUES (?, ?, ?, ?, TRUE, NOW())
    `

	result, err := tx.Exec(
		kpiQuery,
		req.IndicadorID,
		req.Nome,
		req.Descricao,
		req.Objetivo,
	)

	if err != nil {
		return nil, fmt.Errorf("erro ao inserir KPI: %w", err)
	}

	kpiID, err := result.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("erro ao obter ID do KPI: %w", err)
	}

	log.Printf("KPI criado com ID: %d", kpiID)

	// 3. Enfileirar os 2 trabalhos do pipeline na MESMA transação (FR-004/
	//    FR-005/FR-007): META com snapshot de objetivo/tipo_meta/
	//    periodicidade; REQUISITO sem quantidades. Rollback atômico com o
	//    KPI — nunca estado parcial (FR-003, Constituição V).
	objetivo := req.Objetivo
	tipoMeta := req.TipoMeta
	periodicidade := req.Periodicidade
	trabalhoMeta := &models.TrabalhoGeracao{
		KPIID:         uint(kpiID),
		Tipo:          models.TrabalhoTipoMeta,
		Origem:        models.TrabalhoOrigemAutomatica,
		Reset:         false,
		Objetivo:      &objetivo,
		TipoMeta:      &tipoMeta,
		Periodicidade: &periodicidade,
		Status:        models.TrabalhoPendente,
	}
	trabalhoRequisito := &models.TrabalhoGeracao{
		KPIID:  uint(kpiID),
		Tipo:   models.TrabalhoTipoRequisito,
		Origem: models.TrabalhoOrigemAutomatica,
		Reset:  false,
		Status: models.TrabalhoPendente,
	}
	if _, err = database.InserirTrabalhoTx(tx, trabalhoMeta); err != nil {
		return nil, fmt.Errorf("erro ao enfileirar trabalho de metas: %w", err)
	}
	if _, err = database.InserirTrabalhoTx(tx, trabalhoRequisito); err != nil {
		return nil, fmt.Errorf("erro ao enfileirar trabalho de requisitos: %w", err)
	}

	// 4. COMMIT da transação (após todas as inserções bem-sucedidas)
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("erro ao commitar transação: %w", err)
	}

	log.Printf("Transação commitada com sucesso para KPI %d", kpiID)

	// 5. Notificação best-effort ao agente APÓS o Commit (contracts §3) —
	//    a criação NUNCA toca no Ollama (FR-001): status nasce CRIADO e o
	//    processamento é delegado ao agente em segundo plano (US1).
	s.notificarAgente()

	response := &models.CreateKPIResponse{
		CreatedAt: time.Now(),
		ID:        uint(kpiID),
		Nome:      req.Nome,
		Descricao: req.Descricao,
		Status:    models.StatusCriado,
	}

	log.Printf("KPI %s criado com sucesso!", req.Nome)
	return response, nil
}

// ---------------------------------------------------------------------------
// T020 — etapa de metas: prompt PT-BR e parse da resposta (FR-006; R7)
// ---------------------------------------------------------------------------

// instrucaoMetas é a orientação em PT-BR enviada ao Ollama na etapa de
// metas, fixando o shape JSON de `metas_sugeridas` (FR-006), o domínio de
// `tipo_meta_realizado` (FR-009/FR-013) e a coerência de período com o ano
// de criação (FR-008a) — sem campo `ano` no payload (FR-006).
const instrucaoMetas = "Você é um especialista em KPIs corporativos. " +
	"Gere metas coerentes com o objetivo declarado para o indicador informado. " +
	"Mantenha periodo_referencia dentro do ano informado em ano_criacao. " +
	"Use em tipo_meta_realizado apenas um dos valores META_PERCENTUAL, " +
	"META_NUMERICA ou META_LOGICA. " +
	"Responda SOMENTE com JSON no formato " +
	`{"metas_sugeridas":[...]}` +
	", sem texto adicional, onde cada meta contém: periodo_referencia " +
	"(string, formato AAAA-MM), valor_meta_numerica (number|null), " +
	"valor_meta_percentual (number|null), valor_meta_min (number|null), " +
	"valor_meta_max (number|null), tipo_meta_realizado (string) e " +
	"observacao (string|null)."

// promptMetas monta o payload da etapa de metas: objetivo/tipo_meta/
// periodicidade vêm do SNAPSHOT do trabalho (FR-007) e nome/descrição/
// indicador do KPI carregado.
func promptMetas(kpi *models.KPI, t *models.TrabalhoGeracao) (string, error) {
	pedido := models.MetasRequest{
		Instrucao:  instrucaoMetas,
		Nome:       kpi.Nome,
		Descricao:  kpi.Descricao,
		AnoCriacao: models.AnoEmSP(kpi.DataCriacao),
	}
	if t != nil && t.Objetivo != nil {
		pedido.Objetivo = *t.Objetivo
	} else {
		pedido.Objetivo = kpi.Objetivo
	}
	if t != nil {
		if t.TipoMeta != nil {
			pedido.TipoMeta = *t.TipoMeta
		}
		if t.Periodicidade != nil {
			pedido.Periodicidade = *t.Periodicidade
		}
	}
	if kpi.Indicador != nil {
		pedido.Indicador.ID = kpi.Indicador.ID
		pedido.Indicador.Nome = kpi.Indicador.Nome
		pedido.Indicador.UnidadeMedida = kpi.Indicador.UnidadeMedida
	}

	b, err := json.Marshal(pedido)
	if err != nil {
		return "", fmt.Errorf("erro ao serializar pedido de metas: %w", err)
	}
	return string(b), nil
}

// parseMetasResponse extrai o JSON de `metas_sugeridas` da resposta do
// Ollama (mesmo padrão de parseRequirementsResponse — texto ao redor é
// tolerado).
func (s *KPIService) parseMetasResponse(resposta string) ([]models.Meta, error) {
	inicio := strings.Index(resposta, "{")
	fim := strings.LastIndex(resposta, "}")
	if inicio == -1 || fim == -1 {
		return nil, fmt.Errorf("resposta não contém JSON válido")
	}

	jsonStr := resposta[inicio : fim+1]
	var payload struct {
		MetasSugeridas []models.Meta `json:"metas_sugeridas"`
	}
	if err := json.Unmarshal([]byte(jsonStr), &payload); err != nil {
		return nil, fmt.Errorf("erro ao decodificar JSON: %w\nResposta: %s", err, jsonStr)
	}
	return payload.MetasSugeridas, nil
}

// gerarMetas executa a chamada de geração de metas + parse (FR-006) e
// realinha o prefixo de ano de `periodo_referencia` (formato AAAA-MM) para o
// ano de criação do KPI, no fuso America/Sao_Paulo (FR-008a) —
// determinístico, independente do modelo; nenhum `ano` é gravado (FR-006).
func (s *KPIService) gerarMetas(ctx context.Context, kpi *models.KPI, t *models.TrabalhoGeracao) ([]models.Meta, error) {
	prompt, err := promptMetas(kpi, t)
	if err != nil {
		return nil, err
	}
	resposta, err := s.ollamaClient.GenerateGoals(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("erro ao chamar Ollama: %w", err)
	}
	metas, err := s.parseMetasResponse(resposta)
	if err != nil {
		return nil, fmt.Errorf("erro ao parsear resposta: %w", err)
	}
	ano := models.AnoEmSP(kpi.DataCriacao)
	for i := range metas {
		realinharPeriodoMeta(&metas[i], ano)
	}
	return metas, nil
}

// realinharPeriodoMeta realinha apenas o prefixo de ano de
// `periodo_referencia` ao ano de criação do KPI (FR-008a). A coluna `ano`
// foi removida (FR-006): nada além do período é gravado na meta.
func realinharPeriodoMeta(m *models.Meta, ano uint) {
	if m.PeriodoReferencia != nil {
		p := models.RealinharAnoPeriodo(*m.PeriodoReferencia, ano)
		m.PeriodoReferencia = &p
	}
}

// ---------------------------------------------------------------------------
// T024 — execução de etapa com transições de status (FR-009..FR-012;
// data-model §5.7, SC-009)
// ---------------------------------------------------------------------------

// IniciarEtapa projeta o início da etapa em UMA transação: trabalho →
// EM_PROCESSAMENTO e KPI → "Gerando Metas"/"Gerando Requisitos" ou
// GERANDO_TAREFAS (feature 006, FR-003).
func (s *KPIService) IniciarEtapa(t *models.TrabalhoGeracao) error {
	statusKPI := models.StatusGerandoMetas
	switch t.Tipo {
	case models.TrabalhoTipoRequisito:
		statusKPI = models.StatusGerandoRequisitos
	case models.TrabalhoTipoTarefa:
		statusKPI = models.StatusGerandoTarefas
	}

	tx, err := s.db.Conn.Begin()
	if err != nil {
		return fmt.Errorf("erro ao iniciar transação da etapa: %w", err)
	}
	if _, err := tx.Exec(
		`UPDATE trabalho_geracao SET status = ? WHERE id = ?`,
		models.TrabalhoEmProcessamento, t.ID,
	); err != nil {
		tx.Rollback()
		return fmt.Errorf("erro ao marcar trabalho em processamento: %w", err)
	}
	if _, err := tx.Exec(
		`UPDATE kpi SET status = ? WHERE id = ?`,
		statusKPI, t.KPIID,
	); err != nil {
		tx.Rollback()
		return fmt.Errorf("erro ao projetar status da etapa: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("erro ao commitar início da etapa: %w", err)
	}
	return nil
}

// RegistrarFalhaEtapa espelha a falha da etapa em UMA transação
// (data-model §5.7): trabalho → FALHA com tentativas++/último_erro/data e
// KPI → Falha * com os MESMOS diagnósticos (FR-010, SC-008).
func (s *KPIService) RegistrarFalhaEtapa(t *models.TrabalhoGeracao, statusKPI, motivo string) error {
	tx, err := s.db.Conn.Begin()
	if err != nil {
		return fmt.Errorf("erro ao iniciar transação da falha: %w", err)
	}
	if _, err := tx.Exec(
		`UPDATE trabalho_geracao SET status = ?, tentativas_falha = tentativas_falha + 1,
		       ultimo_erro = ?, data_ultima_tentativa = NOW()
	WHERE id = ?`,
		models.TrabalhoFalha, motivo, t.ID,
	); err != nil {
		tx.Rollback()
		return fmt.Errorf("erro ao registrar falha do trabalho: %w", err)
	}
	if _, err := tx.Exec(
		`UPDATE kpi SET status = ?, ultimo_erro = ?, tentativas_falha = tentativas_falha + 1
	WHERE id = ?`,
		statusKPI, motivo, t.KPIID,
	); err != nil {
		tx.Rollback()
		return fmt.Errorf("erro ao registrar falha do KPI: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("erro ao commitar falha: %w", err)
	}
	return nil
}

// ExecutarEtapa executa UMA etapa do pipeline metas → requisitos:
//  1. carga do KPI (primeiro — evita EM_PROCESSAMENTO órfão);
//  2. IniciarEtapa → EM_PROCESSAMENTO + projeção de status;
//  3. geração via Ollama (metas usa o snapshot do trabalho);
//  4. sucesso → persistência com dedup + CONCLUIDO + status final;
//     falha → espelho trabalho FALHA + KPI Falha * (data-model §5.7);
//  5. cancelamento de shutdown NÃO é falha de negócio (FR-009): sem
//     marcação — a retomada acontece no próximo start (FR-011).
func (s *KPIService) ExecutarEtapa(ctx context.Context, t *models.TrabalhoGeracao) error {
	if t.Tipo != models.TrabalhoTipoMeta &&
		t.Tipo != models.TrabalhoTipoRequisito &&
		t.Tipo != models.TrabalhoTipoTarefa {
		return fmt.Errorf("tipo de trabalho desconhecido: %q", t.Tipo)
	}

	kpi, err := s.db.GetKPIWithIndicador(t.KPIID)
	if err != nil {
		return fmt.Errorf("erro ao carregar KPI %d: %w", t.KPIID, err)
	}

	if err := s.IniciarEtapa(t); err != nil {
		return err
	}

	if t.Tipo == models.TrabalhoTipoTarefa {
		return s.executarEtapaTarefa(ctx, t)
	}

	if t.Tipo == models.TrabalhoTipoMeta {
		metas, err := s.gerarMetas(ctx, kpi, t)
		if err != nil {
			return s.falharEtapa(ctx, t, models.StatusFalhaMetas, "Falha ao gerar metas: ", err)
		}
		return s.concluirEtapaMetas(t, metas, models.AnoEmSP(kpi.DataCriacao))
	}

	reqs, err := s.gerarRequisitos(ctx, kpi, t)
	if err != nil {
		return s.falharEtapa(ctx, t, models.StatusFalhaRequisitos, "Falha ao gerar requisitos: ", err)
	}
	return s.concluirEtapaRequisitos(t, reqs)
}

// falharEtapa aplica a transição de falha da etapa ou descarta o erro quando
// o contexto foi cancelado (shutdown — FR-009: sem incremento de tentativa).
func (s *KPIService) falharEtapa(ctx context.Context, t *models.TrabalhoGeracao, statusKPI, prefixo string, causa error) error {
	if ctx.Err() != nil {
		return nil
	}
	motivo := prefixo + causa.Error()
	if err := s.RegistrarFalhaEtapa(t, statusKPI, motivo); err != nil {
		return fmt.Errorf("%s (falha ao registrar transição: %v)", motivo, err)
	}
	return errors.New(motivo)
}

// statusKPIAposMetas projeta o status do KPI ao concluir as metas a partir
// do estado do trabalho REQUISITO mais recente (FR-009/FR-011):
// PENDENTE/EM_PROCESSAMENTO → Gerando Requisitos; FALHA → Falha Requisitos;
// CONCLUIDO → PROCESSADO; sem linha → CRIADO.
func (s *KPIService) statusKPIAposMetas(kpiID uint) (string, error) {
	var status string
	err := s.db.Conn.QueryRow(
		`SELECT status FROM trabalho_geracao WHERE kpi_id = ? AND tipo = ? ORDER BY id DESC LIMIT 1`,
		kpiID, models.TrabalhoTipoRequisito,
	).Scan(&status)
	if err == sql.ErrNoRows {
		return models.StatusCriado, nil
	}
	if err != nil {
		return "", err
	}
	switch status {
	case models.TrabalhoPendente, models.TrabalhoEmProcessamento:
		return models.StatusGerandoRequisitos, nil
	case models.TrabalhoFalha:
		return models.StatusFalhaRequisitos, nil
	case models.TrabalhoConcluido:
		return models.StatusProcessado, nil
	default:
		return models.StatusCriado, nil
	}
}

// concluirEtapaMetas conclui a etapa META: projeção do status pós-metas e
// persistência do conjunto (dedup por periodo_referencia — FR-007) na MESMA
// transação do CONCLUIDO (FR-011, SC-009), com período realinhado ao ano de
// criação (FR-008a).
func (s *KPIService) concluirEtapaMetas(t *models.TrabalhoGeracao, metas []models.Meta, anoCriacao uint) error {
	statusKPI, err := s.statusKPIAposMetas(t.KPIID)
	if err != nil {
		return fmt.Errorf("erro ao projetar status pós-metas: %w", err)
	}
	return s.db.FinalizarEtapaSucesso(t, statusKPI, func(tx *sql.Tx) error {
		return s.persistirMetas(tx, t.KPIID, anoCriacao, metas, t.Reset)
	})
}

// concluirEtapaRequisitos conclui a etapa REQUISITO com status final
// PROCESSADO (nunca PROCESSADO sem ambas as etapas — §5.8).
func (s *KPIService) concluirEtapaRequisitos(t *models.TrabalhoGeracao, reqs *models.GeneratedRequirements) error {
	return s.db.FinalizarEtapaSucesso(t, models.StatusProcessado, func(tx *sql.Tx) error {
		return s.persistirRequisitos(tx, t.KPIID, reqs, t.Reset)
	})
}

// persistirMetas grava o conjunto deduplicado dentro da transação da
// etapa: com reset o DELETE antecedeu o callback (FinalizarEtapaSucesso) e
// apenas o dedup interno da resposta se aplica; sem reset as existentes são
// listadas e apenas as distintas entram (FR-007, data-model §5.5) — sem
// DELETE por ano (a coluna `ano` não existe mais — FR-006). Antes de cada
// INSERT a meta passa por realinharPeriodoMeta (FR-008a) e
// normalizarTipoMeta (FR-009/FR-013): nada fora do domínio é persistido.
func (s *KPIService) persistirMetas(tx *sql.Tx, kpiID uint, anoCriacao uint, novas []models.Meta, reset bool) error {
	if reset {
		novas = DedupMetas(nil, novas)
	} else {
		existentes, err := database.ListarMetasPorKPITx(tx, kpiID)
		if err != nil {
			return fmt.Errorf("erro ao listar metas existentes: %w", err)
		}
		novas = DedupMetas(existentes, novas)
	}
	for i := range novas {
		if novas[i].ID != 0 {
			continue // linha existente preservada pelo merge
		}
		realinharPeriodoMeta(&novas[i], anoCriacao)
		novas[i].TipoMetaRealizado = normalizarTipoMeta(novas[i].TipoMetaRealizado)
		novas[i].KPIID = kpiID
		if err := database.InserirMetaTx(tx, &novas[i]); err != nil {
			return fmt.Errorf("erro ao inserir meta: %w", err)
		}
	}
	return nil
}

// persistirRequisitos converte o gerado em linhas, resolve categorias e
// grava o conjunto deduplicado por `codigo` (FR-021) na transação da
// etapa. Com reset o DELETE antecedeu o callback (FinalizarEtapaSucesso) e
// não há existentes a listar; sem reset a ordem é: existentes → categorias
// → INSERTs (testes de contrato).
func (s *KPIService) persistirRequisitos(tx *sql.Tx, kpiID uint, gerados *models.GeneratedRequirements, reset bool) error {
	var existentes []models.RequisitoKPI
	if !reset {
		var err error
		existentes, err = database.ListarRequisitosPorKPITx(tx, kpiID)
		if err != nil {
			return fmt.Errorf("erro ao listar requisitos existentes: %w", err)
		}
	}

	novas, err := converterRequisitos(tx, kpiID, gerados)
	if err != nil {
		return err
	}

	mesclados := DedupRequisitos(existentes, novas)
	for i := range mesclados {
		if mesclados[i].ID != 0 {
			continue // linha existente preservada pelo merge
		}
		if err := inserirRequisitoTx(tx, &mesclados[i]); err != nil {
			return err
		}
	}
	return nil
}

// converterRequisitos transforma a resposta do Ollama em linhas de
// requisito_kpi com os domínios textuais de tipo e categoria (FR-003/FR-005;
// research R2/R3) — sem lookup em tabela de catálogo: a categoria é
// normalizada em memória pela Regra de normalização de domínio.
func converterRequisitos(tx *sql.Tx, kpiID uint, gerados *models.GeneratedRequirements) ([]models.RequisitoKPI, error) {
	base := func(codigo, titulo, descricao, prioridade, complexidade, tipo string) models.RequisitoKPI {
		return models.RequisitoKPI{
			KPIID:                kpiID,
			TipoRequisito:        tipo,
			Codigo:               codigo,
			Titulo:               titulo,
			Descricao:            descricao,
			Prioridade:           prioridade,
			ComplexidadeEstimada: complexidade,
		}
	}

	var novas []models.RequisitoKPI
	for _, r := range gerados.RequisitosTecnicos {
		novas = append(novas, base(r.Codigo, r.Titulo, r.Descricao, r.Prioridade, r.ComplexidadeEstimada, models.TipoReqTecnico))
	}
	for _, r := range gerados.RequisitosNaoFuncionais {
		linha := base(r.Codigo, r.Titulo, r.Descricao, r.Prioridade, r.ComplexidadeEstimada, models.TipoReqNaoFuncional)
		categoria := normalizarCategoria(r.Categoria)
		linha.Categoria = &categoria
		novas = append(novas, linha)
	}
	return novas, nil
}

// inserirRequisitoTx grava um requisito (técnico ou não funcional) na
// transação recebida, com as colunas de domínio novas (FR-003/FR-011) e
// sem `status`/`criado_por` (FR-010 — removidos na US3).
func inserirRequisitoTx(tx *sql.Tx, r *models.RequisitoKPI) error {
	if r.TipoRequisito == models.TipoReqNaoFuncional {
		_, err := tx.Exec(`
            INSERT INTO requisito_kpi 
            (kpi_id, tipo_requisito, codigo, titulo, descricao, 
             categoria, prioridade, complexidade_estimada, data_criacao)
            VALUES (?, ?, ?, ?, ?, ?, ?, ?, NOW())
        `, r.KPIID, r.TipoRequisito, r.Codigo, r.Titulo, r.Descricao,
			r.Categoria, r.Prioridade, r.ComplexidadeEstimada)
		if err != nil {
			return fmt.Errorf("erro ao salvar requisito não funcional %s: %w", r.Codigo, err)
		}
		return nil
	}
	// técnico: sem categoria (FR-011 — NULL em técnicos)
	_, err := tx.Exec(`
            INSERT INTO requisito_kpi 
            (kpi_id, tipo_requisito, codigo, titulo, descricao, 
             prioridade, complexidade_estimada, data_criacao)
            VALUES (?, ?, ?, ?, ?, ?, ?, NOW())
        `, r.KPIID, r.TipoRequisito, r.Codigo, r.Titulo, r.Descricao,
		r.Prioridade, r.ComplexidadeEstimada)
	if err != nil {
		return fmt.Errorf("erro ao salvar requisito técnico %s: %w", r.Codigo, err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// T009/T014 — etapa TAREFA: prompt em lista numerada, JSON estrito e
// persistência (FR-005/FR-006/FR-008; contracts/kpi-tasks-api.md §6)
// ---------------------------------------------------------------------------

// instrucaoTarefas é a orientação em PT-BR enviada ao Ollama na etapa de
// tarefas, fixando o shape JSON `{"tarefas":[...]}` e os limites de tamanho
// das colunas titulo/descricao (data-model §Tabela `tarefa`).
const instrucaoTarefas = "Você é um especialista em gestão de KPIs. " +
	"Gere tarefas práticas e acionáveis a partir das metas informadas. " +
	"Responda SOMENTE com JSON no formato " +
	`{"tarefas":[{"titulo":"...","descricao":"..."}]}` +
	", sem texto adicional. Cada tarefa contém titulo (string, não vazia, " +
	"até 255 caracteres) e descricao (string, não vazia, até 500 caracteres)."

// tituloMetaPrompt usa o periodo_referencia como título da entrada da lista
// (FR-005 — estilo `1. **título**: descrição`).
func tituloMetaPrompt(m models.Meta) string {
	if m.PeriodoReferencia != nil && *m.PeriodoReferencia != "" {
		return *m.PeriodoReferencia
	}
	return "período não informado"
}

// descricaoMetaPrompt usa a observação da meta como descrição da entrada;
// sem observação, um resumo determinístico do tipo e dos valores alvo.
func descricaoMetaPrompt(m models.Meta) string {
	if m.Observacao != nil && *m.Observacao != "" {
		return *m.Observacao
	}
	parte := []string{m.TipoMetaRealizado}
	if m.ValorMetaNumerica != nil {
		parte = append(parte, fmt.Sprintf("valor %g", *m.ValorMetaNumerica))
	}
	if m.ValorMetaPercentual != nil {
		parte = append(parte, fmt.Sprintf("%g%%", *m.ValorMetaPercentual))
	}
	if m.ValorMetaMin != nil {
		parte = append(parte, fmt.Sprintf("mín %g", *m.ValorMetaMin))
	}
	if m.ValorMetaMax != nil {
		parte = append(parte, fmt.Sprintf("máx %g", *m.ValorMetaMax))
	}
	return strings.Join(parte, ", ")
}

// promptTarefas monta o bloco de metas em lista numerada com título em
// negrito (FR-005; estilo definido pelo usuário) + a cláusula explícita de
// saída JSON — mesma estratégia das demais etapas (instrução no prompt).
func promptTarefas(metas []models.Meta) string {
	var b strings.Builder
	b.WriteString("Metas:\n")
	for i, m := range metas {
		fmt.Fprintf(&b, "%d. **%s**: %s\n",
			i+1, tituloMetaPrompt(m), descricaoMetaPrompt(m))
	}
	b.WriteString("\n")
	b.WriteString(instrucaoTarefas)
	return b.String()
}

// parseTarefasResponse valida a resposta do Ollama como JSON ESTRICTO
// (FR-006; contracts §6): objeto com a chave `tarefas` presente e cada item
// com titulo/descricao não vazios dentro dos limites das colunas — qualquer
// desvio é erro (nenhuma tarefa parcial segue para a persistência). Campos
// extras são tolerados (decode ignora desconhecidos). Regra pura, sem I/O.
func parseTarefasResponse(resposta string) ([]models.Tarefa, error) {
	inicio := strings.Index(resposta, "{")
	fim := strings.LastIndex(resposta, "}")
	if inicio == -1 || fim == -1 || fim < inicio {
		return nil, errors.New("resposta não contém JSON válido")
	}

	var payload struct {
		Tarefas *[]struct {
			Titulo    string `json:"titulo"`
			Descricao string `json:"descricao"`
		} `json:"tarefas"`
	}
	if err := json.Unmarshal([]byte(resposta[inicio:fim+1]), &payload); err != nil {
		return nil, fmt.Errorf("erro ao decodificar JSON: %w", err)
	}
	if payload.Tarefas == nil {
		return nil, errors.New("campo 'tarefas' ausente na resposta")
	}

	tarefas := make([]models.Tarefa, 0, len(*payload.Tarefas))
	for i, item := range *payload.Tarefas {
		if item.Titulo == "" {
			return nil, fmt.Errorf("tarefa #%d: campo 'titulo' ausente ou vazio", i+1)
		}
		if utf8.RuneCountInString(item.Titulo) > 255 {
			return nil, fmt.Errorf("tarefa #%d: titulo excede 255 caracteres", i+1)
		}
		if item.Descricao == "" {
			return nil, fmt.Errorf("tarefa #%d: campo 'descricao' ausente ou vazio", i+1)
		}
		if utf8.RuneCountInString(item.Descricao) > 500 {
			return nil, fmt.Errorf("tarefa #%d: descricao excede 500 caracteres", i+1)
		}
		tarefas = append(tarefas, models.Tarefa{
			Titulo:    item.Titulo,
			Descricao: item.Descricao,
		})
	}
	return tarefas, nil
}

// gerarTarefas chama o Ollama com o prompt das metas e valida a resposta
// (FR-005/FR-006) — o texto volta cru do cliente e o parse é estrito aqui.
func (s *KPIService) gerarTarefas(ctx context.Context, metas []models.Meta) ([]models.Tarefa, error) {
	resposta, err := s.ollamaClient.GenerateTasks(ctx, promptTarefas(metas))
	if err != nil {
		return nil, fmt.Errorf("erro ao chamar Ollama: %w", err)
	}
	tarefas, err := parseTarefasResponse(resposta)
	if err != nil {
		return nil, fmt.Errorf("erro ao parsear resposta: %w", err)
	}
	return tarefas, nil
}

// executarEtapaTarefa roda a etapa TAREFA: metas do KPI → prompt → Ollama →
// parse estrito → dedup + persistência na transação de conclusão. Em falha o
// KPI volta para PROCESSADO com `ultimo_erro` em PT-BR e o trabalho fica em
// FALHA para retentativa por cooldown (FR-010); 0 tarefas válidas conclui
// sem travar (FR-009; contracts §6).
func (s *KPIService) executarEtapaTarefa(ctx context.Context, t *models.TrabalhoGeracao) error {
	metas, err := s.db.ListarMetasPorKPI(t.KPIID)
	if err != nil {
		return s.falharEtapa(ctx, t, models.StatusProcessado,
			"Falha ao gerar tarefas: ", fmt.Errorf("erro ao listar metas: %w", err))
	}
	// FR-002: o Ollama NUNCA é acionado com lista vazia (defesa em
	// profundidade — a trava já bloqueou no enfileiramento).
	if len(metas) == 0 {
		return s.falharEtapa(ctx, t, models.StatusProcessado,
			"Falha ao gerar tarefas: ", ErrSemMetasParaTarefas)
	}

	tarefas, err := s.gerarTarefas(ctx, metas)
	if err != nil {
		return s.falharEtapa(ctx, t, models.StatusProcessado,
			"Falha ao gerar tarefas: ", err)
	}
	return s.concluirEtapaTarefas(t, tarefas)
}

// concluirEtapaTarefas conclui a etapa em PROCESSADO com as tarefas
// deduplicadas na MESMA transação do CONCLUIDO (SC-009) — nunca PROCESSADO
// com insert pendente nem tarefa órfã (Constituição V).
func (s *KPIService) concluirEtapaTarefas(t *models.TrabalhoGeracao, novas []models.Tarefa) error {
	return s.db.FinalizarEtapaSucesso(t, models.StatusProcessado, func(tx *sql.Tx) error {
		return s.persistirTarefas(tx, t.KPIID, novas)
	})
}

// persistirTarefas aplica a camada 1 do dedup (existentes do KPI +
// intra-resposta, primeira ocorrência vence — FR-008; research R2) e grava
// o conjunto filtrado na transação recebida; a chave única
// `uq_tarefa_kpi_descricao` é a garantia final (camada 2).
func (s *KPIService) persistirTarefas(tx *sql.Tx, kpiID uint, novas []models.Tarefa) error {
	existentes, err := database.ListarTarefasPorKPITx(tx, kpiID)
	if err != nil {
		return fmt.Errorf("erro ao listar tarefas existentes: %w", err)
	}
	filtradas := DedupTarefas(existentes, novas)
	for i := range filtradas {
		filtradas[i].KPIID = kpiID
	}
	return database.InserirTarefasTx(tx, filtradas)
}

// instrucaoRequisitos é a orientação em PT-BR enviada ao Ollama na etapa de
// requisitos, fixando o shape JSON `requisitos_tecnicos`/`requisitos_nao_
// funcionais` e a grafia do catálogo em `categoria` (FR-003/FR-011; research
// R9). Espelho de instrucaoMetas: sem system prompt de modelo customizado,
// a instrução precisa estar no prompt — modelos de base (ex.: llama3.1:8b)
// respondem prosa e quebram o parse sem ela.
const instrucaoRequisitos = "Você é um especialista em engenharia de requisitos de software. " +
	"Gere requisitos coerentes com o objetivo e o indicador do KPI informado. " +
	"Responda SOMENTE com JSON no formato " +
	`{"requisitos_tecnicos":[...],"requisitos_nao_funcionais":[...]}` +
	", sem texto adicional. Cada requisito contém codigo (string, ex.: RT-001 " +
	"ou RNF-001), titulo, descricao, prioridade (ALTA|MEDIA|BAIXA) e " +
	"complexidade_estimada (ALTA|MEDIA|BAIXA); cada requisito não funcional " +
	"inclui ainda categoria com um dos valores do catálogo (grafia exata): " +
	"Seguranca, Desempenho, Confiabilidade, Usabilidade, Portabilidade, " +
	"Manutenibilidade, Compatibilidade. Não inclua kpi_analisado nem " +
	"metas_sugeridas na resposta."

// promptRequisitos monta o payload da etapa REQUISITO: instrução de shape
// JSON seguida do JSON do KPI (mesma estratégia de promptMetas).
func promptRequisitos(req *models.KPIRequest) (string, error) {
	b, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("erro ao serializar KPI: %w", err)
	}
	return instrucaoRequisitos + "\n\n" + string(b), nil
}

// gerarRequisitos prepara os dados e chama o Ollama na etapa de
// requisitos. O payload carrega o objetivo (snapshot do trabalho quando
// presente — FR-007) e os limites opcionais tecnico/naotecnico da etapa
// (FR-014; research R8).
func (s *KPIService) gerarRequisitos(ctx context.Context, kpi *models.KPI, t *models.TrabalhoGeracao) (*models.GeneratedRequirements, error) {
	kpiRequest := &models.KPIRequest{
		ID:        kpi.ID,
		Nome:      kpi.Nome,
		Descricao: kpi.Descricao,
		Objetivo:  kpi.Objetivo,
	}

	if kpi.Indicador != nil {
		kpiRequest.Indicador.ID = kpi.Indicador.ID
		kpiRequest.Indicador.Nome = kpi.Indicador.Nome
		kpiRequest.Indicador.UnidadeMedida = kpi.Indicador.UnidadeMedida
	}

	if t != nil {
		if t.Objetivo != nil {
			kpiRequest.Objetivo = *t.Objetivo
		}
		if t.TipoMeta != nil {
			kpiRequest.TipoMeta = *t.TipoMeta
		}
		if t.Periodicidade != nil {
			kpiRequest.Periodicidade = *t.Periodicidade
		}
		kpiRequest.Tecnico = t.Tecnico
		kpiRequest.Naotecnico = t.Naotecnico
	}

	prompt, err := promptRequisitos(kpiRequest)
	if err != nil {
		return nil, err
	}

	log.Printf("Enviando para Ollama: %s", prompt)

	// Chamar Ollama com timeout maior
	response, err := s.ollamaClient.GenerateRequirements(ctx, prompt)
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

// ---------------------------------------------------------------------------
// T032–T034 — Gerar Estrutura: enfileiramento manual (FR-015/FR-017/FR-019/
// FR-020; contracts/kpi-api.md §4; research R15/R16/R17)
// ---------------------------------------------------------------------------

// ValidarGerarEstrutura aplica as validações de entrada do Gerar Estrutura
// (contracts §4 — itens 1–4 e 6; research R16). Função pura compartilhada:
// o handler responde 400 com esta mensagem e o serviço a re-executa como
// defesa em profundidade antes de tocar o banco (T034).
func ValidarGerarEstrutura(req *models.GerarEstruturaRequest, rotaID uint) error {
	if req.ID == 0 {
		return errors.New("campo 'id' é obrigatório")
	}
	if req.ID != rotaID {
		return errors.New("id do corpo difere do id da rota")
	}

	switch req.Tipo {
	case "meta":
		if req.ResetRequisitos {
			return errors.New("campo 'resetRequisitos' não se aplica a tipo=meta")
		}
		if req.Tecnico != nil {
			return errors.New("campo 'tecnico' não se aplica a tipo=meta")
		}
		if req.Naotecnico != nil {
			return errors.New("campo 'naotecnico' não se aplica a tipo=meta")
		}
		if req.ResetMetas && (req.Objetivo == nil || *req.Objetivo == "") {
			return errors.New("informe o objetivo: obrigatório quando resetMetas=true")
		}
	case "requisito":
		if req.Objetivo != nil {
			return errors.New("campo 'objetivo' não se aplica a tipo=requisito")
		}
		if req.ResetMetas {
			return errors.New("campo 'resetMetas' não se aplica a tipo=requisito")
		}
		if req.ResetRequisitos && req.Tecnico == nil && req.Naotecnico == nil {
			return errors.New("informe ao menos uma quantidade: tecnico ou naotecnico obrigatórios quando resetRequisitos=true")
		}
	case "":
		return errors.New("campo 'tipo' é obrigatório")
	default:
		return errors.New("campo 'tipo' inválido: use 'meta' ou 'requisito'")
	}
	return nil
}

// GerarEstrutura registra manualmente UM trabalho de geração (origem MANUAL)
// na fila trabalho_geracao e devolve o acknowledgement assíncrono:
//  1. validação de entrada (defesa em profundidade — T028/T034);
//  2. carga do KPI (404 sentinela quando inexistente — research R15);
//  3. bloqueio de sequência: REQUISITO exige última META CONCLUIDO
//     (FR-009; contracts §4 validação 5 — 400);
//  4. claim por KPI (FR-017 — 409) e barreira de cooldown da etapa em
//     Falha * (FR-013 — 409);
//  5. transação única: [UPDATE kpi.objetivo quando informado — FR-020] +
//     [cópia do snapshot META] + INSERT do trabalho (research R17);
//  6. notificação best-effort ao agente após o Commit (R17).
func (s *KPIService) GerarEstrutura(req *models.GerarEstruturaRequest, rotaID uint) (*models.GerarEstruturaResponse, error) {
	if err := ValidarGerarEstrutura(req, rotaID); err != nil {
		return nil, err
	}

	kpi, err := s.db.GetKPIWithIndicador(req.ID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: %d", ErrKPINaoEncontrado, req.ID)
		}
		return nil, fmt.Errorf("erro ao carregar KPI %d: %w", req.ID, err)
	}

	// T022/US3 — janela com claim LIVRE entre o aceite da geração de
	// tarefas e a retirada do trabalho pelo agente (FR-012): o status
	// GERANDO_TAREFAS rejeita qualquer nova geração com 409.
	if kpi.Status == models.StatusGerandoTarefas {
		return nil, ErrKPIEmProcessamento
	}

	// T022/US3 — resetMetas=true com tarefas persistidas → 409
	// (FR-012; contracts/kpi-tasks-api.md §5): as tarefas são snapshot
	// imutável e a trava é derivada da própria persistência (R3). A
	// verificação ANTES do claim e da transação garante que nada é
	// alterado — metas e tarefas intactas.
	if req.Tipo == "meta" && req.ResetMetas {
		existe, err := s.db.ExisteTarefaPorKPI(req.ID)
		if err != nil {
			return nil, fmt.Errorf("erro ao verificar tarefas do KPI %d: %w", req.ID, err)
		}
		if existe {
			return nil, ErrResetBloqueadoPorTarefas
		}
	}

	tipoTrabalho := models.TrabalhoTipoMeta
	statusFalhaEtapa := models.StatusFalhaMetas
	if req.Tipo == "requisito" {
		tipoTrabalho = models.TrabalhoTipoRequisito
		statusFalhaEtapa = models.StatusFalhaRequisitos
	}

	// Bloqueio de sequência (só REQUISITO): a última etapa META precisa
	// estar CONCLUIDO — PENDENTE/EM_PROCESSAMENTO/FALHA rejeitam (FR-009).
	if tipoTrabalho == models.TrabalhoTipoRequisito {
		var statusMeta string
		err := s.db.Conn.QueryRow(
			`SELECT status FROM trabalho_geracao WHERE kpi_id = ? AND tipo = ? ORDER BY id DESC LIMIT 1`,
			req.ID, models.TrabalhoTipoMeta,
		).Scan(&statusMeta)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			// KPI legado sem fila: segue sem bloqueio.
		case err != nil:
			return nil, fmt.Errorf("erro ao verificar etapa de metas: %w", err)
		case statusMeta == models.TrabalhoPendente,
			statusMeta == models.TrabalhoEmProcessamento,
			statusMeta == models.TrabalhoFalha:
			return nil, ErrMetasPendentes
		}
	}

	// Claim por KPI (FR-017): recusa se o agente ou outra chamada estiver
	// processando o mesmo registro — 409. O aviso ao agente só sai com o
	// enqueue confirmado (sucesso), após o Release do claim.
	if !TryClaim(uint32(req.ID)) {
		return nil, ErrKPIEmProcessamento
	}
	sucesso := false
	defer func() {
		Release(uint32(req.ID))
		if sucesso {
			s.notificarAgente()
		}
	}()

	// Barreira de cooldown APENAS para o estado falho da etapa escolhida
	// (FR-013; contracts §4 — 409 com a hora elegível).
	if kpi.Status == statusFalhaEtapa {
		ultima := dataOuZero(kpi.DataUltimaTentativa)
		if !Elegivel(kpi.Status, kpi.TentativasFalha, ultima, time.Now()) {
			return nil, NovoCooldownAtivo(ultima.Add(Cooldown(kpi.TentativasFalha)))
		}
	}

	// Transação única (research R17): objetivo + trabalho juntos — rollback
	// total em qualquer falha (Constituição V).
	tx, err := s.db.Conn.Begin()
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação: %w", err)
	}

	if req.Tipo == "meta" && req.Objetivo != nil {
		if _, err := tx.Exec(`UPDATE kpi SET objetivo = ? WHERE id = ?`,
			*req.Objetivo, req.ID); err != nil {
			tx.Rollback()
			return nil, fmt.Errorf("erro ao atualizar objetivo: %w", err)
		}
	}

	trabalho := &models.TrabalhoGeracao{
		KPIID:           req.ID,
		Tipo:            tipoTrabalho,
		Origem:          models.TrabalhoOrigemManual,
		Reset:           req.ResetMetas || req.ResetRequisitos,
		Status:          models.TrabalhoPendente,
		TentativasFalha: 0,
	}
	if tipoTrabalho == models.TrabalhoTipoMeta {
		// FR-020: ausente ⇒ snapshot copia o valor GRAVADO; informado ⇒
		// valor novo (já atualizado acima na mesma transação).
		objetivo := kpi.Objetivo
		if req.Objetivo != nil {
			objetivo = *req.Objetivo
		}
		trabalho.Objetivo = &objetivo
		// Inputs da etapa META (FR-007): reusa o snapshot do último
		// trabalho META do KPI — a tabela kpi não guarda mais esses campos.
		var tipoMeta, periodicidade sql.NullString
		err := tx.QueryRow(
			`SELECT tipo_meta, periodicidade FROM trabalho_geracao WHERE kpi_id = ? AND tipo = ? ORDER BY id DESC LIMIT 1`,
			req.ID, models.TrabalhoTipoMeta,
		).Scan(&tipoMeta, &periodicidade)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			tx.Rollback()
			return nil, fmt.Errorf("erro ao copiar snapshot da etapa de metas: %w", err)
		}
		if tipoMeta.Valid {
			trabalho.TipoMeta = &tipoMeta.String
		}
		if periodicidade.Valid {
			trabalho.Periodicidade = &periodicidade.String
		}
	} else {
		trabalho.Tecnico = req.Tecnico
		trabalho.Naotecnico = req.Naotecnico
	}

	trabalhoID, err := database.InserirTrabalhoTx(tx, trabalho)
	if err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("erro ao enfileirar trabalho de geração: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("erro ao commitar transação: %w", err)
	}

	sucesso = true
	log.Printf("Trabalho de geração manual registrado: KPI %d tipo %s trabalho %d",
		req.ID, req.Tipo, trabalhoID)
	return &models.GerarEstruturaResponse{
		Success:    true,
		Message:    "Trabalho de geração registrado com sucesso",
		TrabalhoID: trabalhoID,
		KPIID:      req.ID,
		Tipo:       req.Tipo,
		Status:     models.TrabalhoPendente,
	}, nil
}

// GerarTarefas aceita a geração manual de tarefas de UM KPI (FR-001..FR-004;
// contracts/kpi-tasks-api.md §3): sem corpo de requisição — apenas o id da
// rota. Pré-condições na ordem do research R6 (404 → sem metas → trava →
// em andamento → cooldown), mensagens PT-BR próprias para cada 409.
// Sucesso = transação única: projeção `GERANDO_TAREFAS` + enfileiramento do
// trabalho TAREFA (origem MANUAL) → Commit → notificação best-effort ao
// agente. O Ollama NUNCA é chamado aqui (FR-004).
func (s *KPIService) GerarTarefas(rotaID uint) (*models.GerarTarefasResponse, error) {
	kpi, err := s.db.GetKPIWithIndicador(rotaID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: %d", ErrKPINaoEncontrado, rotaID)
		}
		return nil, fmt.Errorf("erro ao carregar KPI %d: %w", rotaID, err)
	}

	// R6 passo 2 — sem metas: pipeline incompleto bloqueia ANTES de qualquer
	// outra checagem (FR-002; equivalente a lista vazia).
	switch kpi.Status {
	case models.StatusCriado, models.StatusGerandoMetas, models.StatusFalhaMetas:
		return nil, ErrSemMetasParaTarefas
	}

	// R6 passo 3 — trava única derivada da própria persistência (FR-009):
	// ≥1 tarefa gravada rejeita a rechamada.
	existe, err := s.db.ExisteTarefaPorKPI(rotaID)
	if err != nil {
		return nil, fmt.Errorf("erro ao verificar tarefas do KPI %d: %w", rotaID, err)
	}
	if existe {
		return nil, ErrTarefasJaGeradas
	}

	// R6 passo 4 — em andamento por STATUS (janela entre o aceite e a
	// retirada do trabalho pelo agente — FR-012) ou por CLAIM ocupado
	// (agente/outra chamada — FR-017).
	if kpi.Status == models.StatusGerandoTarefas {
		return nil, ErrKPIEmProcessamento
	}
	if !TryClaim(uint32(rotaID)) {
		return nil, ErrKPIEmProcessamento
	}
	sucesso := false
	defer func() {
		Release(uint32(rotaID))
		if sucesso {
			s.notificarAgente()
		}
	}()

	// R6 passo 5 — cooldown APENAS da própria etapa TAREFA (FR-013; §5):
	// cooldown de META/REQUISITO não gera 409 neste endpoint.
	cooldown, err := s.cooldownTarefaAtivo(rotaID)
	if err != nil {
		return nil, err
	}
	if cooldown != nil {
		return nil, cooldown
	}

	// Transação única (FR-003/FR-004): status + enqueue juntos — rollback
	// total em qualquer falha (Constituição V).
	tx, err := s.db.Conn.Begin()
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação: %w", err)
	}
	if _, err := tx.Exec(`UPDATE kpi SET status = ? WHERE id = ?`,
		models.StatusGerandoTarefas, rotaID); err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("erro ao projetar status da etapa de tarefas: %w", err)
	}
	trabalhoID, err := database.InserirTrabalhoTx(tx, &models.TrabalhoGeracao{
		KPIID:           rotaID,
		Tipo:            models.TrabalhoTipoTarefa,
		Origem:          models.TrabalhoOrigemManual,
		Reset:           false,
		Status:          models.TrabalhoPendente,
		TentativasFalha: 0,
	})
	if err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("erro ao enfileirar trabalho de tarefas: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("erro ao commitar transação: %w", err)
	}

	sucesso = true
	log.Printf("Trabalho de tarefas registrado: KPI %d trabalho %d", rotaID, trabalhoID)
	return &models.GerarTarefasResponse{
		Success:    true,
		Message:    "Geração de tarefas registrada com sucesso",
		TrabalhoID: trabalhoID,
		KPIID:      rotaID,
		Status:     models.StatusGerandoTarefas,
	}, nil
}

// cooldownTarefaAtivo devolve `cooldown` (erro tipado de 409) quando a
// ÚLTIMA etapa TAREFA do KPI está em FALHA aguardando retentativa (FR-013;
// R6 passo 5); nil quando não há etapa ou a janela já venceu. `err` cobre
// falha de driver (RN-14 — propagada, nunca silenciosa).
func (s *KPIService) cooldownTarefaAtivo(kpiID uint) (cooldown error, err error) {
	var statusTarefa string
	var tentativas uint
	var ultima *time.Time
	err = s.db.Conn.QueryRow(
		`SELECT status, tentativas_falha, data_ultima_tentativa
		 FROM trabalho_geracao
		 WHERE kpi_id = ? AND tipo = ?
		 ORDER BY id DESC LIMIT 1`,
		kpiID, models.TrabalhoTipoTarefa,
	).Scan(&statusTarefa, &tentativas, &ultima)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		// primeira geração do KPI: sem barreira de cooldown
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("erro ao verificar etapa de tarefas: %w", err)
	}
	if statusTarefa != models.TrabalhoFalha {
		return nil, nil
	}
	trabalho := &models.TrabalhoGeracao{
		Tipo:                models.TrabalhoTipoTarefa,
		Status:              models.TrabalhoFalha,
		TentativasFalha:     tentativas,
		DataUltimaTentativa: ultima,
	}
	if !ElegivelTrabalho(trabalho, time.Now(), nil) {
		return NovoCooldownAtivo(dataOuZero(ultima).Add(Cooldown(tentativas))), nil
	}
	return nil, nil
}

// GetKPIWithMetas busca KPI e suas metas
func (s *KPIService) GetKPIWithMetas(kpiID uint) (*models.KPI, []models.Meta, error) {
	return s.db.GetKPIByID(kpiID)
}

// GetRequisitosByKPI retorna o conjunto vigente de requisitos do KPI
// reconstruído a partir do banco (SC-009): tipo_requisito textual
// 'TECNICO' | 'NAO_FUNCIONAL' (FR-003), categoria como valor de domínio
// (FR-011). Retorna nil quando o KPI nunca foi processado — o campo
// requisitos_gerados fica omitido (T046).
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
		switch linha.TipoRequisito {
		case models.TipoReqTecnico:
			reqs.RequisitosTecnicos = append(reqs.RequisitosTecnicos, models.RequisitoTecnico{
				Codigo:               linha.Codigo,
				Titulo:               linha.Titulo,
				Descricao:            linha.Descricao,
				Prioridade:           linha.Prioridade,
				ComplexidadeEstimada: linha.ComplexidadeEstimada,
			})
		case models.TipoReqNaoFuncional:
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

// GetTarefasByKPI devolve as tarefas persistidas do KPI em ordem de
// inserção (id crescente — FR-011; contracts/kpi-tasks-api.md §4), como
// `[]models.TaskResponse` pronto para o campo `tarefas`. Retorna nil
// quando o KPI nunca gerou tarefas (omitempty — campo omitido).
func (s *KPIService) GetTarefasByKPI(kpiID uint) ([]models.TaskResponse, error) {
	tarefas, err := s.db.ListarTarefasPorKPI(kpiID)
	if err != nil {
		return nil, fmt.Errorf("erro ao buscar tarefas do KPI %d: %w", kpiID, err)
	}
	if len(tarefas) == 0 {
		return nil, nil
	}
	resp := make([]models.TaskResponse, 0, len(tarefas))
	for _, t := range tarefas {
		resp = append(resp, models.TaskResponse{
			ID:          t.ID,
			Titulo:      t.Titulo,
			Descricao:   t.Descricao,
			DataCriacao: t.DataCriacao,
		})
	}
	return resp, nil
}

// GetAllKPIs busca todos os KPIs ativos
func (s *KPIService) GetAllKPIs() ([]models.KPIResponse, error) {
	query := `
        SELECT id, nome, descricao, objetivo, indicador_id,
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
			&kpi.ID, &kpi.Nome, &kpi.Descricao, &kpi.Objetivo, &kpi.IndicadorID,
			&kpi.CreatedAt,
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
