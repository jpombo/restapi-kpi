package ollama

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// Contrato de envio de dados e tratativa de erros (FR-003, contrato §6)
// ---------------------------------------------------------------------------

func TestGenerateRequirements_ContratoRequest(t *testing.T) {
	var got GenerateRequest
	var gotPath, gotMethod, gotContentType string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotContentType = r.Header.Get("Content-Type")
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("corpo da requisição não é JSON válido: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"response":"resposta ok"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "llama3")
	out, err := client.GenerateRequirements(context.Background(), `{"id":1}`)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if out != "resposta ok" {
		t.Errorf("resposta divergente: %q", out)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("método esperado POST, obteve %s", gotMethod)
	}
	if gotPath != "/api/generate" {
		t.Errorf("path esperado /api/generate, obteve %s", gotPath)
	}
	if gotContentType != "application/json" {
		t.Errorf("Content-Type esperado application/json, obteve %s", gotContentType)
	}
	// contrato: payload de envio deve casar com o esperado
	if got.Model != "llama3" {
		t.Errorf("model esperado 'llama3', obteve %q", got.Model)
	}
	if got.Prompt != `{"id":1}` {
		t.Errorf("prompt deveria ser o KPI JSON, obteve %q", got.Prompt)
	}
	if got.Stream != false {
		t.Errorf("stream deveria ser false na versão síncrona, obteve %v", got.Stream)
	}
	if got.Temperature != 0.3 {
		t.Errorf("temperature esperada 0.3, obteve %v", got.Temperature)
	}
}

func TestGenerateRequirements_StatusErro(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":"modelo não encontrado"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "llama3")
	_, err := client.GenerateRequirements(context.Background(), "{}")
	if err == nil {
		t.Fatal("esperava erro para status 500")
	}
	// condicional de tratativa: mensagem cita o status HTTP
	if !strings.Contains(err.Error(), "status 500") {
		t.Errorf("erro deveria citar 'status 500', obteve: %v", err)
	}
}

func TestGenerateRequirements_RespostaMalformada(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`isso não é json`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "llama3")
	_, err := client.GenerateRequirements(context.Background(), "{}")
	if err == nil {
		t.Fatal("esperava erro de decodificação")
	}
	if !strings.Contains(err.Error(), "erro ao decodificar resposta") {
		t.Errorf("mensagem de erro inesperada: %v", err)
	}
}

func TestGenerateRequirements_ServidorIndisponivel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close() // servidor cai antes da chamada

	client := NewClient(url, "llama3")
	_, err := client.GenerateRequirements(context.Background(), "{}")
	if err == nil {
		t.Fatal("esperava erro de conexão")
	}
	if !strings.Contains(err.Error(), "erro ao chamar Ollama") {
		t.Errorf("mensagem de erro inesperada: %v", err)
	}
}

func TestGenerateRequirements_Timeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		w.Write([]byte(`{"response":"tarde demais"}`))
	}))
	defer srv.Close()

	// seam de fronteira: HTTPClient com timeout curto é fakeável
	client := &Client{
		BaseURL:   srv.URL,
		ModelName: "llama3",
		HTTPClient: &http.Client{
			Timeout: 50 * time.Millisecond,
		},
	}

	start := time.Now()
	_, err := client.GenerateRequirements(context.Background(), "{}")
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("esperava erro de timeout")
	}
	if !strings.Contains(err.Error(), "erro ao chamar Ollama") {
		t.Errorf("mensagem de erro inesperada: %v", err)
	}
	if elapsed > 250*time.Millisecond {
		t.Errorf("timeout não foi respeitado: levou %v", elapsed)
	}
}

// ---------------------------------------------------------------------------
// Variantes de streaming
// ---------------------------------------------------------------------------

func TestGenerateRequirementsStream_Sucesso(t *testing.T) {
	var got GenerateRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &got)
		w.Header().Set("Content-Type", "application/x-ndjson")
		io.WriteString(w, `{"response":"parcial ","done":false}`+"\n")
		io.WriteString(w, `{"response":"final","done":true}`+"\n")
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "llama3")
	out, err := client.GenerateRequirementsStream("{}")
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if out != "parcial final" {
		t.Errorf("concatenação do stream divergente: %q", out)
	}
	if got.Stream != true {
		t.Errorf("stream deveria ser true na variante stream, obteve %v", got.Stream)
	}
}

func TestGenerateRequirementsStream_RespostaMalformada(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`isso não é json`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "llama3")
	_, err := client.GenerateRequirementsStream("{}")
	if err == nil {
		t.Fatal("esperava erro de decodificação do stream")
	}
	if !strings.Contains(err.Error(), "erro ao decodificar stream") {
		t.Errorf("mensagem de erro inesperada: %v", err)
	}
}

func TestGenerateRequirementsStream_StatusErro(t *testing.T) {
	// BL-0003 (corrigido): status ≠ 200 no fluxo de stream vira erro
	// informando status e corpo, como na versão síncrona (contrato §6).
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":"modelo não encontrado"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "llama3")
	out, err := client.GenerateRequirementsStream("{}")
	if err == nil {
		t.Fatal("esperava erro para status 500 no stream")
	}
	if !strings.Contains(err.Error(), "status 500") {
		t.Errorf("erro deveria citar 'status 500', obteve: %v", err)
	}
	if !strings.Contains(err.Error(), "modelo não encontrado") {
		t.Errorf("erro deveria citar o corpo da resposta, obteve: %v", err)
	}
	if out != "" {
		t.Errorf("esperava resposta vazia em caso de erro, obteve %q", out)
	}
}

func TestGenerateRequirementsWithProgress_StatusErro(t *testing.T) {
	// BL-0003 (corrigido): mesma checagem de status na variante com progresso.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		w.Write([]byte(`{"error":"upstream indisponível"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "llama3")
	out, err := client.GenerateRequirementsWithProgress("{}")
	if err == nil {
		t.Fatal("esperava erro para status 502 no fluxo com progresso")
	}
	if !strings.Contains(err.Error(), "status 502") {
		t.Errorf("erro deveria citar 'status 502', obteve: %v", err)
	}
	if out != "" {
		t.Errorf("esperava resposta vazia em caso de erro, obteve %q", out)
	}
}

// BL-0015 (corrigido): falha de transporte embrulhada com o mesmo prefixo
// das demais variantes ("erro ao chamar Ollama").
func TestGenerateRequirementsWithProgress_ErroTransporteComContexto(t *testing.T) {
	// servidor fechado antes da chamada → dial falha
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()

	client := NewClient(url, "llama3")
	_, err := client.GenerateRequirementsWithProgress("{}")
	if err == nil {
		t.Fatal("esperava erro de transporte")
	}
	if !strings.Contains(err.Error(), "erro ao chamar Ollama") {
		t.Errorf("erro deveria ter prefixo 'erro ao chamar Ollama', obteve: %v", err)
	}
}

func TestGenerateRequirementsWithProgress_Sucesso(t *testing.T) {
	var got GenerateRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &got)
		io.WriteString(w, `{"response":"a","done":false}`+"\n")
		io.WriteString(w, `{"response":"b","done":false}`+"\n")
		io.WriteString(w, `{"response":"c","done":true}`+"\n")
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "llama3")
	out, err := client.GenerateRequirementsWithProgress("{}")
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if out != "abc" {
		t.Errorf("concatenação do stream divergente: %q", out)
	}
	if got.Stream != true {
		t.Errorf("stream deveria ser true, obteve %v", got.Stream)
	}
}

// ---------------------------------------------------------------------------
// Construtores
// ---------------------------------------------------------------------------

func TestNewClient_TimeoutPadrao(t *testing.T) {
	client := NewClient("http://localhost:11434", "llama3")
	if client.HTTPClient.Timeout != 300*time.Second {
		t.Errorf("timeout padrão esperado 300s, obteve %v", client.HTTPClient.Timeout)
	}
	if client.BaseURL != "http://localhost:11434" || client.ModelName != "llama3" {
		t.Errorf("campos do client divergentes: %+v", client)
	}
}

func TestNewClientWithTimeout(t *testing.T) {
	client := NewClientWithTimeout("http://localhost:11434", "llama3", 5)
	if client.HTTPClient.Timeout != 5*time.Second {
		t.Errorf("timeout esperado 5s, obteve %v", client.HTTPClient.Timeout)
	}
}

// T023 — cancelamento do context aborta a request prontamente (research R6).
func TestGenerateRequirements_CancelamentoContexto(t *testing.T) {
	recebido := make(chan struct{})
	liberar := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(recebido)
		// Segura o handler até o teste concluir; o aborto é do lado do
		// cliente (context cancelado) — não depende do detection server-side.
		select {
		case <-r.Context().Done():
		case <-liberar:
		}
	}))
	defer srv.Close()
	defer close(liberar) // roda antes de srv.Close (LIFO) — evita pendurar

	client := NewClient(srv.URL, "modelo-teste")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		_, err := client.GenerateRequirements(ctx, `{"id":1}`)
		done <- err
	}()

	select {
	case <-recebido:
	case <-time.After(2 * time.Second):
		t.Fatal("servidor não recebeu a request")
	}
	cancel()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("esperava erro após cancelar o context")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancelamento não abortou a request (hang)")
	}
}

// ---------------------------------------------------------------------------
// T018 — US1: GenerateGoals com o mesmo contrato de cancelamento/timeout
// (research R7; Constituição V)
// ---------------------------------------------------------------------------

func TestGenerateGoals_CancelamentoContexto(t *testing.T) {
	recebido := make(chan struct{})
	liberar := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(recebido)
		select {
		case <-r.Context().Done():
		case <-liberar:
		}
	}))
	defer srv.Close()
	defer close(liberar)

	client := NewClient(srv.URL, "modelo-teste")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		_, err := client.GenerateGoals(ctx, `{"objetivo":"reduzir falhas"}`)
		done <- err
	}()

	select {
	case <-recebido:
	case <-time.After(2 * time.Second):
		t.Fatal("servidor não recebeu a request de GenerateGoals")
	}
	cancel()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("esperava erro após cancelar o context")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancelamento não abortou GenerateGoals (hang)")
	}
}

// TestGenerateGoals_TimeoutCliente: GenerateGoals respeita o timeout do
// HTTPClient — em produção alimentado por OLLAMA_TIMEOUT via
// NewClientWithTimeout (config, research R7).
func TestGenerateGoals_TimeoutCliente(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		w.Write([]byte(`{"response":"tarde demais"}`))
	}))
	defer srv.Close()

	client := &Client{
		BaseURL:   srv.URL,
		ModelName: "llama3",
		HTTPClient: &http.Client{
			Timeout: 50 * time.Millisecond,
		},
	}

	start := time.Now()
	_, err := client.GenerateGoals(context.Background(), "{}")
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("esperava erro de timeout")
	}
	if !strings.Contains(err.Error(), "erro ao chamar Ollama") {
		t.Errorf("mensagem de erro inesperada: %v", err)
	}
	if elapsed > 250*time.Millisecond {
		t.Errorf("timeout do cliente não foi respeitado: levou %v", elapsed)
	}
}

// Contrato de envio de GenerateGoals: mesmo builder de request da geração
// (api/generate, Temperature 0.3, Stream false — research R7).
func TestGenerateGoals_ContratoRequest(t *testing.T) {
	var got GenerateRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/generate" {
			t.Errorf("path esperado /api/generate, obteve %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("corpo da requisição não é JSON válido: %v", err)
		}
		w.Write([]byte(`{"response":"{\"metas_sugeridas\":[]}"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "llama3")
	out, err := client.GenerateGoals(context.Background(), `{"objetivo":"reduzir falhas"}`)
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if out != `{"metas_sugeridas":[]}` {
		t.Errorf("resposta divergente: %q", out)
	}
	if got.Model != "llama3" || got.Prompt != `{"objetivo":"reduzir falhas"}` {
		t.Errorf("payload divergente: %+v", got)
	}
	if got.Stream != false || got.Temperature != 0.3 {
		t.Errorf("builder divergente: stream=%v temperature=%v", got.Stream, got.Temperature)
	}
}

// ---------------------------------------------------------------------------
// T011 — US1: GenerateTasks (feature 006; research R1)
// ---------------------------------------------------------------------------

// GenerateTasks reusa o builder/transporte das demais etapas e devolve o
// texto cru da resposta — a validação do JSON de tarefas é do serviço
// (FR-005/FR-006; contracts §6).
func TestGenerateTasks_ContratoRequestEDevolveRespostaCrua(t *testing.T) {
	var got GenerateRequest
	var gotPath, gotContentType string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotContentType = r.Header.Get("Content-Type")
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("corpo da requisição não é JSON válido: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"response":"{\"tarefas\":[{\"titulo\":\"T\",\"descricao\":\"D\"}]}"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "llama3")
	out, err := client.GenerateTasks(context.Background(),
		"Metas:\n1. **2026-01**: Reduzir falhas")
	if err != nil {
		t.Fatalf("esperava sucesso, obteve erro: %v", err)
	}
	if gotPath != "/api/generate" {
		t.Errorf("path esperado /api/generate, obteve %s", gotPath)
	}
	if gotContentType != "application/json" {
		t.Errorf("Content-Type esperado application/json, obteve %s", gotContentType)
	}
	if got.Model != "llama3" {
		t.Errorf("model esperado 'llama3', obteve %q", got.Model)
	}
	if got.Stream != false {
		t.Errorf("stream deveria ser false (versão síncrona), obteve %v", got.Stream)
	}
	if got.Temperature != 0.3 {
		t.Errorf("temperature esperada 0.3, obteve %v", got.Temperature)
	}
	// O prompt do serviço (lista numerada de metas) precisa chegar intacto.
	if !strings.Contains(got.Prompt, "1. **2026-01**: Reduzir falhas") {
		t.Errorf("prompt perdido no envio: %q", got.Prompt)
	}
	// O payload JSON de tarefas volta cru para o parse estrito do serviço.
	if !strings.Contains(out, `"tarefas"`) {
		t.Errorf("resposta deveria preservar o JSON de tarefas, obteve %q", out)
	}
}

func TestGenerateTasks_UsaTimeoutDoBuilder(t *testing.T) {
	// OLLAMA_TIMEOUT entra por NewClientWithTimeout (config) e vale para a
	// geração de tarefas — Constituição V (nunca chamada sem timeout).
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(3 * time.Second)
		w.Write([]byte(`{"response":"{\"tarefas\":[]}"}`))
	}))
	defer srv.Close()

	client := NewClientWithTimeout(srv.URL, "llama3", 1)
	if client.HTTPClient.Timeout != time.Second {
		t.Fatalf("timeout do builder divergente: %v", client.HTTPClient.Timeout)
	}
	if _, err := client.GenerateTasks(context.Background(), "{}"); err == nil {
		t.Fatal("esperava erro de timeout")
	} else if !strings.Contains(err.Error(), "Client.Timeout") &&
		!strings.Contains(err.Error(), "context deadline exceeded") {
		t.Errorf("erro deveria citar timeout, obteve: %v", err)
	}
}

func TestGenerateTasks_CancelamentoContexto(t *testing.T) {
	recebido := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(recebido)
		time.Sleep(2 * time.Second)
		w.Write([]byte(`{"response":"tarde"}`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-recebido
		cancel()
	}()

	client := NewClient(srv.URL, "llama3")
	if _, err := client.GenerateTasks(ctx, "{}"); err == nil {
		t.Fatal("esperava erro após cancelamento do contexto")
	}
}

func TestGenerateTasks_ErroTransporte(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close() // servidor cai antes da chamada

	client := NewClient(url, "llama3")
	_, err := client.GenerateTasks(context.Background(), "{}")
	if err == nil {
		t.Fatal("esperava erro de conexão")
	}
	if !strings.Contains(err.Error(), "erro ao chamar Ollama") {
		t.Errorf("mensagem de erro inesperada: %v", err)
	}
}

func TestGenerateTasks_StatusErro(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":"modelo não encontrado"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "llama3")
	_, err := client.GenerateTasks(context.Background(), "{}")
	if err == nil {
		t.Fatal("esperava erro para status 500")
	}
	if !strings.Contains(err.Error(), "status 500") {
		t.Errorf("erro deveria citar 'status 500', obteve: %v", err)
	}
}
