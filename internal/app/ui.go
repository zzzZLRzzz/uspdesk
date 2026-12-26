package app

import (
	"fmt"
	"net"
)

func listenUI(listen string) (net.Listener, string, error) {
	uiLn, err := net.Listen("tcp", listen)
	if err != nil {
		return nil, "", fmt.Errorf("listen on ui address %s: %w", listen, err)
	}
	return uiLn, "http://" + displayHostPort(uiLn.Addr().String()) + "/", nil
}

func displayHostPort(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}
