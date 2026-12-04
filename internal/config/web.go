package config

import (
	"fmt"
	"net"
	"strconv"
)

// Web is one web server a command runs, named by its use. A command's web key
// is a list of these because one command may come to serve more than one
// page; each command declares the servers it has, and an entry names one of
// them. A WebServer with no entry listens at its defaults.
type Web struct {
	Name string `json:"name"`
	// Host is the address to listen on. Only a server that may be reached
	// from another machine accepts one; the others are loopback, always.
	Host string `json:"host,omitempty"`
	// Port is the port to listen on. Zero means the WebServer's default.
	Port int `json:"port"`
}

// WebServer is one web server a command declares: its name, its defaults, and
// whether a configuration may move it off its default host.
type WebServer struct {
	Name         string
	Host         string
	Port         int
	HostSettable bool
}

// DefaultWeb is the entry list an exported default file holds.
func DefaultWeb(servers []WebServer) []Web {
	out := make([]Web, len(servers))
	for i, s := range servers {
		out[i] = Web{Name: s.Name, Port: s.Port}
		if s.HostSettable {
			out[i].Host = s.Host
		}
	}
	return out
}

// CheckWeb refuses an entry naming a server the command does not have, a
// WebServer named twice, a host where the host is fixed, and a port out of range.
func CheckWeb(entries []Web, servers []WebServer) error {
	seen := map[string]bool{}
	for i, entry := range entries {
		s, ok := findServer(servers, entry.Name)
		if !ok {
			names := make([]string, len(servers))
			for j, s := range servers {
				names[j] = strconv.Quote(s.Name)
			}
			return fmt.Errorf("web[%d]: name %q is not a server of this command; it has %v", i, entry.Name, names)
		}
		if seen[entry.Name] {
			return fmt.Errorf("web[%d]: %q is listed twice", i, entry.Name)
		}
		seen[entry.Name] = true
		if entry.Host != "" && !s.HostSettable {
			return fmt.Errorf("web[%d]: %q always listens on %s; it has no host to set", i, entry.Name, s.Host)
		}
		if entry.Port < 0 || entry.Port > 65535 {
			return fmt.Errorf("web[%d]: port %d is out of range", i, entry.Port)
		}
	}
	return nil
}

// WebAddr is the host:port the named server listens on.
func WebAddr(entries []Web, servers []WebServer, name string) string {
	s, _ := findServer(servers, name)
	host, port := s.Host, s.Port
	for _, entry := range entries {
		if entry.Name != name {
			continue
		}
		if entry.Host != "" && s.HostSettable {
			host = entry.Host
		}
		if entry.Port != 0 {
			port = entry.Port
		}
	}
	return net.JoinHostPort(host, strconv.Itoa(port))
}

func findServer(servers []WebServer, name string) (WebServer, bool) {
	for _, s := range servers {
		if s.Name == name {
			return s, true
		}
	}
	return WebServer{}, false
}

// SetWeb returns entries with the named server's entry changed by edit, added
// when there is none: a command-line flag overriding what the file says.
func SetWeb(entries []Web, name string, edit func(*Web)) []Web {
	out := append([]Web(nil), entries...)
	for i := range out {
		if out[i].Name == name {
			edit(&out[i])
			return out
		}
	}
	entry := Web{Name: name}
	edit(&entry)
	return append(out, entry)
}
