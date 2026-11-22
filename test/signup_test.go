package test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"tw_wind/lib/storage"
	"tw_wind/lib/user"
)

// TestUsernameValidation 验证用户名格式规则（长度限制、中文与特殊字符过滤）
func TestUsernameValidation(t *testing.T) {
	if err := user.ValidateUsername("ab"); err != user.ErrUsernameTooShort {
		t.Errorf("过短用户名未被拦截: %v", err)
	}

	longName := strings.Repeat("a", 33)
	if err := user.ValidateUsername(longName); err != user.ErrUsernameTooLong {
		t.Errorf("过长用户名未被拦截: %v", err)
	}

	if err := user.ValidateUsername("user@bad!"); err != user.ErrUsernameInvalidChar {
		t.Errorf("包含特殊字符的用户名未被拦截: %v", err)
	}

	if err := user.ValidateUsername("天问_侠客99"); err != nil {
		t.Errorf("合规中文字符、数字与下划线应验证通过，实际得到: %v", err)
	}
}

// TestPasswordValidation 验证密码长度及二次确认比对机制
func TestPasswordValidation(t *testing.T) {
	if err := user.ValidatePassword("123"); err != user.ErrPasswordTooShort {
		t.Errorf("过短密码未被拦截: %v", err)
	}

	if err := user.ValidatePassword("    "); err == nil {
		t.Errorf("全空格密码应被拦截")
	}

	_, err := user.Signup(user.SignupRequest{
		Username:        "valid_user",
		Password:        "pass1234",
		ConfirmPassword: "passDifferent",
	})
	if err != user.ErrPasswordMismatch {
		t.Errorf("两次输入密码不一致未被拦截，实际得到: %v", err)
	}
}

// TestSignupWithPersistentStorage 验证注册业务与底层 SQLite 数据库的联动持久化及立即登录能力
func TestSignupWithPersistentStorage(t *testing.T) {
	tempDB := filepath.Join(t.TempDir(), "signup_db_test.db")
	store, err := storage.OpenSQLite(tempDB)
	if err != nil {
		t.Fatalf("初始化测试数据库失败: %v", err)
	}
	defer store.Close()

	mgr := user.NewAccountManager(store)

	req := user.SignupRequest{
		Username:         "legendary_hero",
		Password:         "sword_and_blade",
		ConfirmPassword:  "sword_and_blade",
		SecurityPassword: "sec_pwd_888",
	}

	// 注册新账号
	acc, err := mgr.RegisterAccount(req.Username, req.Password, req.SecurityPassword)
	if err != nil {
		t.Fatalf("显式注册账号失败: %v", err)
	}
	if acc.Username != "legendary_hero" || acc.AccountID <= 0 {
		t.Fatalf("注册返回数据不符合预期: %+v", acc)
	}

	// 尝试重复注册相同用户名，验证拦截
	_, err = mgr.RegisterAccount(req.Username, "different_pwd")
	if err == nil || err.Error() != "该用户名已被注册" {
		t.Errorf("重复注册同名账号应被拦截，实际得到: %v", err)
	}

	// 注册完成后立即进行登录校验
	authAcc, err := mgr.AuthenticateOrRegister("legendary_hero", "sword_and_blade")
	if err != nil {
		t.Fatalf("新注册账号无法登录: %v", err)
	}
	if authAcc.AccountID != acc.AccountID {
		t.Errorf("登录所得账号流水号与注册时不一致")
	}
}

// TestHandleSignupHTTPJSON 验证通过 HTTP POST JSON 方式提交注册请求
func TestHandleSignupHTTPJSON(t *testing.T) {
	reqBody := user.SignupRequest{
		Username:        "web_player_01",
		Password:        "my_secure_pass",
		ConfirmPassword: "my_secure_pass",
	}
	data, _ := json.Marshal(reqBody)

	req := httptest.NewRequest(http.MethodPost, "/signup", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	user.HandleSignup(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("HTTP JSON 注册响应码异常: %d, body: %s", rec.Code, rec.Body.String())
	}

	var resp user.SignupResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("解析注册响应 JSON 失败: %v", err)
	}
	if resp.Code != 0 || resp.Username != "web_player_01" || resp.AccountID <= 0 {
		t.Errorf("注册响应数据异常: %+v", resp)
	}

	// 再次发送相同请求，应得到 409 Conflict 重复错误
	dupRec := httptest.NewRecorder()
	dupReq := httptest.NewRequest(http.MethodPost, "/signup", bytes.NewReader(data))
	dupReq.Header.Set("Content-Type", "application/json")
	user.HandleSignup(dupRec, dupReq)

	if dupRec.Code != http.StatusConflict {
		t.Errorf("重复注册期望返回 409 Conflict, 实际为: %d", dupRec.Code)
	}
}

// TestHandleSignupHTTPForm 验证通过表单 Form 方式提交注册请求
func TestHandleSignupHTTPForm(t *testing.T) {
	formData := url.Values{}
	formData.Set("username", "form_hero_88")
	formData.Set("password", "form_password")
	formData.Set("confirm_password", "form_password")

	req := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(formData.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	user.HandleSignup(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("HTTP 表单注册响应码异常: %d, body: %s", rec.Code, rec.Body.String())
	}

	var resp user.SignupResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("解析注册响应 JSON 失败: %v", err)
	}
	if resp.Code != 0 || resp.Username != "form_hero_88" {
		t.Errorf("表单注册返回数据异常: %+v", resp)
	}
}

// TestHandleSignupMethodNotAllowed 验证非 POST 请求被拒绝
func TestHandleSignupMethodNotAllowed(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/signup", nil)
	rec := httptest.NewRecorder()

	user.HandleSignup(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET 方式期望返回 405 MethodNotAllowed, 实际为: %d", rec.Code)
	}
}

