package app

import (
	"log"
	"net"
	"net/http"
	"tw_wind/lib/user"
)

// 启动所有的网络服务
func StartCommunication() {
	// 启动 5911 HTTP 登录注册服务器
	go startHTTPServer()

	// 启动 5912 TCP 游戏游玩长连接服务器
	go startTCPServer()
}

// 5911 HTTP 登录注册服务
func startHTTPServer() {
	// 创建路由并交由 user.HandleLogin 与 user.HandleSignup 集中处理 HTTP/HTTPS 登录与注册
	mux := http.NewServeMux()
	mux.HandleFunc("/", user.HandleLogin)
	mux.HandleFunc("/signup", user.HandleSignup)
	mux.HandleFunc("/register", user.HandleSignup)

	log.Println("[HTTP 5911] 登录注册服务已启动，监听端口 :5911")
	if err := http.ListenAndServe(":5911", mux); err != nil {
		log.Printf("[HTTP 5911] 启动失败: %v", err)
	}
}

// 5912 TCP 游戏游玩长连接服务
func startTCPServer() {
	listener, err := net.Listen("tcp", ":5912")
	if err != nil {
		log.Printf("[TCP 5912] 启动失败: %v", err)
		return
	}
	defer listener.Close()

	log.Println("[TCP 5912] 游戏服务器已启动，监听端口 :5912")

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Printf("[TCP 5912] 接收客户端连接失败: %v", err)
			continue
		}

		// 每一个连进来的客户端，都开一个独立的协程去处理
		go handleTCPConn(conn)
	}
}

// handleTCPConn 处理每一个连入的 TCP 客户端，移交 GameSession 运行主循环与调度
func handleTCPConn(conn net.Conn) {
	HandleGameConnection(conn)
}
