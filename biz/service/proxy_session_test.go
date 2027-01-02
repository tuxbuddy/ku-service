package service

import (
	"errors"
	"testing"

	"github.com/tuxbuddy/kubuddy-service/pkg/auth"
)

func TestProxyTicketBindingAndWindows(t *testing.T) {
	u := &auth.User{ID: "10", Source: "dao", TokenID: "s1"}
	d := proxyDestination{"cluster", "ns", "services", "service", "443", "https"}
	salt := "test-only"
	ticket := proxyTicket{Subject: proxySubject(u, salt), Destination: d, Expires: 1200}
	ticket.touch(100)
	sign := ticket.sign(salt)
	check := func(want error, raw string, user *auth.User, dest proxyDestination, now int64) {
		t.Helper()
		if _, err := checkProxyTicket(raw, salt, user, dest, now); !errors.Is(err, want) {
			t.Fatalf("got %v, want %v", err, want)
		}
	}
	check(nil, sign, u, d, 699)
	check(errExpiredProxy, sign, u, d, 700)
	check(errInvalidProxy, sign+"x", u, d, 100)
	check(errInvalidProxy, sign, nil, d, 100)
	for _, other := range []auth.User{{ID: "20", Source: "dao", TokenID: "s1"}, {ID: "10", Source: "dao", TokenID: "s2"}, {ID: "10", Source: "oidc", TokenID: "s1"}} {
		check(errInvalidProxy, sign, &other, d, 100)
	}
	for _, k := range []string{"cluster", "namespace", "resource", "name", "port", "protocol"} {
		other := d
		switch k {
		case "cluster":
			other.Cluster = "else"
		case "namespace":
			other.Namespace = "default"
		case "resource":
			other.Resource = "pods"
		case "name":
			other.Name = "service2"
		case "port":
			other.Port = "80"
		case "protocol":
			other.Protocol = "http"
		}
		check(errInvalidProxy, sign, u, other, 101)
	}
	ticket.touch(660)
	check(nil, ticket.sign(salt), u, d, 1199)
	check(errExpiredProxy, ticket.sign(salt), u, d, 1200)
}
func TestProxyHeadersAndRoutes(t *testing.T) {
	m := map[string]string{"proxy.kuboard.cn/auth-header-user-80": "X-User"}
	if proxySetting(m, "auth-header-user", "80") != "X-User" {
		t.Fatal("legacy annotations")
	}
	m["proxy.kubuddy.cn/auth-header-user-80"] = "X-Current"
	if proxySetting(m, "auth-header-user", "80") != "X-Current" {
		t.Fatal("annotation precedence")
	}
	for _, h := range []string{"Impersonate-user", "Cookie", "Authorization", "X-Kubuddy-Proxy-Ticket", "Host", "X\nUser", "X-Remote-Groups"} {
		if proxyHeaderOK(h) {
			t.Errorf("unexpected header %q", h)
		}
	}
	if !proxyHeaderOK("X-WEBAUTH-USER") {
		t.Fatal("identity header")
	}
	for _, path := range []string{"//external", "/x/../y", "/%252e%252e/api", "/x\\abc", "/a/%2e/"} {
		if proxySafePath(path) {
			t.Errorf("accepted %q", path)
		}
	}
	for _, path := range []string{"/", "/dashboards/foo", "/a%20b/c"} {
		if !proxySafePath(path) {
			t.Errorf("refused %q", path)
		}
	}
}

func TestProxySettingResolvesNamedServicePorts(t *testing.T) {
	obj := map[string]any{"spec": map[string]any{"ports": []any{
		map[string]any{"port": float64(443), "name": "dns", "protocol": "UDP"},
		map[string]any{"port": float64(443), "name": "secure", "protocol": "TCP"},
	}}}
	if proxyServicePortAlias(obj, "secure") != "443" || proxyServicePortAlias(obj, "443") != "secure" || proxyServicePortAlias(obj, "dns") != "" {
		t.Fatal("wrong service port alias")
	}
	annotations := map[string]string{"proxy.kuboard.cn/auth-header-user-443": "X-Auth-User"}
	if v := proxySetting(annotations, "auth-header-user", "secure", proxyServicePortAlias(obj, "secure")); v != "X-Auth-User" {
		t.Fatalf("named port header %s", v)
	}
	annotations["proxy.kubuddy.cn/auth-header-user-secure"] = "X-Ku-User"
	if v := proxySetting(annotations, "auth-header-user", "443", "secure"); v != "X-Ku-User" {
		t.Fatal("local prefix must take priority")
	}
}
