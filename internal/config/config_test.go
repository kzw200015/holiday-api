package config

import (
	"strings"
	"testing"
	"time"

	"github.com/kzw200015/gokit/configx"
	"github.com/kzw200015/gokit/configx/configtest"
)

// TestExampleMatchesDefaults configs/config.example.yaml 列出全部配置项，取值与代码默认值一致。
func TestExampleMatchesDefaults(t *testing.T) {
	const dsn = "postgres://localhost/holiday_api"
	configtest.AssertExampleSync(
		t,
		"../../configs/config.example.yaml",
		Defaults(),
		configx.Options{EnvPrefix: EnvPrefix},
		map[string]string{"DATABASE_DSN": dsn},
		func(want *Config) {
			want.Database.DSN = dsn
		},
	)
}

func TestOutboundValidate(t *testing.T) {
	t.Parallel()

	base := Defaults().Outbound
	tests := []struct {
		name           string
		mutate         func(*OutboundConfig)
		wantErr        bool
		forbidInErrMsg string
	}{
		{"合法默认配置", func(*OutboundConfig) {}, false, ""},
		{"合法代理配置", func(c *OutboundConfig) { c.Proxy = "http://127.0.0.1:7890" }, false, ""},
		{"非法 base_url", func(c *OutboundConfig) { c.BaseURL = "ftp://example.com" }, true, ""},
		{"空 user_agent", func(c *OutboundConfig) { c.UserAgent = "" }, true, ""},
		{"非正超时", func(c *OutboundConfig) { c.Timeout = -time.Second }, true, ""},
		{
			"含凭据的非法代理不回显敏感信息",
			func(c *OutboundConfig) { c.Proxy = "bad://secret-user:secret-pass@proxy.local:8080" },
			true,
			"secret-pass",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg := base
			tt.mutate(&cfg)
			cfg.Normalize()
			err := cfg.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() err = %v, wantErr = %v", err, tt.wantErr)
			}
			if tt.forbidInErrMsg != "" && err != nil && strings.Contains(err.Error(), tt.forbidInErrMsg) {
				t.Errorf("Validate() error leaked secret: %q", err.Error())
			}
		})
	}
}
