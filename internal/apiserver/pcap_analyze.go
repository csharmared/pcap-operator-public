package apiserver

import (
	"bytes"
	"net"
	"os"
	"strings"
)

// pcapContainsIP reports whether any of the given IPs appear as raw address
// bytes in the pcap file. This is a practical heuristic for "meaningful"
// traffic without requiring tcpdump/tshark in the operator image.
func pcapContainsIP(path string, ips []string) (bool, int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, 0, err
	}
	size := info.Size()
	// Global pcap header is 24 bytes; anything at/under that is empty.
	if size <= 24 {
		return false, size, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false, size, err
	}
	for _, raw := range ips {
		ip := net.ParseIP(strings.TrimSpace(raw))
		if ip == nil {
			continue
		}
		if v4 := ip.To4(); v4 != nil {
			if bytes.Contains(data, v4) {
				return true, size, nil
			}
			continue
		}
		if v6 := ip.To16(); v6 != nil && bytes.Contains(data, v6) {
			return true, size, nil
		}
	}
	return false, size, nil
}

func buildHostBPF(ips []string) string {
	parts := make([]string, 0, len(ips))
	for _, raw := range ips {
		ip := net.ParseIP(strings.TrimSpace(raw))
		if ip == nil {
			continue
		}
		parts = append(parts, "host "+ip.String())
	}
	if len(parts) == 0 {
		return ""
	}
	out := parts[0]
	for i := 1; i < len(parts); i++ {
		out += " or " + parts[i]
	}
	return out
}
