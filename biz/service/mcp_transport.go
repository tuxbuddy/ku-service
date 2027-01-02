package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/redis/go-redis/v9"

	"github.com/tuxbuddy/kubuddy-service/pkg/auth"
	"github.com/tuxbuddy/kubuddy-service/pkg/authz"
	"github.com/tuxbuddy/kubuddy-service/pkg/mcp"
	"github.com/tuxbuddy/kubuddy-service/pkg/response"
)

func mcpSessionOwnedBy(id, owner string) bool {
	if owner == "" || !mcpSubscriptionIDPattern.MatchString(id) {
		return false
	}
	if rdb := runtimeRedis.Load(); rdb != nil {
		ctx, cancel := runtimeRedisContext()
		got, err := rdb.Get(ctx, mcpRedisSessionPrefix+id).Result()
		cancel()
		if err == nil || errors.Is(err, redis.Nil) {
			return err == nil && owner == got
		}
	}
	sess, err := mcpSessions.Get(context.Background(), id)
	return err == nil && sess != nil && sess.UserID == owner
}

// GET clients only need the URI, never the raw resource or the contents of a Secret.
func mcpResourceNotification(event, subURI string) string {
	var e struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal([]byte(event), &e); err != nil || e.URI == "" || !mcpSseMatchesURI(e.URI, subURI) {
		return ""
	}
	return "event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/resources/updated\",\"params\":{\"uri\":" + mcpSseJSONString(e.URI) + "}}\n\n"
}

// Hertz reads this body lazily. A slow/disconnected peer cannot grow a queue
// or leave a writer goroutine blocked after the response is discarded.
type mcpKeepalive struct {
	valid    func() bool
	deadline time.Time
	interval time.Duration
	pending  string
	closed   chan struct{}
	once     sync.Once
	release  func()
}

func (s *mcpKeepalive) Close() error {
	s.once.Do(func() {
		close(s.closed)
		if s.release != nil {
			s.release()
		}
	})
	return nil
}
func (s *mcpKeepalive) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	select {
	case <-s.closed:
		return 0, io.EOF
	default:
	}
	if s.pending == "" {
		t := time.NewTimer(min(s.interval, time.Until(s.deadline)))
		defer t.Stop()
		select {
		case <-s.closed:
			return 0, io.EOF
		case <-t.C:
			if time.Now().After(s.deadline) || !s.valid() {
				return 0, io.EOF
			}
			s.pending = ": heartbeat\n\n"
		}
	}
	n := copy(p, s.pending)
	s.pending = s.pending[n:]
	return n, nil
}

var mcpIdleStreams = struct {
	sync.Mutex
	active map[string]int
}{active: map[string]int{}}

func (s *Services) mcpOpenStream(c *app.RequestContext, user *auth.User) {
	if user == nil || user.ID == "" {
		mcpAuthFailed(c)
		return
	}
	owner := user.ID
	sessionID := strings.Clone(strings.TrimSpace(string(c.GetHeader("Mcp-Session-Id"))))
	if sessionID != "" && !mcpSessionOwnedBy(sessionID, owner) {
		mcpWhiteLabel(c, http.StatusNotFound, "Session not found", mcp.StackLineSessionNotFound)
		return
	}
	response.SecHeaders(c)
	c.Header("Vary", "origin,access-control-request-method,access-control-request-headers,accept-encoding")
	if sessionID != "" {
		c.Header("Mcp-Session-Id", sessionID)
	}
	if id := strings.Clone(c.Query("subscriptionId")); id != "" {
		if !mcpSubscriptionIDPattern.MatchString(id) {
			mcpSseForbidden(c, mcpSseInvalidSubIDText)
			return
		}
		s.serveMCPSubscription(context.Background(), c, user, id, sessionID, true)
		return
	}
	mcpIdleStreams.Lock()
	if mcpIdleStreams.active[owner] >= 8 {
		mcpIdleStreams.Unlock()
		response.Fail(c, http.StatusTooManyRequests, "该用户的 MCP 长连接过多")
		return
	}
	mcpIdleStreams.active[owner]++
	mcpIdleStreams.Unlock()
	body := &mcpKeepalive{
		closed: make(chan struct{}), deadline: time.Now().Add(mcpSseSubscriptionTTL),
		interval: mcpSseHeartbeatPeriod, pending: ": connected\n\n",
		valid: func() bool {
			return (sessionID == "" || mcpSessionOwnedBy(sessionID, owner)) && auth.CheckMCPAccountStatus(s.DB, user) == nil
		},
		release: func() {
			mcpIdleStreams.Lock()
			defer mcpIdleStreams.Unlock()
			mcpIdleStreams.active[owner]--
			if mcpIdleStreams.active[owner] <= 0 {
				delete(mcpIdleStreams.active, owner)
			}
		},
	}
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-store")
	c.Header("X-Accel-Buffering", "no")
	c.Response.SetBodyStream(body, -1)
}

// The public URI uses a display name and kind. Carry the canonical IDs from
// the sync task separately, so authorization never guesses the GVR or tenant.
type mcpEventScope struct {
	ClusterID string `json:"clusterId"`
	APIGroup  string `json:"apiGroup"`
	Namespace string `json:"namespace"`
	Resource  string `json:"resource"`
}

// Only retain identity metadata. Annotations, data and status may all contain
// secrets. This applies to deletes and to the shared event bus as well.
func mcpObjectIdentity(raw json.RawMessage) json.RawMessage {
	var obj struct {
		APIVersion string `json:"apiVersion,omitempty"`
		Kind       string `json:"kind,omitempty"`
		Metadata   struct {
			Name      string `json:"name"`
			Namespace string `json:"namespace,omitempty"`
			UID       string `json:"uid,omitempty"`
			Version   string `json:"resourceVersion,omitempty"`
		} `json:"metadata"`
	}
	if json.Unmarshal(raw, &obj) != nil || obj.Metadata.Name == "" {
		return nil
	}
	out, _ := json.Marshal(obj)
	return out
}

func mcpVisibleEvent(authority *authz.Authority, raw, prefix string) string {
	var event struct {
		URI    string          `json:"uri"`
		Type   string          `json:"type"`
		Object json.RawMessage `json:"object,omitempty"`
		Scope  *mcpEventScope  `json:"scope,omitempty"`
	}
	if authority == nil || json.Unmarshal([]byte(raw), &event) != nil || event.Scope == nil || !mcpSseMatchesURI(event.URI, prefix) {
		return ""
	}
	s := event.Scope
	parts := strings.Split(strings.TrimPrefix(event.URI, "k8s://"), "/")
	if !strings.HasPrefix(event.URI, "k8s://") || len(parts) != 4 || parts[0] == "" || parts[1] != s.Namespace || parts[2] == "" || parts[3] == "" || s.ClusterID == "" || s.Resource == "" {
		return ""
	}
	// A prefix enumerates resources. An exact object watch can use get.
	verb := authz.VerbList
	if prefix == event.URI {
		verb = authz.VerbGet
	}
	if !mcpCanK8sScoped(authority, s.APIGroup, s.Resource, verb, s.ClusterID, s.Namespace) {
		return ""
	}
	event.Scope = nil
	event.Object = mcpObjectIdentity(event.Object)
	out, err := json.Marshal(event)
	if err != nil {
		return ""
	}
	return string(out)
}
