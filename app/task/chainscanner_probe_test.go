package task

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	ChainScanner "github.com/GMWalletApp/ChainScanner"
	"smusdt/app/conf"
)

func TestNodeProtocolCatalog(t *testing.T) {
	old := scannerService
	scannerService = &chainScannerService{networks: supportedScannerNetworks}
	defer func() { scannerService = old }()

	catalog := ChainScannerNodeProtocols()
	if len(catalog) != len(supportedScannerNetworks) {
		t.Fatal("missing or extra scanner networks", catalog)
	}
	for _, network := range supportedScannerNetworks {
		name := network.Scanner
		for _, p := range ChainScanner.ManagementProtocols()[name] {
			want := NodeProtocol{Name: p, NeedsHistory: ChainScanner.NeedsHistory(name, p)}
			if !slices.Contains(catalog[name], want) {
				t.Fatal(name, want)
			}
		}
	}
	if slices.Contains(catalog["ton"], NodeProtocol{Name: "http"}) ||
		!slices.Contains(catalog["ton"], NodeProtocol{Name: "toncenter-v3"}) ||
		!slices.Contains(catalog["binance"], NodeProtocol{Name: "ws"}) ||
		!slices.Contains(catalog["solana"], NodeProtocol{Name: "ws", NeedsHistory: true}) {
		t.Fatal("wrong management protocols", catalog)
	}
}

func TestNodeProbeDoesNotSaveOrReuseCredentials(t *testing.T) {
	ctx := t.Context()
	var calls atomic.Int32
	rpc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("incorrect credential")
		}
		switch r.URL.Path {
		case "/denied":
			http.Error(w, "test-key", http.StatusUnauthorized)
			return
		case "/limited":
			http.Error(w, "test-key", http.StatusTooManyRequests)
			return
		case "/error":
			http.Error(w, "test-key", http.StatusInternalServerError)
			return
		}
		var req struct {
			ID     int
			Method string
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		result := map[string]string{"eth_chainId": "0x38", "eth_blockNumber": "0x2a"}[req.Method]
		if result == "" {
			t.Errorf("unexpected RPC %q", req.Method)
		}
		json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}))
	defer rpc.Close()

	s := testScannerService(t)
	endpoint := rpc.URL + "/test-path-key"
	registry, err := ChainScanner.NewScopedNodeRegistry(ctx, s.store, []ChainScanner.Network{
		{Name: "binance", Protocol: "http", URL: endpoint, APIKey: "saved-key"}, {Name: "ethereum"},
	})
	if err != nil {
		t.Fatal(err)
	}
	s.registry = registry
	old := scannerService
	scannerService = s
	defer func() { scannerService = old }()
	before, err := registry.List(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	o := ChainScanner.NodeOptions{
		NodeEndpoint: ChainScanner.NodeEndpoint{Network: "binance", Protocol: "http", URL: endpoint},
		Weight:       1, Purpose: "general", APIKey: "test-key",
	}
	got, err := ChainScannerProbeNode(ctx, o, false)
	if err != nil || got.Height != 42 || got.LatencyMS < 0 || calls.Load() != 2 {
		t.Fatal(got, err, calls.Load())
	}
	for _, tc := range []struct{ network, path, want string }{
		{"ethereum", "/test-path-key", "主网不匹配"},
		{"binance", "/denied", "拒绝访问"},
		{"binance", "/limited", "额度"},
		{"binance", "/error", "测试连接失败"},
	} {
		o.Network, o.URL = tc.network, rpc.URL+tc.path
		_, err := ChainScannerProbeNode(ctx, o, true)
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "test-") || strings.Contains(err.Error(), rpc.URL) {
			t.Fatal("wrong probe failure or leaked credentials", tc.network, err)
		}
	}
	o.URL = rpc.URL + "/new-node"
	if got, err := ChainScannerProbeNode(ctx, o, true); err != nil || got.Height != 42 {
		t.Fatal(got, err)
	}
	after, err := registry.List(ctx, "")
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("probe changed the registry", err)
	}
	s.adminToken = "test-admin-token-for-node-probe"
	s.adminHTTP, err = registry.Handler(map[string]string{chainScannerConsumer: "test-consumer-token-for-node-probe"}, s.adminToken)
	if err != nil {
		t.Fatal(err)
	}
	atSave := calls.Load()
	node, err := ChainScannerAddNode(ctx, o, true)
	if err != nil || node.Role != "fallback" || node.Status != "untested" || node.Height != nil || calls.Load() != atSave {
		t.Fatal("saving must not automatically probe", node.Role, node.Status, err)
	}
}

func TestNodeBatchSurvivesAdminDisconnect(t *testing.T) {
	release := make(chan struct{})
	rpc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		var req struct {
			ID     int
			Method string
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		var result any = 103
		if req.Method == "getGenesisHash" {
			result = "5eykt4UsFv8P8NJdTREpY1vzqKqZKvdpKuc147dw2N9d"
		}
		json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}))
	defer rpc.Close()
	s := testScannerService(t)
	s.networks = []scannerNetwork{{Model: conf.Solana, Scanner: "solana"}, {Model: conf.Bsc, Scanner: "binance"}}
	registry, err := ChainScanner.NewScopedNodeRegistry(t.Context(), s.store, []ChainScanner.Network{
		{Name: "solana", URL: rpc.URL}, {Name: "binance", URL: rpc.URL + "/bsc"},
	})
	if err != nil {
		t.Fatal(err)
	}
	s.registry = registry
	nodes, err := registry.List(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range nodes {
		if n.URL != rpc.URL && n.URL != rpc.URL+"/bsc" {
			if err := registry.Delete(t.Context(), n.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	old := scannerService
	scannerService = s
	defer func() { scannerService = old }()
	defer s.nodeTests.stop()
	ctx, cancel := context.WithCancel(t.Context())
	started, err := ChainScannerTestAll(ctx, conf.Solana)
	cancel()
	close(release)
	if err != nil || !started.Running || started.Network != "solana" || started.Total != 1 {
		t.Fatal("start", started, err)
	}
	s.nodeTests.workers.Wait()
	if p := ChainScannerNodeTestProgress(); p.Running || p.Network != "solana" || p.Completed != 1 || p.OK != 1 || p.NetworkCompletedAtMS["solana"] == 0 {
		t.Fatal("lost background result", p)
	}
	nodes, err = ChainScannerNodes(t.Context(), conf.Solana)
	if err != nil || len(nodes) != 1 || nodes[0].Height == nil || *nodes[0].Height != 103 {
		t.Fatal("missing saved height", err)
	}
	nodes, err = ChainScannerNodes(t.Context(), conf.Bsc)
	if err != nil || len(nodes) != 1 || nodes[0].Status != "untested" {
		t.Fatal("unrelated network was tested", nodes, err)
	}
}

func TestNodeBatchNetworkCompletionTimes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var batch nodeTestBatch
		defer batch.stop()
		tron := ChainScanner.NodeEndpoint{Network: "tron"}
		solana := ChainScanner.NodeEndpoint{Network: "solana"}
		nodes := []ChainScanner.Node{
			{ID: 1, NodeEndpoint: tron, Enabled: true},
			{ID: 2, NodeEndpoint: solana, Enabled: true},
			{ID: 3, NodeEndpoint: tron, Enabled: true},
			{ID: 4, NodeEndpoint: solana},
		}
		probe := func(_ context.Context, id int64) (ChainScanner.Node, error) {
			time.Sleep(time.Duration(id) * time.Second)
			if id == 3 {
				return ChainScanner.Node{}, errors.New("node removed")
			}
			return ChainScanner.Node{Status: "ok"}, nil
		}
		if _, err := batch.start("", nodes, probe); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Second)
		synctest.Wait()
		mid := batch.snapshot()
		solanaTime := time.Now().UnixMilli()
		if !mid.Running || mid.Completed != 2 || !reflect.DeepEqual(mid.NetworkCompletedAtMS, map[string]int64{"solana": solanaTime}) {
			t.Fatal("only Solana should have finished", mid)
		}
		batch.workers.Wait()
		done := batch.snapshot()
		if done.Failed != 1 || done.NetworkCompletedAtMS["tron"] != time.Now().UnixMilli() || done.NetworkCompletedAtMS["solana"] != solanaTime {
			t.Fatal("incorrect network completion times", done)
		}
		if len(mid.NetworkCompletedAtMS) != 1 {
			t.Fatal("finishing another network changed an earlier snapshot", mid)
		}
		next, err := batch.start("tron", nodes[:1], probe)
		if err != nil || !reflect.DeepEqual(next.NetworkCompletedAtMS, done.NetworkCompletedAtMS) {
			t.Fatal("new batch lost previous times", next, err)
		}
		batch.workers.Wait()
		after := batch.snapshot()
		if after.NetworkCompletedAtMS["tron"] <= done.NetworkCompletedAtMS["tron"] || after.NetworkCompletedAtMS["solana"] != solanaTime {
			t.Fatal("retesting Tron should update only Tron", after)
		}
	})
}

func TestNodeBatchProgressBeyondRequestTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var batch nodeTestBatch
		defer batch.stop()
		nodes := make([]ChainScanner.Node, 154)
		for i := range nodes {
			nodes[i] = ChainScanner.Node{ID: int64(i), Enabled: i != 0}
			nodes[i].Network = "tron"
		}
		calls := make(chan int64, len(nodes))
		probe := func(ctx context.Context, id int64) (ChainScanner.Node, error) {
			calls <- id
			select {
			case <-ctx.Done():
				return ChainScanner.Node{}, ctx.Err()
			case <-time.After(2 * time.Second):
			}
			switch id {
			case 1:
				return ChainScanner.Node{Status: "timeout"}, nil
			case 2:
				return ChainScanner.Node{Status: "unavailable"}, nil
			case 3:
				return ChainScanner.Node{}, errors.New("node removed")
			default:
				return ChainScanner.Node{Status: "ok"}, nil
			}
		}
		first, err := batch.start("", nodes, probe)
		if err != nil || !first.Running || first.Network != "" || first.Total != 153 || first.Completed != 0 {
			t.Fatal("start", first, err)
		}
		synctest.Wait()
		if len(calls) != 8 {
			t.Fatal("concurrent probes", len(calls))
		}
		time.Sleep(31 * time.Second)
		mid := batch.snapshot()
		if mid.CompletedAtMS != 0 {
			t.Fatal("unfinished batch has a completion time", mid)
		}
		if !mid.Running || mid.Completed != 120 || mid.OK != 117 || mid.Timeout != 1 || mid.Unavailable != 1 || mid.Failed != 1 {
			t.Fatal("unexpected partial results", mid)
		}
		if duplicate, err := batch.start("tron", nodes, probe); err != nil || !reflect.DeepEqual(duplicate, mid) {
			t.Fatal("duplicate request restarted the batch", duplicate, err)
		}
		batch.workers.Wait()
		done := batch.snapshot()
		if done.Running || done.Completed != 153 || done.OK != 150 || len(calls) != 153 {
			t.Fatal("incomplete batch", done)
		}
		if done.CompletedAtMS != time.Now().UnixMilli() {
			t.Fatal("missing or incorrect completion time", done)
		}
		time.Sleep(time.Second)
		if batch.snapshot().CompletedAtMS != done.CompletedAtMS {
			t.Fatal("reading the batch changed its completion time")
		}
		seen := map[int64]bool{}
		for range done.Total {
			id := <-calls
			if id == 0 || seen[id] {
				t.Fatal("disabled or duplicate node", id)
			}
			seen[id] = true
		}
		next, err := batch.start("tron", nodes[4:5], probe)
		if next.CompletedAtMS != 0 {
			t.Fatal("new batch inherited previous completion time", next)
		}
		if err != nil || next.ID == first.ID || !next.Running || next.Network != "tron" || next.Total != 1 || next.Completed != 0 {
			t.Fatal("new batch", next, err)
		}
		batch.workers.Wait()
		if batch.snapshot().CompletedAtMS != time.Now().UnixMilli() {
			t.Fatal("wrong network batch completion time")
		}
		if p := batch.snapshot(); p.Running || p.Completed != 1 || p.OK != 1 || p.Timeout+p.Unavailable+p.Failed != 0 {
			t.Fatal("previous results carried over", p)
		}
	})
}

func TestNodeBatchShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var batch nodeTestBatch
		nodes := []ChainScanner.Node{{ID: 1}, {ID: 2, Enabled: true}}
		probe := func(ctx context.Context, _ int64) (ChainScanner.Node, error) {
			<-ctx.Done()
			return ChainScanner.Node{}, ctx.Err()
		}
		if p, err := batch.start("", nodes[:1], probe); err != nil || p.Running || p.Total != 0 {
			t.Fatal("empty batch", p, err)
		}
		if _, err := batch.start("", nodes, probe); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		batch.stop()
		if p := batch.snapshot(); p.Running || p.Completed != 0 || p.CompletedAtMS != 0 || len(p.NetworkCompletedAtMS) != 0 {
			t.Fatal("canceled probe counted as a result", p)
		}
		if _, err := batch.start("", nodes, probe); err == nil {
			t.Fatal("started after shutdown")
		}
	})
}
