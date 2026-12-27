package main

import (
	"context"
	"errors"
	"flag"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"xcpc-board/internal/config"
	"xcpc-board/internal/middleware"
	"xcpc-board/internal/router"
	"xcpc-board/internal/service"
	"xcpc-board/web"
)

func main() {
	if err := run(); err != nil && !errors.Is(err, flag.ErrHelp) {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := config.Parse(os.Args[1:])
	if err != nil {
		return err
	}
	ui, err := fs.Sub(web.Files, "dist")
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	defer listener.Close()
	boards, err := service.New(cfg)
	if err != nil {
		return err
	}
	gin.SetMode(gin.ReleaseMode)
	auth := middleware.NewAuth(cfg.AdminUser, cfg.AdminPassword, cfg.SecureCookies)
	srv := &http.Server{Handler: router.New(ui, boards, auth), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv.BaseContext = func(net.Listener) context.Context { return ctx }
	boards.Start(ctx)
	defer boards.Close()
	log.Printf("赛事首页 http://%s/", listener.Addr())
	for _, event := range boards.List().Events {
		if event.Public {
			log.Printf("公开榜 http://%s/board/%s", listener.Addr(), event.ID)
		}
	}
	if cfg.Demo {
		log.Print("本机虚构赛事，未连接 Hydro")
	}
	if cfg.Once {
		log.Print("单次快照模式，未启用自动同步")
	}
	if cfg.AdminPassword != "" {
		log.Printf("管理后台 http://%s/admin", listener.Addr())
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	select {
	case err = <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}
