package test

import (
	"encoding/binary"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tw_wind/config"
	"tw_wind/lib/app"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/protocol"
	"tw_wind/lib/storage"
)

func collectUITextMap(pkts []*protocol.Packet) map[int32]string {
	out := make(map[int32]string)
	for _, pkt := range pkts {
		if pkt.OpCode == protocol.OpUITextInjector && len(pkt.Elements) >= 4 {
			if wid, ok := pkt.GetInteger(1); ok {
				if txt, ok2 := pkt.GetString(3); ok2 {
					out[int32(wid)] = txt
				}
			}
		}
	}
	return out
}

func collectStyleFlagsMap(pkts []*protocol.Packet, formID int32) map[int32][]int32 {
	out := make(map[int32][]int32)
	for _, pkt := range pkts {
		if pkt.OpCode != protocol.OpUIForm || len(pkt.Elements) < 6 {
			continue
		}
		sub, _ := pkt.GetInteger(0)
		fid, _ := pkt.GetInteger(1)
		if sub != 2 || int32(fid) != formID {
			continue
		}
		cnt, ok := pkt.GetInteger(5)
		if !ok || cnt <= 0 {
			continue
		}
		idx := 6
		for i := 0; i < int(cnt) && idx+2 < len(pkt.Elements); i++ {
			wid, _ := pkt.GetInteger(idx)
			flagVal, _ := pkt.GetInteger(idx + 1)
			val, _ := pkt.GetInteger(idx + 2)
			if val != 0 {
				out[int32(wid)] = append(out[int32(wid)], int32(flagVal))
			}
			idx += 3
		}
	}
	return out
}

func uiContainsWidgetID(uiBytes []byte, widgetID int32) bool {
	var needle [4]byte
	binary.BigEndian.PutUint32(needle[:], uint32(widgetID))
	for i := 0; i+4 <= len(uiBytes); i++ {
		if uiBytes[i] == needle[0] && uiBytes[i+1] == needle[1] && uiBytes[i+2] == needle[2] && uiBytes[i+3] == needle[3] {
			return true
		}
	}
	return false
}

// TestSeePlayerInspectOnlineAndEquipDetails 验证通过 1608 打开查询玩家（Form 18）展示装备栏、形象外观、档案、页签切换、法宝魔魂与点击查看装备属性
func TestSeePlayerInspectOnlineAndEquipDetails(t *testing.T) {
	viewerSess, viewer, vcConn, vsConn := setupTestGameSession(t, app.SectShushan)
	defer vcConn.Close()
	defer vsConn.Close()
	recv := startPipePacketCollector(vcConn)

	targetSess, target, tcConn, tsConn := setupTestGameSession(t, app.SectBiyun)
	defer tcConn.Close()
	defer tsConn.Close()
	targetRecv := startPipePacketCollector(tcConn)

	target.AccountID = 9001
	target.CharID = 88002
	target.Name = "刀!"
	target.RaceCode = app.RaceDemon
	target.SectCode = app.SectBiyun
	target.SectID = 32
	target.SpriteID = 100414
	target.Level = 59
	target.Reincarnation = 1
	target.Title = "花海三客"
	target.Social.GuildName = "混子英雄"

	mount := &app.Mount{
		MountID:   101,
		Name:      "踏雪灵驹",
		SpriteID:  300101,
		IsRiding:  true,
		StatBonus: app.CombatStats{Speed: 20, MaxHP: 300},
	}
	target.Mounts = []*app.Mount{mount}
	target.CurrentMount = mount

	helmet, err := app.NewEquipmentItemFromTemplate(16550103, config.QualityImmortal)
	if err != nil || helmet == nil {
		t.Fatalf("创建测试头盔失败: %v", err)
	}
	helmet.Slot = app.EquipSlotHelmet
	target.Equipment.Slots[int16(app.EquipSlotHelmet)] = helmet

	weapon, err := app.NewEquipmentItemFromTemplate(1602050030, config.QualityFine)
	if err != nil || weapon == nil {
		t.Fatalf("创建测试武器失败: %v", err)
	}
	weapon.Slot = app.EquipSlotWeapon
	target.Equipment.Slots[int16(app.EquipSlotWeapon)] = weapon

	ring, err := app.NewEquipmentItemFromTemplate(907050124, config.QualityImmortal)
	if err != nil || ring == nil {
		t.Fatalf("创建测试戒指失败: %v", err)
	}
	ring.Slot = app.EquipSlotRingRgt
	target.Equipment.Slots[int16(app.EquipSlotRingRgt)] = ring

	ms := target.EnsureMohun()
	orb := app.NewMohunOrb(1, config.QualityImmortal)
	orb.Level = 5
	ms.Equipped[0] = orb
	ws := target.EnsureMartialSoul()
	ws.SlotStars[0] = 5
	target.RecalculateStats()

	app.OnlinePlayers.RegisterSession(target.AccountID, targetSess, target)
	defer app.OnlinePlayers.UnregisterSession(target.AccountID, targetSess, target)

	if viewer.CharID == target.CharID {
		viewer.CharID = 88001
	}

	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.SeePlayerFormBase).AddInt(target.CharID))
	openPkts := collectPacketsUntilIdle(recv, 80*time.Millisecond)
	targetOpenPkts := collectPacketsUntilIdle(targetRecv, 80*time.Millisecond)

	var gotInspectPrivateNotice bool
	for _, pkt := range targetOpenPkts {
		if pkt.OpCode == protocol.OpChat && len(pkt.Elements) >= 7 {
			ch, _ := pkt.GetInteger(1)
			sender, _ := pkt.GetString(4)
			rcpt, _ := pkt.GetString(5)
			msg, _ := pkt.GetString(6)
			if ch == 2001 && sender == "系统" && rcpt == target.Name && msg == "*0"+viewer.Name+"正在查看你的装备" {
				gotInspectPrivateNotice = true
			}
		}
	}
	if !gotInspectPrivateNotice {
		t.Fatalf("被查看方私聊频道(2001)未收到 *0 白字查看装备系统通知: pkts=%d", len(targetOpenPkts))
	}

	var gotAsset18, gotOpen18, gotFlags, gotOpen18Menu bool
	var equipPhotoCount int
	var equipPhotoPkt *protocol.Packet
	for _, pkt := range openPkts {
		if pkt.OpCode == protocol.OpMapAssets {
			if sub, ok := pkt.GetInteger(0); ok && sub == 44 {
				gotAsset18 = true
			}
		}
		if pkt.OpCode == protocol.OpUIForm {
			sub, _ := pkt.GetInteger(0)
			fid, _ := pkt.GetInteger(1)
			if sub == 1 && int32(fid) == app.SeePlayerFormID {
				gotOpen18 = true
				mc, _ := pkt.GetInteger(2)
				mspec, _ := pkt.GetString(3)
				if mc == 1 && mspec == "查看@1" {
					gotOpen18Menu = true
				}
			}
			if sub == 2 && int32(fid) == app.SeePlayerFormID {
				gotFlags = true
			}
		}
		if pkt.OpCode == protocol.OpAppearance {
			sub, _ := pkt.GetInteger(0)
			cid, _ := pkt.GetInteger(1)
			if sub == 3 && int32(cid) == target.CharID {
				equipPhotoCount++
				equipPhotoPkt = pkt
			}
		}
	}
	if !gotAsset18 || !gotOpen18 || !gotOpen18Menu || !gotFlags {
		t.Fatalf("查询玩家面板打开协议缺失: asset=%v open=%v menu=%v flags=%v", gotAsset18, gotOpen18, gotOpen18Menu, gotFlags)
	}
	if equipPhotoCount != 1 || equipPhotoPkt == nil {
		t.Fatalf("应仅下发一条合并的 1603 SubCmd 3 人物外观包: count=%d", equipPhotoCount)
	}

	flagsMap := collectStyleFlagsMap(openPkts, app.SeePlayerFormID)
	for _, eid := range []int32{app.SeePlayerEquipLeftTable, app.SeePlayerEquipMidTable, app.SeePlayerEquipRightTable} {
		foundFlag := false
		for _, fl := range flagsMap[eid] {
			if fl == (256 | 2048) {
				foundFlag = true
			}
		}
		if !foundFlag {
			t.Fatalf("装备格控件 %d 缺少 2304 (256|2048) 去框标志: got=%v", eid, flagsMap[eid])
		}
	}

	texts := collectUITextMap(openPkts)
	if texts[app.SeePlayerFormBase] != "查询玩家_@确定_@返回" {
		t.Fatalf("窗体标题异常: got=%q", texts[app.SeePlayerFormBase])
	}
	if texts[app.SeePlayerAvatarWidget] != "^100414@0@0@0" {
		t.Fatalf("中心人物形象控件文本异常: got=%q", texts[app.SeePlayerAvatarWidget])
	}
	wantPower := app.ComputePlayerPowerBreakdown(target).GrandTotal
	wantBadge := fmt.Sprintf("%%5961515@%d", app.StrengthBadgeFromPower(wantPower))
	if texts[app.SeePlayerBadgeTable] != wantBadge {
		t.Fatalf("实力徽章编码异常: got=%q want=%q", texts[app.SeePlayerBadgeTable], wantBadge)
	}
	if !strings.Contains(texts[app.SeePlayerInfoName], "刀!") ||
		!strings.Contains(texts[app.SeePlayerInfoRace], "妖族") ||
		!strings.Contains(texts[app.SeePlayerInfoTitle], "花海三客") ||
		!strings.Contains(texts[app.SeePlayerInfoSect], "碧云") ||
		!strings.Contains(texts[app.SeePlayerInfoSpouse], "无") ||
		!strings.Contains(texts[app.SeePlayerInfoLevel], "59") ||
		!strings.Contains(texts[app.SeePlayerInfoReinc], "1转") ||
		!strings.Contains(texts[app.SeePlayerInfoPower], fmt.Sprintf("%d", wantPower)) ||
		!strings.Contains(texts[app.SeePlayerInfoGuild], "混子英雄") {
		t.Fatalf("人物信息文本不匹配: %+v", texts)
	}

	leftCells := strings.Split(texts[app.SeePlayerEquipLeftTable], "_@")
	rightCells := strings.Split(texts[app.SeePlayerEquipRightTable], "_@")
	midCells := strings.Split(texts[app.SeePlayerEquipMidTable], "_@")
	if len(leftCells) != 6 || len(rightCells) != 9 || len(midCells) != 1 {
		t.Fatalf("装备槽数量异常: left=%d mid=%d right=%d", len(leftCells), len(midCells), len(rightCells))
	}
	if leftCells[0] != "%5801616@0@20@0" || !strings.HasPrefix(leftCells[1], "#") || !strings.Contains(leftCells[1], "@0@0@") || !strings.HasPrefix(leftCells[2], "#") {
		t.Fatalf("左装备栏单元格内容异常: %v", leftCells)
	}
	if !strings.HasPrefix(rightCells[7], "#") || !strings.Contains(rightCells[7], "@0@0@") || rightCells[8] != "%5801616@15@20@0" {
		t.Fatalf("右装备栏单元格内容异常: %v", rightCells)
	}

	// 未选择菜单“查看”(actionCode=0) 时不应直接下发 1032 详情；选择菜单“查看”(actionCode=1) 后再下发 OpItemDetail
	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).
		AddShort(2).AddInt(app.SeePlayerEquipLeftTable).AddInt(0).AddInt(int32(helmet.InstanceID)).
		AddByte(0).AddByte(0).AddByte(0).AddByte(0).AddShort(1))
	noActionPkts := collectPacketsUntilIdle(recv, 40*time.Millisecond)
	for _, pkt := range noActionPkts {
		if pkt.OpCode == protocol.OpItemDetail {
			t.Fatalf("未选择查看菜单时不应直接弹出 1032 详情")
		}
	}

	// 点击菜单「查看」(actionCode=1) 后应下发 OpItemDetail 展示头盔详情
	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).
		AddShort(2).AddInt(app.SeePlayerEquipLeftTable).AddInt(0).AddInt(int32(helmet.InstanceID)).
		AddByte(0).AddByte(0).AddByte(1).AddByte(0).AddShort(1))
	helmetDetailPkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	var gotHelmetDetail bool
	for _, pkt := range helmetDetailPkts {
		if pkt.OpCode == protocol.OpItemDetail {
			if desc, ok := pkt.GetString(2); ok && strings.Contains(desc, helmet.Name) {
				gotHelmetDetail = true
			}
		}
	}
	if !gotHelmetDetail {
		t.Fatalf("点击对方头盔查看菜单未返回 1032 详情")
	}

	// 点击左侧未穿戴护肩（下标 0）应下发 2023 提示尚未穿戴装备
	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).
		AddShort(2).AddInt(app.SeePlayerEquipLeftTable).AddInt(20).AddInt(0).
		AddByte(0).AddByte(0).AddByte(0).AddByte(0).AddShort(0))
	emptySlotPkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	if !hasFloatingNotice(emptySlotPkts, "尚未穿戴装备") {
		t.Fatalf("点击空装备槽未收到提示")
	}

	// 点击右侧饰品格查看菜单（actionCode=1，下标 7）应下发 1032 展示戒指属性
	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).
		AddShort(2).AddInt(app.SeePlayerEquipRightTable).AddInt(0).AddInt(int32(ring.InstanceID)).
		AddByte(0).AddByte(0).AddByte(1).AddByte(0).AddShort(7))
	ringDetailPkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	var gotRingDetail bool
	for _, pkt := range ringDetailPkts {
		if pkt.OpCode == protocol.OpItemDetail {
			if desc, ok := pkt.GetString(2); ok && strings.Contains(desc, ring.Name) {
				gotRingDetail = true
			}
		}
	}
	if !gotRingDetail {
		t.Fatalf("点击对方饰品槽位未返回 1032 详情")
	}

	// 切换至事迹页签、坐骑页签（验证共用只读视图与坐骑详情）再切回基本页签，且切换页签不重复发送查看装备私聊通知
	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.SeePlayerTabDeeds))
	deedsTexts := collectUITextMap(collectPacketsUntilIdle(recv, 60*time.Millisecond))
	if !strings.Contains(deedsTexts[app.SeePlayerSubBody], "人物事迹") || !strings.Contains(deedsTexts[app.SeePlayerSubBody], fmt.Sprintf("%d", wantPower)) {
		t.Fatalf("事迹页签内容异常: %q", deedsTexts[app.SeePlayerSubBody])
	}

	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.SeePlayerTabMount))
	mountPkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	mountTexts := collectUITextMap(mountPkts)
	if !strings.Contains(mountTexts[app.SeePlayerPetMountInfo1], "踏雪灵驹") || !strings.Contains(mountTexts[app.SeePlayerPetMountTable], "踏雪灵驹") {
		t.Fatalf("坐骑共用只读视图内容异常: %+v", mountTexts)
	}
	var mountUIBytes []byte
	for _, pkt := range mountPkts {
		if pkt.OpCode == protocol.OpMapAssets {
			if raw, ok := pkt.GetBytes(2); ok {
				mountUIBytes = app.UnzipStoredBytes(raw)
			}
		}
	}
	if uiContainsWidgetID(mountUIBytes, app.PetMountBtnRide) {
		t.Fatalf("查询玩家坐骑页签不应包含骑乘操作按钮")
	}

	// 点击坐骑行进入只读坐骑详情并按返回退回坐骑页签
	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).
		AddShort(2).AddInt(app.SeePlayerPetMountTable).AddInt(20).AddInt(1).
		AddByte(0).AddByte(0).AddByte(0).AddByte(0).AddShort(0))
	mountDetailTexts := collectUITextMap(collectPacketsUntilIdle(recv, 60*time.Millisecond))
	if !strings.Contains(mountDetailTexts[app.SeePlayerSubBody], "坐骑属性详情") || !strings.Contains(mountDetailTexts[app.SeePlayerSubBody], "踏雪灵驹") {
		t.Fatalf("坐骑详情子页内容异常: %+v", mountDetailTexts)
	}
	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.SeePlayerSoftRight))
	backMountTexts := collectUITextMap(collectPacketsUntilIdle(recv, 60*time.Millisecond))
	if !strings.Contains(backMountTexts[app.SeePlayerPetMountTable], "踏雪灵驹") {
		t.Fatalf("从坐骑详情返回坐骑页签失败: %+v", backMountTexts)
	}

	// 切换至宠物页签并点击进入宠物详情再返回
	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.SeePlayerTabPet))
	petTexts := collectUITextMap(collectPacketsUntilIdle(recv, 60*time.Millisecond))
	if !strings.Contains(petTexts[app.SeePlayerPetMountInfo1], "暂无出战") || !strings.Contains(petTexts[app.SeePlayerPetMountTable], "出战宠物栏") {
		t.Fatalf("宠物共用只读视图内容异常: %+v", petTexts)
	}
	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).
		AddShort(2).AddInt(app.SeePlayerPetMountTable).AddInt(20).AddInt(1).
		AddByte(0).AddByte(0).AddByte(0).AddByte(0).AddShort(0))
	petDetailTexts := collectUITextMap(collectPacketsUntilIdle(recv, 60*time.Millisecond))
	if !strings.Contains(petDetailTexts[app.SeePlayerSubBody], "宠物与修炼详情") {
		t.Fatalf("宠物详情子页内容异常: %+v", petDetailTexts)
	}

	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.SeePlayerTabBasic))
	_ = collectPacketsUntilIdle(recv, 60*time.Millisecond)
	if extraTargetPkts := collectPacketsUntilIdle(targetRecv, 40*time.Millisecond); len(extraTargetPkts) != 0 {
		t.Fatalf("切回基本页签不应重复发送查看装备通知: got=%d", len(extraTargetPkts))
	}

	// 进入法宝魔魂（Form 360 复用模式，保留 Form 18 在栈底）：验证顶部双页签、去背包与5按钮、可切法宝/宠物、可点魔魂详情并顺畅返回
	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.SeePlayerBtnMohun))
	mohunOpenPkts := collectPacketsUntilIdle(recv, 80*time.Millisecond)
	mohunTexts := collectUITextMap(mohunOpenPkts)
	var mohunInspectUI []byte
	var closedForm18Early, openedForm360, openedForm360Menu, gotMohunPhoto bool
	for _, pkt := range mohunOpenPkts {
		if pkt.OpCode == protocol.OpMapAssets {
			if raw, ok := pkt.GetBytes(2); ok {
				mohunInspectUI = app.UnzipStoredBytes(raw)
			}
		}
		if pkt.OpCode == protocol.OpUIForm {
			sub, _ := pkt.GetInteger(0)
			fid, _ := pkt.GetInteger(1)
			if sub == 5 && int32(fid) == app.SeePlayerFormID {
				closedForm18Early = true
			}
			if sub == 1 && int32(fid) == app.MohunFormID {
				openedForm360 = true
				mc, _ := pkt.GetInteger(2)
				mspec, _ := pkt.GetString(3)
				if mc == 1 && mspec == "查看@1" {
					openedForm360Menu = true
				}
			}
		}
		if pkt.OpCode == protocol.OpAppearance {
			sub, _ := pkt.GetInteger(0)
			cid, _ := pkt.GetInteger(1)
			if sub == 3 && int32(cid) == target.CharID {
				gotMohunPhoto = true
			}
		}
	}
	if closedForm18Early || !openedForm360 || !openedForm360Menu || !gotMohunPhoto {
		t.Fatalf("打开法宝魔魂 Form 360 状态异常: closed18=%v open360=%v menu=%v photo=%v", closedForm18Early, openedForm360, openedForm360Menu, gotMohunPhoto)
	}
	if !uiContainsWidgetID(mohunInspectUI, app.MohunInspectTabMohun) ||
		!uiContainsWidgetID(mohunInspectUI, app.MohunInspectTabTalisman) ||
		!uiContainsWidgetID(mohunInspectUI, app.MohunAvatarWidget) ||
		!uiContainsWidgetID(mohunInspectUI, app.MohunEquipTable) {
		t.Fatalf("法宝魔魂复用页缺少魔魂/法宝或核心展示控件")
	}
	for _, forbiddenID := range []int32{
		app.MohunTabPlayer,
		app.MohunTabPet,
		app.MohunBagTable,
		app.MohunBtnExpand,
		app.MohunBtnSellAll,
		app.MohunBtnExchange,
		app.MohunBtnHunt,
		app.MohunBtnSort,
	} {
		if uiContainsWidgetID(mohunInspectUI, forbiddenID) {
			t.Fatalf("查看他人法宝魔魂页不应包含人物/宠物页签、背包或操作按钮 %d", forbiddenID)
		}
	}
	if mohunTexts[app.MohunAvatarWidget] != "^100414@0@0@0" {
		t.Fatalf("魔魂人物头像注入异常（末位须为0）: got=%q", mohunTexts[app.MohunAvatarWidget])
	}
	mohunEquipCells := strings.Split(mohunTexts[app.MohunEquipTable], "_@")
	if len(mohunEquipCells) != app.MohunEquipSlotCount || !strings.Contains(mohunEquipCells[0], fmt.Sprintf("@0@0@%d", orb.InstanceID)) || mohunEquipCells[1] != "&" {
		t.Fatalf("魔魂装配格内容异常: %v", mohunEquipCells)
	}

	// 切到「法宝」页签查看说明，再切回「魔魂」页签
	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.MohunInspectTabTalisman))
	talismanTexts := collectUITextMap(collectPacketsUntilIdle(recv, 60*time.Millisecond))
	if !strings.Contains(talismanTexts[app.MohunSubBody], "暂未实现") {
		t.Fatalf("法宝页签说明文本异常: %q", talismanTexts[app.MohunSubBody])
	}
	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.MohunInspectTabMohun))
	backMohunTexts := collectUITextMap(collectPacketsUntilIdle(recv, 60*time.Millisecond))
	if backMohunTexts[app.MohunInspectTabMohun] != "6魔魂" {
		t.Fatalf("切回魔魂页签失败: %+v", backMohunTexts)
	}

	// 未选择「查看」菜单(actionCode=0)时不应直接跳进魔魂详情页
	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).
		AddShort(2).AddInt(app.MohunEquipTable).AddInt(0).AddInt(int32(orb.InstanceID)).
		AddByte(0).AddByte(0).AddByte(0).AddByte(0).AddShort(0))
	if preClickPkts := collectPacketsUntilIdle(recv, 40*time.Millisecond); len(preClickPkts) != 0 {
		t.Fatalf("未点击查看菜单时不应直接切换魔魂详情页: got=%d", len(preClickPkts))
	}

	// 点击「查看」菜单(actionCode=1)进入魔魂详情页，再按返回依次回到魔魂页、查询玩家主页、关闭 Form 18
	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).
		AddShort(2).AddInt(app.MohunEquipTable).AddInt(0).AddInt(int32(orb.InstanceID)).
		AddByte(0).AddByte(0).AddByte(1).AddByte(0).AddShort(0))
	orbDetailPkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	orbDetailTexts := collectUITextMap(orbDetailPkts)
	var orbDetailUI []byte
	for _, pkt := range orbDetailPkts {
		if pkt.OpCode == protocol.OpMapAssets {
			if raw, ok := pkt.GetBytes(2); ok {
				orbDetailUI = app.UnzipStoredBytes(raw)
			}
		}
	}
	if orbDetailTexts[app.MohunFormBase] != "魔魂属性_@_@返回" ||
		!strings.Contains(string(orbDetailUI), "蚩尤之魂") ||
		!strings.Contains(string(orbDetailUI), "5/10 级") {
		t.Fatalf("点击魔魂珠未打开完整魔魂详情页: texts=%+v ui=%q", orbDetailTexts, string(orbDetailUI))
	}

	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.MohunSoftRight))
	returnMohunTexts := collectUITextMap(collectPacketsUntilIdle(recv, 60*time.Millisecond))
	if returnMohunTexts[app.MohunInspectTabMohun] != "6魔魂" {
		t.Fatalf("从魔魂详情页返回魔魂复用页失败: %+v", returnMohunTexts)
	}

	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.MohunSoftRight))
	close360Pkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	var closedForm360 bool
	for _, pkt := range close360Pkts {
		if pkt.OpCode == protocol.OpUIForm {
			sub, _ := pkt.GetInteger(0)
			fid, _ := pkt.GetInteger(1)
			if sub == 5 && int32(fid) == app.MohunFormID {
				closedForm360 = true
			}
		}
	}
	if !closedForm360 {
		t.Fatalf("从法宝魔魂返回未关闭 Form 360")
	}

	// 确认 Form 18 仍在栈底可用，再次按返回关闭 Form 18
	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.SeePlayerSoftRight))
	closePkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	var closedForm18 bool
	for _, pkt := range closePkts {
		if pkt.OpCode == protocol.OpUIForm {
			sub, _ := pkt.GetInteger(0)
			fid, _ := pkt.GetInteger(1)
			if sub == 5 && int32(fid) == app.SeePlayerFormID {
				closedForm18 = true
			}
		}
	}
	if !closedForm18 {
		t.Fatalf("点击返回未关闭 Form 18")
	}
}

// TestSeePlayerSocialActionsAndOfflineLookup 验证按名称查看玩家、好友黑名单交互及从 SQLite 存档查看离线玩家装备
func TestSeePlayerSocialActionsAndOfflineLookup(t *testing.T) {
	store, err := storage.OpenSQLite(filepath.Join(t.TempDir(), "see_player.db"))
	if err != nil {
		t.Fatalf("初始化临时数据库失败: %v", err)
	}
	defer store.Close()

	prevStore := app.GlobalStore
	app.GlobalStore = store
	defer func() { app.GlobalStore = prevStore }()

	acc, err := store.CreateAccount("inspect_offline_acc", "123456")
	if err != nil {
		t.Fatalf("创建测试账号失败: %v", err)
	}

	offlinePlayer := app.NewPlayer(nil, acc.AccountID, 0, 0, "隐世散仙", 41, 1, 100411)
	offlinePlayer.Level = 80
	offlinePlayer.MapID = tw_map.ChanganMapID
	sword, err := app.NewEquipmentItemFromTemplate(1602050030, config.QualityImmortal)
	if err != nil || sword == nil {
		t.Fatalf("创建离线测试武器失败: %v", err)
	}
	sword.Slot = app.EquipSlotWeapon
	offlinePlayer.Equipment.Slots[int16(app.EquipSlotWeapon)] = sword
	offlinePlayer.RecalculateStats()

	rec, err := offlinePlayer.ToRecord()
	if err != nil {
		t.Fatalf("序列化离线玩家失败: %v", err)
	}
	created, err := store.CreateCharacter(acc.AccountID, 0, rec)
	if err != nil {
		t.Fatalf("保存离线玩家失败: %v", err)
	}
	offlineID := created.CharID

	viewerSess, viewer, vcConn, vsConn := setupTestGameSession(t, app.SectShushan)
	defer vcConn.Close()
	defer vsConn.Close()
	recv := startPipePacketCollector(vcConn)

	viewer.CharID = offlineID + 100
	viewer.Name = "寻仙客"

	// 通过玩家名称打开离线角色查看界面
	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).
		AddShort(2).AddInt(app.SeePlayerFormBase).AddInt(0).AddInt(0).AddInt(0).AddInt(0).AddInt(0).AddString("隐世散仙"))
	openPkts := collectPacketsUntilIdle(recv, 80*time.Millisecond)
	texts := collectUITextMap(openPkts)
	if !strings.Contains(texts[app.SeePlayerInfoName], "隐世散仙") || !strings.Contains(texts[app.SeePlayerInfoLevel], "80") {
		t.Fatalf("按名称加载离线玩家失败: %+v", texts)
	}

	leftCells := strings.Split(texts[app.SeePlayerEquipLeftTable], "_@")
	if len(leftCells) != 6 || !strings.HasPrefix(leftCells[2], "#") {
		t.Fatalf("离线玩家武器槽未正确渲染: %v", leftCells)
	}

	// 点击离线玩家武器查看菜单（actionCode=1，下标 2）可正常查阅武器详情
	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).
		AddShort(2).AddInt(app.SeePlayerEquipLeftTable).AddInt(0).AddInt(int32(sword.InstanceID)).
		AddByte(0).AddByte(0).AddByte(1).AddByte(0).AddShort(2))
	swordPkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	var gotSwordDetail bool
	for _, pkt := range swordPkts {
		if pkt.OpCode == protocol.OpItemDetail {
			if desc, ok := pkt.GetString(2); ok && strings.Contains(desc, sword.Name) {
				gotSwordDetail = true
			}
		}
	}
	if !gotSwordDetail {
		t.Fatalf("点击离线玩家武器槽未返回详情")
	}

	// 验证加为好友、加黑名单、私聊与赠送礼物交互
	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.SeePlayerBtnFriend))
	friendPkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	if !hasFloatingNotice(friendPkts, "加为好友") || len(viewer.Social.Friends) != 1 || viewer.Social.Friends[0] != offlineID {
		t.Fatalf("加为好友逻辑异常: friends=%v", viewer.Social.Friends)
	}

	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.SeePlayerBtnBlock))
	blockPkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	if !hasFloatingNotice(blockPkts, "加入黑名单") || len(viewer.Social.Friends) != 0 || len(viewer.Social.Blacklist) != 1 || viewer.Social.Blacklist[0] != offlineID {
		t.Fatalf("加黑名单逻辑异常: friends=%v blacklist=%v", viewer.Social.Friends, viewer.Social.Blacklist)
	}

	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.SeePlayerBtnGift))
	giftPkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	if !hasFloatingNotice(giftPkts, "暂未开放") {
		t.Fatalf("赠送礼物提示未下发")
	}

	viewerSess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.SeePlayerBtnChat))
	chatPkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	var closed18ForChat, opened21, pushed21Assets bool
	for _, pkt := range chatPkts {
		if pkt.OpCode == protocol.OpMapAssets {
			if sub, ok := pkt.GetInteger(0); ok && sub == 44 {
				pushed21Assets = true
			}
		}
		if pkt.OpCode == protocol.OpUIForm {
			sub, _ := pkt.GetInteger(0)
			fid, _ := pkt.GetInteger(1)
			if sub == 5 && int32(fid) == app.SeePlayerFormID {
				closed18ForChat = true
			}
			if sub == 1 && int32(fid) == app.PrivateChatFormID {
				opened21 = true
			}
		}
	}
	chatTexts := collectUITextMap(chatPkts)
	if !closed18ForChat || !opened21 || pushed21Assets || chatTexts[app.PrivateChatTargetInputID] != "隐世散仙" {
		t.Fatalf("私聊跳转协议异常: closed18=%v opened21=%v pushedAssets=%v texts=%+v", closed18ForChat, opened21, pushed21Assets, chatTexts)
	}
}

// TestPetMountPanelSharedWithSeePlayer 验证正常打开宠物/坐骑（190000 -> Form 190）与查询玩家共用界面结构、详情查看及本人骑乘切换
func TestPetMountPanelSharedWithSeePlayer(t *testing.T) {
	sess, player, cConn, sConn := setupTestGameSession(t, app.SectShushan)
	defer cConn.Close()
	defer sConn.Close()
	recv := startPipePacketCollector(cConn)

	mount := &app.Mount{
		MountID:   201,
		Name:      "九天玄鹤",
		SpriteID:  300201,
		IsRiding:  false,
		StatBonus: app.CombatStats{Speed: 25, MaxHP: 400},
	}
	player.Mounts = []*app.Mount{mount}

	// 正常通过 190000 extra=2 打开坐骑面板
	sess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.PetMountMenuResource).AddInt(2))
	openPkts := collectPacketsUntilIdle(recv, 80*time.Millisecond)
	texts := collectUITextMap(openPkts)
	if !strings.Contains(texts[app.PetMountTable], "九天玄鹤") || !strings.Contains(texts[app.PetMountInfo2], "休息中") {
		t.Fatalf("本人坐骑面板内容异常: %+v", texts)
	}

	// 点击骑乘/休息按钮切换骑乘状态并确认属性生效
	sess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.PetMountBtnRide))
	ridePkts := collectPacketsUntilIdle(recv, 80*time.Millisecond)
	if !hasFloatingNotice(ridePkts, "已骑乘") || player.CurrentMount != mount || !mount.IsRiding {
		t.Fatalf("骑乘切换失败: cur=%v riding=%v", player.CurrentMount, mount.IsRiding)
	}

	// 点击坐骑表格进入详情页并按返回回到坐骑主页，再切宠物页签并关闭
	sess.Dispatch(protocol.NewPacket(protocol.OpUIForm).
		AddShort(2).AddInt(app.PetMountTable).AddInt(20).AddInt(1).
		AddByte(0).AddByte(0).AddByte(0).AddByte(0).AddShort(0))
	detailTexts := collectUITextMap(collectPacketsUntilIdle(recv, 60*time.Millisecond))
	if !strings.Contains(detailTexts[app.PetMountSubBody], "九天玄鹤") || !strings.Contains(detailTexts[app.PetMountSubBody], "骑乘中") {
		t.Fatalf("本人坐骑详情页异常: %+v", detailTexts)
	}

	sess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.PetMountSoftRight))
	_ = collectPacketsUntilIdle(recv, 60*time.Millisecond)
	sess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.PetMountTabPet))
	petTexts := collectUITextMap(collectPacketsUntilIdle(recv, 60*time.Millisecond))
	if !strings.Contains(petTexts[app.PetMountTable], "出战宠物栏") {
		t.Fatalf("本人宠物页签异常: %+v", petTexts)
	}

	sess.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.PetMountSoftRight))
	closePkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	var closed190 bool
	for _, pkt := range closePkts {
		if pkt.OpCode == protocol.OpUIForm {
			sub, _ := pkt.GetInteger(0)
			fid, _ := pkt.GetInteger(1)
			if sub == 5 && int32(fid) == app.PetMountFormID {
				closed190 = true
			}
		}
	}
	if !closed190 {
		t.Fatalf("关闭 Form 190 失败")
	}
}
