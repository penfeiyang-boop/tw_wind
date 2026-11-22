package storage

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"strings"
)

var (
	// ErrNotFound 请求的目标记录不存在
	ErrNotFound = errors.New("storage: 请求的记录不存在")

	// ErrDuplicateUsername 注册用户名已被占用
	ErrDuplicateUsername = errors.New("storage: 该用户名已被注册")

	// ErrDuplicateCharName 角色名称全局重复
	ErrDuplicateCharName = errors.New("storage: 该角色名已被占用")

	// ErrInvalidSlot 槽位编号超出合法范围（天问仅支持 0, 1, 2）
	ErrInvalidSlot = errors.New("storage: 槽位编号无效，仅允许 0, 1, 2")

	// ErrSlotOccupied 账号指定槽位已有存量角色
	ErrSlotOccupied = errors.New("storage: 该账号的指定槽位已被占用")

	// ErrAccountSlotsFull 账号角色槽位已满（最多容纳 3 个角色）
	ErrAccountSlotsFull = errors.New("storage: 账号角色槽位已满（最多容纳 3 个人物角色）")

	// ErrCharacterNotOwned 角色不属于指定账号，越权操作
	ErrCharacterNotOwned = errors.New("storage: 该角色不属于指定账号，无权操作")

	// ErrCharacterOnline 角色当前处于在线状态，禁止转移或敏感操作
	ErrCharacterOnline = errors.New("storage: 角色当前处于在线状态，不可进行转移交易")

	// ErrRevisionConflict 数据版本并发冲突，已放弃本次覆盖写入
	ErrRevisionConflict = errors.New("storage: 数据版本冲突（Revision 不一致），存档已被保护")

	// ErrInvalidCredentials 登录凭证验证失败
	ErrInvalidCredentials = errors.New("storage: 用户名或密码错误")
)

// Store 统一持久化存储门面接口，解耦具体底层数据库技术选型
type Store interface {
	io.Closer

	// CreateAccount 创建新账号
	CreateAccount(username, password string) (*Account, error)

	// AuthenticateAccount 校验账号登录凭据
	AuthenticateAccount(username, password string) (*Account, error)

	// GetAccountByID 按照全局账号流水号检索
	GetAccountByID(accountID int64) (*Account, error)

	// GetAccountByUsername 按照用户名精确检索
	GetAccountByUsername(username string) (*Account, error)

	// UpdateAccountStatus 更新账号状态（正常/禁言/封禁）
	UpdateAccountStatus(accountID int64, status int8) error

	// SetSecurityPassword 设置或更新二级安全锁密码
	SetSecurityPassword(accountID int64, secPwd string) error

	// UpdateLastLogin 记录账号最新成功登录时刻
	UpdateLastLogin(accountID int64) error

	// GetAccountCharacters 查询账号名下所有可用角色摘要（最多 3 个槽位）
	GetAccountCharacters(accountID int64) ([]*CharacterSummary, error)

	// GetCharacter 获取单个角色的全量持久化实体
	GetCharacter(charID int32) (*CharacterRecord, error)

	// GetCharacterByName 按照角色姓名检索
	GetCharacterByName(name string) (*CharacterRecord, error)

	// CreateCharacter 在指定账号的指定槽位上创建新角色
	CreateCharacter(accountID int64, slotIndex int8, rec *CharacterRecord) (*CharacterRecord, error)

	// SaveCharacter 保存更新角色的属性状态与结构快照
	SaveCharacter(rec *CharacterRecord) error

	// DeleteCharacter 删除指定账号名下的角色
	DeleteCharacter(accountID int64, charID int32) error

	// TransferCharacter 原子事务执行角色跨账号所有权转移与交易
	TransferCharacter(charID int32, fromAccountID, toAccountID int64, targetSlot int8, note string) (*TransferRecord, error)

	// GetTransferHistory 检索指定角色的过往所有权流转交易日志
	GetTransferHistory(charID int32) ([]*TransferRecord, error)
}

// GenerateSalt 生成指定长度的强伪随机十六进制盐值
func GenerateSalt(byteLength int) (string, error) {
	buf := make([]byte, byteLength)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// HashPassword 结合随机盐值与 SHA-256 算法生成不可逆密码散列摘要
func HashPassword(password, salt string) string {
	hasher := sha256.New()
	hasher.Write([]byte(salt))
	hasher.Write([]byte(password))
	return hex.EncodeToString(hasher.Sum(nil))
}

// VerifyPassword 校验明文密码与加盐散列值是否吻合
func VerifyPassword(password, salt, expectedHash string) bool {
	computed := HashPassword(password, salt)
	return subtle.ConstantTimeCompare([]byte(computed), []byte(expectedHash)) == 1
}

// HashSecurityPassword 使用随机盐值与 SHA-256 摘要生成二级安全锁存储串（空字符串直接清除保护）
func HashSecurityPassword(secPwd string) (string, error) {
	trimmed := strings.TrimSpace(secPwd)
	if trimmed == "" {
		return "", nil
	}
	salt, err := GenerateSalt(16)
	if err != nil {
		return "", err
	}
	return salt + ":" + HashPassword(trimmed, salt), nil
}

// VerifySecurityPassword 校验明文二级安全锁密码与数据库存储散列串是否一致
func VerifySecurityPassword(plain, stored string) bool {
	stored = strings.TrimSpace(stored)
	if stored == "" {
		return false
	}
	parts := strings.SplitN(stored, ":", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}
	return VerifyPassword(strings.TrimSpace(plain), parts[0], parts[1])
}

