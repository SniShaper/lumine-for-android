package core

import (
	"fmt"
	"net"
	"net/netip"
	"strings"

	E "github.com/lzpls/enimul/internal/errors"
	"github.com/lzpls/enimul/internal/log"
)

// parseNAT64Prefix validates the /96 layout required by mapNAT64Addr.
func parseNAT64Prefix(prefix string) (netip.Prefix, error) {
	prefix = strings.TrimSpace(prefix)
	if !strings.Contains(prefix, "/") {
		prefix += "/96"
	}
	p, err := netip.ParsePrefix(prefix)
	if err != nil || !p.Addr().Is6() || p.Addr().Is4In6() || p.Bits() != 96 || p != p.Masked() {
		return netip.Prefix{}, fmt.Errorf("invalid NAT64 /96 prefix %q", prefix)
	}
	return p, nil
}

func mapNAT64Addr(ipStr string, prefix string) (string, bool) {
	if strings.TrimSpace(prefix) == "" {
		return ipStr, true
	}
	p, err := parseNAT64Prefix(prefix)
	if err != nil {
		return ipStr, false
	}
	parsedIP := net.ParseIP(ipStr)
	if parsedIP == nil {
		return ipStr, true
	}
	ipv4 := parsedIP.To4()
	if ipv4 == nil {
		return ipStr, false
	}
	mapped := p.Addr().As16()
	copy(mapped[12:], ipv4)
	return netip.AddrFrom16(mapped).String(), true
}

func isNAT64Enabled(p *Policy) bool {
	return p != nil && strings.TrimSpace(p.Nat64Prefix) != ""
}

func planNat64(logger log.Logger, host string, p *Policy) (string, error) {
	if !isNAT64Enabled(p) {
		return host, nil
	}

	dstHost := host
	if net.ParseIP(dstHost) == nil {
		ip, cached, err := dnsResolve(dstHost, p.DNSMode, p.DNSCacheTTL)
		if err != nil {
			return "", E.WithStr("nat64 resolve "+host, err)
		}
		dstHost = ip
		if cached {
			logger.Info("DNS (cached): ", host, " -> ", dstHost)
		} else {
			logger.Info("DNS: ", host, " -> ", dstHost)
		}
	}

	mapped, ok := mapNAT64Addr(dstHost, p.Nat64Prefix)
	if !ok {
		return "", fmt.Errorf("native IPv6 %s excluded under NAT64 mode", dstHost)
	}
	if mapped != dstHost {
		logger.Info("NAT64: ", dstHost, " -> ", mapped)
	}
	return mapped, nil
}
