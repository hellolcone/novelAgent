package memorysync

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSyncerShardingAndGracefulStop(t *testing.T) {
	var processed atomic.Int32
	var active atomic.Int32
	var maxConcurrent atomic.Int32

	syncer := New(4, 3*time.Second, func(_ context.Context, _ Job) {
		cur := active.Add(1)
		for {
			prev := maxConcurrent.Load()
			if cur <= prev || maxConcurrent.CompareAndSwap(prev, cur) {
				break
			}
		}
		time.Sleep(40 * time.Millisecond)
		active.Add(-1)
		processed.Add(1)
	})

	if syncer.WorkerCount() != 4 {
		t.Fatalf("expected 4 workers, got %d", syncer.WorkerCount())
	}

	syncer.StartAsync()
	// 给不同分片投递 8 个不同章节，验证并行消费且 Stop 会等全部排空
	for id := int64(1); id <= 8; id++ {
		if !syncer.Enqueue(10, 100, id, Options{SaveChunks: true}) {
			t.Fatalf("expected enqueue chapter %d to succeed", id)
		}
	}

	// 短暂等待让多个 worker 进入并发执行后再触发 Stop
	time.Sleep(15 * time.Millisecond)
	syncer.Stop()

	if got := processed.Load(); got != 8 {
		t.Fatalf("expected all 8 jobs drained on Stop, got %d", got)
	}
	if maxConcurrent.Load() < 2 {
		t.Fatalf("expected parallel execution across shards, maxConcurrent=%d", maxConcurrent.Load())
	}
	if syncer.Enqueue(10, 100, 99, Options{SaveChunks: true}) {
		t.Fatalf("expected enqueue rejected after Stop")
	}
}

func TestSyncerMergesOptionsForSameChapter(t *testing.T) {
	var got Job
	var mu sync.Mutex
	block := make(chan struct{})

	syncer := New(4, 3*time.Second, func(_ context.Context, job Job) {
		if job.ChapterID == 1 {
			<-block
			return
		}
		mu.Lock()
		got = job
		mu.Unlock()
	})

	syncer.StartAsync()
	// 章节 1 和 章节 5 落在同一分片 (1%4 == 5%4 == 1)，用章节 1 暂时占住分片
	syncer.Enqueue(1, 100, 1, Options{SaveChunks: true})
	time.Sleep(15 * time.Millisecond)

	// 同一章节 5 连续入队两次，验证布尔选项按逻辑或合并
	syncer.Enqueue(1, 100, 5, Options{SaveSummary: true, GenerateSummary: true})
	syncer.Enqueue(1, 100, 5, Options{SaveChunks: true})

	close(block)
	syncer.Stop()

	mu.Lock()
	defer mu.Unlock()
	if got.NovelID != 100 || got.ChapterID != 5 {
		t.Fatalf("expected novel=100 chapter=5, got %+v", got)
	}
	if !got.Opts.SaveSummary || !got.Opts.GenerateSummary || !got.Opts.SaveChunks {
		t.Fatalf("expected merged options all true, got %+v", got.Opts)
	}
}

func TestSyncerCancelDropsPendingJob(t *testing.T) {
	var ran []int64
	var mu sync.Mutex
	block := make(chan struct{})

	syncer := New(4, 3*time.Second, func(_ context.Context, job Job) {
		if job.ChapterID == 1 {
			<-block
			return
		}
		mu.Lock()
		ran = append(ran, job.ChapterID)
		mu.Unlock()
	})

	syncer.StartAsync()
	// 章节 1、5、9 落在同一分片 (id%4 == 1)
	syncer.Enqueue(1, 100, 1, Options{SaveChunks: true})
	time.Sleep(15 * time.Millisecond)

	syncer.Enqueue(1, 100, 5, Options{SaveChunks: true})
	syncer.Enqueue(1, 100, 9, Options{SaveChunks: true})
	syncer.Cancel(5)

	close(block)
	syncer.Stop()

	mu.Lock()
	defer mu.Unlock()
	if len(ran) != 1 || ran[0] != 9 {
		t.Fatalf("expected only chapter 9 to run after canceling 5, got %v", ran)
	}
}

func TestSyncerRecoversFromPanic(t *testing.T) {
	var okRan atomic.Bool
	syncer := New(2, 3*time.Second, func(_ context.Context, job Job) {
		if job.ChapterID == 1 {
			panic("simulated panic")
		}
		okRan.Store(true)
	})

	syncer.StartAsync()
	// 章节 1 和章节 3 在同一分片，章节 1 panic 后 worker 应存活并继续处理章节 3
	syncer.Enqueue(1, 100, 1, Options{SaveChunks: true})
	time.Sleep(15 * time.Millisecond)
	syncer.Enqueue(1, 100, 3, Options{SaveChunks: true})
	syncer.Stop()

	if !okRan.Load() {
		t.Fatalf("expected worker to recover from panic and process subsequent job")
	}
}
