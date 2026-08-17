package safety

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"syscall"
	"time"
)

var (
	ErrInvalidURL    = errors.New("invalid url")
	ErrBlockedScheme = errors.New("only http and https are allowed")
	ErrBlockedHost   = errors.New("host resolves to a disallowed address")
)

func ValidateURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, ErrInvalidURL
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, ErrBlockedScheme
	}
	host := u.Hostname()
	if host == "" {
		return nil, ErrInvalidURL
	}

	if ip := net.ParseIP(host); ip != nil {
		if IsDisallowedIP(ip) {
			return nil, ErrBlockedHost
		}
		return u, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, ErrInvalidURL
	}
	for _, ip := range ips {
		if IsDisallowedIP(ip.IP) {
			return nil, ErrBlockedHost
		}
	}
	return u, nil
}

func NewSafeDialer() func(ctx context.Context, network, addr string) (net.Conn, error) {
	d := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return ErrBlockedHost
			}
			ip := net.ParseIP(host)
			if ip == nil || IsDisallowedIP(ip) {
				return fmt.Errorf("%w: %s", ErrBlockedHost, host)
			}
			return nil
		},
	}
	return d.DialContext
}
