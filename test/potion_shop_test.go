package test

import (
	"net"
	"strings"
	"testing"
	"time"

	"tw_wind/config"
	"tw_wind/lib/app"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

func startPipePacketCollector(conn net.Conn) <-chan *protocol.Packet {
	ch := make(chan *protocol.Packet, 256)
	go func() {
		defer close(ch)
		for {
			pkt, err := protocol.ReadFrame(conn)
			if err != nil {
				return
			}
			ch <- pkt
		}
	}()
	return ch
}

func collectPacketsUntilIdle(ch <-chan *protocol.Packet, idle time.Duration) []*protocol.Packet {
	var out []*protocol.Packet
	timer := time.NewTimer(idle)
	defer timer.Stop()
	for {
		select {
		case pkt, ok := <-ch:
			if !ok {
				return out
			}
			out = append(out, pkt)
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(idle)
		case <-timer.C:
			return out
		}
	}
}

// TestBattleUnitPacketsSendAvatarIDAcrossModes 验证单人战斗、组队战斗与切磋下发的 1048 参战包均携带角色头像编码而非门派编号
func TestBattleUnitPacketsSendAvatarIDAcrossModes(t *testing.T) {
	app.ResetMultiplayerStateForTest()
	defer app.ResetMultiplayerStateForTest()

	sess, player, clientConn, serverConn := setupTestGameSession(t, app.SectShushan)
	defer clientConn.Close()
	defer serverConn.Close()
	recv := startPipePacketCollector(clientConn)

	wantAvatar := app.ResolvePlayerAvatarID(player.SpriteID, player.RaceCode, player.Gender)
	if wantAvatar <= 0 {
		t.Fatalf("主角头像编码解析异常: %d", wantAvatar)
	}

	sess.StartBattleWithEnemies(nil, []app.BattleEnemyCombatant{
		{ID: 70001, Position: 1, Name: "人形试炼弟子", ModelID: 100411, Level: 10, HP: 500, MaxHP: 500},
		{ID: 70002, Position: 2, Name: "木桩", ModelID: 430203, Level: 10, HP: 500, MaxHP: 500},
	})
	soloPkts := collectPacketsUntilIdle(recv, 80*time.Millisecond)
	soloAvatars := make(map[int32]int16)
	for _, pkt := range soloPkts {
		if pkt.OpCode == protocol.OpBattleUnit {
			eid, _ := pkt.GetInt(0)
			avatar, _ := pkt.GetShort(6)
			soloAvatars[eid] = avatar
		}
	}
	if soloAvatars[player.CharID] != wantAvatar {
		t.Fatalf("单人战斗玩家头像编码异常: got=%d want=%d", soloAvatars[player.CharID], wantAvatar)
	}
	if soloAvatars[70001] != 11 {
		t.Fatalf("单人战斗人形怪物头像编码异常: got=%d want=11", soloAvatars[70001])
	}
	if soloAvatars[70002] != 0 {
		t.Fatalf("单人战斗普通怪物头像编码应为 0: got=%d", soloAvatars[70002])
	}

	sess1, p1, q1, _ := newPipeChatSession(t, 8301, 8301, "组队男侠", 2)
	sess2, p2, q2, _ := newPipeChatSession(t, 8302, 8302, "组队女仙", 2)
	p2.Gender = 2
	p2.RaceCode = app.RaceDemon
	p2.SpriteID = 200222
	p2.SectCode = app.SectWushuang
	p2.SectID = 12

	sess1.Dispatch(teamCmdPacket(0, p1.CharID))
	q1.waitForOpCode(t, protocol.OpTeamRoster)
	sess1.Dispatch(teamCmdPacket(2, p2.CharID))
	q1.waitUntil(t, func(p *protocol.Packet) bool { return p.OpCode == protocol.OpChat })
	q2.waitForOpCode(t, protocol.OpTeamControl)
	sess2.Dispatch(teamCmdPacket(3, p1.CharID))
	q2.waitForOpCode(t, protocol.OpTeamRoster)
	q1.waitForOpCode(t, protocol.OpTeamRoster)
	q2.waitUntil(t, func(p *protocol.Packet) bool {
		return p.OpCode == protocol.OpTeamControl && len(p.Elements) >= 2 && p.Elements[0].Value == int16(17)
	})

	if !sess1.StartBattleWithEnemies(nil, []app.BattleEnemyCombatant{
		{ID: 70002, Position: 1, Name: "试炼妖将", ModelID: 200222, Level: 10, HP: 500, MaxHP: 500},
	}) {
		t.Fatalf("组队战斗开启失败")
	}
	teamUnits := collectBattleUnits(t, q1, 3)
	teamAvatars := make(map[int32]int16)
	for _, u := range teamUnits {
		eid, _ := u.GetInt(0)
		avatar, _ := u.GetShort(6)
		teamAvatars[eid] = avatar
	}
	wantP1Avatar := app.ResolvePlayerAvatarID(p1.SpriteID, p1.RaceCode, p1.Gender)
	wantP2Avatar := app.ResolvePlayerAvatarID(p2.SpriteID, p2.RaceCode, p2.Gender)
	if teamAvatars[p1.CharID] != wantP1Avatar || teamAvatars[p2.CharID] != wantP2Avatar {
		t.Fatalf("组队战斗玩家头像编码不符: p1=(%d vs %d), p2=(%d vs %d)",
			teamAvatars[p1.CharID], wantP1Avatar, teamAvatars[p2.CharID], wantP2Avatar)
	}
	if teamAvatars[70002] != 22 {
		t.Fatalf("组队战斗人形怪物头像编码异常: got=%d want=22", teamAvatars[70002])
	}

	sp1 := newSparTestSession(t, 8401, 8401, "切磋男主", 41, app.SectShushan, app.RaceFeather)
	defer sp1.close()
	sp2 := newSparTestSession(t, 8402, 8402, "切磋女主", 12, app.SectWushuang, app.RaceDemon)
	defer sp2.close()
	sp2.player.Gender = 2
	sp2.player.SpriteID = 200123

	sp1.session.SyncSceneForTest()
	sp2.session.SyncSceneForTest()
	sp1.session.Dispatch(protocol.NewPacket(protocol.OpSparPacket).AddByte(2).AddInt(sp1.player.CharID).AddInt(sp2.player.CharID))
	sp2.waitMatch(t, 0, "收到切磋邀请", func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetByte(0)
		return pkt.OpCode == protocol.OpSparPacket && sub == 1
	})
	sp2.session.Dispatch(protocol.NewPacket(protocol.OpSparPacket).AddByte(5).AddInt(sp1.player.CharID).AddInt(sp1.player.CharID))

	sparUnits := make(map[int32]int16)
	cursor := 0
	for len(sparUnits) < 2 {
		unitPkt, nextIdx := sp1.waitMatch(t, cursor, "切磋 1048 参战单位", func(pkt *protocol.Packet) bool {
			return pkt.OpCode == protocol.OpBattleUnit
		})
		cursor = nextIdx
		uid, _ := unitPkt.GetInt(14)
		avatar, _ := unitPkt.GetShort(6)
		sparUnits[uid] = avatar
	}
	wantS1Avatar := app.ResolvePlayerAvatarID(sp1.player.SpriteID, sp1.player.RaceCode, sp1.player.Gender)
	wantS2Avatar := app.ResolvePlayerAvatarID(sp2.player.SpriteID, sp2.player.RaceCode, sp2.player.Gender)
	if sparUnits[sp1.player.CharID] != wantS1Avatar || sparUnits[sp2.player.CharID] != wantS2Avatar {
		t.Fatalf("切磋战斗头像编码异常: s1=(%d vs %d), s2=(%d vs %d)",
			sparUnits[sp1.player.CharID], wantS1Avatar, sparUnits[sp2.player.CharID], wantS2Avatar)
	}
}

// TestPotionShopPurchaseSyncAndOutOfBattleUse 验证长安回春药铺售卖红蓝药、1008 下发可用规则 3140 与战外使用流程
func TestPotionShopPurchaseSyncAndOutOfBattleUse(t *testing.T) {
	shopNPC, ok := npc.GetNPC(70063)
	if !ok || shopNPC == nil || shopNPC.Shop == nil {
		t.Fatalf("未找到长安回春药铺 NPC 70063")
	}
	if shopNPC.MapID != tw_map.ChanganMapID || shopNPC.X != 14 || shopNPC.Y != 48 {
		t.Fatalf("药店老板坐标异常: map=%d x=%d y=%d", shopNPC.MapID, shopNPC.X, shopNPC.Y)
	}
	changanMap := tw_map.NewChanganCityMap()
	if !changanMap.InBounds(shopNPC.X, shopNPC.Y) || changanMap.IsObstacle(shopNPC.X, shopNPC.Y) {
		t.Fatalf("药店老板所在坐标 (%d,%d) 不可通行", shopNPC.X, shopNPC.Y)
	}
	if len(shopNPC.Shop.Goods) != len(config.PotionCatalog) {
		t.Fatalf("药铺商品数量异常: got=%d want=%d", len(shopNPC.Shop.Goods), len(config.PotionCatalog))
	}

	sess, player, clientConn, serverConn := setupTestGameSession(t, app.SectShushan)
	defer clientConn.Close()
	defer serverConn.Close()
	recv := startPipePacketCollector(clientConn)

	player.MapID = tw_map.ChanganMapID
	player.X = shopNPC.X
	player.Y = shopNPC.Y
	player.Wealth.SilverCoins = 10000
	player.RecalculateStats()

	sess.Dispatch(protocol.NewPacket(protocol.OpItemDetail).AddByte(1).AddInt(config.PotionLargeHPID))
	sess.Dispatch(protocol.NewPacket(protocol.OpItemDetail).AddByte(1).AddInt(config.PotionSmallMPID))
	detailPkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	var gotHPDetail, gotMPDetail bool
	for _, pkt := range detailPkts {
		if pkt.OpCode == protocol.OpItemDetail {
			pid, _ := pkt.GetInt(1)
			desc, _ := pkt.GetString(2)
			if pid == config.PotionLargeHPID && strings.Contains(desc, "恢复气血 +5000") {
				gotHPDetail = true
			}
			if pid == config.PotionSmallMPID && strings.Contains(desc, "恢复法力 +500") {
				gotMPDetail = true
			}
		}
	}
	if !gotHPDetail || !gotMPDetail {
		t.Fatalf("药品详情查询返回异常: hp=%v mp=%v", gotHPDetail, gotMPDetail)
	}

	if err := npc.DispatchPurchase(sess, 70063, config.PotionLargeHPID, 1); err != nil {
		t.Fatalf("购买九转回春丹失败: %v", err)
	}
	if err := npc.DispatchPurchase(sess, 70063, config.PotionSmallMPID, 2); err != nil {
		t.Fatalf("购买回气丹失败: %v", err)
	}
	if player.Wealth.SilverCoins != 9200 {
		t.Fatalf("购药银两扣除异常: got=%d want=9200", player.Wealth.SilverCoins)
	}

	buyPkts := collectPacketsUntilIdle(recv, 80*time.Millisecond)
	userRules := make(map[int32]int16)
	monopolies := make(map[int32]int16)
	reqPros := make(map[int32]int32)
	for _, pkt := range buyPkts {
		if pkt.OpCode == protocol.OpInventorySync && len(pkt.Elements) >= 17 {
			pid, _ := pkt.GetInt(10)
			mono, _ := pkt.GetShort(12)
			rule, _ := pkt.GetShort(13)
			reqPro, _ := pkt.GetInt(16)
			monopolies[pid] = mono
			userRules[pid] = rule
			reqPros[pid] = reqPro
		}
	}
	if userRules[config.PotionLargeHPID] != 3140 || userRules[config.PotionSmallMPID] != 3140 {
		t.Fatalf("药品 1008 同步使用规则标记应为 3140: got=%v", userRules)
	}
	if monopolies[config.PotionLargeHPID] != 0x80 || monopolies[config.PotionSmallMPID] != 0x80 {
		t.Fatalf("药品 1008 叠堆标记 ucMonopoly (下标 12) 应为 0x80: got=%v", monopolies)
	}
	if reqPros[config.PotionLargeHPID] != 0 || reqPros[config.PotionSmallMPID] != 0 {
		t.Fatalf("药品 1008 reqPro (下标 16) 应为 0: got=%v", reqPros)
	}

	hpItem, _, okHP := player.FindBagItem(int64(config.PotionLargeHPID))
	mpItem, _, okMP := player.FindBagItem(int64(config.PotionSmallMPID))
	if !okHP || hpItem == nil || !okMP || mpItem == nil {
		t.Fatalf("购买后的红蓝药品未进入随身背包")
	}

	player.HP = player.TotalStats.MaxHP
	player.MP = player.TotalStats.MaxMP
	sess.Dispatch(protocol.NewPacket(protocol.OpInventoryAction).AddShort(4).AddInt(int32(hpItem.InstanceID)))
	_ = collectPacketsUntilIdle(recv, 60*time.Millisecond)
	if _, _, stillHave := player.FindBagItem(int64(config.PotionLargeHPID)); !stillHave {
		t.Fatalf("气血与法力均满时使用红药不应被消耗")
	}

	player.HP = 10
	player.MP = 20
	sess.Dispatch(protocol.NewPacket(protocol.OpInventoryAction).AddShort(4).AddInt(int32(hpItem.InstanceID)))
	hpUsePkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	if player.HP != player.TotalStats.MaxHP {
		t.Fatalf("战外使用九转回春丹未将气血回满: got=%d want=%d", player.HP, player.TotalStats.MaxHP)
	}
	if _, _, stillHave := player.FindBagItem(int64(config.PotionLargeHPID)); stillHave {
		t.Fatalf("最后一瓶红药战外使用后应从背包移除")
	}
	var gotRemoveAck bool
	for _, pkt := range hpUsePkts {
		if pkt.OpCode == protocol.OpInventoryAction {
			sub, _ := pkt.GetShort(0)
			id, _ := pkt.GetInt(1)
			if sub == 3 && id == int32(hpItem.InstanceID) {
				gotRemoveAck = true
			}
		}
	}
	if !gotRemoveAck {
		t.Fatalf("红药用尽后未下发 1009 SubCmd 3 移除同步")
	}

	mpBefore := player.MP
	sess.Dispatch(protocol.NewPacket(protocol.OpInventoryAction).AddShort(4).AddInt(int32(mpItem.InstanceID)))
	mpUsePkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	wantMP := mpBefore + 500
	if wantMP > player.TotalStats.MaxMP {
		wantMP = player.TotalStats.MaxMP
	}
	if player.MP != wantMP {
		t.Fatalf("战外使用回气丹后法力异常: got=%d want=%d", player.MP, wantMP)
	}
	if mpItem.Count != 1 {
		t.Fatalf("战外使用回气丹后剩余数量异常: got=%d want=1", mpItem.Count)
	}
	var gotCountSync bool
	for _, pkt := range mpUsePkts {
		if pkt.OpCode == protocol.OpInventorySync && len(pkt.Elements) >= 14 {
			id, _ := pkt.GetInt(1)
			cnt, _ := pkt.GetShort(3)
			rule, _ := pkt.GetShort(13)
			if id == int32(mpItem.InstanceID) && cnt == 1 && rule == 3140 {
				gotCountSync = true
			}
		}
	}
	if !gotCountSync {
		t.Fatalf("回气丹扣减后未下发剩余数量 1008 同步")
	}
}

// TestInBattleRedAndBluePotionEffects 验证战斗内使用红药回血与蓝药仅回蓝且正确同步背包
func TestInBattleRedAndBluePotionEffects(t *testing.T) {
	sess, player, clientConn, serverConn := setupTestGameSession(t, app.SectShushan)
	defer clientConn.Close()
	defer serverConn.Close()
	recv := startPipePacketCollector(clientConn)

	player.Build.BuildOne.Vitality = 300
	player.Build.BuildOne.Intellect = 150
	player.RecalculateStats()

	if err := player.AddBagConsumable(config.PotionLargeHPID, "九转回春丹", 1, ""); err != nil {
		t.Fatalf("添加红药失败: %v", err)
	}
	if err := player.AddBagConsumable(config.PotionSmallMPID, "回气丹", 2, ""); err != nil {
		t.Fatalf("添加蓝药失败: %v", err)
	}
	hpItem, _, _ := player.FindBagItem(int64(config.PotionLargeHPID))
	mpItem, _, _ := player.FindBagItem(int64(config.PotionSmallMPID))

	sess.StartBattleWithEnemies(nil, []app.BattleEnemyCombatant{
		{ID: 70002, Position: 1, Name: "木桩", Level: 1, HP: 5000, MaxHP: 5000, PhysAtk: 10},
	})
	_ = collectPacketsUntilIdle(recv, 80*time.Millisecond)

	player.HP = 100
	player.MP = 50

	sess.Dispatch(protocol.NewPacket(protocol.OpBattleCommand).
		AddByte(1).AddByte(1).AddInt(100).AddByte(3).AddInt(player.CharID).AddInt(int32(hpItem.InstanceID)).AddByte(0))
	round1Pkts := collectPacketsUntilIdle(recv, 80*time.Millisecond)
	if player.HP <= 100 {
		t.Fatalf("战内使用红药未回复气血: hp=%d", player.HP)
	}
	if _, _, stillHave := player.FindBagItem(int64(config.PotionLargeHPID)); stillHave {
		t.Fatalf("战内用尽红药后未从背包移除")
	}
	var gotRound1Remove bool
	for _, pkt := range round1Pkts {
		if pkt.OpCode == protocol.OpInventoryAction {
			sub, _ := pkt.GetShort(0)
			id, _ := pkt.GetInt(1)
			if sub == 3 && id == int32(hpItem.InstanceID) {
				gotRound1Remove = true
			}
		}
	}
	if !gotRound1Remove {
		t.Fatalf("战内红药用尽未下发 1009 SubCmd 3")
	}

	sess.Dispatch(protocol.NewPacket(protocol.OpBattleControl).AddByte(2))
	_ = collectPacketsUntilIdle(recv, 60*time.Millisecond)

	hpBeforeBlue := player.HP
	mpBeforeBlue := player.MP
	sess.Dispatch(protocol.NewPacket(protocol.OpBattleCommand).
		AddByte(1).AddByte(2).AddInt(100).AddByte(3).AddInt(player.CharID).AddInt(int32(mpItem.InstanceID)).AddByte(0))
	round2Pkts := collectPacketsUntilIdle(recv, 80*time.Millisecond)

	wantHP := hpBeforeBlue - 36
	if player.HP != wantHP {
		t.Fatalf("战内使用蓝药不应触发默认回血保底: got=%d want=%d", player.HP, wantHP)
	}
	wantMP := mpBeforeBlue + 500
	if wantMP > player.TotalStats.MaxMP {
		wantMP = player.TotalStats.MaxMP
	}
	if player.MP != wantMP {
		t.Fatalf("战内使用回气丹未正确回复法力: got=%d want=%d", player.MP, wantMP)
	}
	if mpItem.Count != 1 {
		t.Fatalf("战内使用回气丹后剩余数量异常: got=%d want=1", mpItem.Count)
	}
	var gotBlueSync bool
	for _, pkt := range round2Pkts {
		if pkt.OpCode == protocol.OpInventorySync && len(pkt.Elements) >= 14 {
			id, _ := pkt.GetInt(1)
			cnt, _ := pkt.GetShort(3)
			rule, _ := pkt.GetShort(13)
			if id == int32(mpItem.InstanceID) && cnt == 1 && rule == 3140 {
				gotBlueSync = true
			}
		}
	}
	if !gotBlueSync {
		t.Fatalf("战内蓝药扣减后未下发剩余数量 1008 同步")
	}
}

func hasFloatingNotice(pkts []*protocol.Packet, substr string) bool {
	for _, pkt := range pkts {
		if pkt.OpCode == protocol.OpChat {
			if ch, ok := pkt.GetInteger(1); ok && ch == 2023 {
				if msg, ok := pkt.GetString(6); ok && strings.Contains(msg, substr) {
					return true
				}
			}
		}
	}
	return false
}

// TestCultivationAndAuraShopPurchaseUseAndPersistence 验证金铃侍女银两商店售卖修为丹与灵气石、Form 6 弹窗批量使用、结果弹窗提示与持久化
func TestCultivationAndAuraShopPurchaseUseAndPersistence(t *testing.T) {
	pillID, auraID := config.CultivationPillID, config.AuraStoneID
	if u := uint32(pillID); u < 2300000000 || u > 2399999999 || (u/100)%100 != 87 || u%100 != 28 {
		t.Fatalf("修为丹原型编号未落在 ITEMID_FUNCTOR 或图集帧不匹配: signed=%d unsigned=%d", pillID, u)
	}
	if u := uint32(auraID); u < 2300000000 || u > 2399999999 || (u/100)%100 != 51 || u%100 != 26 {
		t.Fatalf("灵气石原型编号未落在 ITEMID_FUNCTOR 或图集帧不匹配: signed=%d unsigned=%d", auraID, u)
	}

	shopNPC, ok := npc.GetNPC(70051)
	if !ok || shopNPC == nil || shopNPC.Category != npc.CategoryShop || shopNPC.Shop == nil {
		t.Fatalf("金铃侍女 70051 应配置为商店 NPC: %+v", shopNPC)
	}
	if shopNPC.MapID != tw_map.ChanganMapID || shopNPC.X != 30 || shopNPC.Y != 50 {
		t.Fatalf("金铃侍女坐标异常: map=%d x=%d y=%d", shopNPC.MapID, shopNPC.X, shopNPC.Y)
	}
	if len(shopNPC.Shop.Goods) != len(config.CultivationShopCatalog) {
		t.Fatalf("金铃侍女商店商品数量异常: got=%d want=%d", len(shopNPC.Shop.Goods), len(config.CultivationShopCatalog))
	}

	sess, player, clientConn, serverConn := setupTestGameSession(t, app.SectShushan)
	defer clientConn.Close()
	defer serverConn.Close()
	recv := startPipePacketCollector(clientConn)

	player.MapID = tw_map.ChanganMapID
	player.X = shopNPC.X
	player.Y = shopNPC.Y
	player.Wealth.SilverCoins = 150000
	player.RecalculateStats()

	if err := npc.DispatchClick(sess, 70051, 0); err != nil {
		t.Fatalf("点击金铃侍女打开商店失败: %v", err)
	}
	openPkts := collectPacketsUntilIdle(recv, 80*time.Millisecond)
	var openedForm7, gotShopList bool
	shopProtoSet := make(map[int32]string)
	for _, pkt := range openPkts {
		if pkt.OpCode == protocol.OpCameraAnchor {
			formID, _ := pkt.GetInt(5)
			if formID == 7 {
				openedForm7 = true
			}
		}
		if pkt.OpCode == protocol.OpShopPacket {
			nid, _ := pkt.GetInt(0)
			cnt, _ := pkt.GetShort(4)
			if nid == 70051 && cnt == int16(len(config.CultivationShopCatalog)) {
				gotShopList = true
				base := 5
				for i := 0; i < int(cnt); i++ {
					pid, _ := pkt.GetInt(base + i*7)
					name, _ := pkt.GetString(base + i*7 + 2)
					shopProtoSet[pid] = name
				}
			}
		}
	}
	if !openedForm7 || !gotShopList || shopProtoSet[config.CultivationPillID] != "修为丹" || shopProtoSet[config.AuraStoneID] != "灵气石" {
		t.Fatalf("金铃侍女商店下发异常: form7=%v list=%v goods=%v", openedForm7, gotShopList, shopProtoSet)
	}

	sess.Dispatch(protocol.NewPacket(protocol.OpItemDetail).AddByte(1).AddInt(config.CultivationPillID))
	sess.Dispatch(protocol.NewPacket(protocol.OpItemDetail).AddByte(1).AddInt(config.AuraStoneID))
	sess.Dispatch(protocol.NewPacket(protocol.OpItemDetail).AddByte(1).AddInt(config.LegacyCultivationPillID))
	detailPkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	var pillDetailCount, auraDetailCount int
	for _, pkt := range detailPkts {
		if pkt.OpCode == protocol.OpItemDetail {
			pid, _ := pkt.GetInt(1)
			desc, _ := pkt.GetString(2)
			if pid == config.CultivationPillID && strings.Contains(desc, "增加修为 +100000") {
				pillDetailCount++
			}
			if pid == config.AuraStoneID && strings.Contains(desc, "增加灵气 +10000") {
				auraDetailCount++
			}
		}
	}
	if pillDetailCount != 2 || auraDetailCount != 1 {
		t.Fatalf("修为丹或灵气石详情查询返回异常: pill=%d aura=%d", pillDetailCount, auraDetailCount)
	}

	if err := npc.DispatchPurchase(sess, 70051, config.CultivationPillID, 5); err != nil {
		t.Fatalf("购买修为丹失败: %v", err)
	}
	if err := npc.DispatchPurchase(sess, 70051, config.AuraStoneID, 5); err != nil {
		t.Fatalf("购买灵气石失败: %v", err)
	}
	if player.Wealth.SilverCoins != 75000 {
		t.Fatalf("银两扣减异常: got=%d want=75000", player.Wealth.SilverCoins)
	}

	buyPkts := collectPacketsUntilIdle(recv, 80*time.Millisecond)
	userRules := make(map[int32]int16)
	monopolies := make(map[int32]int16)
	reqPros := make(map[int32]int32)
	for _, pkt := range buyPkts {
		if pkt.OpCode == protocol.OpInventorySync && len(pkt.Elements) >= 17 {
			pid, _ := pkt.GetInt(10)
			mono, _ := pkt.GetShort(12)
			rule, _ := pkt.GetShort(13)
			reqPro, _ := pkt.GetInt(16)
			monopolies[pid] = mono
			userRules[pid] = rule
			reqPros[pid] = reqPro
		}
	}
	if userRules[config.CultivationPillID] != 1140 || userRules[config.AuraStoneID] != 1140 {
		t.Fatalf("修为丹与灵气石 1008 使用规则应为 1140: got=%v", userRules)
	}
	if monopolies[config.CultivationPillID] != 0x80 || monopolies[config.AuraStoneID] != 0x80 {
		t.Fatalf("修为丹与灵气石 1008 叠堆标记应为 0x80: got=%v", monopolies)
	}
	if reqPros[config.CultivationPillID] != 0 || reqPros[config.AuraStoneID] != 0 {
		t.Fatalf("修为丹与灵气石 1008 reqPro 应为 0: got=%v", reqPros)
	}

	pillItem, _, okPill := player.FindBagItem(int64(config.CultivationPillID))
	auraItem, _, okAura := player.FindBagItem(int64(config.AuraStoneID))
	if !okPill || pillItem == nil || !okAura || auraItem == nil {
		t.Fatalf("购买后的修为丹或灵气石未进入随身背包")
	}

	// 持有多个修为丹点击使用时应先弹出 Form 6 输入框（OpTaskDialog 2032），不能直接扣除道具
	sess.Dispatch(protocol.NewPacket(protocol.OpInventoryAction).AddShort(4).AddInt(int32(pillItem.InstanceID)))
	dialogPkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	if pillItem.Count != 5 || player.Wealth.Cultivation != 0 {
		t.Fatalf("弹出数量输入框前不应提前扣减物品或增加修为: count=%d cult=%d", pillItem.Count, player.Wealth.Cultivation)
	}
	var taskPkts []*protocol.Packet
	for _, pkt := range dialogPkts {
		if pkt.OpCode == protocol.OpTaskDialog {
			taskPkts = append(taskPkts, pkt)
		}
	}
	if len(taskPkts) != 5 {
		t.Fatalf("Form 6 批量使用弹窗下发 OpTaskDialog 包数量异常: got=%d want=5", len(taskPkts))
	}
	if act0, _ := taskPkts[0].GetInteger(5); act0 != 1 {
		t.Fatalf("弹窗第 1 包应为文本提示 ucAction=1: got=%d", act0)
	}
	if usData1, _ := taskPkts[1].GetInteger(3); usData1 != 4 {
		t.Fatalf("弹窗第 2 包应启用 4 位输入框 usData=4: got=%d", usData1)
	}
	if act1, _ := taskPkts[1].GetInteger(5); act1 != 3 {
		t.Fatalf("弹窗第 2 包应为输入框指令 ucAction=3: got=%d", act1)
	}
	if task2, _ := taskPkts[2].GetInteger(4); task2 != 1 {
		t.Fatalf("弹窗第 3 包选项索引应为 1: got=%d", task2)
	}
	if task3, _ := taskPkts[3].GetInteger(4); task3 != 2 {
		t.Fatalf("弹窗第 4 包选项索引应为 2: got=%d", task3)
	}
	if act4, _ := taskPkts[4].GetInteger(5); act4 != 100 {
		t.Fatalf("弹窗第 5 包应为结束指令 ucAction=100: got=%d", act4)
	}

	// 非法输入和超上限输入不得扣除物品，且需下发 2023 弹窗错误提示
	sess.Dispatch(protocol.NewPacket(protocol.OpTaskDialog).
		AddShort(0).AddShort(0).AddInt(0).AddShort(0).AddByte(1).AddByte(101).AddString("abc"))
	invalidPkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	if pillItem.Count != 5 || player.Wealth.Cultivation != 0 {
		t.Fatalf("非法数量输入不应消耗物品或改变修为: count=%d cult=%d", pillItem.Count, player.Wealth.Cultivation)
	}
	if !hasFloatingNotice(invalidPkts, "有效使用数量") {
		t.Fatalf("非法数量输入后未下发 2023 错误弹窗")
	}

	sess.Dispatch(protocol.NewPacket(protocol.OpInventoryAction).AddShort(4).AddInt(int32(pillItem.InstanceID)))
	_ = collectPacketsUntilIdle(recv, 60*time.Millisecond)
	sess.Dispatch(protocol.NewPacket(protocol.OpTaskDialog).
		AddShort(0).AddShort(0).AddInt(0).AddShort(0).AddByte(1).AddByte(101).AddString("99"))
	overPkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	if pillItem.Count != 5 || player.Wealth.Cultivation != 0 {
		t.Fatalf("超上限输入不应消耗物品或改变修为: count=%d cult=%d", pillItem.Count, player.Wealth.Cultivation)
	}
	if !hasFloatingNotice(overPkts, "超出持有上限") {
		t.Fatalf("超上限输入后未下发 2023 错误弹窗")
	}

	// 重新触发并使用输入的 3 颗修为丹，修为增加 300000、剩余 2 颗并弹出获得修为提示
	sess.Dispatch(protocol.NewPacket(protocol.OpInventoryAction).AddShort(4).AddInt(int32(pillItem.InstanceID)))
	_ = collectPacketsUntilIdle(recv, 60*time.Millisecond)
	sess.Dispatch(protocol.NewPacket(protocol.OpTaskDialog).
		AddShort(0).AddShort(0).AddInt(0).AddShort(0).AddByte(1).AddByte(101).AddString("3"))
	pillUsePkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	if player.Wealth.Cultivation != 300000 || pillItem.Count != 2 {
		t.Fatalf("批量使用 3 颗修为丹后数值或剩余数量异常: cultivation=%d count=%d", player.Wealth.Cultivation, pillItem.Count)
	}
	var gotPillStackSync, gotCultAttrText bool
	for _, pkt := range pillUsePkts {
		if pkt.OpCode == protocol.OpInventorySync && len(pkt.Elements) >= 14 {
			id, _ := pkt.GetInt(1)
			cnt, _ := pkt.GetShort(3)
			if id == int32(pillItem.InstanceID) && cnt == 2 {
				gotPillStackSync = true
			}
		}
		if pkt.OpCode == protocol.OpUITextInjector && len(pkt.Elements) >= 10 {
			if txt, ok := pkt.GetString(9); ok && strings.Contains(txt, "修为：300000") {
				gotCultAttrText = true
			}
		}
	}
	gotPillFloating := hasFloatingNotice(pillUsePkts, "使用 3 个【修为丹】，获得 300000 修为")
	if !gotPillStackSync || !gotCultAttrText || !gotPillFloating {
		t.Fatalf("修为丹批量使用后同步异常: stackSync=%v cultAttr=%v floating=%v", gotPillStackSync, gotCultAttrText, gotPillFloating)
	}

	// 对灵气石（5 颗）点击使用后选择「全部使用」(idxTask=2)，一次性清空并弹窗提示获得 50000 灵气
	sess.Dispatch(protocol.NewPacket(protocol.OpInventoryAction).AddShort(4).AddInt(int32(auraItem.InstanceID)))
	_ = collectPacketsUntilIdle(recv, 60*time.Millisecond)
	sess.Dispatch(protocol.NewPacket(protocol.OpTaskDialog).
		AddShort(0).AddShort(0).AddInt(0).AddShort(0).AddByte(2).AddByte(101).AddString(""))
	auraAllPkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	if player.Wealth.Aura != 50000 {
		t.Fatalf("全部使用 5 颗灵气石后灵气异常: got=%d want=50000", player.Wealth.Aura)
	}
	if _, _, stillHave := player.FindBagItem(int64(config.AuraStoneID)); stillHave {
		t.Fatalf("灵气石全部用尽后应从背包移除")
	}
	var gotAuraRemoveAck bool
	for _, pkt := range auraAllPkts {
		if pkt.OpCode == protocol.OpInventoryAction {
			sub, _ := pkt.GetShort(0)
			id, _ := pkt.GetInt(1)
			if sub == 3 && id == int32(auraItem.InstanceID) {
				gotAuraRemoveAck = true
			}
		}
	}
	gotAuraFloating := hasFloatingNotice(auraAllPkts, "使用 5 个【灵气石】，获得 50000 灵气")
	if !gotAuraRemoveAck || !gotAuraFloating {
		t.Fatalf("灵气石全部使用后同步或弹窗异常: removeAck=%v floating=%v", gotAuraRemoveAck, gotAuraFloating)
	}

	// 清空剩余 2 颗后单买 1 颗：数量为 1 时不再弹出 Form 6，直接使用并弹窗提示获得修为
	sess.Dispatch(protocol.NewPacket(protocol.OpInventoryAction).AddShort(4).AddInt(int32(pillItem.InstanceID)))
	_ = collectPacketsUntilIdle(recv, 60*time.Millisecond)
	sess.Dispatch(protocol.NewPacket(protocol.OpTaskDialog).
		AddShort(0).AddShort(0).AddInt(0).AddShort(0).AddByte(2).AddByte(101).AddString(""))
	_ = collectPacketsUntilIdle(recv, 60*time.Millisecond)

	if err := npc.DispatchPurchase(sess, 70051, config.CultivationPillID, 1); err != nil {
		t.Fatalf("单买 1 颗修为丹失败: %v", err)
	}
	_ = collectPacketsUntilIdle(recv, 60*time.Millisecond)
	singlePill, _, okSingle := player.FindBagItem(int64(config.CultivationPillID))
	if !okSingle || singlePill == nil || singlePill.Count != 1 {
		t.Fatalf("单买 1 颗修为丹状态异常: %+v", singlePill)
	}
	sess.Dispatch(protocol.NewPacket(protocol.OpInventoryAction).AddShort(4).AddInt(int32(singlePill.InstanceID)))
	singlePkts := collectPacketsUntilIdle(recv, 60*time.Millisecond)
	if player.Wealth.Cultivation != 600000 {
		t.Fatalf("单颗修为丹直接使用后修为异常: got=%d want=600000", player.Wealth.Cultivation)
	}
	var gotUnexpectedDialog, gotSingleRemoveAck bool
	for _, pkt := range singlePkts {
		if pkt.OpCode == protocol.OpTaskDialog {
			gotUnexpectedDialog = true
		}
		if pkt.OpCode == protocol.OpInventoryAction {
			sub, _ := pkt.GetShort(0)
			id, _ := pkt.GetInt(1)
			if sub == 3 && id == int32(singlePill.InstanceID) {
				gotSingleRemoveAck = true
			}
		}
	}
	gotSingleFloating := hasFloatingNotice(singlePkts, "使用 1 个【修为丹】，获得 100000 修为")
	if gotUnexpectedDialog || !gotSingleRemoveAck || !gotSingleFloating {
		t.Fatalf("单颗修为丹直接使用异常: dialog=%v removeAck=%v floating=%v", gotUnexpectedDialog, gotSingleRemoveAck, gotSingleFloating)
	}

	basicRows, otherRows := app.BuildAdvancedCurrencyRows(player)
	var cultRowVal, auraRowVal int64
	for _, row := range basicRows {
		if row.Name == "修为" {
			cultRowVal = row.Value
		}
	}
	for _, row := range otherRows {
		if row.Name == "灵气" {
			auraRowVal = row.Value
		}
	}
	if cultRowVal != 600000 || auraRowVal != 50000 {
		t.Fatalf("人物货币面板修为或灵气展示值异常: cult=%d aura=%d", cultRowVal, auraRowVal)
	}

	// 旧存档遗留的 2001008728 编号在还原存档时应自动迁移为新的 ITEMID_FUNCTOR 编号
	legacySlot := int16(15)
	player.Bag.Slots[legacySlot] = &app.Item{
		InstanceID: app.NextItemInstanceID(),
		TemplateID: config.LegacyCultivationPillID,
		Name:       "修为丹",
		Type:       app.ItemTypeConsumable,
		Slot:       app.EquipSlotNone,
		Count:      2,
		MaxStack:   99,
	}

	rec, err := player.ToRecord()
	if err != nil {
		t.Fatalf("序列化角色存档失败: %v", err)
	}
	restored, err := app.NewPlayerFromRecord(rec)
	if err != nil {
		t.Fatalf("还原角色存档失败: %v", err)
	}
	if restored.Wealth.Cultivation != 600000 || restored.Wealth.Aura != 50000 {
		t.Fatalf("修为与灵气持久化还原异常: cult=%d aura=%d", restored.Wealth.Cultivation, restored.Wealth.Aura)
	}
	migratedItem, okMigrated := restored.Bag.Slots[legacySlot]
	if !okMigrated || migratedItem == nil || migratedItem.TemplateID != config.CultivationPillID {
		t.Fatalf("旧存档修为丹原型编号未归一化为新版 ID: %+v", migratedItem)
	}
}
