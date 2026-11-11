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

	// Garantir que a variável de ambiente seja lida
	dbPort, _ := strconv.Atoi(getEnv("DB_PORT", "300"))
	ollamaTimeout, _ := strconv.Atoi(getEnv("OLLAMA_TIMEOUT", "600"))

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
