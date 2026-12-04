package webui

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestLocalInterfaceMatchesAnAddressRatherThanItsSubnet(t *testing.T) {
	_, subnet, err := net.ParseCIDR("192.0.2.0/24")
	if err != nil {
		t.Fatal(err)
	}
	subnet.IP = net.ParseIP("192.0.2.10")
	addresses := []net.Addr{subnet}
	if !hasInterfaceAddress(netip.MustParseAddr("192.0.2.10"), addresses) || hasInterfaceAddress(netip.MustParseAddr("192.0.2.20"), addresses) {
		t.Fatal("local interface check did not distinguish its own address from a peer in the same subnet")
	}
}

func TestGuard(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {})
	for _, tc := range []struct {
		name, method, host, remote string
		readOnly                   bool
		want                       int
	}{
		{"loopback address", "GET", "127.0.0.1:8767", "127.0.0.1:5000", false, 200},
		{"localhost", "POST", "localhost:8767", "127.0.0.1:5000", false, 200},
		{"ipv6", "GET", "[::1]:8767", "[::1]:5000", false, 200},
		{"lan address", "GET", "192.0.2.10:8767", "192.0.2.20:5000", true, 200},
		{"rebound name", "GET", "attacker.example.com:8767", "127.0.0.1:5000", false, http.StatusMisdirectedRequest},
		{"remote change", "PUT", "192.0.2.10:8767", "192.0.2.20:5000", true, http.StatusForbidden},
		{"local change on lan page", "PUT", "192.0.2.10:8767", "127.0.0.1:5000", true, 200},
		{"remote change allowed", "PUT", "192.0.2.10:8767", "192.0.2.20:5000", false, 200},
	} {
		r := httptest.NewRequest(tc.method, "/", nil)
		r.Host, r.RemoteAddr = tc.host, tc.remote
		w := httptest.NewRecorder()
		Guard(ok, tc.readOnly).ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, w.Code, tc.want)
		}
	}
	r := httptest.NewRequest("POST", "/", nil)
	r.Host, r.RemoteAddr = "127.0.0.1:8767", "127.0.0.1:5000"
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	w := httptest.NewRecorder()
	Guard(ok, false).ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Errorf("cross-site post: status %d", w.Code)
	}
}
