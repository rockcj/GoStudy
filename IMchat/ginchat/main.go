package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ginchat/router"
	"ginchat/utils"

	"github.com/spf13/viper"
)

// @title           GinChat API
// @version         1.0
// @description     即时通讯服务接口
// @host            localhost:8081
// @BasePath        /
func main() {
	// 顺序不能反：先把配置读进来，再用配置里的 dsn 连数据库
	utils.InitConfig()
	utils.InitMySql()

	// 服务真正退出（main 返回）时才关闭连接池；defer 是 LIFO，
	// 这里放在 Shutdown 之前也没问题——真正执行是在 main 返回那一刻，
	// 此时 Shutdown 已经让在途请求处理完了。
	defer utils.CloseDB()

	r := router.Init()
	r.Run(viper.GetString("port.server"))

	srv := &http.Server{
		Addr:    ":8080",
		Handler: r,
	}

	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("启动失败: %v", err)
		}
	}()

	// 等待退出信号（Ctrl+C 或 kill）
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("shutting down...")

	// 先停 HTTP：不再接新请求，等待在途请求处理完
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("强制关闭: %v", err)
	}

	// main 返回 → 执行上面注册的 defer → utils.CloseDB() 关闭连接池
}
