//go:build dev

package devtest

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type testConfig struct {
	baseURL        string
	videoServerURL string
	mediaDir       string
	mysqlHost      string
	mysqlPort      string
	mysqlDatabase  string
	mysqlUser      string
	mysqlPassword  string
	agentToken     string
	username       string
	password       string
	agentEnabled   bool
	aiConfigured   bool
	tmdbConfigured bool
}

func loadTestConfig() (testConfig, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return testConfig{}, fmt.Errorf("resolve test directory")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "../../.."))
	values := make(map[string]string)
	for _, name := range []string{".env", ".env.local"} {
		if err := loadEnvFile(filepath.Join(root, name), values); err != nil {
			return testConfig{}, err
		}
	}
	for _, item := range os.Environ() {
		key, value, ok := strings.Cut(item, "=")
		if ok {
			values[key] = value
		}
	}

	mediaDir := valueOr(values, "E2E_MEDIA_DIR", filepath.Join(root, "test/testdata/media"))

	webPort := valueOr(values, "WEB_PORT", "5173")
	videoServerPort := valueOr(values, "VIDEO_SERVER_PORT", "8080")
	return testConfig{
		baseURL:        valueOr(values, "E2E_BASE_URL", "http://localhost:"+webPort),
		videoServerURL: valueOr(values, "E2E_VIDEO_SERVER_URL", "http://localhost:"+videoServerPort),
		mediaDir:       mediaDir,
		mysqlHost:      valueOr(values, "E2E_MYSQL_HOST", "127.0.0.1"),
		mysqlPort:      valueOr(values, "MYSQL_PORT", "3306"),
		mysqlDatabase:  valueOr(values, "MYSQL_DATABASE", "apollo"),
		mysqlUser:      valueOr(values, "MYSQL_USER", "apollo"),
		mysqlPassword:  values["MYSQL_PASSWORD"],
		agentToken:     values["AGENT_INTERNAL_TOKEN"],
		username:       valueOr(values, "E2E_USERNAME", "apollo_e2e_dev"),
		password:       valueOr(values, "E2E_PASSWORD", "password123"),
		agentEnabled:   values["E2E_AGENT"] != "0",
		aiConfigured:   values["AI_API_KEY"] != "",
		tmdbConfigured: values["TMDB_API_KEY"] != "",
	}, nil
}

func loadEnvFile(path string, values map[string]string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		values[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"'`)
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	return nil
}

func valueOr(values map[string]string, key, fallback string) string {
	if values[key] != "" {
		return values[key]
	}
	return fallback
}
