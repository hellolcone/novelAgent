package main

import (
	"flag"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/proc"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	"novelagent/agent/internal/config"
	"novelagent/agent/internal/server"
	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
	"novelagent/common/errx"
	"novelagent/common/rpcauth"
	"novelagent/common/rpclog"
)

var configFile = flag.String("f", "etc/agent.yaml", "the config file")

// defaultMethodTimeouts 按编译期 pb 方法常量声明慢接口的默认超时，避免路由散落在多环境 YAML 中。
// 若 YAML 里显式配置了同名 MethodTimeouts，则优先使用 YAML 覆盖值。
func applyDefaultMethodTimeouts(conf *zrpc.RpcServerConf) {
	defaults := []zrpc.MethodTimeoutConf{
		{FullMethod: pb.Agent_TestLLMConfig_FullMethodName, Timeout: 15 * time.Second},
		{FullMethod: pb.Agent_SearchMemory_FullMethodName, Timeout: 30 * time.Second},
		{FullMethod: pb.Agent_AssistNovelSetting_FullMethodName, Timeout: 70 * time.Second},
		{FullMethod: pb.Agent_RunAgent_FullMethodName, Timeout: 15 * time.Minute},
	}
	existing := make(map[string]struct{}, len(conf.MethodTimeouts))
	for _, mt := range conf.MethodTimeouts {
		existing[mt.FullMethod] = struct{}{}
	}
	for _, def := range defaults {
		if _, ok := existing[def.FullMethod]; !ok {
			conf.MethodTimeouts = append(conf.MethodTimeouts, def)
		}
	}
}

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	applyDefaultMethodTimeouts(&c.RpcServerConf)
	// 关闭 go-zero 默认全量 JSON 请求体统计日志，改由 rpclog 统一脱敏并截断超长正文
	c.Middlewares.Stat = false
	ctx := svc.NewServiceContext(c)

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		pb.RegisterAgentServer(grpcServer, server.NewAgentServer(ctx))

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	s.AddUnaryInterceptors(
		rpcauth.UnaryServerInterceptor(c.InternalToken),
		rpclog.UnaryServerInterceptor(c.Middlewares.StatConf.SlowThreshold),
		errx.UnaryServerInterceptor(),
	)
	s.AddStreamInterceptors(
		rpcauth.StreamServerInterceptor(c.InternalToken),
		errx.StreamServerInterceptor(),
	)

	// 延长优雅停机强杀宽限期，确保 gRPC 停止后 MemorySync 有充足时间排空队列
	proc.SetTimeToForceQuit(time.Duration(c.MemorySync.StopTimeoutSeconds+10) * time.Second)

	// 严格串行停机（利用 Go 原生 defer LIFO，避免 ServiceGroup 并发停机导致丢任务与提前关闭 logx）：
	// 1. s.Start() 阻塞运行，收到 SIGTERM 后自动 GracefulStop gRPC，等在途请求全部返回；
	// 2. 先执行 defer ctx.MemorySync.Stop() 排空后台同步队列（此时 logx 尚未关闭）；
	// 3. 最后执行 defer s.Stop() 关闭 logx 日志文件。
	defer s.Stop()
	ctx.MemorySync.StartAsync()
	defer ctx.MemorySync.Stop()

	fmt.Printf("Starting rpc server at %s (memory sync workers=%d)...\n", c.ListenOn, ctx.MemorySync.WorkerCount())
	s.Start()
}
