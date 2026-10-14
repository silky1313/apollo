package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// configEnvPrefixes 对应 config.yaml 的顶层 key；AutomaticEnv 会读到外部 shell 的同名变量，测试前先清掉。
var configEnvPrefixes = []string{"SERVER_", "VIDEO_", "AGENT_", "MYSQL_", "AUTH_", "I18N_"}

func clearConfigEnv(t *testing.T) {
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		for _, p := range configEnvPrefixes {
			if strings.HasPrefix(k, p) {
				t.Setenv(k, "")
				os.Unsetenv(k)
			}
		}
	}
}

func loadWithEnv(t *testing.T, env map[string]string) (*Config, error) {
	t.Helper()
	clearConfigEnv(t)
	for k, v := range env {
		t.Setenv(k, v)
	}
	data, err := os.ReadFile("../../config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(p)
}

func baseEnv() map[string]string {
	return map[string]string{
		"AUTH_JWT_SECRET":      "secret",
		"AUTH_JWT_TTL":         "720h",
		"MYSQL_MIGRATIONS_DIR": "/app/sqls",
	}
}

func TestLoad(t *testing.T) {
	env := baseEnv()
	env["SERVER_PORT"] = "9090"
	env["SERVER_CORS_ALLOWED_ORIGINS"] = "http://a, http://b"
	env["VIDEO_FOLDERS"] = "电影:/data/a, 纪录片:/data/b,/data/动画"
	env["AGENT_URL"] = "http://agent:3001"
	env["AGENT_INTERNAL_TOKEN"] = "s3cret"
	env["MYSQL_PORT"] = "3306"

	cfg, err := loadWithEnv(t, env)
	if err != nil {
		t.Fatal(err)
	}

	wantFolders := []FolderConfig{
		{Name: "电影", Path: "/data/a"},
		{Name: "纪录片", Path: "/data/b"},
		{Name: "动画", Path: "/data/动画"},
	}
	if !reflect.DeepEqual(cfg.Video.Folders, wantFolders) {
		t.Errorf("folders = %+v", cfg.Video.Folders)
	}
	if !reflect.DeepEqual(cfg.Server.CORS.AllowedOrigins, []string{"http://a", "http://b"}) {
		t.Errorf("allowed_origins = %v", cfg.Server.CORS.AllowedOrigins)
	}
	if cfg.Server.Port != 9090 || cfg.MySQL.Port != "3306" {
		t.Errorf("port = %d, mysql port = %q", cfg.Server.Port, cfg.MySQL.Port)
	}
	if cfg.Agent.URL != "http://agent:3001" || cfg.Agent.Token != "s3cret" {
		t.Errorf("agent = %+v", cfg.Agent)
	}
	if cfg.Auth.JWTTTL != 720*time.Hour {
		t.Errorf("jwt_ttl = %v", cfg.Auth.JWTTTL)
	}
}

func TestLoadMySQLPool(t *testing.T) {
	env := baseEnv()
	env["MYSQL_MAX_OPEN_CONNS"] = "32"
	env["MYSQL_MAX_IDLE_CONNS"] = "4"
	env["MYSQL_CONN_MAX_LIFE_TIME"] = "30m"
	env["MYSQL_CONN_MAX_IDLE_TIME"] = "1m"
	env["MYSQL_LOG_LEVEL"] = "info"
	env["MYSQL_SLOW_THRESHOLD"] = "1s"

	cfg, err := loadWithEnv(t, env)
	if err != nil {
		t.Fatal(err)
	}
	m := cfg.MySQL
	if m.MaxOpenConns != 32 || m.MaxIdleConns != 4 || m.ConnMaxLifeTime != 30*time.Minute ||
		m.ConnMaxIdleTime != time.Minute || m.LogLevel != "info" || m.SlowThreshold != time.Second {
		t.Errorf("mysql = %+v", m)
	}
}

func TestLoadMySQLInvalidLogLevel(t *testing.T) {
	env := baseEnv()
	env["MYSQL_LOG_LEVEL"] = "debug"
	if _, err := loadWithEnv(t, env); err == nil {
		t.Fatal("expected error for invalid mysql.log_level")
	}
}

func TestLoadUnsetDefaults(t *testing.T) {
	cfg, err := loadWithEnv(t, baseEnv())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Port != 8080 {
		t.Errorf("port = %d", cfg.Server.Port)
	}
	if len(cfg.Video.Folders) != 0 || len(cfg.Server.CORS.AllowedOrigins) != 0 {
		t.Errorf("folders = %+v, origins = %v", cfg.Video.Folders, cfg.Server.CORS.AllowedOrigins)
	}
	m := cfg.MySQL
	if m.MaxOpenConns != 16 || m.MaxIdleConns != 8 || m.ConnMaxLifeTime != time.Hour ||
		m.ConnMaxIdleTime != 10*time.Minute || m.LogLevel != "warn" || m.SlowThreshold != 200*time.Millisecond {
		t.Errorf("mysql defaults = %+v", m)
	}
}

func TestLoadRequiresSecret(t *testing.T) {
	env := baseEnv()
	env["AUTH_JWT_SECRET"] = ""
	if _, err := loadWithEnv(t, env); err == nil {
		t.Fatal("expected error when auth.jwt_secret is empty")
	}
}

func TestParseFoldersDuplicate(t *testing.T) {
	if _, err := parseFolders([]string{"a:/x", "a:/y"}); err == nil {
		t.Fatal("expected duplicate name error")
	}
}
