package netutil

import (
	"net"
	"strconv"
	"testing"
)

func TestListenWithFallback(t *testing.T) {
	t.Run("uses preferred port when free", func(t *testing.T) {
		probe, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		freePort := probe.Addr().(*net.TCPAddr).Port
		_ = probe.Close()

		ln, gotPort, fellBack, err := ListenWithFallback("127.0.0.1", freePort, 5)
		if err != nil {
			t.Fatalf("ListenWithFallback: %v", err)
		}
		defer ln.Close()

		if gotPort != freePort || fellBack {
			t.Fatalf("got port=%d fellBack=%v, want port=%d fellBack=false", gotPort, fellBack, freePort)
		}
	})

	t.Run("falls back to next sequential port when preferred is busy", func(t *testing.T) {
		busy1, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer busy1.Close()

		preferred := busy1.Addr().(*net.TCPAddr).Port
		ln, gotPort, fellBack, err := ListenWithFallback("127.0.0.1", preferred, 5)
		if err != nil {
			t.Fatalf("ListenWithFallback: %v", err)
		}
		defer ln.Close()

		if !fellBack || gotPort <= preferred {
			t.Fatalf("got port=%d fellBack=%v, want > %d and fellBack=true", gotPort, fellBack, preferred)
		}
	})

	t.Run("falls back to ephemeral port when sequential window is exhausted", func(t *testing.T) {
		busy1, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer busy1.Close()
		p1 := busy1.Addr().(*net.TCPAddr).Port

		busy2, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(p1+1)))
		if err != nil {
			t.Skipf("adjacent port %d unavailable for test setup: %v", p1+1, err)
		}
		defer busy2.Close()

		ln, gotPort, fellBack, err := ListenWithFallback("127.0.0.1", p1, 2)
		if err != nil {
			t.Fatalf("ListenWithFallback: %v", err)
		}
		defer ln.Close()

		if !fellBack || gotPort <= 0 || gotPort == p1 || gotPort == p1+1 {
			t.Fatalf("got port=%d fellBack=%v, want ephemeral fallback != %d/%d", gotPort, fellBack, p1, p1+1)
		}
	})

	t.Run("rejects invalid ports", func(t *testing.T) {
		for _, bad := range []int{0, -1, 65536} {
			if _, _, _, err := ListenWithFallback("127.0.0.1", bad, 5); err == nil {
				t.Fatalf("expected error for port %d", bad)
			}
		}
	})
}
