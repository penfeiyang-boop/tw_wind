package test

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"

	"tw_wind/config"
	"tw_wind/lib/app"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
	"tw_wind/lib/storage"
)

// TestSectEquipmentStatsAndQualityEnhanceCurves 验证八大门派 1~125 级配置表属性、品质阶位与强化公式
func TestSectEquipmentStatsAndQualityEnhanceCurves(t *testing.T) {
	wuyueSword, ok := config.GetEquipmentTemplate(1602050030)
	if !ok || wuyueSword == nil {
		t.Fatalf("未找到 20 级蜀山派武器吴越剑 (1602050030)")
	}
	if wuyueSword.RequiredLevel != 20 || wuyueSword.PhysAtk != 127 || wuyueSword.Hit != 23 {
		t.Fatalf("20级凡品吴越剑基础属性异常: %+v", wuyueSword)
	}

	immortal20 := wuyueSword.ComputeStats(config.QualityImmortal, 0)
	if immortal20.PhysAtk != 163 || immortal20.Hit != 29 {
		t.Fatalf("20级仙品吴越剑换算异常，期望 物攻163 命中29，实际 物攻%d 命中%d", immortal20.PhysAtk, immortal20.Hit)
	}

	lingxi, ok := config.GetEquipmentTemplate(1611550038)
	if !ok || lingxi == nil {
		t.Fatalf("未找到 115 级蜀山派灵犀神剑 (1611550038)")
	}
	good115 := lingxi.ComputeStats(config.QualityGood, 0)
	imm115 := lingxi.ComputeStats(config.QualityImmortal, 0)
	if good115.PhysAtk != 644 || good115.Hit != 121 {
		t.Errorf("115级良品灵犀神剑属性偏差，期望 644/121，实际 %d/%d", good115.PhysAtk, good115.Hit)
	}
	if imm115.PhysAtk != 771 || imm115.Hit != 145 {
		t.Errorf("115级仙品灵犀神剑属性偏差，期望 771/145，实际 %d/%d", imm115.PhysAtk, imm115.Hit)
	}

	hunyuan, ok := config.GetEquipmentTemplate(1612550049)
	if !ok || hunyuan == nil {
		t.Fatalf("未找到 125 级昆仑派混元金斗 (1612550049)")
	}
	if hunyuan.MagAtk != 771 || hunyuan.PhysAtk != 0 || hunyuan.MaxMP <= 0 {
		t.Errorf("法系门派装备属性分型异常: %+v", hunyuan)
	}
	imm125 := hunyuan.ComputeStats(config.QualityImmortal, 0)
	if imm125.MagAtk != 987 || imm125.Hit != 186 {
		t.Errorf("125级仙品法系武器数值异常，期望 法攻987 命中186，实际 法攻%d 命中%d", imm125.MagAtk, imm125.Hit)
	}

	enh1 := wuyueSword.ComputeStats(config.QualityCommon, 1)
	if enh1.PhysAtk <= wuyueSword.PhysAtk || enh1.PhysAtk != 144 {
		t.Errorf("20级凡品+1强化公式异常，期望物攻 144，实际 %d", enh1.PhysAtk)
	}

	for tier := config.QualityCommon; tier <= config.QualityImmortal; tier++ {
		clientID := config.ClientPrototypeID(wuyueSword.TemplateID, tier)
		digit := (clientID / 10000) % 10
		wantDigit := int32(4 + tier)
		if digit != wantDigit {
			t.Errorf("品质 %d 对应的客户端万位边框编码异常: 期望 %d，实际 %d (clientID=%d)", tier, wantDigit, digit, clientID)
		}
	}
}

// TestEditableEquipmentCSVReload 验证修改 equipment.csv 的凡品底数及品质/升级增量后可直接生效
func TestEditableEquipmentCSVReload(t *testing.T) {
	defer func() {
		if _, err := config.ReloadEquipment(); err != nil {
			t.Fatalf("恢复工作区 equipment.csv 失败: %v", err)
		}
	}()

	tmpCSV := filepath.Join(t.TempDir(), "custom_equipment.csv")
	csvContent := "模板编号,装备名称,部位,槽位,需求等级,门派限制,默认品质,耐久上限,凡品物攻,凡品法攻,凡品物防,凡品法防,凡品气血,凡品法力,凡品速度,凡品命中,凡品闪避,凡品暴击,特效,特技,仙晶价格,银两价格,描述,下一阶模板编号,品质每阶百分比,品质每阶固定攻防,品质每阶固定气血,品质每阶固定副属性,升级每级百分比,升级每级固定攻防,升级每级固定气血,升级每级固定副属性\n" +
		"1699050030,自定义试炼剑,武器,13,10,蜀山派,凡品,150,100,0,0,0,0,0,0,20,0,0,,,0,500,可编辑测试模板,0,10,5,0,2,20,10,0,3\n"

	csvPath := config.FindEquipmentCSVPath()
	rawCSV, readErr := os.ReadFile(csvPath)
	if readErr != nil {
		t.Fatalf("读取工作区装备表失败: %v", readErr)
	}
	if !bytes.HasPrefix(rawCSV, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("工作区 equipment.csv 缺少 UTF-8 BOM 头，Excel 打开中文表头会乱码")
	}

	bomPayload := append([]byte{0xEF, 0xBB, 0xBF}, []byte(csvContent)...)
	if err := os.WriteFile(tmpCSV, bomPayload, 0644); err != nil {
		t.Fatalf("写入临时 UTF-8 BOM 装备表失败: %v", err)
	}
	count, err := config.LoadEquipmentFromCSV(tmpCSV)
	if err != nil || count != 1 {
		t.Fatalf("载入 UTF-8 BOM 装备表失败: count=%d err=%v", count, err)
	}

	gbkPayload, gbkErr := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(csvContent))
	if gbkErr != nil {
		t.Fatalf("编码 GBK 装备表失败: %v", gbkErr)
	}
	gbkCSV := filepath.Join(t.TempDir(), "custom_equipment_gbk.csv")
	if err := os.WriteFile(gbkCSV, gbkPayload, 0644); err != nil {
		t.Fatalf("写入临时 GBK 装备表失败: %v", err)
	}
	count, err = config.LoadEquipmentFromCSV(gbkCSV)
	if err != nil || count != 1 {
		t.Fatalf("载入 Excel ANSI/GBK 格式装备表失败: count=%d err=%v", count, err)
	}

	tpl, ok := config.GetEquipmentTemplate(1699050030)
	if !ok || tpl == nil {
		t.Fatalf("自定义模板未能写入注册表")
	}

	commonStats := tpl.ComputeStats(config.QualityCommon, 0)
	if commonStats.PhysAtk != 100 || commonStats.Hit != 20 {
		t.Fatalf("凡品基础属性读取错误: %+v", commonStats)
	}

	// 良品(+1阶): 100*1.10 + 5 = 115 物攻; 20*1.10 + 2 = 24 命中
	goodStats := tpl.ComputeStats(config.QualityGood, 0)
	if goodStats.PhysAtk != 115 || goodStats.Hit != 24 {
		t.Fatalf("自定义品质增量计算错误，期望 物攻115 命中24，实际 物攻%d 命中%d", goodStats.PhysAtk, goodStats.Hit)
	}

	// 良品+1级强化: 115*1.20 + 10 = 148 物攻; 24*1.20 + 3 = 32 命中
	goodEnh1 := tpl.ComputeStats(config.QualityGood, 1)
	if goodEnh1.PhysAtk != 148 || goodEnh1.Hit != 32 {
		t.Fatalf("自定义强化增量计算错误，期望 物攻148 命中32，实际 物攻%d 命中%d", goodEnh1.PhysAtk, goodEnh1.Hit)
	}
}

// TestEquipLevelAndSectRestrictions 验证 10 级角色无法穿戴 20 级装备、跨门派限制以及已穿装备超级升阶拦截
func TestEquipLevelAndSectRestrictions(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	// 10 级蜀山派角色（SectID 41 对应 SectCode 4 蜀山派）
	player := app.NewPlayer(c1, 7101, 0, 71001, "青云试剑", 41, 1, 1001)
	player.Level = 10
	player.MapID = tw_map.ChanganMapID

	lv20Sword, err := app.NewEquipmentItemFromTemplate(1602050030, config.QualityCommon)
	if err != nil {
		t.Fatalf("构建 20 级吴越剑失败: %v", err)
	}
	if _, err := player.AddBagItem(lv20Sword); err != nil {
		t.Fatalf("放入 20 级武器失败: %v", err)
	}

	lv10Sword, err := app.NewEquipmentItemFromTemplate(1601050030, config.QualityCommon)
	if err != nil {
		t.Fatalf("构建 10 级铁剑失败: %v", err)
	}
	if _, err := player.AddBagItem(lv10Sword); err != nil {
		t.Fatalf("放入 10 级武器失败: %v", err)
	}

	kunlunStaff, err := app.NewEquipmentItemFromTemplate(1601050040, config.QualityCommon)
	if err != nil {
		t.Fatalf("构建昆仑武器失败: %v", err)
	}
	if _, err := player.AddBagItem(kunlunStaff); err != nil {
		t.Fatalf("放入昆仑武器失败: %v", err)
	}

	if _, _, err := player.EquipItemFromBag(lv20Sword.InstanceID); err == nil {
		t.Fatalf("10 级角色穿戴 20 级装备应当被严格拦截")
	}
	if _, _, err := player.EquipItemFromBag(kunlunStaff.InstanceID); err == nil {
		t.Fatalf("蜀山派角色穿戴昆仑派武器应当被严格拦截")
	}

	session := app.NewGameSession(c1)
	session.SetPlayerForTest(player)
	session.SetStageForTest(app.StageInWorld)

	equipPkt := protocol.NewPacket(protocol.OpInventoryAction)
	equipPkt.AddShort(4)
	equipPkt.AddInt(int32(lv20Sword.InstanceID))
	equipPkt.AddInt(player.CharID)
	go session.Dispatch(equipPkt)

	_ = drainPackets(c2, 250*time.Millisecond)
	if _, _, stillInBag := player.FindBagItem(lv20Sword.InstanceID); !stillInBag {
		t.Fatalf("10 级角色发送穿戴 20 级装备协议后，装备不应从背包移入装备栏")
	}
	if _, _, equipped := player.FindEquippedItem(lv20Sword.InstanceID); equipped {
		t.Fatalf("10 级角色不应成功穿戴 20 级装备")
	}

	// 穿戴 10 级本门派武器应成功
	if _, _, err := player.EquipItemFromBag(lv10Sword.InstanceID); err != nil {
		t.Fatalf("10 级角色穿戴 10 级本门派武器失败: %v", err)
	}

	// 已穿戴在身上的装备不可直接提品、强化或升阶，必须卸下至背包操作
	if _, _, _, err := player.UpgradeItemQuality(lv10Sword.InstanceID); err == nil {
		t.Fatalf("已穿戴装备提品应当被拦截，仅限背包内装备操作")
	}
	if _, _, err := player.UpgradeItemEnhance(lv10Sword.InstanceID); err == nil {
		t.Fatalf("已穿戴装备强化应当被拦截，仅限背包内装备操作")
	}
	if _, _, _, err := player.UpgradeItemLevelTier(lv10Sword.InstanceID); err == nil {
		t.Fatalf("已穿戴装备升阶应当被拦截，仅限背包内装备操作")
	}

	// 背包中的 10 级武器可正常升阶到 20 级，但 10 级角色依然无法穿戴该 20 级武器
	bagSword, err := app.NewEquipmentItemFromTemplate(1601050030, config.QualityCommon)
	if err != nil {
		t.Fatalf("构建另一把 10 级铁剑失败: %v", err)
	}
	if _, err := player.AddBagItem(bagSword); err != nil {
		t.Fatalf("放入背包装备失败: %v", err)
	}
	if _, _, err := player.UpgradeItemEnhance(bagSword.InstanceID); err == nil {
		t.Fatalf("强化功能已关闭，背包内装备调用 UpgradeItemEnhance 也应当返回错误")
	}
	if bagSword.EnhanceLevel != 0 {
		t.Fatalf("背包装备强化等级应保持为 0，实际: %d", bagSword.EnhanceLevel)
	}
	if _, _, newReqLvl, err := player.UpgradeItemLevelTier(bagSword.InstanceID); err != nil || newReqLvl != 20 {
		t.Fatalf("背包中 10 级武器升阶失败: newReqLvl=%d err=%v", newReqLvl, err)
	}
	if _, _, err := player.EquipItemFromBag(bagSword.InstanceID); err == nil {
		t.Fatalf("10 级角色试图穿戴背包中升阶后的 20 级装备应当被拦截")
	}

	// 角色升到 20 级后，直接穿戴 20 级装备恢复正常
	player.Level = 20
	if _, _, err := player.EquipItemFromBag(lv20Sword.InstanceID); err != nil {
		t.Fatalf("20 级角色穿戴 20 级本门派武器失败: %v", err)
	}
}

// TestChanganCraftMasterNPCAndSQLiteRoundTrip 验证长安天工铸造师单页背包锻造界面、防传送与数据库持久化
func TestChanganCraftMasterNPCAndSQLiteRoundTrip(t *testing.T) {
	npcDef, ok := npc.GetNPC(70038)
	if !ok || npcDef == nil {
		t.Fatalf("未注册长安天工铸造师 NPC (70038)")
	}
	if npcDef.MapID != tw_map.ChanganMapID || npcDef.Name != "天工铸造师" || npcDef.InteractionType != 3 {
		t.Fatalf("天工铸造师配置异常: %+v", npcDef)
	}

	equipShop, ok := npc.GetNPC(70032)
	if !ok || equipShop == nil || equipShop.Shop == nil || len(equipShop.Shop.Goods) < 20 {
		t.Fatalf("长安装备记录员凡品铺商品配置异常")
	}
	for _, g := range equipShop.Shop.Goods {
		if g.PriceCrystal != 0 || g.PriceSilver <= 0 {
			t.Fatalf("装备记录员应仅使用银两出售凡品装备: %+v", g)
		}
	}

	vipShop, ok := npc.GetNPC(70026)
	if !ok || vipShop == nil || vipShop.Shop == nil || len(vipShop.Shop.Goods) < 28 {
		t.Fatalf("VIP/仙晶商店 (70026) 配置异常")
	}
	for _, g := range vipShop.Shop.Goods {
		if g.Slot == 17 {
			if g.EquipStats.PhysAtk > 85 || g.EquipStats.MagAtk > 85 || g.EquipStats.PhysDef > 85 || g.EquipStats.MagDef > 145 || g.EquipStats.MaxHP > 600 {
				t.Fatalf("VIP商店 39 级羽翼属性超出合理范围: %s stats=%+v", g.Name, g.EquipStats)
			}
			continue
		}
		if g.Slot == 1 || g.Slot == 8 || g.Slot == 9 {
			if g.EquipStats.PhysAtk > 35 || g.EquipStats.MagAtk > 35 || g.EquipStats.PhysDef > 65 || g.EquipStats.MaxHP > 60 || g.EquipStats.MaxMP > 130 {
				t.Fatalf("VIP商店 35 级起步装备属性超出合理范围: %s stats=%+v", g.Name, g.EquipStats)
			}
			continue
		}
		if g.EquipStats.PhysAtk > 50 || g.EquipStats.MagAtk > 50 || g.EquipStats.PhysDef > 20 || g.EquipStats.MagDef > 25 || g.EquipStats.MaxHP > 80 {
			t.Fatalf("VIP商店 1 级装备属性仍过于逆天，应保持正常初级属性: %s stats=%+v", g.Name, g.EquipStats)
		}
	}

	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	tempDB := filepath.Join(t.TempDir(), "forge_persist.db")
	store, err := storage.OpenSQLite(tempDB)
	if err != nil {
		t.Fatalf("初始化临时数据库失败: %v", err)
	}
	defer store.Close()

	acc, err := store.CreateAccount("forge_tester", "pass123")
	if err != nil {
		t.Fatalf("创建测试账号失败: %v", err)
	}

	player := app.NewPlayer(c1, acc.AccountID, 0, 72001, "锻造宗师号", 41, 1, 1001)
	player.Level = 25
	player.MapID = tw_map.ChanganMapID
	player.Wealth.SilverCoins = 500000

	initRec, err := player.ToRecord()
	if err != nil {
		t.Fatalf("生成初始角色记录失败: %v", err)
	}
	createdRec, err := store.CreateCharacter(acc.AccountID, 0, initRec)
	if err != nil {
		t.Fatalf("写入初始角色记录失败: %v", err)
	}
	player.CharID = createdRec.CharID
	player.Revision = createdRec.Revision

	prevStore := app.GlobalStore
	app.GlobalStore = store
	defer func() { app.GlobalStore = prevStore }()

	session := app.NewGameSession(c1)
	session.SetPlayerForTest(player)
	session.SetStageForTest(app.StageInWorld)

	// 在背包第 1 格放入普通消耗品，第 2 格放入 1 级凡品木剑，校验下方九宫格严格还原背包格位
	potion := &app.Item{
		InstanceID: 990001,
		TemplateID: 1001,
		Name:       "小还丹",
		Type:       app.ItemTypeConsumable,
		Count:      3,
	}
	if _, err := player.AddBagItem(potion); err != nil {
		t.Fatalf("放入背包测试药品失败: %v", err)
	}

	go func() {
		_ = npc.DispatchPurchase(session, 70032, 1600150030, 1)
	}()
	_ = drainPackets(c2, 250*time.Millisecond)

	var bagSword *app.Item
	var bagSwordSlot int16
	for slotIdx, it := range player.Bag.Slots {
		if it != nil && it.TemplateID == 1600150030 {
			bagSword = it
			bagSwordSlot = slotIdx
			break
		}
	}
	if bagSword == nil || bagSwordSlot != 2 {
		t.Fatalf("从长安装备记录员购买的 1 级凡品木剑格位异常: item=%v slot=%d", bagSword, bagSwordSlot)
	}

	assertNoTeleportPackets := func(stage string, pkts []*protocol.Packet) {
		t.Helper()
		for _, p := range pkts {
			if p.OpCode == protocol.OpCameraAnchor || p.OpCode == protocol.OpMovement {
				t.Fatalf("%s 期间不应下发会触发相机重锚或位移传送的封包 (OpCode=%d)", stage, p.OpCode)
			}
			if p.OpCode == protocol.OpPlayerBaseData {
				if sub, ok := p.GetInteger(0); ok && sub == 2 {
					t.Fatalf("%s 期间不应下发 OpCode 1006 SubCmd 2 角色重进场封包，否则会导致人物传送", stage)
				}
			}
		}
	}

	// 点击长安 NPC 70038 打开简洁版 Form 188 锻造工坊（客户端按 InteractionType=3 发送 subCmd=1）
	go func() {
		_ = npc.DispatchClick(session, 70038, 1)
	}()
	openPkts := drainPackets(c2, 350*time.Millisecond)
	assertNoTeleportPackets("打开锻造工坊", openPkts)

	var openedForm bool
	var hasPopupMenus bool
	var bagGridInjected string
	var upperEmptyInjected bool
	for _, p := range openPkts {
		if p.OpCode == protocol.OpUIForm {
			cmd, _ := p.GetInteger(0)
			fid, _ := p.GetInteger(1)
			if cmd == 1 && int32(fid) == app.ForgeFormID {
				openedForm = true
				upperSpec, _ := p.GetString(3)
				bagSpec, _ := p.GetString(4)
				gemSpec, _ := p.GetString(5)
				if upperSpec == "升级@1_提升品质@2_鉴定@3_开凹槽@4_查看@5_取下@6" && bagSpec == "放入@1_查看@2" && gemSpec == "镶嵌@1_查看@2_取下@3" {
					hasPopupMenus = true
				}
			}
			if cmd == 2 && int32(fid) == app.ForgeFormID {
				for idx := 6; idx+2 < len(p.Elements); idx += 3 {
					val, ok := p.GetInteger(idx)
					if ok && (int32(val) == app.ForgeUpperSlotTable || int32(val) == app.ForgeGemSlotTable || int32(val) == app.ForgeBagGridTable) {
						t.Fatalf("不应为表格设置 256/1 隐线标，否则原生深青网格线与白色选中框会消失")
					}
				}
			}
		}
		if p.OpCode == protocol.OpUITextInjector {
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			if strings.Contains(txt, "5610000") {
				t.Fatalf("空格位不应填充问号占位图标: widget=%d txt=%s", wid, txt)
			}
			if int32(wid) == app.ForgeUpperSlotTable && txt == "&" {
				upperEmptyInjected = true
			}
			if int32(wid) == app.ForgeBagGridTable {
				bagGridInjected = txt
			}
		}
	}
	if !openedForm || !hasPopupMenus || !upperEmptyInjected {
		t.Fatalf("点击天工铸造师后打开状态异常: opened=%v menus=%v upperEmpty=%v", openedForm, hasPopupMenus, upperEmptyInjected)
	}
	gridCells := strings.Split(bagGridInjected, "_@")
	if len(gridCells) != int(app.DefaultBagCapacity) || !strings.HasPrefix(gridCells[0], "#1001@3@1@") || !strings.HasPrefix(gridCells[1], "#1600150030@0@1@") || gridCells[2] != "&" {
		t.Fatalf("下方背包网格未能精确映射默认背包容量与弹出菜单标记: cells[:4]=%v (len=%d want=%d)", gridCells[:4], len(gridCells), app.DefaultBagCapacity)
	}

	assertHasUIInjector := func(stage string, pkts []*protocol.Packet) {
		t.Helper()
		for _, p := range pkts {
			if p.OpCode == protocol.OpUITextInjector {
				return
			}
		}
		t.Fatalf("%s 期间未下发 OpUITextInjector (2500)，客户端会因输入锁无响应", stage)
	}

	// 验证点击空格子、非装备物品以及未放装备时点击升级/提升品质，均会下发 2500 解锁客户端输入
	emptyCellPkt := protocol.NewPacket(protocol.OpUIForm)
	emptyCellPkt.AddShort(2)
	emptyCellPkt.AddInt(app.ForgeBagGridTable)
	emptyCellPkt.AddInt(20)
	emptyCellPkt.AddInt(0)
	emptyCellPkt.AddInt(0)
	emptyCellPkt.AddInt(0)
	emptyCellPkt.AddInt(0)
	emptyCellPkt.AddString("")
	emptyCellPkt.AddInt(int32(app.DefaultBagCapacity - 1))
	go session.Dispatch(emptyCellPkt)
	assertHasUIInjector("点击背包空格子", drainPackets(c2, 200*time.Millisecond))

	// 验证锻造背包中对非装备药品点击“查看”可直接复用背包属性详情逻辑
	potionInspectPkt := protocol.NewPacket(protocol.OpUIForm)
	potionInspectPkt.AddShort(2)
	potionInspectPkt.AddInt(app.ForgeBagGridTable)
	potionInspectPkt.AddInt(1)
	potionInspectPkt.AddInt(int32(potion.InstanceID))
	potionInspectPkt.AddInt(0)
	potionInspectPkt.AddInt(0)
	potionInspectPkt.AddInt(2)
	potionInspectPkt.AddString("")
	potionInspectPkt.AddInt(0)
	go session.Dispatch(potionInspectPkt)
	forgePotionResp := readNextFramedPacket(t, c2, time.Second)
	if forgePotionResp.OpCode != protocol.OpItemDetail {
		t.Fatalf("锻造背包查看药品未返回 OpItemDetail (1032)，实际: %d", forgePotionResp.OpCode)
	}
	bagDetailReq := protocol.NewPacket(protocol.OpItemDetail)
	bagDetailReq.AddByte(0)
	bagDetailReq.AddInt(int32(potion.InstanceID))
	go session.Dispatch(bagDetailReq)
	bagPotionResp := readNextFramedPacket(t, c2, time.Second)
	forgePotionProto, _ := forgePotionResp.GetInteger(1)
	bagPotionProto, _ := bagPotionResp.GetInteger(1)
	forgePotionDesc, _ := forgePotionResp.GetString(2)
	bagPotionDesc, _ := bagPotionResp.GetString(2)
	if forgePotionProto != bagPotionProto || forgePotionDesc != bagPotionDesc {
		t.Fatalf("锻造背包查看药品详情与背包不一致: forge=(%d,%q) bag=(%d,%q)", forgePotionProto, forgePotionDesc, bagPotionProto, bagPotionDesc)
	}

	potionCellPkt := protocol.NewPacket(protocol.OpUIForm)
	potionCellPkt.AddShort(2)
	potionCellPkt.AddInt(app.ForgeBagGridTable)
	potionCellPkt.AddInt(20)
	potionCellPkt.AddInt(int32(potion.InstanceID))
	potionCellPkt.AddInt(0)
	potionCellPkt.AddInt(0)
	potionCellPkt.AddInt(0)
	potionCellPkt.AddString("")
	potionCellPkt.AddInt(0)
	go session.Dispatch(potionCellPkt)
	potionReply := drainPackets(c2, 200*time.Millisecond)
	assertHasUIInjector("点击背包非装备物品", potionReply)
	for _, p := range potionReply {
		if p.OpCode == protocol.OpUITextInjector {
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			if int32(wid) == app.ForgeUpperSlotTable && txt != "&" {
				t.Fatalf("非装备物品不应允许放入上方锻造框: %s", txt)
			}
		}
	}

	unselectedBtn := protocol.NewPacket(protocol.OpUIForm)
	unselectedBtn.AddShort(2)
	unselectedBtn.AddInt(app.ForgeBtnQuality)
	unselectedBtn.AddInt(0)
	go session.Dispatch(unselectedBtn)
	assertHasUIInjector("未放装备点击提升品质", drainPackets(c2, 200*time.Millisecond))

	// 通过下方背包网格弹出菜单点击“查看”(actionCode=2)，应弹出物品详情窗体展示未鉴定资质
	bagInspectPkt := protocol.NewPacket(protocol.OpUIForm)
	bagInspectPkt.AddShort(2)
	bagInspectPkt.AddInt(app.ForgeBagGridTable)
	bagInspectPkt.AddInt(1)
	bagInspectPkt.AddInt(int32(bagSword.InstanceID))
	bagInspectPkt.AddInt(0)
	bagInspectPkt.AddInt(0)
	bagInspectPkt.AddInt(2)
	bagInspectPkt.AddString("")
	bagInspectPkt.AddInt(1)
	go session.Dispatch(bagInspectPkt)
	bagInspectResp := readNextFramedPacket(t, c2, time.Second)
	if bagInspectResp.OpCode != protocol.OpItemDetail {
		t.Fatalf("背包菜单点击查看后未返回 OpItemDetail (1032)，实际: %d", bagInspectResp.OpCode)
	}
	bagInspectDesc, _ := bagInspectResp.GetString(2)
	if !strings.Contains(bagInspectDesc, "木剑") || !strings.Contains(bagInspectDesc, "*9资质：*0未鉴定") {
		t.Fatalf("背包菜单查看物品详情内容异常: %s", bagInspectDesc)
	}

	// 点击下方背包网格第 1 格（背包 2 号位的木剑），放入上方锻造框
	bagClickPkt := protocol.NewPacket(protocol.OpUIForm)
	bagClickPkt.AddShort(2)
	bagClickPkt.AddInt(app.ForgeBagGridTable)
	bagClickPkt.AddInt(20)
	bagClickPkt.AddInt(int32(bagSword.InstanceID))
	bagClickPkt.AddInt(0)
	bagClickPkt.AddInt(0)
	bagClickPkt.AddInt(0)
	bagClickPkt.AddString("")
	bagClickPkt.AddInt(1)
	go session.Dispatch(bagClickPkt)
	uploadPkts := drainPackets(c2, 250*time.Millisecond)
	assertNoTeleportPackets("放入上方锻造框", uploadPkts)

	var upperBoxFilled bool
	for _, p := range uploadPkts {
		if p.OpCode == protocol.OpUITextInjector {
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			if int32(wid) == app.ForgeUpperSlotTable && strings.Contains(txt, "#1600150030@0@0@") {
				upperBoxFilled = true
			}
		}
	}
	if !upperBoxFilled {
		t.Fatalf("点击下方背包装备后上方锻造框未收到原位图标填充指令")
	}

	clickForgeBtn := func(btnID int32) []*protocol.Packet {
		pkt := protocol.NewPacket(protocol.OpUIForm)
		pkt.AddShort(2)
		pkt.AddInt(btnID)
		pkt.AddInt(0)
		go session.Dispatch(pkt)
		return drainPackets(c2, 250*time.Millisecond)
	}

	// 新购装备默认未鉴定，查询详情应展示资质未鉴定且名称无 *0/*5 前缀
	if bagSword.IsIdentified {
		t.Fatalf("新购买的装备默认应为未鉴定状态")
	}
	detailBeforePkt := protocol.NewPacket(protocol.OpItemDetail)
	detailBeforePkt.AddByte(1)
	detailBeforePkt.AddInt(int32(bagSword.InstanceID))
	go session.Dispatch(detailBeforePkt)
	detailBeforeResp := readNextFramedPacket(t, c2, time.Second)
	detailBeforeDesc, _ := detailBeforeResp.GetString(2)
	if strings.HasPrefix(detailBeforeDesc, "*") {
		t.Fatalf("物品信息第一行名称不应自带颜色前缀导致显示乱码: %s", detailBeforeDesc)
	}
	if !strings.Contains(detailBeforeDesc, "*9资质：*0未鉴定") {
		t.Fatalf("未鉴定装备详情应显示资质：未鉴定，实际: %s", detailBeforeDesc)
	}

	// 连续点击“提升品质”四次：凡品(5) -> 良品(6) -> 上品(7) -> 精品(8) -> 仙品(9)
	expectedDigits := []int32{6, 7, 8, 9}
	for _, wantDigit := range expectedDigits {
		pkts := clickForgeBtn(app.ForgeBtnQuality)
		assertNoTeleportPackets("提升品质", pkts)
		var sawDigit bool
		for _, p := range pkts {
			if p.OpCode == protocol.OpInventorySync {
				protoVal, _ := p.GetInteger(10)
				if (int32(protoVal)/10000)%10 == wantDigit {
					sawDigit = true
				}
			}
		}
		if !sawDigit {
			t.Fatalf("提升品质后客户端道具编号万位边框编码未变更为 %d", wantDigit)
		}
	}

	// 点击“升级”一次：应将 1 级木剑升级为 10 级铁剑（而非增加强化+1）
	lvlUpPkts := clickForgeBtn(app.ForgeBtnEnhance)
	assertNoTeleportPackets("升级", lvlUpPkts)
	var sawLevel10Sync bool
	for _, p := range lvlUpPkts {
		if p.OpCode == protocol.OpInventorySync {
			identVal, _ := p.GetInteger(7)
			reqLvl, _ := p.GetInteger(9)
			nameVal, _ := p.GetString(11)
			lvlByte, _ := p.GetInteger(14)
			if int16(reqLvl) == 10 && nameVal == "铁剑" && lvlByte == 10 && identVal == 0 {
				sawLevel10Sync = true
			}
		}
	}
	if !sawLevel10Sync {
		t.Fatalf("点击升级后未同步新的 10 级铁剑装备数据（含未鉴定状态与等级字节）")
	}

	// 开启凹槽后再点击“鉴定”一次：同步包应发送已鉴定标记 1 且等级字节保持 10（不会被凹槽数覆盖）
	_ = clickForgeBtn(app.ForgeBtnSocket)
	appraisePkts := clickForgeBtn(app.ForgeBtnAppraise)
	assertNoTeleportPackets("鉴定", appraisePkts)
	var sawIdentifiedSync bool
	for _, p := range appraisePkts {
		if p.OpCode == protocol.OpInventorySync {
			identVal, _ := p.GetInteger(7)
			lvlByte, _ := p.GetInteger(14)
			if identVal == 1 && lvlByte == 10 {
				sawIdentifiedSync = true
			}
		}
	}
	if !sawIdentifiedSync {
		t.Fatalf("点击鉴定后同步包未携带已鉴定标记或等级字节被凹槽数覆盖")
	}

	// 对已鉴定装备再次点击“鉴定”，应被直接拦截且不扣除银两，原有资质保持不变
	silverBeforeReAppraise := player.Wealth.SilverCoins
	var qualsSnapshot []config.QualificationEntry
	if it, _, ok := player.FindBagItem(bagSword.InstanceID); ok && it != nil {
		qualsSnapshot = append(qualsSnapshot, it.Qualifications...)
	}
	reAppraisePkts := clickForgeBtn(app.ForgeBtnAppraise)
	if player.Wealth.SilverCoins != silverBeforeReAppraise {
		t.Fatalf("重复鉴定已鉴定装备不应扣除银两: before=%d after=%d", silverBeforeReAppraise, player.Wealth.SilverCoins)
	}
	var sawReAppraiseReject bool
	for _, p := range reAppraisePkts {
		if p.OpCode == protocol.OpSystemNotice {
			if msg, _ := p.GetString(2); strings.Contains(msg, "已经鉴定过，无法重复鉴定") {
				sawReAppraiseReject = true
			}
		}
	}
	if !sawReAppraiseReject {
		t.Fatalf("重复鉴定已鉴定装备未下发拒绝提示")
	}
	if it, _, ok := player.FindBagItem(bagSword.InstanceID); ok && it != nil {
		if len(it.Qualifications) != len(qualsSnapshot) {
			t.Fatalf("重复鉴定被拒后资质条数发生改变")
		}
		for idx := range qualsSnapshot {
			if it.Qualifications[idx] != qualsSnapshot[idx] {
				t.Fatalf("重复鉴定被拒后资质内容发生改变: before=%+v after=%+v", qualsSnapshot, it.Qualifications)
			}
		}
	}

	// 验证最终留在背包中的装备数据
	var forgedItem *app.Item
	for _, it := range player.Bag.Slots {
		if it != nil && it.InstanceID == bagSword.InstanceID {
			forgedItem = it
			break
		}
	}
	if forgedItem == nil {
		t.Fatalf("锻造后的装备未留在随身背包中")
	}
	if forgedItem.Quality != config.QualityImmortal || forgedItem.EnhanceLevel != 0 || forgedItem.TemplateID != 1601050030 || forgedItem.RequiredLevel != 10 {
		t.Fatalf("锻造终态不符合预期: Template=%d ReqLevel=%d Quality=%d Enhance=%d", forgedItem.TemplateID, forgedItem.RequiredLevel, forgedItem.Quality, forgedItem.EnhanceLevel)
	}
	if !forgedItem.IsIdentified || len(forgedItem.Qualifications) != 2 {
		t.Fatalf("仙品装备鉴定后状态或资质条数异常: identified=%v quals=%+v", forgedItem.IsIdentified, forgedItem.Qualifications)
	}
	for _, q := range forgedItem.Qualifications {
		if q.Percent < 9 || q.Percent > 20 {
			t.Fatalf("仙品装备鉴定资质超出 9%%~20%% 范围: %+v", q)
		}
		if q.TierName == config.QualTierFine {
			t.Fatalf("仙品装备鉴定不应出现最低档精良资质: %+v", q)
		}
		if q.TierName != forgedItem.Qualifications[0].TierName {
			t.Fatalf("同一件装备各属性资质档位必须完全一致，禁止混杂: %+v", forgedItem.Qualifications)
		}
	}

	detailAfterPkt := protocol.NewPacket(protocol.OpItemDetail)
	detailAfterPkt.AddByte(1)
	detailAfterPkt.AddInt(int32(forgedItem.InstanceID))
	go session.Dispatch(detailAfterPkt)
	detailAfterResp := readNextFramedPacket(t, c2, time.Second)
	detailAfterDesc, _ := detailAfterResp.GetString(2)
	if !strings.Contains(detailAfterDesc, "*9等级：*010") {
		t.Fatalf("升级后装备信息等级未变更为 10 级: %s", detailAfterDesc)
	}
	if !strings.Contains(detailAfterDesc, "*9资质：*6攻击 ") || strings.Contains(detailAfterDesc, "未鉴定") {
		t.Fatalf("鉴定后装备详情未正确展示黄色资质行: %s", detailAfterDesc)
	}

	// 点击底部“查看属性”按钮，应直接弹出当前放入锻造框装备的 OpItemDetail (1032) 详情窗口
	inspectBtnPkts := clickForgeBtn(app.ForgeBtnInspect)
	var btnInspectDesc string
	for _, p := range inspectBtnPkts {
		if p.OpCode == protocol.OpItemDetail {
			btnInspectDesc, _ = p.GetString(2)
		}
	}
	if !strings.Contains(btnInspectDesc, "铁剑") || !strings.Contains(btnInspectDesc, "*9等级：*010") || !strings.Contains(btnInspectDesc, "*9资质：*6攻击 ") {
		t.Fatalf("点击底部[查看属性]按钮未返回正确的装备详情: %s", btnInspectDesc)
	}

	// 点击底部“取下装备”按钮，上方放入框应清空为 "&"，装备依然留在背包中
	unloadPkts := clickForgeBtn(app.ForgeBtnUnload)
	var upperCleared bool
	for _, p := range unloadPkts {
		if p.OpCode == protocol.OpUITextInjector {
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			if int32(wid) == app.ForgeUpperSlotTable && txt == "&" {
				upperCleared = true
			}
		}
	}
	if !upperCleared {
		t.Fatalf("点击底部[取下装备]后上方放入框未清空")
	}

	// 扩容随身背包至最大 54 格并放入 54 号位装备，重开锻造界面应同步扩展为 54 格并正确点击高槽位装备
	player.Wealth.ImmortalCrystals = 1000
	for _, wantCap := range []int16{36, 45, 54} {
		if _, newCap, _, err := player.ExpandBagTab(app.BagTabMain); err != nil || newCap != wantCap {
			t.Fatalf("扩容随身背包至 %d 格失败: got=%d err=%v", wantCap, newCap, err)
		}
	}
	highSlotItem, err := app.NewEquipmentItemFromTemplate(1600150030, config.QualityGood)
	if err != nil {
		t.Fatalf("创建高槽位检验装备失败: %v", err)
	}
	player.Bag.Slots[54] = highSlotItem
	openCh := make(chan bool, 1)
	go func() {
		openCh <- session.OpenForgeWorkshop(nil)
	}()
	expandedOpenPkts := drainPackets(c2, 250*time.Millisecond)
	if !<-openCh {
		t.Fatalf("扩容后重开锻造面板失败")
	}
	var expandedGridTxt string
	for _, p := range expandedOpenPkts {
		if p.OpCode == protocol.OpUITextInjector {
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			if int32(wid) == app.ForgeBagGridTable {
				expandedGridTxt = txt
			}
		}
	}
	expandedCells := strings.Split(expandedGridTxt, "_@")
	if len(expandedCells) != 54 || !strings.HasPrefix(expandedCells[53], fmt.Sprintf("#%d@0@1@", config.ClientPrototypeID(1600150030, config.QualityGood))) {
		t.Fatalf("扩容至 54 格后锻造背包网格未能同步扩展或展示第 54 格装备: len=%d last=%q", len(expandedCells), expandedCells[len(expandedCells)-1])
	}
	highInspectPkt := protocol.NewPacket(protocol.OpUIForm)
	highInspectPkt.AddShort(2)
	highInspectPkt.AddInt(app.ForgeBagGridTable)
	highInspectPkt.AddInt(1)
	highInspectPkt.AddInt(int32(highSlotItem.InstanceID))
	highInspectPkt.AddInt(0)
	highInspectPkt.AddInt(0)
	highInspectPkt.AddInt(2)
	highInspectPkt.AddString("")
	highInspectPkt.AddInt(53)
	go session.Dispatch(highInspectPkt)
	highInspectResp := readNextFramedPacket(t, c2, time.Second)
	if highInspectResp.OpCode != protocol.OpItemDetail {
		t.Fatalf("第 54 格装备查看属性未返回 OpItemDetail (1032)，实际: %d", highInspectResp.OpCode)
	}

	player.RecalculateStats()
	if err := session.SavePlayer(); err != nil {
		t.Fatalf("保存锻造角色状态至 SQLite 失败: %v", err)
	}

	rec, err := store.GetCharacter(player.CharID)
	if err != nil || rec == nil {
		t.Fatalf("从数据库读取角色失败: %v", err)
	}
	reloaded, err := app.NewPlayerFromRecord(rec)
	if err != nil {
		t.Fatalf("还原角色对象失败: %v", err)
	}

	restoredItem, inEquip, _, found := reloaded.FindItem(forgedItem.InstanceID)
	if !found || inEquip || restoredItem == nil {
		t.Fatalf("还原后的锻造装备未在背包中找到")
	}
	if restoredItem.TemplateID != 1601050030 || restoredItem.Quality != config.QualityImmortal || restoredItem.EnhanceLevel != 0 || !restoredItem.IsIdentified || len(restoredItem.Qualifications) != 2 {
		t.Fatalf("SQLite 往返后锻造或鉴定属性丢失: Template=%d Quality=%d Enhance=%d Identified=%v Quals=%+v", restoredItem.TemplateID, restoredItem.Quality, restoredItem.EnhanceLevel, restoredItem.IsIdentified, restoredItem.Qualifications)
	}

	// 验证异常存档保护：若已穿戴装备需求等级高于角色当前等级，读档时自动退回背包
	overItem, err := app.NewEquipmentItemFromTemplate(1602050030, config.QualityImmortal)
	if err != nil {
		t.Fatalf("构建 20 级检验武器失败: %v", err)
	}
	reloaded.Level = 10
	reloaded.EquipItem(overItem)
	overSaveRec, err := reloaded.ToRecord()
	if err != nil {
		t.Fatalf("序列化越级存档失败: %v", err)
	}
	if err := store.SaveCharacter(overSaveRec); err != nil {
		t.Fatalf("写入越级存档失败: %v", err)
	}
	overRec, _ := store.GetCharacter(reloaded.CharID)
	safePlayer, err := app.NewPlayerFromRecord(overRec)
	if err != nil {
		t.Fatalf("恢复越级存档失败: %v", err)
	}
	if _, _, stillEquipped := safePlayer.FindEquippedItem(overItem.InstanceID); stillEquipped {
		t.Fatalf("越级已穿戴装备在读档保护后不应继续留在装备栏")
	}
	if _, _, returnedToBag := safePlayer.FindBagItem(overItem.InstanceID); !returnedToBag {
		t.Fatalf("越级已穿戴装备 %d 读档后应自动退回背包", overItem.InstanceID)
	}
}

// TestAppraisalQualificationProbabilitiesAndStats 验证各品质鉴定资质概率分布、数值区间及穿戴属性加成
func TestAppraisalQualificationProbabilitiesAndStats(t *testing.T) {
	const samples = 10000

	checkDist := func(quality int8, wantFine, wantGood, wantEx, wantPerf float64) {
		t.Helper()
		counts := make(map[string]int)
		for i := 0; i < samples; i++ {
			tier, pct := config.RollSingleQualification(quality)
			counts[tier]++
			switch tier {
			case config.QualTierPerfect:
				if pct < 17 || pct > 20 {
					t.Fatalf("品质 %d 完美资质百分比异常: %d", quality, pct)
				}
			case config.QualTierExcellent:
				if pct < 13 || pct > 16 {
					t.Fatalf("品质 %d 卓越资质百分比异常: %d", quality, pct)
				}
			case config.QualTierGood:
				if pct < 9 || pct > 12 {
					t.Fatalf("品质 %d 优质资质百分比异常: %d", quality, pct)
				}
			case config.QualTierFine:
				if pct < 5 || pct > 8 {
					t.Fatalf("品质 %d 精良资质百分比异常: %d", quality, pct)
				}
			default:
				t.Fatalf("未知资质档位: %s", tier)
			}
		}

		assertRate := func(tier string, want float64) {
			got := float64(counts[tier]) / float64(samples)
			if want == 0 && counts[tier] != 0 {
				t.Fatalf("品质 %d 不应出现 %s 资质，实际出现 %d 次", quality, tier, counts[tier])
			}
			if want > 0 && (got < want-0.025 || got > want+0.025) {
				t.Fatalf("品质 %d 的 %s 资质概率偏移过大: got=%.4f want=%.4f", quality, tier, got, want)
			}
		}
		assertRate(config.QualTierFine, wantFine)
		assertRate(config.QualTierGood, wantGood)
		assertRate(config.QualTierExcellent, wantEx)
		assertRate(config.QualTierPerfect, wantPerf)
	}

	checkDist(config.QualityImmortal, 0.00, 0.25, 0.70, 0.05)
	checkDist(config.QualityExquisite, 0.25, 0.70, 0.05, 0.00)
	checkDist(config.QualityFine, 0.50, 0.50, 0.00, 0.00)
	checkDist(config.QualityGood, 0.50, 0.50, 0.00, 0.00)
	checkDist(config.QualityCommon, 0.50, 0.50, 0.00, 0.00)

	// 验证资质百分比生效于穿戴总属性：20级仙品吴越剑基础攻击 163，18% 完美资质应变为 163 + 29 = 192
	item, err := app.NewEquipmentItemFromTemplate(1602050030, config.QualityImmortal)
	if err != nil {
		t.Fatalf("实例化测试装备失败: %v", err)
	}
	if item.IsIdentified {
		t.Fatalf("新建装备默认应为未鉴定状态")
	}
	baseStats := item.GetTotalStats()
	if baseStats.PhysAtk != 163 {
		t.Fatalf("未鉴定基础物理攻击异常: got=%d want=163", baseStats.PhysAtk)
	}

	item.IsIdentified = true
	item.Qualifications = []config.QualificationEntry{
		{StatKey: "phys_atk", StatName: "攻击", TierName: config.QualTierPerfect, Percent: 18},
		{StatKey: "hit", StatName: "命中", TierName: config.QualTierPerfect, Percent: 17},
	}
	boosted := item.GetTotalStats()
	if boosted.PhysAtk != 192 || boosted.Hit != 34 {
		t.Fatalf("资质加成计算异常: got Atk=%d Hit=%d want Atk=192 Hit=34", boosted.PhysAtk, boosted.Hit)
	}

	// 验证多属性装备单次鉴定时所有属性的资质档位完全统一（绝不出现卓越与优质混杂）
	ringTpl, ok := config.GetEquipmentTemplate(900150020)
	if !ok || ringTpl == nil {
		t.Fatalf("未找到 1 级铜戒模板 (900150020)")
	}
	for _, qTier := range []int8{config.QualityCommon, config.QualityFine, config.QualityExquisite, config.QualityImmortal} {
		for round := 0; round < 300; round++ {
			quals := ringTpl.RollQualifications(qTier)
			if len(quals) != 3 {
				t.Fatalf("多属性铜戒鉴定条目数异常: got=%d want=3", len(quals))
			}
			sharedTier := quals[0].TierName
			for _, q := range quals {
				if q.TierName != sharedTier {
					t.Fatalf("单次鉴定出现混合资质档位 (quality=%d round=%d): %+v", qTier, round, quals)
				}
			}
		}
	}
}

// TestPersistenceClearsLegacyEquipmentEnhancements 验证读档还原角色时自动清除历史装备强化等级并重算基础属性
func TestPersistenceClearsLegacyEquipmentEnhancements(t *testing.T) {
	c1, _ := net.Pipe()
	defer c1.Close()

	tempDB := filepath.Join(t.TempDir(), "legacy_enhance_clear.db")
	store, err := storage.OpenSQLite(tempDB)
	if err != nil {
		t.Fatalf("初始化临时数据库失败: %v", err)
	}
	defer store.Close()

	acc, err := store.CreateAccount("legacy_enhance_tester", "pass123")
	if err != nil {
		t.Fatalf("创建测试账号失败: %v", err)
	}

	player := app.NewPlayer(c1, acc.AccountID, 0, 73001, "清强测试号", 41, 1, 1001)
	player.Level = 30
	player.MapID = tw_map.ChanganMapID

	equipSword, err := app.NewEquipmentItemFromTemplate(1602050030, config.QualityImmortal)
	if err != nil {
		t.Fatalf("创建测试武器失败: %v", err)
	}
	equipTpl, _ := config.GetEquipmentTemplate(1602050030)
	equipSword.EnhanceLevel = 5
	equipSword.Stats.PhysAtk = equipTpl.ComputeStats(config.QualityImmortal, 5).PhysAtk
	equipSword.CalculateScore()
	player.EquipItem(equipSword)

	bagSword, err := app.NewEquipmentItemFromTemplate(1601050030, config.QualityGood)
	if err != nil {
		t.Fatalf("创建背包测试武器失败: %v", err)
	}
	bagTpl, _ := config.GetEquipmentTemplate(1601050030)
	bagSword.EnhanceLevel = 3
	bagSword.Stats.PhysAtk = bagTpl.ComputeStats(config.QualityGood, 3).PhysAtk
	bagSword.CalculateScore()
	if _, err := player.AddBagItem(bagSword); err != nil {
		t.Fatalf("放入背包测试武器失败: %v", err)
	}

	storageSword, err := app.NewEquipmentItemFromTemplate(1601050030, config.QualityCommon)
	if err != nil {
		t.Fatalf("创建仓库测试武器失败: %v", err)
	}
	storageSword.EnhanceLevel = 2
	storageSword.Stats.PhysAtk = bagTpl.ComputeStats(config.QualityCommon, 2).PhysAtk
	storageSword.CalculateScore()
	player.Storage.Slots[1] = storageSword

	initRec, err := player.ToRecord()
	if err != nil {
		t.Fatalf("序列化含历史强化数据的角色记录失败: %v", err)
	}
	createdRec, err := store.CreateCharacter(acc.AccountID, 0, initRec)
	if err != nil {
		t.Fatalf("写入测试角色记录失败: %v", err)
	}
	loadedRec, err := store.GetCharacter(createdRec.CharID)
	if err != nil || loadedRec == nil {
		t.Fatalf("读取角色记录失败: %v", err)
	}

	reloaded, err := app.NewPlayerFromRecord(loadedRec)
	if err != nil {
		t.Fatalf("读档还原角色失败: %v", err)
	}

	restoredEquip, _, foundEquip := reloaded.FindEquippedItem(equipSword.InstanceID)
	if !foundEquip || restoredEquip == nil {
		t.Fatalf("还原后的已穿戴武器丢失")
	}
	baseEquipStats := equipTpl.ComputeStats(config.QualityImmortal, 0)
	if restoredEquip.EnhanceLevel != 0 || restoredEquip.Stats.PhysAtk != baseEquipStats.PhysAtk {
		t.Fatalf("已穿戴武器历史强化未清除: enhance=%d atk=%d wantAtk=%d",
			restoredEquip.EnhanceLevel, restoredEquip.Stats.PhysAtk, baseEquipStats.PhysAtk)
	}

	restoredBag, _, foundBag := reloaded.FindBagItem(bagSword.InstanceID)
	if !foundBag || restoredBag == nil {
		t.Fatalf("还原后的背包武器丢失")
	}
	baseBagStats := bagTpl.ComputeStats(config.QualityGood, 0)
	if restoredBag.EnhanceLevel != 0 || restoredBag.Stats.PhysAtk != baseBagStats.PhysAtk {
		t.Fatalf("背包武器历史强化未清除: enhance=%d atk=%d wantAtk=%d",
			restoredBag.EnhanceLevel, restoredBag.Stats.PhysAtk, baseBagStats.PhysAtk)
	}

	restoredStorage := reloaded.Storage.Slots[1]
	if restoredStorage == nil || restoredStorage.InstanceID != storageSword.InstanceID {
		t.Fatalf("还原后的仓库武器丢失")
	}
	baseStorageStats := bagTpl.ComputeStats(config.QualityCommon, 0)
	if restoredStorage.EnhanceLevel != 0 || restoredStorage.Stats.PhysAtk != baseStorageStats.PhysAtk {
		t.Fatalf("仓库武器历史强化未清除: enhance=%d atk=%d wantAtk=%d",
			restoredStorage.EnhanceLevel, restoredStorage.Stats.PhysAtk, baseStorageStats.PhysAtk)
	}
}
