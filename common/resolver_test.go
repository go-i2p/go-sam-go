package common

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// newLookupBridge starts a SAM bridge that resolves name.i2p to destination
// "name", and closes the connection when asked for close.i2p.
func newLookupBridge(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	serve := func(conn net.Conn) {
		defer func() { _ = conn.Close() }()
		lines := bufio.NewScanner(conn)
		for lines.Scan() {
			_, name, isLookup := strings.Cut(lines.Text(), "NAMING LOOKUP NAME=")
			switch {
			case !isLookup:
				_, _ = fmt.Fprint(conn, "HELLO REPLY RESULT=OK VERSION=3.3\n")
			case name == "close.i2p":
				return
			default:
				time.Sleep(10 * time.Millisecond)
				_, _ = fmt.Fprintf(conn, "NAMING REPLY RESULT=OK NAME=%s VALUE=%s\n", name, strings.TrimSuffix(name, ".i2p"))
			}
		}
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go serve(conn)
		}
	}()
	return listener.Addr().String()
}

// TestLookupAfterError verifies that a failed lookup leaves the connection of
// the session open, and that later lookups work.
func TestLookupAfterError(t *testing.T) {
	sam, err := NewSAM(newLookupBridge(t))
	if err != nil {
		t.Fatal(err)
	}
	defer sam.Close()

	if _, err := sam.Lookup("close.i2p"); err == nil {
		t.Fatal("lookup on a closed connection should fail")
	}
	for _, name := range []string{"site", "ME"} {
		addr, err := sam.Lookup(name)
		if err != nil || string(addr) != name {
			t.Errorf("%s: got %q, %v", name, addr, err)
		}
	}
}

// TestLookupConcurrent verifies that lookups at the same time each get their own
// answer.
func TestLookupConcurrent(t *testing.T) {
	sam, err := NewSAM(newLookupBridge(t))
	if err != nil {
		t.Fatal(err)
	}
	defer sam.Close()

	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			want := fmt.Sprintf("site%d", i)
			addr, _, err := sam.ResolveWithOptions(want+".i2p", false)
			if err != nil || string(addr) != want {
				t.Errorf("%s: got %q, %v", want, addr, err)
			}
		}()
	}
	wg.Wait()
}
