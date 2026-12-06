package netutil

import (
	"net"
	"testing"
)

func TestIsPrivateIPv4(t *testing.T) {
	cases := []struct {
		ip   string
		want bool
	}{
		{"192.168.1.25", true},
		{"10.0.0.5", true},
		{"172.16.0.1", true},
		{"172.31.255.254", true},
		{"172.15.0.1", false},
		{"172.32.0.1", false},
		{"127.0.0.1", false},
		{"169.254.10.20", false},
		{"8.8.8.8", false},
		{"::1", false},
	}

	for _, tc := range cases {
		got := IsPrivateIPv4(net.ParseIP(tc.ip))
		if got != tc.want {
			t.Errorf("IsPrivateIPv4(%s) = %v, want %v", tc.ip, got, tc.want)
		}
	}
}

func TestSelectBestLANIP(t *testing.T) {
	t.Run("prefers Wi-Fi over virtual adapters", func(t *testing.T) {
		candidates := []Candidate{
			{Name: "vEthernet (WSL (Hyper-V firewall))", IP: net.ParseIP("172.25.16.1")},
			{Name: "Tailscale", IP: net.ParseIP("100.64.0.2")},
			{Name: "Wi-Fi", IP: net.ParseIP("192.168.1.42")},
			{Name: "VMware Network Adapter VMnet8", IP: net.ParseIP("192.168.153.1")},
		}

		got, err := SelectBestLANIP(candidates, net.ParseIP("192.168.1.42"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "192.168.1.42" {
			t.Fatalf("got %s, want 192.168.1.42", got)
		}
	})

	t.Run("prefers real adapter even when preferred IP is virtual", func(t *testing.T) {
		candidates := []Candidate{
			{Name: "vEthernet (Default Switch)", IP: net.ParseIP("172.28.144.1")},
			{Name: "Ethernet", IP: net.ParseIP("192.168.0.15")},
		}

		got, err := SelectBestLANIP(candidates, net.ParseIP("172.28.144.1"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "192.168.0.15" {
			t.Fatalf("got %s, want 192.168.0.15", got)
		}
	})

	t.Run("errors when no private IPv4 candidates exist", func(t *testing.T) {
		if _, err := SelectBestLANIP(nil, nil); err == nil {
			t.Fatal("expected error for empty candidates")
		}
		_, err := SelectBestLANIP([]Candidate{
			{Name: "Public", IP: net.ParseIP("8.8.8.8")},
		}, nil)
		if err == nil {
			t.Fatal("expected error when only non-private IPs exist")
		}
	})
}
