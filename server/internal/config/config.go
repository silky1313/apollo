package config

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/go-viper/mapstructure/v2"
	"github.com/spf13/viper"
)

// Path 由 -conf 指定，默认 ./config.yaml。
var Path string

func init() {
	flag.StringVar(&Path, "conf", "./config.yaml", "server config path")
}

type Config struct {
	Server ServerConfig `mapstructure:"server"`
	Video  MediaConfig  `mapstructure:"video"`
	Agent  AgentConfig  `mapstructure:"agent"`
	MySQL  MySQLConfig  `mapstructure:"mysql"`
	Auth   AuthConfig   `mapstructure:"auth"`
	I18n   I18nConfig   `mapstructure:"i18n"`
}

type I18nConfig struct {
	// DefaultLang 回退语言，须为 locales 下已有目录名，如 zh-CN / en-US。
	DefaultLang string `mapstructure:"default_lang"`
}

type MySQLConfig struct {
	Host     string `mapstructure:"host"`
	Port     string `mapstructure:"port"`
	Database string `mapstructure:"database"`
	User     string `mapstructure:"user"`
	Password string `mapstructure:"password"`
	// MigrationsDir 存放 goose 迁移 SQL，源文件在仓库 infra/mysql/sqls。
	MigrationsDir string `mapstructure:"migrations_dir"`

	// 以下未配置或 <=0 时走 withDefaults 的默认值。
	MaxOpenConns    int           `mapstructure:"max_open_conns"`
	MaxIdleConns    int           `mapstructure:"max_idle_conns"`
	ConnMaxLifeTime time.Duration `mapstructure:"conn_max_life_time"`
	ConnMaxIdleTime time.Duration `mapstructure:"conn_max_idle_time"`
	// LogLevel 为 GORM 日志级别：silent / error / warn / info。
	LogLevel      string        `mapstructure:"log_level"`
	SlowThreshold time.Duration `mapstructure:"slow_threshold"`
}

func (c *MySQLConfig) withDefaults() {
	if c.MaxOpenConns <= 0 {
		c.MaxOpenConns = 16
	}
	if c.MaxIdleConns <= 0 {
		c.MaxIdleConns = 8
	}
	if c.ConnMaxLifeTime <= 0 {
		c.ConnMaxLifeTime = time.Hour
	}
	if c.ConnMaxIdleTime <= 0 {
		c.ConnMaxIdleTime = 10 * time.Minute
	}
	if c.LogLevel == "" {
		c.LogLevel = "warn"
	}
	if c.SlowThreshold <= 0 {
		c.SlowThreshold = 200 * time.Millisecond
	}
}

func (c *MySQLConfig) validate() error {
	if c.MigrationsDir == "" {
		return fmt.Errorf("mysql.migrations_dir is not set")
	}
	switch c.LogLevel {
	case "silent", "error", "warn", "info":
	default:
		return fmt.Errorf("mysql.log_level %q must be one of silent/error/warn/info", c.LogLevel)
	}
	return nil
}

type AuthConfig struct {
	JWTSecret string        `mapstructure:"jwt_secret"`
	JWTTTL    time.Duration `mapstructure:"jwt_ttl"`
}

type ServerConfig struct {
	Port int        `mapstructure:"port"`
	CORS CORSConfig `mapstructure:"cors"`
}

type CORSConfig struct {
	AllowedOrigins []string `mapstructure:"allowed_origins"`
}

type MediaConfig struct {
	// RawFolders 每项为 "名称:路径"，省略名称时取目录名；字符串形式按逗号拆分。
	RawFolders []string `mapstructure:"folders"`

	Folders []FolderConfig `mapstructure:"-"`
}

type FolderConfig struct {
	Path string
	Name string
}

type AgentConfig struct {
	URL string `mapstructure:"url"`
}

var envRegex = regexp.MustCompile(`\$\{([^}]+)\}`)

// expandEnv 只展开 ${VAR}，未设置的变量替换为空串；不处理 $VAR，避免误伤值里的 $。
func expandEnv(b []byte) []byte {
	return envRegex.ReplaceAllFunc(b, func(m []byte) []byte {
		return []byte(os.Getenv(string(m[2 : len(m)-1])))
	})
}

// Load 读取配置文件，先展开 ${VAR} 再交给 viper 解码。
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	v := viper.New()
	v.SetConfigType("yaml")
	if err := v.ReadConfig(bytes.NewReader(expandEnv(data))); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	var cfg Config
	if err := v.Unmarshal(&cfg, viper.DecodeHook(mapstructure.ComposeDecodeHookFunc(
		emptyToZeroHook,
		mapstructure.StringToTimeDurationHookFunc(),
		mapstructure.StringToSliceHookFunc(","),
	))); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}

	if cfg.Server.Port == 0 {
		cfg.Server.Port = 8080
	}
	cfg.Server.CORS.AllowedOrigins = trimEmpty(cfg.Server.CORS.AllowedOrigins)

	folders, err := parseFolders(cfg.Video.RawFolders)
	if err != nil {
		return nil, err
	}
	cfg.Video.Folders = folders

	if cfg.Auth.JWTSecret == "" {
		return nil, fmt.Errorf("auth.jwt_secret is not set")
	}
	if cfg.Auth.JWTTTL <= 0 {
		return nil, fmt.Errorf("auth.jwt_ttl must be positive")
	}
	cfg.MySQL.withDefaults()
	if err := cfg.MySQL.validate(); err != nil {
		return nil, err
	}
	if cfg.I18n.DefaultLang == "" {
		cfg.I18n.DefaultLang = "zh-CN"
	}

	return &cfg, nil
}

// emptyToZeroHook 让未设置的 ${VAR}（展开为空串）解码成零值，否则 time.Duration 会解析失败。
func emptyToZeroHook(f, t reflect.Type, data any) (any, error) {
	if f.Kind() != reflect.String || data != "" || t.Kind() == reflect.String || t.Kind() == reflect.Slice {
		return data, nil
	}
	return reflect.Zero(t).Interface(), nil
}

func trimEmpty(items []string) []string {
	out := make([]string, 0, len(items))
	for _, s := range items {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func parseFolders(raw []string) ([]FolderConfig, error) {
	items := trimEmpty(raw)
	out := make([]FolderConfig, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		name, path, ok := strings.Cut(item, ":")
		if !ok {
			path = name
			name = filepath.Base(filepath.Clean(path))
		}
		name, path = strings.TrimSpace(name), strings.TrimSpace(path)
		if name == "" || path == "" {
			return nil, fmt.Errorf("invalid video.folders item %q", item)
		}
		if seen[name] {
			return nil, fmt.Errorf("duplicate video folder name %q", name)
		}
		seen[name] = true
		out = append(out, FolderConfig{Name: name, Path: path})
	}
	return out, nil
}
