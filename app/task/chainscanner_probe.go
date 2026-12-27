package task

import (
	"context"
	"errors"
	"sync"

	ChainScanner "github.com/GMWalletApp/ChainScanner"
	"smusdt/app/model"
)

type NodeTestProgress struct {
	ID          int64 `json:"id"`
	Running     bool  `json:"running"`
	Total       int   `json:"total"`
	Completed   int   `json:"completed"`
	OK          int   `json:"ok"`
	Timeout     int   `json:"timeout"`
	Unavailable int   `json:"unavailable"`
	Failed      int   `json:"failed"`
}

type nodeTestBatch struct {
	mu       sync.Mutex
	progress NodeTestProgress
	cancel   context.CancelFunc
	workers  sync.WaitGroup
	closed   bool
}

func ChainScannerNodeTestProgress() NodeTestProgress {
	if scannerService == nil {
		return NodeTestProgress{}
	}
	return scannerService.nodeTests.snapshot()
}

func ChainScannerTestAll(ctx context.Context, network model.Network) (NodeTestProgress, error) {
	s := scannerService
	if s == nil {
		return NodeTestProgress{}, errors.New("ChainScanner 未初始化")
	}
	var name string
	if network != "" {
		var ok bool
		name, ok = ChainScannerNetworkName(network)
		if !ok || !scannerNetworkEnabled(s.networks, name) {
			return NodeTestProgress{}, errors.New("不支持的区块网络")
		}
	}
	nodes, err := s.registry.List(ctx, name)
	if err != nil {
		return NodeTestProgress{}, err
	}
	return s.nodeTests.start(nodes, s.registry.Test)
}

func (b *nodeTestBatch) snapshot() NodeTestProgress {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.progress
}

func (b *nodeTestBatch) start(nodes []ChainScanner.Node, test func(context.Context, int64) (ChainScanner.Node, error)) (NodeTestProgress, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return NodeTestProgress{}, errors.New("ChainScanner 正在关闭")
	}
	if b.progress.Running {
		return b.progress, nil
	}
	jobs := make(chan int64, len(nodes))
	for _, node := range nodes {
		if node.Enabled {
			jobs <- node.ID
		}
	}
	close(jobs)
	if len(jobs) == 0 {
		return NodeTestProgress{}, nil
	}

	// The scanner owns the batch. Closing the admin page must not cancel it.
	ctx, cancel := context.WithCancel(context.Background())
	b.cancel = cancel
	b.progress = NodeTestProgress{ID: b.progress.ID + 1, Running: true, Total: len(jobs)}
	for range min(b.progress.Total, 8) {
		b.workers.Add(1)
		go func() {
			defer b.workers.Done()
			for id := range jobs {
				if ctx.Err() != nil {
					return
				}
				node, err := test(ctx, id)
				b.record(node, err)
			}
		}()
	}
	return b.progress, nil
}

func (b *nodeTestBatch) record(node ChainScanner.Node, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	p := &b.progress
	p.Completed++
	switch {
	case errors.Is(err, context.DeadlineExceeded) || err == nil && node.Status == "timeout":
		p.Timeout++
	case err != nil:
		p.Failed++
	case node.Status == "ok":
		p.OK++
	case node.Status == "unavailable":
		p.Unavailable++
	default:
		p.Failed++
	}
	if p.Completed == p.Total {
		p.Running = false
		b.cancel()
	}
}

func (b *nodeTestBatch) stop() {
	b.mu.Lock()
	b.closed = true
	b.progress.Running = false
	if b.cancel != nil {
		b.cancel()
	}
	b.mu.Unlock()
	b.workers.Wait()
}
