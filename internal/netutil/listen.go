package netutil

import (
	"fmt"
	"net"
	"strconv"
)

// DefaultPortFallbackAttempts is the number of sequential ports tried before falling back to :0.
const DefaultPortFallbackAttempts = 20

// ListenWithFallback binds a TCP4 listener on host:preferredPort, sequentially trying
// subsequent ports on port-in-use/reserved errors and finally falling back to an OS-assigned port.
func ListenWithFallback(host string, preferredPort, maxAttempts int) (net.Listener, int, bool, error) {
	if preferredPort < 1 || preferredPort > 65535 {
		return nil, 0, false, fmt.Errorf("invalid port %d: must be between 1 and 65535", preferredPort)
	}
	if maxAttempts <= 0 {
		maxAttempts = DefaultPortFallbackAttempts
	}

	var lastErr error
	for i := 0; i < maxAttempts; i++ {
		port := preferredPort + i
		if port > 65535 {
			break
		}
		addr := net.JoinHostPort(host, strconv.Itoa(port))
		ln, err := net.Listen("tcp4", addr)
		if err == nil {
			actualPort, portErr := listenerPort(ln)
			if portErr != nil {
				_ = ln.Close()
				return nil, 0, false, portErr
			}
			return ln, actualPort, i > 0, nil
		}
		if !isPortUnavailableError(err) {
			return nil, 0, false, err
		}
		lastErr = err
	}

	ln, err := net.Listen("tcp4", net.JoinHostPort(host, "0"))
	if err != nil {
		if lastErr != nil {
			return nil, 0, false, fmt.Errorf("could not bind port %d (or fallback): %w", preferredPort, lastErr)
		}
		return nil, 0, false, err
	}
	actualPort, portErr := listenerPort(ln)
	if portErr != nil {
		_ = ln.Close()
		return nil, 0, false, portErr
	}
	return ln, actualPort, true, nil
}

func listenerPort(ln net.Listener) (int, error) {
	tcpAddr, ok := ln.Addr().(*net.TCPAddr)
	if !ok || tcpAddr.Port <= 0 {
		return 0, fmt.Errorf("unexpected listener address %T (%v)", ln.Addr(), ln.Addr())
	}
	return tcpAddr.Port, nil
}
