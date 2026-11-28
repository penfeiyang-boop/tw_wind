package test

import (
	"testing"
	"time"

	"tw_wind/lib/app"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

func collectBattleUnits(t *testing.T, q *packetCaptureQueue, expectedCount int) []*protocol.Packet {
	t.Helper()
	units := make([]*protocol.Packet, 0, expectedCount)
	for len(units) < expectedCount {
		pkt := q.waitForOpCode(t, protocol.OpBattleUnit)
		units = append(units, pkt)
	}
	return units
}

func manualAttackCommandPacket(actorID, actorPos, targetID int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleCommand).
		AddInt(1).
		AddByte(1).
		AddInt(actorID).
		AddInt(actorPos).
		AddInt(targetID).
		AddInt(4).
		AddInt(0).
		AddInt(0).
		AddByte(1).
		AddInt(0)
}

func autoAttackCommandPacket(actorID, actorPos, targetID int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleCommand).
		AddInt(1).
		AddByte(1).
		AddInt(actorID).
		AddInt(actorPos).
		AddInt(targetID).
		AddInt(4).
		AddInt(0).
		AddInt(0).
		AddByte(1)
}

// TestTeamLeaderBattlePullsFollowersAndBothFightToVictory 验证队长进入战斗时同图跟随队员同步进战、各自出手、胜出与共享奖励
func TestTeamLeaderBattlePullsFollowersAndBothFightToVictory(t *testing.T) {
	app.ResetMultiplayerStateForTest()
	t.Cleanup(func() {
		app.ResetMultiplayerStateForTest()
	})

	sess1, p1, q1, _ := newPipeChatSession(t, 8201, 8201, "队长剑仙", 2)
	sess2, p2, q2, _ := newPipeChatSession(t, 8202, 8202, "随行法修", 2)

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

	npcDef := &npc.Definition{
		ID:   70002,
		Name: "试炼妖将",
		Battle: &npc.BattleConfig{
			WinExp:    300,
			WinSilver: 500,
		},
	}
	enemies := []app.BattleEnemyCombatant{
		{
			ID:       70002,
			NPCID:    70002,
			Position: 1,
			Name:     "试炼妖将",
			Level:    10,
			HP:       400,
			MaxHP:    400,
			PhysAtk:  80,
			PhysDef:  20,
		},
	}

	if !sess1.StartBattleWithEnemies(npcDef, enemies) {
		t.Fatalf("队长发起组队战斗失败")
	}
	if !sess1.IsInBattle() || !sess2.IsInBattle() {
		t.Fatalf("组队进战后双方应均处于战斗状态: p1=%v p2=%v", sess1.IsInBattle(), sess2.IsInBattle())
	}

	reset1 := q1.waitForOpCode(t, protocol.OpBattleControl)
	reset2 := q2.waitForOpCode(t, protocol.OpBattleControl)
	if sub1, _ := reset1.GetByte(0); sub1 != 0 {
		t.Fatalf("队长首包应为 1040/0 战斗重置，实际=%d", sub1)
	}
	if sub2, _ := reset2.GetByte(0); sub2 != 0 {
		t.Fatalf("队员首包应为 1040/0 战斗重置，实际=%d", sub2)
	}

	units1 := collectBattleUnits(t, q1, 3)
	units2 := collectBattleUnits(t, q2, 3)
	if len(units2) != 3 {
		t.Fatalf("队员收到的参战单位数量异常: got=%d want=3", len(units2))
	}

	hasUnit := func(pkts []*protocol.Packet, entityID, unitID int32, wantPos int16) bool {
		for _, pkt := range pkts {
			eid, _ := pkt.GetInt(0)
			pos, _ := pkt.GetShort(13)
			uid, _ := pkt.GetInt(14)
			if eid == entityID && uid == unitID && pos == wantPos {
				return true
			}
		}
		return false
	}
	for _, list := range [][]*protocol.Packet{units1, units2} {
		if !hasUnit(list, p1.CharID, p1.CharID, 1) ||
			!hasUnit(list, p2.CharID, p2.CharID, 2) ||
			!hasUnit(list, 70002, 70002, 1) {
			t.Fatalf("参战单位部署 (1048) 缺少双人或敌方实体")
		}
	}

	enter1 := q1.waitForOpCode(t, protocol.OpBattleControl)
	enter2 := q2.waitForOpCode(t, protocol.OpBattleControl)
	if sub, _ := enter1.GetByte(0); sub != 1 {
		t.Fatalf("队长应收到 1040/1 进入回合，实际=%d", sub)
	}
	if sub, _ := enter2.GetByte(0); sub != 1 {
		t.Fatalf("队员应收到 1040/1 进入回合，实际=%d", sub)
	}

	expBefore1, silverBefore1 := p1.Exp, p1.Wealth.SilverCoins
	expBefore2, silverBefore2 := p2.Exp, p2.Wealth.SilverCoins

	sess1.Dispatch(manualAttackCommandPacket(p1.CharID, 1, 70002))
	q2.waitUntil(t, func(p *protocol.Packet) bool {
		return p.OpCode == protocol.OpBattleCommand && len(p.Elements) >= 2 && p.Elements[0].Value == int32(101)
	})
	q1.assertNoPacketWithin(t, 60*time.Millisecond, func(pkt *protocol.Packet) bool {
		return pkt.OpCode == protocol.OpBattleAction
	})

	sess2.Dispatch(manualAttackCommandPacket(p2.CharID, 1, 70002))

	play1 := q1.waitUntil(t, func(p *protocol.Packet) bool {
		return p.OpCode == protocol.OpBattleControl && len(p.Elements) >= 1 && p.Elements[0].Value == int8(2)
	})
	play2 := q2.waitUntil(t, func(p *protocol.Packet) bool {
		return p.OpCode == protocol.OpBattleControl && len(p.Elements) >= 1 && p.Elements[0].Value == int8(2)
	})
	if play1 == nil || play2 == nil {
		t.Fatalf("双方未同时收到 1040/2 播放指令")
	}

	sess1.Dispatch(protocol.NewPacket(protocol.OpBattleControl).AddByte(2))
	sess2.Dispatch(protocol.NewPacket(protocol.OpBattleControl).AddByte(2))

	fin1 := q1.waitUntil(t, func(p *protocol.Packet) bool {
		return p.OpCode == protocol.OpBattleControl && len(p.Elements) >= 1 && p.Elements[0].Value == int8(4)
	})
	fin2 := q2.waitUntil(t, func(p *protocol.Packet) bool {
		return p.OpCode == protocol.OpBattleControl && len(p.Elements) >= 1 && p.Elements[0].Value == int8(4)
	})
	if fin1 == nil || fin2 == nil {
		t.Fatalf("战斗结束后双方均应收到 1040/4 退出包")
	}
	if sess1.IsInBattle() || sess2.IsInBattle() {
		t.Fatalf("战斗结束后双方状态应脱离战斗: p1=%v p2=%v", sess1.IsInBattle(), sess2.IsInBattle())
	}
	if p1.Exp-expBefore1 != 300 || p1.Wealth.SilverCoins-silverBefore1 != 500 {
		t.Fatalf("队长未正确领取组队战斗奖励: dExp=%d dSilver=%d", p1.Exp-expBefore1, p1.Wealth.SilverCoins-silverBefore1)
	}
	if p2.Exp-expBefore2 != 300 || p2.Wealth.SilverCoins-silverBefore2 != 500 {
		t.Fatalf("队员未正确领取组队战斗奖励: dExp=%d dSilver=%d", p2.Exp-expBefore2, p2.Wealth.SilverCoins-silverBefore2)
	}
}

// TestTeamBattleAutoBattleContinuousRounds 验证组队战斗中第 2 回合客户端不再重发 1041 时服务端自动推进双人回合
func TestTeamBattleAutoBattleContinuousRounds(t *testing.T) {
	restoreDelay := app.SetAutoBattleTurnDelayForTest(25 * time.Millisecond)
	defer restoreDelay()

	app.ResetMultiplayerStateForTest()
	t.Cleanup(func() {
		app.ResetMultiplayerStateForTest()
	})

	sess1, p1, q1, _ := newPipeChatSession(t, 8211, 8211, "自动队长", 2)
	sess2, p2, q2, _ := newPipeChatSession(t, 8212, 8212, "自动队员", 2)

	sess1.Dispatch(teamCmdPacket(0, p1.CharID))
	q1.waitForOpCode(t, protocol.OpTeamRoster)
	sess1.Dispatch(teamCmdPacket(2, p2.CharID))
	q2.waitForOpCode(t, protocol.OpTeamControl)
	sess2.Dispatch(teamCmdPacket(3, p1.CharID))
	q2.waitForOpCode(t, protocol.OpTeamRoster)
	q1.waitForOpCode(t, protocol.OpTeamRoster)

	enemies := []app.BattleEnemyCombatant{
		{
			ID:       70002,
			NPCID:    70002,
			Position: 1,
			Name:     "试炼巨木",
			Level:    10,
			HP:       50000,
			MaxHP:    50000,
			PhysAtk:  80,
			PhysDef:  20,
		},
	}
	if !sess1.StartBattleWithEnemies(nil, enemies) {
		t.Fatalf("开启组队自动战斗失败")
	}

	q1.waitUntil(t, func(p *protocol.Packet) bool {
		return p.OpCode == protocol.OpBattleControl && len(p.Elements) >= 1 && p.Elements[0].Value == int8(1)
	})
	q2.waitUntil(t, func(p *protocol.Packet) bool {
		return p.OpCode == protocol.OpBattleControl && len(p.Elements) >= 1 && p.Elements[0].Value == int8(1)
	})

	sess1.Dispatch(autoAttackCommandPacket(p1.CharID, 1, 70002))
	sess2.Dispatch(autoAttackCommandPacket(p2.CharID, 1, 70002))

	q1.waitUntil(t, func(p *protocol.Packet) bool {
		return p.OpCode == protocol.OpBattleControl && len(p.Elements) >= 1 && p.Elements[0].Value == int8(2)
	})
	q2.waitUntil(t, func(p *protocol.Packet) bool {
		return p.OpCode == protocol.OpBattleControl && len(p.Elements) >= 1 && p.Elements[0].Value == int8(2)
	})

	sess1.Dispatch(protocol.NewPacket(protocol.OpBattleControl).AddByte(2))
	sess2.Dispatch(protocol.NewPacket(protocol.OpBattleControl).AddByte(2))

	r2Play1 := q1.waitUntil(t, func(p *protocol.Packet) bool {
		if p.OpCode != protocol.OpBattleControl || len(p.Elements) < 5 {
			return false
		}
		sub, _ := p.GetByte(0)
		round, _ := p.GetInt(4)
		return sub == 2 && round == 2
	})
	r2Play2 := q2.waitUntil(t, func(p *protocol.Packet) bool {
		if p.OpCode != protocol.OpBattleControl || len(p.Elements) < 5 {
			return false
		}
		sub, _ := p.GetByte(0)
		round, _ := p.GetInt(4)
		return sub == 2 && round == 2
	})
	if r2Play1 == nil || r2Play2 == nil {
		t.Fatalf("第 2 回合服务端未能自动推动组队战斗回合")
	}
}

// TestTeamBattleAwayMemberExcludedAndDisconnectUnblocks 验证暂离队友不拉入战斗且队友断线后不卡死其余参战成员
func TestTeamBattleAwayMemberExcludedAndDisconnectUnblocks(t *testing.T) {
	app.ResetMultiplayerStateForTest()
	t.Cleanup(func() {
		app.ResetMultiplayerStateForTest()
	})

	sess1, p1, q1, _ := newPipeChatSession(t, 8221, 8221, "队长甲", 2)
	sess2, p2, q2, _ := newPipeChatSession(t, 8222, 8222, "队员乙", 2)
	sess3, p3, q3, _ := newPipeChatSession(t, 8223, 8223, "暂离丙", 2)

	sess1.Dispatch(teamCmdPacket(0, p1.CharID))
	q1.waitForOpCode(t, protocol.OpTeamRoster)
	for _, member := range []struct {
		sess   *app.GameSession
		player *app.Player
		q      *packetCaptureQueue
	}{
		{sess2, p2, q2},
		{sess3, p3, q3},
	} {
		sess1.Dispatch(teamCmdPacket(2, member.player.CharID))
		member.q.waitForOpCode(t, protocol.OpTeamControl)
		member.sess.Dispatch(teamCmdPacket(3, p1.CharID))
		member.q.waitForOpCode(t, protocol.OpTeamRoster)
		q1.waitForOpCode(t, protocol.OpTeamRoster)
	}

	sess3.Dispatch(teamCmdPacket(56, p3.CharID))
	q3.waitUntil(t, func(p *protocol.Packet) bool {
		return p.OpCode == protocol.OpTeamControl && len(p.Elements) >= 2 && p.Elements[0].Value == int16(18)
	})

	enemies := []app.BattleEnemyCombatant{
		{
			ID:       70002,
			NPCID:    70002,
			Position: 1,
			Name:     "试炼木桩",
			Level:    5,
			HP:       5000,
			MaxHP:    5000,
			PhysAtk:  50,
			PhysDef:  20,
		},
	}
	if !sess1.StartBattleWithEnemies(nil, enemies) {
		t.Fatalf("队长开启组队战斗失败")
	}
	if !sess1.IsInBattle() || !sess2.IsInBattle() {
		t.Fatalf("队长与跟队队员均应进入战斗")
	}
	if sess3.IsInBattle() {
		t.Fatalf("暂离队员不应被拉入战斗")
	}
	q3.assertNoPacketWithin(t, 60*time.Millisecond, func(pkt *protocol.Packet) bool {
		return pkt.OpCode == protocol.OpBattleControl
	})

	q1.waitUntil(t, func(p *protocol.Packet) bool {
		return p.OpCode == protocol.OpBattleControl && len(p.Elements) >= 1 && p.Elements[0].Value == int8(1)
	})
	q2.waitUntil(t, func(p *protocol.Packet) bool {
		return p.OpCode == protocol.OpBattleControl && len(p.Elements) >= 1 && p.Elements[0].Value == int8(1)
	})

	sess1.Dispatch(manualAttackCommandPacket(p1.CharID, 1, 70002))

	sess2.Close()

	play1 := q1.waitUntil(t, func(p *protocol.Packet) bool {
		return p.OpCode == protocol.OpBattleControl && len(p.Elements) >= 1 && p.Elements[0].Value == int8(2)
	})
	if play1 == nil {
		t.Fatalf("队员断线后剩余已就绪队长应立即推进回合结算")
	}
}
