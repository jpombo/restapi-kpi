package config

import (
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	DBHost     string
	DBPort     int
	DBUser     string
	DBPassword string
	DBName     string

	OllamaURL     string
	OllamaModel   string
	OllamaTimeout int // Timeout em segundos
}

func LoadConfig() *Config {
	if err := godotenv.Load(); err != nil {
		// Distingue arquivo ausente de arquivo presente porém inválido:
		// a mensagem antiga ("não encontrado") escondia um .env corrompido.
		if _, statErr := os.Stat(".env"); statErr != nil {
			log.Println("Arquivo .env não encontrado, usando variáveis de ambiente")
		} else {
			log.Printf("Arquivo .env presente mas inválido ou ilegível (%v); usando variáveis de ambiente", err)
		}
	}

	// Fallback versionado (BL-0016): preserva o nome do modelo no repositório.
	// godotenv.Load não sobrescreve variáveis já definidas, então a
	// precedência é: variável de processo > .env > scripts/ollama.env.
	if err := godotenv.Load("scripts/ollama.env"); err != nil {
		log.Printf("Fallback scripts/ollama.env indisponível (%v)", err)
	}

	// Garantir que a variável de ambiente seja lida. BL-0007: valor não
	// numérico não pode virar 0 silenciosamente — default + aviso em log.
	dbPort := getEnvInt("DB_PORT", 300)
	ollamaTimeout := getEnvInt("OLLAMA_TIMEOUT", 1200)

	cfg := &Config{
		DBHost:        getEnv("DB_HOST", ""),
		DBPort:        dbPort,
		DBUser:        getEnv("DB_USER", ""),
		DBPassword:    strings.ReplaceAll(os.Getenv("DB_LOCAL"), "_", "&"),
		DBName:        getEnv("DB_NAME", ""),
		OllamaURL:     getEnv("OLLAMA_URL", ""),
		OllamaModel:   getEnv("OLLAMA_MODEL", ""),
		OllamaTimeout: ollamaTimeout,
	}

	if cfg.OllamaModel == "" {
		log.Println("AVISO: OLLAMA_MODEL não definido (nem no .env nem em scripts/ollama.env); a geração de requisitos falhará")
	}

	return cfg
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getEnvInt lê uma variável numérica; em ausência usa defaultValue e, em
// valor não convertível, registra AVISO e cai para o default (BL-0007) —
// nunca expõe 0 silencioso (porta 0 no DSN / timeout 0 no HTTP client).
func getEnvInt(key string, defaultValue int) int {
	raw := os.Getenv(key)
	if raw == "" {
		return defaultValue
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		log.Printf("AVISO: %s=%q não é um número inteiro; usando default %d", key, raw, defaultValue)
		return defaultValue
	}
	return v
}
