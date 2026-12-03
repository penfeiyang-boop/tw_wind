package test

import (
	"net"
	"sync"
	"testing"
	"time"
	"tw_wind/config"
	"tw_wind/lib/app"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

// newBattleCmdPacket 构造标准 7 字段客户端战斗指令包（OpCode 1041）
func newBattleCmdPacket(round int8, actorID int32, action int, targetID int32, param int32) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpBattleCommand)
	pkt.AddByte(1)
	pkt.AddByte(round)
	pkt.AddInt(actorID)
	pkt.AddInt(int32(action))
	pkt.AddInt(targetID)
	pkt.AddInt(param)
	pkt.AddByte(0)
	return pkt
}

// TestTrialBattleEnterAndRoundSettlement 验证触发试炼剑客进入回合制战斗、施放门派技能并完成战利品结算
func TestTrialBattleEnterAndRoundSettlement(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	var received []*protocol.Packet
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			pkt, err := protocol.ReadFrame(clientConn)
			if err != nil {
				return
			}
			received = append(received, pkt)
		}
	}()

	player := app.NewPlayer(serverConn, 3001, 0, 888, "蜀山剑侠", 10, 1, 1004)
	player.MapID = tw_map.ChanganMapID
	player.X = 12
	player.Y = 46
	player.Build.BuildOne.Vitality = 400
	player.LifeSkills[app.LifeSkillMeditation] = 20
	player.RecalculateStats()
	player.HP = player.TotalStats.MaxHP
	player.MP = player.TotalStats.MaxMP
	player.Wealth.SilverCoins = 500
	player.Exp = 0

	session := app.NewGameSession(serverConn)
	session.SetPlayerForTest(player)
	session.SetStageForTest(app.StageInWorld)

	// 开启仙剑护体开关技，验证进场自动触发护体增益
	togglePkt := protocol.NewPacket(protocol.OpSkillPacket)
	togglePkt.AddByte(13)
	togglePkt.AddByte(0)
	togglePkt.AddInt(5211)
	togglePkt.AddByte(1)
	session.Dispatch(togglePkt)

	// 确认向试炼剑客（NPC 70001）发起挑战
	confirmPkt := protocol.NewPacket(protocol.OpNPCDialog)
	confirmPkt.AddByte(4)
	confirmPkt.AddInt(70001)
	session.Dispatch(confirmPkt)

	if !session.IsInBattle() {
		t.Fatalf("确认挑战试炼剑客后，会话应处于回合制战斗状态")
	}

	// 连续施放蜀山群攻剑技【万剑归宗】清空全场 10 名试炼敌方单位
	wanJianLogic := config.GetSkillLogic("万剑归宗")
	if wanJianLogic == nil {
		t.Fatalf("未找到蜀山技能 万剑归宗")
	}
	player.TotalStats.PhysAtk = 5000
	for round := int8(1); round <= 5 && session.IsInBattle(); round++ {
		session.Dispatch(newBattleCmdPacket(round, 100, 4, 300, wanJianLogic.ClientID))
		session.Dispatch(newBattleCmdPacket(round, 200, 1, 300, 0))

		ackTurn := protocol.NewPacket(protocol.OpBattleControl)
		ackTurn.AddByte(2)
		session.Dispatch(ackTurn)
	}

	if session.IsInBattle() {
		t.Fatalf("高额伤害斩杀全部 10 名试炼剑客并确认回合动画后，战斗应当正常结束")
	}

	if player.Exp != 500 {
		t.Errorf("战胜试炼剑客后经验奖励不符，期望 500，实际: %d", player.Exp)
	}
	if player.Wealth.SilverCoins != 1500 {
		t.Errorf("战胜试炼剑客后银两奖励不符，期望 1500，实际: %d", player.Wealth.SilverCoins)
	}

	_ = serverConn.Close()
	<-done

	var hasReset, hasEnterTurn, hasCombatant, hasAction, hasEffect, hasFinish bool
	combatantCount := 0
	for _, pkt := range received {
		switch pkt.OpCode {
		case protocol.OpBattleControl:
			if sc, ok := pkt.GetInteger(0); ok {
				if sc == 0 {
					if len(pkt.Elements) != 8 {
						t.Errorf("OpCode 1040 SubCmd 0 战斗重置包字段数不符，期望 8，实际: %d", len(pkt.Elements))
					}
					hasReset = true
				}
				if sc == 1 {
					if len(pkt.Elements) != 7 {
						t.Errorf("OpCode 1040 SubCmd 1 回合开启包字段数不符，期望 7，实际: %d", len(pkt.Elements))
					}
					if uid, ok := pkt.GetInteger(1); !ok || int32(uid) != player.CharID {
						t.Errorf("OpCode 1040 SubCmd 1 玩家实体 ID 不符，期望 %d，实际: %d", player.CharID, uid)
					}
					hasEnterTurn = true
				}
				if sc == 4 {
					hasFinish = true
				}
			}
		case protocol.OpBattleUnit:
			if len(pkt.Elements) != 21 {
				t.Errorf("OpCode 1048 参战单位包字段数不符，期望 21，实际: %d", len(pkt.Elements))
			}
			combatantCount++
			hasCombatant = true
		case protocol.OpBattleAction:
			if len(pkt.Elements) != 12 {
				t.Errorf("OpCode 1042 战斗动作包字段数不符，期望 12，实际: %d", len(pkt.Elements))
			}
			hasAction = true
		case protocol.OpBattleEffect:
			hasEffect = true
		case protocol.OpPetControl, protocol.OpPetData:
			t.Errorf("宠物系统未启用，战斗流程不应再下发占位宠物协议包: OpCode=%d", pkt.OpCode)
		}
	}

	if combatantCount != 11 {
		t.Errorf("OpCode 1048 参战单位数量不符（1主角+10怪物），期望 11，实际: %d", combatantCount)
	}

	if !hasReset || !hasEnterTurn || !hasCombatant || !hasAction || !hasEffect || !hasFinish {
		t.Errorf("战斗全流程关键协议包缺失: reset=%v, enterTurn=%v, unit=%v, action=%v, effect=%v, finish=%v",
			hasReset, hasEnterTurn, hasCombatant, hasAction, hasEffect, hasFinish)
	}
}

// TestBattleFleeAndPostBattleMapReloadSuppression 验证战斗撤退指令与退战后 OpCode 1617 SubCmd 5 抑制逻辑
func TestBattleFleeAndPostBattleMapReloadSuppression(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	var received []*protocol.Packet
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			pkt, err := protocol.ReadFrame(clientConn)
			if err != nil {
				return
			}
			received = append(received, pkt)
		}
	}()

	player := app.NewPlayer(serverConn, 3002, 0, 889, "逍遥散仙", 5, 1, 1001)
	player.MapID = tw_map.ChanganMapID
	player.X = 12
	player.Y = 46

	session := app.NewGameSession(serverConn)
	session.SetPlayerForTest(player)
	session.SetStageForTest(app.StageInWorld)

	trialNPC, ok := npc.GetNPC(70001)
	if !ok {
		t.Fatalf("未找到试炼剑客 NPC 70001")
	}
	if !session.StartTrialBattle(trialNPC) {
		t.Fatalf("启动试炼剑客战斗失败")
	}

	// 发送撤退逃跑指令（Action=201 且 TargetID < 0），并确认动画结束（OpCode 1040 SubCmd 2）
	session.Dispatch(newBattleCmdPacket(1, 201, 201, -1, 0))

	ackFlee := protocol.NewPacket(protocol.OpBattleControl)
	ackFlee.AddByte(2)
	session.Dispatch(ackFlee)

	if session.IsInBattle() {
		t.Fatalf("发送撤退指令并确认回合结束后应立即脱离战斗状态")
	}

	beforeCount := len(received)

	// 模拟客户端退战瞬间上报的 OpCode 1617 SubCmd 5，服务端必须抑制切图重发
	postBattle1617 := protocol.NewPacket(protocol.OpSceneResource)
	postBattle1617.AddByte(5)
	session.Dispatch(postBattle1617)

	_ = serverConn.Close()
	<-done

	for i := beforeCount; i < len(received); i++ {
		if received[i].OpCode == protocol.OpSceneResource || received[i].OpCode == protocol.OpMapAssets {
			t.Fatalf("退战后的 OpCode 1617 SubCmd 5 不应触发重发地图资源包，收到 OpCode: %d", received[i].OpCode)
		}
	}
}

// TestAllEightSectsBattleSkillExecution 验证八大门派代表性战斗技能的威力结算与状态附加
func TestAllEightSectsBattleSkillExecution(t *testing.T) {
	attacker := config.BattleStats{
		ID: 1, Level: 10,
		HP: 1200, MaxHP: 2000, MP: 800, MaxMP: 1000,
		PhysicalAttack: 500, MagicalAttack: 500, PhysicalDefense: 200, MagicalDefense: 200,
		CritRate: 0.15, DodgeRate: 0.05,
	}
	defender := config.BattleStats{
		ID: 2, Level: 10,
		HP: 1500, MaxHP: 1500, MP: 500, MaxMP: 500,
		PhysicalAttack: 300, MagicalAttack: 300, PhysicalDefense: 150, MagicalDefense: 150,
		CritRate: 0.05, DodgeRate: 0.0,
	}

	representativeSkills := []string{
		"无双突", "横扫千军",
		"丧魂斩", "无影催命",
		"百步穿杨", "漫天星雨",
		"御剑诀", "万剑归宗",
		"三昧真火", "九天神雷",
		"烈风舞", "甘露咒",
		"裂地咒", "冥王暴杀",
		"气冲霄汉", "轮回决",
	}

	for _, name := range representativeSkills {
		logic := config.GetSkillLogic(name)
		if logic == nil {
			t.Fatalf("未找到门派代表技能逻辑: %s", name)
		}
		plan := logic.Execute(attacker, 5, 2, []config.BattleStats{defender, defender, defender})
		if len(plan.Hits) == 0 {
			t.Errorf("技能 %s 执行未产生任何命中结算项", name)
			continue
		}
		first := plan.Hits[0]
		if logic.Formula.EffectType != 0 {
			if first.Amount <= 0 {
				t.Errorf("技能 %s (效果类型 %d) 期望产生正伤害或治疗量，实际: %d", name, logic.Formula.EffectType, first.Amount)
			}
		}
	}
}

// TestBattleMidCombatAutoSkillSwitch 验证在战斗中通过技能面板或战斗自动设定切换自动释放技能可在当前战斗立即生效，无需退出重进
func TestBattleMidCombatAutoSkillSwitch(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	var (
		mu       sync.Mutex
		received []*protocol.Packet
	)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			pkt, err := protocol.ReadFrame(clientConn)
			if err != nil {
				return
			}
			mu.Lock()
			received = append(received, pkt)
			mu.Unlock()
		}
	}()

	getReceivedCount := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(received)
	}

	waitActionInRange := func(startIdx int, actorID int32, expectedAction int32, expectedName string) bool {
		deadline := time.Now().Add(800 * time.Millisecond)
		for time.Now().Before(deadline) {
			mu.Lock()
			for i := startIdx; i < len(received); i++ {
				pkt := received[i]
				if pkt.OpCode == protocol.OpBattleAction {
					aid, _ := pkt.GetInteger(1)
					actType, _ := pkt.GetInteger(5)
					actName, _ := pkt.GetString(11)
					if int32(aid) == actorID && int32(actType) == expectedAction && (expectedName == "" || actName == expectedName) {
						mu.Unlock()
						return true
					}
				}
			}
			mu.Unlock()
			time.Sleep(5 * time.Millisecond)
		}
		return false
	}

	waitTurnEnter := func(startIdx int, expectedRound int32) bool {
		deadline := time.Now().Add(800 * time.Millisecond)
		for time.Now().Before(deadline) {
			mu.Lock()
			for i := startIdx; i < len(received); i++ {
				pkt := received[i]
				if pkt.OpCode == protocol.OpBattleControl {
					sub, _ := pkt.GetInteger(0)
					rnd, _ := pkt.GetInteger(3)
					if sub == 1 && int32(rnd) == expectedRound {
						mu.Unlock()
						return true
					}
				}
			}
			mu.Unlock()
			time.Sleep(5 * time.Millisecond)
		}
		return false
	}

	buildAutoCmd := func(action int32, side int8, actorID int32, actorPos int32, targetID int32, skillID int32, skillLvl int32) *protocol.Packet {
		pkt := protocol.NewPacket(protocol.OpBattleCommand)
		pkt.AddInt(action)
		pkt.AddByte(side)
		pkt.AddInt(actorID)
		pkt.AddInt(actorPos)
		pkt.AddInt(targetID)
		pkt.AddInt(0)
		pkt.AddInt(skillID)
		pkt.AddInt(skillLvl)
		pkt.AddByte(1)
		return pkt
	}

	player := app.NewPlayer(serverConn, 3003, 0, 890, "蜀山剑尊", int16(app.SectShushan)*10, 1, 1004)
	player.MapID = tw_map.ChanganMapID
	player.X = 12
	player.Y = 46
	player.Build.BuildOne.Vitality = 200
	player.LifeSkills[app.LifeSkillMeditation] = 25
	player.RecalculateStats()
	player.HP = player.TotalStats.MaxHP
	player.MP = player.TotalStats.MaxMP

	session := app.NewGameSession(serverConn)
	session.SetPlayerForTest(player)
	session.SetStageForTest(app.StageInWorld)

	confirmPkt := protocol.NewPacket(protocol.OpNPCDialog)
	confirmPkt.AddByte(4)
	confirmPkt.AddInt(70001)
	session.Dispatch(confirmPkt)

	if !session.IsInBattle() {
		t.Fatalf("确认挑战后应进入战斗状态")
	}

	wanJianLogic := config.GetSkillLogic("万剑归宗")
	if wanJianLogic == nil {
		t.Fatalf("未找到蜀山技能 万剑归宗")
	}
	yuJianLogic := config.GetSkillLogic("御剑诀")
	if yuJianLogic == nil {
		t.Fatalf("未找到蜀山技能 御剑诀")
	}

	// 第 1 回合未配置自动技能，客户端点击自动后以普攻(Action=1)开启自动战斗
	r1Start := getReceivedCount()
	session.Dispatch(buildAutoCmd(1, 1, player.CharID, 1, 70002, 0, 0))
	if !waitActionInRange(r1Start, player.CharID, 1, "") {
		t.Fatalf("第 1 回合应执行普通攻击")
	}

	// 战斗中打开技能面板将【万剑归宗】设为自动释放（OpCode 1103 SubCmd 12）
	autoSetPkt := protocol.NewPacket(protocol.OpSkillPacket)
	autoSetPkt.AddByte(12)
	autoSetPkt.AddInt(wanJianLogic.ClientID)
	autoSetPkt.AddByte(1)
	session.Dispatch(autoSetPkt)

	// 回合动画结束确认，服务端不应跳过客户端下一回合 1041 而直接沿用旧普攻
	r2Start := getReceivedCount()
	turnAck1 := protocol.NewPacket(protocol.OpBattleControl)
	turnAck1.AddByte(2)
	session.Dispatch(turnAck1)
	if !waitTurnEnter(r2Start, 2) {
		t.Fatalf("第 1 回合结束确认后应进入第 2 回合")
	}

	// 客户端因 1103/12 不改写 Form 107 本地缓存，第 2 回合仍上报旧普攻自动包，服务端应实时改为施放万剑归宗
	session.Dispatch(buildAutoCmd(1, 2, player.CharID, 1, 70002, 0, 0))
	if !waitActionInRange(r2Start, player.CharID, 99, "万剑归宗") {
		t.Fatalf("战斗中通过技能面板设置【万剑归宗】后，第 2 回合未能立即释放该技能")
	}

	// 第 3 回合模拟玩家在战斗内 Form 107 自动设切换为【御剑诀】（直接随 1041 上报新技能）
	r3Start := getReceivedCount()
	turnAck2 := protocol.NewPacket(protocol.OpBattleControl)
	turnAck2.AddByte(2)
	session.Dispatch(turnAck2)
	if !waitTurnEnter(r3Start, 3) {
		t.Fatalf("第 2 回合结束确认后应进入第 3 回合")
	}
	session.Dispatch(buildAutoCmd(99, 3, player.CharID, 1, 70002, yuJianLogic.ClientID, 1))
	if !waitActionInRange(r3Start, player.CharID, 99, "御剑诀") {
		t.Fatalf("战斗中通过自动设定窗口切换【御剑诀】后，第 3 回合未能立即释放该技能")
	}

	// 第 4 回合再次通过技能面板切换回【万剑归宗】，即便客户端 1041 仍携带缓存的【御剑诀】，也应立即改放【万剑归宗】
	r4Start := getReceivedCount()
	turnAck3 := protocol.NewPacket(protocol.OpBattleControl)
	turnAck3.AddByte(2)
	session.Dispatch(turnAck3)
	if !waitTurnEnter(r4Start, 4) {
		t.Fatalf("第 3 回合结束确认后应进入第 4 回合")
	}
	session.Dispatch(autoSetPkt)
	session.Dispatch(buildAutoCmd(99, 4, player.CharID, 1, 70002, yuJianLogic.ClientID, 1))
	if !waitActionInRange(r4Start, player.CharID, 99, "万剑归宗") {
		t.Fatalf("战斗中再次通过技能面板切换回【万剑归宗】后，第 4 回合未能立即生效")
	}

	_ = serverConn.Close()
	<-done
}

// TestAutoBattleContinuousTurnsWithoutClientResendAndCancel 验证真实客户端仅首回合发送一次 9 字段自动包后服务端可持续自动推进后续回合，且动画中取消自动不乱发 1040/1
func TestAutoBattleContinuousTurnsWithoutClientResendAndCancel(t *testing.T) {
	restoreDelay := app.SetAutoBattleTurnDelayForTest(25 * time.Millisecond)
	defer restoreDelay()

	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	var (
		mu       sync.Mutex
		received []*protocol.Packet
	)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			pkt, err := protocol.ReadFrame(clientConn)
			if err != nil {
				return
			}
			mu.Lock()
			received = append(received, pkt)
			mu.Unlock()
		}
	}()

	getReceivedCount := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(received)
	}

	waitPacket := func(startIdx int, timeout time.Duration, match func(*protocol.Packet) bool) bool {
		deadline := time.Now().Add(timeout)
		for time.Now().Before(deadline) {
			mu.Lock()
			for i := startIdx; i < len(received); i++ {
				if match(received[i]) {
					mu.Unlock()
					return true
				}
			}
			mu.Unlock()
			time.Sleep(5 * time.Millisecond)
		}
		return false
	}

	buildAutoCmd := func(action int32, side int8, actorID int32, actorPos int32, targetID int32) *protocol.Packet {
		return protocol.NewPacket(protocol.OpBattleCommand).
			AddInt(action).
			AddByte(side).
			AddInt(actorID).
			AddInt(actorPos).
			AddInt(targetID).
			AddInt(0).
			AddInt(0).
			AddInt(0).
			AddByte(1)
	}

	player := app.NewPlayer(serverConn, 3099, 0, 899, "挂机剑仙", int16(app.SectShushan)*10, 1, 100411)
	player.MapID = tw_map.ChanganMapID
	player.X = 12
	player.Y = 46

	session := app.NewGameSession(serverConn)
	session.SetPlayerForTest(player)
	session.SetStageForTest(app.StageInWorld)
	session.StartBattleWithEnemies(nil, []app.BattleEnemyCombatant{
		{ID: 70002, Name: "试炼巨木", Level: 10, HP: 50000, MaxHP: 50000, PhysAtk: 50, PhysDef: 30},
	})

	// 第 1 回合客户端开启自动并仅上报一次 9 字段自动指令（随后客户端 ao.g 置 false，不再重发 1041）
	r1Start := getReceivedCount()
	session.Dispatch(buildAutoCmd(1, 1, player.CharID, 1, 70002))
	if !waitPacket(r1Start, 500*time.Millisecond, func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetInteger(0)
		rnd, _ := pkt.GetInteger(4)
		return pkt.OpCode == protocol.OpBattleControl && sub == 2 && int32(rnd) == 1
	}) {
		t.Fatalf("第 1 回合未能正常生成 1040/2 播放指令")
	}

	// 客户端回传第 1 回合动画播放完成确认（1040/2），且第 2 回合不再发送任何 1041
	r2Start := getReceivedCount()
	session.Dispatch(protocol.NewPacket(protocol.OpBattleControl).AddByte(2))
	if !waitPacket(r2Start, 500*time.Millisecond, func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetInteger(0)
		rnd, _ := pkt.GetInteger(3)
		return pkt.OpCode == protocol.OpBattleControl && sub == 1 && int32(rnd) == 2
	}) {
		t.Fatalf("第 1 回合确认后未收到第 2 回合 1040/1")
	}
	if !waitPacket(r2Start, 500*time.Millisecond, func(pkt *protocol.Packet) bool {
		rnd, _ := pkt.GetInteger(0)
		aid, _ := pkt.GetInteger(1)
		return pkt.OpCode == protocol.OpBattleAction && int32(rnd) == 2 && int32(aid) == player.CharID
	}) {
		t.Fatalf("客户端未重发 1041 时服务端未能自动推进第 2 回合出手（发生自动战斗卡死）")
	}
	if !waitPacket(r2Start, 500*time.Millisecond, func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetInteger(0)
		rnd, _ := pkt.GetInteger(4)
		return pkt.OpCode == protocol.OpBattleControl && sub == 2 && int32(rnd) == 2
	}) {
		t.Fatalf("第 2 回合自动出手后未收到 1040/2 播放指令")
	}

	// 在第 2 回合动画播放期间（awaitingAck=true）点击取消自动，发送 3 字段 201
	cancelIdx := getReceivedCount()
	session.Dispatch(protocol.NewPacket(protocol.OpBattleCommand).AddInt(201).AddByte(2).AddInt(player.CharID))
	if waitPacket(cancelIdx, 40*time.Millisecond, func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetInteger(0)
		return pkt.OpCode == protocol.OpBattleControl && sub == 1
	}) {
		t.Fatalf("动画播放期间取消自动不应提前插入 1040/1 打断动画")
	}

	// 动画播放结束上报 1040/2，应进入第 3 回合且因自动已取消不再自动出招
	r3Start := getReceivedCount()
	session.Dispatch(protocol.NewPacket(protocol.OpBattleControl).AddByte(2))
	if !waitPacket(r3Start, 500*time.Millisecond, func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetInteger(0)
		rnd, _ := pkt.GetInteger(3)
		return pkt.OpCode == protocol.OpBattleControl && sub == 1 && int32(rnd) == 3
	}) {
		t.Fatalf("第 2 回合确认后未进入第 3 回合")
	}
	if waitPacket(r3Start, 80*time.Millisecond, func(pkt *protocol.Packet) bool {
		rnd, _ := pkt.GetInteger(0)
		return pkt.OpCode == protocol.OpBattleAction && int32(rnd) == 3
	}) {
		t.Fatalf("取消自动战斗后第 3 回合不应继续自动出招")
	}

	_ = serverConn.Close()
	<-done
}

// TestBattleVitalsConsistencyAndHUDBarSync 验证进战参战封包、胜场经验同步与战后/换装血蓝怒气同步均使用真实上限且不污染怒气槽
func TestBattleVitalsConsistencyAndHUDBarSync(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	var (
		mu       sync.Mutex
		received []*protocol.Packet
	)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			pkt, err := protocol.ReadFrame(clientConn)
			if err != nil {
				return
			}
			mu.Lock()
			received = append(received, pkt)
			mu.Unlock()
		}
	}()

	player := app.NewPlayer(serverConn, 3101, 0, 991, "羽族星君", 54, 0, 200422)
	player.Level = 120
	player.MapID = tw_map.ChanganMapID
	player.X = 15
	player.Y = 47
	player.SP = 45

	ring, err := app.NewEquipmentItemFromTemplate(907050124, config.QualityImmortal)
	if err != nil {
		t.Fatalf("构造戒指失败: %v", err)
	}
	if _, err := player.AddBagItem(ring); err != nil {
		t.Fatalf("放入戒指失败: %v", err)
	}
	if _, _, err := player.EquipItemFromBag(ring.InstanceID); err != nil {
		t.Fatalf("穿戴戒指失败: %v", err)
	}

	helmet, err := app.NewEquipmentItemFromTemplate(16550103, config.QualityImmortal)
	if err != nil {
		t.Fatalf("构造头盔失败: %v", err)
	}
	if _, err := player.AddBagItem(helmet); err != nil {
		t.Fatalf("放入头盔失败: %v", err)
	}

	player.RecalculateStats()
	if player.TotalStats.MaxHP >= 5000 || player.TotalStats.MaxMP >= 2500 {
		t.Fatalf("测试前提异常: 真实上限应低于旧硬编码阈值, MaxHP=%d MaxMP=%d", player.TotalStats.MaxHP, player.TotalStats.MaxMP)
	}
	wantMaxHP := player.TotalStats.MaxHP
	wantMaxMP := player.TotalStats.MaxMP
	wantMP := wantMaxMP - 100
	if wantMP <= 50 || wantMP >= 500 {
		t.Fatalf("测试初始法力前提异常: wantMP=%d wantMaxMP=%d", wantMP, wantMaxMP)
	}
	player.HP = wantMaxHP
	player.MP = wantMP

	session := app.NewGameSession(serverConn)
	session.SetPlayerForTest(player)
	session.SetStageForTest(app.StageInWorld)

	// 触发试炼战斗并验证 1039 参战封包严禁篡改真实血蓝与上限
	confirmPkt := protocol.NewPacket(protocol.OpNPCDialog)
	confirmPkt.AddByte(4)
	confirmPkt.AddInt(70001)
	session.Dispatch(confirmPkt)
	if !session.IsInBattle() {
		t.Fatalf("确认挑战后应进入战斗")
	}

	deadline := time.Now().Add(time.Second)
	var selfCombatant *protocol.Packet
	for time.Now().Before(deadline) {
		mu.Lock()
		for _, pkt := range received {
			if pkt.OpCode == protocol.OpBattleUnit {
				id, _ := pkt.GetInt(0)
				if id == player.CharID {
					selfCombatant = pkt
					break
				}
			}
		}
		mu.Unlock()
		if selfCombatant != nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if selfCombatant == nil {
		t.Fatalf("未收到玩家参战封包 OpBattleUnit")
	}

	gotBattleHP, _ := selfCombatant.GetInt(4)
	gotBattleMP, _ := selfCombatant.GetInt(15)
	gotBattleMaxHP, _ := selfCombatant.GetInt(16)
	gotBattleMaxMP, _ := selfCombatant.GetInt(17)
	if gotBattleHP != wantMaxHP || gotBattleMaxHP != wantMaxHP || gotBattleMP != wantMP || gotBattleMaxMP != wantMaxMP {
		t.Fatalf("进战参战包血蓝遭篡改: got=(HP=%d/%d MP=%d/%d) want=(HP=%d/%d MP=%d/%d)",
			gotBattleHP, gotBattleMaxHP, gotBattleMP, gotBattleMaxMP, wantMaxHP, wantMaxHP, wantMP, wantMaxMP)
	}

	// 一击清场赢下战斗，验证 1017 经验包不再误写槽位 14 怒气且战后 1017 血蓝怒气包与真实属性一致
	player.TotalStats.MagAtk = 50000
	tianHuo := config.GetSkillLogic("天火燎原")
	if tianHuo == nil {
		t.Fatalf("未找到昆仑技能 天火燎原")
	}
	mu.Lock()
	afterEnterIdx := len(received)
	mu.Unlock()

	for round := int8(1); round <= 3 && session.IsInBattle(); round++ {
		session.Dispatch(newBattleCmdPacket(round, 100, 4, 300, tianHuo.ClientID))
		session.Dispatch(newBattleCmdPacket(round, 200, 1, 300, 0))
		session.Dispatch(protocol.NewPacket(protocol.OpBattleControl).AddByte(2))
	}
	if session.IsInBattle() {
		t.Fatalf("高攻技能清场后战斗应已结束")
	}

	time.Sleep(20 * time.Millisecond)
	mu.Lock()
	postPkts := append([]*protocol.Packet(nil), received[afterEnterIdx:]...)
	mu.Unlock()

	var expSyncPkt, vitalsSyncPkt *protocol.Packet
	for _, pkt := range postPkts {
		if pkt.OpCode != protocol.OpPlayerWealth || len(pkt.Elements) < 5 {
			continue
		}
		firstKey, _ := pkt.GetInt(3)
		if firstKey == 45 {
			expSyncPkt = pkt
		} else if firstKey == 10 {
			vitalsSyncPkt = pkt
		}
	}
	if expSyncPkt == nil {
		t.Fatalf("战斗胜利后缺少 1017 经验同步包")
	}
	expPairCount, _ := expSyncPkt.GetInt(2)
	if expPairCount != 2 {
		t.Fatalf("经验同步包键值对数量应为 2: got=%d", expPairCount)
	}
	for i := 0; i < int(expPairCount); i++ {
		k, _ := expSyncPkt.GetInt(3 + i*2)
		if k == 14 {
			t.Fatalf("经验同步包不应携带字段 14 (怒气槽): %+v", expSyncPkt.Elements)
		}
	}

	if vitalsSyncPkt == nil {
		t.Fatalf("战斗结束后缺少 1017 血蓝怒气同步包")
	}
	vitalsPairs := make(map[int32]int32)
	vitalsCount, _ := vitalsSyncPkt.GetInt(2)
	for i := 0; i < int(vitalsCount); i++ {
		k, _ := vitalsSyncPkt.GetInt(3 + i*2)
		v, _ := vitalsSyncPkt.GetInt(4 + i*2)
		vitalsPairs[k] = v
	}
	if vitalsPairs[10] != player.HP || vitalsPairs[11] != player.TotalStats.MaxHP ||
		vitalsPairs[12] != player.MP || vitalsPairs[13] != player.TotalStats.MaxMP ||
		vitalsPairs[14] != int32(player.SP) {
		t.Fatalf("战后 1017 血蓝怒气包与面板真实数值不一致: got=%v want=(HP=%d/%d MP=%d/%d SP=%d)",
			vitalsPairs, player.HP, player.TotalStats.MaxHP, player.MP, player.TotalStats.MaxMP, player.SP)
	}

	// 穿戴加蓝头盔后应立即下发更新后的 1017 MaxMP，与面板一致
	mu.Lock()
	beforeEquipIdx := len(received)
	mu.Unlock()
	session.Dispatch(protocol.NewPacket(protocol.OpInventoryAction).AddShort(4).AddInt(int32(helmet.InstanceID)))
	time.Sleep(20 * time.Millisecond)

	mu.Lock()
	equipPkts := append([]*protocol.Packet(nil), received[beforeEquipIdx:]...)
	mu.Unlock()
	var equipVitals *protocol.Packet
	for _, pkt := range equipPkts {
		if pkt.OpCode == protocol.OpPlayerWealth && len(pkt.Elements) >= 13 {
			if firstKey, _ := pkt.GetInt(3); firstKey == 10 {
				equipVitals = pkt
			}
		}
	}
	if equipVitals == nil {
		t.Fatalf("穿戴装备改变法力上限后未下发 1017 血蓝同步包")
	}
	if syncedMaxMP, _ := equipVitals.GetInt(10); syncedMaxMP != player.TotalStats.MaxMP || player.TotalStats.MaxMP <= wantMaxMP {
		t.Fatalf("穿戴加蓝头盔后 1017 MaxMP 未同步提升: synced=%d real=%d before=%d", syncedMaxMP, player.TotalStats.MaxMP, wantMaxMP)
	}

	_ = serverConn.Close()
	<-done
}

// TestTrialMonsterDynamicLevelScalingSolo 验证单人试炼怪物按玩家等级动态显示等级，并按每级血量 +30%、攻击 +5% 成长
func TestTrialMonsterDynamicLevelScalingSolo(t *testing.T) {
	app.ResetMultiplayerStateForTest()
	t.Cleanup(func() {
		app.ResetMultiplayerStateForTest()
	})

	trialNPC, ok := npc.GetNPC(70001)
	if !ok || trialNPC == nil {
		t.Fatalf("未找到试炼剑客 NPC 70001")
	}
	if trialNPC.Stats.Level != 1 || trialNPC.Stats.MaxHP != 600 || trialNPC.Stats.PhysAtk != 45 {
		t.Fatalf("试炼剑客 1 级基准属性不符: level=%d maxHP=%d physAtk=%d",
			trialNPC.Stats.Level, trialNPC.Stats.MaxHP, trialNPC.Stats.PhysAtk)
	}

	cases := []struct {
		name        string
		playerLevel int8
		wantLevel   int8
		wantMaxHP   int32
		wantPhysAtk int32
		checkAttack bool
	}{
		{name: "lv1", playerLevel: 1, wantLevel: 1, wantMaxHP: 600, wantPhysAtk: 45, checkAttack: true},
		{name: "lv10", playerLevel: 10, wantLevel: 10, wantMaxHP: 2220, wantPhysAtk: 65},
		{name: "lv100", playerLevel: 100, wantLevel: 100, wantMaxHP: 18420, wantPhysAtk: 268, checkAttack: true},
		{name: "lv120", playerLevel: 120, wantLevel: 120, wantMaxHP: 22020, wantPhysAtk: 313},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			serverConn, clientConn := net.Pipe()
			defer serverConn.Close()
			defer clientConn.Close()

			var (
				mu       sync.Mutex
				received []*protocol.Packet
			)
			done := make(chan struct{})
			go func() {
				defer close(done)
				for {
					pkt, err := protocol.ReadFrame(clientConn)
					if err != nil {
						return
					}
					mu.Lock()
					received = append(received, pkt)
					mu.Unlock()
				}
			}()

			player := app.NewPlayer(serverConn, 3200+int64(tc.playerLevel), 0, 950+int32(tc.playerLevel), "试炼测验者", 10, 1, 1004)
			player.Level = tc.playerLevel
			player.MapID = tw_map.ChanganMapID
			player.X = 12
			player.Y = 46
			player.RecalculateStats()
			player.HP = player.TotalStats.MaxHP
			player.MP = player.TotalStats.MaxMP

			session := app.NewGameSession(serverConn)
			session.SetPlayerForTest(player)
			session.SetStageForTest(app.StageInWorld)

			if !session.StartTrialBattle(trialNPC) {
				t.Fatalf("启动单人试炼战斗失败")
			}

			deadline := time.Now().Add(time.Second)
			var unitPkts []*protocol.Packet
			for time.Now().Before(deadline) {
				mu.Lock()
				unitPkts = unitPkts[:0]
				for _, pkt := range received {
					if pkt.OpCode == protocol.OpBattleUnit {
						unitPkts = append(unitPkts, pkt)
					}
				}
				mu.Unlock()
				if len(unitPkts) >= 11 {
					break
				}
				time.Sleep(5 * time.Millisecond)
			}
			if len(unitPkts) != 11 {
				t.Fatalf("单人试炼参战单位数量异常: got=%d want=11", len(unitPkts))
			}

			var enemyCount int
			var selfFound bool
			for _, pkt := range unitPkts {
				entityID, _ := pkt.GetInt(0)
				hp, _ := pkt.GetInt(4)
				displayLevel, _ := pkt.GetByte(5)
				maxHP, _ := pkt.GetInt(16)
				if entityID == player.CharID {
					selfFound = true
					if displayLevel != tc.playerLevel {
						t.Fatalf("玩家参战包显示等级错误: got=%d want=%d", displayLevel, tc.playerLevel)
					}
					continue
				}
				enemyCount++
				if displayLevel != tc.wantLevel {
					t.Fatalf("怪物显示等级错误: id=%d got=%d want=%d", entityID, displayLevel, tc.wantLevel)
				}
				if hp != tc.wantMaxHP || maxHP != tc.wantMaxHP {
					t.Fatalf("怪物血量缩放错误: id=%d got=(%d/%d) want=(%d/%d)", entityID, hp, maxHP, tc.wantMaxHP, tc.wantMaxHP)
				}
			}
			if !selfFound || enemyCount != 10 {
				t.Fatalf("参战单位构成异常: selfFound=%v enemyCount=%d", selfFound, enemyCount)
			}

			if tc.checkAttack {
				// 归零玩家防御与减伤以直接检验怪物基础攻击力成长后的单次普攻伤害
				player.TotalStats.PhysDef = 0
				player.TotalStats.PhysDamageReduce = 0
				player.TotalStats.MaxHP = 50000
				player.HP = 50000

				mu.Lock()
				beforeRoundIdx := len(received)
				mu.Unlock()

				session.Dispatch(newBattleCmdPacket(1, player.CharID, 1, 300, 0))

				var hitDmg int32
				attackDeadline := time.Now().Add(time.Second)
				for time.Now().Before(attackDeadline) && hitDmg == 0 {
					mu.Lock()
					for _, pkt := range received[beforeRoundIdx:] {
						if pkt.OpCode != protocol.OpBattleEffect || len(pkt.Elements) < 9 {
							continue
						}
						effectCount, _ := pkt.GetInt(1)
						for i := 0; i < int(effectCount); i++ {
							base := 2 + i*7
							if base+6 >= len(pkt.Elements) {
								break
							}
							eid, _ := pkt.GetInt(base)
							effType, _ := pkt.GetInt(base + 3)
							delta, _ := pkt.GetInt(base + 4)
							if eid == player.CharID && effType == 22 && delta < 0 {
								hitDmg = -delta
								break
							}
						}
						if hitDmg > 0 {
							break
						}
					}
					mu.Unlock()
					if hitDmg == 0 {
						time.Sleep(5 * time.Millisecond)
					}
				}
				if hitDmg != tc.wantPhysAtk {
					t.Fatalf("怪物普攻伤害未按每级 +5%% 缩放: got=%d want=%d", hitDmg, tc.wantPhysAtk)
				}
			}

			_ = serverConn.Close()
			<-done
		})
	}
}

// TestTrialMonsterDynamicLevelScalingTeamAverage 验证组队试炼按参战成员平均等级计算怪物等级与血量，且排除暂离队友
func TestTrialMonsterDynamicLevelScalingTeamAverage(t *testing.T) {
	trialNPC, ok := npc.GetNPC(70001)
	if !ok || trialNPC == nil {
		t.Fatalf("未找到试炼剑客 NPC 70001")
	}

	t.Run("two_member_average", func(t *testing.T) {
		app.ResetMultiplayerStateForTest()
		t.Cleanup(func() {
			app.ResetMultiplayerStateForTest()
		})

		sess1, p1, q1, _ := newPipeChatSession(t, 8301, 8301, "百级队长", 2)
		sess2, p2, q2, _ := newPipeChatSession(t, 8302, 8302, "六十级队员", 2)
		p1.Level = 100
		p2.Level = 60

		sess1.Dispatch(teamCmdPacket(0, p1.CharID))
		q1.waitForOpCode(t, protocol.OpTeamRoster)
		sess1.Dispatch(teamCmdPacket(2, p2.CharID))
		q2.waitForOpCode(t, protocol.OpTeamControl)
		sess2.Dispatch(teamCmdPacket(3, p1.CharID))
		q2.waitForOpCode(t, protocol.OpTeamRoster)
		q1.waitForOpCode(t, protocol.OpTeamRoster)
		q2.waitUntil(t, func(p *protocol.Packet) bool {
			return p.OpCode == protocol.OpTeamControl && len(p.Elements) >= 2 && p.Elements[0].Value == int16(17)
		})

		if !sess1.StartTrialBattle(trialNPC) {
			t.Fatalf("双人组队发起试炼战斗失败")
		}
		if !sess1.IsInBattle() || !sess2.IsInBattle() {
			t.Fatalf("双人组队进战状态异常: p1=%v p2=%v", sess1.IsInBattle(), sess2.IsInBattle())
		}

		const (
			wantAvgLevel = int8(80)
			wantAvgHP    = int32(14820)
		)
		for viewerName, q := range map[string]*packetCaptureQueue{"队长": q1, "队员": q2} {
			units := collectBattleUnits(t, q, 12)
			var enemyCount int
			for _, pkt := range units {
				eid, _ := pkt.GetInt(0)
				hp, _ := pkt.GetInt(4)
				lvl, _ := pkt.GetByte(5)
				maxHP, _ := pkt.GetInt(16)
				switch eid {
				case p1.CharID:
					if lvl != 100 {
						t.Fatalf("%s视角队长显示等级错误: got=%d want=100", viewerName, lvl)
					}
				case p2.CharID:
					if lvl != 60 {
						t.Fatalf("%s视角队员显示等级错误: got=%d want=60", viewerName, lvl)
					}
				default:
					enemyCount++
					if lvl != wantAvgLevel {
						t.Fatalf("%s视角怪物平均等级错误: id=%d got=%d want=%d", viewerName, eid, lvl, wantAvgLevel)
					}
					if hp != wantAvgHP || maxHP != wantAvgHP {
						t.Fatalf("%s视角怪物平均等级血量错误: id=%d got=(%d/%d) want=(%d/%d)", viewerName, eid, hp, maxHP, wantAvgHP, wantAvgHP)
					}
				}
			}
			if enemyCount != 10 {
				t.Fatalf("%s视角敌方数量异常: got=%d want=10", viewerName, enemyCount)
			}
		}
	})

	t.Run("away_member_excluded_from_average", func(t *testing.T) {
		app.ResetMultiplayerStateForTest()
		t.Cleanup(func() {
			app.ResetMultiplayerStateForTest()
		})

		sess1, p1, q1, _ := newPipeChatSession(t, 8311, 8311, "百级队长", 2)
		sess2, p2, q2, _ := newPipeChatSession(t, 8312, 8312, "四十级跟队", 2)
		sess3, p3, q3, _ := newPipeChatSession(t, 8313, 8313, "十级暂离", 2)
		p1.Level = 100
		p2.Level = 40
		p3.Level = 10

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

		if !sess1.StartTrialBattle(trialNPC) {
			t.Fatalf("含暂离成员的队伍发起试炼战斗失败")
		}
		if sess3.IsInBattle() {
			t.Fatalf("暂离队员不应被拉入试炼战斗")
		}

		// 实际参战为 100 级队长与 40 级跟队队员，平均等级应为 70，而非含 10 级暂离队员的 50
		const (
			wantTeamLevel = int8(70)
			wantTeamHP    = int32(13020)
		)
		units1 := collectBattleUnits(t, q1, 12)
		for _, pkt := range units1 {
			eid, _ := pkt.GetInt(0)
			if eid == p1.CharID || eid == p2.CharID {
				continue
			}
			lvl, _ := pkt.GetByte(5)
			maxHP, _ := pkt.GetInt(16)
			if lvl != wantTeamLevel || maxHP != wantTeamHP {
				t.Fatalf("排除暂离队友后的怪物等级/血量错误: got=(Lv %d, HP %d) want=(Lv %d, HP %d)",
					lvl, maxHP, wantTeamLevel, wantTeamHP)
			}
		}

		// 暂离队员自行开战按单人自身等级 10 级计算
		if !sess3.StartTrialBattle(trialNPC) {
			t.Fatalf("暂离队员单人发起试炼战斗失败")
		}
		units3 := collectBattleUnits(t, q3, 11)
		for _, pkt := range units3 {
			eid, _ := pkt.GetInt(0)
			if eid == p3.CharID {
				continue
			}
			lvl, _ := pkt.GetByte(5)
			maxHP, _ := pkt.GetInt(16)
			if lvl != 10 || maxHP != 2220 {
				t.Fatalf("暂离队员单人开战怪物等级/血量错误: got=(Lv %d, HP %d) want=(Lv 10, HP 2220)", lvl, maxHP)
			}
		}
	})
}


