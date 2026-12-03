package npc

import (
	"fmt"
	"math"
	"sync"
)

// Dispatcher 集中调度 NPC 点击、确认与功能购买事件
type Dispatcher struct {
	mu              sync.RWMutex
	catHandlers     map[Category]ActionHandler
	npcHandlers     map[int32]ActionHandler
	pendingConfirms map[int32]int32 // 玩家 CharID -> 待确认的 NPCID
}

var globalDispatcher = NewDispatcher()

// NewDispatcher 创建全新的交互调度器
func NewDispatcher() *Dispatcher {
	d := &Dispatcher{
		catHandlers:     make(map[Category]ActionHandler),
		npcHandlers:     make(map[int32]ActionHandler),
		pendingConfirms: make(map[int32]int32),
	}

	// 注册各大类的默认动作处理器
	d.catHandlers[CategoryShop] = NewShopActionHandler()
	d.catHandlers[CategoryBattle] = NewBattleActionHandler()
	d.catHandlers[CategoryReward] = NewRewardActionHandler()
	d.catHandlers[CategoryRealm] = NewRealmActionHandler()
	d.catHandlers[CategoryDialogue] = NewDialogueActionHandler()
	d.catHandlers[CategoryFunction] = NewDialogueActionHandler()

	// 注册特定 NPC 专属定制处理器
	d.npcHandlers[70013] = NewForgeActionHandler()       // 连成大师：提示装备强化与追加功能已关闭并引导前往天工铸造师
	d.npcHandlers[70038] = NewCraftMasterActionHandler() // 天工铸造师：装备品质提升与升阶锻造工坊

	return d
}

// RegisterCustomHandler 针对特定 NPCID 绑定专属动作处理器
func (d *Dispatcher) RegisterCustomHandler(npcID int32, handler ActionHandler) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.npcHandlers[npcID] = handler
}

// RegisterCategoryHandler 为指定大类注册通用动作处理器
func (d *Dispatcher) RegisterCategoryHandler(cat Category, handler ActionHandler) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.catHandlers[cat] = handler
}

// GetHandler 检索指定 NPC 绑定的动作处理器，优先取定制处理器，次选大类通用处理器
func (d *Dispatcher) GetHandler(def *Definition) ActionHandler {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if handler, exists := d.npcHandlers[def.ID]; exists {
		return handler
	}
	if handler, exists := d.catHandlers[def.Category]; exists {
		return handler
	}
	return d.catHandlers[CategoryDialogue]
}

// RecordPending 登记玩家与某 NPC 的待确认状态
func (d *Dispatcher) RecordPending(playerID int32, npcID int32) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.pendingConfirms[playerID] = npcID
}

// PopPending 获取并清除玩家当前的待确认 NPCID
func (d *Dispatcher) PopPending(playerID int32) (int32, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	id, ok := d.pendingConfirms[playerID]
	if ok {
		delete(d.pendingConfirms, playerID)
	}
	return id, ok
}

// ClearPending 清理指定玩家挂起的 NPC 待确认记录
func (d *Dispatcher) ClearPending(playerID int32) {
	if playerID <= 0 {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.pendingConfirms, playerID)
}

// checkDistance 校验玩家与 NPC 之间的网格距离，防止跨地图或超视距交互
func checkDistance(player PlayerBridge, def *Definition) bool {
	mapID, px, py := player.GetPosition()
	if mapID != def.MapID {
		return false
	}
	dx := math.Abs(float64(px - def.X))
	dy := math.Abs(float64(py - def.Y))
	return dx <= 25 && dy <= 25
}

// DispatchClick 处理客户端点击交互事件（OpCode 2405）
func (d *Dispatcher) DispatchClick(session SessionBridge, npcID int32, subCmd int8) error {
	def, found := GetNPC(npcID)
	if !found {
		session.SendNotice("目标 NPC 不存在。")
		return fmt.Errorf("npc %d not found", npcID)
	}

	player := session.GetPlayer()
	if player == nil {
		return fmt.Errorf("player not found")
	}

	if !checkDistance(player, def) {
		session.SendNotice("距离太远，请走近些再行对话。")
		return fmt.Errorf("too far from npc %d", npcID)
	}

	ctx := &ActionContext{
		Session: session,
		Player:  player,
		NPC:     def,
		SubCmd:  subCmd,
	}

	handler := d.GetHandler(def)
	if err := handler.OnClick(ctx); err != nil {
		return err
	}

	// 记录待确认挂起状态
	d.RecordPending(player.GetID(), npcID)
	return nil
}

// DispatchConfirm 处理客户端弹窗二次确认事件（OpCode 1176 SubCmd 4）
func (d *Dispatcher) DispatchConfirm(session SessionBridge, npcID int32) error {
	player := session.GetPlayer()
	if player == nil {
		return fmt.Errorf("player not found")
	}

	pendingID, hasPending := d.PopPending(player.GetID())
	if !hasPending || pendingID != npcID {
		// 容错：若客户端直连确认，校验 NPC 是否真实存在
		pendingID = npcID
	}

	def, found := GetNPC(pendingID)
	if !found {
		return fmt.Errorf("pending npc %d not found", pendingID)
	}

	if !checkDistance(player, def) {
		session.SendNotice("距离太远，交互已取消。")
		return fmt.Errorf("too far from npc %d on confirm", pendingID)
	}

	ctx := &ActionContext{
		Session: session,
		Player:  player,
		NPC:     def,
		SubCmd:  4,
	}

	handler := d.GetHandler(def)
	return handler.OnConfirm(ctx)
}

// DispatchPurchase 处理客户端向商店购买道具事件（OpCode 1033）
func (d *Dispatcher) DispatchPurchase(session SessionBridge, npcID int32, prototypeID int32, quantity int32) error {
	def, found := GetNPC(npcID)
	if !found {
		session.SendNotice("目标商店掌柜不存在。")
		return fmt.Errorf("shop npc %d not found", npcID)
	}

	player := session.GetPlayer()
	if player == nil {
		return fmt.Errorf("player not found")
	}

	if !checkDistance(player, def) {
		session.SendNotice("离掌柜太远，无法挑选货品。")
		return fmt.Errorf("too far from shop npc %d", npcID)
	}

	ctx := &ActionContext{
		Session: session,
		Player:  player,
		NPC:     def,
	}

	handler := d.GetHandler(def)
	return handler.OnPurchase(ctx, prototypeID, quantity)
}

// DispatchClick 全局调度点击交互
func DispatchClick(session SessionBridge, npcID int32, subCmd int8) error {
	return globalDispatcher.DispatchClick(session, npcID, subCmd)
}

// DispatchConfirm 全局调度二次确认
func DispatchConfirm(session SessionBridge, npcID int32) error {
	return globalDispatcher.DispatchConfirm(session, npcID)
}

// DispatchPurchase 全局调度商店购买
func DispatchPurchase(session SessionBridge, npcID int32, prototypeID int32, quantity int32) error {
	return globalDispatcher.DispatchPurchase(session, npcID, prototypeID, quantity)
}

// RegisterCustomHandler 全局注册特定 NPC 的专属处理器
func RegisterCustomHandler(npcID int32, handler ActionHandler) {
	globalDispatcher.RegisterCustomHandler(npcID, handler)
}

// ClearPending 清理指定玩家的全局 NPC 交互挂起状态
func ClearPending(playerID int32) {
	globalDispatcher.ClearPending(playerID)
}

