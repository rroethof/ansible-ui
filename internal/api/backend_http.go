package api

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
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

// Resolve and validate every candidate before sending credentials. Keep a single
// set of addresses for the entire request, including connection retries.
func resolveBackend(ctx context.Context, host string) ([]netip.Addr, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, errors.New("secret endpoint has no address")
	}
	for _, ip := range ips {
		if !backendIP(ip) {
			return nil, errors.New("reserved secret endpoint")
		}
	}
	return ips, nil
}

func secretPort(u *url.URL) (uint16, error) {
	switch u.Port() {
	case "", "443":
		return 443, nil
	case "8443":
		return 8443, nil
	case "8200":
		return 8200, nil
	}
	return 0, errors.New("unsupported secret backend port")
}

func rejectRedirect(*http.Request, []*http.Request) error {
	return errors.New("secret backend redirects are disabled")
}

// The HTTP request uses only a numeric destination. Keep the original authority
// for TLS certificate validation, virtual hosting and AWS request signatures.
func sendSecret(ctx context.Context, method, endpoint string, body io.Reader, headers http.Header) (*http.Response, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return nil, errors.New("invalid secret endpoint")
	}
	port, err := secretPort(u)
	if err != nil {
		return nil, err
	}
	ips, err := resolveBackend(ctx, u.Hostname())
	if err != nil {
		return nil, err
	}
	address := netip.AddrPortFrom(ips[0].Unmap(), port)
	req, err := http.NewRequestWithContext(ctx, method, "https://"+address.String(), body)
	if err != nil {
		return nil, err
	}
	req.Host = u.Host
	req.URL.Path, req.URL.RawPath, req.URL.RawQuery = u.Path, u.RawPath, u.RawQuery
	if headers != nil {
		req.Header = headers.Clone()
	}
	transport := &http.Transport{
		DisableKeepAlives: true,
		TLSClientConfig:   &tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			var last error
			for _, ip := range ips {
				conn, err := d.DialContext(ctx, network, netip.AddrPortFrom(ip.Unmap(), port).String())
				if err == nil {
					return conn, nil
				}
				last = err
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
			}
			return nil, last
		},
	}
	client := http.Client{Timeout: 15 * time.Second, Transport: transport, CheckRedirect: rejectRedirect}
	return client.Do(req)
}
