package task

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	ChainScanner "github.com/GMWalletApp/ChainScanner"
	"smusdt/app/conf"
)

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
	s.networks = []scannerNetwork{{Model: conf.Solana, Scanner: "solana"}}
	registry, err := ChainScanner.NewScopedNodeRegistry(t.Context(), s.store, []ChainScanner.Network{{Name: "solana", URL: rpc.URL}})
	if err != nil {
		t.Fatal(err)
	}
	s.registry = registry
	nodes, err := registry.List(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range nodes {
		if n.URL != rpc.URL {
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
	if err != nil || !started.Running || started.Total != 1 {
		t.Fatal("start", started, err)
	}
	s.nodeTests.workers.Wait()
	if p := ChainScannerNodeTestProgress(); p.Running || p.Completed != 1 || p.OK != 1 {
		t.Fatal("lost background result", p)
	}
	nodes, err = ChainScannerAllNodes(t.Context())
	if err != nil || len(nodes) != 1 || nodes[0].Height == nil || *nodes[0].Height != 103 {
		t.Fatal("missing saved height", err)
	}
}

func TestNodeBatchProgressBeyondRequestTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var batch nodeTestBatch
		defer batch.stop()
		nodes := make([]ChainScanner.Node, 154)
		for i := range nodes {
			nodes[i] = ChainScanner.Node{ID: int64(i), Enabled: i != 0}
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
		first, err := batch.start(nodes, probe)
		if err != nil || !first.Running || first.Total != 153 || first.Completed != 0 {
			t.Fatal("start", first, err)
		}
		synctest.Wait()
		if len(calls) != 8 {
			t.Fatal("concurrent probes", len(calls))
		}
		time.Sleep(31 * time.Second)
		mid := batch.snapshot()
		if !mid.Running || mid.Completed != 120 || mid.OK != 117 || mid.Timeout != 1 || mid.Unavailable != 1 || mid.Failed != 1 {
			t.Fatal("unexpected partial results", mid)
		}
		if duplicate, err := batch.start(nodes, probe); err != nil || duplicate != mid {
			t.Fatal("duplicate request restarted the batch", duplicate, err)
		}
		batch.workers.Wait()
		done := batch.snapshot()
		if done.Running || done.Completed != 153 || done.OK != 150 || len(calls) != 153 {
			t.Fatal("incomplete batch", done)
		}
		seen := map[int64]bool{}
		for range done.Total {
			id := <-calls
			if id == 0 || seen[id] {
				t.Fatal("disabled or duplicate node", id)
			}
			seen[id] = true
		}
		next, err := batch.start(nodes[4:5], probe)
		if err != nil || next.ID == first.ID || !next.Running || next.Total != 1 || next.Completed != 0 {
			t.Fatal("new batch", next, err)
		}
		batch.workers.Wait()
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
		if p, err := batch.start(nodes[:1], probe); err != nil || p.Running || p.Total != 0 {
			t.Fatal("empty batch", p, err)
		}
		if _, err := batch.start(nodes, probe); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		batch.stop()
		if p := batch.snapshot(); p.Running || p.Completed != 0 {
			t.Fatal("canceled probe counted as a result", p)
		}
		if _, err := batch.start(nodes, probe); err == nil {
			t.Fatal("started after shutdown")
		}
	})
}
