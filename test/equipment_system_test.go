package test

import (
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"tw_wind/config"
	"tw_wind/lib/app"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
	"tw_wind/lib/storage"
)

// TestEquipmentCSVLoadingAndRegistry 验证外部 CSV 装备配置载入与全局注册表检索能力
func TestEquipmentCSVLoadingAndRegistry(t *testing.T) {
	templates := config.GetAllEquipmentTemplates()
	if len(templates) < 5 {
		t.Fatalf("装备模板库加载数量过少: %d", len(templates))
	}

	sword, ok := config.GetEquipmentTemplate(1600090030)
	if !ok {
		t.Fatalf("未检索到核心神装 飞仙青锋剑 (1600090030)")
	}
	if sword.Name != "飞仙青锋剑" || sword.Slot != 13 || sword.PhysAtk != 150 || sword.PriceCrystal != 50 {
		t.Errorf("飞仙青锋剑属性解析异常: %+v", sword)
	}

	armor, ok := config.GetEquipmentTemplate(200090000)
	if !ok {
		t.Fatalf("未检索到核心神装 玄黄赤练铠 (200090000)")
	}
	if armor.Name != "玄黄赤练铠" || armor.Slot != 3 || armor.PhysDef != 120 || armor.MaxHP != 500 {
		t.Errorf("玄黄赤练铠属性解析异常: %+v", armor)
	}

	helmet, ok := config.GetEquipmentTemplate(100090000)
	if !ok {
		t.Fatalf("未检索到神装 七星盘龙冠 (100090000)")
	}
	if helmet.Slot != 1 || helmet.MaxHP != 300 {
		t.Errorf("七星盘龙冠槽位或气血解析异常: %+v", helmet)
	}

	boots, ok := config.GetEquipmentTemplate(700090020)
	if !ok {
		t.Fatalf("未检索到神装 踏雪凌波履 (700090020)")
	}
	if boots.Slot != 10 || boots.Speed != 35 {
		t.Errorf("踏雪凌波履速度解析异常: %+v", boots)
	}

	artifact, ok := config.GetEquipmentTemplate(900013)
	if !ok {
		t.Fatalf("未检索到大千焚魔混元至极剑 (900013)")
	}
	if artifact.PhysAtk != 520 || artifact.MagAtk != 380 {
		t.Errorf("至极神剑攻防属性解析异常: %+v", artifact)
	}
}

// TestEquipmentFormatDetailDescription 验证客户端富文本详情格式化输出规范
func TestEquipmentFormatDetailDescription(t *testing.T) {
	tpl, ok := config.GetEquipmentTemplate(1600090030)
	if !ok {
		t.Fatalf("未找到模板 1600090030")
	}

	desc := tpl.FormatDetailDescription(0, 200)
	if !strings.Contains(desc, "飞仙青锋剑") {
		t.Errorf("详情描述未包含武器名称: %s", desc)
	}
	if !strings.Contains(desc, "*9位置：*0武器") {
		t.Errorf("详情描述未包含标准槽位前缀: %s", desc)
	}
	if !strings.Contains(desc, "*9品质：*5仙品") {
		t.Errorf("详情描述未包含仙品品质标记: %s", desc)
	}
	if !strings.Contains(desc, "*9属性：*3物攻 +150") {
		t.Errorf("详情描述未包含物理攻击加成: %s", desc)
	}
	if !strings.Contains(desc, "*9特效：*4珍宝") {
		t.Errorf("详情描述未包含珍宝特效: %s", desc)
	}
	if !strings.Contains(desc, "*9特技：*4必中") {
		t.Errorf("详情描述未包含必中特技: %s", desc)
	}
	if !strings.Contains(desc, "*2可仙晶寄售") {
		t.Errorf("详情描述未包含仙晶寄售标识: %s", desc)
	}

	enhancedDesc := tpl.FormatDetailDescription(3, 190)
	if !strings.Contains(enhancedDesc, "+3 飞仙青锋剑") {
		t.Errorf("强化装备标题前缀异常: %s", enhancedDesc)
	}
	if !strings.Contains(enhancedDesc, "*9耐久：*0190/200") {
		t.Errorf("强化装备耐久显示异常: %s", enhancedDesc)
	}
}

// TestOpCode1032ItemDetailQuery 验证客户端请求装备详情鉴赏协议（OpCode 1032）的完整响应链路
func TestOpCode1032ItemDetailQuery(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	player := app.NewPlayer(c1, 5001, 0, 501, "鉴宝天师", 4, 1, 1001)
	player.MapID = tw_map.ChanganMapID
	player.X = 41
	player.Y = 40

	weapon := &app.Item{
		InstanceID:    88001,
		TemplateID:    1600090030,
		Name:          "飞仙青锋剑",
		Type:          app.ItemTypeEquip,
		Slot:          app.EquipSlotWeapon,
		Quality:       5,
		IsIdentified:  true,
		Durability:    195,
		MaxDurability: 200,
		Stats: app.CombatStats{
			PhysAtk: 150,
			MagAtk:  120,
			Speed:   10,
		},
	}
	player.EquipItem(weapon)

	cloth := &app.Item{
		InstanceID:    88002,
		TemplateID:    200090000,
		Name:          "玄黄赤练铠",
		Type:          app.ItemTypeEquip,
		Slot:          app.EquipSlotArmor,
		Quality:       5,
		IsIdentified:  true,
		Durability:    200,
		MaxDurability: 200,
		Stats: app.CombatStats{
			PhysDef: 120,
			MagDef:  100,
			MaxHP:   500,
		},
	}
	_, _ = player.AddBagItem(cloth)

	session := app.NewGameSession(c1)
	session.SetPlayerForTest(player)
	session.SetStageForTest(app.StageInWorld)

	reqPkt := protocol.NewPacket(protocol.OpItemDetail)
	reqPkt.AddByte(1)
	reqPkt.AddInt(88001)

	go session.Dispatch(reqPkt)

	respPkt := readNextFramedPacket(t, c2, time.Second)
	if respPkt.OpCode != protocol.OpItemDetail {
		t.Fatalf("响应操作码异常，期望 1032，实际: %d", respPkt.OpCode)
	}

	scVal, ok := respPkt.GetInteger(0)
	if !ok || scVal != 1 {
		t.Fatalf("SubCmd 异常，期望 1，实际: %d", scVal)
	}
	protoVal, ok := respPkt.GetInteger(1)
	if !ok || int32(protoVal) != 1600090030 {
		t.Fatalf("返回模板编号异常，期望 1600090030，实际: %d", protoVal)
	}
	descVal, ok := respPkt.GetString(2)
	if !ok || !strings.Contains(descVal, "飞仙青锋剑") || !strings.Contains(descVal, "*9位置：*0武器") {
		t.Fatalf("返回装备描述文本不合规: %s", descVal)
	}

	reqBagPkt := protocol.NewPacket(protocol.OpItemDetail)
	reqBagPkt.AddByte(1)
	reqBagPkt.AddInt(88002)

	go session.Dispatch(reqBagPkt)

	respBagPkt := readNextFramedPacket(t, c2, time.Second)
	if respBagPkt.OpCode != protocol.OpItemDetail {
		t.Fatalf("背包装备响应操作码异常: %d", respBagPkt.OpCode)
	}
	descBag, _ := respBagPkt.GetString(2)
	if !strings.Contains(descBag, "玄黄赤练铠") || !strings.Contains(descBag, "*9位置：*0衣服") {
		t.Fatalf("背包装备描述文本异常: %s", descBag)
	}
}

// TestOpCode1009EquipAndUnequipCycle 验证装备穿戴与卸下的完整状态轮转与战力重算
func TestOpCode1009EquipAndUnequipCycle(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	player := app.NewPlayer(c1, 5002, 0, 502, "凌霄侠客", 1, 1, 1001)
	player.MapID = tw_map.ChanganMapID
	player.X = 41
	player.Y = 40

	session := app.NewGameSession(c1)
	session.SetPlayerForTest(player)
	session.SetStageForTest(app.StageInWorld)

	armorItem := &app.Item{
		InstanceID:    99001,
		TemplateID:    200090000,
		Name:          "玄黄赤练铠",
		Type:          app.ItemTypeEquip,
		Slot:          app.EquipSlotArmor,
		Quality:       5,
		IsIdentified:  true,
		Durability:    200,
		MaxDurability: 200,
		Stats: app.CombatStats{
			PhysDef: 120,
			MagDef:  100,
			MaxHP:   500,
		},
	}
	_, err := player.AddBagItem(armorItem)
	if err != nil {
		t.Fatalf("加入背包失败: %v", err)
	}

	basePower := player.CalculateCombatPower()
	basePhysDef := player.TotalStats.PhysDef
	baseHP := player.TotalStats.MaxHP

	equipReq := protocol.NewPacket(protocol.OpInventoryAction)
	equipReq.AddShort(4)
	equipReq.AddInt(99001)
	equipReq.AddInt(player.CharID)

	go session.Dispatch(equipReq)

	packets := drainPackets(c2, 500*time.Millisecond)
	var foundSync1008 bool
	for _, p := range packets {
		if p.OpCode == protocol.OpInventorySync {
			slotVal, _ := p.GetInteger(5)
			if int8(slotVal) == 3 {
				foundSync1008 = true
			}
		}
	}
	if !foundSync1008 {
		t.Fatalf("未收到装备穿戴成功的 1008 同步封包 (slot=3)")
	}

	if _, _, inBag := player.FindBagItem(99001); inBag {
		t.Fatalf("装备穿戴后依然残留在随身背包中")
	}
	equippedItem, slot, inEquip := player.FindEquippedItem(99001)
	if !inEquip || slot != 3 || equippedItem == nil {
		t.Fatalf("装备栏中未找到刚穿戴的玄黄赤练铠: inEquip=%v, slot=%d", inEquip, slot)
	}

	newPower := player.CalculateCombatPower()
	if newPower <= basePower {
		t.Errorf("穿戴防具后战斗力未上升: 原战力=%d, 新战力=%d", basePower, newPower)
	}
	if player.TotalStats.PhysDef-basePhysDef < 120 {
		t.Errorf("物理防御未叠加加成: 原防=%d, 新防=%d", basePhysDef, player.TotalStats.PhysDef)
	}
	if player.TotalStats.MaxHP-baseHP < 500 {
		t.Errorf("气血上限未叠加加成: 原血=%d, 新血=%d", baseHP, player.TotalStats.MaxHP)
	}

	unequipReq := protocol.NewPacket(protocol.OpInventoryAction)
	unequipReq.AddShort(6)
	unequipReq.AddInt(99001)
	unequipReq.AddByte(3)
	unequipReq.AddShort(0)

	go session.Dispatch(unequipReq)

	unequipPackets := drainPackets(c2, 500*time.Millisecond)
	var foundUnequip1008 bool
	var foundUnequipAck1009 bool
	for _, p := range unequipPackets {
		if p.OpCode == protocol.OpInventorySync {
			slotVal, _ := p.GetInteger(5)
			if int8(slotVal) == 0 {
				foundUnequip1008 = true
			}
		}
		if p.OpCode == protocol.OpInventoryAction {
			subVal, _ := p.GetInteger(0)
			idVal, _ := p.GetInteger(1)
			if int16(subVal) == 6 && int32(idVal) == 99001 {
				foundUnequipAck1009 = true
			}
		}
	}
	if !foundUnequip1008 {
		t.Fatalf("未收到装备卸下至背包的 1008 同步封包 (slot=0)")
	}
	if !foundUnequipAck1009 {
		t.Fatalf("未收到装备卸下的 1009 SubCmd 6 确认回执封包")
	}

	restoredPower := player.CalculateCombatPower()
	if restoredPower != basePower {
		t.Errorf("卸下装备后战力未回落到基准线: 基准=%d, 实际=%d", basePower, restoredPower)
	}
	if player.TotalStats.PhysDef != basePhysDef {
		t.Errorf("卸下装备后防御未还原: 基准=%d, 实际=%d", basePhysDef, player.TotalStats.PhysDef)
	}
}

// TestOpCode1009SlotReplacement 验证同槽位旧装备自动替换回收至随身背包的无缝逻辑
func TestOpCode1009SlotReplacement(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	player := app.NewPlayer(c1, 5003, 0, 503, "玄兵修士", 4, 1, 1001)
	session := app.NewGameSession(c1)
	session.SetPlayerForTest(player)
	session.SetStageForTest(app.StageInWorld)

	oldSword := &app.Item{
		InstanceID:    70001,
		TemplateID:    1600090000,
		Name:          "入门长剑",
		Type:          app.ItemTypeEquip,
		Slot:          app.EquipSlotWeapon,
		Quality:       2,
		IsIdentified:  true,
		Durability:    150,
		MaxDurability: 150,
		Stats: app.CombatStats{
			PhysAtk: 50,
		},
	}
	player.EquipItem(oldSword)

	newSword := &app.Item{
		InstanceID:    70002,
		TemplateID:    1600090030,
		Name:          "飞仙青锋剑",
		Type:          app.ItemTypeEquip,
		Slot:          app.EquipSlotWeapon,
		Quality:       5,
		IsIdentified:  true,
		Durability:    200,
		MaxDurability: 200,
		Stats: app.CombatStats{
			PhysAtk: 150,
			MagAtk:  120,
		},
	}
	_, err := player.AddBagItem(newSword)
	if err != nil {
		t.Fatalf("放置新剑入背包失败: %v", err)
	}

	swapReq := protocol.NewPacket(protocol.OpInventoryAction)
	swapReq.AddShort(4)
	swapReq.AddInt(70002)
	swapReq.AddInt(player.CharID)

	go session.Dispatch(swapReq)

	packets := drainPackets(c2, 500*time.Millisecond)
	var foundNewEquip bool
	var foundOldInBag bool
	for _, p := range packets {
		if p.OpCode == protocol.OpInventorySync {
			instVal, _ := p.GetInteger(1)
			slotVal, _ := p.GetInteger(5)
			if int32(instVal) == 70002 && int8(slotVal) == 13 {
				foundNewEquip = true
			}
			if int32(instVal) == 70001 && int8(slotVal) == 0 {
				foundOldInBag = true
			}
		}
	}

	if !foundNewEquip {
		t.Errorf("未接收到新神剑穿戴封包")
	}
	if !foundOldInBag {
		t.Errorf("未接收到旧长剑退回随身背包封包")
	}

	oldItem, _, oldInBag := player.FindBagItem(70001)
	if !oldInBag || oldItem == nil {
		t.Errorf("旧长剑未正确留存在角色随身背包中")
	}

	newItem, slot, newInEquip := player.FindEquippedItem(70002)
	if !newInEquip || slot != 13 || newItem == nil {
		t.Errorf("新神剑未正确穿戴在主手武器槽位上")
	}
}

// TestShopPurchaseSafeInstanceIDAndPutInBag 验证商城购买神装生成安全流水号并直接放入随身背包
func TestShopPurchaseSafeInstanceIDAndPutInBag(t *testing.T) {
	c1, _ := net.Pipe()
	defer c1.Close()

	player := app.NewPlayer(c1, 5004, 0, 504, "仙晶大亨", 1, 1, 1001)
	player.MapID = tw_map.ChanganMapID
	player.X = 58
	player.Y = 20
	player.Wealth.ImmortalCrystals = 200

	session := newMockSessionBridge(player)

	// 购买首件神剑：飞仙青锋剑
	err := npc.DispatchPurchase(session, 70026, 1600090030, 1)
	if err != nil {
		t.Fatalf("首件飞仙青锋剑购买失败: %v", err)
	}

	gear1, _, inBag1 := player.FindBagItem(1600090030)
	if !inBag1 || gear1 == nil || gear1.TemplateID != 1600090030 {
		t.Fatalf("首件神剑购买后应当直接进入随身背包: %+v", gear1)
	}
	if gear1.InstanceID <= 0 || gear1.InstanceID > 2147483647 {
		t.Fatalf("生成的实例流水号超出 int32 正向安全区间: %d", gear1.InstanceID)
	}

	// 购买第二件防具：玄黄赤练铠
	err = npc.DispatchPurchase(session, 70026, 200090000, 1)
	if err != nil {
		t.Fatalf("第二件玄黄赤练铠购买失败: %v", err)
	}

	gear2, _, inBag2 := player.FindBagItem(200090000)
	if !inBag2 || gear2 == nil || gear2.TemplateID != 200090000 {
		t.Fatalf("第二件装备应当直接进入随身背包: %+v", gear2)
	}

	if gear1.InstanceID == gear2.InstanceID {
		t.Fatalf("不同装备流水号不应相同: ID1=%d, ID2=%d", gear1.InstanceID, gear2.InstanceID)
	}

	// 玩家主动从背包穿戴神剑
	_, _, err = player.EquipItemFromBag(gear1.InstanceID)
	if err != nil {
		t.Fatalf("从背包穿戴神剑失败: %v", err)
	}

	equippedWeapon, slot, isEquipped := player.FindEquippedItem(gear1.InstanceID)
	if !isEquipped || slot != 13 || equippedWeapon == nil {
		t.Fatalf("神剑未成功装备在角色身上: slot=%d", slot)
	}
}

// TestEquipmentShopCrystalCurrencyAndBagSlotsAndPersistence 验证仙晶商店窗体模式、背包格子多物品排布与重登持久化
func TestEquipmentShopCrystalCurrencyAndBagSlotsAndPersistence(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_shop_persistence.db")
	store, err := storage.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("初始化测试数据库失败: %v", err)
	}
	defer store.Close()

	acc, err := store.CreateAccount("shop_tester", "pwd123")
	if err != nil {
		t.Fatalf("创建测试账号失败: %v", err)
	}

	player := app.NewPlayer(nil, acc.AccountID, 0, 0, "测试仙尊", 41, 1, 1001)
	player.AddCrystals(2000)

	initRec, err := player.ToRecord()
	if err != nil {
		t.Fatalf("导出初始快照失败: %v", err)
	}

	created, err := store.CreateCharacter(acc.AccountID, 0, initRec)
	if err != nil {
		t.Fatalf("创角失败: %v", err)
	}
	player.CharID = created.CharID
	player.Revision = created.Revision

	session := newMockSessionBridge(player)

	// 点击 NPC 70026 开启仙晶商店
	err = npc.DispatchClick(session, 70026, 1)
	if err != nil {
		t.Fatalf("点击 NPC 70026 失败: %v", err)
	}

	// 校验打开商店窗体指令（OpCode 1010）中 Element 3 为 0，Element 6 为 250（标准 NPC 商店参数）
	var openPkt *protocol.Packet
	for _, pkt := range session.packets {
		if pkt.OpCode == protocol.OpCameraAnchor && len(pkt.Elements) >= 7 {
			if formID, ok := pkt.GetInteger(5); ok && formID == 7 {
				openPkt = pkt
				break
			}
		}
	}
	if openPkt == nil {
		t.Fatalf("未找到打开 Form 7 商店界面的 OpCode 1010 数据包")
	}
	actVal, _ := openPkt.GetInteger(3)
	subVal, _ := openPkt.GetInteger(6)
	if actVal != 0 || subVal != 250 {
		t.Fatalf("商店窗体模式参数异常: Action=%d (期望0), SubCmd=%d (期望250)", actVal, subVal)
	}

	// 校验仙晶专属商店下发 OpCode 1508 SubCmd 2 (切换仙晶结算模式 v.f=4) 与 SubCmd 1 (仙晶商品清单)，
	// 且严禁下发 OpCode 1033 以免客户端 s.B(z2) 唤醒 7032/7034/7035 按钮导致顶部按键重叠或回退为银两显示
	var found1508Mode, found1508List bool
	for _, pkt := range session.packets {
		if pkt.OpCode == 1508 && len(pkt.Elements) >= 1 {
			if sc, ok := pkt.GetInteger(0); ok {
				if sc == 2 {
					found1508Mode = true
				} else if sc == 1 {
					found1508List = true
					// 客户端 s.a(z2, true, at2) 字节码指令 28 调用 z.a:(I)B 读取商品数量，Element[1] 必须为 TagByte
					if len(pkt.Elements) < 2 || pkt.Elements[1].Tag != protocol.TagByte {
						t.Fatalf("OpCode 1508 SubCmd 1 Element[1] 必须为 TagByte (对应客户端 z.a:(I)B)，实际: %+v", pkt.Elements[1])
					}
					itemCount, _ := pkt.GetInteger(1)
					if itemCount != 28 {
						t.Fatalf("OpCode 1508 SubCmd 1 商品数量应为 28，实际: %d", itemCount)
					}
				}
			}
		}
		if pkt.OpCode == protocol.OpShopPacket {
			t.Fatalf("仙晶装备商店不应下发 OpCode 1033，否则客户端会强制显示批量出售/购买/回购按键并切换为银两显示")
		}
	}
	if !found1508Mode || !found1508List {
		t.Fatalf("未找到仙晶商店完整协议包: SubCmd2=%v, SubCmd1=%v", found1508Mode, found1508List)
	}

	// 连续购买 3 件不同神装
	itemsToBuy := []int32{1600090030, 200090000, 600090020}
	for idx, protoID := range itemsToBuy {
		if err := npc.DispatchPurchase(session, 70026, protoID, 1); err != nil {
			t.Fatalf("购买货品 %d 失败: %v", protoID, err)
		}
		expectedSlot := int16(idx + 1)
		it, occupied := player.Bag.Slots[expectedSlot]
		if !occupied || it == nil {
			t.Fatalf("第 %d 件购买的装备未分配到背包格子 %d", idx+1, expectedSlot)
		}
		if it.TemplateID != protoID {
			t.Fatalf("背包格子 %d 中的道具模板不匹配: 期望 %d, 实际 %d", expectedSlot, protoID, it.TemplateID)
		}
	}

	if len(player.Bag.Slots) != 3 {
		t.Fatalf("背包道具数量应为 3，实际为: %d", len(player.Bag.Slots))
	}

	// 验证乐观锁连续多次保存角色存档成功，不发生版本号冲突
	for round := 1; round <= 3; round++ {
		rec, err := player.ToRecord()
		if err != nil {
			t.Fatalf("轮次 %d 导出快照失败: %v", round, err)
		}
		if err := store.SaveCharacter(rec); err != nil {
			t.Fatalf("轮次 %d 保存角色存档失败: %v", round, err)
		}
		player.Revision = rec.Revision
	}

	// 模拟重新上线：重新从数据库载入最新记录并还原玩家实体
	loadedRec, err := store.GetCharacter(created.CharID)
	if err != nil {
		t.Fatalf("从数据库读取角色记录失败: %v", err)
	}

	reloginPlayer, err := app.NewPlayerFromRecord(loadedRec)
	if err != nil {
		t.Fatalf("重登还原玩家失败: %v", err)
	}

	if reloginPlayer.Wealth.ImmortalCrystals != 1850 {
		t.Fatalf("重登后仙晶余额异常: 期望 1850 (2000-150), 实际: %d", reloginPlayer.Wealth.ImmortalCrystals)
	}

	if len(reloginPlayer.Bag.Slots) != 3 {
		t.Fatalf("重登后随身背包物品数量丢失: 期望 3 件, 实际: %d", len(reloginPlayer.Bag.Slots))
	}

	for idx, protoID := range itemsToBuy {
		expectedSlot := int16(idx + 1)
		it, ok := reloginPlayer.Bag.Slots[expectedSlot]
		if !ok || it == nil {
			t.Fatalf("重登后背包格子 %d 物品丢失", expectedSlot)
		}
		if it.TemplateID != protoID {
			t.Fatalf("重登后背包格子 %d 物品模板错误: %d != %d", expectedSlot, it.TemplateID, protoID)
		}
	}
}

// TestBackpackItemMoveAndOrganize 验证随身背包物品自由移动、互换与紧凑整理
func TestBackpackItemMoveAndOrganize(t *testing.T) {
	player := app.NewPlayer(nil, 1, 0, 0, "飞步少侠", 41, 1, 1001)

	// 放入 3 件道具至格子 1, 2, 3
	itemA := &app.Item{InstanceID: 1001, TemplateID: 1600090030, Name: "飞仙青锋剑", Slot: app.EquipSlotWeapon}
	itemB := &app.Item{InstanceID: 1002, TemplateID: 200090000, Name: "玄黄赤练铠", Slot: app.EquipSlotArmor}
	itemC := &app.Item{InstanceID: 1003, TemplateID: 700090020, Name: "踏雪凌波履", Slot: app.EquipSlotShoes}

	_, _ = player.AddBagItem(itemA) // 格子 1 (客户端 0)
	_, _ = player.AddBagItem(itemB) // 格子 2 (客户端 1)
	_, _ = player.AddBagItem(itemC) // 格子 3 (客户端 2)

	// 移动格子 1 (itemA) 到空置格子 5 (客户端 4)
	ok := player.MoveBagItem(0, 4, 1001, 0)
	if !ok {
		t.Fatalf("移动物品至空格子失败")
	}
	if it, exists := player.Bag.Slots[1]; exists && it != nil {
		t.Fatalf("源格子 1 未清空")
	}
	if it, exists := player.Bag.Slots[5]; !exists || it == nil || it.InstanceID != 1001 {
		t.Fatalf("目标格子 5 未正确存入 itemA")
	}

	// 互换格子 5 (itemA) 与 格子 2 (itemB，客户端 1)
	ok = player.MoveBagItem(4, 1, 1001, 1002)
	if !ok {
		t.Fatalf("互换两个格子的物品失败")
	}
	if player.Bag.Slots[2].InstanceID != 1001 {
		t.Fatalf("格子 2 期望为 itemA，实际为 %d", player.Bag.Slots[2].InstanceID)
	}
	if player.Bag.Slots[5].InstanceID != 1002 {
		t.Fatalf("格子 5 期望为 itemB，实际为 %d", player.Bag.Slots[5].InstanceID)
	}

	// 整理背包：应紧凑排列至格子 1, 2, 3
	items := player.OrganizeBag()
	if len(items) != 3 {
		t.Fatalf("整理物品数异常: 期望 3, 实际 %d", len(items))
	}
	if player.Bag.Slots[1] == nil || player.Bag.Slots[2] == nil || player.Bag.Slots[3] == nil {
		t.Fatalf("整理后前 3 格未完全填满: %+v", player.Bag.Slots)
	}
	if _, exists := player.Bag.Slots[5]; exists {
		t.Fatalf("整理后后面的空槽位 5 未释放")
	}
}

// TestOpCode1009MoveAndOrganizeSessionDispatch 验证网络层分发移动与整理背包协议
func TestOpCode1009MoveAndOrganizeSessionDispatch(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	player := app.NewPlayer(c1, 5005, 0, 505, "背包神手", 4, 1, 1001)
	session := app.NewGameSession(c1)
	session.SetPlayerForTest(player)
	session.SetStageForTest(app.StageInWorld)

	item1 := &app.Item{InstanceID: 9001, TemplateID: 1600090030, Name: "飞仙青锋剑", Slot: app.EquipSlotWeapon}
	item2 := &app.Item{InstanceID: 9002, TemplateID: 200090000, Name: "玄黄赤练铠", Slot: app.EquipSlotArmor}
	_, _ = player.AddBagItem(item1)
	_, _ = player.AddBagItem(item2)

	moveReq := protocol.NewPacket(protocol.OpInventoryAction)
	moveReq.AddShort(28)
	moveReq.AddInt(9001)
	moveReq.AddInt(0)
	moveReq.AddByte(0)
	moveReq.AddShort(0)
	moveReq.AddShort(9)

	session.Dispatch(moveReq)

	if player.Bag.Slots[10] == nil || player.Bag.Slots[10].InstanceID != 9001 {
		t.Fatalf("移动协议处理后目标槽位 10 未找到 item1")
	}
	if player.Bag.Slots[1] != nil {
		t.Fatalf("移动协议处理后原槽位 1 未被清空")
	}

	orgReq := protocol.NewPacket(protocol.OpInventoryAction)
	orgReq.AddShort(56)
	orgReq.AddByte(1)

	go session.Dispatch(orgReq)

	packets := drainPackets(c2, 500*time.Millisecond)
	var foundSub56 bool
	for _, p := range packets {
		if p.OpCode == protocol.OpInventoryAction && len(p.Elements) >= 3 {
			if sc, _ := p.GetInteger(0); sc == 56 {
				foundSub56 = true
				break
			}
		}
	}
	if !foundSub56 {
		t.Fatalf("整理背包未收到 OpCode 1009 SubCmd 56 回执数据包: %+v", packets)
	}

	if player.Bag.Slots[1] == nil || player.Bag.Slots[2] == nil {
		t.Fatalf("整理背包后物品未紧凑排列在前两个格子")
	}
}

// clientSlotFromPrototypeID 复刻 J2ME 客户端 v.a(ba2) 与 ba.a(type, id) 的槽位判定逻辑
func clientSlotFromPrototypeID(id int32) int8 {
	switch {
	case id >= 100000 && id <= 99999999:
		return 1 // 头盔类
	case id >= 100000000 && id <= 199999999:
		return 2 // 肩甲类
	case id >= 200000000 && id <= 299999999:
		return 3 // 盔甲类
	case id >= 300000000 && id <= 399999999:
		return 9 // 手套类
	case id >= 400000000 && id <= 499999999:
		return 4 // 腰带类
	case id >= 500000000 && id <= 599999999:
		return 5 // 裤子类
	case id >= 600000000 && id <= 699999999:
		return 10 // 靴子类
	case id >= 700000000 && id <= 799999999:
		return 8 // 护腕类
	case id >= 800000000 && id <= 899999999:
		return 6 // 项链类
	case id >= 900000000 && id <= 999999999:
		return 11 // 戒指类
	case id >= 1000000000 && id <= 1099999999:
		return 7 // 披风类
	case id >= 1500000000 && id <= 1599999999:
		return 12 // 饰品类
	case id >= 1600000000 && id <= 1789999999:
		return 13 // 武器类
	case id >= 1820000000 && id <= 1829999999:
		return 15 // 法宝/仙衣类
	case id >= 1900000000 && id <= 1999999999:
		return 17 // 翅膀类
	default:
		return 0
	}
}

// TestAll15EquipmentSlotsAndClientPrototypeIDMapping 验证神装商店覆盖角色全部 15 个穿戴部位且客户端槽位编码与仙品品质 100% 匹配
func TestAll15EquipmentSlotsAndClientPrototypeIDMapping(t *testing.T) {
	shopNPC, ok := npc.GetNPC(70026)
	if !ok || shopNPC.Shop == nil {
		t.Fatalf("未找到 NPC 70026 神装商店配置")
	}

	coveredSlots := make(map[int8]int32)
	for _, g := range shopNPC.Shop.Goods {
		if g.PriceCrystal != 50 || g.PriceSilver != 0 {
			t.Fatalf("商品 %s (%d) 价格配置异常: PriceCrystal=%d, PriceSilver=%d", g.Name, g.PrototypeID, g.PriceCrystal, g.PriceSilver)
		}
		clientSlot := clientSlotFromPrototypeID(g.PrototypeID)
		if clientSlot != g.Slot {
			t.Fatalf("商品 %s (%d) 槽位与客户端 v.a(ba2) 判定不一致: 配置槽位=%d, 客户端判定槽位=%d", g.Name, g.PrototypeID, g.Slot, clientSlot)
		}
		qualityDigit := (g.PrototypeID / 10000) % 10
		if qualityDigit != 9 {
			t.Fatalf("商品 %s (%d) 品质位不是 9 (仙品): 实际=%d", g.Name, g.PrototypeID, qualityDigit)
		}
		if _, exists := coveredSlots[g.Slot]; !exists {
			coveredSlots[g.Slot] = g.PrototypeID
		}
	}

	expected15Slots := []int8{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 15, 17}
	for _, s := range expected15Slots {
		if _, ok := coveredSlots[s]; !ok {
			t.Fatalf("商店缺少角色穿戴槽位 %d 的对应装备", s)
		}
	}

	player := app.NewPlayer(nil, 6001, 0, 601, "全装天尊", 41, 1, 1001)
	player.AddCrystals(5000)
	session := newMockSessionBridge(player)

	// 依次选购并穿戴全部 15 个部位的装备，验证全身 15 槽位无冲突共处
	for _, s := range expected15Slots {
		protoID := coveredSlots[s]
		if err := npc.DispatchPurchase(session, 70026, protoID, 1); err != nil {
			t.Fatalf("购买槽位 %d 装备 (%d) 失败: %v", s, protoID, err)
		}
		bagItem, _, inBag := player.FindBagItem(int64(protoID))
		if !inBag || bagItem == nil {
			t.Fatalf("槽位 %d 装备 (%d) 未进入随身背包", s, protoID)
		}
		equipped, oldItem, err := player.EquipItemFromBag(bagItem.InstanceID)
		if err != nil {
			t.Fatalf("穿戴槽位 %d 装备 (%d) 失败: %v", s, protoID, err)
		}
		if oldItem != nil {
			t.Fatalf("穿戴不同槽位 %d 装备 (%d) 时错误顶替了已有装备: %+v", s, protoID, oldItem)
		}
		if int8(equipped.Slot) != s {
			t.Fatalf("穿戴后槽位不匹配: 期望=%d, 实际=%d", s, equipped.Slot)
		}
	}

	if len(player.Equipment.Slots) != 15 {
		t.Fatalf("全身穿满后已穿装备槽位数应为 15，实际为: %d", len(player.Equipment.Slots))
	}

	// 依次从全部 15 个槽位卸下回随身背包
	for _, s := range expected15Slots {
		it := player.Equipment.Slots[int16(s)]
		if it == nil {
			t.Fatalf("槽位 %d 上未找到已穿装备", s)
		}
		unequipped, err := player.UnequipItemToBag(app.EquipSlot(s), it.InstanceID)
		if err != nil || unequipped == nil {
			t.Fatalf("从槽位 %d 卸下装备失败: %v", s, err)
		}
	}

	if len(player.Equipment.Slots) != 0 {
		t.Fatalf("全部卸下后装备栏应为空，实际剩余: %d", len(player.Equipment.Slots))
	}
	if len(player.Bag.Slots) != 15 {
		t.Fatalf("全部卸下后随身背包应有 15 件装备，实际: %d", len(player.Bag.Slots))
	}
}

