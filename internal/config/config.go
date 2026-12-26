// Package config 声明本应用的启动配置结构体与默认值，加载、环境变量覆盖、递归规整/校验与 YAML 未知键检查由 gokit/configx 提供。
package config

import (
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/kzw200015/gokit/configx"
	"github.com/kzw200015/gokit/database"
	"github.com/kzw200015/gokit/logger"
	"github.com/kzw200015/gokit/server"
)

// EnvPrefix 环境变量前缀，例如 HOLIDAY_DATABASE_DSN 覆盖 database.dsn。
const EnvPrefix = "HOLIDAY"

const (
	defaultServerAddr      = ":8000"
	defaultOutboundBaseURL = "https://raw.githubusercontent.com/NateScarlet/holiday-cn/master"
	defaultUserAgent       = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36"
	defaultOutboundTimeout = 30 * time.Second
)

// Config 应用启动配置。
type Config struct {
	Server   server.Config   `mapstructure:"server"`
	Log      logger.Config   `mapstructure:"log"`
	Database database.Config `mapstructure:"database"`
	Outbound OutboundConfig  `mapstructure:"outbound"`
}

// OutboundConfig 节假日外部数据源的出网配置。
type OutboundConfig struct {
	BaseURL   string        `mapstructure:"base_url"`
	UserAgent string        `mapstructure:"user_agent"`
	Timeout   time.Duration `mapstructure:"timeout"`
	Proxy     string        `mapstructure:"proxy"`
}

// Normalize 去除出网配置首尾空白及 base_url 末尾斜杠。
func (c *OutboundConfig) Normalize() {
	c.BaseURL = strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	c.UserAgent = strings.TrimSpace(c.UserAgent)
	c.Proxy = strings.TrimSpace(c.Proxy)
}

// Validate 校验出网配置；代理地址可能含凭据，报错不回显原值。
func (c OutboundConfig) Validate() error {
	if err := validateHTTPURL(c.BaseURL, "outbound.base_url"); err != nil {
		return err
	}
	if c.UserAgent == "" {
		return errors.New("outbound.user_agent must not be empty")
	}
	if c.Timeout <= 0 {
		return errors.New("outbound.timeout must be positive")
	}
	if c.Proxy != "" {
		u, err := url.Parse(c.Proxy)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "socks5" && u.Scheme != "socks5h") {
			return errors.New("outbound.proxy must be a valid http/https/socks5 URL")
		}
	}
	return nil
}

func validateHTTPURL(raw, field string) error {
	if raw == "" {
		return errors.New(field + " must not be empty")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New(field + " must be a valid http/https URL")
	}
	return nil
}

// Defaults 返回面向生产的默认配置（database.dsn 为空，属必填项）。
func Defaults() Config {
	srv := server.DefaultConfig()
	srv.Addr = defaultServerAddr
	return Config{
		Server:   srv,
		Log:      logger.DefaultConfig(),
		Database: database.DefaultConfig(),
		Outbound: OutboundConfig{
			BaseURL:   defaultOutboundBaseURL,
			UserAgent: defaultUserAgent,
			Timeout:   defaultOutboundTimeout,
		},
	}
}

// Load 读取并校验完整启动配置；path 为空时仅使用默认值和环境变量。
func Load(path string) (*Config, error) {
	return configx.Load(path, Defaults(), configx.Options{EnvPrefix: EnvPrefix})
}

// LoadDatabase 仅读取并校验数据库配置，供 -migrate-only 或独立迁移命令使用。
func LoadDatabase(path string) (database.Config, error) {
	return configx.LoadSection(path, "database", database.DefaultConfig(), configx.Options{EnvPrefix: EnvPrefix})
}
