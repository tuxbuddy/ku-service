package middleware

import (
	_ "embed"

	"github.com/cloudwego/hertz/pkg/app"
)

// This must be a real document for applications using history.pushState.
// The parent transfers a private channel after load. Both the response and the
// embedding iframe require an opaque origin, with no direct network access.
const serviceViewPath = "/api/cluster.kubuddy.cn/v4/service-view/"

//go:embed service_view.html
var serviceViewHTML []byte

func serveServiceView(c *app.RequestContext, body bool) {
	const policy = "sandbox allow-scripts; frame-ancestors 'self'; default-src 'none'; " +
		"script-src 'unsafe-inline' blob:; style-src 'unsafe-inline' blob:; img-src blob: data:; " +
		"font-src blob: data:; worker-src blob:; connect-src 'none'; frame-src 'none'; form-action 'none'; base-uri 'none'"
	c.Header("Content-Security-Policy", policy)
	c.Header("X-Frame-Options", "SAMEORIGIN")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cross-Origin-Resource-Policy", "same-origin")
	c.Response.Header.SetContentType("text/html; charset=utf-8")
	if body {
		c.Response.SetBody(serviceViewHTML)
	}
	c.Abort()
}
