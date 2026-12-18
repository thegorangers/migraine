//go:build integration

package apply_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/repositories/migraine"
	"github.com/thegorangers/migraine/internal/usecases/apply"
	repairuc "github.com/thegorangers/migraine/internal/usecases/repair"
)

// TestApplyConnectionLossAroundNonTransactionalSQL drives the real apply and
// repair use cases through a TCP proxy that drops the client connection right
// before a CONCURRENTLY statement is forwarded, or right after PostgreSQL has
// sent its ReadyForQuery response (the statement committed, but the revision
// bookkeeping has not run yet).
func TestApplyConnectionLossAroundNonTransactionalSQL(t *testing.T) {
	ctx := context.Background()

	for _, tc := range []struct {
		mode          string
		outcome       repairuc.Outcome
		wantIndex     bool
		wantBookkept  bool
		wantActiveRev int
	}{
		{
			mode:         "before",
			outcome:      repairuc.OutcomeNotCompleted,
			wantIndex:    false,
			wantBookkept: false,
		},
		{
			mode:         "after",
			outcome:      repairuc.OutcomeCompleted,
			wantIndex:    true,
			wantBookkept: true,
		},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			upstreamPool := pool(t)
			upstreamDSN := upstreamPool.Config().ConnString()
			needle := "CREATE INDEX CONCURRENTLY idx_fault_" + tc.mode + " ON base_fault (id); -- fault:" + tc.mode

			dir := finalizedDir(t, map[string]string{
				"0001_base_fault.up.sql":    "CREATE TABLE base_fault (id int);\n",
				"0001_base_fault.down.sql":  "DROP TABLE base_fault;\n",
				"0002_concurrent.up.sql":    needle + "\n",
				"0002_concurrent.down.sql":  "DROP INDEX CONCURRENTLY IF EXISTS idx_fault_" + tc.mode + ";\n",
				"0003_after_fault.up.sql":   "CREATE TABLE after_fault (id int);\n",
				"0003_after_fault.down.sql": "DROP TABLE after_fault;\n",
			})

			proxyDSN, triggered := startPGFaultProxy(t, upstreamDSN, needle, tc.mode)
			proxyPool, err := pgxpool.New(ctx, proxyDSN)
			require.NoError(t, err)
			t.Cleanup(proxyPool.Close)
			proxyRepo := migraine.NewRepo(proxyPool)
			upstreamRepo := migraine.NewRepo(upstreamPool)

			err = apply.New(
				apply.WithRepo(proxyRepo),
				apply.WithMigrationDir(dir),
				apply.WithTag("v1.1.0"),
				apply.WithOutput(io.Discard),
			).Execute(ctx)
			require.Error(t, err, "dropped connection must fail the apply")
			require.True(t, triggered(), "proxy must have intercepted the CONCURRENTLY query")

			var indexExistsNow bool
			require.NoError(t, upstreamPool.QueryRow(ctx,
				"SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE indexname = $1)",
				"idx_fault_"+tc.mode).Scan(&indexExistsNow))
			require.Equal(t, tc.wantIndex, indexExistsNow)
			require.Equal(t, 1, activeRevisionCount(t, upstreamRepo, "0001_base_fault"))
			require.Equal(t, 0, activeRevisionCount(t, upstreamRepo, "0002_concurrent"))
			require.Equal(t, 0, activeRevisionCount(t, upstreamRepo, "0003_after_fault"))

			ops, err := repairuc.New(proxyRepo).List(ctx)
			require.NoError(t, err)
			require.Len(t, ops, 1)
			require.Equal(t, "up", ops[0].Direction)
			require.Equal(t, "0002_concurrent", ops[0].Name)
			require.Equal(t, "v1.1.0", ops[0].Tag)

			// A blind retry through the proxy must be blocked by the marker.
			err = apply.New(
				apply.WithRepo(proxyRepo),
				apply.WithMigrationDir(dir),
				apply.WithTag("v1.1.0"),
				apply.WithOutput(io.Discard),
			).Execute(ctx)
			require.ErrorContains(t, err, "migraine repair list")
			require.Equal(t, 0, activeRevisionCount(t, upstreamRepo, "0003_after_fault"))

			require.NoError(t, repairuc.New(proxyRepo,
				repairuc.WithOutput(io.Discard),
				repairuc.WithConfirmFunc(func(context.Context) bool { return true }),
			).Resolve(ctx, ops[0].ID, tc.outcome))

			require.Equal(t, tc.wantBookkept, activeRevisionCount(t, upstreamRepo, "0002_concurrent") == 1)
			require.Equal(t, 0, countRepairRows(t, upstreamPool))

			// Normal apply now resumes safely and runs the remaining revisions.
			require.NoError(t, apply.New(
				apply.WithRepo(proxyRepo),
				apply.WithMigrationDir(dir),
				apply.WithTag("v1.1.0"),
				apply.WithOutput(io.Discard),
			).Execute(ctx))
			require.Equal(t, 1, activeRevisionCount(t, upstreamRepo, "0002_concurrent"))
			require.Equal(t, 1, activeRevisionCount(t, upstreamRepo, "0003_after_fault"))
		})
	}
}

func countRepairRows(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(context.Background(),
		"SELECT count(*) FROM migraine_repair_operations").Scan(&n))
	return n
}

// startPGFaultProxy forwards PostgreSQL wire traffic to upstreamDSN and drops
// the connection on the query carrying needle: either before forwarding it
// ("before") or immediately after forwarding the server's ReadyForQuery
// packet for that query ("after").
func startPGFaultProxy(t *testing.T, upstreamDSN, needle, mode string) (string, func() bool) {
	t.Helper()

	u, err := url.Parse(upstreamDSN)
	require.NoError(t, err)
	upstreamAddr := u.Host
	if u.Port() == "" {
		upstreamAddr = net.JoinHostPort(u.Hostname(), "5432")
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	var triggered atomic.Bool
	var dropResponse atomic.Bool
	go func() {
		for {
			client, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			go proxyPGConn(client, upstreamAddr, needle, mode, &triggered, &dropResponse)
		}
	}()

	u.Host = ln.Addr().String()
	return u.String(), triggered.Load
}

func proxyPGConn(client net.Conn, upstreamAddr, needle, mode string, triggered, dropResponse *atomic.Bool) {
	defer func() {
		_ = client.Close()
	}()

	upstream, err := net.Dial("tcp", upstreamAddr)
	if err != nil {
		return
	}
	defer func() { _ = upstream.Close() }()

	// Startup phase: optional SSL/GSS request followed by StartupMessage.
	if err := relayPGStartup(client, upstream); err != nil {
		return
	}

	go func() {
		forwardErr := forwardServerUntilDrop(client, upstream, mode, dropResponse)
		if forwardErr != nil || mode == "after" {
			_ = client.Close()
			_ = upstream.Close()
		}
	}()

	for {
		typ, payload, readErr := readPGMessage(client)
		if readErr != nil {
			return
		}
		if typ == 'Q' && bytes.Contains(payload, []byte(needle)) && triggered.CompareAndSwap(false, true) {
			if mode == "before" {
				return
			}
			dropResponse.Store(true)
		}
		if _, writeErr := upstream.Write(encodePGMessage(typ, payload)); writeErr != nil {
			return
		}
	}
}

func relayPGStartup(client, upstream net.Conn) error {
	for {
		var lenBuf [4]byte
		if _, err := io.ReadFull(client, lenBuf[:]); err != nil {
			return err
		}
		size := binary.BigEndian.Uint32(lenBuf[:])
		if size < 8 || size > 1<<20 {
			return errors.New("invalid startup packet size")
		}
		body := make([]byte, size-4)
		if _, err := io.ReadFull(client, body); err != nil {
			return err
		}
		if _, err := upstream.Write(append(lenBuf[:], body...)); err != nil {
			return err
		}
		code := binary.BigEndian.Uint32(body[:4])
		if code != 80877103 && code != 80877104 { // SSLRequest / GSSENCRequest
			return nil
		}
		var reply [1]byte
		if _, err := io.ReadFull(upstream, reply[:]); err != nil {
			return err
		}
		if _, err := client.Write(reply[:]); err != nil {
			return err
		}
	}
}

func readPGMessage(conn net.Conn) (byte, []byte, error) {
	var hdr [5]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil {
		return 0, nil, err
	}
	size := binary.BigEndian.Uint32(hdr[1:5])
	if size < 4 || size > 64<<20 {
		return 0, nil, fmt.Errorf("unexpected message length %d", size)
	}
	payload := make([]byte, size-4)
	_, err := io.ReadFull(conn, payload)
	return hdr[0], payload, err
}

func encodePGMessage(typ byte, payload []byte) []byte {
	out := make([]byte, 5+len(payload))
	out[0] = typ
	binary.BigEndian.PutUint32(out[1:5], uint32(len(payload)+4))
	copy(out[5:], payload)
	return out
}

func forwardServerUntilDrop(client, upstream net.Conn, mode string, dropResponse *atomic.Bool) error {
	for {
		var hdr [5]byte
		if _, err := io.ReadFull(upstream, hdr[:]); err != nil {
			return err
		}
		size := binary.BigEndian.Uint32(hdr[1:5])
		if size < 4 || size > 64<<20 {
			return errors.New("invalid server message length")
		}
		payload := make([]byte, size-4)
		if _, err := io.ReadFull(upstream, payload); err != nil {
			return err
		}
		if _, err := client.Write(append(hdr[:], payload...)); err != nil {
			return err
		}
		if mode == "after" && hdr[0] == 'Z' && dropResponse.CompareAndSwap(true, false) {
			// The non-transactional statement committed; kill the session before
			// the client can send its revision INSERT or marker DELETE.
			return nil
		}
	}
}
