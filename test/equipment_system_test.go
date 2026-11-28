package test

import (
	"fmt"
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
	"tw_wind/lib/user"
)

// TestEquipmentCSVLoadingAndRegistry 验证外部 CSV 装备配置载入与全局注册表检索能力
func TestEquipmentCSVLoadingAndRegistry(t *testing.T) {
	templates := config.GetAllEquipmentTemplates()
	if len(templates) < 5 {
		t.Fatalf("装备模板库加载数量过少: %d", len(templates))
	}

	sword, ok := config.GetEquipmentTemplate(1600090030)
	if !ok {
		t.Fatalf("未检索到入门武器 桃木剑 (1600090030)")
	}
	if sword.Name != "桃木剑" || sword.Slot != 13 || sword.PhysAtk != 42 || sword.PriceCrystal != 50 {
		t.Errorf("桃木剑属性解析异常: %+v", sword)
	}

	armor, ok := config.GetEquipmentTemplate(200090000)
	if !ok {
		t.Fatalf("未检索到入门衣服 轻皮甲 (200090000)")
	}
	if armor.Name != "轻皮甲" || armor.Slot != 3 || armor.PhysDef != 14 || armor.MaxHP != 55 {
		t.Errorf("轻皮甲属性解析异常: %+v", armor)
	}

	helmet, ok := config.GetEquipmentTemplate(10090001)
	if !ok {
		t.Fatalf("未检索到入门头部 皮盔 (10090001)")
	}
	if helmet.Name != "皮盔" || helmet.Slot != 1 || helmet.MaxHP != 32 {
		t.Errorf("皮盔槽位或气血解析异常: %+v", helmet)
	}

	boots, ok := config.GetEquipmentTemplate(600090020)
	if !ok {
		t.Fatalf("未检索到入门鞋子 青布鞋 (600090020)")
	}
	if boots.Name != "青布鞋" || boots.Slot != 10 || boots.Speed != 8 {
		t.Errorf("青布鞋速度解析异常: %+v", boots)
	}

	// 验证天问原版截图装备与羽毛配置已正确载入且无 AI 编造名称
	officialChecks := []struct {
		id    int32
		name  string
		level int16
		slot  int8
	}{
		{1612550030, "无极镇妖", 125, 13},
		{612550020, "踏雪无痕", 125, 10},
		{1012550010, "死亡斗篷", 125, 7},
		{112550011, "天行护肩", 125, 2},
		{412550030, "幻彩玉带", 125, 4},
		{22550001, "凤翅金翎", 125, 1},
		{712550004, "女娲神臂", 125, 8},
		{1903953300, "曜崩之羽", 39, 17},
		{1903953301, "罗象之羽", 39, 17},
		{1903953302, "影彩之羽", 39, 17},
	}
	for _, tc := range officialChecks {
		tpl, found := config.GetEquipmentTemplate(tc.id)
		if !found || tpl == nil {
			t.Fatalf("未检索到原版装备 %s (%d)", tc.name, tc.id)
		}
		if tpl.Name != tc.name || tpl.RequiredLevel != tc.level || tpl.Slot != tc.slot {
			t.Fatalf("原版装备 %s (%d) 元数据异常: got name=%s lvl=%d slot=%d", tc.name, tc.id, tpl.Name, tpl.RequiredLevel, tpl.Slot)
		}
	}
	for _, removedID := range []int32{1900053300, 1900053301, 1900053302, 1908053300, 1908053301, 1908053302} {
		if tpl, found := config.GetEquipmentTemplate(removedID); found && tpl != nil {
			t.Fatalf("已淘汰羽翼模板 %d 不应继续存在于配置表", removedID)
		}
	}

	forbiddenFragments := []string{
		"飞仙青锋剑", "大千焚魔", "太初混沌", "遮天玄灵", "玄黄赤练",
		"九帝天尊", "金龙幻舞", "焚海千仞", "无双长刀", "太虚三清尘", "可通过天工铸造师",
	}
	for _, tpl := range templates {
		if tpl == nil {
			continue
		}
		for _, bad := range forbiddenFragments {
			if strings.Contains(tpl.Name, bad) || strings.Contains(tpl.Description, bad) {
				t.Fatalf("装备模板 %d (%s) 仍包含待清理的虚构词条 %q", tpl.TemplateID, tpl.Name, bad)
			}
		}
		mappedSlot := clientSlotFromPrototypeID(config.ClientPrototypeID(tpl.TemplateID, config.QualityCommon))
		if mappedSlot != tpl.Slot {
			t.Fatalf("装备模板 %d (%s) 客户端槽位映射不一致: tpl.Slot=%d clientSlot=%d", tpl.TemplateID, tpl.Name, tpl.Slot, mappedSlot)
		}
	}

	for _, npcID := range []int32{70026, 70032} {
		shopNPC, ok := npc.GetNPC(npcID)
		if !ok || shopNPC == nil || shopNPC.Shop == nil {
			t.Fatalf("未找到长安商店 NPC %d", npcID)
		}
		for _, g := range shopNPC.Shop.Goods {
			for _, bad := range forbiddenFragments {
				if strings.Contains(g.Name, bad) || strings.Contains(g.Description, bad) {
					t.Fatalf("NPC %d 商品 %d (%s) 仍包含虚构词条 %q", npcID, g.PrototypeID, g.Name, bad)
				}
			}
		}
	}
}

// TestEquipmentFormatDetailDescription 验证客户端富文本详情格式化输出规范
func TestEquipmentFormatDetailDescription(t *testing.T) {
	tpl, ok := config.GetEquipmentTemplate(1600090030)
	if !ok {
		t.Fatalf("未找到模板 1600090030")
	}

	desc := tpl.FormatDetailDescription(0, 140)
	if !strings.Contains(desc, "桃木剑") {
		t.Errorf("详情描述未包含武器名称: %s", desc)
	}
	if !strings.Contains(desc, "*9位置：*0武器") {
		t.Errorf("详情描述未包含标准槽位前缀: %s", desc)
	}
	if !strings.Contains(desc, "*9品质：*5仙品") {
		t.Errorf("详情描述未包含仙品品质标记: %s", desc)
	}
	if !strings.Contains(desc, "*9属性：*3攻击 +42") {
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

	enhancedDesc := tpl.FormatDetailDescription(3, 130)
	if !strings.Contains(enhancedDesc, "+3 桃木剑") {
		t.Errorf("强化装备标题前缀异常: %s", enhancedDesc)
	}
	if !strings.Contains(enhancedDesc, "*9耐久：*0130/140") {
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
		Name:          "桃木剑",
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
		Name:          "轻皮甲",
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
	if !ok || !strings.Contains(descVal, "桃木剑") || !strings.Contains(descVal, "*9位置：*0武器") {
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
	if !strings.Contains(descBag, "轻皮甲") || !strings.Contains(descBag, "*9位置：*0衣服") {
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
		Name:          "轻皮甲",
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
		t.Fatalf("装备栏中未找到刚穿戴的轻皮甲: inEquip=%v, slot=%d", inEquip, slot)
	}

	newPower := player.CalculateCombatPower()
	if newPower <= basePower {
		t.Errorf("穿戴防具后战斗力未上升: 原战力=%d, 新战力=%d", basePower, newPower)
	}
	if player.TotalStats.PhysDef-basePhysDef < 14 {
		t.Errorf("物理防御未叠加加成: 原防=%d, 新防=%d", basePhysDef, player.TotalStats.PhysDef)
	}
	if player.TotalStats.MaxHP-baseHP < 55 {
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
		Name:          "桃木剑",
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

	// 购买首件入门武器：桃木剑
	err := npc.DispatchPurchase(session, 70026, 1600090030, 1)
	if err != nil {
		t.Fatalf("首件桃木剑购买失败: %v", err)
	}

	gear1, _, inBag1 := player.FindBagItem(1600090030)
	if !inBag1 || gear1 == nil || gear1.TemplateID != 1600090030 {
		t.Fatalf("首件桃木剑购买后应当直接进入随身背包: %+v", gear1)
	}
	if gear1.InstanceID <= 0 || gear1.InstanceID > 2147483647 {
		t.Fatalf("生成的实例流水号超出 int32 正向安全区间: %d", gear1.InstanceID)
	}

	// 购买第二件防具：轻皮甲
	err = npc.DispatchPurchase(session, 70026, 200090000, 1)
	if err != nil {
		t.Fatalf("第二件轻皮甲购买失败: %v", err)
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
	itemA := &app.Item{InstanceID: 1001, TemplateID: 1600090030, Name: "桃木剑", Slot: app.EquipSlotWeapon}
	itemB := &app.Item{InstanceID: 1002, TemplateID: 200090000, Name: "轻皮甲", Slot: app.EquipSlotArmor}
	itemC := &app.Item{InstanceID: 1003, TemplateID: 600090020, Name: "青布鞋", Slot: app.EquipSlotShoes}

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

	item1 := &app.Item{InstanceID: 9001, TemplateID: 1600090030, Name: "桃木剑", Slot: app.EquipSlotWeapon}
	item2 := &app.Item{InstanceID: 9002, TemplateID: 200090000, Name: "轻皮甲", Slot: app.EquipSlotArmor}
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
		wantDigit := int32(9)
		if g.Slot == 17 {
			wantDigit = 5
		}
		if qualityDigit != wantDigit {
			t.Fatalf("商品 %s (%d) 品质位异常: got=%d want=%d", g.Name, g.PrototypeID, qualityDigit, wantDigit)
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
	player.Level = 39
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

// TestOpCode1009DropBagItem 验证客户端发送 OpCode 1009 SubCmd 3 丢弃背包物品、回执格式、防误删与持久化落地
func TestOpCode1009DropBagItem(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	dbPath := filepath.Join(t.TempDir(), "drop_item.db")
	store, err := storage.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("打开临时数据库失败: %v", err)
	}
	defer store.Close()

	prevStore := app.GlobalStore
	app.GlobalStore = store
	defer func() { app.GlobalStore = prevStore }()

	acc, err := store.CreateAccount("drop_tester", "pwd123")
	if err != nil {
		t.Fatalf("创建测试账号失败: %v", err)
	}

	player := app.NewPlayer(c1, acc.AccountID, 0, 0, "清包少侠", 41, 1, 1001)
	player.MapID = tw_map.ChanganMapID

	equippedWeapon := &app.Item{
		InstanceID: 334920001,
		TemplateID: 1600090030,
		Name:       "桃木剑",
		Type:       app.ItemTypeEquip,
		Slot:       app.EquipSlotWeapon,
		Quality:    config.QualityImmortal,
	}
	player.EquipItem(equippedWeapon)

	bagEquip := &app.Item{
		InstanceID: 334920002,
		TemplateID: 200090000,
		Name:       "轻皮甲",
		Type:       app.ItemTypeEquip,
		Slot:       app.EquipSlotArmor,
		Quality:    config.QualityImmortal,
	}
	bagPotion := &app.Item{
		InstanceID: 334920003,
		TemplateID: 1000001,
		Name:       "金创药",
		Type:       app.ItemTypeConsumable,
		Count:      3,
	}
	if _, err := player.AddBagItem(bagEquip); err != nil {
		t.Fatalf("放入背包装备失败: %v", err)
	}
	if _, err := player.AddBagItem(bagPotion); err != nil {
		t.Fatalf("放入背包消耗品失败: %v", err)
	}

	initRec, err := player.ToRecord()
	if err != nil {
		t.Fatalf("导出初始快照失败: %v", err)
	}
	created, err := store.CreateCharacter(acc.AccountID, 0, initRec)
	if err != nil {
		t.Fatalf("保存初始角色失败: %v", err)
	}
	player.CharID = created.CharID
	player.Revision = created.Revision

	session := app.NewGameSession(c1)
	session.SetPlayerForTest(player)
	session.SetStageForTest(app.StageInWorld)

	// 丢弃背包中的消耗品（334920003）
	dropReq := protocol.NewPacket(protocol.OpInventoryAction)
	dropReq.AddShort(3)
	dropReq.AddInt(334920003)

	go session.Dispatch(dropReq)

	pkts := drainPackets(c2, 300*time.Millisecond)
	var foundAck bool
	for _, p := range pkts {
		if p.OpCode == protocol.OpInventoryAction {
			sc, ok1 := p.GetInteger(0)
			id, ok2 := p.GetInteger(1)
			if ok1 && ok2 && sc == 3 && int32(id) == 334920003 {
				if p.Elements[0].Tag != protocol.TagShort2 || p.Elements[1].Tag != protocol.TagInt1 {
					t.Fatalf("OpCode 1009 SubCmd 3 回执字段类型不符: %+v", p.Elements)
				}
				foundAck = true
			}
		}
	}
	if !foundAck {
		t.Fatalf("未收到预期的 OpCode 1009 SubCmd 3 丢弃回执封包: %+v", pkts)
	}

	if _, _, stillInBag := player.FindBagItem(334920003); stillInBag {
		t.Fatalf("被丢弃的背包物品依然残留在背包中")
	}
	if _, _, remain := player.FindBagItem(334920002); !remain {
		t.Fatalf("未丢弃的背包装备不应受影响")
	}

	// 从数据库重新加载验证持久化结果
	reloadedRec, err := store.GetCharacter(player.CharID)
	if err != nil {
		t.Fatalf("重新读取角色记录失败: %v", err)
	}
	reloadedPlayer, err := app.NewPlayerFromRecord(reloadedRec)
	if err != nil {
		t.Fatalf("还原角色实例失败: %v", err)
	}
	if _, _, resurrected := reloadedPlayer.FindBagItem(334920003); resurrected {
		t.Fatalf("重登读档后已丢弃物品不应复活")
	}
	if _, _, ok := reloadedPlayer.FindBagItem(334920002); !ok {
		t.Fatalf("重登读档后未丢弃的背包装备丢失")
	}

	// 尝试以已穿戴装备编号或不存在编号发起丢弃，不应误删已穿戴装备且应返回系统提示
	for _, badID := range []int32{334920001, 999999999} {
		badReq := protocol.NewPacket(protocol.OpInventoryAction)
		badReq.AddShort(3)
		badReq.AddInt(badID)
		go session.Dispatch(badReq)

		badPkts := drainPackets(c2, 250*time.Millisecond)
		var sawNotice bool
		for _, p := range badPkts {
			if p.OpCode == protocol.OpInventoryAction {
				t.Fatalf("非法丢弃请求 (%d) 不应返回 OpCode 1009 SubCmd 3 成功回执", badID)
			}
			if p.OpCode == protocol.OpSystemNotice {
				sawNotice = true
			}
		}
		if !sawNotice {
			t.Fatalf("非法丢弃请求 (%d) 应下发系统提示", badID)
		}
	}

	if _, _, equippedStillThere := player.FindEquippedItem(334920001); !equippedStillThere {
		t.Fatalf("身上已穿戴装备不应被背包丢弃指令误删")
	}
}

// TestOpCode1032SharedChatEquipmentDetailConsistency 验证聊天频道分享装备后跨玩家查看以及发送者丢弃离线后的详情一致性
func TestOpCode1032SharedChatEquipmentDetailConsistency(t *testing.T) {
	app.GlobalSceneHub.Reset()
	app.GlobalChatItemLinks.Reset()
	defer app.GlobalSceneHub.Reset()
	defer app.GlobalChatItemLinks.Reset()

	sessA, playerA, qA, _ := newPipeChatSession(t, 9101, 5101, "玩家甲", tw_map.ChanganMapID)
	sessB, playerB, qB, _ := newPipeChatSession(t, 9102, 5102, "玩家乙", tw_map.ChanganMapID)
	app.OnlinePlayers.RegisterSession(9101, sessA, playerA)
	app.OnlinePlayers.RegisterSession(9102, sessB, playerB)
	defer app.OnlinePlayers.UnregisterSession(9101, sessA, playerA)
	defer app.OnlinePlayers.UnregisterSession(9102, sessB, playerB)

	tpl, ok := config.GetEquipmentTemplate(1600090030)
	if !ok {
		t.Fatalf("未找到测试装备模板 1600090030")
	}

	instID := int32(app.NextItemInstanceID())
	sharedItem := &app.Item{
		InstanceID:   int64(instID),
		TemplateID:   tpl.TemplateID,
		Name:         tpl.Name,
		Type:         app.ItemTypeEquip,
		Slot:         app.EquipSlotWeapon,
		Quality:      config.QualityImmortal,
		EnhanceLevel: 3,
		Durability:   tpl.MaxDurability,
		MaxDurability: tpl.MaxDurability,
		IsIdentified: true,
		Qualifications: []config.QualificationEntry{
			{StatName: "法攻", TierName: "完美", Percent: 19},
		},
	}
	sharedItem.SyncMetaFromTemplate()
	if _, err := playerA.AddBagItem(sharedItem); err != nil {
		t.Fatalf("放入玩家甲背包失败: %v", err)
	}

	protoRef := config.ClientPrototypeID(sharedItem.TemplateID, sharedItem.Quality)
	chatText := fmt.Sprintf("#(%d,%d)*5%s", protoRef, instID, tpl.Name)
	sessA.Dispatch(chatSendPacket(2021, playerA.Name, "", chatText))

	expectChatDelivery(t, qA, 2021, playerA.Name, "", chatText, fmt.Sprintf("[世]%s说：%s", playerA.Name, chatText))
	expectChatDelivery(t, qB, 2021, playerA.Name, "", chatText, fmt.Sprintf("[世]%s说：%s", playerA.Name, chatText))

	inspectReq := protocol.NewPacket(protocol.OpItemDetail)
	inspectReq.AddByte(1)
	inspectReq.AddInt(instID)

	sessA.Dispatch(inspectReq)
	respA := qA.waitForOpCode(t, protocol.OpItemDetail)

	sessB.Dispatch(inspectReq)
	respB := qB.waitForOpCode(t, protocol.OpItemDetail)

	if len(respA.Elements) < 3 || len(respB.Elements) < 3 {
		t.Fatalf("OpItemDetail 响应字段不完整: A=%+v B=%+v", respA.Elements, respB.Elements)
	}
	protoA, _ := respA.GetInteger(1)
	descA, _ := respA.GetString(2)
	protoB, _ := respB.GetInteger(1)
	descB, _ := respB.GetString(2)

	if protoA != protoB || descA != descB {
		t.Fatalf("发送者与查看者看到的装备详情不一致:\nA=(%d, %q)\nB=(%d, %q)", protoA, descA, protoB, descB)
	}
	if !strings.Contains(descB, tpl.Name) || !strings.Contains(descB, "仙品") || !strings.Contains(descB, "完美") {
		t.Fatalf("查看者收到的装备详情缺少核心属性: %q", descB)
	}

	// 发送者丢弃装备并离线注销后，其他玩家点击聊天链接仍应从快照读取到完全一致的详情
	if _, _, err := playerA.RemoveBagItem(int64(instID)); err != nil {
		t.Fatalf("移除玩家甲背包装备失败: %v", err)
	}
	app.OnlinePlayers.UnregisterSession(9101, sessA, playerA)
	app.GlobalSceneHub.Reset()
	sessB.SyncSceneForTest()

	sessB.Dispatch(inspectReq)
	respAfter := qB.waitForOpCode(t, protocol.OpItemDetail)
	protoAfter, _ := respAfter.GetInteger(1)
	descAfter, _ := respAfter.GetString(2)
	if protoAfter != protoA || descAfter != descA {
		t.Fatalf("发送者丢弃并离线后查看详情不一致:\nwant=(%d, %q)\ngot=(%d, %q)", protoA, descA, protoAfter, descAfter)
	}
}

// TestNextItemInstanceIDSafeRange 验证物品流水号处于客户端不会误判为宠物且不与模板冲突的安全区间
func TestNextItemInstanceIDSafeRange(t *testing.T) {
	seen := make(map[int64]struct{}, 200)
	for i := 0; i < 200; i++ {
		id := app.NextItemInstanceID()
		if id <= 100000000 || id >= 800000000 {
			t.Fatalf("NextItemInstanceID 超出安全区间 (100000000, 800000000): %d", id)
		}
		if _, dup := seen[id]; dup {
			t.Fatalf("NextItemInstanceID 生成了重复流水号: %d", id)
		}
		seen[id] = struct{}{}
	}
}

// TestWingFlightAppearanceEquipUnequip 验证角色仅在穿戴羽翼时触发飞行外观并在未穿戴或卸下后恢复地面行走姿态
func TestWingFlightAppearanceEquipUnequip(t *testing.T) {
	app.GlobalSceneHub.Reset()
	defer app.GlobalSceneHub.Reset()

	sess, player, q, _ := newPipeChatSession(t, 9201, 5201, "寻仙行者", tw_map.ChanganMapID)
	peerSess, _, qPeer, _ := newPipeChatSession(t, 9202, 5202, "同图观礼", tw_map.ChanganMapID)
	_ = peerSess
	player.Level = 39

	wingTpl, ok := config.GetEquipmentTemplate(1903953301)
	if !ok {
		t.Fatalf("未找到测试羽翼模板 1903953301 (罗象之羽)")
	}
	if wingTpl.Quality != "凡品" {
		t.Fatalf("商店初始羽翼默认品质应为凡品，实际: %s", wingTpl.Quality)
	}
	wingItem, err := app.NewEquipmentItemFromTemplate(wingTpl.TemplateID, config.QualityImmortal)
	if err != nil {
		t.Fatalf("创建罗象之羽实例失败: %v", err)
	}
	if _, err := player.AddBagItem(wingItem); err != nil {
		t.Fatalf("放入背包装备失败: %v", err)
	}

	assertWingLayerPacket := func(t *testing.T, pkt *protocol.Packet, wantSub int8, wantSlot17 int32) {
		t.Helper()
		sub, _ := pkt.GetByte(0)
		charID, _ := pkt.GetInt(1)
		slotTag, _ := pkt.GetByte(4)
		slotVal, _ := pkt.GetInt(5)
		if charID != player.CharID || slotTag != 17 {
			t.Fatalf("羽翼外观包字段异常: %+v", pkt.Elements)
		}
		if sub != wantSub || slotVal != wantSlot17 {
			t.Fatalf("羽翼飞行姿态不符: got=(sub=%d, slot17=%d) want=(sub=%d, slot17=%d)", sub, slotVal, wantSub, wantSlot17)
		}
	}

	// 登录后未穿戴羽翼时主动触发图面就绪（SubCmd 105），应下发 SubCmd 2 + slot17=0 保持地面姿态，绝不默认起飞
	readyPkt := protocol.NewPacket(protocol.OpCameraAnchor).
		AddInt(0).AddByte(0).AddByte(0).AddShort(0).AddShort(0).AddInt(0).AddByte(105)
	sess.Dispatch(readyPkt)
	initWingPkt := q.waitUntil(t, func(p *protocol.Packet) bool {
		if p.OpCode != protocol.OpAppearance || len(p.Elements) < 6 {
			return false
		}
		id, _ := p.GetInt(1)
		tag, _ := p.GetByte(4)
		return id == player.CharID && tag == 17
	})
	assertWingLayerPacket(t, initWingPkt, 2, 0)

	// 穿戴罗象之羽（OpCode 1009 SubCmd 4），本人与同图玩家均应收到 SubCmd 1 + 9010000 起飞外观
	equipReq := protocol.NewPacket(protocol.OpInventoryAction).AddShort(4).AddInt(int32(wingItem.InstanceID))
	sess.Dispatch(equipReq)

	selfFly := q.waitUntil(t, func(p *protocol.Packet) bool {
		if p.OpCode != protocol.OpAppearance || len(p.Elements) < 6 {
			return false
		}
		id, _ := p.GetInt(1)
		tag, _ := p.GetByte(4)
		val, _ := p.GetInt(5)
		return id == player.CharID && tag == 17 && val == 9010000
	})
	assertWingLayerPacket(t, selfFly, 1, 9010000)

	peerFly := qPeer.waitUntil(t, func(p *protocol.Packet) bool {
		if p.OpCode != protocol.OpAppearance || len(p.Elements) < 6 {
			return false
		}
		id, _ := p.GetInt(1)
		tag, _ := p.GetByte(4)
		val, _ := p.GetInt(5)
		return id == player.CharID && tag == 17 && val == 9010000
	})
	assertWingLayerPacket(t, peerFly, 1, 9010000)

	// 卸下罗象之羽（OpCode 1009 SubCmd 6），本人与同图玩家均应收到 SubCmd 2 + slot17=0 恢复地面姿态
	unequipReq := protocol.NewPacket(protocol.OpInventoryAction).
		AddShort(6).AddInt(int32(wingItem.InstanceID)).AddByte(int8(app.EquipSlotWing)).AddShort(1)
	sess.Dispatch(unequipReq)

	selfLand := q.waitUntil(t, func(p *protocol.Packet) bool {
		if p.OpCode != protocol.OpAppearance || len(p.Elements) < 6 {
			return false
		}
		id, _ := p.GetInt(1)
		sub, _ := p.GetByte(0)
		tag, _ := p.GetByte(4)
		return id == player.CharID && sub == 2 && tag == 17
	})
	assertWingLayerPacket(t, selfLand, 2, 0)

	peerLand := qPeer.waitUntil(t, func(p *protocol.Packet) bool {
		if p.OpCode != protocol.OpAppearance || len(p.Elements) < 6 {
			return false
		}
		id, _ := p.GetInt(1)
		sub, _ := p.GetByte(0)
		tag, _ := p.GetByte(4)
		return id == player.CharID && sub == 2 && tag == 17
	})
	assertWingLayerPacket(t, peerLand, 2, 0)
}

// TestWingNotAppraisableOtherEquipAppraisable 验证羽翼禁止鉴定且详情不展示资质，其余装备可正常显示与鉴定资质
func TestWingNotAppraisableOtherEquipAppraisable(t *testing.T) {
	sess, player, q, _ := newPipeChatSession(t, 9203, 5203, "鉴宝测试", tw_map.ChanganMapID)
	player.Wealth.SilverCoins = 100000

	wingItem, err := app.NewEquipmentItemFromTemplate(1903953301, config.QualityImmortal)
	if err != nil {
		t.Fatalf("构建罗象之羽失败: %v", err)
	}
	swordItem, err := app.NewEquipmentItemFromTemplate(1600090030, config.QualityImmortal)
	if err != nil {
		t.Fatalf("构建桃木剑失败: %v", err)
	}
	_, _ = player.AddBagItem(wingItem)
	_, _ = player.AddBagItem(swordItem)

	if wingItem.CanAppraise() {
		t.Fatalf("羽翼类装备 CanAppraise() 必须返回 false")
	}
	if !swordItem.CanAppraise() {
		t.Fatalf("常规武器 CanAppraise() 应返回 true")
	}

	// 查看羽翼详情：不得包含“资质”或“未鉴定”；查看武器详情：仍包含“未鉴定”
	sess.Dispatch(protocol.NewPacket(protocol.OpItemDetail).AddByte(1).AddInt(int32(wingItem.InstanceID)))
	wingDetail := q.waitForOpCode(t, protocol.OpItemDetail)
	wingDesc, _ := wingDetail.GetString(2)
	if strings.Contains(wingDesc, "资质") || strings.Contains(wingDesc, "未鉴定") {
		t.Fatalf("羽翼详情不应显示资质或未鉴定字样: %s", wingDesc)
	}

	sess.Dispatch(protocol.NewPacket(protocol.OpItemDetail).AddByte(1).AddInt(int32(swordItem.InstanceID)))
	swordDetail := q.waitForOpCode(t, protocol.OpItemDetail)
	swordDesc, _ := swordDetail.GetString(2)
	if !strings.Contains(swordDesc, "未鉴定") {
		t.Fatalf("未鉴定的常规装备详情应包含未鉴定提示: %s", swordDesc)
	}

	// 直接调用 AppraiseBagItem 与通过锻造界面尝试鉴定羽翼均应被拒绝且不消耗银两
	if _, _, err := player.AppraiseBagItem(wingItem.InstanceID); err == nil {
		t.Fatalf("羽翼执行 AppraiseBagItem 应返回拒绝错误")
	}

	silverBefore := player.Wealth.SilverCoins
	if !sess.OpenForgeWorkshop(nil) {
		t.Fatalf("打开锻造界面失败")
	}
	_ = q.waitForOpCode(t, protocol.OpUIForm)

	selectWingPkt := protocol.NewPacket(protocol.OpUIForm).
		AddShort(2).AddInt(app.ForgeBagGridTable).AddInt(20).AddInt(int32(wingItem.InstanceID)).
		AddInt(0).AddInt(0).AddInt(0).AddString("").AddInt(0)
	sess.Dispatch(selectWingPkt)

	appraiseBtnPkt := protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.ForgeBtnAppraise).AddInt(0)
	sess.Dispatch(appraiseBtnPkt)

	noticePkt := q.waitUntil(t, func(p *protocol.Packet) bool {
		if p.OpCode != protocol.OpSystemNotice || len(p.Elements) < 3 {
			return false
		}
		txt, _ := p.GetString(2)
		return strings.Contains(txt, "羽翼")
	})
	if noticePkt == nil {
		t.Fatalf("锻造面板鉴定羽翼未下发拒绝提示")
	}
	if player.Wealth.SilverCoins != silverBefore {
		t.Fatalf("鉴定羽翼被拒时不应扣除银两: before=%d after=%d", silverBefore, player.Wealth.SilverCoins)
	}

	// 常规武器仍可成功鉴定并激活同一档位资质
	if _, quals, err := player.AppraiseBagItem(swordItem.InstanceID); err != nil || len(quals) == 0 {
		t.Fatalf("常规装备鉴定应成功并产生资质词条: err=%v quals=%+v", err, quals)
	}
}

// TestWingAppearanceByLevelTypeAndQuality 验证羽翼商店凡品售卖、升阶链衔接及按等级/类型/品质区分的翅膀外显与仙品外扩特效
func TestWingAppearanceByLevelTypeAndQuality(t *testing.T) {
	app.GlobalSceneHub.Reset()
	defer app.GlobalSceneHub.Reset()

	// 验证 NPC 70026 商店所售羽翼均为 39 级凡品模板（无 1 级羽翼）
	shopNPC, ok := npc.GetNPC(70026)
	if !ok || shopNPC == nil || shopNPC.Shop == nil {
		t.Fatalf("未找到装备商店 NPC 70026")
	}
	for _, g := range shopNPC.Shop.Goods {
		if g.Slot != 17 {
			continue
		}
		if (g.PrototypeID/10000)%10 != 5 {
			t.Fatalf("商店 70026 在售羽翼 %s (%d) 应为凡品(万位5)，实际编号=%d", g.Name, g.PrototypeID, g.PrototypeID)
		}
		tpl, found := config.GetEquipmentTemplate(g.PrototypeID)
		if !found || tpl.RequiredLevel != 39 {
			t.Fatalf("商店 70026 在售羽翼 %s (%d) 最低等级应为 39 级，实际=%+v", g.Name, g.PrototypeID, tpl)
		}
	}

	sess, player, q, _ := newPipeChatSession(t, 9204, 5204, "幻翼仙尊", tw_map.ChanganMapID)
	player.Wealth.ImmortalCrystals = 500
	if err := npc.DispatchPurchase(sess, 70026, 1903953302, 1); err != nil {
		t.Fatalf("购买 39 级凡品影彩之羽失败: %v", err)
	}
	boughtWing, _, foundWing := player.FindBagItem(1903953302)
	if !foundWing || boughtWing == nil {
		t.Fatalf("购买的 39 级凡品影彩之羽未进入随身背包")
	}
	if boughtWing.Quality != config.QualityCommon || boughtWing.RequiredLevel != 39 {
		t.Fatalf("商店购入羽翼品质与等级异常: quality=%d level=%d", boughtWing.Quality, boughtWing.RequiredLevel)
	}

	// 验证影彩之羽全等级段升阶链: 39 -> 59 -> 79 -> 100 -> 110 -> 120
	wantChain := []struct {
		tplID int32
		level int16
	}{
		{1905953302, 59},
		{1907953302, 79},
		{1910053304, 100},
		{1911053304, 110},
		{1912053304, 120},
	}
	for _, step := range wantChain {
		upgraded, _, newLvl, err := player.UpgradeItemLevelTier(boughtWing.InstanceID)
		if err != nil {
			t.Fatalf("羽翼升阶至 %d 级失败: %v", step.level, err)
		}
		if upgraded.TemplateID != step.tplID || newLvl != step.level || upgraded.Slot != app.EquipSlotWing {
			t.Fatalf("羽翼升阶结果异常: got=(tpl=%d, lvl=%d, slot=%d) want=(tpl=%d, lvl=%d, slot=%d)",
				upgraded.TemplateID, newLvl, upgraded.Slot, step.tplID, step.level, app.EquipSlotWing)
		}
	}

	// 逐一验证 39 单层 / 59 双层 / 79 分样式单层 / 100-120 分样式双层与精品(9020000)/仙品(906/908/910)/冰翼图三图四搭配
	cases := []struct {
		name       string
		templateID int32
		quality    int8
		wantMain   int32
		wantMirror int32
		wantAccent int32
	}{
		{"39级凡品曜崩一层无外扩", 1903953300, config.QualityCommon, 9010000, 0, 0},
		{"39级精品罗象一层带9020000外扩", 1903953301, config.QualityExquisite, 9010000, 0, 9020000},
		{"39级仙品罗象一层带9060000外扩", 1903953301, config.QualityImmortal, 9010000, 0, 9060000},
		{"59级凡品影彩二层无外扩", 1905953302, config.QualityCommon, 9010000, 9010000, 0},
		{"59级精品曜崩二层带9020000外扩", 1905953300, config.QualityExquisite, 9010000, 9010000, 9020000},
		{"59级仙品曜崩二层带9080000外扩", 1905953300, config.QualityImmortal, 9010000, 9010000, 9080000},
		{"59级仙品影彩二层带9100000外扩", 1905953302, config.QualityImmortal, 9010000, 9010000, 9100000},
		{"79级凡品影彩分样式一层无外扩", 1907953302, config.QualityCommon, 9030000, 0, 0},
		{"79级精品影彩分样式一层图三903+904", 1907953302, config.QualityExquisite, 9030000, 0, 9040000},
		{"79级仙品影彩分样式一层图四909+910", 1907953302, config.QualityImmortal, 9090000, 0, 9100000},
		{"79级精品罗象分样式一层统一9020000", 1907953301, config.QualityExquisite, 9050000, 0, 9020000},
		{"79级仙品罗象分样式一层带9060000", 1907953301, config.QualityImmortal, 9050000, 0, 9060000},
		{"79级精品曜崩分样式一层统一9020000", 1907953300, config.QualityExquisite, 9070000, 0, 9020000},
		{"79级仙品曜崩分样式一层带9080000", 1907953300, config.QualityImmortal, 9070000, 0, 9080000},
		{"100级凡品影彩极冰双层无外扩", 1910053304, config.QualityCommon, 9030000, 9030000, 0},
		{"100级精品影彩极冰双层图三903+904", 1910053304, config.QualityExquisite, 9030000, 9030000, 9040000},
		{"100级仙品影彩极冰双层图四909+910", 1910053304, config.QualityImmortal, 9090000, 9090000, 9100000},
		{"110级精品罗象双层统一9020000", 1911053301, config.QualityExquisite, 9050000, 9050000, 9020000},
		{"110级仙品罗象双层带9060000", 1911053301, config.QualityImmortal, 9050000, 9050000, 9060000},
		{"120级凡品曜崩双层无外扩", 1912053300, config.QualityCommon, 9070000, 9070000, 0},
		{"120级仙品曜崩双层带9080000", 1912053300, config.QualityImmortal, 9070000, 9070000, 9080000},
		{"120级仙品影彩极冰双层图四909+910", 1912053304, config.QualityImmortal, 9090000, 9090000, 9100000},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			it, err := app.NewEquipmentItemFromTemplate(tc.templateID, tc.quality)
			if err != nil {
				t.Fatalf("创建羽翼 %d 失败: %v", tc.templateID, err)
			}
			player.Level = 125
			if _, err := player.AddBagItem(it); err != nil {
				t.Fatalf("放入背包失败: %v", err)
			}
			sess.Dispatch(protocol.NewPacket(protocol.OpInventoryAction).AddShort(4).AddInt(int32(it.InstanceID)))

			pkt := q.waitUntil(t, func(p *protocol.Packet) bool {
				if p.OpCode != protocol.OpAppearance || len(p.Elements) < 10 {
					return false
				}
				sub, _ := p.GetByte(0)
				tag, _ := p.GetByte(4)
				mainID, _ := p.GetInt(5)
				mirrorID, _ := p.GetInt(7)
				accentID, _ := p.GetInt(9)
				return sub == 1 && tag == 17 && mainID == tc.wantMain && mirrorID == tc.wantMirror && accentID == tc.wantAccent
			})
			slot17, _ := pkt.GetByte(4)
			mainID, _ := pkt.GetInt(5)
			slot40, _ := pkt.GetByte(6)
			mirrorID, _ := pkt.GetInt(7)
			slot41, _ := pkt.GetByte(8)
			accentID, _ := pkt.GetInt(9)
			if slot17 != 17 || slot40 != 40 || slot41 != 41 {
				t.Fatalf("羽翼外观槽位标识异常: %d/%d/%d", slot17, slot40, slot41)
			}
			if mainID != tc.wantMain || mirrorID != tc.wantMirror || accentID != tc.wantAccent {
				t.Fatalf("%s 图层不符: got=(%d, %d, %d) want=(%d, %d, %d)",
					tc.name, mainID, mirrorID, accentID, tc.wantMain, tc.wantMirror, tc.wantAccent)
			}
		})
	}
}

// TestBagExpansionOpCode1009SubCmd61 验证背包扩容协议 1009/61 的扣晶、容积上限、属性同步及重登恢复
func TestBagExpansionOpCode1009SubCmd61(t *testing.T) {
	app.ResetMultiplayerStateForTest()
	defer app.ResetMultiplayerStateForTest()

	sess, player, q, _ := newPipeChatSession(t, 9205, 5205, "须弥行者", tw_map.ChanganMapID)
	if player.Bag.Capacity != app.DefaultBagCapacity || player.BagExpandCode() != 0 {
		t.Fatalf("初始背包容量或编码异常: cap=%d code=%d", player.Bag.Capacity, player.BagExpandCode())
	}

	assertExpandSync := func(wantCode int32, wantCrystals int32) {
		t.Helper()
		pkt := q.waitUntil(t, func(p *protocol.Packet) bool {
			if p.OpCode != protocol.OpPlayerWealth || len(p.Elements) < 11 {
				return false
			}
			k0, _ := p.GetInt(3)
			return k0 == 9
		})
		gotCode, _ := pkt.GetInt(4)
		gotCrystals, _ := pkt.GetInt(10)
		if gotCode != wantCode || gotCrystals != wantCrystals {
			t.Fatalf("OpCode 1017 扩容同步包异常: got=(code=%d, crystals=%d) want=(code=%d, crystals=%d)",
				gotCode, gotCrystals, wantCode, wantCrystals)
		}
	}

	// 随身背包页签(1)连续扩容 3 次：分别消耗 20 / 50 / 100 仙晶，容量增至 36 / 45 / 54
	player.Wealth.ImmortalCrystals = 1000
	mainSteps := []struct {
		cost     int32
		wantCap  int16
		wantCode int16
	}{
		{20, 36, 100},
		{50, 45, 200},
		{100, 54, 300},
	}
	remainCrystals := int32(1000)
	for _, st := range mainSteps {
		remainCrystals -= st.cost
		sess.Dispatch(protocol.NewPacket(protocol.OpInventoryAction).AddShort(61).AddByte(app.BagTabMain))
		assertExpandSync(int32(st.wantCode), remainCrystals)
		if player.Bag.Capacity != st.wantCap || player.BagExpandCode() != st.wantCode || player.Wealth.ImmortalCrystals != remainCrystals {
			t.Fatalf("随身背包扩容状态异常: cap=%d code=%d crystals=%d", player.Bag.Capacity, player.BagExpandCode(), player.Wealth.ImmortalCrystals)
		}
	}

	// 随身背包达到 3 次上限后，第 4 次请求应被拒绝且不扣仙晶
	sess.Dispatch(protocol.NewPacket(protocol.OpInventoryAction).AddShort(61).AddByte(app.BagTabMain))
	assertExpandSync(300, remainCrystals)
	if player.Bag.Capacity != 54 || player.Wealth.ImmortalCrystals != remainCrystals {
		t.Fatalf("随身背包达上限后不应继续扩容或扣费: cap=%d crystals=%d", player.Bag.Capacity, player.Wealth.ImmortalCrystals)
	}

	// 材料背包页签(2)连续扩容 5 次：消耗 20 / 50 / 100 / 180 / 300 仙晶，十位编码增至 310..350
	matCosts := []int32{20, 50, 100, 180, 300}
	for i, cost := range matCosts {
		remainCrystals -= cost
		wantCode := int16(300 + (i+1)*10)
		sess.Dispatch(protocol.NewPacket(protocol.OpInventoryAction).AddShort(61).AddByte(app.BagTabMaterial))
		assertExpandSync(int32(wantCode), remainCrystals)
		if player.BagExpandCode() != wantCode || player.Wealth.ImmortalCrystals != remainCrystals {
			t.Fatalf("材料背包第 %d 次扩容状态异常: code=%d crystals=%d", i+1, player.BagExpandCode(), player.Wealth.ImmortalCrystals)
		}
	}

	// 材料背包达到 5 次上限后拒绝继续扩容
	sess.Dispatch(protocol.NewPacket(protocol.OpInventoryAction).AddShort(61).AddByte(app.BagTabMaterial))
	assertExpandSync(350, remainCrystals)

	// 任务(4)与临时(8)页签不可扩容
	for _, tab := range []int8{app.BagTabQuest, app.BagTabTemp} {
		sess.Dispatch(protocol.NewPacket(protocol.OpInventoryAction).AddShort(61).AddByte(tab))
		assertExpandSync(350, remainCrystals)
	}

	// 仙晶不足时拒绝扩容，不扣费也不增加次数
	poor := app.NewPlayer(nil, 9206, 0, 9206, "清贫散修", 41, 1, 100411)
	poor.Wealth.ImmortalCrystals = 19
	if _, _, _, err := poor.ExpandBagTab(app.BagTabMain); err == nil {
		t.Fatalf("仙晶不足 20 时应拒绝随身背包扩容")
	}
	if poor.Bag.Capacity != app.DefaultBagCapacity || poor.BagExpandCode() != 0 || poor.Wealth.ImmortalCrystals != 19 {
		t.Fatalf("仙晶不足被拒后状态不应变更: cap=%d code=%d crystals=%d", poor.Bag.Capacity, poor.BagExpandCode(), poor.Wealth.ImmortalCrystals)
	}

	// 快照序列化反序列化后保留扩容次数、背包容量，且登录下发的 1006/2 槽位 9 携带扩容编码
	rec, err := player.ToRecord()
	if err != nil {
		t.Fatalf("导出扩容后快照失败: %v", err)
	}
	restored, err := app.NewPlayerFromRecord(rec)
	if err != nil {
		t.Fatalf("还原扩容后快照失败: %v", err)
	}
	if restored.Bag.Capacity != 54 || restored.BagExpandCode() != 350 || restored.BagExpandCount != 3 || restored.MaterialExpandCount != 5 {
		t.Fatalf("重登快照恢复扩容状态异常: cap=%d code=%d bagExp=%d matExp=%d",
			restored.Bag.Capacity, restored.BagExpandCode(), restored.BagExpandCount, restored.MaterialExpandCount)
	}

	// 验证真实 TCP 登录时 OpCode 1006 SubCmd 2 槽位 9 下发持久化后的扩容编码 350
	store, cleanup := setupTestGameEnvironment(t)
	defer cleanup()
	listener, addr := startTestTCPServer(t)
	defer listener.Close()

	acc, err := user.DefaultAccounts.AuthenticateOrRegister("bag_expand_hero", "Pass12345")
	if err != nil {
		t.Fatalf("注册登录测试账号失败: %v", err)
	}
	restored.AccountID = acc.AccountID
	restored.SlotIndex = 0
	recForLogin, err := restored.ToRecord()
	if err != nil {
		t.Fatalf("序列化登录测试角色失败: %v", err)
	}
	created, err := store.CreateCharacter(acc.AccountID, 0, recForLogin)
	if err != nil {
		t.Fatalf("保存登录测试角色失败: %v", err)
	}
	ticket, err := user.DefaultAccounts.IssueTicket(acc.AccountID, acc.Username)
	if err != nil {
		t.Fatalf("签发登录门票失败: %v", err)
	}
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("拨号测试服务器失败: %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(6 * time.Second))
	if _, err := conn.Write([]byte{0x00, 0x01}); err != nil {
		t.Fatalf("发送握手失败: %v", err)
	}
	if err := protocol.WriteFrame(conn, protocol.NewPacket(protocol.OpLoginGateway).AddInt(int32(acc.AccountID)).AddInt(ticket)); err != nil {
		t.Fatalf("发送门票失败: %v", err)
	}
	loginQ := startPacketCapture(conn)
	loginQ.waitForOpCode(t, protocol.OpCharacterList)
	if err := protocol.WriteFrame(conn, protocol.NewPacket(protocol.OpSelectCharacter).AddInt(created.CharID)); err != nil {
		t.Fatalf("选角进入世界失败: %v", err)
	}
	basePkt := loginQ.waitUntil(t, func(p *protocol.Packet) bool {
		if p.OpCode != protocol.OpPlayerBaseData || len(p.Elements) < 10 {
			return false
		}
		sub, _ := p.GetByte(0)
		return sub == 2
	})
	expandCodeAtLogin, ok := basePkt.GetShort(9)
	if !ok || expandCodeAtLogin != 350 {
		t.Fatalf("登录 1006/2 槽位 9 背包扩容编码异常: got=%d (ok=%v) want=350", expandCodeAtLogin, ok)
	}
}

// TestForgeExquisiteAndImmortalWingProgressionAndNotice 验证精品与仙品羽翼在锻造工坊中的升级、提品、飘字提示与旧版多品质模板自动迁移
func TestForgeExquisiteAndImmortalWingProgressionAndNotice(t *testing.T) {
	sess, player, q, _ := newPipeChatSession(t, 9208, 5208, "锻翼仙师", tw_map.ChanganMapID)
	player.Wealth.SilverCoins = 10408

	exqWing, err := app.NewEquipmentItemFromTemplate(1903953301, config.QualityExquisite)
	if err != nil {
		t.Fatalf("创建 39 级精品罗象之羽失败: %v", err)
	}
	if _, err := player.AddBagItem(exqWing); err != nil {
		t.Fatalf("精品羽翼放入背包失败: %v", err)
	}

	if !sess.OpenForgeWorkshop(nil) {
		t.Fatalf("打开装备锻造界面失败")
	}
	_ = q.waitForOpCode(t, protocol.OpUIForm)

	selectCell := protocol.NewPacket(protocol.OpUIForm).
		AddShort(2).AddInt(app.ForgeBagGridTable).AddInt(20).AddInt(int32(exqWing.InstanceID)).
		AddInt(0).AddInt(0).AddInt(0).AddString("").AddInt(0)
	sess.Dispatch(selectCell)

	waitFloatingNotice := func(sub string) {
		t.Helper()
		q.waitUntil(t, func(p *protocol.Packet) bool {
			if p.OpCode != protocol.OpChat || len(p.Elements) < 7 {
				return false
			}
			ch, _ := p.GetShort(1)
			msg, _ := p.GetString(6)
			return ch == 2023 && strings.Contains(msg, sub)
		})
	}

	// 银两不足时，精品羽翼点击提品与升级均应下发可见的大地图飘字提示（OpChat 2023），且状态保持不变
	sess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.ForgeBtnQuality).AddInt(0))
	waitFloatingNotice("银两不足")
	if exqWing.Quality != config.QualityExquisite {
		t.Fatalf("银两不足时不应改变精品羽翼品质: got=%d", exqWing.Quality)
	}

	sess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.ForgeBtnEnhance).AddInt(0))
	waitFloatingNotice("银两不足")
	if exqWing.RequiredLevel != 39 || exqWing.TemplateID != 1903953301 {
		t.Fatalf("银两不足时不应改变精品羽翼等级: tpl=%d lvl=%d", exqWing.TemplateID, exqWing.RequiredLevel)
	}

	// 补足银两后，精品羽翼可顺利提品为仙品，并可从 39 级连续升级至 120 级同时保留仙品品质
	player.Wealth.SilverCoins = 500000
	sess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.ForgeBtnQuality).AddInt(0))
	waitFloatingNotice("仙品")
	if exqWing.Quality != config.QualityImmortal {
		t.Fatalf("精品羽翼提品后应为仙品(%d)，实际=%d", config.QualityImmortal, exqWing.Quality)
	}

	wantLevels := []struct {
		tplID int32
		level int16
	}{
		{1905953301, 59},
		{1907953301, 79},
		{1910053301, 100},
		{1911053301, 110},
		{1912053301, 120},
	}
	for _, want := range wantLevels {
		sess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.ForgeBtnEnhance).AddInt(0))
		waitFloatingNotice("升级成功")
		if exqWing.TemplateID != want.tplID || exqWing.RequiredLevel != want.level || exqWing.Quality != config.QualityImmortal {
			t.Fatalf("仙品羽翼升级状态异常: got=(tpl=%d, lvl=%d, q=%d) want=(tpl=%d, lvl=%d, q=%d)",
				exqWing.TemplateID, exqWing.RequiredLevel, exqWing.Quality, want.tplID, want.level, config.QualityImmortal)
		}
	}

	// 仙品羽翼再次点击提升品质应收到“最高品质”飘字提示，再次点击升级应收到“最高等级”飘字提示
	sess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.ForgeBtnQuality).AddInt(0))
	waitFloatingNotice("最高品质")
	sess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.ForgeBtnEnhance).AddInt(0))
	waitFloatingNotice("最高等级")

	// 验证旧版非凡品遗留羽翼编号（1900093301 仙品与 1908083300 精品）会自动迁移并正常锻造升级/提品
	legacyImmortal := &app.Item{
		InstanceID:    app.NextItemInstanceID(),
		TemplateID:    1900093301,
		Name:          "金龙幻舞真翼",
		Type:          app.ItemTypeEquip,
		Slot:          app.EquipSlotWing,
		RequiredLevel: 1,
		Quality:       config.QualityImmortal,
	}
	legacyExquisite := &app.Item{
		InstanceID:    app.NextItemInstanceID(),
		TemplateID:    1908083300,
		Name:          "曜崩之羽",
		Type:          app.ItemTypeEquip,
		Slot:          app.EquipSlotWing,
		RequiredLevel: 80,
		Quality:       config.QualityExquisite,
	}
	_, _ = player.AddBagItem(legacyImmortal)
	_, _ = player.AddBagItem(legacyExquisite)

	selectItem := func(cellIdx int32, id int64) {
		sess.Dispatch(protocol.NewPacket(protocol.OpUIForm).
			AddShort(2).AddInt(app.ForgeBagGridTable).AddInt(20).AddInt(int32(id)).
			AddInt(0).AddInt(0).AddInt(0).AddString("").AddInt(cellIdx))
	}

	selectItem(1, legacyImmortal.InstanceID)
	sess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.ForgeBtnEnhance).AddInt(0))
	waitFloatingNotice("升级成功")
	if legacyImmortal.TemplateID != 1905953301 || legacyImmortal.RequiredLevel != 59 || legacyImmortal.Quality != config.QualityImmortal {
		t.Fatalf("旧版 1900093301 仙品羽翼迁移升级异常: tpl=%d lvl=%d q=%d",
			legacyImmortal.TemplateID, legacyImmortal.RequiredLevel, legacyImmortal.Quality)
	}

	selectItem(2, legacyExquisite.InstanceID)
	sess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.ForgeBtnQuality).AddInt(0))
	waitFloatingNotice("仙品")
	sess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.ForgeBtnEnhance).AddInt(0))
	waitFloatingNotice("升级成功")
	if legacyExquisite.TemplateID != 1910053300 || legacyExquisite.RequiredLevel != 100 || legacyExquisite.Quality != config.QualityImmortal {
		t.Fatalf("旧版 1908083300 精品羽翼迁移提品升级异常: tpl=%d lvl=%d q=%d",
			legacyExquisite.TemplateID, legacyExquisite.RequiredLevel, legacyExquisite.Quality)
	}
}




