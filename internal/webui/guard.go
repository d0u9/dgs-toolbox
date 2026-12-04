package webui

import (
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

// Guard wraps a page's handler with what every page dgs serves must refuse.
//
//   - A Host that names this machine by a domain other than localhost. A page
//     another site opened can make its own name resolve here (DNS rebinding);
//     the browser then treats it as the same site and lets it read and post.
//     An address, or localhost, is how a person opens a dgs page.
//   - A cross-site request that changes something (http.CrossOriginProtection).
//   - With remoteReadOnly, a change from a client on another machine: a page
//     served to the network shows it there, and only this machine edits.
func Guard(next http.Handler, remoteReadOnly bool) http.Handler {
	protected := http.NewCrossOriginProtection().Handler(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !localHost(r.Host) {
			http.Error(w, "this page answers only at an address or localhost", http.StatusMisdirectedRequest)
			return
		}
		if remoteReadOnly && changes(r) && !LocalClient(r) {
			http.Error(w, "changes are made on the machine serving this page", http.StatusForbidden)
			return
		}
		protected.ServeHTTP(w, r)
	})
}

// localHost reports a Host header that is an IP address or localhost.
func localHost(host string) bool {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	return host == "localhost" || net.ParseIP(host) != nil
}

func changes(r *http.Request) bool {
	return r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions
}

// LocalClient checks the socket peer against this machine's addresses.
func LocalClient(r *http.Request) bool {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := peer.Addr().Unmap().WithZone("")
	if ip.IsLoopback() {
		return true
	}
	addresses, err := net.InterfaceAddrs()
	return err == nil && hasInterfaceAddress(ip, addresses)
}

func hasInterfaceAddress(ip netip.Addr, addresses []net.Addr) bool {
	return slices.ContainsFunc(addresses, func(address net.Addr) bool {
		host, _, _ := strings.Cut(address.String(), "/")
		local, err := netip.ParseAddr(host)
		return err == nil && local.Unmap().WithZone("") == ip
	})
}
