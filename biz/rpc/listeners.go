package rpc

import (
	"context"
	"net"
	"strconv"
	"time"

	"github.com/cloudwego/hertz/pkg/app/server"
	kitexutils "github.com/cloudwego/kitex/pkg/utils"
	kitexserver "github.com/cloudwego/kitex/server"

	"github.com/oekit/bootstrap"
	"github.com/oekit/hertz"
	ekitkitex "github.com/oekit/kitex"
	"github.com/oekit/logx"

	"github.com/tuxbuddy/kubuddy-service/biz/service"
)

// RunListeners starts KuBuddy's HTTP and read-only RPC endpoints. Pass nil for
// registered when service discovery is disabled. The process owner is bootstrap.
func RunListeners(app *bootstrap.App, h *server.Hertz, svc *service.Services, port int, delay time.Duration, registered func() bool) {
	runListeners(app, h, svc, ":"+strconv.Itoa(port), delay, registered)
}

func runListeners(app *bootstrap.App, h *server.Hertz, svc *service.Services, addr string, delay time.Duration, registered func() bool) {
	host, port, _ := net.SplitHostPort(addr)
	if host == "" {
		host = "127.0.0.1"
	}
	serverOpts := []kitexserver.Option{kitexserver.WithServiceAddr(kitexutils.NewNetAddr("tcp", addr))}
	var exit chan error
	if registered != nil && delay > 0 {
		// Kitex normally receives SIGTERM independently of bootstrap and calls
		// Stop immediately. Only bootstrap may tell this listener to exit.
		exit = make(chan error)
		serverOpts = append(serverOpts, kitexserver.WithExitSignal(func() <-chan error { return exit }))
	}

	httpReady, rpcReady := make(chan struct{}), make(chan struct{})
	hertz.RunServer(app, "hertz", h, hertz.WithOnReady(func(context.Context) {
		close(httpReady)
	}))
	ready := ekitkitex.WithOnReady(func(context.Context) {
		logx.Info("Kitex RPC 服务已就绪", "addr", addr, "service", DiscoveryName)
		close(rpcReady)
	})
	runOpts := []ekitkitex.RunServerOption{ready}
	if exit != nil {
		runOpts = append(runOpts, ekitkitex.WithReadyAddr(net.JoinHostPort(host, port)))
	}
	ekitkitex.RunServer(app, "kubuddy-rpc", NewServer(svc, serverOpts...), runOpts...)

	// PhaseClose runs in reverse order. Install the wait after both listener
	// closers and before Ready lets NNS register its deregistration closers.
	// Every closer has its own budget. The application context is already
	// cancelled during shutdown, so the wait uses only the closer context.
	if exit != nil {
		app.AddResourceTimeout("kubuddy-discovery-drain", delay+time.Second, func(ctx context.Context) error {
			defer close(exit)
			if !registered() {
				return nil
			}
			logx.Info("等待服务发现缓存过期", "duration", delay)
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-timer.C:
				logx.Info("服务发现等待结束，关闭监听")
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
		select {
		case <-rpcReady:
		case <-app.Context().Done():
			return
		}
	}
	select {
	case <-httpReady:
		app.Ready()
	case <-app.Context().Done():
		return
	}
	<-app.Context().Done()
}
