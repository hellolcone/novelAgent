package user

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"

	"novelagent/common/errx"
	"novelagent/common/token"
	"novelagent/gateway/internal/authcache"
	"novelagent/gateway/internal/svc"
	"novelagent/user/pb"
	userclient "novelagent/user/user"
)

type stubUserRpc struct {
	userclient.User
	logoutFn func(ctx context.Context, in *pb.LogoutReq) (*pb.LogoutResp, error)
}

func (s *stubUserRpc) Logout(ctx context.Context, in *pb.LogoutReq, _ ...grpc.CallOption) (*pb.LogoutResp, error) {
	return s.logoutFn(ctx, in)
}

func TestLogoutLogic_EvictsLocalCacheAndRetriesOnTransientFailure(t *testing.T) {
	validTok, err := token.New("sid_")
	if err != nil {
		t.Fatalf("token.New failed: %v", err)
	}

	cache := authcache.New(100, 30*time.Second)
	// 先把该会话预热进网关 L1 正缓存
	_, err = cache.GetOrLoad(context.Background(), validTok, func(_ context.Context) (int64, int64, error) {
		return 88, time.Now().Add(time.Hour).Unix(), nil
	})
	if err != nil {
		t.Fatalf("preload cache failed: %v", err)
	}

	var calls atomic.Int32
	retryDone := make(chan struct{})
	rpcStub := &stubUserRpc{
		logoutFn: func(_ context.Context, in *pb.LogoutReq) (*pb.LogoutResp, error) {
			if in.Token != validTok {
				t.Errorf("unexpected token %q", in.Token)
			}
			if calls.Add(1) == 1 {
				// 首次同步吊销模拟 Redis 瞬断失败
				return nil, errors.New("redis transient timeout")
			}
			close(retryDone)
			return &pb.LogoutResp{}, nil
		},
	}

	svcCtx := &svc.ServiceContext{
		AuthCache: cache,
		UserRpc:   rpcStub,
	}
	logic := NewLogoutLogic(context.Background(), svcCtx)
	logic.retryDelay = 10 * time.Millisecond

	// 1. 即使首次 RPC 失败，Logout 仍应立即返回 nil 错误（配合 ClearSessionCookie 完成浏览器侧干净退出）
	if _, err := logic.Logout(validTok); err != nil {
		t.Fatalf("expected Logout to succeed gracefully on transient RPC error, got: %v", err)
	}

	// 2. 本机 L1 缓存已被同步立即驱逐（不等 Pub/Sub）
	var reloaded atomic.Bool
	_, _ = cache.GetOrLoad(context.Background(), validTok, func(_ context.Context) (int64, int64, error) {
		reloaded.Store(true)
		return 0, 0, errx.ErrUnauthenticated
	})
	if !reloaded.Load() {
		t.Fatal("expected local L1 cache entry to be immediately evicted on Logout")
	}

	// 3. 后台有界协程自动完成第 2 次补偿吊销
	select {
	case <-retryDone:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for async logout retry")
	}
	if calls.Load() != 2 {
		t.Fatalf("expected 1 initial call + 1 async retry = 2 calls, got %d", calls.Load())
	}

	// 4. 空或畸形令牌直接幂等跳过，不触发下游 RPC
	if _, err := logic.Logout("malformed_cookie"); err != nil {
		t.Fatalf("unexpected error on malformed token: %v", err)
	}
	if calls.Load() != 2 {
		t.Fatalf("malformed token must not call UserRpc.Logout, calls=%d", calls.Load())
	}
}
