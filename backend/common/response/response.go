// Package response writes the unified JSON envelope: {"code":0,"msg":"ok","data":...}.
package response

import (
	"net/http"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/rest/httpx"

	"novelagent/common/errx"
)

type Body struct {
	Code int         `json:"code"`
	Msg  string      `json:"msg"`
	Data interface{} `json:"data"`
}

// WriteError 按统一 JSON 信封格式写入错误响应：{"code":...,"msg":...,"data":null}。
func WriteError(w http.ResponseWriter, r *http.Request, httpStatus, bizCode int, msg string) {
	httpx.WriteJsonCtx(r.Context(), w, httpStatus, Body{Code: bizCode, Msg: msg, Data: nil})
}

// NotFoundHandler 返回路由未匹配（HTTP 404）的统一 JSON 兜底处理器。
func NotFoundHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, r, http.StatusNotFound, errx.CodeNotFound, "接口不存在")
	})
}

// NotAllowedHandler 返回请求方法不支持（HTTP 405）的统一 JSON 兜底处理器。
func NotAllowedHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, r, http.StatusMethodNotAllowed, errx.CodeInvalidParam, "不支持的请求方法")
	})
}

// Handle is used by every handler to reply.
func Handle(w http.ResponseWriter, r *http.Request, resp interface{}, err error) {
	if err != nil {
		httpStatus, bizCode, msg := errx.HTTPResult(err)
		if httpStatus >= http.StatusInternalServerError {
			logx.WithContext(r.Context()).Errorf("http %s %s internal error: %v", r.Method, r.URL.Path, err)
		}
		WriteError(w, r, httpStatus, bizCode, msg)
		return
	}
	if resp == nil {
		resp = struct{}{}
	}
	httpx.OkJsonCtx(r.Context(), w, Body{Code: errx.CodeOK, Msg: "ok", Data: resp})
}
