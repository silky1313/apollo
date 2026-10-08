package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func loadWithEnv(t *testing.T, env map[string]string) (*Config, error) {
	t.Helper()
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
		"JWT_SECRET":           "secret",
		"JWT_TTL":              "720h",
		"MYSQL_MIGRATIONS_DIR": "/app/sqls",
	}
}

func TestLoad(t *testing.T) {
	env := baseEnv()
	env["SERVER_PORT"] = "9090"
	env["CORS_ORIGIN"] = "http://a, http://b"
	env["VIDEO_FOLDERS"] = "电影:/data/a, 纪录片:/data/b,/data/动画"
	env["AGENT_URL"] = "http://agent:3001"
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
	if cfg.Agent.URL != "http://agent:3001" {
		t.Errorf("agent url = %q", cfg.Agent.URL)
	}
	if cfg.Auth.JWTTTL != 720*time.Hour {
		t.Errorf("jwt_ttl = %v", cfg.Auth.JWTTTL)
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
}

func TestLoadRequiresSecret(t *testing.T) {
	env := baseEnv()
	env["JWT_SECRET"] = ""
	if _, err := loadWithEnv(t, env); err == nil {
		t.Fatal("expected error when auth.jwt_secret is empty")
	}
}

func TestParseFoldersDuplicate(t *testing.T) {
	if _, err := parseFolders([]string{"a:/x", "a:/y"}); err == nil {
		t.Fatal("expected duplicate name error")
	}
}
