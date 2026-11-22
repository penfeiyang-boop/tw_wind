package user

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
	"tw_wind/lib/protocol"
	"tw_wind/lib/storage"
)

// Account 用户账号实体
type Account struct {
	AccountID int64  // 账号全局流水号
	Username  string // 登录用户名
	Password  string // 登录密码
	VipLevel  int8   // VIP 等级
	Status    int8   // 状态：0正常，1禁言，2封禁
	CreatedAt int64  // 注册时间戳
}

// TicketSession 登录成功后颁发的临时连接票据
type TicketSession struct {
	Ticket    int32     // 临时数字门票
	AccountID int64     // 对应账号流水号
	Username  string    // 对应账号名
	ExpiresAt time.Time // 票据过期时刻
}

// AccountManager 账号鉴权与临时凭据管理器，支持底层存储持久化与内存会话混编
type AccountManager struct {
	mu           sync.RWMutex
	store        storage.Store
	accounts     map[string]*Account
	accountsByID map[int64]*Account
	tickets      map[int32]TicketSession
	nextID       int64
}

// DefaultAccounts 默认全局账号管理器单例
var DefaultAccounts = NewAccountManager()

// SetDefaultStore 设置全局默认持久化存储引擎
func SetDefaultStore(s storage.Store) {
	DefaultAccounts.SetStore(s)
}

// NewAccountManager 创建新的账号与凭据管理器
func NewAccountManager(store ...storage.Store) *AccountManager {
	mgr := &AccountManager{
		accounts:     make(map[string]*Account),
		accountsByID: make(map[int64]*Account),
		tickets:      make(map[int32]TicketSession),
		nextID:       10001,
	}
	if len(store) > 0 && store[0] != nil {
		mgr.store = store[0]
	}
	return mgr
}

// SetStore 绑定或替换底层持久化存储组件
func (m *AccountManager) SetStore(s storage.Store) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.store = s
}

// AuthenticateOrRegister 验证用户凭据；若账号不存在则自动完成首次注册
func (m *AccountManager) AuthenticateOrRegister(username, password string) (*Account, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, errors.New("用户名不能为空")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	// 优先对接持久化底层数据库
	if m.store != nil {
		stAcc, err := m.store.AuthenticateAccount(username, password)
		if err == nil {
			if stAcc.Status == 2 {
				return nil, errors.New("账号处于封禁状态")
			}
			_ = m.store.UpdateLastLogin(stAcc.AccountID)
			return &Account{
				AccountID: stAcc.AccountID,
				Username:  stAcc.Username,
				VipLevel:  stAcc.VipLevel,
				Status:    stAcc.Status,
				CreatedAt: stAcc.CreatedAt,
			}, nil
		}

		if errors.Is(err, storage.ErrInvalidCredentials) {
			return nil, errors.New("密码不匹配")
		}

		if errors.Is(err, storage.ErrNotFound) {
			newAcc, createErr := m.store.CreateAccount(username, password)
			if createErr != nil {
				return nil, createErr
			}
			log.Printf("[Account] 新用户首次登录自动注册: %s (账号ID: %d)", username, newAcc.AccountID)
			return &Account{
				AccountID: newAcc.AccountID,
				Username:  newAcc.Username,
				VipLevel:  newAcc.VipLevel,
				Status:    newAcc.Status,
				CreatedAt: newAcc.CreatedAt,
			}, nil
		}

		return nil, err
	}

	// 内存备用降级逻辑
	if acc, exists := m.accounts[username]; exists {
		if acc.Password != password {
			return nil, errors.New("密码不匹配")
		}
		if acc.Status == 2 {
			return nil, errors.New("账号处于封禁状态")
		}
		return acc, nil
	}

	acc := &Account{
		AccountID: m.nextID,
		Username:  username,
		Password:  password,
		VipLevel:  1,
		Status:    0,
		CreatedAt: time.Now().UnixMilli(),
	}
	m.nextID++
	m.accounts[username] = acc
	m.accountsByID[acc.AccountID] = acc
	log.Printf("[Account] 新用户首次登录自动注册: %s (账号ID: %d)", username, acc.AccountID)
	return acc, nil
}

// RegisterAccount 专门处理显式注册新账号请求并提供用户名排重校验
func (m *AccountManager) RegisterAccount(username, password string, securityPassword ...string) (*Account, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, errors.New("用户名不能为空")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	var secPwd string
	if len(securityPassword) > 0 {
		secPwd = strings.TrimSpace(securityPassword[0])
	}

	if m.store != nil {
		stAcc, err := m.store.CreateAccount(username, password)
		if err != nil {
			if errors.Is(err, storage.ErrDuplicateUsername) {
				return nil, errors.New("该用户名已被注册")
			}
			return nil, err
		}
		if secPwd != "" {
			if err := m.store.SetSecurityPassword(stAcc.AccountID, secPwd); err != nil {
				return nil, err
			}
		}
		log.Printf("[Account] 新用户显式注册成功: %s (账号ID: %d)", username, stAcc.AccountID)
		return &Account{
			AccountID: stAcc.AccountID,
			Username:  stAcc.Username,
			VipLevel:  stAcc.VipLevel,
			Status:    stAcc.Status,
			CreatedAt: stAcc.CreatedAt,
		}, nil
	}

	if _, exists := m.accounts[username]; exists {
		return nil, errors.New("该用户名已被注册")
	}

	acc := &Account{
		AccountID: m.nextID,
		Username:  username,
		Password:  password,
		VipLevel:  1,
		Status:    0,
		CreatedAt: time.Now().UnixMilli(),
	}
	m.nextID++
	m.accounts[username] = acc
	m.accountsByID[acc.AccountID] = acc
	log.Printf("[Account] 新用户显式注册成功: %s (账号ID: %d)", username, acc.AccountID)
	return acc, nil
}

// RegisterAccount 便捷全局显式注册函数
func RegisterAccount(username, password string, securityPassword ...string) (*Account, error) {
	return DefaultAccounts.RegisterAccount(username, password, securityPassword...)
}

// IssueTicket 为指定账号生成一次性整型连接凭证，默认有效期 5 分钟
func (m *AccountManager) IssueTicket(accountID int64, username string) (int32, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	for t, session := range m.tickets {
		if now.After(session.ExpiresAt) {
			delete(m.tickets, t)
		}
	}

	for attempt := 0; attempt < 16; attempt++ {
		var raw [4]byte
		if _, err := rand.Read(raw[:]); err != nil {
			return 0, err
		}
		ticket := int32(binary.BigEndian.Uint32(raw[:]) & 0x7fffffff)
		if ticket <= 0 {
			ticket = 100001
		}
		if _, exists := m.tickets[ticket]; exists {
			continue
		}
		m.tickets[ticket] = TicketSession{
			Ticket:    ticket,
			AccountID: accountID,
			Username:  username,
			ExpiresAt: now.Add(5 * time.Minute),
		}
		return ticket, nil
	}
	return 0, errors.New("生成登录票据碰撞异常")
}

// VerifyTicket 供长连接服务器校验客户端提交的临时票据并获取账号信息
func (m *AccountManager) VerifyTicket(ticket int32) (*Account, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	session, exists := m.tickets[ticket]
	if !exists {
		return nil, false
	}
	if time.Now().After(session.ExpiresAt) {
		delete(m.tickets, ticket)
		return nil, false
	}

	delete(m.tickets, ticket)
	if m.store != nil {
		stAcc, err := m.store.GetAccountByID(session.AccountID)
		if err == nil && stAcc != nil {
			if stAcc.Status == 2 {
				return nil, false
			}
			return &Account{
				AccountID: stAcc.AccountID,
				Username:  stAcc.Username,
				VipLevel:  stAcc.VipLevel,
				Status:    stAcc.Status,
				CreatedAt: stAcc.CreatedAt,
			}, true
		}
	}

	acc, ok := m.accountsByID[session.AccountID]
	if !ok {
		acc = &Account{
			AccountID: session.AccountID,
			Username:  session.Username,
			VipLevel:  1,
			Status:    0,
			CreatedAt: time.Now().UnixMilli(),
		}
	}
	if acc.Status == 2 {
		return nil, false
	}
	return acc, true
}

// GetAccount 按照全局流水号检索账号
func (m *AccountManager) GetAccount(accountID int64) (*Account, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.store != nil {
		stAcc, err := m.store.GetAccountByID(accountID)
		if err == nil && stAcc != nil {
			return &Account{
				AccountID: stAcc.AccountID,
				Username:  stAcc.Username,
				VipLevel:  stAcc.VipLevel,
				Status:    stAcc.Status,
				CreatedAt: stAcc.CreatedAt,
			}, true
		}
	}

	acc, ok := m.accountsByID[accountID]
	return acc, ok
}

// VerifyTicket 便捷全局验证函数
func VerifyTicket(ticket int32) (*Account, bool) {
	return DefaultAccounts.VerifyTicket(ticket)
}

// extractCredentials 从封包中提取用户名与密码
func extractCredentials(pkt *protocol.Packet) (username, password string, ok bool) {
	if pkt == nil {
		return "", "", false
	}
	u, uok := pkt.GetString(0)
	p, pok := pkt.GetString(1)
	if !uok || !pok {
		return "", "", false
	}
	return u, p, true
}

// resolveHost 根据客户端请求头推导游戏服务器 IP 或域名
func resolveHost(r *http.Request) string {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if host == "" || host == "localhost" {
		host = "127.0.0.1"
	}
	return host
}

// HandleLogin 专职处理来自 HTTP/HTTPS 的客户端登录与分区请求（默认端口 5911）
func HandleLogin(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if r.Body != nil {
		_ = r.Body.Close()
	}
	if err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	log.Printf("[HTTP 5911] 收到客户端登录请求，数据长度: %d 字节", len(body))

	envelope, err := protocol.ParseHTTPEnvelope(body)
	if err != nil {
		log.Printf("[HTTP 5911] 握手请求或非标准数据包，推送默认服务器列表: %v", err)
		_ = protocol.WriteHTTPResponse(w, 888888, 100001, protocol.NewServerListPacket())
		return
	}

	var request *protocol.Packet
	if len(envelope.Packets) > 0 {
		request = envelope.Packets[0]
	}

	if request == nil || (request.OpCode != protocol.OpClientLogin && request.OpCode != protocol.OpQueryLogin) {
		_ = protocol.WriteHTTPResponse(w, envelope.Session, envelope.Counter, protocol.NewServerListPacket())
		return
	}

	username, password, ok := extractCredentials(request)
	if !ok {
		_ = protocol.WriteHTTPResponse(w, envelope.Session, envelope.Counter, protocol.NewLoginFailurePacket())
		return
	}

	account, err := DefaultAccounts.AuthenticateOrRegister(username, password)
	if err != nil {
		log.Printf("[HTTP 5911] 账号 %s 认证失败: %v", username, err)
		_ = protocol.WriteHTTPResponse(w, envelope.Session, envelope.Counter, protocol.NewLoginFailurePacket())
		return
	}

	ticket, err := DefaultAccounts.IssueTicket(account.AccountID, account.Username)
	if err != nil {
		log.Printf("[HTTP 5911] 账号 %s 颁发票据失败: %v", username, err)
		_ = protocol.WriteHTTPResponse(w, envelope.Session, envelope.Counter, protocol.NewLoginFailurePacket())
		return
	}

	host := resolveHost(r)
	const tcpPort int32 = 5912

	log.Printf("[HTTP 5911] 账号 %s (ID: %d) 登录成功，颁发票据: %d，引导重定向至 TCP %s:%d",
		account.Username, account.AccountID, ticket, host, tcpPort)

	respPkt := protocol.NewLoginSuccessPacket(account.AccountID, ticket, host, tcpPort)
	_ = protocol.WriteHTTPResponse(w, envelope.Session, envelope.Counter, respPkt)
}
