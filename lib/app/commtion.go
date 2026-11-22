package app

import (
	"errors"
	"log"
	"net"
	"net/http"
	"time"
	"tw_wind/lib/user"
)

// StartCommunication 使用默认端口启动 HTTP 登录注册与 TCP 游戏通信服务
func StartCommunication() {
	if _, _, err := StartCommunicationServers(":5911", ":5912"); err != nil {
		log.Printf("[Communication] 网络服务启动失败: %v", err)
	}
}

// StartCommunicationServers 同步绑定 HTTP 与 TCP 监听端口并启动服务协程
func StartCommunicationServers(httpAddr, tcpAddr string) (*http.Server, net.Listener, error) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", user.HandleLogin)
	mux.HandleFunc("/signup", user.HandleSignup)
	mux.HandleFunc("/register", user.HandleSignup)

	httpSrv := &http.Server{
		Addr:              httpAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	httpLn, err := net.Listen("tcp", httpAddr)
	if err != nil {
		return nil, nil, err
	}

	tcpLn, err := net.Listen("tcp", tcpAddr)
	if err != nil {
		_ = httpLn.Close()
		return nil, nil, err
	}

	log.Printf("[HTTP %s] 登录注册服务已启动", httpAddr)
	go func() {
		if err := httpSrv.Serve(httpLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("[HTTP %s] 服务异常退出: %v", httpAddr, err)
		}
	}()

	log.Printf("[TCP %s] 游戏服务器已启动", tcpAddr)
	go func() {
		for {
			conn, err := tcpLn.Accept()
			if err != nil {
				if errors.Is(err, net.ErrClosed) {
					return
				}
				log.Printf("[TCP %s] 接收客户端连接失败: %v", tcpAddr, err)
				continue
			}
			go handleTCPConn(conn)
		}
	}()

	return httpSrv, tcpLn, nil
}

// handleTCPConn 处理连入的 TCP 客户端并移交 GameSession 主循环调度
func handleTCPConn(conn net.Conn) {
	HandleGameConnection(conn)
}
