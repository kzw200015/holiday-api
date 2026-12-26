package db

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kzw200015/gokit/database"
)

// Migrate 执行所有未应用的 goose 迁移（迁移文件内嵌二进制，表锁防多实例并发迁移）。
func Migrate(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) error {
	migrations, err := fs.Sub(Migrations, "migrations")
	if err != nil {
		return fmt.Errorf("load migrations: %w", err)
	}
	return database.Migrate(ctx, pool, logger, database.MigrateOptions{
		FS: migrations,
	})
}
