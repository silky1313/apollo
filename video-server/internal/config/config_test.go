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
var configEnvPrefixes = []string{"VIDEO_SERVER_", "AGENT_", "MYSQL_", "AUTH_", "I18N_", "PLAYBACK_"}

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
		"AUTH_JWT_SECRET": "secret",
		"AUTH_JWT_TTL":    "720h",
		"MYSQL_DSN":       "apollo:password@tcp(mysql:3306)/apollo",
	}
}

func TestLoad(t *testing.T) {
	env := baseEnv()
	env["VIDEO_SERVER_PORT"] = "9090"
	env["VIDEO_SERVER_CORS_ALLOWED_ORIGINS"] = "http://a, http://b"
	env["AGENT_INTERNAL_TOKEN"] = "s3cret"

	cfg, err := loadWithEnv(t, env)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(cfg.VideoServer.CORS.AllowedOrigins, []string{"http://a", "http://b"}) {
		t.Errorf("allowed_origins = %v", cfg.VideoServer.CORS.AllowedOrigins)
	}
	if cfg.VideoServer.Port != 9090 || cfg.MySQL.DSN != env["MYSQL_DSN"] {
		t.Errorf("port = %d, mysql dsn = %q", cfg.VideoServer.Port, cfg.MySQL.DSN)
	}
	if cfg.Agent.Token != "s3cret" {
		t.Errorf("agent = %+v", cfg.Agent)
	}
	if cfg.Auth.JWTTTL != 720*time.Hour {
		t.Errorf("jwt_ttl = %v", cfg.Auth.JWTTTL)
	}
	if cfg.Playback.Storage.MetadataDir != "./data/playback/metadata" {
		t.Errorf("metadata_dir = %q", cfg.Playback.Storage.MetadataDir)
	}
	if cfg.Playback.Storage.TranscodeDir != "./data/playback/transcode" {
		t.Errorf("transcode_dir = %q", cfg.Playback.Storage.TranscodeDir)
	}
	hw := cfg.Playback.HwAccel
	if hw.Name != "cpu" || hw.Preset != "fast" || hw.VaapiDevice != "/dev/dri/renderD128" || hw.QsvDevice != "/dev/dri/renderD128" {
		t.Errorf("hwaccel = %+v", hw)
	}
}

func TestLoadMySQLPool(t *testing.T) {
	env := baseEnv()
	env["MYSQL_MAX_OPEN_CONNS"] = "32"
	env["MYSQL_MAX_IDLE_CONNS"] = "4"
	env["MYSQL_CONN_MAX_LIFE_TIME"] = "30m"
	env["MYSQL_CONN_MAX_IDLE_TIME"] = "1m"
	env["MYSQL_LOG_LEVEL"] = "info"

	cfg, err := loadWithEnv(t, env)
	if err != nil {
		t.Fatal(err)
	}
	m := cfg.MySQL
	if m.MaxOpenConns != 32 || m.MaxIdleConns != 4 || m.ConnMaxLifeTime != 30*time.Minute ||
		m.ConnMaxIdleTime != time.Minute || m.LogLevel != "info" {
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
	if cfg.VideoServer.Port != 8080 {
		t.Errorf("port = %d", cfg.VideoServer.Port)
	}
	if len(cfg.VideoServer.CORS.AllowedOrigins) != 0 {
		t.Errorf("origins = %v", cfg.VideoServer.CORS.AllowedOrigins)
	}
	m := cfg.MySQL
	if m.MaxOpenConns != 16 || m.MaxIdleConns != 8 || m.ConnMaxLifeTime != time.Hour ||
		m.ConnMaxIdleTime != 10*time.Minute || m.LogLevel != "warn" {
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

func TestLoadHwAccel(t *testing.T) {
	env := baseEnv()
	env["PLAYBACK_HWACCEL_NAME"] = "nvidia"
	env["PLAYBACK_HWACCEL_PRESET"] = "medium"
	env["PLAYBACK_HWACCEL_VAAPI_DEVICE"] = "/dev/dri/renderD129"

	cfg, err := loadWithEnv(t, env)
	if err != nil {
		t.Fatal(err)
	}
	hw := cfg.Playback.HwAccel
	if hw.Name != "nvenc" || hw.Preset != "medium" || hw.VaapiDevice != "/dev/dri/renderD129" || hw.QsvDevice != "/dev/dri/renderD128" {
		t.Errorf("hwaccel = %+v", hw)
	}
}

func TestLoadHwAccelInvalidName(t *testing.T) {
	env := baseEnv()
	env["PLAYBACK_HWACCEL_NAME"] = "amf"
	if _, err := loadWithEnv(t, env); err == nil {
		t.Fatal("expected error for invalid playback.hwaccel.name")
	}
}

func TestLoadRequiresMySQLDSN(t *testing.T) {
	env := baseEnv()
	env["MYSQL_DSN"] = ""
	if _, err := loadWithEnv(t, env); err == nil {
		t.Fatal("expected error when mysql.dsn is empty")
	}
}
