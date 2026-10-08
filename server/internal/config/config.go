package config

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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
}

type MySQLConfig struct {
	Host     string `mapstructure:"host"`
	Port     string `mapstructure:"port"`
	Database string `mapstructure:"database"`
	User     string `mapstructure:"user"`
	Password string `mapstructure:"password"`
	// MigrationsDir 存放 goose 迁移 SQL，源文件在仓库 infra/mysql/sqls。
	MigrationsDir string `mapstructure:"migrations_dir"`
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
	if err := v.Unmarshal(&cfg); err != nil {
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
	if cfg.MySQL.MigrationsDir == "" {
		return nil, fmt.Errorf("mysql.migrations_dir is not set")
	}

	return &cfg, nil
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
