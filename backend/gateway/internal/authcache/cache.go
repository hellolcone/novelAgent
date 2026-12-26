// Package authcache implements Gateway's L1 in-memory session cache with:
//   - Bounded LRU eviction (protects memory against unbounded growth)
//   - Short local TTL (default 30s, clamped to session's max_expires_at)
//   - singleflight request coalescing on L1 misses
//   - Redis Pub/Sub subscriber for millisecond-level kick/logout invalidation by tokenHash
package authcache

import (
	"container/list"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/threading"
	"golang.org/x/sync/singleflight"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"novelagent/common/errx"
	"novelagent/common/redisx"
	"novelagent/common/token"
)

const (
	// defaultMaxEntries L1 正缓存默认最大条目数，超出时按 LRU 淘汰最久未用条目，防止内存无限膨胀
	defaultMaxEntries = 50000
	// defaultLocalTTL L1 正缓存默认有效期（30 秒），既能挡住高频重复校验，又能顺带做滑动续期节流
	defaultLocalTTL = 30 * time.Second

	// defaultMaxNegEntries 与正缓存物理隔离的无效 Token 负缓存默认容量上限（4096 条），杜绝假 Token 挤占正常在线用户缓存
	defaultMaxNegEntries = 4096
	// defaultNegTTL 无效 Token 负缓存存活时长（5 秒），拦截前端失效并发请求与固定假 Token 高频穿透
	defaultNegTTL = 5 * time.Second
)

// cacheEntry 表示 L1 正缓存中的单条有效会话记录（以 tokenHash 为键）。
type cacheEntry struct {
	hash         string // 会话令牌的 SHA-256 哈希（不在内存中存明文 token），也是 items map 的键
	userID       int64  // 该会话对应的用户 ID
	maxExpiresAt int64  // 会话绝对最长过期时间（Unix 秒级时间戳，如登录起 30 天），超过后立即失效
	cacheExpAt   int64  // 本条 L1 缓存自身的过期时间（Unix 秒级时间戳，取 min(now+localTTL, maxExpiresAt)）
}

// negEntry 表示独立负缓存中的单条无效令牌记录（仅缓存明确的 401 Unauthenticated，不缓存网络抖动等 5xx）。
type negEntry struct {
	hash       string // 无效令牌的 SHA-256 哈希
	cacheExpAt int64  // 负缓存过期时间（Unix 秒级时间戳，默认 now+5s）
}

// validatedResult 用于 singleflight 合并并发回源时，在多个等待协程之间传递校验结果。
type validatedResult struct {
	userID       int64 // 回源校验通过后返回的用户 ID
	maxExpiresAt int64 // 回源返回的会话绝对最长过期时间（Unix 秒级时间戳）
}

// Cache 是 Gateway 进程内的 L1 会话缓存（正缓存与负缓存物理隔离），配合 Redis Pub/Sub 实现跨实例实时失效。
type Cache struct {
	mu         sync.Mutex               // 保护正/负两个独立 LRU 与索引表的互斥锁
	maxEntries int                      // L1 正缓存最大容量上限（条目数）
	localTTL   time.Duration            // 单条 L1 正缓存的本地存活时长（默认 30s）
	lru        *list.List               // 正缓存双向链表（队头最新、队尾最老）
	items      map[string]*list.Element // 正缓存索引：tokenHash -> *cacheEntry 节点

	maxNegEntries int                      // 独立负缓存最大容量上限（默认 4096，满额仅在负缓存内部淘汰，绝不挤占正缓存）
	negTTL        time.Duration            // 独立负缓存存活时长（默认 5s）
	negLRU        *list.List               // 负缓存双向链表
	negItems      map[string]*list.Element // 负缓存索引：tokenHash -> *negEntry 节点
	purgeGen      uint64                   // 全表清空代次版本号（受 mu 保护）：仅 Purge() 递增，拦截重连前的全部在途回源脏写
	inFlight      map[string]bool          // 在途回源失效标记（受 mu 保护）：key 为正在回源的 tokenHash，true 表示回源期间收到精准失效

	sf     singleflight.Group // 并发合并器：同一 tokenHash 在 L1 未命中瞬间并发回源时，仅发 1 次 UserRpc
	nowFn  func() time.Time   // 获取当前时间的函数（默认 time.Now，便于单元测试注入可控时钟）
	subMu  sync.Mutex         // 保护 Pub/Sub 订阅器启停生命周期
	subWG  sync.WaitGroup     // 追踪后台 Pub/Sub 监听协程退出，确保 Close 优雅回收
	cancel context.CancelFunc // 取消函数：Gateway 停机时用于通知 Pub/Sub 后台监听协程退出
	rdb    *goredis.Client    // 专用于订阅 Redis Pub/Sub 失效频道的独立长连接客户端（全进程仅 1 条）
}

// New 创建 L1 会话缓存实例（自动初始化与正缓存物理隔离的短 TTL 负缓存池）。
func New(maxEntries int, localTTL time.Duration) *Cache {
	if maxEntries <= 0 {
		maxEntries = defaultMaxEntries
	}
	if localTTL <= 0 {
		localTTL = defaultLocalTTL
	}
	return &Cache{
		maxEntries:    maxEntries,
		localTTL:      localTTL,
		lru:           list.New(),
		items:         make(map[string]*list.Element, 1024),
		maxNegEntries: defaultMaxNegEntries,
		negTTL:        defaultNegTTL,
		negLRU:        list.New(),
		negItems:      make(map[string]*list.Element, 256),
		inFlight:      make(map[string]bool, 64),
		nowFn:         time.Now,
	}
}

// GetOrLoad 先查 L1 正缓存与独立负缓存；均未命中时通过 singleflight 合并并发请求并回源 loader 校验与续期。
func (c *Cache) GetOrLoad(
	ctx context.Context,
	rawToken string,
	loader func(ctx context.Context) (userID int64, maxExpiresAt int64, err error),
) (int64, error) {
	h := token.Hash(rawToken)
	now := c.nowFn().Unix()

	if uid, negHit, ok := c.lookup(h, now); ok {
		return uid, nil
	} else if negHit {
		return 0, errx.ErrUnauthenticated
	}

	v, err, _ := c.sf.Do(h, func() (any, error) {
		// 双检并在同一把锁内登记在途回源状态与当前 purgeGen，精准隔离单 Token 失效与其他正常用户的回源写入
		uid, negHit, ok, startPurgeGen := c.beginLoad(h, c.nowFn().Unix())
		if ok {
			return validatedResult{userID: uid}, nil
		}
		if negHit {
			return nil, errx.ErrUnauthenticated
		}
		finished := false
		defer func() {
			if !finished {
				c.endInFlight(h)
			}
		}()

		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		uid, maxExp, loadErr := loader(loadCtx)
		if loadErr != nil {
			// 仅对明确的 401 Unauthenticated 写入独立负缓存；5xx / 超时等瞬时故障绝不负缓存，避免误踢在线用户
			if isUnauthenticatedErr(loadErr) {
				c.setNegative(h, c.nowFn().Unix())
			}
			return nil, loadErr
		}
		finished = true
		c.set(h, uid, maxExp, c.nowFn().Unix(), startPurgeGen)
		return validatedResult{userID: uid, maxExpiresAt: maxExp}, nil
	})
	if err != nil {
		return 0, err
	}
	return v.(validatedResult).userID, nil
}

func isUnauthenticatedErr(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, errx.ErrUnauthenticated) || status.Code(err) == codes.Unauthenticated
}

// lookup 按 tokenHash 依次查询正缓存与独立负缓存。
func (c *Cache) lookup(hash string, nowUnix int64) (userID int64, negHit bool, posHit bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lookupLocked(hash, nowUnix)
}

// beginLoad 在 singleflight 内加锁双检缓存；若仍未命中，则登记 inFlight[hash]=false 并返回当前 purgeGen。
func (c *Cache) beginLoad(hash string, nowUnix int64) (userID int64, negHit bool, posHit bool, purgeGen uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if uid, neg, pos := c.lookupLocked(hash, nowUnix); pos || neg {
		return uid, neg, pos, c.purgeGen
	}
	c.inFlight[hash] = false
	return 0, false, false, c.purgeGen
}

func (c *Cache) endInFlight(hash string) {
	c.mu.Lock()
	delete(c.inFlight, hash)
	c.mu.Unlock()
}

func (c *Cache) lookupLocked(hash string, nowUnix int64) (userID int64, negHit bool, posHit bool) {
	if elem, ok := c.items[hash]; ok {
		entry := elem.Value.(*cacheEntry)
		if nowUnix >= entry.cacheExpAt || (entry.maxExpiresAt > 0 && nowUnix >= entry.maxExpiresAt) {
			c.removeElementLocked(elem)
		} else {
			c.lru.MoveToFront(elem)
			return entry.userID, false, true
		}
	}

	if negElem, ok := c.negItems[hash]; ok {
		neg := negElem.Value.(*negEntry)
		if nowUnix >= neg.cacheExpAt {
			c.removeNegElementLocked(negElem)
		} else {
			c.negLRU.MoveToFront(negElem)
			return 0, true, false
		}
	}

	return 0, false, false
}

// set 写入或更新 L1 正缓存（过期时间不超过 maxExpiresAt），并清理该 hash 的在途标记；
// 若回源期间发生过全表 Purge（c.purgeGen != expectedPurgeGen）或该 hash 收到精准失效，放弃写入以防已吊销 Token 被脏写回缓存。
func (c *Cache) set(hash string, userID, maxExpiresAt, nowUnix int64, expectedPurgeGen uint64) {
	cacheExp := nowUnix + int64(c.localTTL.Seconds())
	if maxExpiresAt > 0 && maxExpiresAt < cacheExp {
		cacheExp = maxExpiresAt
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	invalidated := c.inFlight[hash]
	delete(c.inFlight, hash)

	if cacheExp <= nowUnix || c.purgeGen != expectedPurgeGen || invalidated {
		return
	}

	if negElem, ok := c.negItems[hash]; ok {
		c.removeNegElementLocked(negElem)
	}

	if elem, ok := c.items[hash]; ok {
		old := elem.Value.(*cacheEntry)
		old.userID = userID
		old.maxExpiresAt = maxExpiresAt
		old.cacheExpAt = cacheExp
		c.lru.MoveToFront(elem)
		return
	}

	entry := &cacheEntry{
		hash:         hash,
		userID:       userID,
		maxExpiresAt: maxExpiresAt,
		cacheExpAt:   cacheExp,
	}
	elem := c.lru.PushFront(entry)
	c.items[hash] = elem

	for c.lru.Len() > c.maxEntries {
		back := c.lru.Back()
		if back == nil {
			break
		}
		c.removeElementLocked(back)
	}
}

// setNegative 将已确认无效的 tokenHash 写入物理隔离的负缓存池，超出 maxNegEntries 时仅淘汰最老的负缓存条目。
func (c *Cache) setNegative(hash string, nowUnix int64) {
	if c.maxNegEntries <= 0 || c.negTTL <= 0 {
		return
	}
	negExp := nowUnix + max(1, int64(c.negTTL.Seconds()))

	c.mu.Lock()
	defer c.mu.Unlock()

	if elem, ok := c.negItems[hash]; ok {
		old := elem.Value.(*negEntry)
		old.cacheExpAt = negExp
		c.negLRU.MoveToFront(elem)
		return
	}

	elem := c.negLRU.PushFront(&negEntry{
		hash:       hash,
		cacheExpAt: negExp,
	})
	c.negItems[hash] = elem

	for c.negLRU.Len() > c.maxNegEntries {
		back := c.negLRU.Back()
		if back == nil {
			break
		}
		c.removeNegElementLocked(back)
	}
}

// InvalidateToken 按 tokenHash 精确删除 L1 正缓存条目；若该 hash 恰好在途回源则仅标记该 hash 失效，绝不影响其他用户。
func (c *Cache) InvalidateToken(hash string) {
	if hash == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if elem, ok := c.items[hash]; ok {
		c.removeElementLocked(elem)
	}
	if _, loading := c.inFlight[hash]; loading {
		c.inFlight[hash] = true
	}
}

// Purge 清空全部 L1 正缓存与负缓存，并递增全表清空版本号 purgeGen（用于 Pub/Sub 断线重连后兜底防脏数据）。
func (c *Cache) Purge() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.purgeGen++
	c.lru.Init()
	clear(c.items)
	c.negLRU.Init()
	clear(c.negItems)
}

// removeElementLocked 从正缓存双向链表和 items map 中同步删除节点（调用方必须已持有 c.mu 锁）。
func (c *Cache) removeElementLocked(elem *list.Element) {
	entry := elem.Value.(*cacheEntry)
	c.lru.Remove(elem)
	delete(c.items, entry.hash)
}

// removeNegElementLocked 从负缓存双向链表和 negItems map 中同步删除节点（调用方必须已持有 c.mu 锁）。
func (c *Cache) removeNegElementLocked(elem *list.Element) {
	entry := elem.Value.(*negEntry)
	c.negLRU.Remove(elem)
	delete(c.negItems, entry.hash)
}

// SubscriberOptions 定义 Gateway 订阅 Redis Pub/Sub 会话失效频道的连接配置（支持 ACL 用户名、逻辑库与 TLS）。
type SubscriberOptions struct {
	Addr      string
	Username  string
	Password  string
	DB        int
	EnableTLS bool
}

// BuildRedisOptions 根据订阅配置构造 go-redis 客户端连接参数（抽离纯函数便于单元测试）。
func BuildRedisOptions(opts SubscriberOptions) *goredis.Options {
	ro := &goredis.Options{
		Addr:     strings.TrimSpace(opts.Addr),
		Username: strings.TrimSpace(opts.Username),
		Password: opts.Password,
		DB:       opts.DB,
	}
	if opts.EnableTLS {
		ro.TLSConfig = &tls.Config{
			MinVersion: tls.VersionTLS12,
		}
	}
	return ro
}

// StartSubscriberWithOpts 按完整连接参数（含 ACL 用户名、DB、TLS）启动后台协程订阅 Redis Pub/Sub 失效频道。
func (c *Cache) StartSubscriberWithOpts(opts SubscriberOptions) {
	if strings.TrimSpace(opts.Addr) == "" {
		return
	}
	c.subMu.Lock()
	defer c.subMu.Unlock()
	if c.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	rdb := goredis.NewClient(BuildRedisOptions(opts))
	c.cancel = cancel
	c.rdb = rdb

	c.subWG.Add(1)
	threading.GoSafe(func() {
		defer c.subWG.Done()
		c.subscribeLoop(ctx, rdb)
	})
}

// subscribeLoop 常驻后台监听 Redis Pub/Sub 失效频道，支持断线指数退避重连并在重连后清空 L1 防脏数据。
func (c *Cache) subscribeLoop(ctx context.Context, rdb *goredis.Client) {
	backoff := time.Second
	connectedOnce := false

	for {
		if ctx.Err() != nil {
			return
		}
		pubsub := rdb.Subscribe(ctx, redisx.ChannelAuthSessionInvalidate)
		if _, err := pubsub.Receive(ctx); err != nil {
			_ = pubsub.Close()
			if ctx.Err() != nil {
				return
			}
			logx.Errorf("[authcache] Redis Pub/Sub 订阅失败，%s 后重试: %v", backoff, err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			if backoff < 10*time.Second {
				backoff *= 2
			}
			continue
		}

		backoff = time.Second
		if connectedOnce {
			// 外层重建订阅后清空本机 L1，防止断线窗口内漏掉的踢人/退出事件残留
			c.Purge()
			logx.Infof("[authcache] Redis Pub/Sub 重连成功，已清空 L1 会话缓存")
		}
		connectedOnce = true

		// 必须使用 ChannelWithSubscriptions：go-redis/v9 的 Channel() 在断线时会在库内部静默重连而不关闭 ch，
		// 只有 ChannelWithSubscriptions 会在每次自动重连并重新 SUBSCRIBE 成功后推送 *goredis.Subscription 事件。
		// 首次订阅确认已被上方 pubsub.Receive(ctx) 消费，因此此处收到的每一次 subscribe 事件均代表发生过断线重连。
		ch := pubsub.ChannelWithSubscriptions()
		for {
			select {
			case <-ctx.Done():
				_ = pubsub.Close()
				return
			case raw, ok := <-ch:
				if !ok {
					_ = pubsub.Close()
					goto reconnect
				}
				c.handlePubSubItem(raw)
			}
		}

	reconnect:
		if ctx.Err() != nil {
			return
		}
		logx.Errorf("[authcache] Redis Pub/Sub 连接中断，准备重连")
	}
}

// handlePubSubItem 分发 ChannelWithSubscriptions 收到的事件：业务失效消息精准删除，重连订阅确认则清空 L1。
func (c *Cache) handlePubSubItem(raw any) {
	switch v := raw.(type) {
	case *goredis.Message:
		c.handleEvent(v.Payload)
	case *goredis.Subscription:
		if v.Kind == "subscribe" {
			c.Purge()
			logx.Infof("[authcache] Redis Pub/Sub 自动重连并重新订阅成功，已清空 L1 会话缓存")
		}
	}
}

// handleEvent 解析单条 Pub/Sub 广播消息（{"hash":"..."}）并精准删除本机 L1 缓存；内置 recover 防止异常消息中断监听。
func (c *Cache) handleEvent(payload string) {
	defer func() {
		if r := recover(); r != nil {
			logx.Errorf("[authcache] 处理 Pub/Sub 失效事件发生 panic，已拦截继续监听: %v", r)
		}
	}()
	var evt redisx.SessionInvalidateEvent
	if err := json.Unmarshal([]byte(payload), &evt); err != nil {
		return
	}
	c.InvalidateToken(evt.TokenHash)
}

// Close 停止 Pub/Sub 订阅，等待后台监听协程退出后释放 Redis 客户端。
func (c *Cache) Close() {
	c.subMu.Lock()
	cancel := c.cancel
	rdb := c.rdb
	c.cancel = nil
	c.rdb = nil
	c.subMu.Unlock()

	if cancel != nil {
		cancel()
	}
	c.subWG.Wait()
	if rdb != nil {
		_ = rdb.Close()
	}
}
