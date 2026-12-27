package app

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"uspdesk/internal/entity"
)

// buildWSEndpoints derives the agent-facing URLs from the bound listener
// address. scheme is "ws" or "wss". It returns the endpoint list (loopback
// first) and the loopback URL used by tests and the built-in mock agent.
func buildWSEndpoints(addr net.Addr, path, scheme string) ([]entity.TransportEndpoint, string) {
	host, port, err := net.SplitHostPort(addr.String())
	if err != nil {
		return nil, ""
	}
	urlFor := func(h string) string {
		return scheme + "://" + net.JoinHostPort(h, port) + path
	}
	switch host {
	case "", "0.0.0.0", "::":
		loopback := urlFor("127.0.0.1")
		endpoints := []entity.TransportEndpoint{{Scope: "loopback", URL: loopback}}
		if ip := localIP(); ip != "" && ip != "127.0.0.1" {
			endpoints = append(endpoints, entity.TransportEndpoint{Scope: "lan", URL: urlFor(ip)})
		}
		return endpoints, loopback
	default:
		parsed := net.ParseIP(host)
		if strings.EqualFold(host, "localhost") || (parsed != nil && parsed.IsLoopback()) {
			u := urlFor(host)
			return []entity.TransportEndpoint{{Scope: "loopback", URL: u}}, u
		}
		u := urlFor(host)
		return []entity.TransportEndpoint{{Scope: "address", URL: u}}, u
	}
}

// nextMockEndpointID increments the trailing number of an Endpoint ID's
// instance ID so the built-in MQTT mock agent gets a distinct device ID
// (for example self::mock-cpe-001 -> self::mock-cpe-002).
func nextMockEndpointID(base string) string {
	i := strings.LastIndex(base, ":")
	if i < 0 {
		return base + "-2"
	}
	prefix, instance := base[:i+1], base[i+1:]
	j := len(instance)
	for j > 0 && instance[j-1] >= '0' && instance[j-1] <= '9' {
		j--
	}
	if j == len(instance) {
		instance += "-2"
		if len(instance) > 50 {
			instance = instance[:50]
		}
		return prefix + instance
	}
	digits := instance[j:]
	n, err := strconv.Atoi(digits)
	if err != nil {
		return prefix + instance + "-2"
	}
	next := fmt.Sprintf("%0*d", len(digits), n+1)
	instance = instance[:j] + next
	if len(instance) > 50 {
		instance = instance[:50]
	}
	return prefix + instance
}

// buildMQTTEndpoints derives broker URLs from the bound MQTT listener
// address. scheme is "mqtt" or "mqtts".
func buildMQTTEndpoints(addr, scheme string) []entity.TransportEndpoint {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil
	}
	urlFor := func(h string) string {
		return scheme + "://" + net.JoinHostPort(h, port)
	}
	switch host {
	case "", "0.0.0.0", "::":
		endpoints := []entity.TransportEndpoint{{Scope: "loopback", URL: urlFor("127.0.0.1")}}
		if ip := localIP(); ip != "" && ip != "127.0.0.1" {
			endpoints = append(endpoints, entity.TransportEndpoint{Scope: "lan", URL: urlFor(ip)})
		}
		return endpoints
	default:
		parsed := net.ParseIP(host)
		if strings.EqualFold(host, "localhost") || (parsed != nil && parsed.IsLoopback()) {
			return []entity.TransportEndpoint{{Scope: "loopback", URL: urlFor(host)}}
		}
		return []entity.TransportEndpoint{{Scope: "address", URL: urlFor(host)}}
	}
}

func localIP() string {
	conn, err := net.DialTimeout("udp", "8.8.8.8:80", 500*time.Millisecond)
	if err == nil {
		defer func() { _ = conn.Close() }()
		if a, ok := conn.LocalAddr().(*net.UDPAddr); ok && a.IP != nil && !a.IP.IsUnspecified() {
			return a.IP.String()
		}
	}
	addrs, err := net.InterfaceAddrs()
	if err == nil {
		for _, addr := range addrs {
			if ipNet, ok := addr.(*net.IPNet); ok && !ipNet.IP.IsLoopback() && ipNet.IP.To4() != nil {
				return ipNet.IP.String()
			}
		}
	}
	return "127.0.0.1"
}
