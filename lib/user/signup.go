package user

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	// ErrUsernameTooShort 用户名长度低于下限
	ErrUsernameTooShort = errors.New("用户名长度至少为 3 个字符")

	// ErrUsernameTooLong 用户名长度超过上限
	ErrUsernameTooLong = errors.New("用户名长度不能超过 32 个字符")

	// ErrUsernameInvalidChar 用户名包含非法特殊字符
	ErrUsernameInvalidChar = errors.New("用户名仅支持中文字符、英文字母、数字及下划线")

	// ErrPasswordTooShort 密码长度低于下限
	ErrPasswordTooShort = errors.New("密码长度至少为 4 个字符")

	// ErrPasswordTooLong 密码长度超过上限
	ErrPasswordTooLong = errors.New("密码长度不能超过 32 个字符")

	// ErrPasswordMismatch 确认密码与原密码不一致
	ErrPasswordMismatch = errors.New("两次输入的密码不一致")
)

// SignupRequest 账号注册请求参数实体，兼容 JSON 反序列化与表单映射
type SignupRequest struct {
	Username         string `json:"username"`                    // 注册登录用户名
	Password         string `json:"password"`                    // 登录密码
	ConfirmPassword  string `json:"confirm_password,omitempty"`  // 确认密码（可选，供前端两次校验）
	SecurityPassword string `json:"security_password,omitempty"` // 二级安全锁密码（可选）
}

// SignupResponse 账号注册统一接口响应实体
type SignupResponse struct {
	Code      int    `json:"code"`                 // 状态码：0 为成功，非 0 为异常错误码
	Message   string `json:"message"`              // 结果描述信息
	AccountID int64  `json:"account_id,omitempty"` // 注册成功分配的全局账号流水号
	Username  string `json:"username,omitempty"`   // 注册成功的账号名
}

// ValidateUsername 校验用户名长度及合法字符规则
func ValidateUsername(username string) error {
	username = strings.TrimSpace(username)
	charCount := utf8.RuneCountInString(username)
	if charCount < 3 {
		return ErrUsernameTooShort
	}
	if charCount > 32 {
		return ErrUsernameTooLong
	}

	for _, r := range username {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return ErrUsernameInvalidChar
		}
	}
	return nil
}

// ValidatePassword 校验密码基础安全性与长度边界
func ValidatePassword(password string) error {
	if len(password) < 4 {
		return ErrPasswordTooShort
	}
	if len(password) > 32 {
		return ErrPasswordTooLong
	}
	if strings.TrimSpace(password) == "" {
		return errors.New("密码不能全为空白字符")
	}
	return nil
}

// Signup 执行完整的用户注册业务流，包含格式检验、二次密码确认与持久化入库
func Signup(req SignupRequest) (*Account, error) {
	username := strings.TrimSpace(req.Username)
	if err := ValidateUsername(username); err != nil {
		return nil, err
	}
	if err := ValidatePassword(req.Password); err != nil {
		return nil, err
	}

	if req.ConfirmPassword != "" && req.Password != req.ConfirmPassword {
		return nil, ErrPasswordMismatch
	}

	return RegisterAccount(username, req.Password, req.SecurityPassword)
}

// HandleSignup 专职处理通过 HTTP 提交的账号注册请求（支持 JSON 与 Form 表单）
func HandleSignup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONResponse(w, http.StatusMethodNotAllowed, SignupResponse{
			Code:    http.StatusMethodNotAllowed,
			Message: "仅支持 POST 请求方式",
		})
		return
	}

	var req SignupRequest
	contentType := r.Header.Get("Content-Type")

	if strings.Contains(contentType, "application/json") {
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if r.Body != nil {
			_ = r.Body.Close()
		}
		if err != nil {
			writeJSONResponse(w, http.StatusBadRequest, SignupResponse{
				Code:    http.StatusBadRequest,
				Message: "读取请求体失败",
			})
			return
		}
		if err := json.Unmarshal(body, &req); err != nil {
			writeJSONResponse(w, http.StatusBadRequest, SignupResponse{
				Code:    http.StatusBadRequest,
				Message: fmt.Sprintf("JSON 请求格式解析失败: %v", err),
			})
			return
		}
	} else {
		if err := r.ParseForm(); err != nil {
			writeJSONResponse(w, http.StatusBadRequest, SignupResponse{
				Code:    http.StatusBadRequest,
				Message: "表单参数解析失败",
			})
			return
		}
		req.Username = r.FormValue("username")
		req.Password = r.FormValue("password")
		req.ConfirmPassword = r.FormValue("confirm_password")
		req.SecurityPassword = r.FormValue("security_password")
	}

	acc, err := Signup(req)
	if err != nil {
		status := http.StatusBadRequest
		if err.Error() == "该用户名已被注册" {
			status = http.StatusConflict
		}
		writeJSONResponse(w, status, SignupResponse{
			Code:    status,
			Message: err.Error(),
		})
		return
	}

	writeJSONResponse(w, http.StatusOK, SignupResponse{
		Code:      0,
		Message:   "注册成功",
		AccountID: acc.AccountID,
		Username:  acc.Username,
	})
}

// writeJSONResponse 将注册响应结果序列化为 JSON 并写回响应流
func writeJSONResponse(w http.ResponseWriter, statusCode int, resp SignupResponse) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(resp)
}
