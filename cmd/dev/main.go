// Command dev 是后端跨平台开发任务入口，具体子命令由 gokit/devcmd 提供。
//
// 用法：go run ./cmd/dev <command> [args...]
package main

import (
	"github.com/kzw200015/gokit/devcmd"

	"github.com/kzw200015/holiday-api/internal/testpg"
)

func main() {
	devcmd.Main(devcmd.Config{
		PG: testpg.Config,
	})
}
