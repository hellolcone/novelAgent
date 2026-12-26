// Package dberr 定义纯 Go 的数据访问层通用错误哨兵（零 gRPC/HTTP 传输协议依赖），
// 供各服务 repo 层返回，由业务层按语义拦截或由 gRPC 拦截器在最外层统一映射为协议状态码。
package dberr

import "errors"

var (
	// ErrNotFound 表示目标记录不存在或不属于当前归属主体。
	ErrNotFound = errors.New("record not found")
	// ErrInvalidParam 表示查询条件或主键参数不合法。
	ErrInvalidParam = errors.New("invalid query parameter")
	// ErrDuplicate 表示写入触发数据库唯一索引冲突。
	ErrDuplicate = errors.New("duplicate key violation")
)
