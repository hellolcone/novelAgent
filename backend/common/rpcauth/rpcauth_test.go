package rpcauth

import (
	"context"
	"strconv"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestVerifyIncoming(t *testing.T) {
	const secret = "test-shared-secret"
	const method = "/agent.Agent/RunAgent"

	t.Run("valid signature passes", func(t *testing.T) {
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		sig := sign(secret, method, ts)
		ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(
			metaTimestampKey, ts,
			metaSignatureKey, sig,
		))
		if err := verifyIncoming(ctx, secret, method); err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
	})

	assertInternalErr := func(t *testing.T, err error) {
		t.Helper()
		if err == nil {
			t.Fatal("expected internal error, got nil")
		}
		if code := status.Code(err); code != codes.Internal {
			t.Fatalf("expected codes.Internal (must NOT reuse codes.Unauthenticated), got %v (%v)", code, err)
		}
	}

	t.Run("wrong secret rejected", func(t *testing.T) {
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		sig := sign("wrong-secret", method, ts)
		ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(
			metaTimestampKey, ts,
			metaSignatureKey, sig,
		))
		assertInternalErr(t, verifyIncoming(ctx, secret, method))
	})

	t.Run("method mismatch rejected", func(t *testing.T) {
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		sig := sign(secret, "/agent.Agent/ListNovels", ts)
		ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(
			metaTimestampKey, ts,
			metaSignatureKey, sig,
		))
		assertInternalErr(t, verifyIncoming(ctx, secret, method))
	})

	t.Run("expired timestamp rejected", func(t *testing.T) {
		ts := strconv.FormatInt(time.Now().Add(-2*time.Minute).Unix(), 10)
		sig := sign(secret, method, ts)
		ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(
			metaTimestampKey, ts,
			metaSignatureKey, sig,
		))
		assertInternalErr(t, verifyIncoming(ctx, secret, method))
	})

	t.Run("missing metadata rejected", func(t *testing.T) {
		assertInternalErr(t, verifyIncoming(context.Background(), secret, method))
	})

	t.Run("health check exempt", func(t *testing.T) {
		if err := verifyIncoming(context.Background(), secret, "/grpc.health.v1.Health/Check"); err != nil {
			t.Fatalf("expected health check exempt, got %v", err)
		}
	})
}
