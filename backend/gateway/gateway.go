// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

// Package main 是 HTTP 网关服务的启动入口。
// 负责加载配置、初始化全局依赖（RPC 客户端/中间件）、注册路由并启动常驻 HTTP 服务。
package main

import (
	"flag"
	"fmt"
	"net/http"
	"time"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/proc"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/rest/httpx"

	"novelagent/common/response"
	"novelagent/gateway/internal/config"
	"novelagent/gateway/internal/handler"
	"novelagent/gateway/internal/middleware"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/validator"
)

// 命令行参数 -f 指定配置文件路径，默认读取 etc/gateway.yaml。
var configFile = flag.String("f", "etc/gateway.yaml", "the config file")

func main() {
	// 1. 解析命令行参数，并把 YAML 配置加载到 config.Config 结构体中（失败会直接 panic 退出）。
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)

	// 1.5 注册全局请求参数清洗（Trim）与结构体 Tag 校验器，所有 httpx.Parse 自动生效。
	httpx.SetValidator(validator.New())

	// 2. 创建 go-zero HTTP 服务实例，并复用 common/response 统一处理 404 / 405 JSON 响应。
	server := rest.MustNewServer(
		c.RestConf,
		rest.WithNotFoundHandler(response.NotFoundHandler()),
		rest.WithNotAllowedHandler(response.NotAllowedHandler()),
	)
	// defer 会在 main 函数退出前执行，确保进程收到退出信号时优雅关闭 HTTP 服务。
	defer server.Stop()

	// 3. 初始化全局依赖容器（ServiceContext），内部会建立 UserRpc/AgentRpc 连接、L1 缓存与鉴权中间件。
	ctx := svc.NewServiceContext(c)
	defer ctx.Close()

	// 3.5 联动优雅停机宽限期与 SSE 排水通知：
	// 覆盖普通短请求排空 + SSEDrainSeconds + 日志刷盘缓冲，避免默认 5.5s 强杀导致丢日志与粗暴断流。
	proc.SetTimeToForceQuit(time.Duration(max(0, c.SSEDrainSeconds)+20) * time.Second)
	proc.AddWrapUpListener(ctx.BeginSSEDrain)

	// 4. 挂载全局写请求 CSRF 自定义头校验中间件（位于 RegisterHandlers 之前，自动覆盖所有 goctl 生成路由）。
	server.Use(middleware.NewCSRFMiddleware().Handle)

	// 5. 注册所有业务 API 路由（RegisterHandlers 定义在 internal/handler/routes.go，由 goctl 根据 gateway.api 生成）。
	handler.RegisterHandlers(server, ctx)

	// 6. 手动注册运维健康检查接口 GET /healthz（纯文本返回 "ok"，不走业务 JSON 包装，也不写入 gateway.api）。
	server.AddRoute(rest.Route{
		Method: http.MethodGet,
		Path:   "/healthz",
		Handler: func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("ok"))
		},
	})

	fmt.Printf("Starting server at %s:%d...\n", c.Host, c.Port)

	// 7. 启动 HTTP 服务并阻塞监听请求：
	// 显式收敛读头/读体/空闲超时，防慢连接（Slowloris）耗尽连接；
	// WriteTimeout 保持 0，避免切断大模型 SSE 流式长连接（由具体 Handler 自行控制超时）。
	server.StartWithOpts(func(svr *http.Server) {
		// ReadHeaderTimeout：等待客户端发完 HTTP 请求头的最长时间（防慢速请求头攻击 Slowloris）。
		svr.ReadHeaderTimeout = 10 * time.Second
		// ReadTimeout：读取完整 HTTP 请求（请求头 + 请求体）的最长时间（防客户端慢速发 Body 长期占连接）。
		svr.ReadTimeout = 30 * time.Second
		// IdleTimeout：HTTP Keep-Alive 长连接在两次请求之间的最大空闲时间，超时自动断开回收句柄。
		svr.IdleTimeout = 60 * time.Second
	})
}
