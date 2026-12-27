package task

import (
	"context"
	"errors"
	"sync"
	"time"

	ChainScanner "github.com/GMWalletApp/ChainScanner"
	"smusdt/app/model"
)

type NodeProtocol struct {
	Name         string `json:"name"`
	NeedsHistory bool   `json:"needs_history"`
}

func ChainScannerNodeProtocols() map[string][]NodeProtocol {
	out := make(map[string][]NodeProtocol)
	if scannerService == nil {
		return out
	}
	catalog := ChainScanner.ManagementProtocols()
	for _, network := range scannerService.networks {
		name := network.Scanner
		for _, p := range catalog[name] {
			out[name] = append(out[name], NodeProtocol{Name: p, NeedsHistory: ChainScanner.NeedsHistory(name, p)})
		}
	}
	return out
}

type NodeConnection struct {
	Height    int64 `json:"height"`
	LatencyMS int64 `json:"latency_ms"`
}

func ChainScannerProbeNode(ctx context.Context, options ChainScanner.NodeOptions, fallback bool) (NodeConnection, error) {
	if scannerService == nil {
		return NodeConnection{}, errors.New("ChainScanner 未初始化")
	}
	timeout := 10 * time.Second
	if options.Protocol == "sse" {
		timeout = 25 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := time.Now()
	height, err := scannerService.registry.Probe(ctx, options, fallback)
	if ctx.Err() != nil {
		return NodeConnection{}, errors.New("连接超时或已取消，请检查节点地址和网络后重试")
	}
	if err != nil {
		switch err.Error() {
		case "mainnet mismatch":
			return NodeConnection{}, errors.New("节点与所选主网不匹配，请检查区块网络及对应的接口地址")
		case "invalid TON mainnet response":
			return NodeConnection{}, errors.New("未获取到有效的 TON 主网高度，请检查是否为 TON Center v3 主网接口")
		case "HTTP 401", "HTTP 403", "gRPC Unauthenticated", "gRPC PermissionDenied":
			return NodeConnection{}, errors.New("节点拒绝访问，请检查 API Key、访问权限和 IP 白名单")
		case "HTTP 429", "gRPC ResourceExhausted":
			return NodeConnection{}, errors.New("节点请求受限，请检查供应商额度或稍后重试")
		case "request timed out", "network timeout", "gRPC DeadlineExceeded":
			return NodeConnection{}, errors.New("连接超时，请检查节点地址和网络后重试")
		case "network connection failed":
			return NodeConnection{}, errors.New("无法连接节点，请检查域名、端口和网络")
		}
		return NodeConnection{}, errors.New("测试连接失败，请检查主网、协议、节点地址及 API Key")
	}
	if height < 0 {
		return NodeConnection{}, errors.New("节点返回的高度无效")
	}
	return NodeConnection{Height: height, LatencyMS: time.Since(start).Milliseconds()}, nil
}

type NodeTestProgress struct {
	ID            int64  `json:"id"`
	Network       string `json:"network,omitempty"`
	Running       bool   `json:"running"`
	Total         int    `json:"total"`
	Completed     int    `json:"completed"`
	CompletedAtMS int64  `json:"completed_at_ms,omitempty"`
	OK            int    `json:"ok"`
	Timeout       int    `json:"timeout"`
	Unavailable   int    `json:"unavailable"`
	Failed        int    `json:"failed"`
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
	return s.nodeTests.start(name, nodes, s.registry.Test)
}

func (b *nodeTestBatch) snapshot() NodeTestProgress {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.progress
}

func (b *nodeTestBatch) start(network string, nodes []ChainScanner.Node, test func(context.Context, int64) (ChainScanner.Node, error)) (NodeTestProgress, error) {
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
	b.progress = NodeTestProgress{ID: b.progress.ID + 1, Network: network, Running: true, Total: len(jobs)}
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
		p.CompletedAtMS = time.Now().UnixMilli()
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
