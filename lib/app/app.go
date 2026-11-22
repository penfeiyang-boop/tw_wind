package app

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	"tw_wind/config"
	"tw_wind/lib/storage"
	"tw_wind/lib/user"
)

// GlobalStore 全局持久化数据库句柄单例
var GlobalStore storage.Store

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// Run 启动天问核心服务端引擎、挂载存储并等待停服信号完成优雅退出
func Run() error {
	log.Println("服务端启动中...")

	if err := config.InitSkills(); err != nil {
		log.Printf("[SkillConfig] 初始化技能配置表警告: %v", err)
	}
	SyncCatalogFromConfig()

	dbPath := envOrDefault("TW_DB_PATH", "data/tianwen.db")
	store, err := storage.OpenSQLite(dbPath)
	if err != nil {
		log.Printf("[Storage] 打开 SQLite 数据库失败，降级为临时内存模式: %v", err)
	} else {
		GlobalStore = store
		user.SetDefaultStore(store)
		log.Printf("[Storage] SQLite 高性能存储引擎就绪 (WAL 模式已生效，数据挂载于 %s)", dbPath)
	}

	httpAddr := envOrDefault("TW_HTTP_ADDR", ":5911")
	tcpAddr := envOrDefault("TW_TCP_ADDR", ":5912")
	httpSrv, tcpLn, err := StartCommunicationServers(httpAddr, tcpAddr)
	if err != nil {
		if GlobalStore != nil {
			user.SetDefaultStore(nil)
			_ = GlobalStore.Close()
			GlobalStore = nil
		}
		return err
	}

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-sigCtx.Done()

	log.Println("收到停服信号，正在保存全部在线角色并关闭网络服务...")
	_ = tcpLn.Close()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		log.Printf("[HTTP %s] 优雅关闭超时: %v", httpAddr, err)
	}

	OnlinePlayers.CloseAllSessions()

	if GlobalStore != nil {
		user.SetDefaultStore(nil)
		if err := GlobalStore.Close(); err != nil {
			log.Printf("[Storage] 关闭数据库连接异常: %v", err)
		}
		GlobalStore = nil
	}
	return nil
}
