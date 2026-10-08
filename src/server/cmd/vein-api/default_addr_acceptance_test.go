//go:build unix

package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// With VEIN_ADDR unset, serve listens on port 8080 of every interface.
//
// The test must not bind the real port 8080, which another process may hold
// or need. serve reads VEIN_ADDR just before it listens, so when it does, the
// test's getenv lowers this process's open-file limit to zero: the listen then
// fails creating its socket, before it binds anything, and its error names the
// address serve tried. The limit is restored as soon as serve returns.
func TestServeListensOnPort8080WhenVEIN_ADDRIsUnset(t *testing.T) {
	appURL := testdb.New(t).Config().ConnString()

	// The first listen on every interface probes which IP versions the host
	// supports, and caches the answer. Probe now, while sockets can be made,
	// so a probe starved of descriptors cannot leave a wrong answer behind.
	probe, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	if err := probe.Close(); err != nil {
		t.Fatal(err)
	}

	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
		t.Fatal(err)
	}
	// restore puts the limit back on every call, since setting the same limit
	// again is harmless, so no lowering is left in place, however many times
	// the limit was lowered or restored before. If it fails, it stops the
	// process: t.Fatal would end only this test, and with no file descriptor
	// to make, no later test in the process could pass.
	restore := func() {
		if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
			panic(fmt.Sprintf("restore the open-file limit %+v: %v", limit, err))
		}
	}
	t.Cleanup(restore)

	readAddr := false
	getenv := func(key string) string {
		switch key {
		case "VEIN_DATABASE_URL":
			return appURL
		case "VEIN_ADDR":
			readAddr = true
			if err := starveDescriptors(limit); err != nil {
				// Without the starved limit serve would bind the real port
				// 8080, so it gets a free port to fail on instead.
				restore()
				t.Errorf("lower the open-file limit: %v", err)
				return "127.0.0.1:0"
			}
			return "" // unset
		}
		return ""
	}
	err = serveRefused(t, getenv)
	restore()

	if !readAddr {
		t.Fatalf("serve = %v before it read VEIN_ADDR, want it to try to listen", err)
	}
	var opErr *net.OpError
	if !errors.As(err, &opErr) || opErr.Op != "listen" {
		t.Fatalf("serve = %v, want its listen to fail", err)
	}
	if !errors.Is(err, syscall.EMFILE) {
		t.Fatalf("serve = %v, want the listen to fail making its socket, before it binds", err)
	}
	addr, ok := opErr.Addr.(*net.TCPAddr)
	if !ok || addr.Port != 8080 || (addr.IP != nil && !addr.IP.IsUnspecified()) {
		t.Errorf("serve tried to listen on %v (%v), want :8080", opErr.Addr, err)
	}
}

// starveDescriptors lowers the soft open-file limit to zero, under the hard
// limit given, so no new file descriptor can be made, and checks that it
// holds.
func starveDescriptors(limit syscall.Rlimit) error {
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &syscall.Rlimit{Cur: 0, Max: limit.Max}); err != nil {
		return err
	}
	f, err := os.Open(os.DevNull)
	if err == nil {
		_ = f.Close() // only proved a descriptor could still be made
		return errors.New("a file opened under a zero limit")
	}
	if !errors.Is(err, syscall.EMFILE) {
		return err
	}
	return nil
}
