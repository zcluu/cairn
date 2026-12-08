// ResearchDashboard 服务端：单二进制、内嵌前端、一份 SQLite。
package main

import (
	"context"
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"researchd/internal/api"
	"researchd/internal/auth"
	"researchd/internal/notify"
	"researchd/internal/store"
)

//go:embed all:web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:20114", "HTTP 监听地址")
	dataDir := flag.String("data", "data", "数据目录")
	parentPID := flag.Int("parent", 0, "父进程 PID，父进程退出后自动退出")
	flag.Parse()

	if *parentPID > 0 {
		watchParent(*parentPID)
	}

	log.SetFlags(log.Ltime)

	st, err := store.Open(*dataDir)
	if err != nil {
		log.Fatalf("打开数据库失败: %v", err)
	}
	defer st.Close()

	a, newToken, err := auth.New(st)
	if err != nil {
		log.Fatalf("初始化鉴权失败: %v", err)
	}
	// 桌面壳要读这个文件才能拿到令牌去轮询 /api/agent/live
	if err := os.WriteFile(filepath.Join(*dataDir, "token.txt"), []byte(a.Token()), 0o600); err != nil {
		log.Printf("写 token.txt 失败: %v", err)
	}

	web, err := fs.Sub(webFiles, "web")
	if err != nil {
		log.Fatalf("内嵌前端失败: %v", err)
	}

	notifier := notify.New(st)
	srv := api.New(st, a, notifier, web, *dataDir)

	stop := make(chan struct{})
	go notifier.Start(stop)

	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	if newToken != "" {
		log.Printf("已生成访问令牌: %s", newToken)
		log.Printf("已写入: %s/research.db", *dataDir)
	}

	log.Printf("ResearchDashboard 正在运行")
	log.Printf("  打开 http://%s", *addr)
	log.Printf("  令牌: %s", a.Token())

	go func() {
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("服务启动失败: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	log.Println("正在关闭…")
	close(stop)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	httpSrv.Shutdown(ctx)
}
