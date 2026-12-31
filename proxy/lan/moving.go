package lan

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"time"
)

func (s *lanService) endpoint(fallback string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.currentOrigin != "" {
		return s.currentOrigin
	}
	return fallback
}

func localIPv4s(iface net.Interface) []netip.Addr {
	addrs, err := iface.Addrs()
	if err != nil || iface.Flags&net.FlagUp == 0 {
		return nil
	}
	var result []netip.Addr
	for _, a := range addrs {
		prefix, err := netip.ParsePrefix(a.String())
		if err == nil && prefix.Addr().Is4() && prefix.Addr().IsPrivate() {
			result = append(result, prefix.Addr())
		}
	}
	return result
}

func interfaceFor(address netip.Addr) string {
	interfaces, _ := net.Interfaces()
	for _, iface := range interfaces {
		for _, ip := range localIPv4s(iface) {
			if ip == address {
				return iface.Name
			}
		}
	}
	return ""
}

func nextAddress(current netip.Addr, addresses []netip.Addr) netip.Addr {
	for _, ip := range addresses {
		if ip == current {
			return current
		}
	}
	if len(addresses) == 1 {
		return addresses[0]
	}
	return netip.Addr{}
}

// Retain the configured interface and port, even across DHCP changes. Never
// widen a private bind to all interfaces or reuse a leaf for another IP.
func serveMovingLAN(ctx context.Context, service *lanService, server *http.Server, listener net.Listener, endpoint netip.AddrPort) error {
	name := interfaceFor(endpoint.Addr())
	if name == "" {
		return server.ServeTLS(listener, "", "")
	}
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	defer func() {
		if listener != nil {
			_ = listener.Close()
		}
	}()
	done := make(chan error, 1)
	serve := func(l net.Listener, config *tls.Config) {
		go func() { done <- server.Serve(tls.NewListener(l, config)) }()
	}
	serve(listener, server.TLSConfig)
	for {
		select {
		case <-ctx.Done():
			return http.ErrServerClosed
		case err := <-done:
			return err
		case <-tick.C:
			iface, err := net.InterfaceByName(name)
			if err != nil {
				continue
			}
			ip := nextAddress(endpoint.Addr(), localIPv4s(*iface))
			if ip == endpoint.Addr() && listener != nil {
				continue
			}
			if listener != nil {
				_ = listener.Close()
				if err := <-done; err != nil && !errors.Is(err, net.ErrClosed) && !errors.Is(err, http.ErrServerClosed) {
					return err
				}
				listener = nil
			}
			if !ip.IsValid() {
				continue
			}
			address := netip.AddrPortFrom(ip, endpoint.Port())
			next, err := net.Listen("tcp4", address.String())
			if err != nil {
				continue
			}
			_, cert, err := loadLANIdentity(service.state, ip)
			if err != nil {
				_ = next.Close()
				continue
			}
			config := server.TLSConfig.Clone()
			config.Certificates = []tls.Certificate{cert}
			endpoint = address
			listener = next
			service.mu.Lock()
			service.currentOrigin = "https://" + address.String()
			service.claim = lanClaim{}
			if service.routeEndpoint != nil {
				service.routeEndpoint(service.currentOrigin, service.proxyID, service.routeRoot)
			}
			service.mu.Unlock()
			serve(next, config)
		}
	}
}
