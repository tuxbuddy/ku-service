//go:build !windows

package rpc

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/kitex/client"
	"github.com/oekit/bootstrap"
	ekitkitex "github.com/oekit/kitex"
	ekiterr "github.com/oekit/pkg/errors"

	"github.com/tuxbuddy/kubuddy-service/biz/service"
	"github.com/tuxbuddy/kubuddy-service/kitex_gen/kubuddyrpc"
	"github.com/tuxbuddy/kubuddy-service/kitex_gen/kubuddyrpc/kubuddyrpcservice"
)

// A subprocess isolates Kitex's global start hooks and the real SIGTERM.
func TestDiscoveryDrain(t *testing.T) {
	const child = "KUBUDDY_TEST_LISTENER_PROCESS"
	mode := os.Getenv(child)
	if mode == "" {
		for _, test := range []string{"registered", "unregistered", "disabled"} {
			t.Run(test, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestDiscoveryDrain$", "-test.v")
				cmd.Env = append(os.Environ(), child+"="+test)
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("listener subprocess: %v\n%s", err, out)
				}
			})
		}
		return
	}
	reserve := func() net.Listener {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	httpPort, rpcPort := reserve(), reserve()
	httpAddr, rpcAddr := httpPort.Addr().String(), rpcPort.Addr().String()
	h := server.New(server.WithHostPorts(httpAddr))
	if err := httpPort.Close(); err != nil {
		t.Fatal(err)
	}
	if err := rpcPort.Close(); err != nil {
		t.Fatal(err)
	}

	b, err := bootstrap.New(bootstrap.WithServiceName("drain-test"), bootstrap.WithShutdownTimeout(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	// This window also exceeds the default per-resource shutdown timeout.
	const window = 1800 * time.Millisecond
	delay := window
	if mode == "disabled" {
		delay = 0
	}
	if mode == "unregistered" {
		// Waiting would exceed the subprocess limit.
		delay = 40 * time.Second
	}
	var deregisteredAt time.Time
	withdrawn := make(chan struct{})
	seen := make(chan error, 1)
	err = b.Run(func(app *bootstrap.App) error {
		go func() {
			select {
			case <-app.ReadyChan():
			case <-app.Context().Done():
				seen <- errors.New("stopped before ready")
				return
			}
			// This closer takes the position of a successful NNS registration.
			app.AddResource("fixture-deregister", func(context.Context) error {
				deregisteredAt = time.Now()
				close(withdrawn)
				return nil
			})
			if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
				seen <- err
				app.RequestShutdown()
				return
			}
			<-withdrawn
			if mode != "registered" {
				seen <- nil
				return
			}
			// Open fresh connections after the original signal and deregistration.
			time.Sleep(250 * time.Millisecond)
			seen <- checkListeners(httpAddr, rpcAddr)
		}()
		runListeners(app, h, &service.Services{}, rpcAddr, delay, func() bool {
			select {
			case <-withdrawn:
			default:
				t.Error("drain started before deregistration")
			}
			return mode == "registered"
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-seen; err != nil {
		t.Fatal(err)
	}
	if mode == "registered" && time.Since(deregisteredAt) < window {
		t.Fatal("shutdown returned before the full drain window elapsed")
	}
	for _, addr := range []string{httpAddr, rpcAddr} {
		if conn, err := net.DialTimeout("tcp", addr, 300*time.Millisecond); err == nil {
			_ = conn.Close()
			t.Errorf("%s still open after shutdown", addr)
		}
	}
}

func checkListeners(httpAddr, rpcAddr string) error {
	c := http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: time.Second}
	res, err := c.Get("http://" + httpAddr + "/drain-probe")
	if err != nil {
		return err
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		return fmt.Errorf("HTTP returned %d", res.StatusCode)
	}
	rc, err := kubuddyrpcservice.NewClient(DiscoveryName, client.WithHostPorts(rpcAddr), client.WithRPCTimeout(time.Second), ekitkitex.WithBizErrorBridge())
	if err != nil {
		return err
	}
	_, err = rc.ListClusters(context.Background(), &kubuddyrpc.ListClustersReq{})
	if err == nil {
		return errors.New("unauthenticated RPC succeeded during drain")
	}
	be, ok := errors.AsType[*ekiterr.BizError](err)
	if !ok || be.BizCode != int(CodeUnauthorized) {
		return fmt.Errorf("expected live RPC authentication check during drain, got %w", err)
	}
	return nil
}
