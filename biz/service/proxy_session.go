package service

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/tuxbuddy/kubuddy-service/pkg/auth"
)

const ticketHeader = "X-Kubuddy-Proxy-Ticket"
const idleSeconds int64 = 600

type proxyDestination struct {
	Cluster   string
	Namespace string
	Resource  string
	Name      string
	Port      string
	Protocol  string
}
type proxyTicket struct {
	Subject       string
	Destination   proxyDestination
	UserHeader    string
	GroupsHeader  string
	DisableRebase bool
	Expires       int64
	IdleUntil     int64
}

var proxyCounters struct {
	issued, renewed, expired, rejected, forwarded, failed atomic.Uint64
}

func proxyMetrics() map[string]uint64 {
	return map[string]uint64{"issued": proxyCounters.issued.Load(), "renewed": proxyCounters.renewed.Load(), "expired": proxyCounters.expired.Load(), "rejected": proxyCounters.rejected.Load(), "forwarded": proxyCounters.forwarded.Load(), "failed": proxyCounters.failed.Load()}
}

var proxyName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$`)
var proxyPort = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,13}[a-z0-9])?$`)
var proxyIdentityHeader = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9-]{0,78}$`)

func (d proxyDestination) valid() bool {
	if d.Cluster == "" || (d.Resource != "services" && d.Resource != "pods") || (d.Protocol != "http" && d.Protocol != "https") || !proxyName.MatchString(d.Namespace) || !proxyName.MatchString(d.Name) {
		return false
	}
	if proxyPort.MatchString(d.Port) {
		return true
	}
	port, err := strconv.Atoi(d.Port)
	return err == nil && port > 0 && port <= 65535 && strconv.Itoa(port) == d.Port
}
func proxySafePath(path string) bool {
	for i := range 4 {
		if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.ContainsAny(path, "\\\r\n\x00") {
			return false
		}
		for part := range strings.SplitSeq(path, "/") {
			if part == "." || part == ".." {
				return false
			}
		}
		if !strings.Contains(path, "%") {
			return true
		}
		decoded, err := url.PathUnescape(path)
		if err != nil {
			return i > 0
		}
		path = decoded
	}
	return false
}
func proxyReservedHeader(name string) bool {
	lower := strings.ToLower(name)
	switch lower {
	case "host", "authorization", "proxy-authorization", "cookie", "cookie2", "set-cookie", "connection", "content-length", "transfer-encoding", "upgrade", "te", "trailer", "referer", "origin", "forwarded", "proxy-connection", "keep-alive", "accept-encoding", "x-real-ip", "x-api-key", "x-http-method-override":
		return true
	}
	for _, prefix := range []string{"impersonate-", "x-forwarded-", "x-remote-", "x-kubuddy-", "kubuddy-", "kb-", "sec-", "proxy-"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}
func proxyHeaderOK(h string) bool {
	return h == "" || proxyIdentityHeader.MatchString(h) && !proxyReservedHeader(h)
}
func proxyServicePortAlias(obj map[string]any, port string) string {
	spec, _ := obj["spec"].(map[string]any)
	ports, _ := spec["ports"].([]any)
	for _, item := range ports {
		p, _ := item.(map[string]any)
		if p["protocol"] != nil && p["protocol"] != "TCP" {
			continue
		}
		name, _ := p["name"].(string)
		n, ok := p["port"].(float64)
		if !ok || n < 1 || n > 65535 || n != float64(int(n)) {
			continue
		}
		number := strconv.Itoa(int(n))
		if name == port {
			return number
		}
		if number == port {
			return name
		}
	}
	return ""
}

func proxySetting(annotations map[string]string, key string, ports ...string) string {
	for _, prefix := range []string{"proxy.kubuddy.cn/", "proxy.kuboard.cn/"} {
		for _, port := range ports {
			if port == "" {
				continue
			}
			if s, ok := annotations[prefix+key+"-"+port]; ok {
				return s
			}
		}
	}
	return ""
}

// Tickets supplement the normal login on every request. Signing the target
// and session identity prevents reuse after logout/login or on another Service.
func proxySubject(u *auth.User, salt string) string {
	if u == nil || u.ID == "" {
		return ""
	}
	return auth.SignHex("proxy-subject\x00"+u.Source+"\x00"+u.ID+"\x00"+u.TokenID, salt)
}
func (t proxyTicket) sign(salt string) string {
	raw, _ := json.Marshal(t)
	payload := "v2." + base64.RawURLEncoding.EncodeToString(raw)
	return payload + "." + auth.SignHex(payload, salt)
}
func (t *proxyTicket) touch(now int64) { t.IdleUntil = min(t.Expires, now+idleSeconds) }

var errExpiredProxy = errors.New("代理会话已过期，请重新授权")
var errInvalidProxy = errors.New("代理票据与当前用户或服务不匹配，请重新授权")

func checkProxyTicket(value, salt string, u *auth.User, dest proxyDestination, now int64) (proxyTicket, error) {
	var t proxyTicket
	if len(value) > 4096 || !dest.valid() || salt == "" {
		return t, errInvalidProxy
	}
	parts := strings.Split(value, ".")
	if len(parts) != 3 || parts[0] != "v2" || !auth.ConstantTimeEqualsHex(auth.SignHex("v2."+parts[1], salt), parts[2]) {
		return t, errInvalidProxy
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || json.Unmarshal(raw, &t) != nil || t.Subject == "" || t.Subject != proxySubject(u, salt) || t.Destination != dest {
		return proxyTicket{}, errInvalidProxy
	}
	if now >= t.Expires || now >= t.IdleUntil {
		return proxyTicket{}, errExpiredProxy
	}
	return t, nil
}
