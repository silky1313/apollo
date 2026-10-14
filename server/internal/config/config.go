package config

import (
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"strings"
	"time"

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

	MaxOpenConns    int           `mapstructure:"max_open_conns"`
	MaxIdleConns    int           `mapstructure:"max_idle_conns"`
	ConnMaxLifeTime time.Duration `mapstructure:"conn_max_life_time"`
	ConnMaxIdleTime time.Duration `mapstructure:"conn_max_idle_time"`
	// LogLevel 为 GORM 日志级别：silent / error / warn / info。
	LogLevel      string        `mapstructure:"log_level"`
	SlowThreshold time.Duration `mapstructure:"slow_threshold"`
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
	// Token 是 agent 调内部接口的口令。空值一律 401。
	Token string `mapstructure:"internal_token"`
}

// loadConfig 读取配置文件到 v，环境变量覆盖同名 key（如 mysql.host -> MYSQL_HOST）。
func loadConfig(in string, v any) error {
	if in == "" {
		return errors.New("in cannot be empty")
	}
	if v == nil {
		return errors.New("v cannot be empty")
	}
	viper.SetConfigFile(in)
	viper.AutomaticEnv()
	viper.AllowEmptyEnv(true)
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	if err := viper.ReadInConfig(); err != nil {
		return fmt.Errorf("viper ReadInConfig failed: %w", err)
	}
	if err := viper.Unmarshal(v); err != nil {
		return fmt.Errorf("viper Unmarshal failed: %w", err)
	}
	return nil
}

// Load 加载配置后做本项目的切分与校验。
func Load(path string) (*Config, error) {
	var cfg Config
	if err := loadConfig(path, &cfg); err != nil {
		return nil, err
	}

	cfg.Server.CORS.AllowedOrigins = trimEmpty(cfg.Server.CORS.AllowedOrigins)
	folders, err := parseFolders(cfg.Video.RawFolders)
	if err != nil {
		return nil, err
	}
	cfg.Video.Folders = folders

	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (c *Config) validate() error {
	switch {
	case c.Auth.JWTSecret == "":
		return fmt.Errorf("auth.jwt_secret is not set")
	case c.Auth.JWTTTL <= 0:
		return fmt.Errorf("auth.jwt_ttl must be positive")
	case c.MySQL.MigrationsDir == "":
		return fmt.Errorf("mysql.migrations_dir is not set")
	}
	switch c.MySQL.LogLevel {
	case "silent", "error", "warn", "info":
	default:
		return fmt.Errorf("mysql.log_level %q must be one of silent/error/warn/info", c.MySQL.LogLevel)
	}
	return nil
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
