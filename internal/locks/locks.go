// Package locks 集中登记分布式租约键，避免跨领域散落与碰撞。
package locks

// 分布式租约键（leases 表，供 gokit/database.TryLease 使用）。
const (
	// LeaseHolidayRefresh 同一时间只跑一轮节假日数据拉取与写入，多实例同样成立。
	LeaseHolidayRefresh = "holiday_refresh"
)
