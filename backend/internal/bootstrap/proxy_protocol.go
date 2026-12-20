package bootstrap

import (
	"fmt"
	"log/slog"
	"net"
	"time"

	"github.com/pires/go-proxyproto"
)

const proxyProtocolReadHeaderTimeout = 5 * time.Second

func newProxyProtocolListener(listener net.Listener, trustedProxies []string) (net.Listener, error) {
	if len(trustedProxies) == 0 {
		return listener, nil
	}

	// PROXY protocol transports client metadata on TCP connections before any TLS handshake
	network := listener.Addr().Network()
	if network != "tcp" && network != "tcp4" && network != "tcp6" {
		return nil, fmt.Errorf("PROXY protocol requires a TCP listener, got %q", network)
	}

	// Require headers from configured proxies and serve every other peer directly, so clients can still connect without going through the proxy
	// A direct peer's connection is passed through unparsed, so a PROXY header it sends can't spoof its address
	trustedProxyPolicy, err := proxyproto.PolicyFromRanges(trustedProxies, proxyproto.REQUIRE, proxyproto.SKIP)
	if err != nil {
		return nil, fmt.Errorf("failed to configure PROXY protocol trusted proxies: %w", err)
	}

	// Make the header optional for trusted loopback peers because the healthcheck connects from the same host without one
	policy := func(options proxyproto.ConnPolicyOptions) (proxyproto.Policy, error) {
		p, err := trustedProxyPolicy(options)
		upstream, ok := options.Upstream.(*net.TCPAddr)
		if p == proxyproto.REQUIRE && ok && upstream.IP.IsLoopback() {
			return proxyproto.USE, nil
		}
		return p, err
	}

	slog.Info("PROXY protocol enabled")
	return &proxyproto.Listener{
		Listener:          listener,
		ConnPolicy:        policy,
		ReadHeaderTimeout: proxyProtocolReadHeaderTimeout,
	}, nil
}
