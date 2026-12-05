package test

import (
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"tw_wind/config"
	"tw_wind/lib/app"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/protocol"
	"tw_wind/lib/user"
)

type packetCaptureQueue struct {
	ch chan *protocol.Packet
}

func startPacketCapture(conn net.Conn) *packetCaptureQueue {
	q := &packetCaptureQueue{ch: make(chan *protocol.Packet, 256)}
	go func() {
		for {
			pkt, err := protocol.ReadFrame(conn)
			if err != nil {
				return
			}
			q.ch <- pkt
		}
	}()
	return q
}

func (q *packetCaptureQueue) next(t *testing.T) *protocol.Packet {
	t.Helper()
	select {
	case pkt := <-q.ch:
		return pkt
	case <-time.After(3 * time.Second):
		t.Fatalf("等待服务端下发协议帧超时")
		return nil
	}
}

func (q *packetCaptureQueue) waitForOpCode(t *testing.T, opCode uint16) *protocol.Packet {
	t.Helper()
	for {
		pkt := q.next(t)
		if pkt.OpCode == opCode {
			return pkt
		}
	}
}

func (q *packetCaptureQueue) waitUntil(t *testing.T, match func(*protocol.Packet) bool) *protocol.Packet {
	t.Helper()
	for {
		pkt := q.next(t)
		if match(pkt) {
			return pkt
		}
	}
}

func (q *packetCaptureQueue) assertNoPacketWithin(t *testing.T, wait time.Duration, forbid func(*protocol.Packet) bool) {
	t.Helper()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for {
		select {
		case pkt := <-q.ch:
			if forbid(pkt) {
				t.Fatalf("收到预期之外的封包: OpCode=%d Elements=%+v", pkt.OpCode, pkt.Elements)
			}
		case <-timer.C:
			return
		}
	}
}

func dialAndEnterWorld(t *testing.T, addr, username, charName string, sectID int16, race int8) (net.Conn, *packetCaptureQueue, int32) {
	t.Helper()

	acc, err := user.DefaultAccounts.AuthenticateOrRegister(username, "TestPass123")
	if err != nil {
		t.Fatalf("注册测试账号 %s 失败: %v", username, err)
	}
	ticket, err := user.DefaultAccounts.IssueTicket(acc.AccountID, acc.Username)
	if err != nil {
		t.Fatalf("签发登录门票失败: %v", err)
	}

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("连接测试服务器失败: %v", err)
	}
	_ = conn.SetDeadline(time.Now().Add(8 * time.Second))

	if _, err := conn.Write([]byte{0x00, 0x01}); err != nil {
		t.Fatalf("发送握手帧失败: %v", err)
	}

	authPkt := protocol.NewPacket(protocol.OpLoginGateway).
		AddInt(int32(acc.AccountID)).
		AddInt(ticket)
	if err := protocol.WriteFrame(conn, authPkt); err != nil {
		t.Fatalf("发送认证请求失败: %v", err)
	}

	q := startPacketCapture(conn)
	q.waitForOpCode(t, protocol.OpOpenCreationUI)

	createPkt := protocol.NewPacket(protocol.OpCreateCharacter).
		AddString(charName).
		AddByte(race).
		AddShort(sectID)
	if err := protocol.WriteFrame(conn, createPkt); err != nil {
		t.Fatalf("发送创角请求失败: %v", err)
	}
	listPkt := q.waitForOpCode(t, protocol.OpCharacterList)
	charID, ok := listPkt.GetInt(1)
	if !ok || charID <= 0 {
		t.Fatalf("创建角色返回无效 CharID: %+v", listPkt.Elements)
	}

	selectPkt := protocol.NewPacket(protocol.OpSelectCharacter).AddInt(charID)
	if err := protocol.WriteFrame(conn, selectPkt); err != nil {
		t.Fatalf("发送进入世界请求失败: %v", err)
	}

	q.waitUntil(t, func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpMovement {
			return false
		}
		id, ok := pkt.GetInt(0)
		return ok && id == charID
	})

	return conn, q, charID
}

func assertOtherPlayerAppeared(t *testing.T, q *packetCaptureQueue, targetID int32, targetName string, targetSect int16, x, y int16) {
	t.Helper()
	appPkt := q.waitUntil(t, func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpOtherPlayerAppearance {
			return false
		}
		id, ok := pkt.GetInt(0)
		return ok && id == targetID
	})
	if len(appPkt.Elements) != 30 {
		t.Fatalf("1014 外观封包字段数量异常: got=%d want=30", len(appPkt.Elements))
	}
	if sectVal, ok := appPkt.GetInt(3); !ok || sectVal != int32(targetSect) {
		t.Fatalf("1014 门派编码不匹配: got=%d want=%d", sectVal, targetSect)
	}
	if lv, ok := appPkt.GetShort(6); !ok || lv < 1 {
		t.Fatalf("1014 等级字段类型或数值异常: ok=%v lv=%d", ok, lv)
	}
	if gx, ok := appPkt.GetShort(7); !ok || gx != x {
		t.Fatalf("1014 X 坐标不匹配: got=%d want=%d", gx, x)
	}
	if gy, ok := appPkt.GetShort(8); !ok || gy != y {
		t.Fatalf("1014 Y 坐标不匹配: got=%d want=%d", gy, y)
	}
	if _, ok := appPkt.GetShort(17); !ok {
		t.Fatalf("1014 善恶字段类型必须为 Short（下标 17）")
	}
	if name, ok := appPkt.GetString(18); !ok || name != targetName {
		t.Fatalf("1014 角色名不匹配: got=%q want=%q", name, targetName)
	}
	if sectCode, ok := appPkt.GetByte(20); !ok || sectCode < 1 || sectCode > 8 {
		t.Fatalf("1014 门派序号字段类型或范围异常（下标 20）: ok=%v sectCode=%d", ok, sectCode)
	}
	if headMask, ok := appPkt.GetByte(21); !ok || headMask != 0 {
		t.Fatalf("1014 头饰偏移字段必须为 Byte(0)（下标 21）: ok=%v val=%d", ok, headMask)
	}
	if _, ok := appPkt.GetByte(22); !ok {
		t.Fatalf("1014 帮派职位字段类型必须为 Byte（下标 22）")
	}
	if _, ok := appPkt.GetString(24); !ok {
		t.Fatalf("1014 帮派名称字段类型必须为 String（下标 24）")
	}
	if _, ok := appPkt.GetByte(26); !ok {
		t.Fatalf("1014 境界徽章字段类型必须为 Byte（下标 26）")
	}
	if _, ok := appPkt.GetString(28); !ok {
		t.Fatalf("1014 称号字段类型必须为 String（下标 28）")
	}
	if _, ok := appPkt.GetByte(29); !ok {
		t.Fatalf("1014 阵营字段类型必须为 Byte（下标 29）")
	}

	posPkt := q.waitUntil(t, func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpMovement {
			return false
		}
		id, ok := pkt.GetInt(0)
		mode, okMode := pkt.GetByte(2)
		return ok && okMode && id == targetID && mode == 3
	})
	px, _ := posPkt.GetShort(3)
	py, _ := posPkt.GetShort(4)
	if px != x || py != y {
		t.Fatalf("1005 初始落位坐标不匹配: got=(%d,%d) want=(%d,%d)", px, py, x, y)
	}
}

// TestSceneMultiplayerVisibilityMovementMapSwitchAndQuery 验证双玩家同图相互可见、实时移动、1014 查询、跨图与离场通知
func TestSceneMultiplayerVisibilityMovementMapSwitchAndQuery(t *testing.T) {
	app.ResetMultiplayerStateForTest()
	defer app.ResetMultiplayerStateForTest()

	_, cleanup := setupTestGameEnvironment(t)
	defer cleanup()

	shulingScene := tw_map.NewMapScene(3, "蜀灵神州")
	shulingScene.SetMapSize(100, 100)
	app.GlobalMaps.Register(shulingScene)

	listener, addr := startTestTCPServer(t)
	defer listener.Close()

	conn1, q1, char1ID := dialAndEnterWorld(t, addr, "vis_p1", "青城剑客", 41, 1)
	defer conn1.Close()

	conn2, q2, char2ID := dialAndEnterWorld(t, addr, "vis_p2", "昆仑玉虚", 54, 4)
	defer conn2.Close()

	assertOtherPlayerAppeared(t, q2, char1ID, "青城剑客", 41, 41, 40)
	assertOtherPlayerAppeared(t, q1, char2ID, "昆仑玉虚", 54, 41, 40)

	// 玩家 1 在长安城行走至 (25, 10)，玩家 2 应实时收到模式 0 移动广播
	moveReq := protocol.NewPacket(protocol.OpMovement).
		AddInt(char1ID).
		AddByte(0).
		AddByte(0).
		AddShort(25).
		AddShort(10).
		AddInt(tw_map.ChanganMapID)
	if err := protocol.WriteFrame(conn1, moveReq); err != nil {
		t.Fatalf("玩家 1 发送移动封包失败: %v", err)
	}
	q1.waitUntil(t, func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpMovement {
			return false
		}
		id, _ := pkt.GetInt(0)
		x, _ := pkt.GetShort(3)
		y, _ := pkt.GetShort(4)
		return id == char1ID && x == 25 && y == 10
	})
	moveBroadcast := q2.waitUntil(t, func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpMovement {
			return false
		}
		id, _ := pkt.GetInt(0)
		mode, _ := pkt.GetByte(2)
		return id == char1ID && mode == 0
	})
	bx, _ := moveBroadcast.GetShort(3)
	by, _ := moveBroadcast.GetShort(4)
	if bx != 25 || by != 10 {
		t.Fatalf("玩家 2 收到的移动广播坐标错误: got=(%d,%d) want=(25,10)", bx, by)
	}

	// 玩家 2 主动发送 1014 查询玩家 1 外观，服务端应返回最新坐标下的 1014 与 1005
	query1014 := protocol.NewPacket(protocol.OpOtherPlayerAppearance).AddInt(char1ID)
	if err := protocol.WriteFrame(conn2, query1014); err != nil {
		t.Fatalf("发送 1014 外观查询失败: %v", err)
	}
	assertOtherPlayerAppeared(t, q2, char1ID, "青城剑客", 41, 25, 10)

	// 玩家 1 踏入北门传送阵 (32, 5) 切换至地图 3，玩家 2 应收到离场与移出视野封包
	portalReq := protocol.NewPacket(protocol.OpMovement).
		AddInt(char1ID).
		AddByte(0).
		AddByte(0).
		AddShort(32).
		AddShort(5).
		AddInt(tw_map.ChanganMapID)
	if err := protocol.WriteFrame(conn1, portalReq); err != nil {
		t.Fatalf("玩家 1 发送传送请求失败: %v", err)
	}
	q2.waitUntil(t, func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpCameraAnchor || len(pkt.Elements) < 7 {
			return false
		}
		id, _ := pkt.GetInt(1)
		sub, _ := pkt.GetShort(6)
		return id == char1ID && sub == 141
	})
	q2.waitUntil(t, func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpMovement {
			return false
		}
		id, _ := pkt.GetInt(0)
		x, _ := pkt.GetShort(3)
		y, _ := pkt.GetShort(4)
		return id == char1ID && x == 999 && y == 999
	})

	// 玩家 2 也切图至地图 3 并上报渲染完成 (1010/105)，双方再次在同一张图上可见
	if err := protocol.WriteFrame(conn2, protocol.NewPacket(protocol.OpMovement).
		AddInt(char2ID).AddByte(0).AddByte(0).AddShort(32).AddShort(5).AddInt(tw_map.ChanganMapID)); err != nil {
		t.Fatalf("玩家 2 发送传送请求失败: %v", err)
	}
	assertOtherPlayerAppeared(t, q2, char1ID, "青城剑客", 41, 12, 12)
	assertOtherPlayerAppeared(t, q1, char2ID, "昆仑玉虚", 54, 12, 12)

	// 玩家 2 上报 1010/105，服务端补充同步玩家 1 实体
	readyPkt := protocol.NewPacket(protocol.OpCameraAnchor).
		AddInt(0).AddInt(char2ID).AddShort(12).AddShort(12).AddShort(0).AddInt(0).AddShort(105)
	if err := protocol.WriteFrame(conn2, readyPkt); err != nil {
		t.Fatalf("发送 1010/105 就绪通知失败: %v", err)
	}
	assertOtherPlayerAppeared(t, q2, char1ID, "青城剑客", 41, 12, 12)

	// 玩家 1 断开连接后，玩家 2 收到离场通知
	_ = conn1.Close()
	q2.waitUntil(t, func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpCameraAnchor || len(pkt.Elements) < 7 {
			return false
		}
		id, _ := pkt.GetInt(1)
		sub, _ := pkt.GetShort(6)
		return id == char1ID && sub == 141
	})

	_ = conn2.Close()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if app.OnlineSceneSessionCount(tw_map.ChanganMapID) == 0 && app.OnlineSceneSessionCount(3) == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
}

type sparTestSession struct {
	session    *app.GameSession
	player     *app.Player
	serverConn net.Conn
	clientConn net.Conn
	received   []*protocol.Packet
	mu         sync.Mutex
	notify     chan struct{}
}

func newSparTestSession(t *testing.T, accountID int64, charID int32, name string, sectID int16, sectCode, raceCode int8) *sparTestSession {
	t.Helper()
	serverConn, clientConn := net.Pipe()
	player := app.NewPlayer(serverConn, accountID, 0, charID, name, sectID, 1, 100411)
	player.SectCode = sectCode
	player.RaceCode = raceCode
	player.Level = 10
	player.MapID = tw_map.ChanganMapID
	player.X = 41
	player.Y = 40
	player.RecalculateStats()
	player.HP = player.TotalStats.MaxHP
	player.MP = player.TotalStats.MaxMP

	sess := app.NewGameSession(serverConn)
	sess.SetPlayerForTest(player)
	sess.SetStageForTest(app.StageInWorld)

	ts := &sparTestSession{
		session:    sess,
		player:     player,
		serverConn: serverConn,
		clientConn: clientConn,
		notify:     make(chan struct{}, 256),
	}
	go func() {
		for {
			pkt, err := protocol.ReadFrame(clientConn)
			if err != nil {
				return
			}
			ts.mu.Lock()
			ts.received = append(ts.received, pkt)
			ts.mu.Unlock()
			select {
			case ts.notify <- struct{}{}:
			default:
			}
		}
	}()
	return ts
}

func (ts *sparTestSession) close() {
	ts.session.Close()
	_ = ts.clientConn.Close()
}

func (ts *sparTestSession) waitMatch(t *testing.T, fromIdx int, desc string, match func(*protocol.Packet) bool) (*protocol.Packet, int) {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		ts.mu.Lock()
		for i := fromIdx; i < len(ts.received); i++ {
			if match(ts.received[i]) {
				pkt := ts.received[i]
				ts.mu.Unlock()
				return pkt, i + 1
			}
		}
		ts.mu.Unlock()
		select {
		case <-ts.notify:
		case <-deadline:
			t.Fatalf("等待封包 [%s] 超时", desc)
			return nil, fromIdx
		}
	}
}

func (ts *sparTestSession) assertNoPacketWithin(t *testing.T, fromIdx int, wait time.Duration, forbid func(*protocol.Packet) bool) {
	t.Helper()
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		ts.mu.Lock()
		for i := fromIdx; i < len(ts.received); i++ {
			if forbid(ts.received[i]) {
				pkt := ts.received[i]
				ts.mu.Unlock()
				t.Fatalf("收到预期之外的封包: OpCode=%d Elements=%+v", pkt.OpCode, pkt.Elements)
			}
		}
		fromIdx = len(ts.received)
		ts.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
	}
}

func (ts *sparTestSession) collectNoticesSince(idx int) []string {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	var msgs []string
	for i := idx; i < len(ts.received); i++ {
		if ts.received[i].OpCode == protocol.OpSystemNotice {
			if msg, ok := ts.received[i].GetString(2); ok {
				msgs = append(msgs, msg)
			}
		}
	}
	return msgs
}

func (ts *sparTestSession) countPackets(opCode uint16) int {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	n := 0
	for _, pkt := range ts.received {
		if pkt.OpCode == opCode {
			n++
		}
	}
	return n
}

func newSparClientCmd(side int8, actorID, targetID, action int32, skillID int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleCommand).
		AddInt(action).
		AddByte(side).
		AddInt(actorID).
		AddInt(1).
		AddInt(targetID).
		AddInt(1).
		AddInt(skillID).
		AddInt(1).
		AddByte(0).
		AddInt(0)
}

func newRoundAckPacket() *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleControl).AddByte(2)
}

// TestSparInviteRejectAndValidation 验证切磋邀请下发、拒绝通知、无效确认拦截及跨图防发起限制
func TestSparInviteRejectAndValidation(t *testing.T) {
	app.ResetMultiplayerStateForTest()
	defer app.ResetMultiplayerStateForTest()

	p1 := newSparTestSession(t, 4001, 2001, "蜀山甲", 41, app.SectShushan, app.RaceHuman)
	defer p1.close()
	p2 := newSparTestSession(t, 4002, 2002, "昆仑乙", 54, app.SectKunlun, app.RaceFeather)
	defer p2.close()

	p1.session.SyncSceneForTest()
	p2.session.SyncSceneForTest()

	// 玩家 1 发起切磋邀请 (1157 SubCmd 2：[subCmd, 己方CharID, 目标CharID])
	applyPkt := protocol.NewPacket(protocol.OpSparPacket).
		AddByte(2).
		AddInt(p1.player.CharID).
		AddInt(p2.player.CharID)
	p1.session.Dispatch(applyPkt)

	invitePkt, _ := p2.waitMatch(t, 0, "1157/1 切磋邀请弹窗", func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpSparPacket {
			return false
		}
		sub, _ := pkt.GetByte(0)
		return sub == 1
	})
	fromID, okID1 := invitePkt.GetInt(1)
	leaderID, okID2 := invitePkt.GetInt(2)
	memberCount, okCnt := invitePkt.GetByte(3)
	fromName, okName := invitePkt.GetString(4)
	fromLv, okLv := invitePkt.GetShort(5)
	fromSectCode, okSect := invitePkt.GetShort(6)
	if !okID1 || !okID2 || fromID != p1.player.CharID || leaderID != p1.player.CharID {
		t.Fatalf("切磋邀请发起人 ID 异常: ok1=%v fromID=%d ok2=%v leaderID=%d want=%d", okID1, fromID, okID2, leaderID, p1.player.CharID)
	}
	if !okCnt || memberCount != 1 {
		t.Fatalf("1157/1 邀请人数下标 3 必须为 Byte(1): ok=%v count=%d", okCnt, memberCount)
	}
	if !okName || fromName != "蜀山甲" {
		t.Fatalf("切磋邀请发起人昵称异常: ok=%v fromName=%q", okName, fromName)
	}
	if !okLv || fromLv != 10 {
		t.Fatalf("1157/1 等级下标 5 必须为 Short(10): ok=%v lv=%d", okLv, fromLv)
	}
	if !okSect || fromSectCode != int16(app.SectShushan) {
		t.Fatalf("1157/1 门派序号下标 6 必须为门派编号 Short(%d): ok=%v got=%d", app.SectShushan, okSect, fromSectCode)
	}

	// 玩家 2 拒绝切磋 (1157 SubCmd 4)
	rejectPkt := protocol.NewPacket(protocol.OpSparPacket).
		AddByte(4).
		AddInt(p1.player.CharID).
		AddInt(p1.player.CharID)
	p2.session.Dispatch(rejectPkt)

	p1.waitMatch(t, 0, "切磋被拒绝提示", func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpSystemNotice {
			return false
		}
		msg, _ := pkt.GetString(2)
		return strings.Contains(msg, "拒绝了你的切磋邀请")
	})

	// 被拒绝后邀请已失效，再次发送接受应无法进入切磋
	acceptStale := protocol.NewPacket(protocol.OpSparPacket).
		AddByte(5).
		AddInt(p1.player.CharID).
		AddInt(p1.player.CharID)
	p2.session.Dispatch(acceptStale)
	if p1.session.IsInBattle() || p2.session.IsInBattle() {
		t.Fatalf("已拒绝的邀请失效后不应再次开启战斗")
	}

	// 玩家 2 切换至另一张地图时发起切磋应提示不在同一场景
	p2.player.MapID = 3
	p2.session.SyncSceneForTest()
	p1.session.Dispatch(applyPkt)
	p1.waitMatch(t, 0, "跨图无法切磋提示", func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpSystemNotice {
			return false
		}
		msg, _ := pkt.GetString(2)
		return strings.Contains(msg, "不在同一场景")
	})
}

// TestTwoPlayerPvPSparFullCombatAndRestore 验证双玩家完整回合制切磋对战、技能与防御交互及战后状态恢复
func TestTwoPlayerPvPSparFullCombatAndRestore(t *testing.T) {
	app.ResetMultiplayerStateForTest()
	defer app.ResetMultiplayerStateForTest()

	p1 := newSparTestSession(t, 5001, 3001, "蜀山先行者", 41, app.SectShushan, app.RaceFeather)
	defer p1.close()
	p2 := newSparTestSession(t, 5002, 3002, "玄武守御者", 12, app.SectWushuang, app.RaceDemon)
	defer p2.close()

	p1.player.TotalStats.MaxHP = 500
	p1.player.TotalStats.MaxMP = 120
	p1.player.TotalStats.PhysAtk = 260
	p1.player.TotalStats.Speed = 120
	p1.player.HP = 250
	p1.player.MP = 75
	p1.player.SP = 25

	p2.player.TotalStats.MaxHP = 600
	p2.player.TotalStats.MaxMP = 120
	p2.player.TotalStats.PhysAtk = 140
	p2.player.TotalStats.PhysDef = 80
	p2.player.TotalStats.Speed = 60
	p2.player.HP = 280
	p2.player.MP = 65
	p2.player.SP = 15

	p1.session.SyncSceneForTest()
	p2.session.SyncSceneForTest()

	// 玩家 1 开启常驻开关技【仙剑护体】，入场时双方都应看到其增益生效
	app.BindCatalogSkillClientIDs()
	huTiLogic := config.GetSkillLogic("仙剑护体")
	if huTiLogic == nil || huTiLogic.ClientID <= 0 {
		t.Fatalf("未找到蜀山开关技 仙剑护体")
	}
	togglePkt := protocol.NewPacket(protocol.OpSkillPacket).
		AddByte(13).AddByte(0).AddInt(huTiLogic.ClientID).AddByte(1)
	p1.session.Dispatch(togglePkt)

	// 玩家 1 邀请玩家 2 切磋并由玩家 2 接受
	p1.session.Dispatch(protocol.NewPacket(protocol.OpSparPacket).AddByte(2).AddInt(p1.player.CharID).AddInt(p2.player.CharID))
	p2.waitMatch(t, 0, "收到切磋邀请", func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetByte(0)
		return pkt.OpCode == protocol.OpSparPacket && sub == 1
	})
	p2.session.Dispatch(protocol.NewPacket(protocol.OpSparPacket).AddByte(5).AddInt(p1.player.CharID).AddInt(p1.player.CharID))

	if !p1.session.IsInBattle() || !p2.session.IsInBattle() {
		t.Fatalf("双方应战后应同时进入切磋战斗状态: p1=%v p2=%v", p1.session.IsInBattle(), p2.session.IsInBattle())
	}

	// 验证双方都收到 1040/0、双方 1048（camp 1 与 camp 2）及第一回合 1040/1
	assertBattleEntryPackets := func(ts *sparTestSession) int {
		_, idx := ts.waitMatch(t, 0, "1040 重置战场", func(pkt *protocol.Packet) bool {
			sub, _ := pkt.GetByte(0)
			return pkt.OpCode == protocol.OpBattleControl && sub == 0
		})
		var gotHost, gotGuest bool
		for !(gotHost && gotGuest) {
			unitPkt, nextIdx := ts.waitMatch(t, idx, "1048 双方参战角色", func(pkt *protocol.Packet) bool {
				return pkt.OpCode == protocol.OpBattleUnit
			})
			idx = nextIdx
			uid, _ := unitPkt.GetInt(14)
			camp, _ := unitPkt.GetShort(7)
			if uid == p1.player.CharID && camp == 1 {
				gotHost = true
			}
			if uid == p2.player.CharID && camp == 2 {
				gotGuest = true
			}
		}
		_, idx = ts.waitMatch(t, idx, "1060 仙剑护体开关增益", func(pkt *protocol.Packet) bool {
			return pkt.OpCode == protocol.OpBattleInstant
		})
		turnPkt, nextIdx := ts.waitMatch(t, idx, "1040/1 第一回合开局", func(pkt *protocol.Packet) bool {
			sub, _ := pkt.GetByte(0)
			return pkt.OpCode == protocol.OpBattleControl && sub == 1
		})
		rnd, _ := turnPkt.GetInt(3)
		if rnd != 1 {
			t.Fatalf("首回合编号错误: got=%d want=1", rnd)
		}
		return nextIdx
	}

	cursor1 := assertBattleEntryPackets(p1)
	cursor2 := assertBattleEntryPackets(p2)

	// 第一回合：仅玩家 1 提交技能指令【御剑诀】，尚未提交玩家 2 指令前不应结算本回合
	yuJianLogic := config.GetSkillLogic("御剑诀")
	if yuJianLogic == nil {
		t.Fatalf("未找到蜀山技能 御剑诀")
	}
	p1.session.Dispatch(newSparClientCmd(1, p1.player.CharID, p2.player.CharID, 99, yuJianLogic.ClientID))

	p1.assertNoPacketWithin(t, cursor1, 40*time.Millisecond, func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetByte(0)
		return pkt.OpCode == protocol.OpBattleControl && sub == 2
	})

	// 玩家 2 提交防御指令后，双方同时收到 1042 出手演出及 1040/2 回合播放
	p2.session.Dispatch(newSparClientCmd(1, p2.player.CharID, p2.player.CharID, 2, 0))

	_, cursor1 = p1.waitMatch(t, cursor1, "玩家1第一回合播放控制", func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetByte(0)
		return pkt.OpCode == protocol.OpBattleControl && sub == 2
	})
	_, cursor2 = p2.waitMatch(t, cursor2, "玩家2第一回合播放控制", func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetByte(0)
		return pkt.OpCode == protocol.OpBattleControl && sub == 2
	})

	hp1, _, _, hp2, _, okVitals := p1.session.GetSparFighterVitals()
	if !okVitals || hp2 >= 280 || hp1 != 250 {
		t.Fatalf("第一回合双方交锋血量异常: p1HP=%d p2HP=%d ok=%v", hp1, hp2, okVitals)
	}

	// 仅玩家 1 回复动画确认 1040/2 时，第二回合尚不开启
	p1.session.Dispatch(newRoundAckPacket())
	p1.assertNoPacketWithin(t, cursor1, 40*time.Millisecond, func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetByte(0)
		return pkt.OpCode == protocol.OpBattleControl && sub == 1
	})

	// 玩家 2 也回复确认 1040/2 后，双方同步进入第 2 回合
	p2.session.Dispatch(newRoundAckPacket())
	turn2Pkt1, next1 := p1.waitMatch(t, cursor1, "玩家1进入第2回合", func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetByte(0)
		return pkt.OpCode == protocol.OpBattleControl && sub == 1
	})
	cursor1 = next1
	if r2, _ := turn2Pkt1.GetInt(3); r2 != 2 {
		t.Fatalf("第二回合编号错误: got=%d want=2", r2)
	}
	_, cursor2 = p2.waitMatch(t, cursor2, "玩家2进入第2回合", func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetByte(0)
		return pkt.OpCode == protocol.OpBattleControl && sub == 1
	})

	// 第二回合：玩家 1 高额输出直接击倒玩家 2，玩家 2 即使同时提交普攻也应在倒地后不再反击
	wanJianLogic := config.GetSkillLogic("万剑归宗")
	if wanJianLogic == nil {
		t.Fatalf("未找到蜀山技能 万剑归宗")
	}
	p1.session.Dispatch(newSparClientCmd(1, p1.player.CharID, p2.player.CharID, 99, wanJianLogic.ClientID))
	p2.session.Dispatch(newSparClientCmd(1, p2.player.CharID, p1.player.CharID, 1, 0))

	// 若尚未击倒（初建属性），循环普攻至一方气血归零
	for round := 2; round <= 8; round++ {
		_, next1 = p1.waitMatch(t, cursor1, "回合播放", func(pkt *protocol.Packet) bool {
			sub, _ := pkt.GetByte(0)
			return pkt.OpCode == protocol.OpBattleControl && sub == 2
		})
		cursor1 = next1
		_, cursor2 = p2.waitMatch(t, cursor2, "回合播放", func(pkt *protocol.Packet) bool {
			sub, _ := pkt.GetByte(0)
			return pkt.OpCode == protocol.OpBattleControl && sub == 2
		})

		_, _, _, curOppHP, _, alive := p1.session.GetSparFighterVitals()
		p1.session.Dispatch(newRoundAckPacket())
		p2.session.Dispatch(newRoundAckPacket())
		if !alive || curOppHP <= 0 {
			break
		}

		_, cursor1 = p1.waitMatch(t, cursor1, "下一回合", func(pkt *protocol.Packet) bool {
			sub, _ := pkt.GetByte(0)
			return pkt.OpCode == protocol.OpBattleControl && sub == 1
		})
		_, cursor2 = p2.waitMatch(t, cursor2, "下一回合", func(pkt *protocol.Packet) bool {
			sub, _ := pkt.GetByte(0)
			return pkt.OpCode == protocol.OpBattleControl && sub == 1
		})
		p1.session.Dispatch(newSparClientCmd(1, p1.player.CharID, p2.player.CharID, 1, 0))
		p2.session.Dispatch(newSparClientCmd(1, p2.player.CharID, p1.player.CharID, 1, 0))
	}

	// 验证双方收到 1040/4 结束包且切磋前 HP/MP/SP 完整还原
	_, cursor1 = p1.waitMatch(t, cursor1, "玩家1退出战斗", func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetByte(0)
		return pkt.OpCode == protocol.OpBattleControl && sub == 4
	})
	_, cursor2 = p2.waitMatch(t, cursor2, "玩家2退出战斗", func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetByte(0)
		return pkt.OpCode == protocol.OpBattleControl && sub == 4
	})

	if p1.session.IsInBattle() || p2.session.IsInBattle() {
		t.Fatalf("切磋结束确认后双方均应脱离战斗状态")
	}
	if p1.player.HP != 250 || p1.player.MP != 75 || p1.player.SP != 25 {
		t.Fatalf("胜方切磋后属性未正确还原: got=(%d,%d,%d) want=(250,75,25)", p1.player.HP, p1.player.MP, p1.player.SP)
	}
	if p2.player.HP != 280 || p2.player.MP != 65 || p2.player.SP != 15 {
		t.Fatalf("败方切磋后属性未正确还原: got=(%d,%d,%d) want=(280,65,15)", p2.player.HP, p2.player.MP, p2.player.SP)
	}

	p1.waitMatch(t, 0, "胜方胜利通知", func(pkt *protocol.Packet) bool {
		msg, _ := pkt.GetString(2)
		return pkt.OpCode == protocol.OpSystemNotice && strings.Contains(msg, "切磋大捷")
	})
	p1.waitMatch(t, 0, "胜方胜利浮窗", func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpChat {
			return false
		}
		ch, _ := pkt.GetShort(1)
		msg, _ := pkt.GetString(6)
		return ch == 2023 && msg == "在与玄武守御者切磋中,你技高一筹胜出"
	})
	p2.waitMatch(t, 0, "败方惜败恢复通知", func(pkt *protocol.Packet) bool {
		msg, _ := pkt.GetString(2)
		return pkt.OpCode == protocol.OpSystemNotice && strings.Contains(msg, "切磋惜败")
	})
	p2.waitMatch(t, 0, "败方惜败浮窗", func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpChat {
			return false
		}
		ch, _ := pkt.GetShort(1)
		msg, _ := pkt.GetString(6)
		return ch == 2023 && msg == "在与蜀山先行者切磋中,你技不如人落败"
	})
	p1.waitMatch(t, 0, "世界频道切磋播报", func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpChat {
			return false
		}
		ch, _ := pkt.GetShort(1)
		sender, _ := pkt.GetString(4)
		msg, _ := pkt.GetString(6)
		return ch == 2021 && sender == "系统" && msg == "*0经过一番龙争虎斗，玩家蜀山先行者趁对手破绽一出，攻其不备，将玩家玄武守御者击败，大获全胜！"
	})
}

// TestPvPSparFleeAndDisconnectCleanup 验证切磋逃跑撤退与战斗中途掉线清理逻辑
func TestPvPSparFleeAndDisconnectCleanup(t *testing.T) {
	t.Run("Flee", func(t *testing.T) {
		app.ResetMultiplayerStateForTest()
		defer app.ResetMultiplayerStateForTest()

		p1 := newSparTestSession(t, 6001, 3101, "撤退剑客", 41, app.SectShushan, app.RaceHuman)
		defer p1.close()
		p2 := newSparTestSession(t, 6002, 3102, "迎战高人", 51, app.SectKunlun, app.RaceFeather)
		defer p2.close()

		p1.player.HP, p1.player.MP = 200, 50
		p2.player.HP, p2.player.MP = 220, 60
		p1.session.SyncSceneForTest()
		p2.session.SyncSceneForTest()

		p1.session.Dispatch(protocol.NewPacket(protocol.OpSparPacket).AddByte(2).AddInt(p1.player.CharID).AddInt(p2.player.CharID))
		p2.waitMatch(t, 0, "等待邀请", func(pkt *protocol.Packet) bool {
			sub, _ := pkt.GetByte(0)
			return pkt.OpCode == protocol.OpSparPacket && sub == 1
		})
		p2.session.Dispatch(protocol.NewPacket(protocol.OpSparPacket).AddByte(5).AddInt(p1.player.CharID).AddInt(p1.player.CharID))

		// 玩家 1 发送手动逃跑 10 字段指令 (Action = 201)
		p1.session.Dispatch(newSparClientCmd(1, p1.player.CharID, p2.player.CharID, 201, 0))

		p1.waitMatch(t, 0, "撤退方收到1040/4", func(pkt *protocol.Packet) bool {
			sub, _ := pkt.GetByte(0)
			return pkt.OpCode == protocol.OpBattleControl && sub == 4
		})
		p2.waitMatch(t, 0, "获胜方收到1040/4", func(pkt *protocol.Packet) bool {
			sub, _ := pkt.GetByte(0)
			return pkt.OpCode == protocol.OpBattleControl && sub == 4
		})

		if p1.session.IsInBattle() || p2.session.IsInBattle() {
			t.Fatalf("逃跑后双方应立即解除战斗状态")
		}
		if p1.player.HP != 200 || p2.player.HP != 220 {
			t.Fatalf("逃跑结算后双方状态应完整恢复")
		}
		p1.waitMatch(t, 0, "逃跑方浮窗提示", func(pkt *protocol.Packet) bool {
			if pkt.OpCode != protocol.OpChat {
				return false
			}
			ch, _ := pkt.GetShort(1)
			msg, _ := pkt.GetString(6)
			return ch == 2023 && strings.Contains(msg, "主动撤离")
		})
		p2.waitMatch(t, 0, "留守方获胜浮窗提示", func(pkt *protocol.Packet) bool {
			if pkt.OpCode != protocol.OpChat {
				return false
			}
			ch, _ := pkt.GetShort(1)
			msg, _ := pkt.GetString(6)
			return ch == 2023 && strings.Contains(msg, "主动撤退")
		})
		p1.assertNoPacketWithin(t, 0, 50*time.Millisecond, func(pkt *protocol.Packet) bool {
			if pkt.OpCode != protocol.OpChat {
				return false
			}
			ch, _ := pkt.GetShort(1)
			return ch == 2021
		})
	})

	t.Run("Disconnect", func(t *testing.T) {
		app.ResetMultiplayerStateForTest()
		defer app.ResetMultiplayerStateForTest()

		p1 := newSparTestSession(t, 7001, 3201, "断线剑客", 41, app.SectShushan, app.RaceHuman)
		p2 := newSparTestSession(t, 7002, 3202, "留守高人", 51, app.SectKunlun, app.RaceFeather)
		defer p2.close()

		p1.session.SyncSceneForTest()
		p2.session.SyncSceneForTest()

		p1.session.Dispatch(protocol.NewPacket(protocol.OpSparPacket).AddByte(2).AddInt(p1.player.CharID).AddInt(p2.player.CharID))
		p2.waitMatch(t, 0, "等待邀请", func(pkt *protocol.Packet) bool {
			sub, _ := pkt.GetByte(0)
			return pkt.OpCode == protocol.OpSparPacket && sub == 1
		})
		p2.session.Dispatch(protocol.NewPacket(protocol.OpSparPacket).AddByte(5).AddInt(p1.player.CharID).AddInt(p1.player.CharID))

		// 玩家 1 提交招式等待期间突然关闭连接
		p1.session.Dispatch(newSparClientCmd(1, p1.player.CharID, p2.player.CharID, 1, 0))
		p1.close()

		p2.waitMatch(t, 0, "断线结算 1040/4", func(pkt *protocol.Packet) bool {
			sub, _ := pkt.GetByte(0)
			return pkt.OpCode == protocol.OpBattleControl && sub == 4
		})
		p2.waitMatch(t, 0, "对手离开提示", func(pkt *protocol.Packet) bool {
			msg, _ := pkt.GetString(2)
			return pkt.OpCode == protocol.OpSystemNotice && strings.Contains(msg, "已离开游戏")
		})
		if p2.session.IsInBattle() {
			t.Fatalf("对手掉线后己方战斗状态应当立即清空")
		}
		p2.assertNoPacketWithin(t, 0, 50*time.Millisecond, func(pkt *protocol.Packet) bool {
			if pkt.OpCode != protocol.OpChat {
				return false
			}
			ch, _ := pkt.GetShort(1)
			return ch == 2021
		})
	})
}

func (q *packetCaptureQueue) drain(quiet time.Duration) {
	timer := time.NewTimer(quiet)
	defer timer.Stop()
	for {
		select {
		case <-q.ch:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(quiet)
		case <-timer.C:
			return
		}
	}
}

// TestOtherPlayerAppearanceTagsAndAOIReentry 验证 1014 字段类型严格对齐、1603 外观层同步以及跨 18 格视野走近静止玩家时的双向补推
func TestOtherPlayerAppearanceTagsAndAOIReentry(t *testing.T) {
	t.Run("StrictTagsWithPKAndTitleAndAppearanceLayers", func(t *testing.T) {
		app.ResetMultiplayerStateForTest()
		defer app.ResetMultiplayerStateForTest()

		p1 := newSparTestSession(t, 8001, 4101, "剑圣本尊", 41, app.SectShushan, app.RaceHuman)
		defer p1.close()
		p1.player.PK.Mode = 2
		p1.player.Title = "蜀山剑圣"
		p1.player.RealmBadge = 3

		p2 := newSparTestSession(t, 8002, 4102, "观战少侠", 51, app.SectKunlun, app.RaceFeather)
		defer p2.close()

		p1.session.SyncSceneForTest()
		p2.session.SyncSceneForTest()

		appPkt, nextIdx := p2.waitMatch(t, 0, "1014 其他玩家外观", func(pkt *protocol.Packet) bool {
			if pkt.OpCode != protocol.OpOtherPlayerAppearance {
				return false
			}
			id, ok := pkt.GetInt(0)
			return ok && id == p1.player.CharID
		})
		if lv, ok := appPkt.GetShort(6); !ok || lv != 10 {
			t.Fatalf("1014 等级字段异常: ok=%v lv=%d want=10", ok, lv)
		}
		if _, ok := appPkt.GetShort(17); !ok {
			t.Fatalf("1014 善恶字段应为 Short")
		}
		if sectCode, ok := appPkt.GetByte(20); !ok || sectCode != app.SectShushan {
			t.Fatalf("1014 门派编号字段异常: ok=%v got=%d want=%d", ok, sectCode, app.SectShushan)
		}
		if headMask, ok := appPkt.GetByte(21); !ok || headMask != 0 {
			t.Fatalf("1014 即使 PKMode=2 下标 21 也必须保持 0: ok=%v got=%d", ok, headMask)
		}
		if _, ok := appPkt.GetByte(22); !ok {
			t.Fatalf("1014 下标 22 应为 Byte")
		}
		if title, ok := appPkt.GetString(28); !ok || title != "蜀山剑圣" {
			t.Fatalf("1014 称号字段异常: ok=%v got=%q want=%q", ok, title, "蜀山剑圣")
		}

		p2.waitMatch(t, nextIdx, "1005/mode=3 初始站位", func(pkt *protocol.Packet) bool {
			if pkt.OpCode != protocol.OpMovement {
				return false
			}
			id, ok := pkt.GetInt(0)
			mode, okMode := pkt.GetByte(2)
			return ok && okMode && id == p1.player.CharID && mode == 3
		})
		p2.waitMatch(t, 0, "1603 其他玩家外观图层", func(pkt *protocol.Packet) bool {
			if pkt.OpCode != protocol.OpAppearance {
				return false
			}
			id, ok := pkt.GetInt(1)
			return ok && id == p1.player.CharID
		})
	})

	t.Run("AOIReentryStaticPlayer", func(t *testing.T) {
		app.ResetMultiplayerStateForTest()
		defer app.ResetMultiplayerStateForTest()

		_, cleanup := setupTestGameEnvironment(t)
		defer cleanup()

		listener, addr := startTestTCPServer(t)
		defer listener.Close()

		conn1, q1, char1ID := dialAndEnterWorld(t, addr, "aoi_p1", "落霞剑仙", 41, 1)
		defer conn1.Close()

		// 玩家 1 先移动到距出生点 29 格的 (12, 46) 并保持静止
		moveP1 := protocol.NewPacket(protocol.OpMovement).
			AddInt(char1ID).AddByte(0).AddByte(0).AddShort(12).AddShort(46).AddInt(tw_map.ChanganMapID)
		if err := protocol.WriteFrame(conn1, moveP1); err != nil {
			t.Fatalf("玩家 1 发送移动请求失败: %v", err)
		}
		q1.waitUntil(t, func(pkt *protocol.Packet) bool {
			if pkt.OpCode != protocol.OpMovement {
				return false
			}
			id, _ := pkt.GetInt(0)
			x, _ := pkt.GetShort(3)
			y, _ := pkt.GetShort(4)
			return id == char1ID && x == 12 && y == 46
		})

		conn2, q2, char2ID := dialAndEnterWorld(t, addr, "aoi_p2", "风雪剑客", 54, 4)
		defer conn2.Close()

		// 等双方完成初始入场包同步后再清空队列，确保随后断言的是跨越 18 格视野边界时的增量补推
		assertOtherPlayerAppeared(t, q2, char1ID, "落霞剑仙", 41, 12, 46)
		assertOtherPlayerAppeared(t, q1, char2ID, "风雪剑客", 54, 41, 40)
		q1.drain(50 * time.Millisecond)
		q2.drain(50 * time.Millisecond)

		// 玩家 2 从 (41, 40) 走近至 (25, 46)，距玩家 1 仅 13 格（<= 18）
		moveP2 := protocol.NewPacket(protocol.OpMovement).
			AddInt(char2ID).AddByte(0).AddByte(0).AddShort(25).AddShort(46).AddInt(tw_map.ChanganMapID)
		if err := protocol.WriteFrame(conn2, moveP2); err != nil {
			t.Fatalf("玩家 2 发送走近移动请求失败: %v", err)
		}

		assertOtherPlayerAppeared(t, q2, char1ID, "落霞剑仙", 41, 12, 46)
		q1.waitUntil(t, func(pkt *protocol.Packet) bool {
			if pkt.OpCode != protocol.OpOtherPlayerAppearance {
				return false
			}
			id, _ := pkt.GetInt(0)
			return id == char2ID
		})
		moveBroadcast := q1.waitUntil(t, func(pkt *protocol.Packet) bool {
			if pkt.OpCode != protocol.OpMovement {
				return false
			}
			id, _ := pkt.GetInt(0)
			mode, _ := pkt.GetByte(2)
			x, _ := pkt.GetShort(3)
			y, _ := pkt.GetShort(4)
			return id == char2ID && mode == 0 && x == 25 && y == 46
		})
		bx, _ := moveBroadcast.GetShort(3)
		by, _ := moveBroadcast.GetShort(4)
		if bx != 25 || by != 46 {
			t.Fatalf("玩家 1 收到的走近移动广播坐标异常: got=(%d,%d) want=(25,46)", bx, by)
		}
	})
}

// TestPvPSparAutoBattleContinuousRounds 验证切磋双方开启自动战斗后次回合无需客户端重发 1041 即可由服务端自动推进结算
func TestPvPSparAutoBattleContinuousRounds(t *testing.T) {
	restoreDelay := app.SetAutoBattleTurnDelayForTest(25 * time.Millisecond)
	defer restoreDelay()

	app.ResetMultiplayerStateForTest()
	defer app.ResetMultiplayerStateForTest()

	p1 := newSparTestSession(t, 9001, 5101, "自动剑客甲", 41, app.SectShushan, app.RaceHuman)
	defer p1.close()
	p2 := newSparTestSession(t, 9002, 5102, "自动道人乙", 54, app.SectKunlun, app.RaceFeather)
	defer p2.close()

	p1.player.TotalStats.MaxHP = 5000
	p1.player.HP = 5000
	p2.player.TotalStats.MaxHP = 5000
	p2.player.HP = 5000

	p1.session.SyncSceneForTest()
	p2.session.SyncSceneForTest()

	p1.session.Dispatch(protocol.NewPacket(protocol.OpSparPacket).AddByte(2).AddInt(p1.player.CharID).AddInt(p2.player.CharID))
	p2.waitMatch(t, 0, "切磋邀请", func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetByte(0)
		return pkt.OpCode == protocol.OpSparPacket && sub == 1
	})
	p2.session.Dispatch(protocol.NewPacket(protocol.OpSparPacket).AddByte(5).AddInt(p1.player.CharID).AddInt(p1.player.CharID))

	buildSparAutoCmd := func(side int8, actorID, targetID int32) *protocol.Packet {
		return protocol.NewPacket(protocol.OpBattleCommand).
			AddInt(1).
			AddByte(side).
			AddInt(actorID).
			AddInt(1).
			AddInt(targetID).
			AddInt(1).
			AddInt(0).
			AddInt(0).
			AddByte(1)
	}

	// 第 1 回合双方各提交一次 9 字段自动战斗封包
	p1.session.Dispatch(buildSparAutoCmd(1, p1.player.CharID, p2.player.CharID))
	p2.session.Dispatch(buildSparAutoCmd(1, p2.player.CharID, p1.player.CharID))

	_, idx1 := p1.waitMatch(t, 0, "第 1 回合 1040/2", func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetByte(0)
		rnd, _ := pkt.GetInt(4)
		return pkt.OpCode == protocol.OpBattleControl && sub == 2 && rnd == 1
	})
	_, idx2 := p2.waitMatch(t, 0, "第 1 回合 1040/2", func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetByte(0)
		rnd, _ := pkt.GetInt(4)
		return pkt.OpCode == protocol.OpBattleControl && sub == 2 && rnd == 1
	})

	// 双方回传第 1 回合动画完成确认（1040/2），第 2 回合不再发送任何 1041，服务端应自动结算第 2 回合
	p1.session.Dispatch(newRoundAckPacket())
	p2.session.Dispatch(newRoundAckPacket())

	p1.waitMatch(t, idx1, "第 2 回合自动结算 1040/2", func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetByte(0)
		rnd, _ := pkt.GetInt(4)
		return pkt.OpCode == protocol.OpBattleControl && sub == 2 && rnd == 2
	})
	p2.waitMatch(t, idx2, "第 2 回合自动结算 1040/2", func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetByte(0)
		rnd, _ := pkt.GetInt(4)
		return pkt.OpCode == protocol.OpBattleControl && sub == 2 && rnd == 2
	})
}

// TestCharacterPowerGrandTotalAndDynamicRealmBadgeSync 验证人物属性面板实力(下标 14)为 GrandTotal、实力徽章随战力动态通过 1017 属性 39 同步自身与同图玩家
func TestCharacterPowerGrandTotalAndDynamicRealmBadgeSync(t *testing.T) {
	app.ResetMultiplayerStateForTest()
	defer app.ResetMultiplayerStateForTest()

	p1 := newSparTestSession(t, 9101, 6101, "战力尊者", 41, app.SectShushan, app.RaceHuman)
	defer p1.close()
	p2 := newSparTestSession(t, 9102, 6102, "同图观礼", 54, app.SectKunlun, app.RaceFeather)
	defer p2.close()

	p1.session.SyncSceneForTest()
	p2.session.SyncSceneForTest()
	_, p1Idx := p1.waitMatch(t, 0, "等待同图玩家 2 入场", func(pkt *protocol.Packet) bool {
		return pkt.OpCode == protocol.OpOtherPlayerAppearance
	})
	_, p2Idx := p2.waitMatch(t, 0, "等待同图玩家 1 入场", func(pkt *protocol.Packet) bool {
		return pkt.OpCode == protocol.OpOtherPlayerAppearance
	})

	// 调整等级、修炼、羽翼与高品多孔神剑使 GrandTotal 跨越 1000 阈值（1006 -> 「帝」10），并与 PhysAtk 明显区分
	p1.player.Level = 120
	p1.player.Cultivations.AttackLevel = 100
	p1.player.Cultivations.DefenseLevel = 100
	p1.player.Cultivations.MagDefLevel = 100
	p1.player.Cultivations.SealResLevel = 100
	p1.player.Wing = &app.Wing{Level: 475}
	p1.player.EquipItem(&app.Item{
		InstanceID:    77001,
		TemplateID:    1600090030,
		Name:          "神霄长剑",
		Type:          app.ItemTypeEquip,
		Slot:          app.EquipSlotWeapon,
		Quality:       config.QualityImmortal,
		SocketCount:   6,
		IsIdentified:  true,
		Durability:    200,
		MaxDurability: 200,
		Stats: app.CombatStats{
			PhysAtk: 800,
			MagAtk:  400,
			Speed:   50,
		},
	})
	p1.player.RecalculateStats()
	wantPower := int32(app.ComputePlayerPowerBreakdown(p1.player).GrandTotal)
	wantBadge := app.StrengthBadgeFromPower(int(wantPower))
	if wantPower != 1006 || wantBadge != 10 {
		t.Fatalf("测试前战力或徽章与预期不符: power=%d badge=%d (want 1006 / 10)", wantPower, wantBadge)
	}
	if wantPower == p1.player.TotalStats.PhysAtk {
		t.Fatalf("测试前需保证 GrandTotal(%d) 与 PhysAtk(%d) 不同以区分字段来源", wantPower, p1.player.TotalStats.PhysAtk)
	}
	if p1.player.RealmBadge != wantBadge {
		t.Fatalf("RecalculateStats 未按 GrandTotal 更新 RealmBadge: got=%d want=%d (power=%d)", p1.player.RealmBadge, wantBadge, wantPower)
	}

	// 请求人物属性面板 1006/1，校验下标 14 为 GrandTotal 且同步 1017 属性 39 给自身与同图玩家
	p1.session.Dispatch(protocol.NewPacket(protocol.OpPlayerBaseData).AddByte(1))

	baseResp, nextP1 := p1.waitMatch(t, p1Idx, "1006/1 属性面板实力", func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpPlayerBaseData {
			return false
		}
		sub, _ := pkt.GetByte(0)
		return sub == 1
	})
	gotPower, okPow := baseResp.GetInt(14)
	if !okPow || gotPower != wantPower {
		t.Fatalf("1006/1 下标 14 实力应为 GrandTotal(%d)，实际 got=%d (ok=%v)", wantPower, gotPower, okPow)
	}

	selfBadgePkt, nextP1 := p1.waitMatch(t, p1Idx, "自身 1017 属性 39 同步", func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpPlayerWealth || len(pkt.Elements) < 5 {
			return false
		}
		uid, _ := pkt.GetInt(1)
		cnt, _ := pkt.GetInt(2)
		for i := 0; i < int(cnt); i++ {
			k, _ := pkt.GetInt(3 + i*2)
			if uid == p1.player.CharID && k == 39 {
				return true
			}
		}
		return false
	})
	if val, _ := selfBadgePkt.GetInt(4); val != int32(wantBadge) {
		t.Fatalf("自身 1017 属性 39 徽章值异常: got=%d want=%d", val, wantBadge)
	}

	peerBadgePkt, nextP2 := p2.waitMatch(t, p2Idx, "同图玩家收到 1017 属性 39 广播", func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpPlayerWealth || len(pkt.Elements) < 5 {
			return false
		}
		uid, _ := pkt.GetInt(1)
		k, _ := pkt.GetInt(3)
		return uid == p1.player.CharID && k == 39
	})
	if val, _ := peerBadgePkt.GetInt(4); val != int32(wantBadge) {
		t.Fatalf("同图玩家收到的 1017 属性 39 徽章值异常: got=%d want=%d", val, wantBadge)
	}

	// 卸下神剑后战力跌落并调用 SyncVitals，验证 1017 携带新属性 39 且再次广播给同图玩家
	if _, err := p1.player.UnequipItemToBag(app.EquipSlotWeapon, 77001); err != nil {
		t.Fatalf("卸下神剑失败: %v", err)
	}
	lowerBadge := p1.player.RealmBadge
	if lowerBadge == wantBadge {
		t.Fatalf("卸下高战力神剑后徽章应回落: before=%d after=%d", wantBadge, lowerBadge)
	}
	p1.session.SyncVitals()

	vitalsPkt, _ := p1.waitMatch(t, nextP1, "SyncVitals 携带属性 39", func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpPlayerWealth || len(pkt.Elements) < 15 {
			return false
		}
		k0, _ := pkt.GetInt(3)
		return k0 == 10
	})
	vitalsPairs := make(map[int32]int32)
	vCnt, _ := vitalsPkt.GetInt(2)
	for i := 0; i < int(vCnt); i++ {
		k, _ := vitalsPkt.GetInt(3 + i*2)
		v, _ := vitalsPkt.GetInt(4 + i*2)
		vitalsPairs[k] = v
	}
	if vitalsPairs[39] != int32(lowerBadge) {
		t.Fatalf("SyncVitals 1017 未携带更新后属性 39: got=%d want=%d pairs=%v", vitalsPairs[39], lowerBadge, vitalsPairs)
	}

	peerDropPkt, _ := p2.waitMatch(t, nextP2, "同图玩家收到卸装后 1017 属性 39 广播", func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpPlayerWealth || len(pkt.Elements) < 5 {
			return false
		}
		uid, _ := pkt.GetInt(1)
		k, _ := pkt.GetInt(3)
		return uid == p1.player.CharID && k == 39
	})
	if val, _ := peerDropPkt.GetInt(4); val != int32(lowerBadge) {
		t.Fatalf("同图玩家收到的卸装后 1017 属性 39 异常: got=%d want=%d", val, lowerBadge)
	}
}

// TestLoginClearsHistoricalEquipmentEnhancements 验证登录选角进图流程在持久化旧强化数据时会自动清零并写回数据库
func TestLoginClearsHistoricalEquipmentEnhancements(t *testing.T) {
	app.ResetMultiplayerStateForTest()
	defer app.ResetMultiplayerStateForTest()

	store, cleanup := setupTestGameEnvironment(t)
	defer cleanup()

	listener, addr := startTestTCPServer(t)
	defer listener.Close()

	acc, err := user.DefaultAccounts.AuthenticateOrRegister("legacy_enh_user", "Pass12345")
	if err != nil {
		t.Fatalf("注册测试账号失败: %v", err)
	}
	ticket, err := user.DefaultAccounts.IssueTicket(acc.AccountID, acc.Username)
	if err != nil {
		t.Fatalf("签发登录门票失败: %v", err)
	}

	legacyPlayer := app.NewPlayer(nil, acc.AccountID, 0, 0, "洗尽铅华", 41, 1, 100411)
	sword, err := app.NewEquipmentItemFromTemplate(1600090030, config.QualityCommon)
	if err != nil {
		t.Fatalf("生成测试桃木剑失败: %v", err)
	}
	sword.EnhanceLevel = 6
	legacyPlayer.EquipItem(sword)
	rec, err := legacyPlayer.ToRecord()
	if err != nil {
		t.Fatalf("序列化历史强化存档失败: %v", err)
	}
	created, err := store.CreateCharacter(acc.AccountID, 0, rec)
	if err != nil {
		t.Fatalf("写入历史强化角色失败: %v", err)
	}
	if !strings.Contains(string(created.Data), `"EnhanceLevel":6`) {
		t.Fatalf("前置条件异常：写入数据库的角色存档应含历史强化字段: %s", string(created.Data))
	}

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("连接测试服务器失败: %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write([]byte{0x00, 0x01}); err != nil {
		t.Fatalf("握手失败: %v", err)
	}
	if err := protocol.WriteFrame(conn, protocol.NewPacket(protocol.OpLoginGateway).AddInt(int32(acc.AccountID)).AddInt(ticket)); err != nil {
		t.Fatalf("发送门票失败: %v", err)
	}
	q := startPacketCapture(conn)
	q.waitForOpCode(t, protocol.OpCharacterList)

	if err := protocol.WriteFrame(conn, protocol.NewPacket(protocol.OpSelectCharacter).AddInt(created.CharID)); err != nil {
		t.Fatalf("发送选角登录失败: %v", err)
	}
	q.waitUntil(t, func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpMovement {
			return false
		}
		id, _ := pkt.GetInt(0)
		return id == created.CharID
	})

	saved, err := store.GetCharacter(created.CharID)
	if err != nil {
		t.Fatalf("读取登录后持久化存档失败: %v", err)
	}
	reloaded, err := app.NewPlayerFromRecord(saved)
	if err != nil {
		t.Fatalf("还原登录后角色失败: %v", err)
	}
	eq := reloaded.Equipment.Slots[int16(app.EquipSlotWeapon)]
	if eq == nil || eq.EnhanceLevel != 0 {
		t.Fatalf("登录后历史武器强化未清零: eq=%+v", eq)
	}
}

// TestSparWorldBroadcastAndWinLossPopups 验证切磋分出胜负后向全服世界频道播报白字系统公告并向胜负双方下发 2023 浮窗提示
func TestSparWorldBroadcastAndWinLossPopups(t *testing.T) {
	app.ResetMultiplayerStateForTest()
	defer app.ResetMultiplayerStateForTest()

	winner := newSparTestSession(t, 9201, 6201, "剑无痕", 41, app.SectShushan, app.RaceHuman)
	defer winner.close()
	loser := newSparTestSession(t, 9202, 6202, "刀破浪", 12, app.SectWushuang, app.RaceDemon)
	defer loser.close()
	bystander := newSparTestSession(t, 9203, 6203, "长安观战客", 54, app.SectKunlun, app.RaceFeather)
	defer bystander.close()
	mutedBystander := newSparTestSession(t, 9204, 6204, "清净隐士", 41, app.SectShushan, app.RaceHuman)
	defer mutedBystander.close()

	bystander.player.MapID = 3
	mutedBystander.player.MapID = 3

	winner.player.Level = 60
	winner.player.EquipItem(&app.Item{
		InstanceID:    77201,
		TemplateID:    1600090030,
		Name:          "测试神剑",
		Type:          app.ItemTypeEquip,
		Slot:          app.EquipSlotWeapon,
		Quality:       config.QualityImmortal,
		IsIdentified:  true,
		Durability:    100,
		MaxDurability: 100,
		Stats: app.CombatStats{
			PhysAtk: 800,
			Speed:   100,
		},
	})
	winner.player.RecalculateStats()
	winner.player.HP = winner.player.TotalStats.MaxHP

	loser.player.Level = 1
	loser.player.RecalculateStats()
	loser.player.HP = 50

	winner.session.SyncSceneForTest()
	loser.session.SyncSceneForTest()
	bystander.session.SyncSceneForTest()
	mutedBystander.session.SyncSceneForTest()

	// 清净隐士屏蔽世界频道接收，应不收到切磋世界播报
	mutedBystander.session.Dispatch(protocol.NewPacket(protocol.OpAnnouncementQuery).
		AddByte(1).
		AddShort(2021).
		AddByte(0))

	winner.session.Dispatch(protocol.NewPacket(protocol.OpSparPacket).
		AddByte(2).
		AddInt(winner.player.CharID).
		AddInt(loser.player.CharID))
	loser.waitMatch(t, 0, "收到切磋邀请", func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetByte(0)
		return pkt.OpCode == protocol.OpSparPacket && sub == 1
	})
	loser.session.Dispatch(protocol.NewPacket(protocol.OpSparPacket).
		AddByte(5).
		AddInt(winner.player.CharID).
		AddInt(winner.player.CharID))

	// 第一回合由胜方直接普攻击败败方
	winner.session.Dispatch(newSparClientCmd(1, winner.player.CharID, loser.player.CharID, 1, 0))
	loser.session.Dispatch(newSparClientCmd(1, loser.player.CharID, winner.player.CharID, 1, 0))

	_, wIdx := winner.waitMatch(t, 0, "第一回合播放控制", func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetByte(0)
		return pkt.OpCode == protocol.OpBattleControl && sub == 2
	})
	_, lIdx := loser.waitMatch(t, 0, "第一回合播放控制", func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetByte(0)
		return pkt.OpCode == protocol.OpBattleControl && sub == 2
	})

	winner.session.Dispatch(newRoundAckPacket())
	loser.session.Dispatch(newRoundAckPacket())

	_, wIdx = winner.waitMatch(t, wIdx, "胜方结束战斗 1040/4", func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetByte(0)
		return pkt.OpCode == protocol.OpBattleControl && sub == 4
	})
	_, lIdx = loser.waitMatch(t, lIdx, "败方结束战斗 1040/4", func(pkt *protocol.Packet) bool {
		sub, _ := pkt.GetByte(0)
		return pkt.OpCode == protocol.OpBattleControl && sub == 4
	})

	winPopup, _ := winner.waitMatch(t, wIdx, "胜方 2023 浮窗提示", func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpChat {
			return false
		}
		ch, _ := pkt.GetShort(1)
		return ch == 2023
	})
	if typeNormal, _ := winPopup.GetShort(2); typeNormal != 0 {
		t.Fatalf("胜方浮窗提示类型字段应为 0: got=%d", typeNormal)
	}
	if msg, _ := winPopup.GetString(6); msg != "在与刀破浪切磋中,你技高一筹胜出" {
		t.Fatalf("胜方浮窗文案不符: got=%q", msg)
	}

	losePopup, _ := loser.waitMatch(t, lIdx, "败方 2023 浮窗提示", func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpChat {
			return false
		}
		ch, _ := pkt.GetShort(1)
		return ch == 2023
	})
	if typeNormal, _ := losePopup.GetShort(2); typeNormal != 0 {
		t.Fatalf("败方浮窗提示类型字段应为 0: got=%d", typeNormal)
	}
	if msg, _ := losePopup.GetString(6); msg != "在与剑无痕切磋中,你技不如人落败" {
		t.Fatalf("败方浮窗文案不符: got=%q", msg)
	}

	wantWorldMsg := "*0经过一番龙争虎斗，玩家剑无痕趁对手破绽一出，攻其不备，将玩家刀破浪击败，大获全胜！"
	assertWorldBroadcast := func(label string, ts *sparTestSession, startIdx int) {
		pkt, _ := ts.waitMatch(t, startIdx, label+"收到世界频道播报", func(pkt *protocol.Packet) bool {
			if pkt.OpCode != protocol.OpChat {
				return false
			}
			ch, _ := pkt.GetShort(1)
			return ch == 2021
		})
		sender, _ := pkt.GetString(4)
		target, _ := pkt.GetString(5)
		msg, _ := pkt.GetString(6)
		if sender != "系统" || target != "" || msg != wantWorldMsg {
			t.Fatalf("%s世界播报字段异常: sender=%q target=%q msg=%q want=%q", label, sender, target, msg, wantWorldMsg)
		}
	}

	assertWorldBroadcast("胜方", winner, wIdx)
	assertWorldBroadcast("败方", loser, lIdx)
	assertWorldBroadcast("跨图在线玩家", bystander, 0)

	bystander.assertNoPacketWithin(t, 0, 50*time.Millisecond, func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpChat {
			return false
		}
		ch, _ := pkt.GetShort(1)
		return ch == 2023
	})
	mutedBystander.assertNoPacketWithin(t, 0, 50*time.Millisecond, func(pkt *protocol.Packet) bool {
		if pkt.OpCode != protocol.OpChat {
			return false
		}
		ch, _ := pkt.GetShort(1)
		return ch == 2021 || ch == 2023
	})
}
