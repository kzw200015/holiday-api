// Package testpg 集中定义测试用临时 PostgreSQL 容器的唯一配置源，
// 供 cmd/dev（schema / test）与 internal/testenv（dbtest.Suite）共享，不导入 testing 包。
package testpg

import (
	"github.com/kzw200015/gokit/database/pgcontainer"

	"github.com/kzw200015/holiday-api/db"
)

// Config 本项目测试数据库的容器、环境变量名与迁移配置。
var Config = pgcontainer.Config{
	EnvPGDSN:     "HOLIDAY_TEST_PG_DSN",
	TemplateName: "holiday",
	Migrate:      db.Migrate,
}
