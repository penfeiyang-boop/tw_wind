package test

import (
	"encoding/binary"
	"net"
	"strings"
	"testing"
	"time"

	"tw_wind/config"
	"tw_wind/lib/app"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/protocol"
)

// TestAdvancedPanelStatusSetAndTabs 验证【人物高级】Form 180 打开、状态页优先显示武魂套装、四页签切换不左偏及关闭流程
func TestAdvancedPanelStatusSetAndTabs(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	player := app.NewPlayer(c1, 8401, 0, 8401, "高级测试员", 41, 1, 100411)
	player.MapID = tw_map.ChanganMapID
	player.Level = 120
	player.Title = "天策上将"
	player.Wealth.SilverCoins = 12345678
	player.Wealth.ReserveCoins = 90000
	player.Wealth.ImmortalCrystals = 888
	player.Wealth.SectContribution = 320
	player.Wealth.Cultivation = 450
	player.Wealth.RechargePoints = 60
	player.Wealth.ArenaPoints = 61900
	player.Wealth.ChivalryPoints = 3227
	player.Wealth.GuildContribution = 287
	player.Wealth.Stamina = 110
	player.Wealth.MaxStamina = 150
	player.Wealth.VitalityEnergy = 120
	player.Wealth.MaxVitalityEnergy = 150
	player.Wealth.Popularity = 99
	ms := player.EnsureMohun()
	ms.Fragments = 250
	ms.ExpPool = 180
	player.RecalculateStats()

	session := app.NewGameSession(c1)
	session.SetPlayerForTest(player)
	session.SetStageForTest(app.StageInWorld)

	// 初始武魂未激活套装时打开【人物高级】（180000），状态页首位显示未激活提示
	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddByte(2).AddInt(app.AdvancedMenuResource).AddInt(0))
	openReplies := drainPackets(c2, 220*time.Millisecond)

	var (
		hasUIArchive bool
		hasFormOpen  bool
		chromeText   string
		bodyText     string
		statusTabTxt string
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
					wCount := uiData[31]
					if formBase == app.AdvancedFormBase && wCount == 7 {
						hasUIArchive = true
					}
				}
			}
		case protocol.OpUIForm:
			sc, _ := p.GetInteger(0)
			fid, _ := p.GetInteger(1)
			if sc == 1 && int32(fid) == app.AdvancedFormID {
				hasFormOpen = true
			}
			if sc == 2 && int32(fid) == app.AdvancedFormID {
				t.Fatalf("人物高级面板不应下发 flags 清零居中对齐")
			}
		case protocol.OpUITextInjector:
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			switch int32(wid) {
			case app.AdvancedFormBase:
				chromeText = txt
			case app.AdvancedTabStatus:
				statusTabTxt = txt
			case app.AdvancedBodyWidget:
				bodyText = txt
			}
		}
	}
	if !hasUIArchive || !hasFormOpen || chromeText != "人物高级_@_@返回" || statusTabTxt != "6状态" {
		t.Fatalf("打开人物高级面板异常: ui=%v open=%v chrome=%q tab=%q", hasUIArchive, hasFormOpen, chromeText, statusTabTxt)
	}
	if !strings.HasPrefix(bodyText, "*9武魂套装(未激活)") {
		t.Fatalf("未激活武魂套装时状态页显示异常: %q", bodyText)
	}

	// 将全部 13 个星宿槽位升至 30 级后重新打开，应与截图一致展示 武魂套装(30) 及五项 +3.0%
	ws := player.EnsureMartialSoul()
	for i := range ws.SlotStars {
		ws.SlotStars[i] = 30
	}
	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddByte(2).AddInt(app.AdvancedMenuResource).AddInt(0))
	setReplies := drainPackets(c2, 220*time.Millisecond)
	var setBody string
	for _, p := range setReplies {
		if p.OpCode == protocol.OpUITextInjector {
			if wid, _ := p.GetInteger(1); int32(wid) == app.AdvancedBodyWidget {
				setBody, _ = p.GetString(3)
			}
		}
	}
	wantSetBody := strings.Join([]string{
		"*9武魂套装(30)",
		"*3      攻击+3.0%",
		"*3      法攻+3.0%",
		"*3      生命+3.0%",
		"*3      防御+3.0%",
		"*3      法防+3.0%",
	}, "_")
	if setBody != wantSetBody {
		t.Fatalf("武魂套装(30)展示内容不匹配:\ngot:  %q\nwant: %q", setBody, wantSetBody)
	}

	// 依次点击 实力、货币、活跃 三个页签，校验各自内容并确认不下发居中清零标志
	player.EquipItem(&app.Item{
		InstanceID:  99001,
		Name:        "仙品武器",
		Type:        app.ItemTypeEquip,
		Slot:        app.EquipSlotWeapon,
		Quality:     config.QualityImmortal,
		SocketCount: 4,
	})
	player.EquipItem(&app.Item{
		InstanceID:  99002,
		Name:        "精品战甲",
		Type:        app.ItemTypeEquip,
		Slot:        app.EquipSlotArmor,
		Quality:     config.QualityExquisite,
		SocketCount: 2,
	})
	player.EquipItem(&app.Item{
		InstanceID:  99003,
		Name:        "上品法宝",
		Type:        app.ItemTypeEquip,
		Slot:        app.EquipSlotTalisman,
		Quality:     config.QualityFine,
		SocketCount: 3,
	})
	player.Cultivations = app.CultivationLevel{AttackLevel: 10, DefenseLevel: 5, MagDefLevel: 5}
	player.Wing = &app.Wing{WingID: 1, Name: "炽焰羽翼", Level: 3}
	m1 := app.NewMohunOrb(1, config.QualityImmortal)
	m1.Level = 5
	m2 := app.NewMohunOrb(2, config.QualityExquisite)
	m2.Level = 3
	ms.Equipped[0] = m1
	ms.Equipped[1] = m2

	pb := app.ComputePlayerPowerBreakdown(player)
	if pb.LevelPower != 120 || pb.EquipQualityPower != 9 || pb.EquipSocketPower != 6 || pb.BaseTotal != 135 {
		t.Fatalf("基础实力评定异常: %+v", pb)
	}
	if pb.CultivationPower != 20 || pb.WingLevelPower != 3 ||
		pb.MohunCountPower != 2 || pb.MohunQualityPower != 9 || pb.MohunLevelPower != 8 ||
		pb.WuhunLevelPower != 390 || pb.TalismanQualityPower != 3 || pb.TalismanSocketPower != 3 ||
		pb.ExtraTotal != 438 || pb.GrandTotal != 573 {
		t.Fatalf("额外实力与总实力评定异常: %+v", pb)
	}

	// 点击 实力 页签，校验 19 项细分评定并确认不下发居中清零标志
	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.AdvancedTabPower).AddInt(0))
	powerReplies := drainPackets(c2, 180*time.Millisecond)
	var gotPowerTab, gotPowerBody string
	for _, p := range powerReplies {
		if p.OpCode == protocol.OpUIForm {
			if sc, _ := p.GetInteger(0); sc == 2 {
				t.Fatalf("切换实力页签不应下发 flags")
			}
		}
		if p.OpCode == protocol.OpUITextInjector {
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			if int32(wid) == app.AdvancedTabPower {
				gotPowerTab = txt
			} else if int32(wid) == app.AdvancedBodyWidget {
				gotPowerBody = txt
			}
		}
	}
	if gotPowerTab != "6实力" {
		t.Fatalf("实力页签高亮文本异常: got=%q", gotPowerTab)
	}
	for _, sub := range []string{
		"*9当前称号: *0天策上将",
		"*6基础实力:135",
		"*0人物等级        实力: 120",
		"*0装备品质        实力: 9",
		"*0装备凹槽        实力: 6",
		"*0装备优质        实力: 0",
		"*0装备追加        实力: 0",
		"*0装备资质        实力: 0",
		"*6额外实力:438",
		"*0人物修炼        实力: 20",
		"*0羽翼等级        实力: 3",
		"*0魔魂数量        实力: 2",
		"*0魔魂品质        实力: 9",
		"*0魔魂等级        实力: 8",
		"*0武魂等级        实力: 390",
		"*0法宝品质        实力: 3",
		"*0法宝凹槽        实力: 3",
		"*9总实力:573",
	} {
		if !strings.Contains(gotPowerBody, sub) {
			t.Fatalf("实力页签缺少预期文本 %q，实际正文: %q", sub, gotPowerBody)
		}
	}

	// 点击 货币 页签：应重构为 6 控件独立【人物货币】子页（无顶部四页签，无框左对齐整行浅青蓝高亮 256|4）
	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.AdvancedTabCurrency).AddInt(0))
	curReplies := drainPackets(c2, 220*time.Millisecond)
	var (
		hasCurUI      bool
		hasCurTableFl bool
		curChromeTxt  string
		basicLblTxt   string
		otherLblTxt   string
		basicTblTxt   string
		otherTblTxt   string
	)
	for _, p := range curReplies {
		switch p.OpCode {
		case protocol.OpMapAssets:
			sc, _ := p.GetInteger(0)
			zipRaw, ok := p.GetBytes(2)
			if sc == 44 && ok {
				uiData := app.UnzipStoredBytes(zipRaw)
				if len(uiData) >= 32 && int32(binary.BigEndian.Uint32(uiData[0:4])) == app.AdvancedFormBase && uiData[31] == 6 {
					hasCurUI = true
				}
			}
		case protocol.OpUIForm:
			sc, _ := p.GetInteger(0)
			fid, _ := p.GetInteger(1)
			if sc == 2 && int32(fid) == app.AdvancedFormID {
				flagCount, _ := p.GetInteger(5)
				var hasBasicSel, hasOtherSel bool
				for idx := 0; idx < int(flagCount); idx++ {
					w, _ := p.GetInteger(6 + idx*3)
					fBit, _ := p.GetInteger(7 + idx*3)
					if (int32(w) == app.AdvancedCurrencyBasicTbl || int32(w) == app.AdvancedCurrencyOtherTbl) && (fBit&1) != 0 {
						t.Fatalf("货币表格不得启用按钮边框标志 bit 1，否则会变成方块按钮: widget=%d fBit=%d", w, fBit)
					}
					if int32(w) == app.AdvancedCurrencyBasicTbl && fBit == (256|4) {
						hasBasicSel = true
					}
					if int32(w) == app.AdvancedCurrencyOtherTbl && fBit == (256|4) {
						hasOtherSel = true
					}
				}
				if hasBasicSel && hasOtherSel {
					hasCurTableFl = true
				}
			}
		case protocol.OpUITextInjector:
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			switch int32(wid) {
			case app.AdvancedFormBase:
				curChromeTxt = txt
			case app.AdvancedCurrencyBasicLbl:
				basicLblTxt = txt
			case app.AdvancedCurrencyOtherLbl:
				otherLblTxt = txt
			case app.AdvancedCurrencyBasicTbl:
				basicTblTxt = txt
			case app.AdvancedCurrencyOtherTbl:
				otherTblTxt = txt
			}
		}
	}
	if !hasCurUI || !hasCurTableFl || curChromeTxt != "人物货币_@_@返回" || basicLblTxt != "9基本" || otherLblTxt != "9其他" {
		t.Fatalf("货币子页加载异常: ui=%v flags=%v chrome=%q basicLbl=%q otherLbl=%q",
			hasCurUI, hasCurTableFl, curChromeTxt, basicLblTxt, otherLblTxt)
	}
	basicCells := strings.Split(basicTblTxt, "_@")
	if len(basicCells) != 15 {
		t.Fatalf("基本货币表格单元格数应为 15（5行x3列），实际 %d: %v", len(basicCells), basicCells)
	}
	for _, wantBasic := range []string{
		"$5690000_@0银两_@012345678",
		"$5680000_@0仙晶_@0888",
		"$5690000_@0储备金_@090000",
		"%5311616@2_@0修为_@0450",
		"%5311616@4_@0充值积分_@060",
	} {
		if !strings.Contains(basicTblTxt, wantBasic) {
			t.Fatalf("基本货币表格缺少 %q: actual=%q", wantBasic, basicTblTxt)
		}
	}
	otherCells := strings.Split(otherTblTxt, "_@")
	if len(otherCells) != 27 {
		t.Fatalf("其他货币表格单元格数应为 27（9行x3列），实际 %d: %v", len(otherCells), otherCells)
	}
	for _, wantOther := range []string{
		"%5311616@1_@0战功_@061900",
		"%5511616@26_@0灵气_@00",
		"%5871616@6_@0魔精_@00",
		"%5871616@13_@0声望_@03227",
		"%5511616@20_@0魔魂经验_@0180",
		"%5311616@6_@0通宝禄_@00",
		"$5640000_@0门贡_@0320",
		"%5311616@13_@0帮贡_@0287",
		"%5311616@9_@0功德_@099",
	} {
		if !strings.Contains(otherTblTxt, wantOther) {
			t.Fatalf("其他货币表格缺少 %q: actual=%q", wantOther, otherTblTxt)
		}
	}

	// 从【人物货币】按“返回”应退回【人物高级】（7控件，状态页签高亮），随后点击“活跃”正常切换
	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.AdvancedSoftRight).AddInt(0))
	backReplies := drainPackets(c2, 220*time.Millisecond)
	var hasBackMainUI bool
	var backChrome, backStatusTab string
	for _, p := range backReplies {
		if p.OpCode == protocol.OpMapAssets {
			sc, _ := p.GetInteger(0)
			zipRaw, ok := p.GetBytes(2)
			if sc == 44 && ok {
				uiData := app.UnzipStoredBytes(zipRaw)
				if len(uiData) >= 32 && int32(binary.BigEndian.Uint32(uiData[0:4])) == app.AdvancedFormBase && uiData[31] == 7 {
					hasBackMainUI = true
				}
			}
		} else if p.OpCode == protocol.OpUITextInjector {
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			switch int32(wid) {
			case app.AdvancedFormBase:
				backChrome = txt
			case app.AdvancedTabStatus:
				backStatusTab = txt
			}
		}
	}
	if !hasBackMainUI || backChrome != "人物高级_@_@返回" || backStatusTab != "6状态" {
		t.Fatalf("从人物货币返回人物高级异常: ui=%v chrome=%q tab=%q", hasBackMainUI, backChrome, backStatusTab)
	}

	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.AdvancedTabActive).AddInt(0))
	actReplies := drainPackets(c2, 220*time.Millisecond)
	var gotActTab, gotActBody string
	for _, p := range actReplies {
		if p.OpCode == protocol.OpUITextInjector {
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			if int32(wid) == app.AdvancedTabActive {
				gotActTab = txt
			} else if int32(wid) == app.AdvancedBodyWidget {
				gotActBody = txt
			}
		}
	}
	if gotActTab != "6活跃" || !strings.Contains(gotActBody, "当前称号：*0天策上将") {
		t.Fatalf("切换至活跃页签异常: tab=%q body=%q", gotActTab, gotActBody)
	}

	// 点击“返回”关闭面板
	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.AdvancedSoftRight).AddInt(0))
	closeReplies := drainPackets(c2, 150*time.Millisecond)
	var closed bool
	for _, p := range closeReplies {
		if p.OpCode == protocol.OpUIForm {
			sc, _ := p.GetInteger(0)
			fid, _ := p.GetInteger(1)
			if sc == 5 && int32(fid) == app.AdvancedFormID {
				closed = true
			}
		}
	}
	if !closed {
		t.Fatalf("人物高级面板点击返回未发送关闭 Form 180 指令")
	}

	// 面板关闭状态下直接点击客户端快捷入口 180004（活跃）应直接打开并选中活跃页签
	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.AdvancedTabActive).AddInt(0))
	shortcutReplies := drainPackets(c2, 220*time.Millisecond)
	var gotShortcutTab, gotShortcutBody string
	for _, p := range shortcutReplies {
		if p.OpCode == protocol.OpUITextInjector {
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			if int32(wid) == app.AdvancedTabActive {
				gotShortcutTab = txt
			} else if int32(wid) == app.AdvancedBodyWidget {
				gotShortcutBody = txt
			}
		}
	}
	if gotShortcutTab != "6活跃" || !strings.Contains(gotShortcutBody, "*9体力：*3110/150") {
		t.Fatalf("快捷入口 180004 直接打开活跃页签异常: tab=%q body=%q", gotShortcutTab, gotShortcutBody)
	}
}
