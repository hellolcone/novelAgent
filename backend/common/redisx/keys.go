// Package redisx 统一管理全项目 Redis Key 命名空间，以及基于 go-zero 原生 RedisLock 的通用看门狗自动续期工具。
package redisx

import (
	"fmt"
	"strconv"
)

// KeyPrefix 枚举全项目所有 Redis Key 前缀（强类型常量），集中声明避免跨模块撞名。
type KeyPrefix string

const (
	// 用户与认证域（user.rpc / gateway）
	KeyAuthSession      KeyPrefix = "auth:sess:"
	KeyAuthUserSessions KeyPrefix = "auth:user:"
	KeyAuthLoginAcc     KeyPrefix = "auth:login:acc:"    // 按账号记录 15 分钟失败计数、阶梯等级与安全 IP 自救次数
	KeyAuthLoginIPTry   KeyPrefix = "auth:login:iptry:"  // 单 IP 每分钟登录尝试计数（最多 15 次，挡在查库与 bcrypt 之前）
	KeyAuthLoginIPFail  KeyPrefix = "auth:login:ipfail:" // 单 IP 15 分钟内累计密码错误/未知邮箱计数（满 20 次封禁该 IP 15 分钟）
	KeyAuthLoginIPBan   KeyPrefix = "auth:login:ipban:"  // 单 IP 登录临时封禁标记（15 分钟，挡在查库与 bcrypt 之前）
	KeyAuthRegIP        KeyPrefix = "auth:reg:ip:"       // 单 IP 每日成功注册账号计数（接入人机验证后每天最多 20 个）
	KeyAuthRegTry       KeyPrefix = "auth:reg:try:"      // 单 IP 15 分钟内注册尝试计数（最多 20 次，挡在 bcrypt 之前）
	KeyAuthCaptcha      KeyPrefix = "auth:captcha:"      // 图形算术验证码答案（一次性原子核销，TTL 3 分钟）
	KeyAuthCaptchaIP    KeyPrefix = "auth:captcha:ip:"   // 单 IP 每分钟领取验证码次数上限（最多 30 次，防刷生图耗 CPU）

	// ChannelAuthSessionInvalidate 为会话失效 Pub/Sub 广播频道（user.rpc 发布，gateway 订阅并清理 L1 缓存）
	ChannelAuthSessionInvalidate = "auth:sess:invalidate"

	// Gateway 公开接口统一 IP 限流域
	KeyGatewayPublicRateLimit KeyPrefix = "rl:pub:"

	// Agent 协作与防重域（agent.rpc）
	KeyAgentRunLock     KeyPrefix = "agent:run:lock:"
	KeyAgentCreateDedup KeyPrefix = "agent:dedup:"
	KeyAgentLLMConfig   KeyPrefix = "agent:llmcfg:"
)

// DedupAction 枚举创建类接口短窗防重动作标识。
type DedupAction string

const (
	DedupCreateNovel          DedupAction = "create_novel"
	DedupCreateChapter        DedupAction = "create_chapter"
	DedupCreateCharacter      DedupAction = "create_character"
	DedupCreatePipelinePreset DedupAction = "create_pipeline_preset"
)

// Key 拼接前缀与字符串后缀。
func (p KeyPrefix) Key(suffix string) string {
	return string(p) + suffix
}

// Int64Key 拼接前缀与 int64 标识（如 user_id）。
func (p KeyPrefix) Int64Key(id int64) string {
	return string(p) + strconv.FormatInt(id, 10)
}

// AgentRunLockKey 返回指定用户的 RunAgent 单用户并发锁 key。
func AgentRunLockKey(userID int64) string {
	return KeyAgentRunLock.Int64Key(userID)
}

// AgentDedupKey 返回指定创建动作的短窗防重 key。
func AgentDedupKey(action DedupAction, userID int64, fingerprint string) string {
	return fmt.Sprintf("%s%s:%d:%s", KeyAgentCreateDedup, action, userID, fingerprint)
}
