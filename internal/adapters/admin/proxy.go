package admin

import (
	"fmt"
	"net"
	"net/http"
	"strings"
)

func parseTrustedProxies(raw string) ([]*net.IPNet, error) {
	var result []*net.IPNet
	for _, value := range strings.Split(raw, ",") {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		_, network, err := net.ParseCIDR(value)
		if err != nil {
			return nil, fmt.Errorf("admin trusted proxy %q: %w", value, err)
		}
		ones, bits := network.Mask.Size()
		if ones == 0 && (bits == net.IPv4len*8 || bits == net.IPv6len*8) {
			return nil, fmt.Errorf("admin trusted proxy %q: unrestricted networks are not allowed", value)
		}
		result = append(result, network)
	}
	return result, nil
}

func (s *Server) requestIP(r *http.Request) string {
	remote := remoteIP(r.RemoteAddr)
	if remote == nil || !s.isTrustedProxy(remote) {
		if remote != nil {
			return remote.String()
		}
		return r.RemoteAddr
	}
	if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); forwarded != "" {
		if candidate, valid := s.forwardedClientIP(remote, forwarded); valid {
			return candidate.String()
		}
		return remote.String()
	}
	if candidate := net.ParseIP(strings.TrimSpace(r.Header.Get("CF-Connecting-IP"))); candidate != nil {
		return candidate.String()
	}
	return remote.String()
}

func (s *Server) forwardedClientIP(remote net.IP, value string) (net.IP, bool) {
	current := remote
	parts := strings.Split(value, ",")
	for index := len(parts) - 1; index >= 0; index-- {
		if !s.isTrustedProxy(current) {
			return current, true
		}
		candidate := net.ParseIP(strings.TrimSpace(parts[index]))
		if candidate == nil {
			return nil, false
		}
		current = candidate
	}
	return current, true
}

func (s *Server) isTrustedProxy(ip net.IP) bool {
	for _, network := range s.trustedProxies {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

func remoteIP(address string) net.IP {
	host, _, err := net.SplitHostPort(address)
	if err == nil {
		return net.ParseIP(host)
	}
	return net.ParseIP(address)
}
