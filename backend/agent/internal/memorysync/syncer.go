// Package memorysync 提供基于 chapter_id 哈希分片的章节长期记忆后台同步 worker 池，
// 支持单章串行合并去重、多章并行处理与优雅退出。
package memorysync

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/rescue"
	"github.com/zeromicro/go-zero/core/threading"
)

const (
	// DefaultWorkers 默认后台分片 worker 数量。
	DefaultWorkers = 4
	// DefaultStopTimeout 默认优雅退出等待队列排空的最长时长。
	DefaultStopTimeout = 15 * time.Second
	// perJobTimeout 单章记忆同步（含可选大模型摘要生成 60s + 并发批量向量化 + 事务落库）的最长耗时。
	perJobTimeout = 120 * time.Second
)

// Options 控制单次章节记忆同步要执行的动作。
type Options struct {
	SaveSummary     bool // 是否同步章节摘要（kind='summary'）
	GenerateSummary bool // SaveSummary=true 时，是否调用对话模型重新生成摘要并回写 chapters.summary
	SaveChunks      bool // 是否将正文按自然段切块同步（kind='chunk'）
}

// Job 表示一条待执行的章节记忆同步任务（仅携带标识，由 worker 执行时回库拉取最新正文，
// 既避免全书重建时把大段正文塞入内存队列，也能在章节已删除时及时跳过）。
type Job struct {
	UserID    int64
	NovelID   int64
	ChapterID int64
	Opts      Options
}

// Handler 执行单条章节记忆同步任务。
type Handler func(ctx context.Context, job Job)

type shard struct {
	mu      sync.Mutex
	pending map[int64]Job
	order   []int64
	notify  chan struct{}
}

// Syncer 管理固定数量的哈希分片 worker，支持异步启动与优雅排空停机。
type Syncer struct {
	shards      []*shard
	stopTimeout time.Duration
	handler     Handler

	lifecycleMu sync.Mutex
	started     bool
	stopOnce    sync.Once
	stopping    atomic.Bool
	stopCh      chan struct{}
	drainCtx    context.Context
	drainCancel context.CancelFunc
	wg          sync.WaitGroup
}

// New 创建章节记忆同步器；workers <= 0 时使用 DefaultWorkers，stopTimeout <= 0 时使用 DefaultStopTimeout。
func New(workers int, stopTimeout time.Duration, handler Handler) *Syncer {
	if workers <= 0 {
		workers = DefaultWorkers
	}
	if stopTimeout <= 0 {
		stopTimeout = DefaultStopTimeout
	}

	shards := make([]*shard, workers)
	for i := range shards {
		shards[i] = &shard{
			pending: make(map[int64]Job),
			notify:  make(chan struct{}, 1),
		}
	}

	drainCtx, drainCancel := context.WithCancel(context.Background())
	return &Syncer{
		shards:      shards,
		stopTimeout: stopTimeout,
		handler:     handler,
		stopCh:      make(chan struct{}),
		drainCtx:    drainCtx,
		drainCancel: drainCancel,
	}
}

// WorkerCount 返回当前分片 worker 数量。
func (s *Syncer) WorkerCount() int {
	return len(s.shards)
}

// StartAsync 非阻塞启动所有分片 worker（配合 defer Stop() 实现严格串行优雅停机）。
func (s *Syncer) StartAsync() {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	if s.started || s.stopping.Load() {
		return
	}
	s.started = true
	logx.Infof("memorysync starting %d sharded workers", len(s.shards))
	s.wg.Add(len(s.shards))
	for _, sh := range s.shards {
		shardRef := sh
		threading.GoSafe(func() {
			s.runShard(shardRef)
		})
	}
}

// Stop 停止接收新任务，通知所有分片 worker 排空 pending 队列并在 stopTimeout 内优雅退出。
func (s *Syncer) Stop() {
	s.stopOnce.Do(func() {
		s.lifecycleMu.Lock()
		s.stopping.Store(true)
		// 逐片短暂加锁作为内存屏障，等待所有正在 shard 锁内执行 Enqueue 的调用完成，再关闭 stopCh 通知排空
		for _, sh := range s.shards {
			sh.mu.Lock()
			sh.mu.Unlock()
		}
		close(s.stopCh)
		s.lifecycleMu.Unlock()

		done := make(chan struct{})
		threading.GoSafe(func() {
			s.wg.Wait()
			close(done)
		})

		timer := time.NewTimer(s.stopTimeout)
		defer timer.Stop()
		select {
		case <-done:
			logx.Info("memorysync stopped gracefully (all pending jobs drained)")
		case <-timer.C:
			s.drainCancel()
			logx.Errorf("memorysync stop timed out after %s; canceling in-flight jobs", s.stopTimeout)
		}
		s.drainCancel()
	})
}

// Enqueue 将章节同步任务按 chapter_id 哈希分片入队；同章节未消费前自动合并去重（标志位逻辑或）。
func (s *Syncer) Enqueue(userID, novelID, chapterID int64, opts Options) bool {
	if s == nil || novelID <= 0 || chapterID <= 0 || (!opts.SaveSummary && !opts.SaveChunks) {
		return false
	}

	sh := s.shardFor(chapterID)
	sh.mu.Lock()
	if s.stopping.Load() {
		sh.mu.Unlock()
		logx.Infof("memorysync is stopping, dropping enqueue for chapter_id=%d", chapterID)
		return false
	}
	if prev, exists := sh.pending[chapterID]; exists {
		opts.SaveSummary = prev.Opts.SaveSummary || opts.SaveSummary
		opts.GenerateSummary = prev.Opts.GenerateSummary || opts.GenerateSummary
		opts.SaveChunks = prev.Opts.SaveChunks || opts.SaveChunks
	} else {
		sh.order = append(sh.order, chapterID)
	}
	sh.pending[chapterID] = Job{
		UserID:    userID,
		NovelID:   novelID,
		ChapterID: chapterID,
		Opts:      opts,
	}
	sh.mu.Unlock()

	select {
	case sh.notify <- struct{}{}:
	default:
	}
	return true
}

// Cancel 取消尚未开始执行的同章节排队任务（如章节已被删除时调用，避免无效排队与外部 LLM 开销）。
func (s *Syncer) Cancel(chapterID int64) {
	if s == nil || chapterID <= 0 {
		return
	}
	sh := s.shardFor(chapterID)
	sh.mu.Lock()
	delete(sh.pending, chapterID)
	sh.mu.Unlock()
}

func (s *Syncer) shardFor(chapterID int64) *shard {
	idx := int(chapterID % int64(len(s.shards)))
	if idx < 0 {
		idx = -idx
	}
	return s.shards[idx]
}

func (s *Syncer) pop(sh *shard) (Job, bool) {
	sh.mu.Lock()
	defer sh.mu.Unlock()

	for len(sh.order) > 0 {
		id := sh.order[0]
		sh.order = sh.order[1:]
		if len(sh.order) == 0 {
			sh.order = nil
		}
		if job, ok := sh.pending[id]; ok {
			delete(sh.pending, id)
			return job, true
		}
	}
	sh.order = nil
	return Job{}, false
}

func (s *Syncer) runShard(sh *shard) {
	defer s.wg.Done()
	for {
		select {
		case <-sh.notify:
			s.drainShard(sh)
		case <-s.stopCh:
			s.drainShard(sh)
			return
		}
	}
}

func (s *Syncer) drainShard(sh *shard) {
	for {
		if s.drainCtx.Err() != nil {
			return
		}
		job, ok := s.pop(sh)
		if !ok {
			return
		}
		s.execJob(job)
	}
}

func (s *Syncer) execJob(job Job) {
	if s.handler == nil {
		return
	}
	defer rescue.Recover()

	ctx, cancel := context.WithTimeout(s.drainCtx, perJobTimeout)
	defer cancel()
	s.handler(ctx, job)
}
