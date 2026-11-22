package test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"tw_wind/lib/protocol"
	"tw_wind/lib/user"
)

// TestAccountManagerAuthAndTicket 验证用户鉴权、首次注册与临时门票一次性核验机制
func TestAccountManagerAuthAndTicket(t *testing.T) {
	mgr := user.NewAccountManager()

	acc, err := mgr.AuthenticateOrRegister("swordsman_01", "pass123")
	if err != nil {
		t.Fatalf("首次注册应成功: %v", err)
	}
	if acc.Username != "swordsman_01" || acc.AccountID <= 0 {
		t.Fatalf("注册账号实体数据异常: %+v", acc)
	}

	accAgain, err := mgr.AuthenticateOrRegister("swordsman_01", "pass123")
	if err != nil {
		t.Fatalf("凭据正确时登录应成功: %v", err)
	}
	if accAgain.AccountID != acc.AccountID {
		t.Errorf("相同账号返回流水号不一致")
	}

	_, err = mgr.AuthenticateOrRegister("swordsman_01", "wrong_pass")
	if err == nil {
		t.Errorf("错误密码登录应失败但未返回错误")
	}

	ticket, err := mgr.IssueTicket(acc.AccountID, acc.Username)
	if err != nil {
		t.Fatalf("颁发登录临时凭证失败: %v", err)
	}

	verifiedAcc, ok := mgr.VerifyTicket(ticket)
	if !ok || verifiedAcc.AccountID != acc.AccountID {
		t.Fatalf("门票校验未通过或对应账号不匹配")
	}

	_, secondOk := mgr.VerifyTicket(ticket)
	if secondOk {
		t.Errorf("门票应当是一次性消费的，二次校验不应通过")
	}
}

// TestHandleLoginSuccessFlow 验证 HTTP 5911 接口处理客户端标准登录流程
func TestHandleLoginSuccessFlow(t *testing.T) {
	loginPkt := protocol.NewPacket(protocol.OpClientLogin)
	loginPkt.AddString("test_user_http")
	loginPkt.AddString("secret999")

	body, err := protocol.PackHTTPEnvelope(1001, 1, loginPkt)
	if err != nil {
		t.Fatalf("打包登录请求信封失败: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Host = "192.168.1.100:5911"
	rec := httptest.NewRecorder()

	user.HandleLogin(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("HTTP 响应状态码异常: %d", rec.Code)
	}

	respEnv, err := protocol.ParseHTTPEnvelope(rec.Body.Bytes())
	if err != nil {
		t.Fatalf("解析服务端响应信封失败: %v", err)
	}

	if len(respEnv.Packets) == 0 {
		t.Fatalf("响应中未包含任何业务封包")
	}

	respPkt := respEnv.Packets[0]
	if respPkt.OpCode != protocol.OpLoginGateway {
		t.Fatalf("期望收到网关登录响应 1052, 实际为 %d", respPkt.OpCode)
	}

	ticket, ok := respPkt.GetInt(1)
	if !ok || ticket <= 0 {
		t.Fatalf("未能解析到有效的门票数据: %d", ticket)
	}

	acc, ok := user.VerifyTicket(ticket)
	if !ok || acc.Username != "test_user_http" {
		t.Fatalf("颁发的门票与当前登录账号不匹配")
	}
}

// TestHandleLoginFailureFlow 验证密码错误时下发 IDFAIL 封包
func TestHandleLoginFailureFlow(t *testing.T) {
	_, _ = user.DefaultAccounts.AuthenticateOrRegister("registered_hero", "correct_pass")

	failPkt := protocol.NewPacket(protocol.OpClientLogin)
	failPkt.AddString("registered_hero")
	failPkt.AddString("wrong_pass")

	body, err := protocol.PackHTTPEnvelope(2002, 1, failPkt)
	if err != nil {
		t.Fatalf("打包错误密码请求失败: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	user.HandleLogin(rec, req)

	respEnv, err := protocol.ParseHTTPEnvelope(rec.Body.Bytes())
	if err != nil {
		t.Fatalf("解析失败响应失败: %v", err)
	}

	if len(respEnv.Packets) == 0 {
		t.Fatalf("缺少响应封包")
	}

	respPkt := respEnv.Packets[0]
	reason, ok := respPkt.GetString(3)
	if !ok || reason != "IDFAIL" {
		t.Fatalf("期望收到 IDFAIL 响应，实际为: %s", reason)
	}
}

// TestHandleHandshakeReturnsServerList 验证非标准握手数据或空包能够正确回退至区服列表
func TestHandleHandshakeReturnsServerList(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", bytes.NewReader([]byte("ping")))
	rec := httptest.NewRecorder()

	user.HandleLogin(rec, req)

	respEnv, err := protocol.ParseHTTPEnvelope(rec.Body.Bytes())
	if err != nil {
		t.Fatalf("解析区服列表响应失败: %v", err)
	}

	if len(respEnv.Packets) == 0 {
		t.Fatalf("未收到区服列表封包")
	}

	serverListPkt := respEnv.Packets[0]
	if serverListPkt.OpCode != protocol.OpServerList {
		t.Errorf("期望操作码 %d (OpServerList), 实际得到 %d", protocol.OpServerList, serverListPkt.OpCode)
	}
}

