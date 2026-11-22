package config

import (
	"errors"
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Path 由 -conf 指定，默认 ./config.yaml。
var Path string

func init() {
	flag.StringVar(&Path, "conf", "./config.yaml", "video-server config path")
}

type Config struct {
	VideoServer VideoServerConfig `mapstructure:"video_server"`
	Agent       AgentConfig       `mapstructure:"agent"`
	MySQL       MySQLConfig       `mapstructure:"mysql"`
	Auth        AuthConfig        `mapstructure:"auth"`
	I18n        I18nConfig        `mapstructure:"i18n"`
	Playback    PlaybackConfig    `mapstructure:"playback"`
}

type I18nConfig struct {
	// Dir 是文案目录，相对进程当前工作目录。镜像里工作目录是 /data/workspace/video-server，目录为 locales。
	Dir string `mapstructure:"dir"`
	// DefaultLang 回退语言，须为 locales 下已有目录名，如 zh-CN / en-US。
	DefaultLang string `mapstructure:"default_lang"`
}

type MySQLConfig struct {
	DSN             string        `mapstructure:"dsn"`
	MaxOpenConns    int           `mapstructure:"max_open_conns"`
	MaxIdleConns    int           `mapstructure:"max_idle_conns"`
	ConnMaxLifeTime time.Duration `mapstructure:"conn_max_life_time"`
	ConnMaxIdleTime time.Duration `mapstructure:"conn_max_idle_time"`
	// LogLevel 为 GORM 日志级别：silent / error / warn / info。
	LogLevel string `mapstructure:"log_level"`
}

type AuthConfig struct {
	JWTSecret string        `mapstructure:"jwt_secret"`
	JWTTTL    time.Duration `mapstructure:"jwt_ttl"`
}

type VideoServerConfig struct {
	Port int        `mapstructure:"port"`
	CORS CORSConfig `mapstructure:"cors"`
}

type CORSConfig struct {
	AllowedOrigins []string `mapstructure:"allowed_origins"`
}

type AgentConfig struct {
	// Token 是 agent 调内部接口的口令。空值一律 401。
	Token string `mapstructure:"internal_token"`
}

type PlaybackConfig struct {
	Storage PlaybackStorageConfig `mapstructure:"storage"`
	HwAccel PlaybackHwAccelConfig `mapstructure:"hwaccel"`
}

// PlaybackHwAccelConfig 是转码的硬件加速后端和编码预设。
// 设备路径只在对应后端使用。
type PlaybackHwAccelConfig struct {
	// Name 为 cpu / videotoolbox / nvenc / vaapi / qsv。空值按 cpu。
	Name string `mapstructure:"name"`
	// Preset 传给 libx264、h264_nvenc、h264_qsv。vaapi 和 videotoolbox 没有这项。
	Preset string `mapstructure:"preset"`
	// VaapiDevice 是 VAAPI 的 DRM 渲染节点。
	VaapiDevice string `mapstructure:"vaapi_device"`
	// QsvDevice 是 QSV 的 DRM 渲染节点。
	QsvDevice string `mapstructure:"qsv_device"`
}

type PlaybackStorageConfig struct {
	MetadataDir  string `mapstructure:"metadata_dir"`
	TranscodeDir string `mapstructure:"transcode_dir"`
}

// loadConfig 读取配置文件到 v，环境变量覆盖同名 key（如 mysql.dsn -> MYSQL_DSN）。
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

	cfg.VideoServer.CORS.AllowedOrigins = trimEmpty(cfg.VideoServer.CORS.AllowedOrigins)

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
	case c.MySQL.DSN == "":
		return fmt.Errorf("mysql.dsn is not set")
	case c.Playback.Storage.MetadataDir == "":
		return fmt.Errorf("playback.storage.metadata_dir is not set")
	case c.Playback.Storage.TranscodeDir == "":
		return fmt.Errorf("playback.storage.transcode_dir is not set")
	}
	if err := c.Playback.HwAccel.normalize(); err != nil {
		return err
	}
	switch c.MySQL.LogLevel {
	case "silent", "error", "warn", "info":
	default:
		return fmt.Errorf("mysql.log_level %q must be one of silent/error/warn/info", c.MySQL.LogLevel)
	}
	return nil
}

func (c *PlaybackHwAccelConfig) normalize() error {
	switch c.Name {
	case "", "cpu", "disabled":
		c.Name = "cpu"
	case "videotoolbox":
	case "nvenc", "nvidia":
		c.Name = "nvenc"
	case "vaapi":
	case "qsv", "intel":
		c.Name = "qsv"
	default:
		return fmt.Errorf("playback.hwaccel.name %q must be one of cpu/videotoolbox/nvenc/vaapi/qsv", c.Name)
	}
	if c.Preset == "" {
		c.Preset = "fast"
	}
	if c.VaapiDevice == "" {
		c.VaapiDevice = "/dev/dri/renderD128"
	}
	if c.QsvDevice == "" {
		c.QsvDevice = "/dev/dri/renderD128"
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
