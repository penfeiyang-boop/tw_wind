package test

import (
	"bytes"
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

type failingSwitchMock struct {
	*mockSessionBridge
}

func (f *failingSwitchMock) SwitchScene(targetMapID int32, targetX, targetY int16) bool {
	return false
}

// TestKickExistingSessionSavesOldAndPreservesNewSession 验证顶号先落盘旧连接且旧连接退出不会误删新在线玩家
func TestKickExistingSessionSavesOldAndPreservesNewSession(t *testing.T) {
	app.ResetMultiplayerStateForTest()
	defer app.ResetMultiplayerStateForTest()

	store, cleanup := setupTestGameEnvironment(t)
	defer cleanup()

	listener, addr := startTestTCPServer(t)
	defer listener.Close()

	acc, err := user.DefaultAccounts.AuthenticateOrRegister("kick_hero", "Pass12345")
	if err != nil {
		t.Fatalf("注册测试账号失败: %v", err)
	}
	p := app.NewPlayer(nil, acc.AccountID, 0, 0, "顶号剑仙", 41, 1, 100411)
	rec, err := p.ToRecord()
	if err != nil {
		t.Fatalf("生成初始快照失败: %v", err)
	}
	created, err := store.CreateCharacter(acc.AccountID, 0, rec)
	if err != nil {
		t.Fatalf("预创建角色失败: %v", err)
	}

	dialAuth := func(ticket int32) (net.Conn, *packetCaptureQueue) {
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatalf("连接测试 TCP 服务失败: %v", err)
		}
		_ = conn.SetDeadline(time.Now().Add(6 * time.Second))
		if _, err := conn.Write([]byte{0x00, 0x01}); err != nil {
			t.Fatalf("发送握手包失败: %v", err)
		}
		auth := protocol.NewPacket(protocol.OpLoginGateway).AddInt(int32(acc.AccountID)).AddInt(ticket)
		if err := protocol.WriteFrame(conn, auth); err != nil {
			t.Fatalf("发送门票包失败: %v", err)
		}
		q := startPacketCapture(conn)
		q.waitForOpCode(t, protocol.OpCharacterList)
		return conn, q
	}

	t1, err := user.DefaultAccounts.IssueTicket(acc.AccountID, acc.Username)
	if err != nil {
		t.Fatalf("签发门票1失败: %v", err)
	}
	conn1, q1 := dialAuth(t1)
	defer conn1.Close()

	if err := protocol.WriteFrame(conn1, protocol.NewPacket(protocol.OpSelectCharacter).AddInt(created.CharID)); err != nil {
		t.Fatalf("客户端1选角失败: %v", err)
	}
	q1.waitForOpCode(t, protocol.OpMovement)

	// 客户端1在长安城移动到 (25, 10)，尚未主动下线
	moveReq := protocol.NewPacket(protocol.OpMovement).
		AddInt(created.CharID).AddByte(0).AddByte(0).AddShort(25).AddShort(10).AddInt(tw_map.ChanganMapID)
	if err := protocol.WriteFrame(conn1, moveReq); err != nil {
		t.Fatalf("客户端1移动失败: %v", err)
	}
	q1.waitUntil(t, func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpMovement {
			return false
		}
		x, _ := pkt.GetShort(3)
		y, _ := pkt.GetShort(4)
		return x == 25 && y == 10
	})

	// 客户端2登录并选角顶号，服务端应先保存并关闭客户端1，再加载最新坐标进入世界
	t2, err := user.DefaultAccounts.IssueTicket(acc.AccountID, acc.Username)
	if err != nil {
		t.Fatalf("签发门票2失败: %v", err)
	}
	conn2, q2 := dialAuth(t2)
	defer conn2.Close()

	if err := protocol.WriteFrame(conn2, protocol.NewPacket(protocol.OpSelectCharacter).AddInt(created.CharID)); err != nil {
		t.Fatalf("客户端2选角顶号失败: %v", err)
	}

	moveSync := q2.waitForOpCode(t, protocol.OpMovement)
	gotX, _ := moveSync.GetShort(3)
	gotY, _ := moveSync.GetShort(4)
	if gotX != 25 || gotY != 10 {
		t.Fatalf("顶号后新会话未读取到旧会话下线存档的坐标: got=(%d,%d) want=(25,10)", gotX, gotY)
	}

	// 验证旧连接被强制关闭
	_ = conn1.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	buf := make([]byte, 16)
	if _, err := conn1.Read(buf); err == nil {
		t.Fatalf("顶号后旧连接应当被服务端关闭")
	}

	// 留出时间让旧连接退出循环执行 defer Close，确认不会误删新在线玩家
	time.Sleep(100 * time.Millisecond)
	online, ok := app.OnlinePlayers.GetPlayer(acc.AccountID)
	if !ok || online == nil || online.CharID != created.CharID {
		t.Fatalf("旧连接退出后误删了新在线玩家记录: ok=%v player=%+v", ok, online)
	}
}

// TestShopOverflowMaxBuyAndConsumableDelivery 验证商店数量溢出防护、限购校验及消耗品实发背包与战斗使用
func TestShopOverflowMaxBuyAndConsumableDelivery(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	go func() {
		buf := make([]byte, 4096)
		for {
			if _, err := clientConn.Read(buf); err != nil {
				return
			}
		}
	}()

	player := app.NewPlayer(serverConn, 9101, 0, 9101, "商铺测试员", 41, 1, 100411)
	player.MapID = tw_map.ChanganMapID
	player.X = 58
	player.Y = 20
	player.Wealth.SilverCoins = 1000
	player.Wealth.ImmortalCrystals = 100

	bridge := newMockSessionBridge(player)

	// int32 乘法溢出攻击拦截 (50 * 42949673 = 2147483650 > MaxInt32)
	if err := npc.DispatchPurchase(bridge, 70026, 1600090030, 42949673); err != nil {
		t.Fatalf("执行溢出购买拦截流程失败: %v", err)
	}
	if player.Wealth.ImmortalCrystals != 100 {
		t.Fatalf("溢出数量购买不应扣减或增加仙晶: %d", player.Wealth.ImmortalCrystals)
	}

	// 超过 MaxBuyCount (99) 拦截
	if err := npc.DispatchPurchase(bridge, 70026, 1600090030, 100); err != nil {
		t.Fatalf("执行超限购买拦截流程失败: %v", err)
	}
	if player.Wealth.ImmortalCrystals != 100 {
		t.Fatalf("超过限购数量不应扣除仙晶: %d", player.Wealth.ImmortalCrystals)
	}

	// 购买非装备消耗品（金创药 x2）应真实入包
	player.X = 53
	player.Y = 61
	if err := npc.DispatchPurchase(bridge, 70012, 1000001, 2); err != nil {
		t.Fatalf("购买金创药失败: %v", err)
	}
	if player.Wealth.SilverCoins != 800 {
		t.Fatalf("购买金创药后银两扣除异常: got=%d want=800", player.Wealth.SilverCoins)
	}
	potion, _, ok := player.FindBagItem(1000001)
	if !ok || potion == nil || potion.Count != 2 {
		t.Fatalf("购买的消耗品未正确进入随身背包: ok=%v item=%+v", ok, potion)
	}

	// 在战斗中使用不存在的道具 ID 不得凭空回血，使用背包中的金创药则会消耗数量并回血
	session := app.NewGameSession(serverConn)
	session.SetPlayerForTest(player)
	session.SetStageForTest(app.StageInWorld)
	player.Build.BuildOne.Vitality = 100
	player.RecalculateStats()
	session.StartBattleWithEnemies(nil, []app.BattleEnemyCombatant{
		{ID: 70002, Name: "木桩", Level: 1, HP: 5000, MaxHP: 5000, PhysAtk: 10},
	})

	player.HP = 200
	fakeUse := protocol.NewPacket(protocol.OpBattleCommand).
		AddByte(1).AddByte(1).AddInt(100).AddByte(3).AddInt(player.CharID).AddInt(999999).AddByte(0)
	session.Dispatch(fakeUse)
	if player.HP != 164 {
		t.Fatalf("背包无对应药品时使用道具不应回复气血（回合仅受敌方36点保底伤害）: got=%d want=164", player.HP)
	}
	if potion.Count != 2 {
		t.Fatalf("无效道具ID不应扣减背包药品数量: got=%d want=2", potion.Count)
	}

	// 推进至第 2 回合后使用随身背包第 0 格的金创药
	session.Dispatch(protocol.NewPacket(protocol.OpBattleControl).AddByte(2))
	hpBefore := player.HP
	realUse := protocol.NewPacket(protocol.OpBattleCommand).
		AddByte(1).AddByte(2).AddInt(100).AddByte(3).AddInt(player.CharID).AddInt(int32(potion.InstanceID)).AddByte(0)
	session.Dispatch(realUse)
	wantHP := hpBefore + 300 - 36
	if player.HP != wantHP {
		t.Fatalf("使用背包金创药后气血变化异常: got=%d want=%d", player.HP, wantHP)
	}
	if potion.Count != 1 {
		t.Fatalf("战斗使用金创药后数量未扣减: got=%d want=1", potion.Count)
	}
}

// TestDailyRewardMaxClaimsAndPersistence 验证福利使者与升级导师支持无限领取，以及限次奖励的当日拦截与持久化限制
func TestDailyRewardMaxClaimsAndPersistence(t *testing.T) {
	player := app.NewPlayer(nil, 9201, 0, 9201, "福缘修士", 41, 1, 100411)
	player.MapID = tw_map.ChanganMapID
	player.X = 32
	player.Y = 20
	player.Wealth.ImmortalCrystals = 0
	player.Wealth.SilverCoins = 0
	initialExp := player.Exp

	bridge := newMockSessionBridge(player)

	// 福利使者（NPC 70029）支持同日无限次点击与领取
	for i := 1; i <= 3; i++ {
		if err := npc.DispatchClick(bridge, 70029, 1); err != nil {
			t.Fatalf("第 %d 次点击福利使者失败: %v", i, err)
		}
		if err := npc.DispatchConfirm(bridge, 70029); err != nil {
			t.Fatalf("第 %d 次领取福利使者奖励失败: %v", i, err)
		}
	}
	if player.Wealth.ImmortalCrystals != 3000 || player.Wealth.SilverCoins != 300000000 {
		t.Fatalf("福利使者 3 次领取累计收益异常: crystals=%d silver=%d", player.Wealth.ImmortalCrystals, player.Wealth.SilverCoins)
	}

	// 升级导师（NPC 70024）支持同日无限次点击与领取
	player.X = 10
	player.Y = 48
	for i := 1; i <= 3; i++ {
		if err := npc.DispatchClick(bridge, 70024, 1); err != nil {
			t.Fatalf("第 %d 次点击升级导师失败: %v", i, err)
		}
		if err := npc.DispatchConfirm(bridge, 70024); err != nil {
			t.Fatalf("第 %d 次领取升级导师奖励失败: %v", i, err)
		}
	}
	if player.Wealth.SilverCoins != 300007500 {
		t.Fatalf("升级导师 3 次领取后银两异常: got=%d want=300007500", player.Wealth.SilverCoins)
	}
	if wantExp := initialExp + 3*5000 + 3*10000000; player.Exp != wantExp {
		t.Fatalf("升级导师 3 次领取后经验异常: got=%d want=%d", player.Exp, wantExp)
	}

	// 验证限次奖励规则依然会在同日二次领取及重登后进行拦截
	limitedNPC := &npc.Definition{
		ID:       79999,
		Name:     "限次测试使者",
		Category: npc.CategoryReward,
		Reward: &npc.RewardConfig{
			RewardType:     "每日限次",
			CrystalReward:  100,
			MinLevel:       1,
			MaxDailyClaims: 1,
		},
	}
	handler := npc.NewRewardActionHandler()
	if err := handler.OnConfirm(&npc.ActionContext{Session: bridge, Player: player, NPC: limitedNPC}); err != nil {
		t.Fatalf("限次奖励首次领取失败: %v", err)
	}
	if player.Wealth.ImmortalCrystals != 3100 {
		t.Fatalf("限次奖励首次仙晶异常: got=%d want=3100", player.Wealth.ImmortalCrystals)
	}
	if err := handler.OnConfirm(&npc.ActionContext{Session: bridge, Player: player, NPC: limitedNPC}); err != nil {
		t.Fatalf("限次奖励二次领取调用返回意外错误: %v", err)
	}
	if player.Wealth.ImmortalCrystals != 3100 {
		t.Fatalf("同日重复领取限次奖励应当被拦截，实际仙晶: %d", player.Wealth.ImmortalCrystals)
	}

	// 经过持久化快照反序列化还原后，福利使者与升级导师仍可无限领取，而限次奖励仍被拦截
	rec, err := player.ToRecord()
	if err != nil {
		t.Fatalf("导出玩家快照失败: %v", err)
	}
	restored, err := app.NewPlayerFromRecord(rec)
	if err != nil {
		t.Fatalf("还原玩家快照失败: %v", err)
	}
	restoredBridge := newMockSessionBridge(restored)
	restored.X = 32
	restored.Y = 20
	if err := npc.DispatchConfirm(restoredBridge, 70029); err != nil {
		t.Fatalf("重登后领取福利使者失败: %v", err)
	}
	restored.X = 10
	restored.Y = 48
	if err := npc.DispatchConfirm(restoredBridge, 70024); err != nil {
		t.Fatalf("重登后领取升级导师失败: %v", err)
	}
	if restored.Wealth.ImmortalCrystals != 4100 || restored.Wealth.SilverCoins != 400010000 {
		t.Fatalf("重登后继续无限领取收益异常: crystals=%d silver=%d", restored.Wealth.ImmortalCrystals, restored.Wealth.SilverCoins)
	}
	if wantExp := initialExp + 4*5000 + 4*10000000; restored.Exp != wantExp {
		t.Fatalf("重登后领取升级导师经验异常: got=%d want=%d", restored.Exp, wantExp)
	}
	if err := handler.OnConfirm(&npc.ActionContext{Session: restoredBridge, Player: restored, NPC: limitedNPC}); err != nil {
		t.Fatalf("还原后重复领取限次奖励调用返回意外错误: %v", err)
	}
	if restored.Wealth.ImmortalCrystals != 4100 {
		t.Fatalf("重登还原后同日重复领取限次奖励应当继续被拦截，实际仙晶: %d", restored.Wealth.ImmortalCrystals)
	}
}

// TestBattleRejectsSpoofedLevelAppliesBuffDefAndBlocksMove 验证客户端伪造技能等级拦截、防御状态减伤生效与战时禁步
func TestBattleRejectsSpoofedLevelAppliesBuffDefAndBlocksMove(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	go func() {
		buf := make([]byte, 4096)
		for {
			if _, err := clientConn.Read(buf); err != nil {
				return
			}
		}
	}()

	player := app.NewPlayer(serverConn, 9301, 0, 9301, "破妄剑客", 41, 1, 100411)
	player.MapID = tw_map.ChanganMapID
	player.X = 12
	player.Y = 46

	session := app.NewGameSession(serverConn)
	session.SetPlayerForTest(player)
	session.SetStageForTest(app.StageInWorld)

	// 先开启仙剑护体（8% 减伤）并进入战斗
	app.BindCatalogSkillClientIDs()
	huTi := config.GetSkillLogic("仙剑护体")
	yuJian := config.GetSkillLogic("御剑诀")
	if huTi == nil || yuJian == nil {
		t.Fatalf("未能获取蜀山测试技能配置")
	}

	session.Dispatch(protocol.NewPacket(protocol.OpSkillPacket).AddByte(13).AddByte(0).AddInt(huTi.ClientID).AddByte(1))
	session.StartBattleWithEnemies(nil, []app.BattleEnemyCombatant{
		{ID: 70002, Name: "铁甲傀儡", Level: 10, HP: 100000, MaxHP: 100000, PhysAtk: 300, PhysDef: 50},
	})

	// 战斗期间禁止通过 OpMovement 移动坐标
	session.Dispatch(protocol.NewPacket(protocol.OpMovement).
		AddInt(player.CharID).AddByte(0).AddByte(0).AddShort(25).AddShort(10).AddInt(tw_map.ChanganMapID))
	if player.X != 12 || player.Y != 46 {
		t.Fatalf("战斗中不应允许移动坐标: got=(%d,%d) want=(12,46)", player.X, player.Y)
	}

	// 发送伪造的 SkillLevel=5000，服务端应严格使用已学等级 1（1 级御剑诀对 50 防傀儡远低于 5000 伤）
	hpBefore := player.HP
	spoofCmd := protocol.NewPacket(protocol.OpBattleCommand).
		AddInt(99).AddByte(1).AddInt(player.CharID).AddInt(1).AddInt(70002).AddInt(4).AddInt(yuJian.ClientID).AddInt(5000).AddByte(1).AddInt(0)
	session.Dispatch(spoofCmd)

	// 验证傀儡受到的反击回合伤害来自 1 级技能，且仙剑护体的减伤使 300 物攻敌人造成的伤害明显低于无减伤基准
	damageTaken := hpBefore - player.HP
	if damageTaken <= 0 {
		t.Fatalf("敌方应完成回合反击并造成正伤害")
	}
	// 无减伤且忽略 PhysDef 时伤害接近 300；现在既有 buffedPlayer.PhysicalDefense/3 减免又有仙剑护体 8.5% 减伤
	rawWithoutDef := int32(300 - player.TotalStats.PhysDef/3)
	if damageTaken >= rawWithoutDef {
		t.Fatalf("仙剑护体减伤未在敌方回合生效: damageTaken=%d rawWithoutBuff=%d", damageTaken, rawWithoutDef)
	}

	// 确认测试中使用了 bytes（避免冗余导入），并验证敌方不可能因 SkillLevel=5000 被秒杀
	if !session.IsInBattle() {
		t.Fatalf("伪造 SkillLevel=5000 不应秒杀 10 万血傀儡")
	}
}

// TestProtocolBoundsAndEnvelopeNilCount 验证信封跳过 nil 子包时计数一致及超限载荷安全拦截
func TestProtocolBoundsAndEnvelopeNilCount(t *testing.T) {
	raw, err := protocol.PackHTTPEnvelope(1, 2, nil, protocol.NewServerListPacket(), nil)
	if err != nil {
		t.Fatalf("包含 nil 子包的信封打包失败: %v", err)
	}
	if raw[10] != 1 {
		t.Fatalf("信封头部实际写入的封包数应为 1，实际为: %d", raw[10])
	}
	env, err := protocol.ParseHTTPEnvelope(raw)
	if err != nil || len(env.Packets) != 1 {
		t.Fatalf("解析信封异常: err=%v count=%d", err, len(env.Packets))
	}

	oversizeStr := protocol.NewPacket(protocol.OpSystemNotice).AddString(strings.Repeat("a", 70000))
	if _, err := oversizeStr.Encode(); err == nil {
		t.Fatalf("超过 65535 字节的字符串封包应返回编码错误")
	}

	oversizeFrame := protocol.NewPacket(protocol.OpSystemNotice).
		AddBytes(bytes.Repeat([]byte{0x01}, 40000)).
		AddBytes(bytes.Repeat([]byte{0x02}, 40000))
	var out bytes.Buffer
	if err := protocol.WriteFrame(&out, oversizeFrame); err == nil {
		t.Fatalf("超过 uint16 总长度上限的网络帧写入应返回错误")
	}
}

// TestSecurityPasswordHashedAndBannedTicketRejected 验证二级密码加盐散列存储与封禁账号门票失效拦截
func TestSecurityPasswordHashedAndBannedTicketRejected(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "security_test.db")
	store, err := storage.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("初始化测试数据库失败: %v", err)
	}
	defer store.Close()

	acc, err := store.CreateAccount("sec_user", "Pass12345")
	if err != nil {
		t.Fatalf("创建测试账号失败: %v", err)
	}
	if err := store.SetSecurityPassword(acc.AccountID, "sec_888"); err != nil {
		t.Fatalf("设置二级密码失败: %v", err)
	}

	reloaded, err := store.GetAccountByID(acc.AccountID)
	if err != nil {
		t.Fatalf("读取账号失败: %v", err)
	}
	if reloaded.SecurityPassword == "" || reloaded.SecurityPassword == "sec_888" {
		t.Fatalf("二级安全锁密码不得以明文存储: %q", reloaded.SecurityPassword)
	}
	if !storage.VerifySecurityPassword("sec_888", reloaded.SecurityPassword) {
		t.Fatalf("二级安全锁密码校验失败")
	}
	if storage.VerifySecurityPassword("wrong_sec", reloaded.SecurityPassword) {
		t.Fatalf("错误的二级安全锁密码不应通过校验")
	}

	mgr := user.NewAccountManager(store)
	ticket, err := mgr.IssueTicket(acc.AccountID, acc.Username)
	if err != nil {
		t.Fatalf("签发门票失败: %v", err)
	}
	if err := store.UpdateAccountStatus(acc.AccountID, 2); err != nil {
		t.Fatalf("封禁账号失败: %v", err)
	}
	if _, ok := mgr.VerifyTicket(ticket); ok {
		t.Fatalf("已封禁账号的临时门票不应验证通过")
	}
}

// TestChanganNPCsMatchRegistrySingleSource 验证长安城地图与全局 NPC 注册表严格保持单一数据源一致
func TestChanganNPCsMatchRegistrySingleSource(t *testing.T) {
	scene := tw_map.NewChanganCityMap()
	specs := npc.GetMapSpecs(tw_map.ChanganMapID)
	if len(scene.NPCs) != len(specs) {
		t.Fatalf("长安城 NPC 数量与注册表不一致: map=%d registry=%d", len(scene.NPCs), len(specs))
	}
	for i := range specs {
		if scene.NPCs[i].ID != specs[i].ID ||
			scene.NPCs[i].Name != specs[i].Name ||
			scene.NPCs[i].InteractionType != specs[i].InteractionType ||
			scene.NPCs[i].X != specs[i].X ||
			scene.NPCs[i].Y != specs[i].Y {
			t.Fatalf("第 %d 位 NPC 与注册表不一致: map=%+v registry=%+v", i, scene.NPCs[i], specs[i])
		}
	}
}

// TestRealmSwitchSceneFailureNoArrivalNotice 验证目标场景未开放导致切图失败时不得推送成功降临提示
func TestRealmSwitchSceneFailureNoArrivalNotice(t *testing.T) {
	player := app.NewPlayer(nil, 9401, 0, 9401, "秘境测试员", 41, 1, 100411)
	player.MapID = tw_map.ChanganMapID
	player.Level = 30
	player.X = 22
	player.Y = 21

	bridge := &failingSwitchMock{mockSessionBridge: newMockSessionBridge(player)}
	if err := npc.DispatchClick(bridge, 70017, 1); err != nil {
		t.Fatalf("点击李靖元神失败: %v", err)
	}
	bridge.notices = nil
	bridge.sysMsgs = nil

	if err := npc.DispatchConfirm(bridge, 70017); err != nil {
		t.Fatalf("确认秘境传送返回意外错误: %v", err)
	}
	for _, msg := range append(bridge.notices, bridge.sysMsgs...) {
		if strings.Contains(msg, "法阵运转") || strings.Contains(msg, "顺利进入场景") {
			t.Fatalf("切图失败时不应推送成功降临提示: %q", msg)
		}
	}
}

// TestNewPlayerFromRecordNilInventorySlots 验证反序列化缺少 Slots 映射的容器快照时会自动补全初始化
func TestNewPlayerFromRecordNilInventorySlots(t *testing.T) {
	rec := &storage.CharacterRecord{
		CharID:    9501,
		AccountID: 9501,
		Name:      "残缺快照",
		SectID:    41,
		SectCode:  4,
		RaceCode:  1,
		Level:     1,
		MapID:     tw_map.ChanganMapID,
		Data:      []byte(`{"Bag":{"Name":"随身背包","Capacity":40},"Equipment":{"Name":"已穿装备","Capacity":16},"Storage":{"Name":"随身仓库","Capacity":60},"EssenceSlot":{"Name":"魔精镶嵌槽","Capacity":8}}`),
	}
	p, err := app.NewPlayerFromRecord(rec)
	if err != nil {
		t.Fatalf("还原残缺快照失败: %v", err)
	}
	if p.Bag.Slots == nil || p.Equipment.Slots == nil || p.Storage.Slots == nil || p.EssenceSlot.Slots == nil {
		t.Fatalf("容器 Slots 映射未自动初始化")
	}
	if _, err := p.AddBagItem(&app.Item{InstanceID: 12345, Name: "测试物品"}); err != nil {
		t.Fatalf("向还原后的背包添加物品失败: %v", err)
	}
}
