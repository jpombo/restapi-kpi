package config

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// captureLog redireciona a saída do log global para asserções de observabilidade.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	return &buf
}

// unsetEnv remove variáveis do processo e restaura ao final do teste
// (t.Setenv só atribui, não remove — é preciso para testar o fallback).
func unsetEnv(t *testing.T, keys ...string) {
	t.Helper()
	for _, k := range keys {
		prev, existed := os.LookupEnv(k)
		if err := os.Unsetenv(k); err != nil {
			t.Fatalf("falha ao remover %s: %v", k, err)
		}
		k, prev, existed := k, prev, existed
		t.Cleanup(func() {
			if existed {
				_ = os.Setenv(k, prev)
			} else {
				_ = os.Unsetenv(k)
			}
		})
	}
}

// chdirExec roda o teste a partir de dir e restaura o diretório original.
func chdirExec(t *testing.T, dir string) {
	t.Helper()
	prev, err := os.Getwd()
	if err != nil {
		t.Fatalf("falha ao obter diretório atual: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("falha ao entrar em %s: %v", dir, err)
	}
	t.Cleanup(func() { _ = os.Chdir(prev) })
}

// writeEnvFile cria um arquivo (com diretórios) no sandbox do teste.
func writeEnvFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("falha ao criar diretório: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("falha ao escrever %s: %v", path, err)
	}
}

// ---------------------------------------------------------------------------
// BL-0006 — senha fora do log
// ---------------------------------------------------------------------------

// BL-0006 (corrigido): a senha do banco (DB_LOCAL) não pode aparecer no log
// de inicialização — credencial vazada para stdout/arquivos de log.
func TestLoadConfig_NaoExpoeSenhaEmLog(t *testing.T) {
	const senha = "s3nh4-s3cr3t4"
	t.Setenv("DB_LOCAL", senha)

	logs := captureLog(t)

	cfg := LoadConfig()

	if cfg.DBPassword != senha {
		t.Errorf("senha não carregada da variável DB_LOCAL: %q", cfg.DBPassword)
	}
	if strings.Contains(logs.String(), senha) {
		t.Errorf("senha vazada no log de inicialização: %q", logs.String())
	}
}

// ---------------------------------------------------------------------------
// BL-0016 — OLLAMA_MODEL versionado em scripts/ollama.env
// ---------------------------------------------------------------------------

// BL-0016 (corrigido): sem .env, o nome do modelo vem do arquivo versionado.
func TestLoadConfig_FallbackModelVersionado(t *testing.T) {
	unsetEnv(t, "OLLAMA_MODEL")
	captureLog(t)

	dir := t.TempDir() // limpeza registrada antes do chdir (LIFO)
	writeEnvFile(t, filepath.Join(dir, "scripts", "ollama.env"),
		"OLLAMA_MODEL=kpi-requirement-generator\n")
	chdirExec(t, dir)

	cfg := LoadConfig()

	if cfg.OllamaModel != "kpi-requirement-generator" {
		t.Errorf("fallback scripts/ollama.env não aplicado, obteve %q", cfg.OllamaModel)
	}
}

// BL-0016: o .env (quando válido) tem precedência sobre o fallback versionado.
func TestLoadConfig_PrecedenciaEnvSobreFallback(t *testing.T) {
	unsetEnv(t, "OLLAMA_MODEL")
	captureLog(t)

	dir := t.TempDir()
	writeEnvFile(t, filepath.Join(dir, ".env"), "OLLAMA_MODEL=model-do-env\n")
	writeEnvFile(t, filepath.Join(dir, "scripts", "ollama.env"),
		"OLLAMA_MODEL=model-versionado\n")
	chdirExec(t, dir)

	cfg := LoadConfig()

	if cfg.OllamaModel != "model-do-env" {
		t.Errorf(".env deveria prevalecer, obteve %q", cfg.OllamaModel)
	}
}

// BL-0016: variável de processo tem precedência sobre .env e fallback.
func TestLoadConfig_PrecedenciaProcessoSobreArquivos(t *testing.T) {
	t.Setenv("OLLAMA_MODEL", "model-do-processo")
	captureLog(t)

	dir := t.TempDir()
	writeEnvFile(t, filepath.Join(dir, ".env"), "OLLAMA_MODEL=model-do-env\n")
	writeEnvFile(t, filepath.Join(dir, "scripts", "ollama.env"),
		"OLLAMA_MODEL=model-versionado\n")
	chdirExec(t, dir)

	cfg := LoadConfig()

	if cfg.OllamaModel != "model-do-processo" {
		t.Errorf("variável de processo deveria prevalecer, obteve %q", cfg.OllamaModel)
	}
}

// BL-0016: .env presente mas com conteúdo inválido não derruba a carga nem
// vaza meio arquivo — o fallback versionado assume e o log não mente.
func TestLoadConfig_EnvInvalidoUsaFallback(t *testing.T) {
	casos := []struct {
		nome     string
		conteudo string
	}{
		{"chave com caractere inválido", "OLLAMA_URL=http://ignorada:1234\nOLLAMA-MODEL=invalido\n"},
		{"valor com aspas não fechadas", "OLLAMA_URL=http://ignorada:1234\nOLLAMA_MODEL=\"abc\n"},
	}

	for _, caso := range casos {
		caso := caso
		t.Run(caso.nome, func(t *testing.T) {
			unsetEnv(t, "OLLAMA_MODEL", "OLLAMA_URL")
			logs := captureLog(t)

			dir := t.TempDir()
			writeEnvFile(t, filepath.Join(dir, ".env"), caso.conteudo)
			writeEnvFile(t, filepath.Join(dir, "scripts", "ollama.env"),
				"OLLAMA_MODEL=kpi-requirement-generator\n")
			chdirExec(t, dir)

			cfg := LoadConfig()

			// arquivo inválido não é aplicado e não impede o fallback
			if cfg.OllamaModel != "kpi-requirement-generator" {
				t.Errorf("fallback deveria valer com .env inválido, obteve %q", cfg.OllamaModel)
			}
			// nada do .env vaza: o arquivo é rejeitado por inteiro
			if cfg.OllamaURL != "" {
				t.Errorf(".env inválido não deveria contribuir valores, obteve OLLAMA_URL=%q", cfg.OllamaURL)
			}
			// log distingue arquivo inválido de arquivo ausente
			if !strings.Contains(logs.String(), "inválido ou ilegível") {
				t.Errorf("log deveria denunciar .env inválido, obteve %q", logs.String())
			}
			if strings.Contains(logs.String(), "não encontrado") {
				t.Errorf("log não pode dizer 'não encontrado' com arquivo presente: %q", logs.String())
			}
		})
	}
}

// Sem .env e sem scripts/ollama.env: serviço sobe com aviso explícito em log
// (hoje chamaria o Ollama com "model": "" sem nenhum sinal).
func TestLoadConfig_AvisaQuandoModelAusente(t *testing.T) {
	unsetEnv(t, "OLLAMA_MODEL")
	logs := captureLog(t)

	dir := t.TempDir()
	chdirExec(t, dir)

	cfg := LoadConfig()

	if cfg.OllamaModel != "" {
		t.Errorf("esperava model vazio, obteve %q", cfg.OllamaModel)
	}
	if !strings.Contains(logs.String(), "OLLAMA_MODEL não definido") {
		t.Errorf("esperava aviso de OLLAMA_MODEL ausente no log, obteve %q", logs.String())
	}
}

// ---------------------------------------------------------------------------
// BL-0007 — configuração numérica inválida
// ---------------------------------------------------------------------------

// BL-0007 (corrigido): valor não numérico em DB_PORT/OLLAMA_TIMEOUT não
// pode virar 0 silenciosamente — default + aviso em log.
func TestLoadConfig_ValorNaoNumericoUsaDefaultComAviso(t *testing.T) {
	t.Setenv("DB_PORT", "abc")
	t.Setenv("OLLAMA_TIMEOUT", "dez")
	logs := captureLog(t)

	cfg := LoadConfig()

	if cfg.DBPort != 300 {
		t.Errorf("DB_PORT inválido deveria cair no default 300, obteve %d", cfg.DBPort)
	}
	if cfg.OllamaTimeout != 1200 {
		t.Errorf("OLLAMA_TIMEOUT inválido deveria cair no default 1200, obteve %d", cfg.OllamaTimeout)
	}
	if !strings.Contains(logs.String(), "DB_PORT") || !strings.Contains(logs.String(), "não é um número") {
		t.Errorf("esperava aviso de DB_PORT inválido no log, obteve %q", logs.String())
	}
	if !strings.Contains(logs.String(), "OLLAMA_TIMEOUT") {
		t.Errorf("esperava aviso de OLLAMA_TIMEOUT inválido no log, obteve %q", logs.String())
	}
}

// BL-0007: valores numéricos válidos são usados sem aviso.
func TestLoadConfig_ValorNumericoValidoSemAviso(t *testing.T) {
	t.Setenv("DB_PORT", "3307")
	t.Setenv("OLLAMA_TIMEOUT", "120")
	logs := captureLog(t)

	cfg := LoadConfig()

	if cfg.DBPort != 3307 {
		t.Errorf("DBPort divergente: %d", cfg.DBPort)
	}
	if cfg.OllamaTimeout != 120 {
		t.Errorf("OllamaTimeout divergente: %d", cfg.OllamaTimeout)
	}
	if strings.Contains(logs.String(), "não é um número") {
		t.Errorf("não deveria haver aviso de conversão: %q", logs.String())
	}
}
