package redisx

// ParseInt64 将 Redis Lua 脚本返回的数值（常见为 int64 / int / float64）安全转换为 int64；
// 无法识别的类型返回 0。
func ParseInt64(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	default:
		return 0
	}
}
