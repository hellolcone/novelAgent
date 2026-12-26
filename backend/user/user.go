package main

import (
	"flag"
	"fmt"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	"novelagent/common/errx"
	"novelagent/common/rpcauth"
	"novelagent/common/rpclog"
	"novelagent/user/internal/config"
	"novelagent/user/internal/server"
	"novelagent/user/internal/svc"
	"novelagent/user/pb"
)

var configFile = flag.String("f", "etc/user.yaml", "the config file")

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	// 关闭 go-zero 默认全量 JSON 请求体统计日志，改由 rpclog 统一脱敏（password/token）并截断
	c.Middlewares.Stat = false
	ctx := svc.NewServiceContext(c)

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		pb.RegisterUserServer(grpcServer, server.NewUserServer(ctx))

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	s.AddUnaryInterceptors(
		rpcauth.UnaryServerInterceptor(c.InternalToken),
		rpclog.UnaryServerInterceptor(c.Middlewares.StatConf.SlowThreshold),
		errx.UnaryServerInterceptor(),
	)
	defer s.Stop()

	fmt.Printf("Starting rpc server at %s...\n", c.ListenOn)
	s.Start()
}
