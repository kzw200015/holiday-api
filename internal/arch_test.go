package internal_test

import (
	"strings"
	"testing"

	"github.com/kzw200015/gokit/archtest"
)

// TestArchitectureBoundaries 统一守护包依赖方向：
//   - 禁止在 internal/infra 下自建基础设施副本（通用能力统一沉淀至 gokit）
//   - 外部数据源适配器（holiday/holidaycn）只允许 internal/app 与自身引用
//   - 领域三层（handler → service → dao）、纯计算包与 db/migrations 依赖边界自动守护
func TestArchitectureBoundaries(t *testing.T) {
	archtest.Check(t, archtest.Options{
		PlatformDirs:     []string{"config", "locks", "testpg"},
		ForbidLocalInfra: true,
		ExternalAdapter:  externalAdapter,
	})
}

func externalAdapter(rel string) (string, bool) {
	if rel == "holiday/holidaycn" || strings.HasPrefix(rel, "holiday/holidaycn/") {
		return "holiday/holidaycn", true
	}
	return "", false
}
