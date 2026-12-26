package cmd

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/urfave/cli/v3"
	"smusdt/app"
	"smusdt/app/log"
	"smusdt/app/model"
	"smusdt/app/notifier"
	"smusdt/app/router"
	"smusdt/app/task"
)

var Start = &cli.Command{
	Name:  "start",
	Usage: "启动收款网关",
	Flags: []cli.Flag{SQLiteFlag, PostgresDSNFlag, LogFlag, ListenFlag},
	Before: func(ctx context.Context, c *cli.Command) (context.Context, error) {
		postgres := c.String("postgres")
		sqlite := c.String("sqlite")
		if err := model.Init(sqlite, postgres); err != nil {
			return ctx, fmt.Errorf("数据库初始化失败 %w", err)
		}

		if err := log.Init(c.String("log")); err != nil {
			return ctx, fmt.Errorf("日志初始化失败 %w", err)
		}

		return ctx, task.Init()
	},
	After: func(ctx context.Context, c *cli.Command) error {
		task.CloseChainScanner()
		log.Close()
		model.Close()

		return nil
	},
	Action: start,
}

func start(ctx context.Context, cmd *cli.Command) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	listen := cmd.String("listen")
	listener, err := net.Listen("tcp", listen)
	if err != nil {
		return fmt.Errorf("监听 %s 失败: %w", listen, err)
	}
	defer listener.Close()
	srv := newHTTPServer(listen, router.Handler())
	task.Start(ctx)
	log.Info("web server Start listen", listen)
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(listener) }()

	notifier.Welcome()

	fmt.Println(fmt.Sprintf("日志保存路径：%s", log.GetPath()))
	fmt.Println(fmt.Sprintf("smusdt 启动成功(%s)，当前版本：%s", listen, app.Version))

	select {
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil {
		return err
	}
	log.Info("web shutdown success.")
	return nil
}

func newHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}
