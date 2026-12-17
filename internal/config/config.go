// Package config loads the environment shared by the server and the benchmark.
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/pdd-tech/pdd-assistant/internal/llm"
)

// Search defaults are shared so a standard benchmark measures the server settings.
const (
	SearchK  = 8
	SearchK1 = 1.2
	SearchB  = 0.75
)

type Server struct {
	Addr          string
	DBPath        string
	CorpusDir     string
	AdminLogin    string
	AdminPassword string
	CookieSecure  bool
	LLM           llm.Config
}

func LoadServer() (Server, error) {
	login, password := strings.TrimSpace(os.Getenv("ADMIN_LOGIN")), os.Getenv("ADMIN_PASSWORD")
	if login == "" || strings.TrimSpace(password) == "" {
		return Server{}, fmt.Errorf("задайте ADMIN_LOGIN и ADMIN_PASSWORD")
	}
	secure, err := envBool("COOKIE_SECURE", false)
	if err != nil {
		return Server{}, err
	}
	model, err := LoadLLM()
	if err != nil {
		return Server{}, err
	}

	return Server{
		Addr:          envOr("ADDR", "127.0.0.1:0"),
		DBPath:        envOr("DB_PATH", "pdd-assistant.sqlite"),
		CorpusDir:     CorpusDir(),
		AdminLogin:    login,
		AdminPassword: password,
		CookieSecure:  secure,
		LLM:           model,
	}, nil
}

func LoadLLM() (llm.Config, error) {
	timeout, err := time.ParseDuration(envOr("LLM_TIMEOUT", "120s"))
	if err != nil || timeout <= 0 {
		return llm.Config{}, fmt.Errorf("LLM_TIMEOUT должен быть положительной длительностью, например 90s")
	}
	disableReasoning, err := envBool("LLM_DISABLE_REASONING", false)
	if err != nil {
		return llm.Config{}, err
	}

	jsonMode, err := envBool("LLM_JSON_MODE", true)
	if err != nil {
		return llm.Config{}, err
	}
	verify, err := envBool("LLM_VERIFY_ANSWER", true)
	if err != nil {
		return llm.Config{}, err
	}
	rewrite, err := envBool("LLM_REWRITE_QUERY", true)
	if err != nil {
		return llm.Config{}, err
	}
	interval, err := time.ParseDuration(envOr("LLM_MIN_INTERVAL", "1s"))
	if err != nil || interval < 0 {
		return llm.Config{}, fmt.Errorf("LLM_MIN_INTERVAL должен быть неотрицательной длительностью")
	}

	baseURL := envOr("LLM_BASE_URL", "https://gigachat.devices.sberbank.ru/api/v1")
	apiKey := strings.TrimSpace(os.Getenv("LLM_API_KEY"))
	parsed, _ := url.Parse(baseURL)
	if parsed != nil && strings.EqualFold(parsed.Hostname(), "generativelanguage.googleapis.com") {
		if key := strings.TrimSpace(os.Getenv("GEMINI_API_KEY")); key != "" {
			apiKey = key
		}
	}

	credentials, scope, caFile := "", "", ""
	if parsed != nil && (parsed.Hostname() == "api.giga.chat" || parsed.Hostname() == "gigachat.devices.sberbank.ru") {
		apiKey = ""
		credentials = strings.TrimSpace(os.Getenv("GIGACHAT_CREDENTIALS"))
		scope = envOr("GIGACHAT_SCOPE", "GIGACHAT_API_PERS")
		caFile = envOr("GIGACHAT_CA_FILE", "certs/russian_trusted_root_ca_pem.crt")
	}
	return llm.Config{
		GigaCredentials: credentials, GigaScope: scope, CAFile: caFile,
		JSONMode: jsonMode, VerifyAnswer: verify, RewriteQuery: rewrite, MinInterval: interval, ReasoningEffort: strings.TrimSpace(os.Getenv("LLM_REASONING_EFFORT")),
		BaseURL:          baseURL,
		APIKey:           apiKey,
		Model:            envOr("LLM_MODEL", "GigaChat-2-Max"),
		Timeout:          timeout,
		DisableReasoning: disableReasoning,
	}, nil
}

func CorpusDir() string {
	return envOr("CORPUS_DIR", "corpus")
}

func envOr(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func envBool(name string, fallback bool) (bool, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback, nil
	}
	result, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s должен быть true или false", name)
	}
	return result, nil
}
