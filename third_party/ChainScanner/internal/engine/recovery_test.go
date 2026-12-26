package engine

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/GMWalletApp/ChainScanner/internal/chains"
	"github.com/GMWalletApp/ChainScanner/internal/feed"
)

var errHistoryUnavailable = errors.New("missing history")

type historySource struct {
	head, fail, paid int64
	address          string
	calls            map[int64]int
}

func (s *historySource) Head(context.Context) (int64, error) { return s.head, nil }
func (s *historySource) Close()                              {}
func (s *historySource) Read(_ context.Context, from, to int64) (int64, []chains.Activity, error) {
	s.calls[from]++
	if from == s.fail && s.calls[from] == 1 {
		return 0, nil, errHistoryUnavailable
	}
	if from == 97 {
		return to, nil, nil
	}
	rows := []chains.Activity{{Height: from, TimeMS: from * 1000}}
	if s.paid >= from && s.paid <= to {
		rows = append(rows, chains.Activity{Height: s.paid, TimeMS: s.paid * 1000, TxID: "payment", Addresses: []string{s.address}})
	}
	return to, rows, nil
}

func TestRecoverSinceThroughGapsAndRestart(t *testing.T) {
	for _, tc := range []struct {
		name                      string
		high, paid, failed, depth int64
		existing                  bool
	}{
		{"ethereum", 100, 94, 93, 12, false}, {"polygon", 100, 91, 85, 20, true}, {"aptos", 10000, 7400, 8401, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			path := filepath.Join(t.TempDir(), "scanner.sqlite")
			cfg := chains.Network{Name: tc.name, Confirmations: tc.depth}
			open := func() *Store {
				s, err := Open(path)
				if err != nil {
					t.Fatal(err)
				}
				ConfigureNetworks(s, map[string]chains.Network{tc.name: cfg}, func(context.Context, string) (int64, error) { return tc.high, nil })
				return s
			}
			s := open()
			defer func() { s.Close() }()
			addr, err := chains.Canonical(tc.name, wallet)
			if err != nil {
				t.Fatal(err)
			}
			watch := feed.Watch{Network: tc.name, Address: addr}
			if _, err := s.Subscribe(ctx, "test", []feed.Watch{watch}); err != nil {
				t.Fatal(err)
			}
			if tc.existing {
				if _, err = s.db.Exec("DELETE FROM watch_coverage"); err != nil {
					t.Fatal(err)
				}
			}
			recover := func() {
				if err := s.RecoverSince(ctx, "test", map[feed.Watch]time.Time{watch: time.Unix(tc.paid-1, 0)}); err != nil {
					t.Fatal(err)
				}
			}
			recover()
			src := &historySource{head: tc.high + tc.depth - 1, fail: tc.failed, paid: tc.paid, address: addr, calls: map[int64]int{}}
			if _, err = s.Step(ctx, cfg, src); err != nil && !errors.Is(err, errHistoryUnavailable) {
				t.Fatal(err)
			}
			if err = s.Close(); err != nil {
				t.Fatal(err)
			}
			s = open()
			recover()
			for range 10 {
				if _, err = s.Step(ctx, cfg, src); err != nil && !errors.Is(err, errHistoryUnavailable) {
					t.Fatal(err)
				}
			}
			if h, err := s.Height(ctx, tc.name); err != nil || h != tc.high {
				t.Fatalf("height=%d, err=%v, calls=%v", h, err, src.calls)
			}
			if src.calls[tc.failed] < 2 {
				t.Fatalf("missing retry: %v", src.calls)
			}
			d, err := s.PendingNetwork(ctx, "test", tc.name, 0)
			if err != nil || d == nil || d.Activity.Height != tc.paid || d.Activity.Confirmations < tc.depth {
				t.Fatalf("payment=%v, err=%v, reads=%v", d, err, src.calls)
			}
			if err = s.Ack(ctx, "test", d.ID); err != nil {
				t.Fatal(err)
			}
			clear(src.calls)
			recover()
			if _, err = s.Step(ctx, cfg, src); err != nil || len(src.calls) != 0 {
				t.Fatal("restarted completed recovery", err, src.calls)
			}
			if d, err = s.PendingNetwork(ctx, "test", tc.name, 0); err != nil || d != nil {
				t.Fatal("duplicate delivery", d, err)
			}
		})
	}
}

func TestRecoveryAddsAddressWithoutRewindingOtherWatches(t *testing.T) {
	ctx := t.Context()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg := chains.Network{Name: "ethereum", Confirmations: 12}
	ConfigureNetworks(s, map[string]chains.Network{cfg.Name: cfg}, func(context.Context, string) (int64, error) { return 100, nil })
	first := feed.Watch{Network: cfg.Name, Address: wallet}
	second := feed.Watch{Network: cfg.Name, Address: "0x9999999999999999999999999999999999999999"}
	for _, ws := range [][]feed.Watch{{first}, {first, second}} {
		if _, err = s.Subscribe(ctx, "test", ws); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.RecoverSince(ctx, "test", map[feed.Watch]time.Time{second: time.Unix(97, 0)}); err != nil {
		t.Fatal(err)
	}
	src := &historySource{head: 110, paid: 100, address: second.Address, calls: map[int64]int{}}
	if _, err = s.Step(ctx, cfg, src); err != nil || src.calls[100] != 0 {
		t.Fatal("shallow block scanned", err, src.calls)
	}
	src.head = 111
	if _, err = s.Step(ctx, cfg, src); err != nil || src.calls[100] != 1 {
		t.Fatal(err, src.calls)
	}
	d, err := s.PendingNetwork(ctx, "test", cfg.Name, 0)
	if err != nil || d == nil || d.Activity.Confirmations != 12 {
		t.Fatal(d, err)
	}
	if err = s.RetryLater(ctx, "test", d.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if other, err := s.PendingNetwork(ctx, "test", cfg.Name, 0); err != nil || other != nil {
		t.Fatal(other, err)
	}
	if err = s.RetryLater(ctx, "test", d.ID, time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if again, err := s.PendingNetwork(ctx, "test", cfg.Name, 0); err != nil || again == nil || again.ID != d.ID {
		t.Fatal(again, err)
	}
}

func TestRecoveryDoesNotRequeueOtherWallet(t *testing.T) {
	ctx := t.Context()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg := chains.Network{Name: "ethereum", Confirmations: 1}
	ConfigureNetworks(s, map[string]chains.Network{cfg.Name: cfg}, func(context.Context, string) (int64, error) { return 100, nil })
	first := feed.Watch{Network: cfg.Name, Address: wallet}
	second := feed.Watch{Network: cfg.Name, Address: "0x9999999999999999999999999999999999999999"}
	src := &historySource{head: 100, paid: 99, address: first.Address, calls: map[int64]int{}}
	for step, w := range []feed.Watch{first, second} {
		if _, err = s.Subscribe(ctx, "test", []feed.Watch{first, w}); err != nil {
			t.Fatal(err)
		}
		if err = s.RecoverSince(ctx, "test", map[feed.Watch]time.Time{w: time.Unix(98, 0)}); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			if _, err = s.Step(ctx, cfg, src); err != nil {
				t.Fatal(err)
			}
		}
		d, err := s.PendingNetwork(ctx, "test", cfg.Name, 0)
		if err != nil {
			t.Fatal(err)
		}
		if step == 0 {
			if d == nil {
				t.Fatal("missing first delivery")
			}
			if err = s.Ack(ctx, "test", d.ID); err != nil {
				t.Fatal(err)
			}
		} else if d != nil {
			t.Fatal("second address replayed a previously acknowledged transaction")
		}
	}
	if src.calls[99] < 2 {
		t.Fatal("new address did not rescan original block")
	}
}

func TestRecoveryReopenDuringDrain(t *testing.T) {
	ctx := t.Context()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg := chains.Network{Name: "ethereum", Confirmations: 12}
	ConfigureNetworks(s, map[string]chains.Network{cfg.Name: cfg}, func(context.Context, string) (int64, error) { return 100, nil })
	w := feed.Watch{Network: cfg.Name, Address: wallet}
	for range 2 {
		if _, err = s.Reconcile(ctx, "test", []feed.Watch{w}); err != nil {
			t.Fatal(err)
		}
		if err = s.RecoverSince(ctx, "test", map[feed.Watch]time.Time{w: time.Unix(98, 0)}); err != nil {
			t.Fatal(err)
		}
		if _, err = s.Reconcile(ctx, "test", nil); err != nil {
			t.Fatal(err)
		}
	}
	if !s.Draining(cfg.Name) {
		t.Fatal("missing drain")
	}
}
