package telegram

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gotd/td/telegram/dcs"
	"golang.org/x/net/proxy"
)

func resolverForProxy(raw string) (dcs.Resolver, error) {
	if strings.TrimSpace(raw) == "" {
		return dcs.DefaultResolver(), nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
		return nil, fmt.Errorf("invalid proxy URL")
	}

	var dial func(context.Context, string, string) (net.Conn, error)
	switch strings.ToLower(parsed.Scheme) {
	case "socks5", "socks5h":
		proxyDialer, err := proxy.FromURL(parsed, &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second})
		if err != nil {
			return nil, fmt.Errorf("configure SOCKS5 proxy: %w", err)
		}
		contextDialer, ok := proxyDialer.(proxy.ContextDialer)
		if !ok {
			return nil, fmt.Errorf("SOCKS5 proxy does not support context")
		}
		dial = contextDialer.DialContext
	case "http", "https":
		dialer := &connectProxyDialer{url: parsed}
		dial = dialer.DialContext
	default:
		return nil, fmt.Errorf("proxy scheme must be socks5, http, or https")
	}
	return dcs.Plain(dcs.PlainOptions{Dial: dial}), nil
}

type connectProxyDialer struct {
	url *url.URL
}

func (d *connectProxyDialer) DialContext(ctx context.Context, _, address string) (net.Conn, error) {
	proxyAddress := d.url.Host
	if d.url.Port() == "" {
		if d.url.Scheme == "https" {
			proxyAddress = net.JoinHostPort(d.url.Hostname(), "443")
		} else {
			proxyAddress = net.JoinHostPort(d.url.Hostname(), "80")
		}
	}
	baseDialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	var conn net.Conn
	var err error
	if d.url.Scheme == "https" {
		tlsDialer := tls.Dialer{
			NetDialer: baseDialer,
			Config:    &tls.Config{MinVersion: tls.VersionTLS12, ServerName: d.url.Hostname()},
		}
		conn, err = tlsDialer.DialContext(ctx, "tcp", proxyAddress)
	} else {
		conn, err = baseDialer.DialContext(ctx, "tcp", proxyAddress)
	}
	if err != nil {
		return nil, err
	}

	request := &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Opaque: address},
		Host:   address,
		Header: make(http.Header),
	}
	if err := request.Write(conn); err != nil {
		conn.Close()
		return nil, fmt.Errorf("write proxy CONNECT request: %w", err)
	}
	reader := bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, request)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("read proxy CONNECT response: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		conn.Close()
		return nil, fmt.Errorf("proxy CONNECT returned %s", response.Status)
	}
	return &bufferedConn{Conn: conn, reader: reader}, nil
}

type bufferedConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *bufferedConn) Read(data []byte) (int, error) {
	return c.reader.Read(data)
}
