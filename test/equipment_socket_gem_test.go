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
)

func drainSocketTestPackets(conn net.Conn, wait time.Duration) []*protocol.Packet {
	var pkts []*protocol.Packet
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		_ = conn.SetReadDeadline(time.Now().Add(40 * time.Millisecond))
		pkt, err := protocol.ReadFrame(conn)
		if err != nil {
			continue
		}
		pkts = append(pkts, pkt)
	}
	return pkts
}

func readSocketTestFrame(t *testing.T, conn net.Conn, timeout time.Duration) *protocol.Packet {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	pkt, err := protocol.ReadFrame(conn)
	if err != nil {
		t.Fatalf("读取客户端协议包失败: %v", err)
	}
	return pkt
}

// TestGemCatalogIconIDAndShopPurchase 验证五等灵石的客户端 5211616 图标帧映射、商店上架购买、叠加同步及详情查询
func TestGemCatalogIconIDAndShopPurchase(t *testing.T) {
	expectedSpecs := []struct {
		id       int32
		name     string
		statKey  string
		statName string
		value    int32
	}{
		{id: config.GemSpeedLevel5ID, name: "五等速度石", statKey: "speed", statName: "速度", value: 5},
		{id: config.GemPhysAtkLevel5ID, name: "五等攻击石", statKey: "phys_atk", statName: "攻击", value: 10},
		{id: config.GemMagAtkLevel5ID, name: "五等法攻石", statKey: "mag_atk", statName: "法攻", value: 10},
		{id: config.GemMaxHPLevel5ID, name: "五等生命石", statKey: "max_hp", statName: "生命", value: 20},
	}

	allGems := config.AllGemTemplates()
	if len(allGems) != len(expectedSpecs) {
		t.Fatalf("灵石静态配置数量异常: got=%d want=%d", len(allGems), len(expectedSpecs))
	}

	for _, exp := range expectedSpecs {
		tpl, ok := config.GetGemTemplate(exp.id)
		if !ok || tpl == nil {
			t.Fatalf("未找到灵石模板 %d (%s)", exp.id, exp.name)
		}
		if tpl.Name != exp.name || tpl.Level != 5 || tpl.StatKey != exp.statKey || tpl.StatName != exp.statName || tpl.Value != exp.value {
			t.Fatalf("灵石模板 %d 属性不符: got=%+v want=%+v", exp.id, tpl, exp)
		}
		// 校验客户端 ba.a((byte)2, protoID) 宝石范围与 5211616.png 第 5 帧图标映射
		uid := uint32(tpl.TemplateID)
		if uid < 2303000000 || uid > 2305999999 {
			t.Fatalf("灵石模板 %d (uint32=%d) 超出客户端原生宝石区间 2303000000..2305999999", tpl.TemplateID, uid)
		}
		gemLevel := (uid % 100000) / 10000
		sheetID := 5000000 + ((uid%10000)/100)*10000 + 1616
		frameIdx := uid % 100
		if gemLevel != 5 || sheetID != 5211616 || frameIdx != 5 {
			t.Fatalf("灵石模板 %d 映射异常: level=%d sheet=%d frame=%d (want 5 / 5211616 / 5)", tpl.TemplateID, gemLevel, sheetID, frameIdx)
		}
	}

	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	player := app.NewPlayer(c1, 8801, 0, 88101, "买石侠客", 41, 1, 100411)
	player.MapID = tw_map.ChanganMapID
	player.Wealth.SilverCoins = 100000
	player.Wealth.ImmortalCrystals = 1000

	sess := app.NewGameSession(c1)
	sess.SetPlayerForTest(player)
	sess.SetStageForTest(app.StageInWorld)

	// 验证 NPC 70012（银两杂货行）购买五等速度石与叠加同步及 0x80 叠堆标记
	go func() {
		_ = npc.DispatchPurchase(sess, 70012, config.GemSpeedLevel5ID, 2)
	}()
	silverBuyPkts := drainSocketTestPackets(c2, 200*time.Millisecond)
	if player.Wealth.SilverCoins != 90000 {
		t.Fatalf("银两商店购买两颗五等速度石扣费异常: got=%d want=90000", player.Wealth.SilverCoins)
	}

	var syncedGemPkt *protocol.Packet
	for _, p := range silverBuyPkts {
		if p.OpCode == protocol.OpInventorySync {
			syncedGemPkt = p
			break
		}
	}
	if syncedGemPkt == nil {
		t.Fatalf("购买灵石后未下发 OpInventorySync (1008) 物品同步包")
	}
	syncCount, _ := syncedGemPkt.GetInteger(3)
	syncProto, _ := syncedGemPkt.GetInteger(10)
	syncMonopoly, _ := syncedGemPkt.GetInteger(12)
	syncSockets, _ := syncedGemPkt.GetInteger(14)
	syncReqPro, _ := syncedGemPkt.GetInteger(16)
	if syncCount != 2 || syncProto != int64(config.GemSpeedLevel5ID) || syncMonopoly != 0x80 || syncSockets != 0 || syncReqPro != 0 {
		t.Fatalf("灵石背包同步包字段异常: count=%d proto=%d ucMonopoly=%d sockets=%d reqPro=%d", syncCount, syncProto, syncMonopoly, syncSockets, syncReqPro)
	}

	// 验证 NPC 70026（仙晶商店）同样可购买全部 4 种五等灵石
	go func() {
		_ = npc.DispatchPurchase(sess, 70026, config.GemPhysAtkLevel5ID, 1)
		_ = npc.DispatchPurchase(sess, 70026, config.GemMagAtkLevel5ID, 1)
		_ = npc.DispatchPurchase(sess, 70026, config.GemMaxHPLevel5ID, 1)
	}()
	_ = drainSocketTestPackets(c2, 250*time.Millisecond)
	if player.Wealth.ImmortalCrystals != 850 {
		t.Fatalf("仙晶商店购买三颗五等灵石扣费异常: got=%d want=850", player.Wealth.ImmortalCrystals)
	}

	// 验证 NPC 70026（OpMallPacket 1508 SubCmd 3）一次性批量购买 6 件装备可全部入包并独立同步
	mallBuyReq := protocol.NewPacket(protocol.OpMallPacket)
	mallBuyReq.AddByte(3)
	mallBuyReq.AddByte(1)
	mallBuyReq.AddInt(1600090030)
	mallBuyReq.AddInt(6)
	mallBuyReq.AddByte(0)
	go sess.Dispatch(mallBuyReq)
	mallBuyPkts := drainSocketTestPackets(c2, 250*time.Millisecond)
	if player.Wealth.ImmortalCrystals != 550 {
		t.Fatalf("仙晶批量购买 6 把桃木剑扣费异常: got=%d want=550", player.Wealth.ImmortalCrystals)
	}

	mallEquipSyncs := 0
	var sawMallQtyNotice bool
	mallInstIDs := make(map[int64]bool)
	for _, p := range mallBuyPkts {
		if p.OpCode == protocol.OpInventorySync {
			if pID, _ := p.GetInteger(10); int32(pID) == 1600090030 {
				mallEquipSyncs++
				instID, _ := p.GetInteger(1)
				ucMonopoly, _ := p.GetInteger(12)
				if ucMonopoly != 0 {
					t.Fatalf("装备物品 ucMonopoly 标记应为 0，实际: %d", ucMonopoly)
				}
				mallInstIDs[instID] = true
			}
		} else if p.OpCode == protocol.OpSystemNotice {
			if msg, _ := p.GetString(2); strings.Contains(msg, "【桃木剑】x6") {
				sawMallQtyNotice = true
			}
		}
	}
	if mallEquipSyncs != 6 || len(mallInstIDs) != 6 || !sawMallQtyNotice {
		t.Fatalf("仙晶批量购买 6 件装备同步或提示异常: syncs=%d uniqueIDs=%d notice=%v", mallEquipSyncs, len(mallInstIDs), sawMallQtyNotice)
	}

	// 验证 NPC 70032（OpShopPacket 1033 Action 1）一次性批量购买 6 件装备同样全部入包
	player.MapID = tw_map.ChanganMapID
	player.X = 35
	player.Y = 52
	shopBuyReq := protocol.NewPacket(protocol.OpShopPacket)
	shopBuyReq.AddInt(70032)
	shopBuyReq.AddByte(1)
	shopBuyReq.AddByte(0)
	shopBuyReq.AddInt(0)
	shopBuyReq.AddShort(1)
	shopBuyReq.AddInt(1600150030)
	shopBuyReq.AddInt(6)
	shopBuyReq.AddString("")
	go sess.Dispatch(shopBuyReq)
	shopBuyPkts := drainSocketTestPackets(c2, 250*time.Millisecond)
	if player.Wealth.SilverCoins != 88800 {
		t.Fatalf("银两批量购买 6 把木剑扣费异常: got=%d want=88800", player.Wealth.SilverCoins)
	}

	shopEquipCount := 0
	for _, it := range player.Bag.Slots {
		if it != nil && it.TemplateID == 1600150030 {
			shopEquipCount++
		}
	}
	var sawShopQtyNotice bool
	for _, p := range shopBuyPkts {
		if p.OpCode == protocol.OpSystemNotice {
			if msg, _ := p.GetString(2); strings.Contains(msg, "【木剑】x6") {
				sawShopQtyNotice = true
			}
		}
	}
	if shopEquipCount != 6 || !sawShopQtyNotice {
		t.Fatalf("银两批量购买 6 件装备入包数量或提示异常: count=%d notice=%v", shopEquipCount, sawShopQtyNotice)
	}

	// 验证商店未购买状态下通过 OpItemDetail (1032) 查询灵石模板详情
	shopDetailReq := protocol.NewPacket(protocol.OpItemDetail)
	shopDetailReq.AddByte(0)
	shopDetailReq.AddInt(config.GemMaxHPLevel5ID)
	go sess.Dispatch(shopDetailReq)
	shopDetailResp := readSocketTestFrame(t, c2, time.Second)
	if shopDetailResp.OpCode != protocol.OpItemDetail {
		t.Fatalf("查询商店灵石详情返回操作码异常: %d", shopDetailResp.OpCode)
	}
	detailProto, _ := shopDetailResp.GetInteger(1)
	detailDesc, _ := shopDetailResp.GetString(2)
	if detailProto != int64(config.GemMaxHPLevel5ID) || !strings.Contains(detailDesc, "五等生命石") || !strings.Contains(detailDesc, "生命 +20") {
		t.Fatalf("灵石详情内容异常: proto=%d desc=%s", detailProto, detailDesc)
	}
}

// TestForgeSocketOpeningUpToSixAndGemInlayFlow 验证天工铸造师开启最多 6 个凹槽、镶嵌四类五等灵石、属性累加及持久化还原
func TestForgeSocketOpeningUpToSixAndGemInlayFlow(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	tempDB := filepath.Join(t.TempDir(), "socket_gem_persist.db")
	store, err := storage.OpenSQLite(tempDB)
	if err != nil {
		t.Fatalf("初始化临时数据库失败: %v", err)
	}
	defer store.Close()

	acc, err := store.CreateAccount("socket_tester", "pass123")
	if err != nil {
		t.Fatalf("创建测试账号失败: %v", err)
	}

	player := app.NewPlayer(c1, acc.AccountID, 0, 89001, "天工巧匠", 41, 1, 100411)
	player.Level = 50
	player.MapID = tw_map.ChanganMapID
	player.Wealth.SilverCoins = 100000

	initRec, err := player.ToRecord()
	if err != nil {
		t.Fatalf("序列化初始角色存档失败: %v", err)
	}
	createdRec, err := store.CreateCharacter(acc.AccountID, 0, initRec)
	if err != nil {
		t.Fatalf("写入初始角色存档失败: %v", err)
	}
	player.CharID = createdRec.CharID
	player.Revision = createdRec.Revision

	prevStore := app.GlobalStore
	app.GlobalStore = store
	defer func() { app.GlobalStore = prevStore }()

	// 先构建一把无凹槽、已鉴定的 1 级凡品木剑作为基线武器
	if err := player.AddBagGear(npc.EquippedItemInfo{TemplateID: 1600150030, Name: "木剑", Slot: 13}); err != nil {
		t.Fatalf("派发测试武器失败: %v", err)
	}
	sword := player.Bag.Slots[1]
	if sword == nil {
		t.Fatalf("未在背包 1 号位找到测试武器")
	}
	sword.CalculateScore()

	// 计算未镶嵌基线战力属性
	baseSwordStats := sword.GetTotalStats()
	if err := player.AddBagConsumable(config.GemSpeedLevel5ID, "五等速度石", 2, ""); err != nil {
		t.Fatalf("添加五等速度石失败: %v", err)
	}
	if err := player.AddBagConsumable(config.GemPhysAtkLevel5ID, "五等攻击石", 2, ""); err != nil {
		t.Fatalf("添加五等攻击石失败: %v", err)
	}
	if err := player.AddBagConsumable(config.GemMagAtkLevel5ID, "五等法攻石", 1, ""); err != nil {
		t.Fatalf("添加五等法攻石失败: %v", err)
	}
	if err := player.AddBagConsumable(config.GemMaxHPLevel5ID, "五等生命石", 2, ""); err != nil {
		t.Fatalf("添加五等生命石失败: %v", err)
	}

	speedGem := player.Bag.Slots[2]
	physGem := player.Bag.Slots[3]
	magGem := player.Bag.Slots[4]
	hpGem := player.Bag.Slots[5]

	sess := app.NewGameSession(c1)
	sess.SetPlayerForTest(player)
	sess.SetStageForTest(app.StageInWorld)
	app.OnlinePlayers.RegisterSession(acc.AccountID, sess, player)
	defer app.OnlinePlayers.UnregisterSession(acc.AccountID, sess, player)

	// 点击长安天工铸造师 (NPC 70038) 打开 Form 188
	go func() {
		_ = npc.DispatchClick(sess, 70038, 1)
	}()
	openPkts := drainSocketTestPackets(c2, 300*time.Millisecond)
	var sawGemBox bool
	for _, p := range openPkts {
		if p.OpCode == protocol.OpUITextInjector {
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			if int32(wid) == app.ForgeGemSlotTable && txt == "&" {
				sawGemBox = true
			}
		}
	}
	if !sawGemBox {
		t.Fatalf("打开天工锻造面板后未初始化灵石槽位 188007")
	}

	clickForgeBagItem := func(cellIdx int, instID int64) []*protocol.Packet {
		pkt := protocol.NewPacket(protocol.OpUIForm)
		pkt.AddShort(2)
		pkt.AddInt(app.ForgeBagGridTable)
		pkt.AddInt(20)
		pkt.AddInt(int32(instID))
		pkt.AddInt(0)
		pkt.AddInt(0)
		pkt.AddInt(0)
		pkt.AddString("")
		pkt.AddInt(int32(cellIdx))
		go sess.Dispatch(pkt)
		return drainSocketTestPackets(c2, 180*time.Millisecond)
	}

	clickForgeBtn := func(btnID int32) []*protocol.Packet {
		pkt := protocol.NewPacket(protocol.OpUIForm)
		pkt.AddShort(2)
		pkt.AddInt(btnID)
		pkt.AddInt(0)
		go sess.Dispatch(pkt)
		return drainSocketTestPackets(c2, 180*time.Millisecond)
	}

	// 将木剑放入上方装备槽
	putSwordPkts := clickForgeBagItem(0, sword.InstanceID)
	var upperFilled bool
	for _, p := range putSwordPkts {
		if p.OpCode == protocol.OpUITextInjector {
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			if int32(wid) == app.ForgeUpperSlotTable && strings.Contains(txt, "#1600150030@0@0@") {
				upperFilled = true
			}
		}
	}
	if !upperFilled {
		t.Fatalf("放入背包装备后未填充 ForgeUpperSlotTable")
	}

	// 连续点击开启凹槽按钮 6 次，第 7 次应被 6 孔上限拦截
	for i := int8(1); i <= config.MaxEquipmentSockets; i++ {
		clickForgeBtn(app.ForgeBtnSocket)
		if sword.SocketCount != i {
			t.Fatalf("第 %d 次开孔后凹槽数量异常: got=%d want=%d", i, sword.SocketCount, i)
		}
	}
	silverAfter6Sockets := player.Wealth.SilverCoins
	if silverAfter6Sockets != 100000-21000 {
		t.Fatalf("开启 6 个凹槽累计银两扣减异常: got=%d want=79000", silverAfter6Sockets)
	}

	seventhSocketPkts := clickForgeBtn(app.ForgeBtnSocket)
	if sword.SocketCount != 6 || player.Wealth.SilverCoins != silverAfter6Sockets {
		t.Fatalf("第 7 次开孔不应成功或扣费: sockets=%d silver=%d", sword.SocketCount, player.Wealth.SilverCoins)
	}
	var sawSocketCapNotice bool
	for _, p := range seventhSocketPkts {
		if p.OpCode == protocol.OpSystemNotice {
			msg, _ := p.GetString(2)
			if strings.Contains(msg, "已开启全部 6 个凹槽") {
				sawSocketCapNotice = true
			}
		}
	}
	if !sawSocketCapNotice {
		t.Fatalf("达到 6 凹槽上限后未下发上限提示")
	}

	// 依次选中四类五等灵石放入灵石槽并镶嵌满 6 个凹槽：2速度 + 2攻击 + 1法攻 + 1生命
	inlaySequence := []struct {
		cellIdx       int
		gem           *app.Item
		wantSlot      int8
		expectDeplete bool
	}{
		{cellIdx: 1, gem: speedGem, wantSlot: 1, expectDeplete: false},
		{cellIdx: 1, gem: speedGem, wantSlot: 2, expectDeplete: true},
		{cellIdx: 2, gem: physGem, wantSlot: 3, expectDeplete: false},
		{cellIdx: 2, gem: physGem, wantSlot: 4, expectDeplete: true},
		{cellIdx: 3, gem: magGem, wantSlot: 5, expectDeplete: true},
		{cellIdx: 4, gem: hpGem, wantSlot: 6, expectDeplete: false},
	}

	for _, step := range inlaySequence {
		putGemPkts := clickForgeBagItem(step.cellIdx, step.gem.InstanceID)
		var gemBoxFilled bool
		for _, p := range putGemPkts {
			if p.OpCode == protocol.OpUITextInjector {
				wid, _ := p.GetInteger(1)
				txt, _ := p.GetString(3)
				if int32(wid) == app.ForgeGemSlotTable && strings.Contains(txt, "#2303") {
					gemBoxFilled = true
				}
			}
		}
		if !gemBoxFilled {
			t.Fatalf("凹槽 %d 选择灵石 %s 后未填充 ForgeGemSlotTable", step.wantSlot, step.gem.Name)
		}

		inlayPkts := clickForgeBtn(app.ForgeBtnInlay)
		var sawDropSync, gemBoxCleared bool
		for _, p := range inlayPkts {
			if p.OpCode == protocol.OpInventoryAction {
				sc, _ := p.GetInteger(0)
				rmID, _ := p.GetInteger(1)
				if sc == 3 && rmID == int64(int32(step.gem.InstanceID)) {
					sawDropSync = true
				}
			}
			if p.OpCode == protocol.OpUITextInjector {
				wid, _ := p.GetInteger(1)
				txt, _ := p.GetString(3)
				if int32(wid) == app.ForgeGemSlotTable && txt == "&" {
					gemBoxCleared = true
				}
			}
		}
		if step.expectDeplete && (!sawDropSync || !gemBoxCleared) {
			t.Fatalf("灵石 %s 耗尽后应同步删除背包物品并清空灵石槽: drop=%v cleared=%v", step.gem.Name, sawDropSync, gemBoxCleared)
		}
		if !step.expectDeplete && (sawDropSync || gemBoxCleared) {
			t.Fatalf("灵石 %s 仍有剩余时不应清空灵石槽或发送删除包: drop=%v cleared=%v", step.gem.Name, sawDropSync, gemBoxCleared)
		}
	}

	// 第 7 次镶嵌（槽位已满）应拒绝，且剩余的 1 颗五等生命石不被消耗
	overflowInlayPkts := clickForgeBtn(app.ForgeBtnInlay)
	if len(sword.InlaidGems) != 6 || hpGem.Count != 1 {
		t.Fatalf("凹槽满后第 7 次镶嵌不应成功: gemCount=%d hpGemRemain=%d", len(sword.InlaidGems), hpGem.Count)
	}
	var sawFullNotice bool
	for _, p := range overflowInlayPkts {
		if p.OpCode == protocol.OpSystemNotice {
			msg, _ := p.GetString(2)
			if strings.Contains(msg, "全部镶嵌满") {
				sawFullNotice = true
			}
		}
	}
	if !sawFullNotice {
		t.Fatalf("6 个凹槽镶嵌满后未提示凹槽已满")
	}

	// 验证装备详情富文本（OpItemDetail）精确展示 6 个凹槽及对应五等灵石属性
	clickForgeBtn(app.ForgeBtnInspect)
	inspectReq := protocol.NewPacket(protocol.OpItemDetail)
	inspectReq.AddByte(0)
	inspectReq.AddInt(int32(sword.InstanceID))
	go sess.Dispatch(inspectReq)
	inspectResp := readSocketTestFrame(t, c2, time.Second)
	if inspectResp.OpCode != protocol.OpItemDetail {
		t.Fatalf("查询镶嵌武器详情未返回 OpItemDetail: %d", inspectResp.OpCode)
	}
	fullDesc, _ := inspectResp.GetString(2)
	for _, expectedLine := range []string{
		"*9凹槽：*0凹槽1：五等速度石",
		"*3速度 +5",
		"凹槽2：五等速度石",
		"凹槽3：五等攻击石",
		"*3攻击 +10",
		"凹槽4：五等攻击石",
		"凹槽5：五等法攻石",
		"*3法攻 +10",
		"凹槽6：五等生命石",
		"*3生命 +20",
	} {
		if !strings.Contains(fullDesc, expectedLine) {
			t.Fatalf("镶嵌装备详情缺少 %q，完整文本：%s", expectedLine, fullDesc)
		}
	}

	// 穿戴镶嵌后的武器，验证人物面板属性完整累加 6 颗灵石加成（速度+10、攻击+20、法攻+10、气血+20）
	basePlayerSpeed := player.TotalStats.Speed
	basePlayerPhysAtk := player.TotalStats.PhysAtk
	basePlayerMagAtk := player.TotalStats.MagAtk
	basePlayerMaxHP := player.TotalStats.MaxHP

	if _, _, err := player.EquipItemFromBag(sword.InstanceID); err != nil {
		t.Fatalf("穿戴 6 孔镶嵌武器失败: %v", err)
	}
	if got := player.TotalStats.Speed - basePlayerSpeed; got != baseSwordStats.Speed+10 {
		t.Fatalf("镶嵌后人物速度增量异常: got=%d want=%d", got, baseSwordStats.Speed+10)
	}
	if got := player.TotalStats.PhysAtk - basePlayerPhysAtk; got != baseSwordStats.PhysAtk+20 {
		t.Fatalf("镶嵌后人物物理攻击增量异常: got=%d want=%d", got, baseSwordStats.PhysAtk+20)
	}
	if got := player.TotalStats.MagAtk - basePlayerMagAtk; got != baseSwordStats.MagAtk+10 {
		t.Fatalf("镶嵌后人物法术攻击增量异常: got=%d want=%d", got, baseSwordStats.MagAtk+10)
	}
	if got := player.TotalStats.MaxHP - basePlayerMaxHP; got != baseSwordStats.MaxHP+20 {
		t.Fatalf("镶嵌后人物气血增量异常: got=%d want=%d", got, baseSwordStats.MaxHP+20)
	}

	// 验证存档落盘后重新加载，凹槽数与 6 颗镶嵌灵石完整保留
	saveRec, err := player.ToRecord()
	if err != nil {
		t.Fatalf("导出镶嵌后角色存档失败: %v", err)
	}
	if err := store.SaveCharacter(saveRec); err != nil {
		t.Fatalf("保存镶嵌后角色存档失败: %v", err)
	}
	loadedRec, err := store.GetCharacter(player.CharID)
	if err != nil {
		t.Fatalf("读取角色存档失败: %v", err)
	}
	reloadedPlayer, err := app.NewPlayerFromRecord(loadedRec)
	if err != nil {
		t.Fatalf("还原角色实体失败: %v", err)
	}
	reloadedSword := reloadedPlayer.Equipment.Slots[int16(app.EquipSlotWeapon)]
	if reloadedSword == nil || reloadedSword.SocketCount != 6 || len(reloadedSword.InlaidGems) != 6 {
		t.Fatalf("持久化还原后的武器凹槽或灵石丢失: %+v", reloadedSword)
	}
}

// TestNativeInventoryInlayAndExtractFlow 验证原生背包镶嵌面板（1009 SubCmd 73 / 71 / 155 / 74）与旧版灵石存档自动迁移
func TestNativeInventoryInlayAndExtractFlow(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	tempDB := filepath.Join(t.TempDir(), "native_inlay_flow.db")
	store, err := storage.OpenSQLite(tempDB)
	if err != nil {
		t.Fatalf("初始化临时数据库失败: %v", err)
	}
	defer store.Close()

	acc, err := store.CreateAccount("native_inlay_tester", "pass123")
	if err != nil {
		t.Fatalf("创建测试账号失败: %v", err)
	}

	player := app.NewPlayer(c1, acc.AccountID, 0, 89501, "玉器镶师", 41, 1, 100411)
	player.Level = 50
	player.MapID = tw_map.ChanganMapID
	player.Wealth.SilverCoins = 100000

	initRec, err := player.ToRecord()
	if err != nil {
		t.Fatalf("序列化初始存档失败: %v", err)
	}
	createdRec, err := store.CreateCharacter(acc.AccountID, 0, initRec)
	if err != nil {
		t.Fatalf("写入初始存档失败: %v", err)
	}
	player.CharID = createdRec.CharID
	player.Revision = createdRec.Revision

	prevStore := app.GlobalStore
	app.GlobalStore = store
	defer func() { app.GlobalStore = prevStore }()

	if err := player.AddBagGear(npc.EquippedItemInfo{TemplateID: 1600150030, Name: "木剑", Slot: 13}); err != nil {
		t.Fatalf("派发测试木剑失败: %v", err)
	}
	sword := player.Bag.Slots[1]
	if sword == nil {
		t.Fatalf("未在背包找到测试木剑")
	}
	if err := player.AddBagConsumable(config.GemSpeedLevel5ID, "五等速度石", 1, ""); err != nil {
		t.Fatalf("添加五等速度石失败: %v", err)
	}
	if err := player.AddBagConsumable(config.GemMaxHPLevel5ID, "五等生命石", 2, ""); err != nil {
		t.Fatalf("添加五等生命石失败: %v", err)
	}
	speedGem := player.Bag.Slots[2]
	hpGem := player.Bag.Slots[3]

	sess := app.NewGameSession(c1)
	sess.SetPlayerForTest(player)
	sess.SetStageForTest(app.StageInWorld)
	app.OnlinePlayers.RegisterSession(acc.AccountID, sess, player)
	defer app.OnlinePlayers.UnregisterSession(acc.AccountID, sess, player)

	// 尚未开启凹槽时点击原生背包「镶嵌」（1009 SubCmd 73）应提示前往天工铸造师开孔且不打开 Form 17
	openZeroReq := protocol.NewPacket(protocol.OpInventoryAction)
	openZeroReq.AddShort(73)
	openZeroReq.AddInt(int32(sword.InstanceID))
	go sess.Dispatch(openZeroReq)
	zeroPkts := drainSocketTestPackets(c2, 180*time.Millisecond)
	var sawNoSocketNotice, sawZeroForm17 bool
	for _, p := range zeroPkts {
		if p.OpCode == protocol.OpSystemNotice {
			if msg, _ := p.GetString(2); strings.Contains(msg, "天工铸造师") {
				sawNoSocketNotice = true
			}
		} else if p.OpCode == protocol.OpInventoryAction {
			if sc, _ := p.GetInteger(0); sc == 73 {
				sawZeroForm17 = true
			}
		}
	}
	if !sawNoSocketNotice || sawZeroForm17 {
		t.Fatalf("未开孔装备请求 1009/73 处理异常: notice=%v form17=%v", sawNoSocketNotice, sawZeroForm17)
	}

	// 开启 6 个凹槽并穿戴上身，测试已穿戴装备直接触发原生 Form 17 镶嵌与摘取
	for i := int8(0); i < 6; i++ {
		if _, _, err := player.OpenBagItemSocket(sword.InstanceID); err != nil {
			t.Fatalf("开启第 %d 个凹槽失败: %v", i+1, err)
		}
	}
	if _, _, err := player.EquipItemFromBag(sword.InstanceID); err != nil {
		t.Fatalf("穿戴 6 孔木剑失败: %v", err)
	}

	openForm17Req := protocol.NewPacket(protocol.OpInventoryAction)
	openForm17Req.AddShort(73)
	openForm17Req.AddInt(int32(sword.InstanceID))
	go sess.Dispatch(openForm17Req)
	openPkts := drainSocketTestPackets(c2, 200*time.Millisecond)

	var got1009Open, got17001, got17002, got17003 bool
	for _, p := range openPkts {
		if p.OpCode == protocol.OpInventoryAction {
			sc, _ := p.GetInteger(0)
			eqID, _ := p.GetInteger(1)
			if sc == 73 && eqID == int64(int32(sword.InstanceID)) {
				got1009Open = true
			}
		} else if p.OpCode == protocol.OpUITextInjector {
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			switch int32(wid) {
			case 17001:
				if strings.HasPrefix(txt, "#1600150030@") {
					got17001 = true
				}
			case 17002:
				if strings.Contains(txt, "木剑") && strings.Contains(txt, "凹槽 0/6") {
					got17002 = true
				}
			case 17003:
				cells := strings.Split(txt, "_@")
				if len(cells) == 12 && cells[0] == "$5610000" && strings.Contains(cells[1], "凹槽1：未镶嵌") {
					got17003 = true
				}
			}
		}
	}
	if !got1009Open || !got17001 || !got17002 || !got17003 {
		t.Fatalf("打开 Form 17 数据不完整: open=%v 17001=%v 17002=%v 17003=%v", got1009Open, got17001, got17002, got17003)
	}

	baseSpeed := player.TotalStats.Speed
	baseHP := player.TotalStats.MaxHP

	// 发送 1009 SubCmd 71 将五等速度石（1 颗，将耗尽）镶嵌到凹槽 2
	inlaySlot2 := protocol.NewPacket(protocol.OpInventoryAction)
	inlaySlot2.AddShort(71)
	inlaySlot2.AddInt(int32(sword.InstanceID))
	inlaySlot2.AddInt(int32(speedGem.InstanceID))
	inlaySlot2.AddByte(2)
	go sess.Dispatch(inlaySlot2)
	inlay2Pkts := drainSocketTestPackets(c2, 220*time.Millisecond)

	if player.TotalStats.Speed != baseSpeed+5 {
		t.Fatalf("凹槽 2 镶嵌五等速度石后速度增量异常: got=%d want=%d", player.TotalStats.Speed, baseSpeed+5)
	}
	var sawGemDepleted, sawSlot2Rendered bool
	speedProtoID := config.GemSpeedLevel5ID
	expectedSpeedCell := fmt.Sprintf("#%d@0@%d", uint32(speedProtoID), uint32(speedProtoID))
	for _, p := range inlay2Pkts {
		if p.OpCode == protocol.OpInventoryAction {
			sc, _ := p.GetInteger(0)
			id, _ := p.GetInteger(1)
			if sc == 3 && id == int64(int32(speedGem.InstanceID)) {
				sawGemDepleted = true
			}
		} else if p.OpCode == protocol.OpUITextInjector {
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			if int32(wid) == 17003 {
				cells := strings.Split(txt, "_@")
				if len(cells) == 12 && cells[2] == expectedSpeedCell && strings.Contains(cells[3], "五等速度石") {
					sawSlot2Rendered = true
				}
			}
		}
	}
	if !sawGemDepleted || !sawSlot2Rendered {
		t.Fatalf("凹槽 2 原生镶嵌同步异常: depleted=%v rendered=%v", sawGemDepleted, sawSlot2Rendered)
	}

	// 发送 1009 SubCmd 71 将五等生命石镶嵌到凹槽 5
	inlaySlot5 := protocol.NewPacket(protocol.OpInventoryAction)
	inlaySlot5.AddShort(71)
	inlaySlot5.AddInt(int32(sword.InstanceID))
	inlaySlot5.AddInt(int32(hpGem.InstanceID))
	inlaySlot5.AddByte(5)
	go sess.Dispatch(inlaySlot5)
	inlay5Pkts := drainSocketTestPackets(c2, 220*time.Millisecond)
	if player.TotalStats.MaxHP != baseHP+20 || hpGem.Count != 1 {
		t.Fatalf("凹槽 5 镶嵌五等生命石异常: hp=%d want=%d remainGem=%d", player.TotalStats.MaxHP, baseHP+20, hpGem.Count)
	}
	hpProtoID := config.GemMaxHPLevel5ID
	expectedHPCell := fmt.Sprintf("#%d@0@%d", uint32(hpProtoID), uint32(hpProtoID))
	var sawSlot5Rendered bool
	for _, p := range inlay5Pkts {
		if p.OpCode == protocol.OpUITextInjector {
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			if int32(wid) == 17003 {
				cells := strings.Split(txt, "_@")
				if len(cells) == 12 && cells[8] == expectedHPCell && strings.Contains(cells[9], "五等生命石") {
					sawSlot5Rendered = true
				}
			}
		}
	}
	if !sawSlot5Rendered {
		t.Fatalf("凹槽 5 生命石单元格渲染异常")
	}

	// 发送 1009 SubCmd 155 摘取凹槽 2 速度石，速度恢复并退回背包
	extractSlot2 := protocol.NewPacket(protocol.OpInventoryAction)
	extractSlot2.AddShort(155)
	extractSlot2.AddInt(int32(sword.InstanceID))
	extractSlot2.AddShort(2)
	go sess.Dispatch(extractSlot2)
	extractPkts := drainSocketTestPackets(c2, 220*time.Millisecond)
	if player.TotalStats.Speed != baseSpeed {
		t.Fatalf("摘取五等速度石后人物速度未恢复: got=%d want=%d", player.TotalStats.Speed, baseSpeed)
	}
	returnedGem, _, hasReturnedGem := player.FindBagItem(int64(config.GemSpeedLevel5ID))
	if !hasReturnedGem || returnedGem == nil || returnedGem.Count != 1 {
		t.Fatalf("摘取后的五等速度石未退回随身背包: ok=%v item=%+v", hasReturnedGem, returnedGem)
	}
	var sawSlot2Cleared bool
	for _, p := range extractPkts {
		if p.OpCode == protocol.OpUITextInjector {
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			if int32(wid) == 17003 {
				cells := strings.Split(txt, "_@")
				if len(cells) == 12 && cells[2] == "$5610000" && strings.Contains(cells[3], "凹槽2：未镶嵌") {
					sawSlot2Cleared = true
				}
			}
		}
	}
	if !sawSlot2Cleared {
		t.Fatalf("摘取速度石后 Form 17 凹槽 2 未恢复为空槽状态")
	}

	// 验证旧版 2100012105 灵石模板编号经持久化读档后自动迁移为客户端兼容的五等速度石标准编号
	legacyItem := &app.Item{
		InstanceID: app.NextItemInstanceID(),
		TemplateID: 2100012105,
		Name:       "五等速度石",
		Type:       app.ItemTypeGeneral,
		Count:      1,
		MaxStack:   99,
	}
	legacySlot, err := player.AddBagItem(legacyItem)
	if err != nil {
		t.Fatalf("放入旧版灵石测试样本失败: %v", err)
	}
	sword.InlaidGems = append(sword.InlaidGems, app.InlaidGem{
		SlotIndex: 1,
		GemID:     2100012105,
		Name:      "五等速度石",
		Level:     5,
		Bonus:     app.CombatStats{Speed: 5},
	})
	rec, err := player.ToRecord()
	if err != nil {
		t.Fatalf("序列化旧版迁移测试存档失败: %v", err)
	}
	reloaded, err := app.NewPlayerFromRecord(rec)
	if err != nil {
		t.Fatalf("还原旧版迁移测试存档失败: %v", err)
	}
	if reloaded.Bag.Slots[legacySlot] == nil || reloaded.Bag.Slots[legacySlot].TemplateID != config.GemSpeedLevel5ID {
		t.Fatalf("背包旧版灵石编号未自动迁移: got=%+v want=%d", reloaded.Bag.Slots[legacySlot], config.GemSpeedLevel5ID)
	}
	reloadedWeapon := reloaded.Equipment.Slots[int16(app.EquipSlotWeapon)]
	var foundMigrated bool
	if reloadedWeapon != nil {
		for _, g := range reloadedWeapon.InlaidGems {
			if g.SlotIndex == 1 && g.GemID == config.GemSpeedLevel5ID {
				foundMigrated = true
				break
			}
		}
	}
	if !foundMigrated {
		t.Fatalf("装备已镶嵌旧版灵石编号未自动迁移: %+v", reloadedWeapon)
	}
}

// TestVIPShopRepeatedGemPurchaseStackSyncAndDetail 验证仙晶商城重复购买同种灵石时堆叠数量、1008 ucMonopoly(0x80) 同步与详情数量展示
func TestVIPShopRepeatedGemPurchaseStackSyncAndDetail(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	player := app.NewPlayer(c1, 8820, 0, 88201, "购石仙客", 41, 1, 100411)
	player.MapID = tw_map.ChanganMapID
	player.Wealth.ImmortalCrystals = 1000

	sess := app.NewGameSession(c1)
	sess.SetPlayerForTest(player)
	sess.SetStageForTest(app.StageInWorld)

	buyMallGem := func(qty int32) []*protocol.Packet {
		req := protocol.NewPacket(protocol.OpMallPacket)
		req.AddByte(3)
		req.AddByte(1)
		req.AddInt(config.GemPhysAtkLevel5ID)
		req.AddInt(qty)
		req.AddByte(0)
		go sess.Dispatch(req)
		return drainSocketTestPackets(c2, 220*time.Millisecond)
	}

	pkts1 := buyMallGem(1)
	gem1, slot1, ok1 := player.FindBagItem(int64(config.GemPhysAtkLevel5ID))
	if !ok1 || gem1 == nil || gem1.Count != 1 {
		t.Fatalf("首次购买五等攻击石后背包状态异常: ok=%v item=%+v", ok1, gem1)
	}
	firstInstID := gem1.InstanceID

	var sync1 *protocol.Packet
	for _, p := range pkts1 {
		if p.OpCode == protocol.OpInventorySync {
			if pid, _ := p.GetInteger(10); int32(pid) == config.GemPhysAtkLevel5ID {
				sync1 = p
			}
		}
	}
	if sync1 == nil {
		t.Fatalf("首次购买五等攻击石未下发 1008 同步包")
	}
	if sub, _ := sync1.GetInteger(0); sub != 1 {
		t.Fatalf("首次购买 1008 子命令应为 1，实际: %d", sub)
	}
	if cnt, _ := sync1.GetInteger(3); cnt != 1 {
		t.Fatalf("首次购买 1008 数量应为 1，实际: %d", cnt)
	}
	if mono, _ := sync1.GetInteger(12); mono != 0x80 {
		t.Fatalf("首次购买 1008 ucMonopoly 应为 0x80，实际: %d", mono)
	}
	if reqPro, _ := sync1.GetInteger(16); reqPro != 0 {
		t.Fatalf("首次购买 1008 reqPro 应为 0，实际: %d", reqPro)
	}

	pkts2 := buyMallGem(2)
	gem2, slot2, ok2 := player.FindBagItem(int64(config.GemPhysAtkLevel5ID))
	if !ok2 || gem2 == nil || slot2 != slot1 || gem2.InstanceID != firstInstID || gem2.Count != 3 {
		t.Fatalf("重复购买五等攻击石未原格叠堆: slot=(%d vs %d) id=(%d vs %d) count=%d", slot2, slot1, gem2.InstanceID, firstInstID, gem2.Count)
	}

	var sync2 *protocol.Packet
	for _, p := range pkts2 {
		if p.OpCode == protocol.OpInventorySync {
			if pid, _ := p.GetInteger(10); int32(pid) == config.GemPhysAtkLevel5ID {
				sync2 = p
			}
		}
	}
	if sync2 == nil {
		t.Fatalf("重复购买五等攻击石未下发 1008 更新包")
	}
	if sid, _ := sync2.GetInteger(1); sid != firstInstID {
		t.Fatalf("重复购买 1008 实例 ID 应保持不变以原位刷新数量: got=%d want=%d", sid, firstInstID)
	}
	if cnt, _ := sync2.GetInteger(3); cnt != 3 {
		t.Fatalf("重复购买 1008 堆叠数量应更新为 3，实际: %d", cnt)
	}
	if mono, _ := sync2.GetInteger(12); mono != 0x80 {
		t.Fatalf("重复购买 1008 ucMonopoly 应保持 0x80，实际: %d", mono)
	}
	if reqPro, _ := sync2.GetInteger(16); reqPro != 0 {
		t.Fatalf("重复购买 1008 reqPro 应为 0，实际: %d", reqPro)
	}

	detailReq := protocol.NewPacket(protocol.OpItemDetail)
	detailReq.AddByte(0)
	detailReq.AddInt(int32(firstInstID))
	go sess.Dispatch(detailReq)
	detailResp := readSocketTestFrame(t, c2, time.Second)
	detailDesc, _ := detailResp.GetString(2)
	if !strings.Contains(detailDesc, "数量：") || !strings.Contains(detailDesc, "3") {
		t.Fatalf("灵石背包详情未展示叠加数量 3: desc=%s", detailDesc)
	}
}
