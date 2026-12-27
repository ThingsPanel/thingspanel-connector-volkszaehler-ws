package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

type endpointConfig struct {
	transport, host, addr, uuid string
	port                        int
	timeout, interval           time.Duration
}

func numeric(m map[string]any, k string, def, min, max int) (int, error) {
	raw, ok := m[k]
	if !ok || raw == nil || raw == "" {
		return def, nil
	}
	var n int
	switch x := raw.(type) {
	case float64:
		n = int(x)
		if float64(n) != x {
			return 0, fmt.Errorf("%s must be integer", k)
		}
	case int:
		n = x
	case string:
		var err error
		n, err = strconv.Atoi(x)
		if err != nil {
			return 0, fmt.Errorf("%s must be integer", k)
		}
	default:
		return 0, fmt.Errorf("%s must be integer", k)
	}
	if n < min || n > max {
		return 0, fmt.Errorf("%s outside range", k)
	}
	return n, nil
}
func parseConfig(v map[string]any) (endpointConfig, error) {
	c := endpointConfig{transport: strings.ToLower(value(v, "transport")), host: strings.ToLower(strings.Trim(value(v, "host"), "[]")), uuid: strings.ToLower(value(v, "uuid"))}
	if c.transport == "" {
		c.transport = "ws"
	}
	if c.transport != "ws" && c.transport != "wss" {
		return c, errors.New("transport must be ws or wss")
	}
	if c.host == "" || strings.ContainsAny(c.host, "/\\@?#% \r\n\t") || (strings.Contains(c.host, ":") && net.ParseIP(c.host) == nil) {
		return c, errors.New("host must be hostname or IP")
	}
	if !validUUID(c.uuid) {
		return c, errors.New("invalid channel UUID")
	}
	var e error
	c.port, e = numeric(v, "port", 8082, 1, 65535)
	if e != nil {
		return c, e
	}
	t, e := numeric(v, "timeout_seconds", 30, 1, 120)
	if e != nil {
		return c, e
	}
	i, e := numeric(v, "interval_seconds", 1, 1, 3600)
	if e != nil {
		return c, e
	}
	c.timeout = time.Duration(t) * time.Second
	c.interval = time.Duration(i) * time.Second
	c.addr = net.JoinHostPort(c.host, strconv.Itoa(c.port))
	return c, nil
}
func parseCIDRs(raw string, managed bool) ([]*net.IPNet, error) {
	if strings.TrimSpace(raw) == "" {
		if managed {
			return nil, errors.New("VZ_ALLOWED_CIDRS required in managed mode")
		}
		raw = "127.0.0.0/8,::1/128"
	}
	var out []*net.IPNet
	for _, item := range strings.Split(raw, ",") {
		_, n, e := net.ParseCIDR(strings.TrimSpace(item))
		if e != nil {
			return nil, errors.New("invalid VZ_ALLOWED_CIDRS")
		}
		ones, _ := n.Mask.Size()
		if ones == 0 {
			return nil, errors.New("allowlist /0 forbidden")
		}
		out = append(out, n)
	}
	return out, nil
}
func permitted(ip net.IP, allow []*net.IPNet) bool {
	if ip == nil || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() {
		return false
	}
	for _, n := range allow {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}
func dialAllowed(ctx context.Context, network, address string, allow []*net.IPNet) (net.Conn, error) {
	host, port, e := net.SplitHostPort(address)
	if e != nil {
		return nil, errors.New("invalid upstream address")
	}
	ips, e := net.DefaultResolver.LookupIPAddr(ctx, host)
	if e != nil || len(ips) == 0 {
		return nil, errors.New("upstream DNS failed")
	}
	// Reject mixed DNS response rather than choosing a possibly unsafe endpoint.
	for _, ip := range ips {
		if !permitted(ip.IP, allow) {
			return nil, errors.New("upstream address outside operator allowlist")
		}
	}
	d := net.Dialer{}
	var last error
	for _, ip := range ips {
		conn, e := d.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
		if e == nil {
			return conn, nil
		}
		last = e
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	_ = last
	return nil, errors.New("upstream connection failed")
}

func collect(ctx context.Context, c endpointConfig, allow []*net.IPNet) (sample, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	deadline, _ := ctx.Deadline()
	dialer := websocket.Dialer{HandshakeTimeout: c.timeout, NetDialContext: func(ctx context.Context, n, a string) (net.Conn, error) { return dialAllowed(ctx, n, a, allow) }}
	u := url.URL{Scheme: c.transport, Host: c.addr, Path: "/socket"}
	conn, resp, e := dialer.DialContext(ctx, u.String(), nil)
	if e != nil {
		if resp != nil && resp.Body != nil {
			resp.Body.Close()
		}
		return sample{}, errors.New("upstream WebSocket handshake failed")
	}
	defer conn.Close()
	conn.SetReadLimit(maxFrame)
	_ = conn.SetReadDeadline(deadline)
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	// The plain push server closes upon application messages. Never send any.
	for i := 0; i < 512; i++ {
		kind, b, e := conn.ReadMessage()
		if e != nil {
			return sample{}, errors.New("no valid channel sample")
		}
		if kind != websocket.TextMessage {
			continue
		}
		if result, err := parseFrame(b, c.uuid); err == nil {
			return result, nil
		}
	}
	return sample{}, errors.New("channel message limit reached")
}
