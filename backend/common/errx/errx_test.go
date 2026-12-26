package errx

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"novelagent/common/dberr"
)

func TestHTTPResult(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   int
		wantMsg    string
	}{
		{
			name:       "invalid param",
			err:        ErrInvalidParam,
			wantStatus: http.StatusBadRequest,
			wantCode:   CodeInvalidParam,
			wantMsg:    "请求参数不合法",
		},
		{
			name:       "unauthenticated",
			err:        ErrUnauthenticated,
			wantStatus: http.StatusUnauthorized,
			wantCode:   CodeUnauthenticated,
			wantMsg:    "请先登录",
		},
		{
			name:       "not found",
			err:        ErrNotFound,
			wantStatus: http.StatusNotFound,
			wantCode:   CodeNotFound,
			wantMsg:    "资源不存在",
		},
		{
			name:       "rate limited",
			err:        ErrTooManyLoginAttempts,
			wantStatus: http.StatusTooManyRequests,
			wantCode:   CodeRateLimited,
			wantMsg:    "登录尝试过于频繁，请 15 分钟后再试",
		},
		{
			name:       "captcha required",
			err:        ErrCaptchaRequired,
			wantStatus: http.StatusBadRequest,
			wantCode:   CodeCaptchaRequired,
			wantMsg:    MsgCaptchaRequired,
		},
		{
			name:       "wrapped grpc not found preserved",
			err:        fmt.Errorf("load novel 42: %w", ErrNotFound),
			wantStatus: http.StatusNotFound,
			wantCode:   CodeNotFound,
			wantMsg:    "资源不存在",
		},
		{
			name:       "raw non-grpc error sanitized",
			err:        errors.New("pq: relation secret_table does not exist"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   CodeInternal,
			wantMsg:    DefaultInternalMsg,
		},
		{
			name:       "grpc internal error sanitized",
			err:        status.Error(codes.Internal, "SQL syntax error near password_hash"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   CodeInternal,
			wantMsg:    DefaultInternalMsg,
		},
		{
			name:       "grpc unavailable mapped to 503",
			err:        status.Error(codes.Unavailable, "connection refused to 127.0.0.1:8082"),
			wantStatus: http.StatusServiceUnavailable,
			wantCode:   CodeUnavailable,
			wantMsg:    DefaultUnavailableMsg,
		},
		{
			name:       "grpc deadline exceeded mapped to 504",
			err:        status.Error(codes.DeadlineExceeded, "context deadline exceeded"),
			wantStatus: http.StatusGatewayTimeout,
			wantCode:   CodeTimeout,
			wantMsg:    DefaultTimeoutMsg,
		},
		{
			name:       "context canceled mapped to 499",
			err:        fmt.Errorf("downstream aborted: %w", context.Canceled),
			wantStatus: HTTPStatusClientClosed,
			wantCode:   CodeCanceled,
			wantMsg:    DefaultCanceledMsg,
		},
		{
			name:       "grpc canceled mapped to 499",
			err:        status.Error(codes.Canceled, "context canceled"),
			wantStatus: HTTPStatusClientClosed,
			wantCode:   CodeCanceled,
			wantMsg:    DefaultCanceledMsg,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotStatus, gotCode, gotMsg := HTTPResult(tc.err)
			if gotStatus != tc.wantStatus || gotCode != tc.wantCode || gotMsg != tc.wantMsg {
				t.Fatalf("got (%d, %d, %q), want (%d, %d, %q)",
					gotStatus, gotCode, gotMsg, tc.wantStatus, tc.wantCode, tc.wantMsg)
			}
		})
	}
}

func TestToGRPC(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode codes.Code
	}{
		{"dberr not found", dberr.ErrNotFound, codes.NotFound},
		{"wrapped dberr not found", fmt.Errorf("novel 1: %w", dberr.ErrNotFound), codes.NotFound},
		{"dberr invalid param", dberr.ErrInvalidParam, codes.InvalidArgument},
		{"dberr duplicate", dberr.ErrDuplicate, codes.AlreadyExists},
		{"wrapped grpc error", fmt.Errorf("ctx: %w", ErrEmailExists), codes.AlreadyExists},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st, ok := status.FromError(ToGRPC(tc.err))
			if !ok || st.Code() != tc.wantCode {
				t.Fatalf("ToGRPC(%v) = (%v, %v), want code %v", tc.err, st.Code(), ok, tc.wantCode)
			}
		})
	}
}
