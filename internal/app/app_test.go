package app

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/google/go-cmp/cmp"
	"github.com/kzw200015/gokit/background"
)

// TestRunDrainsHTTPBeforeStoppingBackground 收到停止信号后，先等 HTTP 服务排空在途请求（期间后台管理器仍可受理 Add），
// HTTP 服务返回后才关闭后台管理器并等待所有子任务收尾。
func TestRunDrainsHTTPBeforeStoppingBackground(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bg := background.NewManager()
		var order []string
		started := make(chan struct{})

		a := &App{
			runServer: func(ctx context.Context) error {
				<-ctx.Done()
				if err := bg.Add("inflight", func(taskCtx context.Context) {
					order = append(order, "inflight-start")
					close(started)
					<-taskCtx.Done()
					order = append(order, "bg-stopped")
				}); err != nil {
					return err
				}
				<-started
				order = append(order, "http-stopped")
				return nil
			},
			bg: bg,
		}

		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- a.Run(ctx) }()

		synctest.Wait()
		cancel()
		if err := <-done; err != nil {
			t.Fatalf("Run = %v, want nil", err)
		}

		want := []string{"inflight-start", "http-stopped", "bg-stopped"}
		if diff := cmp.Diff(want, order); diff != "" {
			t.Errorf("shutdown order (-want +got):\n%s", diff)
		}
	})
}

// TestRunStopsBackgroundWhenServerFails HTTP 服务启动失败时，后台任务也随之退出并把原错误返回。
func TestRunStopsBackgroundWhenServerFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		wantErr := errors.New("address already in use")
		bg := background.NewManager()
		bgStopped := false

		a := &App{
			runServer: func(context.Context) error { return wantErr },
			bg:        bg,
			startTasks: []func() error{
				func() error {
					return bg.Add("permanent", func(taskCtx context.Context) {
						<-taskCtx.Done()
						bgStopped = true
					})
				},
			},
		}

		if err := a.Run(t.Context()); !errors.Is(err, wantErr) {
			t.Fatalf("Run = %v, want %v", err, wantErr)
		}
		if !bgStopped {
			t.Error("HTTP 服务失败后后台任务未退出")
		}
	})
}

// TestRunAbortsBeforeServerWhenStartupFails startup 准备工作失败时直接返回错误，不启动 HTTP 服务并收尾后台任务。
func TestRunAbortsBeforeServerWhenStartupFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		wantErr := errors.New("startup failed")
		bg := background.NewManager()
		serverStarted := false

		a := &App{
			bg: bg,
			startup: []func(context.Context) error{
				func(context.Context) error { return wantErr },
			},
			runServer: func(context.Context) error {
				serverStarted = true
				return nil
			},
		}

		if err := a.Run(t.Context()); !errors.Is(err, wantErr) {
			t.Fatalf("Run = %v, want %v", err, wantErr)
		}
		if serverStarted {
			t.Error("startup 失败后不应启动 HTTP 服务")
		}
	})
}
