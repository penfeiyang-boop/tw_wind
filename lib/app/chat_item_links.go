package app

import (
	"strconv"
	"strings"
	"sync"

	"tw_wind/config"
)

const (
	defaultChatItemLinkCapacity = 2048
	minChatItemLinkProtoID      = int64(301)
	maxChatItemLinkProtoID      = int64(1000005211616)
	maxChatItemLinkInstanceID   = int64(1000000000)
)

type chatItemDetailSnapshot struct {
	ProtoID      int32
	Desc         string
	RequiredSect int8
}

// chatItemLinkStore 保存聊天频道分享过的装备与道具详情快照，确保发送者丢弃或离线后其他玩家仍可查看一致详情
type chatItemLinkStore struct {
	mu         sync.RWMutex
	maxEntries int
	order      []int32
	entries    map[int32]chatItemDetailSnapshot
}

// GlobalChatItemLinks 全局聊天分享物品链接快照缓存单例
var GlobalChatItemLinks = newChatItemLinkStore(defaultChatItemLinkCapacity)

func newChatItemLinkStore(maxEntries int) *chatItemLinkStore {
	if maxEntries <= 0 {
		maxEntries = defaultChatItemLinkCapacity
	}
	return &chatItemLinkStore{
		maxEntries: maxEntries,
		order:      make([]int32, 0, maxEntries),
		entries:    make(map[int32]chatItemDetailSnapshot, maxEntries),
	}
}

// Record 写入或更新指定实例编号的聊天分享物品详情快照，超出容量时按最早记录顺序淘汰
func (s *chatItemLinkStore) Record(instanceID int32, protoID int32, desc string) {
	s.RecordWithSect(instanceID, protoID, desc, 0)
}

// RecordWithSect 写入或更新指定实例编号及门派限制的聊天分享物品详情快照，超出容量时按最早记录顺序淘汰
func (s *chatItemLinkStore) RecordWithSect(instanceID int32, protoID int32, desc string, requiredSect int8) {
	if s == nil || instanceID <= 0 || desc == "" {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.entries[instanceID]; !exists {
		if len(s.order) >= s.maxEntries {
			evictID := s.order[0]
			s.order = s.order[1:]
			delete(s.entries, evictID)
		}
		s.order = append(s.order, instanceID)
	}
	s.entries[instanceID] = chatItemDetailSnapshot{
		ProtoID:      protoID,
		Desc:         desc,
		RequiredSect: requiredSect,
	}
}

// Lookup 按物品实例编号查询已分享的聊天装备详情快照
func (s *chatItemLinkStore) Lookup(instanceID int32) (int32, string, bool) {
	return s.LookupForViewer(instanceID, 0)
}

// LookupForViewer 按物品实例编号与查看者门派查询并动态调整门派文字颜色的聊天装备详情快照
func (s *chatItemLinkStore) LookupForViewer(instanceID int32, viewerSect int8) (int32, string, bool) {
	if s == nil || instanceID <= 0 {
		return 0, "", false
	}

	s.mu.RLock()
	snap, ok := s.entries[instanceID]
	s.mu.RUnlock()
	if !ok {
		return 0, "", false
	}
	return snap.ProtoID, config.ApplyViewerSectColor(snap.Desc, snap.RequiredSect, viewerSect), true
}

// Reset 清空聊天分享物品快照缓存，供测试环境重置状态使用
func (s *chatItemLinkStore) Reset() {
	if s == nil {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.order = s.order[:0]
	s.entries = make(map[int32]chatItemDetailSnapshot, s.maxEntries)
}

// extractChatItemLinkInstanceIDs 解析聊天正文中的 #(protoOrIcon,instanceID) 链接并提取去重后的有效物品流水号
func extractChatItemLinkInstanceIDs(message string) []int32 {
	if message == "" {
		return nil
	}

	var result []int32
	seen := make(map[int32]struct{})
	rest := message

	for {
		start := strings.Index(rest, "#(")
		if start == -1 {
			break
		}
		rest = rest[start+2:]
		closeIdx := strings.IndexByte(rest, ')')
		if closeIdx == -1 {
			break
		}
		token := rest[:closeIdx]
		if nestedIdx := strings.Index(token, "#("); nestedIdx != -1 {
			rest = rest[nestedIdx:]
			continue
		}

		commaIdx := strings.IndexByte(token, ',')
		if commaIdx > 0 && commaIdx < len(token)-1 {
			leftVal, errLeft := strconv.ParseInt(token[:commaIdx], 10, 64)
			rightVal, errRight := strconv.ParseInt(token[commaIdx+1:], 10, 64)
			if errLeft == nil && errRight == nil &&
				leftVal >= minChatItemLinkProtoID && leftVal <= maxChatItemLinkProtoID &&
				rightVal > 0 && rightVal <= maxChatItemLinkInstanceID {
				instID := int32(rightVal)
				if _, dup := seen[instID]; !dup {
					seen[instID] = struct{}{}
					result = append(result, instID)
				}
			}
		}
		rest = rest[closeIdx+1:]
	}

	return result
}

// recordChatSharedItems 提取发送方在聊天消息中引用的装备并记录其当前详情快照
func recordChatSharedItems(sender *Player, message string) {
	if sender == nil || message == "" {
		return
	}
	for _, instID := range extractChatItemLinkInstanceIDs(message) {
		if protoID, desc, reqSect, ok := sender.FormatItemDetailSnapshotByInstanceID(int64(instID), 0); ok {
			GlobalChatItemLinks.RecordWithSect(instID, protoID, desc, reqSect)
		}
	}
}
