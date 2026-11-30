package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
)

type Client struct {
	BaseURL    string
	ModelName  string
	HTTPClient *http.Client
}

type GenerateRequest struct {
	Model       string  `json:"model"`
	Prompt      string  `json:"prompt"`
	Stream      bool    `json:"stream"`
	Temperature float64 `json:"temperature"`
}

type GenerateResponse struct {
	Response string `json:"response"`
}

func NewClient(baseURL, modelName string) *Client {
	return &Client{
		BaseURL:   baseURL,
		ModelName: modelName,
		// AUMENTAR TIMEOUT PARA 5 MINUTOS (300 segundos)
		HTTPClient: &http.Client{
			Timeout: 300 * time.Second, // 5 minutos
			Transport: &http.Transport{
				MaxIdleConns:        100,
				MaxIdleConnsPerHost: 10,
				IdleConnTimeout:     90 * time.Second,
			},
		},
	}
}

// Versão com timeout configurável
func NewClientWithTimeout(baseURL, modelName string, timeoutSeconds int) *Client {
	return &Client{
		BaseURL:   baseURL,
		ModelName: modelName,
		HTTPClient: &http.Client{
			Timeout: time.Duration(timeoutSeconds) * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        100,
				MaxIdleConnsPerHost: 10,
				IdleConnTimeout:     90 * time.Second,
			},
		},
	}
}

// gerar envia o prompt ao Ollama via POST /api/generate usando o builder
// compartilhado (Temperature 0.3, Stream false) e respeita o context do
// chamador: cancelar/encerrar o contexto aborta a request em voo
// prontamente (research R6/R7 — graceful shutdown da US3).
func (c *Client) gerar(ctx context.Context, prompt string) (string, error) {
	url := fmt.Sprintf("%s/api/generate", c.BaseURL)

	reqBody := GenerateRequest{
		Model:       c.ModelName,
		Prompt:      prompt,
		Stream:      false,
		Temperature: 0.3,
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("erro ao serializar request: %w", err)
	}

	fmt.Printf("Enviando requisição para Ollama (timeout: %v)...\n", c.HTTPClient.Timeout)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBuffer(jsonBody))
	if err != nil {
		return "", fmt.Errorf("erro ao montar request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("erro ao chamar Ollama: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("Ollama retornou status %d: %s", resp.StatusCode, string(body))
	}

	var ollamaResp GenerateResponse
	if err := json.NewDecoder(resp.Body).Decode(&ollamaResp); err != nil {
		return "", fmt.Errorf("erro ao decodificar resposta: %w", err)
	}

	return ollamaResp.Response, nil
}

// GenerateRequirements chama o Ollama respeitando o context do chamador
// (research R6).
func (c *Client) GenerateRequirements(ctx context.Context, kpiJSON string) (string, error) {
	return c.gerar(ctx, kpiJSON)
}

// GenerateGoals gera as metas de um KPI a partir do prompt montado pelo
// serviço (FR-006; research R7) — mesmo contrato de context/timeout da
// geração de requisitos (OLLAMA_TIMEOUT via NewClientWithTimeout).
func (c *Client) GenerateGoals(ctx context.Context, prompt string) (string, error) {
	return c.gerar(ctx, prompt)
}

// GenerateTasks gera as sugestões de tarefas a partir do prompt de metas
// montado pelo serviço (FR-005; research R1) — reusa o builder/transporte
// compartilhado (Temperature 0.3, Stream false, timeout OLLAMA_TIMEOUT) e
// devolve o texto CRU: o parse estrito do JSON `{"tarefas":[...]}` é
// responsabilidade do serviço (contracts §6).
func (c *Client) GenerateTasks(ctx context.Context, prompt string) (string, error) {
	return c.gerar(ctx, prompt)
}

// Versão com streaming (recomendado para respostas longas)
func (c *Client) GenerateRequirementsStream(kpiJSON string) (string, error) {
	url := fmt.Sprintf("%s/api/generate", c.BaseURL)

	reqBody := GenerateRequest{
		Model:       c.ModelName,
		Prompt:      kpiJSON,
		Stream:      true, // Habilita streaming
		Temperature: 0.3,
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("erro ao serializar request: %w", err)
	}

	resp, err := c.HTTPClient.Post(url, "application/json", bytes.NewBuffer(jsonBody))
	if err != nil {
		return "", fmt.Errorf("erro ao chamar Ollama: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("Ollama retornou status %d: %s", resp.StatusCode, string(body))
	}

	var fullResponse string
	decoder := json.NewDecoder(resp.Body)

	for decoder.More() {
		var streamResp struct {
			Response string `json:"response"`
			Done     bool   `json:"done"`
		}

		if err := decoder.Decode(&streamResp); err != nil {
			return "", fmt.Errorf("erro ao decodificar stream: %w", err)
		}

		fullResponse += streamResp.Response

		if streamResp.Done {
			break
		}
	}

	return fullResponse, nil
}

// ollama/client.go - Adicionar logs detalhados
func (c *Client) GenerateRequirementsWithProgress(kpiJSON string) (string, error) {
	url := fmt.Sprintf("%s/api/generate", c.BaseURL)

	reqBody := GenerateRequest{
		Model:       c.ModelName,
		Prompt:      kpiJSON,
		Stream:      true, // Usar streaming para ver progresso
		Temperature: 0.3,
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	startTime := time.Now()
	log.Printf("[Ollama] Iniciando requisição para modelo: %s", c.ModelName)

	resp, err := c.HTTPClient.Post(url, "application/json", bytes.NewBuffer(jsonBody))
	if err != nil {
		log.Printf("[Ollama] Erro após %v: %v", time.Since(startTime), err)
		// BL-0015: prefixo reconhecível igual às demais variantes.
		return "", fmt.Errorf("erro ao chamar Ollama: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		log.Printf("[Ollama] Falha com status %d após %v", resp.StatusCode, time.Since(startTime))
		return "", fmt.Errorf("Ollama retornou status %d: %s", resp.StatusCode, string(body))
	}

	log.Printf("[Ollama] Conectado, processando resposta...")

	var fullResponse string
	var chunkCount int
	decoder := json.NewDecoder(resp.Body)

	for decoder.More() {
		var streamResp struct {
			Response string `json:"response"`
			Done     bool   `json:"done"`
		}

		if err := decoder.Decode(&streamResp); err != nil {
			return "", fmt.Errorf("erro ao decodificar: %w", err)
		}

		fullResponse += streamResp.Response
		chunkCount++

		if chunkCount%10 == 0 {
			log.Printf("[Ollama] Recebidos %d chunks até agora...", chunkCount)
		}

		if streamResp.Done {
			break
		}
	}

	log.Printf("[Ollama] Concluído em %v, recebidos %d bytes", time.Since(startTime), len(fullResponse))

	return fullResponse, nil
}
