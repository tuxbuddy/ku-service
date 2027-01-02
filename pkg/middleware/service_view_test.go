package middleware

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
)

func TestServiceViewIsStaticAndOpaque(t *testing.T) {
	for _, method := range []string{"GET", "HEAD"} {
		c := app.NewContext(0)
		c.Request.Header.SetMethod(method)
		c.Request.SetRequestURI(serviceViewPath + "?input=untrusted-query")
		c.Request.Header.Set("Authorization", "Bearer untrusted-token")
		Contract(nil, "", nil)(context.Background(), c)
		if !c.IsAborted() || c.Response.StatusCode() != 200 || !strings.HasPrefix(string(c.Response.Header.ContentType()), "text/html") {
			t.Fatalf("invalid sandbox response %d", c.Response.StatusCode())
		}
		h := string(c.Response.Header.Peek("Content-Security-Policy"))
		for _, part := range []string{"sandbox allow-scripts;", "frame-ancestors 'self'", "connect-src 'none'", "default-src 'none'", "form-action 'none'"} {
			if !strings.Contains(h, part) {
				t.Fatalf("missing CSP directive %s", part)
			}
		}
		body := c.Response.Body()
		if (method == "GET" && !bytes.Equal(body, serviceViewHTML)) || (method == "HEAD" && len(body) != 0) || bytes.Contains(body, []byte("untrusted-")) || strings.Contains(h, "allow-same-origin") {
			t.Fatal("viewer must be static and sandboxed")
		}
	}
}
