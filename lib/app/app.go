package app

import (
	"log"
	"tw_wind/config"
	"tw_wind/lib/storage"
	"tw_wind/lib/user"
)

// GlobalStore 全局持久化数据库句柄单例
var GlobalStore storage.Store

// Run 启动天问核心服务端引擎并装载通信与持久化模块
func Run() error {
	log.Println("服务端启动中...")

	// 初始化技能配置表
	if err := config.InitSkills(); err != nil {
		log.Printf("[SkillConfig] 初始化技能配置表警告: %v", err)
	}
	SyncCatalogFromConfig()

	store, err := storage.OpenSQLite("data/tianwen.db")
	if err != nil {
		log.Printf("[Storage] 打开 SQLite 数据库失败，降级为临时内存模式: %v", err)
	} else {
		GlobalStore = store
		user.SetDefaultStore(store)
		log.Println("[Storage] SQLite 高性能存储引擎就绪 (WAL 模式已生效，数据挂载于 data/tianwen.db)")
	}

	// 启动网络通信服务
	StartCommunication()

	// 阻塞主协程，保持服务运行
	select {}
}
