package engine

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/GMWalletApp/ChainScanner/internal/chains"
	"github.com/GMWalletApp/ChainScanner/internal/feed"
)

// RecoverSince extends active watches to include pre-subscription payments.
// The coverage marker and the durable work it represents commit together.
// Missing markers on pre-upgrade watches deliberately trigger one recovery.
func (s *Store) RecoverSince(ctx context.Context, consumer string, orders map[feed.Watch]time.Time) error {
	if len(orders) == 0 {
		return nil
	}
	s.demandMu.Lock()
	defer s.demandMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	targets := map[string]int64{}
	for watch, created := range orders {
		addr, err := chains.Canonical(watch.Network, watch.Address)
		if err != nil {
			return err
		}
		if created.UnixMilli() <= 0 {
			return errors.New("invalid order creation time")
		}
		var since sql.NullInt64
		err = tx.QueryRowContext(ctx, "SELECT c.since_ms FROM watches w LEFT JOIN watch_coverage c USING(consumer,network,address) WHERE w.consumer=? AND w.network=? AND w.address=?", consumer, watch.Network, addr).Scan(&since)
		if err != nil {
			return err
		}
		if since.Valid && since.Int64 <= created.UnixMilli() {
			continue
		}
		if _, err = tx.ExecContext(ctx, "UPDATE watches SET from_height=0 WHERE consumer=? AND network=? AND address=?", consumer, watch.Network, addr); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT OR REPLACE INTO watch_coverage VALUES(?,?,?,?)", consumer, watch.Network, addr, created.UnixMilli()); err != nil {
			return err
		}
		if v, ok := targets[watch.Network]; !ok || created.UnixMilli() < v {
			targets[watch.Network] = created.UnixMilli()
		}
	}
	for network, target := range targets {
		var high int64
		if err = tx.QueryRowContext(ctx, "SELECT height FROM cursors WHERE network=?", network).Scan(&high); err != nil {
			return err
		}
		if high < 1 {
			continue
		}
		// A new address needs the full interval even if another recovery is in flight.
		if err = reserveHistory(ctx, tx, network, high, target, s.configured[network].Confirmations); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	for network := range targets {
		s.indexes.Delete(network)
	}
	return nil
}

// Use the same scan gaps, node pool and depth checks as forward scans. Skip
// already reserved work, including partially completed Aptos pages.
func reserveHistory(ctx context.Context, tx *sql.Tx, network string, high, target, depth int64) error {
	width, count := int64(1), int64(16)
	switch network {
	case "aptos":
		width, count = 200, 8
	case "ethereum":
		count = 4
	case "solana":
		width = 2
	}
	// A fresh cursor is the unconfirmed tip. Include at least one eligible
	// block so historical recovery can start even when the tip is stationary.
	low := max(int64(1), high-max(width*count, depth)+1)
	rows, err := tx.QueryContext(ctx, "SELECT first,last FROM scan_gaps WHERE network=? AND last>=? AND first<=? ORDER BY first", network, low, high)
	if err != nil {
		return err
	}
	var busy []chains.Span
	for rows.Next() {
		var span chains.Span
		if err = rows.Scan(&span.First, &span.Last); err != nil {
			rows.Close()
			return err
		}
		busy = append(busy, span)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	next := low
	for _, span := range append(busy, chains.Span{First: high + 1, Last: high + 1}) {
		if span.First < low {
			low = span.First
		}
		for next < span.First {
			end := min(span.First-1, next+width-1)
			if _, err = tx.ExecContext(ctx, "INSERT INTO scan_gaps(network,first,last) VALUES(?,?,?)", network, next, end); err != nil {
				return err
			}
			next = end + 1
		}
		next = span.Last + 1
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO scan_recovery VALUES(?,?,?) ON CONFLICT(network) DO UPDATE SET first=excluded.first,target_ms=min(target_ms,excluded.target_ms)", network, low, target)
	return err
}

// Extend the oldest page before finishGap retires its hash edge. Empty blocks
// and skipped slots provide no time evidence, so keep going across them.
func advanceRecovery(ctx context.Context, tx *sql.Tx, network string, span chains.Span, events []chains.Activity) error {
	var target int64
	err := tx.QueryRowContext(ctx, "SELECT target_ms FROM scan_recovery WHERE network=? AND first=?", network, span.First).Scan(&target)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	done := span.First <= 1
	for _, a := range events {
		if a.TimeMS > 0 && a.TimeMS <= target {
			done = true
			break
		}
	}
	if done {
		_, err = tx.ExecContext(ctx, "DELETE FROM scan_recovery WHERE network=?", network)
		return err
	}
	return reserveHistory(ctx, tx, network, span.First-1, target, 0)
}
