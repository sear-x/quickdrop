// Package netutil detects the PC's private LAN IPv4 address for local Wi-Fi transfers.
package netutil

import (
	"errors"
	"net"
	"strings"
)

// Candidate represents a network interface name paired with a candidate IPv4 address.
type Candidate struct {
	Name string
	IP   net.IP
}

var virtualAdapterKeywords = []string{
	"vethernet",
	"wsl",
	"hyper-v",
	"docker",
	"vmware",
	"virtualbox",
	"vbox",
	"tailscale",
	"zerotier",
	"wireguard",
	"vpn",
	"loopback",
	"bluetooth",
}

// DetectLANIP finds the best private IPv4 address on an active non-virtual adapter.
func DetectLANIP() (string, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "", err
	}

	var candidates []Candidate
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		if iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagPointToPoint != 0 {
			continue
		}

		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ip := extractIP(addr)
			if ip == nil || !IsPrivateIPv4(ip) {
				continue
			}
			candidates = append(candidates, Candidate{
				Name: iface.Name,
				IP:   ip,
			})
		}
	}

	preferred := detectPreferredOutboundIP()
	return SelectBestLANIP(candidates, preferred)
}

// SelectBestLANIP scores private IPv4 candidates and returns the best LAN IP.
func SelectBestLANIP(candidates []Candidate, preferredIP net.IP) (string, error) {
	if len(candidates) == 0 {
		return "", errors.New("no active private LAN IPv4 address found")
	}

	pref4 := preferredIP.To4()
	bestIdx := -1
	bestScore := 0

	for i, c := range candidates {
		ip4 := c.IP.To4()
		if ip4 == nil || !IsPrivateIPv4(ip4) {
			continue
		}

		score := scoreCandidate(c.Name, ip4, pref4)
		if bestIdx == -1 || score > bestScore || (score == bestScore && ip4.String() < candidates[bestIdx].IP.To4().String()) {
			bestIdx = i
			bestScore = score
		}
	}

	if bestIdx == -1 {
		return "", errors.New("no active private LAN IPv4 address found")
	}
	return candidates[bestIdx].IP.To4().String(), nil
}

// IsPrivateIPv4 reports whether ip is an RFC 1918 private IPv4 address.
func IsPrivateIPv4(ip net.IP) bool {
	ip4 := ip.To4()
	if ip4 == nil {
		return false
	}
	if ip4[0] == 10 {
		return true
	}
	if ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31 {
		return true
	}
	if ip4[0] == 192 && ip4[1] == 168 {
		return true
	}
	return false
}

func scoreCandidate(name string, ip4, pref4 net.IP) int {
	score := 100
	lower := strings.ToLower(name)

	isVirtual := false
	for _, kw := range virtualAdapterKeywords {
		if strings.Contains(lower, kw) {
			isVirtual = true
			break
		}
	}
	if isVirtual {
		score -= 200
	}

	if strings.Contains(lower, "wi-fi") || strings.Contains(lower, "wifi") || strings.Contains(lower, "wlan") {
		score += 30
	} else if strings.Contains(lower, "ethernet") || strings.HasPrefix(lower, "en") || strings.HasPrefix(lower, "eth") {
		score += 15
	}

	// Prefer common home/hotspot subnet 192.168.x.x over 10.x or 172.16-31.x.
	if ip4[0] == 192 && ip4[1] == 168 {
		score += 20
	} else if ip4[0] == 10 {
		score += 10
	}

	if pref4 != nil && ip4.Equal(pref4) {
		if isVirtual {
			score += 20
		} else {
			score += 80
		}
	}

	return score
}

func detectPreferredOutboundIP() net.IP {
	conn, err := net.Dial("udp4", "1.1.1.1:80")
	if err != nil {
		return nil
	}
	defer conn.Close()

	udpAddr, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok {
		return nil
	}
	return udpAddr.IP
}

func extractIP(addr net.Addr) net.IP {
	switch v := addr.(type) {
	case *net.IPNet:
		return v.IP
	case *net.IPAddr:
		return v.IP
	default:
		return nil
	}
}
