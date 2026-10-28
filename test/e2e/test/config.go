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
	baseURL       string
	serverURL     string
	mediaDir      string
	folderName    string
	mysqlHost     string
	mysqlPort     string
	mysqlDatabase string
	mysqlUser     string
	mysqlPassword string
	agentToken    string
	username      string
	password      string
	agentEnabled  bool
	aiConfigured  bool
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

	folderName, mediaDir, err := firstVideoFolder(values["VIDEO_FOLDERS"])
	if err != nil {
		return testConfig{}, err
	}
	if value := values["E2E_FOLDER_NAME"]; value != "" {
		folderName = value
	}
	if value := values["E2E_MEDIA_DIR"]; value != "" {
		mediaDir = value
	}

	webPort := valueOr(values, "WEB_PORT", "5173")
	serverPort := valueOr(values, "SERVER_PORT", "8080")
	return testConfig{
		baseURL:       valueOr(values, "E2E_BASE_URL", "http://localhost:"+webPort),
		serverURL:     valueOr(values, "E2E_SERVER_URL", "http://localhost:"+serverPort),
		mediaDir:      mediaDir,
		folderName:    folderName,
		mysqlHost:     valueOr(values, "E2E_MYSQL_HOST", "127.0.0.1"),
		mysqlPort:     valueOr(values, "MYSQL_PORT", "3306"),
		mysqlDatabase: valueOr(values, "MYSQL_DATABASE", "apollo"),
		mysqlUser:     valueOr(values, "MYSQL_USER", "apollo"),
		mysqlPassword: values["MYSQL_PASSWORD"],
		agentToken:    values["AGENT_INTERNAL_TOKEN"],
		username:      valueOr(values, "E2E_USERNAME", "apollo_e2e_dev"),
		password:      valueOr(values, "E2E_PASSWORD", "password123"),
		agentEnabled:  values["E2E_AGENT"] != "0",
		aiConfigured:  values["AI_API_KEY"] != "",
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

func firstVideoFolder(value string) (string, string, error) {
	item, _, _ := strings.Cut(value, ",")
	item = strings.TrimSpace(item)
	if item == "" {
		return "", "", fmt.Errorf("VIDEO_FOLDERS is empty")
	}
	name, path, ok := strings.Cut(item, ":")
	if !ok {
		path = name
		name = filepath.Base(filepath.Clean(path))
	}
	name, path = strings.TrimSpace(name), strings.TrimSpace(path)
	if name == "" || path == "" {
		return "", "", fmt.Errorf("invalid VIDEO_FOLDERS item %q", item)
	}
	return name, path, nil
}

func valueOr(values map[string]string, key, fallback string) string {
	if values[key] != "" {
		return values[key]
	}
	return fallback
}
