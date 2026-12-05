package test

import (
	"encoding/binary"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"tw_wind/lib/app"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/protocol"
)

// TestWuhunQualityCostAndRates 验证武魂品阶配色、银两递增消耗、成功率公式、掉级概率与每 5 级安全保护线
func TestWuhunQualityCostAndRates(t *testing.T) {
	// 品阶与客户端图标边框编码边界验证
	tierCases := []struct {
		level      int16
		wantTier   string
		wantColor  byte
		wantGlow   int
		wantPrefix string
	}{
		{0, "凡品", '0', 0, "%5731616@0@0@0"},
		{38, "凡品", '0', 0, "%5731616@0@0@0"},
		{39, "良品", '3', 50, "#-9996@50@0@0"},
		{58, "良品", '3', 50, "#-9996@50@0@0"},
		{59, "上品", '4', 70, "#-9996@70@0@0"},
		{78, "上品", '4', 70, "#-9996@70@0@0"},
		{79, "精品", '7', 90, "#-9996@90@0@0"},
		{99, "精品", '7', 90, "#-9996@90@0@0"},
		{100, "仙品", '5', 110, "#-9996@110@0@0"},
		{125, "仙品", '5', 110, "#-9996@110@0@0"},
	}
	for _, tc := range tierCases {
		_, tierName, colorDigit := app.WuhunQualityTier(tc.level)
		glow := app.WuhunGlowCode(tc.level)
		cell := app.WuhunSlotCellSpec(0, tc.level)
		if tierName != tc.wantTier || colorDigit != tc.wantColor || glow != tc.wantGlow || cell != tc.wantPrefix {
			t.Fatalf("等级 %d 品质外观不符: tier=%s(%s) color=%c(%c) glow=%d(%d) cell=%q(%q)",
				tc.level, tierName, tc.wantTier, colorDigit, tc.wantColor, glow, tc.wantGlow, cell, tc.wantPrefix)
		}
	}

	// 银两递增公式验证：1级起 1000，每级 x1.08 四舍五入
	costCases := []struct {
		curLevel int16
		wantCost int64
	}{
		{0, 1000},
		{1, 1080},
		{2, 1166},
		{3, 1260},
		{4, 1360},
	}
	for _, cc := range costCases {
		if got := app.WuhunUpgradeCostSilver(cc.curLevel); got != cc.wantCost {
			t.Fatalf("等级 %d->%d 银两消耗异常: got=%d want=%d", cc.curLevel, cc.curLevel+1, got, cc.wantCost)
		}
	}

	// 成功率与保护线边界验证
	rateCases := []struct {
		level    int16
		wantRate int
	}{
		{0, 100},
		{40, 100},
		{41, 99},
		{53, 87},
		{100, 40},
		{125, 15},
	}
	for _, rc := range rateCases {
		if got := app.WuhunUpgradeSuccessRate(rc.level); got != rc.wantRate {
			t.Fatalf("等级 %d 成功率异常: got=%d want=%d", rc.level, got, rc.wantRate)
		}
	}

	p := app.NewPlayer(nil, 8201, 0, 8201, "星宿测试员", 41, 1, 100411)
	p.Level = 120
	p.Wealth.SilverCoins = 1000000000000000
	ms := p.EnsureMartialSoul()

	// 0~40 级即便 successRoll=99 也必定 100% 升级成功
	for i := 0; i <= 40; i++ {
		res, err := p.UpgradeWuhunSlotWithRoll(0, 99, 99)
		if err != nil {
			t.Fatalf("第 %d 次安全升级失败: %v", i, err)
		}
		if !res.Succeeded || res.NewLevel != int16(i+1) {
			t.Fatalf("0~40 级应 100%% 成功: cur=%d got=%+v", i, res)
		}
	}

	// 53 级：成功率 87%（0..86 成功，87..99 失败），保护线 50 级
	ms.SlotStars[0] = 53
	resSucc, err := p.UpgradeWuhunSlotWithRoll(0, 86, 99)
	if err != nil || !resSucc.Succeeded || resSucc.NewLevel != 54 {
		t.Fatalf("53 级 roll=86 应成功升至 54: res=%+v err=%v", resSucc, err)
	}

	dropCases := []struct {
		dropRoll    int
		wantDrop    int16
		wantLevel   int16
		wantProtect bool
	}{
		{0, 0, 53, false},
		{49, 0, 53, false},
		{50, 1, 52, false},
		{74, 1, 52, false},
		{75, 2, 51, false},
		{94, 2, 51, false},
		{95, 3, 50, false},
		{99, 3, 50, false},
	}
	for _, dc := range dropCases {
		ms.SlotStars[0] = 53
		resFail, err := p.UpgradeWuhunSlotWithRoll(0, 87, dc.dropRoll)
		if err != nil {
			t.Fatalf("53 级失败判定异常: %v", err)
		}
		if resFail.Succeeded || resFail.Dropped != dc.wantDrop || resFail.NewLevel != dc.wantLevel || resFail.Protected != dc.wantProtect {
			t.Fatalf("53 级掉级分布异常 dropRoll=%d: got=%+v wantDrop=%d wantLevel=%d", dc.dropRoll, resFail, dc.wantDrop, dc.wantLevel)
		}
	}

	// 55 级（整除 5）：即便 roll 命中掉 3 级也绝对不掉级
	ms.SlotStars[0] = 55
	res55, err := p.UpgradeWuhunSlotWithRoll(0, 99, 99)
	if err != nil || res55.Succeeded || res55.NewLevel != 55 || res55.Dropped != 0 || !res55.Protected {
		t.Fatalf("55 级失败应触发 5 级保护不掉级: got=%+v err=%v", res55, err)
	}

	// 56 级与 57 级：掉 3 级被截断至 55 级保护线
	ms.SlotStars[0] = 56
	res56, err := p.UpgradeWuhunSlotWithRoll(0, 99, 99)
	if err != nil || res56.Succeeded || res56.NewLevel != 55 || res56.Dropped != 1 || !res56.Protected {
		t.Fatalf("56 级掉级应被截断在 55 级: got=%+v err=%v", res56, err)
	}
	ms.SlotStars[0] = 57
	res57, err := p.UpgradeWuhunSlotWithRoll(0, 99, 99)
	if err != nil || res57.Succeeded || res57.NewLevel != 55 || res57.Dropped != 2 || !res57.Protected {
		t.Fatalf("57 级掉级应被截断在 55 级: got=%+v err=%v", res57, err)
	}
}

// TestWuhunEquipmentScalingAndSetBonus 验证每级 +1% 装备属性增幅与全 10 级递增的武魂套装效果
func TestWuhunEquipmentScalingAndSetBonus(t *testing.T) {
	p := app.NewPlayer(nil, 8202, 0, 8202, "套装验证者", 41, 1, 100411)
	p.Level = 120
	p.RecalculateStats()
	nakedStats := p.TotalStats

	// 为 0 号护肩位穿戴一件固定属性护肩（无复杂资质浮动，便于精确核对 +10%）
	shoulder := &app.Item{
		InstanceID: 990001,
		TemplateID: 990001,
		Name:       "玄铁护肩",
		Type:       app.ItemTypeEquip,
		Slot:       app.EquipSlotShoulder,
		Stats: app.CombatStats{
			MaxHP:   1000,
			PhysDef: 200,
			MagDef:  100,
		},
	}
	p.Equipment.Slots[int16(app.EquipSlotShoulder)] = shoulder
	p.RecalculateStats()
	withShoulderStats := p.TotalStats
	if withShoulderStats.MaxHP != nakedStats.MaxHP+1000 || withShoulderStats.PhysDef != nakedStats.PhysDef+200 {
		t.Fatalf("穿戴护肩后基础加成不符: naked=%+v equipped=%+v", nakedStats, withShoulderStats)
	}

	// 将 0 号槽位升至 10 级：护肩应额外获得 +10%（生命+100、物防+20、法防+10）
	ms := p.EnsureMartialSoul()
	ms.SlotStars[0] = 10
	p.SyncMartialSoulSummary()
	p.RecalculateStats()
	afterLv10 := p.TotalStats
	if afterLv10.MaxHP != withShoulderStats.MaxHP+100 || afterLv10.PhysDef != withShoulderStats.PhysDef+20 || afterLv10.MagDef != withShoulderStats.MagDef+10 {
		t.Fatalf("10 级天梁武魂对护肩 +10%% 增幅不准确: base=%+v got=%+v", withShoulderStats, afterLv10)
	}

	// 脱下护肩后，天梁武魂的部位增幅应归零
	delete(p.Equipment.Slots, int16(app.EquipSlotShoulder))
	p.SyncMartialSoulSummary()
	p.RecalculateStats()
	if p.TotalStats != nakedStats {
		t.Fatalf("脱下护肩后武魂部位增幅未归零: naked=%+v got=%+v", nakedStats, p.TotalStats)
	}

	// 套装阈值与 10/30 级百分比加成验证
	for i := 0; i < app.WuhunSlotCount-1; i++ {
		ms.SlotStars[i] = 30
	}
	ms.SlotStars[app.WuhunSlotCount-1] = 9
	if tier := app.WuhunSetTier(ms.SlotStars); tier != 0 {
		t.Fatalf("存在 9 级槽位时不应激活武魂套装，实际=%d", tier)
	}

	ms.SlotStars[app.WuhunSlotCount-1] = 10
	if tier := app.WuhunSetTier(ms.SlotStars); tier != 10 {
		t.Fatalf("全员 >=10 级时应激活 10 级套装，实际=%d", tier)
	}
	if pct := app.WuhunSetBonusPercent(10); pct != 1.0 {
		t.Fatalf("10 级套装百分比应为 1.0，实际=%v", pct)
	}

	for i := 0; i < app.WuhunSlotCount; i++ {
		ms.SlotStars[i] = 30
	}
	p.SyncMartialSoulSummary()
	p.RecalculateStats()

	expectedWith30 := nakedStats
	app.ApplyWuhunSetBonus(&expectedWith30, 30)
	if p.TotalStats != expectedWith30 {
		t.Fatalf("30 级武魂套装五项 +3.0%% 增幅不符: want=%+v got=%+v", expectedWith30, p.TotalStats)
	}

	tabs := p.FormatAttributeTabStrings()
	if len(tabs) < 2 || strings.Contains(tabs[1], "武魂套装") {
		t.Fatalf("人物属性攻防页签不应直接显示武魂套装文案: tabs=%v", tabs)
	}
}

// TestWuhunPanelLifecycleAndPersistence 验证 Form 365 打开、单级升级菜单、说明子页、详情页与存盘读档闭环
func TestWuhunPanelLifecycleAndPersistence(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	player := app.NewPlayer(c1, 8101, 0, 8101, "星宿行者", 41, 1, 100411)
	player.MapID = tw_map.ChanganMapID
	player.Level = 120
	player.Wealth.SilverCoins = 1000000000
	player.RecalculateStats()

	session := app.NewGameSession(c1)
	session.SetPlayerForTest(player)
	session.SetStageForTest(app.StageInWorld)

	// 打开 Form 365 主界面
	openPkt := protocol.NewPacket(protocol.OpUIForm).AddByte(2).AddInt(app.WuhunMenuResource).AddInt(0)
	go session.Dispatch(openPkt)
	openReplies := drainPackets(c2, 250*time.Millisecond)

	var (
		hasUIArchive bool
		hasFormOpen  bool
		hasPopupSpec bool
		hasStyleFlag bool
		chromeText   string
		avatarText   string
		nameText     string
		setText      string
		slotTexts    = make(map[int32]string)
	)
	for _, p := range openReplies {
		switch p.OpCode {
		case protocol.OpMapAssets:
			sc, _ := p.GetInteger(0)
			zipRaw, ok := p.GetBytes(2)
			if sc == 44 && ok {
				uiData := app.UnzipStoredBytes(zipRaw)
				if len(uiData) >= 32 {
					formBase := int32(binary.BigEndian.Uint32(uiData[0:4]))
					cmd := int16(binary.BigEndian.Uint16(uiData[25:27]))
					wCount := uiData[31]
					if formBase == app.WuhunFormBase && cmd == app.SkillThemedCmd && wCount == 22 {
						hasUIArchive = true
					}
				}
			}
		case protocol.OpUIForm:
			sc, _ := p.GetInteger(0)
			fid, _ := p.GetInteger(1)
			if sc == 1 && int32(fid) == app.WuhunFormID {
				hasFormOpen = true
				spec, _ := p.GetString(3)
				if spec == "升级@1_查看属性@2" {
					hasPopupSpec = true
				}
			}
			if sc == 2 && int32(fid) == app.WuhunFormID {
				hasStyleFlag = true
			}
		case protocol.OpUITextInjector:
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			switch int32(wid) {
			case app.WuhunFormBase:
				chromeText = txt
			case app.WuhunAvatarWidget:
				avatarText = txt
			case app.WuhunNameLabel:
				nameText = txt
			case app.WuhunSetLabel:
				setText = txt
			default:
				if int32(wid) >= app.WuhunSlotTableBase && int32(wid) < app.WuhunSlotTableBase+app.WuhunSlotCount {
					slotTexts[int32(wid)] = txt
				}
			}
		}
	}

	if !hasUIArchive || !hasFormOpen || !hasPopupSpec || !hasStyleFlag {
		t.Fatalf("打开武魂界面响应缺少核心包: ui=%v open=%v popup=%v flags=%v", hasUIArchive, hasFormOpen, hasPopupSpec, hasStyleFlag)
	}
	if chromeText != "人物武魂_@操作_@返回" || avatarText != "^0@0@0@1" {
		t.Fatalf("武魂面板标题或中央角色模型注入异常: chrome=%q avatar=%q", chromeText, avatarText)
	}
	if nameText != "0名称:天梁0星" || setText != "9当前套装:未激活" {
		t.Fatalf("武魂初始名称或套装文本异常: name=%q set=%q", nameText, setText)
	}
	if len(slotTexts) != app.WuhunSlotCount {
		t.Fatalf("未下发全部 13 个武魂槽位文本: got=%d", len(slotTexts))
	}
	for i := 0; i < app.WuhunSlotCount; i++ {
		wid := app.WuhunSlotTableBase + int32(i)
		wantCell := fmt.Sprintf("%%5731616@%d@0@%d", i, i)
		if slotTexts[wid] != wantCell {
			t.Fatalf("槽位 %d 初始白色凡品图标格式异常: got=%q want=%q", i, slotTexts[wid], wantCell)
		}
	}

	dispatchWuhunMenu := func(slot int, action int32) []*protocol.Packet {
		wid := app.WuhunSlotTableBase + int32(slot)
		pkt := protocol.NewPacket(protocol.OpUIForm).
			AddShort(2).
			AddInt(wid).
			AddInt(0).
			AddInt(int32(slot)).
			AddInt(0).
			AddInt(0).
			AddInt(action).
			AddString("").
			AddInt(0)
		go session.Dispatch(pkt)
		return drainPackets(c2, 200*time.Millisecond)
	}

	// 单级升级：0->1 花费 1000 银两，1->2 花费 1080 银两
	silver0 := player.Wealth.SilverCoins
	_ = dispatchWuhunMenu(0, 1)
	if player.Soul.SlotStars[0] != 1 || player.Wealth.SilverCoins != silver0-1000 {
		t.Fatalf("0->1 级单步升级异常: level=%d silverDelta=%d", player.Soul.SlotStars[0], silver0-player.Wealth.SilverCoins)
	}
	silver1 := player.Wealth.SilverCoins
	_ = dispatchWuhunMenu(0, 1)
	if player.Soul.SlotStars[0] != 2 || player.Wealth.SilverCoins != silver1-1080 {
		t.Fatalf("1->2 级单步升级异常: level=%d silverDelta=%d", player.Soul.SlotStars[0], silver1-player.Wealth.SilverCoins)
	}

	// 验证四个说明按钮与返回流转，同时核对玩家界面不泄露内部数值公式与概率策略
	forbiddenKeywords := []string{"1.2倍", "当前成功率", "保护线", "50%不掉", "25%掉"}
	explainButtons := []struct {
		btnID int32
		title string
	}{
		{app.WuhunBtnSetInfo, "套装说明"},
		{app.WuhunBtnStarInfo, "升星说明"},
		{app.WuhunBtnSoulInfo, "武魂说明"},
		{app.WuhunBtnActivateInfo, "激活说明"},
	}
	for _, eb := range explainButtons {
		go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(eb.btnID).AddInt(0))
		subReplies := drainPackets(c2, 180*time.Millisecond)
		var subOpened, hasTitle bool
		var subWidgetCount byte
		for _, p := range subReplies {
			if p.OpCode == protocol.OpMapAssets {
				sc, _ := p.GetInteger(0)
				zipRaw, ok := p.GetBytes(2)
				if sc == 44 && ok {
					subOpened = true
					uiData := app.UnzipStoredBytes(zipRaw)
					if len(uiData) >= 32 {
						subWidgetCount = uiData[31]
					}
					uiText := string(uiData)
					for _, kw := range forbiddenKeywords {
						if strings.Contains(uiText, kw) {
							t.Fatalf("%s 界面泄露了内部策略数值 %q", eb.title, kw)
						}
					}
					if strings.Contains(uiText, "返回武魂") {
						t.Fatalf("%s 子页不应包含多余底部按键", eb.title)
					}
				}
			}
			if p.OpCode == protocol.OpUITextInjector {
				wid, _ := p.GetInteger(1)
				txt, _ := p.GetString(3)
				if int32(wid) == app.WuhunFormBase && strings.Contains(txt, eb.title) {
					hasTitle = true
				}
			}
		}
		if !subOpened || !hasTitle || subWidgetCount != 3 {
			t.Fatalf("点击 %s (%d) 未能打开精简说明子页: sub=%v title=%v widgetCount=%d", eb.title, eb.btnID, subOpened, hasTitle, subWidgetCount)
		}

		go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.WuhunSoftRight).AddInt(0))
		backReplies := drainPackets(c2, 180*time.Millisecond)
		var backMain bool
		for _, p := range backReplies {
			if p.OpCode == protocol.OpUITextInjector {
				wid, _ := p.GetInteger(1)
				txt, _ := p.GetString(3)
				if int32(wid) == app.WuhunFormBase && strings.HasPrefix(txt, "人物武魂_") {
					backMain = true
				}
			}
		}
		if !backMain {
			t.Fatalf("从 %s 按返回未恢复武魂主界面", eb.title)
		}
	}

	// 验证查看属性子页仅包含正文与左右软键，返回主界面后通过槽位弹出菜单完成升级
	detailReplies := dispatchWuhunMenu(4, 2)
	var detailOpened bool
	var detailWidgetCount byte
	for _, p := range detailReplies {
		if p.OpCode == protocol.OpMapAssets {
			sc, _ := p.GetInteger(0)
			zipRaw, ok := p.GetBytes(2)
			if sc == 44 && ok {
				uiData := app.UnzipStoredBytes(zipRaw)
				if len(uiData) >= 32 {
					detailWidgetCount = uiData[31]
				}
				uiText := string(uiData)
				for _, kw := range forbiddenKeywords {
					if strings.Contains(uiText, kw) {
						t.Fatalf("查看属性详情页泄露了内部策略数值 %q", kw)
					}
				}
				if strings.Contains(uiText, "返回武魂") || strings.Contains(uiText, "武魂升级") {
					t.Fatalf("查看属性子页不应包含多余底部按键")
				}
			}
		}
		if p.OpCode == protocol.OpUITextInjector {
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			if int32(wid) == app.WuhunFormBase && strings.Contains(txt, "破军武魂") {
				detailOpened = true
			}
		}
	}
	if !detailOpened || detailWidgetCount != 3 {
		t.Fatalf("查看槽位属性详情页未正常打开或控件数异常: opened=%v widgetCount=%d", detailOpened, detailWidgetCount)
	}

	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.WuhunSoftRight).AddInt(0))
	_ = drainPackets(c2, 180*time.Millisecond)

	_ = dispatchWuhunMenu(4, 1)
	if player.Soul.SlotStars[4] != 1 {
		t.Fatalf("返回主界面通过菜单升级槽位 4 应升至 1 级，实际 %d", player.Soul.SlotStars[4])
	}

	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.WuhunSoftRight).AddInt(0))
	closeReplies := drainPackets(c2, 180*time.Millisecond)
	var closedForm bool
	for _, p := range closeReplies {
		if p.OpCode == protocol.OpUIForm {
			sc, _ := p.GetInteger(0)
			fid, _ := p.GetInteger(1)
			if sc == 5 && int32(fid) == app.WuhunFormID {
				closedForm = true
			}
		}
	}
	if !closedForm {
		t.Fatalf("主界面按右软键返回未发送关闭 Form 365 指令")
	}

	// 验证高阶（>=100 仙品）重新打开刷新显示与存档读档一致性
	for i := 0; i < app.WuhunSlotCount; i++ {
		player.Soul.SlotStars[i] = 100
	}
	player.SyncMartialSoulSummary()
	player.RecalculateStats()
	wantTotalStats := player.TotalStats

	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddByte(2).AddInt(app.WuhunMenuResource).AddInt(0))
	reopenReplies := drainPackets(c2, 200*time.Millisecond)
	var name100, set100 string
	for _, p := range reopenReplies {
		if p.OpCode == protocol.OpUITextInjector {
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			if int32(wid) == app.WuhunNameLabel {
				name100 = txt
			}
			if int32(wid) == app.WuhunSetLabel {
				set100 = txt
			}
		}
	}
	if name100 != "5名称:破军100星" || set100 != "9当前套装:100星" {
		t.Fatalf("100 级仙品武魂主面板文案不符预期: name=%q set=%q", name100, set100)
	}

	rec, err := player.ToRecord()
	if err != nil {
		t.Fatalf("武魂存档序列化失败: %v", err)
	}
	restored, err := app.NewPlayerFromRecord(rec)
	if err != nil {
		t.Fatalf("武魂读档还原失败: %v", err)
	}
	if restored.Soul == nil || len(restored.Soul.SlotStars) != app.WuhunSlotCount {
		t.Fatalf("读档后武魂槽位数据丢失: %+v", restored.Soul)
	}
	for i := 0; i < app.WuhunSlotCount; i++ {
		if restored.Soul.SlotStars[i] != 100 {
			t.Fatalf("读档后槽位 %d 等级不一致: got=%d want=100", i, restored.Soul.SlotStars[i])
		}
	}
	if restored.Soul.Stage != 100 || restored.TotalStats != wantTotalStats {
		t.Fatalf("读档后套装档位或总属性不一致: stage=%d wantStats=%+v gotStats=%+v", restored.Soul.Stage, wantTotalStats, restored.TotalStats)
	}
}
