package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
)

var backendRegion = regexp.MustCompile("^[a-z][a-z0-9-]{1,61}[0-9]$")
var tenantName = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9.-]*$")

func backendIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	// Private unicast destinations are used by internal Vault and Conjur servers.
	return ip.IsGlobalUnicast() && ip.Zone() == "" && ip != netip.MustParseAddr("168.63.129.16") && ip != netip.MustParseAddr("fd00:ec2::254")
}

func backendDestination(b *model.SecretBackend) error {
	if b.Type == model.SecretBackendGCP {
		return nil
	}
	if b.Type == model.SecretBackendAWS {
		if !backendRegion.MatchString(b.Region) {
			return errors.New("invalid AWS region")
		}
		if b.Address == "" {
			return nil
		}
	}
	u, err := url.Parse(b.Address)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || strings.Contains(u.Host, "%") {
		return errors.New("enter an HTTPS backend URL without credentials, query or fragment")
	}
	if b.Type == model.SecretBackendAWS && strings.Trim(u.Path, "/") != "" {
		return errors.New("AWS endpoint must be an origin")
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return errors.New("local secret endpoints are blocked")
	}
	if ip, err := netip.ParseAddr(host); err == nil && !backendIP(ip) {
		return errors.New("reserved secret endpoint")
	}
	switch u.Port() {
	case "", "443", "8443":
	case "8200":
		if b.Type != model.SecretBackendVault && b.Type != "" {
			return errors.New("port 8200 is for Vault")
		}
	default:
		return errors.New("unsupported secret backend port")
	}
	return nil
}

func sameBackend(a, b *model.SecretBackend) bool {
	return a.Type == b.Type && a.Address == b.Address && a.Region == b.Region && a.TenantID == b.TenantID && a.AccessKeyID == b.AccessKeyID && a.Namespace == b.Namespace
}

// Resolve once, then connect to the checked IP. TLS still verifies the original hostname.
func dialBackend(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	for _, ip := range ips {
		if !backendIP(ip) {
			return nil, errors.New("reserved secret endpoint")
		}
	}
	var dial net.Dialer
	for _, ip := range ips {
		conn, e := dial.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if e == nil {
			return conn, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, errors.New("secret endpoint unavailable")
}

var backendClient = &http.Client{
	Timeout:       15 * time.Second,
	Transport:     &http.Transport{DialContext: dialBackend, IdleConnTimeout: 30 * time.Second},
	CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("secret backend redirects are disabled") },
}
