package test

import (
	"net"
	"strings"
	"testing"
	"tw_wind/lib/app"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

// mockSessionBridge 为单元测试提供轻量会话桩
type mockSessionBridge struct {
	packets   []*protocol.Packet
	notices   []string
	sysMsgs   []string
	player    *app.Player
	curMapID  int32
	curX      int16
	curY      int16
	wealthCnt int
	expCnt    int
}

func newMockSessionBridge(p *app.Player) *mockSessionBridge {
	return &mockSessionBridge{
		packets:  make([]*protocol.Packet, 0),
		notices:  make([]string, 0),
		sysMsgs:  make([]string, 0),
		player:   p,
		curMapID: p.MapID,
		curX:     p.X,
		curY:     p.Y,
	}
}

func (m *mockSessionBridge) SendPacket(pkt *protocol.Packet) error {
	m.packets = append(m.packets, pkt)
	return nil
}

func (m *mockSessionBridge) SendNotice(msg string) {
	m.notices = append(m.notices, msg)
}

func (m *mockSessionBridge) SendSysMsg(msg string) {
	m.sysMsgs = append(m.sysMsgs, msg)
}

func (m *mockSessionBridge) GetPlayer() npc.PlayerBridge {
	return m.player
}

func (m *mockSessionBridge) SwitchScene(targetMapID int32, targetX, targetY int16) bool {
	m.curMapID = targetMapID
	m.curX = targetX
	m.curY = targetY
	m.player.MapID = targetMapID
	m.player.X = targetX
	m.player.Y = targetY
	return true
}

func (m *mockSessionBridge) SyncWealth() {
	m.wealthCnt++
}

func (m *mockSessionBridge) SyncExperience() {
	m.expCnt++
}

func (m *mockSessionBridge) SavePlayer() error {
	return nil
}

func (m *mockSessionBridge) StartTrialBattle(npc *npc.Definition) bool {
	return false
}

func (m *mockSessionBridge) OpenForgeWorkshop(npc *npc.Definition) bool {
	return false
}

// TestNPCDefinitionsAndCategories 验证全局 NPC 实体注册与业务分类划分
func TestNPCDefinitionsAndCategories(t *testing.T) {
	all := npc.GetAllNPCs()
	if len(all) < 21 {
		t.Fatalf("注册 NPC 总数不足，期望至少 21 位，实际: %d", len(all))
	}

	// 验证各大分类均有典型 NPC 部署
	shops := npc.GetNPCsByCategory(npc.CategoryShop)
	battles := npc.GetNPCsByCategory(npc.CategoryBattle)
	rewards := npc.GetNPCsByCategory(npc.CategoryReward)
	realms := npc.GetNPCsByCategory(npc.CategoryRealm)
	dialogues := npc.GetNPCsByCategory(npc.CategoryDialogue)

	if len(shops) < 4 {
		t.Errorf("商店类 NPC 数量不足: %d", len(shops))
	}
	if len(battles) < 2 {
		t.Errorf("战斗类 NPC 数量不足: %d", len(battles))
	}
	if len(rewards) < 3 {
		t.Errorf("奖励类 NPC 数量不足: %d", len(rewards))
	}
	if len(realms) < 4 {
		t.Errorf("秘境传送类 NPC 数量不足: %d", len(realms))
	}
	if len(dialogues) < 5 {
		t.Errorf("对话类 NPC 数量不足: %d", len(dialogues))
	}

	// 校验典型战斗 NPC 属性
	trial, ok := npc.GetNPC(70001)
	if !ok || trial.Name != "试炼剑客" || trial.Category != npc.CategoryBattle {
		t.Fatalf("试炼剑客定义异常: %+v", trial)
	}
	if trial.Battle == nil || trial.Battle.WinExp != 500 || trial.Battle.WinSilver != 1000 {
		t.Errorf("试炼剑客战斗配置异常: %+v", trial.Battle)
	}

	// 校验典型秘境 NPC 属性
	guard, ok := npc.GetNPC(70030)
	if !ok || guard.Name != "灵兽守卫" || guard.Category != npc.CategoryRealm {
		t.Fatalf("灵兽守卫定义异常: %+v", guard)
	}
	if guard.Realm == nil || guard.Realm.TargetMapID != 5 || guard.Realm.MinLevel != 10 {
		t.Errorf("灵兽守卫秘境配置异常: %+v", guard.Realm)
	}
}

// TestShopActionAndPurchase 验证商店类 NPC 点击弹窗货单展示与道具购买
func TestShopActionAndPurchase(t *testing.T) {
	c1, _ := net.Pipe()
	defer c1.Close()

	player := app.NewPlayer(c1, 1001, 0, 101, "试剑客", 1, 1, 1001)
	player.MapID = tw_map.ChanganMapID
	player.X = 53
	player.Y = 61
	player.Wealth.SilverCoins = 500

	session := newMockSessionBridge(player)

	// 点击贵宾使者（NPC 70012）
	err := npc.DispatchClick(session, 70012, 1)
	if err != nil {
		t.Fatalf("点击商店 NPC 失败: %v", err)
	}

	// 期望收到：2405 回执包、1010 商店窗口包、1033 货架商品列表包
	if len(session.packets) < 3 {
		t.Fatalf("商店发包数量不足，期望至少 3 个包，实际: %d", len(session.packets))
	}
	if session.packets[0].OpCode != protocol.OpNPCInteract {
		t.Errorf("第一个包操作码异常: %d", session.packets[0].OpCode)
	}
	if session.packets[1].OpCode != protocol.OpCameraAnchor {
		t.Errorf("第二个包操作码异常: %d", session.packets[1].OpCode)
	}
	if session.packets[2].OpCode != protocol.OpShopPacket {
		t.Errorf("第三个包操作码异常: %d", session.packets[2].OpCode)
	}

	// 购买金创药（PrototypeID: 1000001, 单价 100 两）x2，总花费 200 两
	err = npc.DispatchPurchase(session, 70012, 1000001, 2)
	if err != nil {
		t.Fatalf("购买道具失败: %v", err)
	}
	if player.Wealth.SilverCoins != 300 {
		t.Errorf("银两扣减异常，期望 300，实际: %d", player.Wealth.SilverCoins)
	}
	if session.wealthCnt != 1 {
		t.Errorf("财富同步计数异常: %d", session.wealthCnt)
	}

	// 再次购买 4 个（需 400 两，当前仅剩 300 两），期望拦截
	err = npc.DispatchPurchase(session, 70012, 1000001, 4)
	if err != nil {
		t.Fatalf("余额不足购买流程异常: %v", err)
	}
	if player.Wealth.SilverCoins != 300 {
		t.Errorf("余额不足时不应扣除银两: %d", player.Wealth.SilverCoins)
	}
}

// TestBattleActionAndConfirm 验证战斗切磋类 NPC 交互确认与战胜奖励下发
func TestBattleActionAndConfirm(t *testing.T) {
	c1, _ := net.Pipe()
	defer c1.Close()

	player := app.NewPlayer(c1, 1002, 0, 102, "无双霸刀", 1, 1, 1001)
	player.MapID = tw_map.ChanganMapID
	player.X = 12
	player.Y = 46
	player.Exp = 0
	player.Wealth.SilverCoins = 100

	session := newMockSessionBridge(player)

	// 点击试炼剑客（NPC 70001）
	err := npc.DispatchClick(session, 70001, 1)
	if err != nil {
		t.Fatalf("点击试炼剑客失败: %v", err)
	}

	if len(session.packets) < 2 {
		t.Fatalf("发包数量异常: %d", len(session.packets))
	}
	if session.packets[1].OpCode != protocol.OpNPCDialog {
		t.Errorf("弹窗确认包操作码错误: %d", session.packets[1].OpCode)
	}

	// 确认开战
	err = npc.DispatchConfirm(session, 70001)
	if err != nil {
		t.Fatalf("确认试炼失败: %v", err)
	}

	if player.Exp != 500 {
		t.Errorf("试炼经验未到账，期望 500，实际: %d", player.Exp)
	}
	if player.Wealth.SilverCoins != 1100 {
		t.Errorf("试炼银两未到账，期望 1100，实际: %d", player.Wealth.SilverCoins)
	}
	if session.expCnt != 1 || session.wealthCnt != 1 {
		t.Errorf("属性同步触发异常: exp=%d, wealth=%d", session.expCnt, session.wealthCnt)
	}
}

// TestRewardActionAndConfirm 验证修行福利类 NPC 交互与等级拦截
func TestRewardActionAndConfirm(t *testing.T) {
	c1, _ := net.Pipe()
	defer c1.Close()

	player := app.NewPlayer(c1, 1003, 0, 103, "福泽天问", 1, 1, 1001)
	player.MapID = tw_map.ChanganMapID
	player.X = 43
	player.Y = 39
	player.Exp = 100
	player.Wealth.SilverCoins = 500
	player.Wealth.ImmortalCrystals = 0

	session := newMockSessionBridge(player)

	// 点击福利使者（NPC 70029）
	err := npc.DispatchClick(session, 70029, 1)
	if err != nil {
		t.Fatalf("点击福利使者失败: %v", err)
	}

	// 确认领取福利
	err = npc.DispatchConfirm(session, 70029)
	if err != nil {
		t.Fatalf("领取福利确认失败: %v", err)
	}

	if player.Wealth.ImmortalCrystals != 1000 {
		t.Errorf("福利仙晶未生效，期望 1000，实际: %d", player.Wealth.ImmortalCrystals)
	}
	if player.Wealth.SilverCoins != 100000500 {
		t.Errorf("福利银两未生效，期望 100000500，实际: %d", player.Wealth.SilverCoins)
	}
}

// TestRealmActionAndTeleport 验证秘境引渡与传送类 NPC 跨场景调度
func TestRealmActionAndTeleport(t *testing.T) {
	c1, _ := net.Pipe()
	defer c1.Close()

	player := app.NewPlayer(c1, 1004, 0, 104, "踏云行者", 1, 1, 1001)
	player.MapID = tw_map.ChanganMapID
	player.X = 40
	player.Y = 30
	player.Level = 12 // 满足万兽灵渊等级（≥ 10）

	session := newMockSessionBridge(player)

	// 点击灵兽守卫（NPC 70030）
	err := npc.DispatchClick(session, 70030, 1)
	if err != nil {
		t.Fatalf("点击灵兽守卫失败: %v", err)
	}

	// 确认传送踏入灵兽秘境
	err = npc.DispatchConfirm(session, 70030)
	if err != nil {
		t.Fatalf("确认传送失败: %v", err)
	}

	if session.curMapID != 5 || session.curX != 15 || session.curY != 15 {
		t.Errorf("传送目标场景坐标异常: mapID=%d, x=%d, y=%d", session.curMapID, session.curX, session.curY)
	}
}

// TestNPCDistanceProtection 验证超视距距离安全拦截
func TestNPCDistanceProtection(t *testing.T) {
	c1, _ := net.Pipe()
	defer c1.Close()

	player := app.NewPlayer(c1, 1005, 0, 105, "远方过客", 1, 1, 1001)
	player.MapID = tw_map.ChanganMapID
	player.X = 10
	player.Y = 10 // 距离云游真人 (69, 63) 超过 50 格

	session := newMockSessionBridge(player)

	err := npc.DispatchClick(session, 70033, 1)
	if err == nil {
		t.Fatalf("远距离交互未被安全拦截！")
	}
	if len(session.notices) == 0 || session.notices[0] != "距离太远，请走近些再行对话。" {
		t.Errorf("拦截提示语不符合预期: %+v", session.notices)
	}
}

// TestGameSessionEndToEndNPCInteraction 验证真实 GameSession 协议调度处理 NPC 交互、确认及购买全流程
func TestGameSessionEndToEndNPCInteraction(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	go func() {
		buf := make([]byte, 4096)
		for {
			_, err := c2.Read(buf)
			if err != nil {
				return
			}
		}
	}()

	session := app.NewGameSession(c1)
	player := app.NewPlayer(c1, 8888, 0, 88, "仙途测试者", 1, 1, 1001)
	player.MapID = tw_map.ChanganMapID
	player.X = 53
	player.Y = 61
	player.Wealth.SilverCoins = 1000

	session.SetPlayerForTest(player)
	session.SetStageForTest(app.StageInWorld)

	// 模拟客户端发送 2405 点击 NPC 70012 贵宾使者
	clickPkt := protocol.NewPacket(protocol.OpNPCInteract)
	clickPkt.AddByte(1)
	clickPkt.AddInt(70012)
	clickPkt.AddInt(0)
	clickPkt.AddShort(53)
	clickPkt.AddShort(61)
	clickPkt.AddShort(0)
	clickPkt.AddShort(0)

	session.Dispatch(clickPkt)

	// 模拟客户端发送 1033 购买金创药（PrototypeID: 1000001）x 2
	buyPkt := protocol.NewPacket(protocol.OpShopPacket)
	buyPkt.AddInt(70012)
	buyPkt.AddByte(1)
	buyPkt.AddByte(0)
	buyPkt.AddInt(0)
	buyPkt.AddShort(1)
	buyPkt.AddInt(1000001)
	buyPkt.AddInt(2)
	buyPkt.AddString("")

	session.Dispatch(buyPkt)

	if player.Wealth.SilverCoins != 800 {
		t.Errorf("通过 GameSession 购买后银两扣除异常，期望 800，实际: %d", player.Wealth.SilverCoins)
	}

	// 玩家移步至 (12, 46) 试炼剑客处
	player.X = 12
	player.Y = 46

	trialClick := protocol.NewPacket(protocol.OpNPCInteract)
	trialClick.AddByte(1)
	trialClick.AddInt(70001)
	session.Dispatch(trialClick)

	// 提高测试玩家体质以确保在 10 回合试炼中存活，随后发送 1176 确认开战
	player.Build.BuildOne.Vitality = 500
	player.RecalculateStats()
	player.HP = player.TotalStats.MaxHP
	trialConfirm := protocol.NewPacket(protocol.OpNPCDialog)
	trialConfirm.AddByte(4)
	trialConfirm.AddInt(70001)
	session.Dispatch(trialConfirm)

	// 循环发送玩家普通攻击指令（OpCode 1041），清空 10 名试炼敌方单位并完成结算
	player.TotalStats.PhysAtk = 5000
	for round := int8(1); round <= 12 && session.IsInBattle(); round++ {
		attackCmd := protocol.NewPacket(protocol.OpBattleCommand)
		attackCmd.AddByte(1).AddByte(round).AddInt(100).AddByte(1).AddInt(300).AddInt(0).AddByte(0)
		session.Dispatch(attackCmd)

		turnAck := protocol.NewPacket(protocol.OpBattleControl)
		turnAck.AddByte(2)
		session.Dispatch(turnAck)
	}

	if player.Exp != 500 {
		t.Errorf("通过 GameSession 试炼决胜后经验结算异常，期望 500，实际: %d", player.Exp)
	}
	if player.Wealth.SilverCoins != 1800 {
		t.Errorf("通过 GameSession 试炼决胜后银两结算异常，期望 1800，实际: %d", player.Wealth.SilverCoins)
	}
}

// TestDailyRewardClaim1000Crystals 验证在每日奖励 NPC 处直接领取 1000 仙晶
func TestDailyRewardClaim1000Crystals(t *testing.T) {
	c1, _ := net.Pipe()
	defer c1.Close()

	player := app.NewPlayer(c1, 2001, 0, 201, "仙晶行者", 1, 1, 1001)
	player.MapID = tw_map.ChanganMapID
	player.X = 43
	player.Y = 39
	player.Wealth.ImmortalCrystals = 0

	session := newMockSessionBridge(player)

	// 点击福利使者（NPC 70029）
	err := npc.DispatchClick(session, 70029, 1)
	if err != nil {
		t.Fatalf("点击福利使者失败: %v", err)
	}

	// 确认领取每日福利
	err = npc.DispatchConfirm(session, 70029)
	if err != nil {
		t.Fatalf("确认领取福利失败: %v", err)
	}

	if player.Wealth.ImmortalCrystals != 1000 {
		t.Fatalf("领取仙晶数额异常，期望 1000，实际: %d", player.Wealth.ImmortalCrystals)
	}
	if session.wealthCnt < 1 {
		t.Errorf("未触发财富数据同步")
	}
}

// TestBuyEquipmentAndCombatPowerStacking 验证花费 50 银两选购装备、属性与战斗力自动叠加
func TestBuyEquipmentAndCombatPowerStacking(t *testing.T) {
	c1, _ := net.Pipe()
	defer c1.Close()

	player := app.NewPlayer(c1, 2002, 0, 202, "神剑少侠", 41, 1, 1001)
	player.MapID = tw_map.ChanganMapID
	player.X = 45
	player.Y = 41
	player.Wealth.SilverCoins = 5000
	player.Wealth.ImmortalCrystals = 1000

	baseStats := player.TotalStats
	basePower := player.CalculateCombatPower()

	session := newMockSessionBridge(player)

	// 点击装备商人（NPC 70026 装备(无影碧)）
	err := npc.DispatchClick(session, 70026, 1)
	if err != nil {
		t.Fatalf("点击装备商人失败: %v", err)
	}

	// 选购【桃木剑】（PrototypeID: 1600090030，单价 50 仙晶）
	err = npc.DispatchPurchase(session, 70026, 1600090030, 1)
	if err != nil {
		t.Fatalf("选购桃木剑失败: %v", err)
	}

	// 校验仙晶扣减 50
	if player.Wealth.ImmortalCrystals != 950 {
		t.Fatalf("仙晶扣除异常，期望 950，实际: %d", player.Wealth.ImmortalCrystals)
	}

	// 校验购买后直接进入角色随身背包（不直接替换身上穿戴）
	bagSword, _, inBag := player.FindBagItem(1600090030)
	if !inBag || bagSword == nil || !strings.HasPrefix(bagSword.Name, "桃木剑") {
		t.Fatalf("桃木剑购买后未进入随身背包: %+v", bagSword)
	}

	// 玩家主动从背包穿戴桃木剑
	_, _, err = player.EquipItemFromBag(bagSword.InstanceID)
	if err != nil {
		t.Fatalf("从背包穿戴桃木剑失败: %v", err)
	}

	// 校验武器已装备上身
	weapon, hasWeapon := player.GetFirstGear()
	if !hasWeapon || weapon.Slot != 13 || !strings.HasPrefix(weapon.Name, "桃木剑") {
		t.Fatalf("桃木剑未正确装备至角色身上: %+v", weapon)
	}

	// 校验属性叠加：物理攻击至少增加 45
	newStats := player.TotalStats
	if newStats.PhysAtk-baseStats.PhysAtk < 45 {
		t.Errorf("物理攻击叠加异常: 旧=%d, 新=%d", baseStats.PhysAtk, newStats.PhysAtk)
	}

	// 校验战斗力叠加
	newPower := player.CalculateCombatPower()
	if newPower <= basePower {
		t.Fatalf("穿戴装备后战斗力未叠加！旧战力=%d, 新战力=%d", basePower, newPower)
	}

	// 再次花费 50 仙晶选购【轻皮甲】（PrototypeID: 200090000，防具衣服）
	err = npc.DispatchPurchase(session, 70026, 200090000, 1)
	if err != nil {
		t.Fatalf("选购轻皮甲失败: %v", err)
	}

	if player.Wealth.ImmortalCrystals != 900 {
		t.Fatalf("仙晶二次扣减异常，期望 900，实际: %d", player.Wealth.ImmortalCrystals)
	}

	// 校验防具进入随身背包并穿戴
	bagArmor, _, armorInBag := player.FindBagItem(200090000)
	if !armorInBag || bagArmor == nil {
		t.Fatalf("轻皮甲未进入随身背包: %+v", bagArmor)
	}
	_, _, err = player.EquipItemFromBag(bagArmor.InstanceID)
	if err != nil {
		t.Fatalf("穿戴轻皮甲失败: %v", err)
	}

	armorStats := player.TotalStats
	if armorStats.PhysDef-newStats.PhysDef < 12 {
		t.Errorf("防具物理防御叠加异常: 旧=%d, 新=%d", newStats.PhysDef, armorStats.PhysDef)
	}
	if armorStats.Dodge-newStats.Dodge < 4 {
		t.Errorf("防具闪避叠加异常: 旧=%d, 新=%d", newStats.Dodge, armorStats.Dodge)
	}

	armorPower := player.CalculateCombatPower()
	if armorPower <= newPower {
		t.Fatalf("装备多件防具后战斗力未继续累加！旧=%d, 新=%d", newPower, armorPower)
	}
}

// TestForgeMasterEnhanceEquipmentAndStatsScaling 验证连成大师强化与追加功能已关闭且不扣仙晶
func TestForgeMasterEnhanceEquipmentAndStatsScaling(t *testing.T) {
	c1, _ := net.Pipe()
	defer c1.Close()

	player := app.NewPlayer(c1, 2003, 0, 203, "神铸剑仙", 41, 1, 1001)
	player.MapID = tw_map.ChanganMapID
	player.X = 54
	player.Y = 42
	player.Wealth.ImmortalCrystals = 1000

	session := newMockSessionBridge(player)

	// 无装备时点击连成大师（NPC 70013），提示强化与追加功能已关闭并引导前往天工铸造师
	err := npc.DispatchClick(session, 70013, 1)
	if err != nil {
		t.Fatalf("点击连成大师失败: %v", err)
	}
	if len(session.packets) < 2 || session.packets[1].OpCode != protocol.OpNPCDialog {
		t.Fatalf("连成大师对话包下发缺失: %+v", session.packets)
	}
	dialogPrompt, _ := session.packets[1].GetString(2)
	if !strings.Contains(dialogPrompt, "已关闭") || !strings.Contains(dialogPrompt, "天工铸造师") {
		t.Fatalf("连成大师对白未提示功能关闭或未引导至天工铸造师: %s", dialogPrompt)
	}

	// 为玩家装配一把基础入门武器
	initWeapon := npc.EquippedItemInfo{
		InstanceID: 999901,
		TemplateID: 1600090030,
		Name:       "桃木剑",
		Slot:       13,
		Stats: npc.CombatStats{
			PhysAtk: 42,
			MagAtk:  36,
			Speed:   2,
		},
	}
	_ = player.EquipGear(initWeapon)

	preEnhanceAtk := player.TotalStats.PhysAtk
	preEnhancePower := player.CalculateCombatPower()

	// 穿戴装备后再次点击连成大师，依然只显示已关闭对白并引导前往天工铸造师
	session.packets = session.packets[:0]
	err = npc.DispatchClick(session, 70013, 1)
	if err != nil {
		t.Fatalf("穿戴装备后点击连成大师失败: %v", err)
	}
	if len(session.packets) < 2 || session.packets[1].OpCode != protocol.OpNPCDialog {
		t.Fatalf("穿戴装备后连成大师对白包缺失")
	}
	equippedPrompt, _ := session.packets[1].GetString(2)
	if !strings.Contains(equippedPrompt, "已关闭") || !strings.Contains(equippedPrompt, "天工铸造师") {
		t.Fatalf("穿戴装备后连成大师对白应保持关闭提示: %s", equippedPrompt)
	}

	// 确认交互时必须拒绝操作，不扣除仙晶也不提升强化等级
	session.notices = session.notices[:0]
	err = npc.DispatchConfirm(session, 70013)
	if err != nil {
		t.Fatalf("连成大师确认拒绝流程返回异常错误: %v", err)
	}
	if player.Wealth.ImmortalCrystals != 1000 {
		t.Errorf("连成大师关闭后不应扣除仙晶，期望 1000，实际: %d", player.Wealth.ImmortalCrystals)
	}

	gear, _ := player.GetFirstGear()
	if gear.EnhanceLevel != 0 {
		t.Fatalf("装备强化等级应保持 0，实际: %d", gear.EnhanceLevel)
	}
	if player.TotalStats.PhysAtk != preEnhanceAtk || player.CalculateCombatPower() != preEnhancePower {
		t.Errorf("连成大师拒绝强化后攻击或战力不应变化: atk=%d/%d power=%d/%d",
			player.TotalStats.PhysAtk, preEnhanceAtk, player.CalculateCombatPower(), preEnhancePower)
	}
	if len(session.notices) == 0 || !strings.Contains(session.notices[len(session.notices)-1], "已关闭") {
		t.Errorf("连成大师确认拒绝后未下发功能已关闭提示: %+v", session.notices)
	}

	// 直接调用 Player.EnhanceGear 也必须返回错误并保持装备未强化
	if _, err := player.EnhanceGear(); err == nil {
		t.Fatalf("EnhanceGear 应当返回关闭错误")
	}
	gearAfterDirect, _ := player.GetFirstGear()
	if gearAfterDirect.EnhanceLevel != 0 {
		t.Fatalf("EnhanceGear 被拒后装备强化等级仍应为 0，实际: %d", gearAfterDirect.EnhanceLevel)
	}

	// 验证天工铸造师 (70038) 回退文案不再包含强化字样
	player.X = 48
	player.Y = 41
	session.packets = session.packets[:0]
	session.notices = session.notices[:0]
	if err := npc.DispatchClick(session, 70038, 1); err != nil {
		t.Fatalf("点击天工铸造师失败: %v", err)
	}
	if len(session.packets) >= 2 && session.packets[1].OpCode == protocol.OpNPCDialog {
		craftPrompt, _ := session.packets[1].GetString(2)
		if strings.Contains(craftPrompt, "强化") {
			t.Errorf("天工铸造师对白不应再包含强化字样: %s", craftPrompt)
		}
	}
	if err := npc.DispatchConfirm(session, 70038); err != nil {
		t.Fatalf("确认天工铸造师失败: %v", err)
	}
	if len(session.notices) > 0 && strings.Contains(session.notices[len(session.notices)-1], "强化") {
		t.Errorf("天工铸造师确认提示不应再包含强化字样: %s", session.notices[len(session.notices)-1])
	}
}

// TestShopQueryAndItemsWireFormat 验证客户端通过 1033 Action 7 查询商店商品清单时的网络封包格式
func TestShopQueryAndItemsWireFormat(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	go func() {
		buf := make([]byte, 4096)
		for {
			_, err := c2.Read(buf)
			if err != nil {
				return
			}
		}
	}()

	session := app.NewGameSession(c1)
	player := app.NewPlayer(c1, 9999, 0, 99, "商肆使者", 1, 1, 1001)
	player.MapID = tw_map.ChanganMapID
	player.X = 41
	player.Y = 40

	session.SetPlayerForTest(player)
	session.SetStageForTest(app.StageInWorld)

	// 模拟客户端打开 NPC 70026 装备商店并发送 OpCode 1033 Action 7 查询货品
	queryPkt := protocol.NewPacket(protocol.OpShopPacket)
	queryPkt.AddInt(70026)
	queryPkt.AddByte(7)
	queryPkt.AddByte(0)
	queryPkt.AddInt(0)
	queryPkt.AddShort(1)
	queryPkt.AddInt(0)
	queryPkt.AddInt(0)
	queryPkt.AddString("")

	session.Dispatch(queryPkt)
}

// TestNPCPlazaPlacementAndDistance 验证长安城重要交互 NPC 的标准站位与可交互性
func TestNPCPlazaPlacementAndDistance(t *testing.T) {
	c1, _ := net.Pipe()
	defer c1.Close()

	player := app.NewPlayer(c1, 3001, 0, 301, "广场游侠", 1, 1, 1001)
	player.MapID = tw_map.ChanganMapID
	player.X = 34
	player.Y = 20

	session := newMockSessionBridge(player)

	// 验证福利使者 (70029) 位于 (34, 20) 且交互类型为 2（纯对话弹窗，不弹出商店）
	rewardNPC, ok := npc.GetNPC(70029)
	if !ok || rewardNPC.X != 34 || rewardNPC.Y != 20 || rewardNPC.InteractionType != 2 {
		t.Fatalf("福利使者位置或交互类型异常: %+v", rewardNPC)
	}
	if err := npc.DispatchClick(session, 70029, 1); err != nil {
		t.Fatalf("点击福利使者失败: %v", err)
	}

	// 验证装备(无影碧) (70026) 位于 (57, 16) 且交互类型为 1（标准商店界面）
	player.X = 57
	player.Y = 16
	shopNPC, ok := npc.GetNPC(70026)
	if !ok || shopNPC.X != 57 || shopNPC.Y != 16 || shopNPC.InteractionType != 1 {
		t.Fatalf("装备商人位置或交互类型异常: %+v", shopNPC)
	}
	if err := npc.DispatchClick(session, 70026, 1); err != nil {
		t.Fatalf("点击装备商人失败: %v", err)
	}

	// 验证连成大师 (70013) 位于 (54, 42) 且交互类型为 3
	player.X = 54
	player.Y = 42
	forgeNPC, ok := npc.GetNPC(70013)
	if !ok || forgeNPC.X != 54 || forgeNPC.Y != 42 || forgeNPC.InteractionType != 3 {
		t.Fatalf("连成大师位置或交互类型异常: %+v", forgeNPC)
	}
	if err := npc.DispatchClick(session, 70013, 1); err != nil {
		t.Fatalf("点击连成大师失败: %v", err)
	}
}


