package main

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// With VEIN_ADDR unset, serve listens on port 8080 of every interface, and it
// listens with its own context, so a listen that blocks ends with serve. The
// test hands serve a listen that records its arguments and refuses, so the
// real port 8080 is never bound.
func TestServeListensOnPort8080WhenVEIN_ADDRIsUnset(t *testing.T) {
	appURL := testdb.New(t).Config().ConnString()
	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	defer cancel()

	refused := errors.New("the test refuses to listen")
	type call struct {
		ctx              context.Context
		network, address string
	}
	var calls []call
	listen := func(ctx context.Context, network, address string) (net.Listener, error) {
		calls = append(calls, call{ctx, network, address})
		return nil, refused
	}
	err := serve(ctx, envOf(map[string]string{"VEIN_DATABASE_URL": appURL}), listen, func(addr string) {
		t.Errorf("serve listened on %s, want its listen refused", addr)
	})

	if !errors.Is(err, refused) {
		t.Fatalf("serve = %v, want the listen's error", err)
	}
	if len(calls) != 1 {
		t.Fatalf("serve listened %d times, want once", len(calls))
	}
	if c := calls[0]; c.network != "tcp" || c.address != ":8080" {
		t.Errorf("serve listened on %s %q, want tcp \":8080\"", c.network, c.address)
	}
	if calls[0].ctx.Err() != nil {
		t.Fatal("serve listened with a context that had already ended")
	}
	cancel()
	select {
	case <-calls[0].ctx.Done():
	default:
		t.Error("the context serve listened with did not end with serve's context; want serve to pass its own")
	}
}
