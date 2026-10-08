package db_test

import (
	"context"
	"slices"
	"sync"

	"github.com/jackc/pgx/v5"
)

// eventLog records, in the order they happen, the statements a pool's
// connections start, as the pool's pgx.QueryTracer, and the hooks a test
// adds, each under the backend PID of its connection. A pool's hooks and the
// statements they run happen one after another on the connection, so the log
// shows their order.
type eventLog struct {
	mu     sync.Mutex
	events []traceEvent
}

type traceEvent struct {
	pid  uint32
	what string
}

// add records what under conn's backend PID.
func (l *eventLog) add(conn *pgx.Conn, what string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, traceEvent{pid: conn.PgConn().PID(), what: what})
}

// of returns, in order, what was recorded under backend pid.
func (l *eventLog) of(pid uint32) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []string
	for _, e := range l.events {
		if e.pid == pid {
			out = append(out, e.what)
		}
	}
	return out
}

// TraceQueryStart records the statement's SQL.
func (l *eventLog) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	l.add(conn, data.SQL)
	return ctx
}

// TraceQueryEnd records nothing.
func (l *eventLog) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// after returns what follows the last entry equal to what in events, or nil
// and false if there is none.
func after(events []string, what string) ([]string, bool) {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i] == what {
			return slices.Clone(events[i+1:]), true
		}
	}
	return nil, false
}
