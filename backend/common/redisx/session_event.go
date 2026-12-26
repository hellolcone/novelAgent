package redisx

import "encoding/json"

// SessionInvalidateEvent 通过 Redis Pub/Sub 在 user.rpc 与 gateway 之间广播单点会话失效事件。
type SessionInvalidateEvent struct {
	TokenHash string `json:"hash"`
}

// Marshal 将失效事件序列化为紧凑 JSON 字符串。
func (e SessionInvalidateEvent) Marshal() string {
	b, _ := json.Marshal(e)
	return string(b)
}
