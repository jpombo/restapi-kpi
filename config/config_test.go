package config

import (
	"bytes"
	"log"
	"strings"
	"testing"
)

// BL-0006 (corrigido): a senha do banco (DB_LOCAL) não pode aparecer no log
// de inicialização — credencial vazada para stdout/arquivos de log.
func TestLoadConfig_NaoExpoeSenhaEmLog(t *testing.T) {
	const senha = "s3nh4-s3cr3t4"
	t.Setenv("DB_LOCAL", senha)

	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	cfg := LoadConfig()

	if cfg.DBPassword != senha {
		t.Errorf("senha não carregada da variável DB_LOCAL: %q", cfg.DBPassword)
	}
	if strings.Contains(buf.String(), senha) {
		t.Errorf("senha vazada no log de inicialização: %q", buf.String())
	}
}
