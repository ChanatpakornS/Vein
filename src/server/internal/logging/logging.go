// Package logging is how Vein's server writes logs. Every line goes through
// Debug, Info, Warn or Error, which take the request's context, so a line
// carries the fields the request gathered (see Scope and Set) without the
// caller passing them.
//
// Logs never hold a secret or a person's personal data. Wrap a value in
// Secret or PII to keep it out, give a type a LogValue method (see
// slog.LogValuer) to choose what of it is logged, and the handler New
// returns blanks any field whose key is on the denylist (see Options). A
// person is traced by their internal ID, never by their staff ID, name,
// phone, email or LINE user ID.
package logging

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"
)

// Debug logs msg at level DEBUG, with args as key-value pairs as slog takes
// them.
func Debug(ctx context.Context, msg string, args ...any) {
	write(ctx, slog.LevelDebug, msg, args)
}

// Info logs msg at level INFO, with args as key-value pairs as slog takes
// them.
func Info(ctx context.Context, msg string, args ...any) {
	write(ctx, slog.LevelInfo, msg, args)
}

// Warn logs msg at level WARN, with args as key-value pairs as slog takes
// them.
func Warn(ctx context.Context, msg string, args ...any) {
	write(ctx, slog.LevelWarn, msg, args)
}

// Error logs msg at level ERROR with err under the key "err", which a nil
// err leaves out, then args as key-value pairs as slog takes them.
func Error(ctx context.Context, msg string, err error, args ...any) {
	if err != nil {
		args = append([]any{"err", err}, args...)
	}
	write(ctx, slog.LevelError, msg, args)
}

// write logs one record through ctx's logger, with ctx's fields first.
func write(ctx context.Context, level slog.Level, msg string, args []any) {
	l := loggerOf(ctx)
	if !l.Enabled(ctx, level) {
		return
	}
	r := slog.NewRecord(time.Now(), level, msg, 0)
	r.AddAttrs(fieldsOf(ctx)...)
	r.Add(args...)
	// A handler that cannot write has nowhere to report it.
	_ = l.Handler().Handle(ctx, r)
}

type loggerKey struct{}

// WithLogger returns ctx with l as the logger Debug, Info, Warn and Error
// write through. Without one they use slog.Default.
func WithLogger(ctx context.Context, l *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey{}, l)
}

func loggerOf(ctx context.Context) *slog.Logger {
	if l, ok := ctx.Value(loggerKey{}).(*slog.Logger); ok && l != nil {
		return l
	}
	return slog.Default()
}

// scope holds fields every line logged with a context in it carries. Set
// changes a scope in place, so a context taken before the change carries
// it too: a request's scope learns its user after the handler has its
// context.
type scope struct {
	parent *scope
	mu     sync.Mutex
	attrs  []slog.Attr
}

type scopeKey struct{}

// Scope returns ctx with a new, empty scope for Set to add fields to, such
// as one for each request. Fields of a scope ctx already has stay.
func Scope(ctx context.Context) context.Context {
	parent, _ := ctx.Value(scopeKey{}).(*scope)
	return context.WithValue(ctx, scopeKey{}, &scope{parent: parent})
}

// With returns ctx with args, key-value pairs as slog takes them, added to
// the fields of every line logged with it, as Scope then Set would.
func With(ctx context.Context, args ...any) context.Context {
	ctx = Scope(ctx)
	Set(ctx, args...)
	return ctx
}

// Set adds args, key-value pairs as slog takes them, to the fields of ctx's
// innermost scope, replacing a field of the same key. Without a scope it
// does nothing.
func Set(ctx context.Context, args ...any) {
	s, ok := ctx.Value(scopeKey{}).(*scope)
	if !ok {
		return
	}
	r := slog.NewRecord(time.Time{}, 0, "", 0)
	r.Add(args...)
	s.mu.Lock()
	defer s.mu.Unlock()
	r.Attrs(func(a slog.Attr) bool {
		i := slices.IndexFunc(s.attrs, func(b slog.Attr) bool { return b.Key == a.Key })
		if i >= 0 {
			s.attrs[i] = a
		} else {
			s.attrs = append(s.attrs, a)
		}
		return true
	})
}

// fieldsOf returns the fields of ctx's scopes, the outermost first.
func fieldsOf(ctx context.Context) []slog.Attr {
	var chain []*scope
	for s, _ := ctx.Value(scopeKey{}).(*scope); s != nil; s = s.parent {
		chain = append(chain, s)
	}
	var attrs []slog.Attr
	for i := len(chain) - 1; i >= 0; i-- {
		s := chain[i]
		s.mu.Lock()
		attrs = append(attrs, s.attrs...)
		s.mu.Unlock()
	}
	return attrs
}
