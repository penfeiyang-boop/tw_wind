package test

import (
	"testing"
	"time"

	"tw_wind/lib/app"
	"tw_wind/lib/protocol"
)

func teamCmdPacket(subCmd int16, targetID int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpTeamControl).
		AddShort(subCmd).
		AddInt(targetID)
}

func assertFloatingNoticeText(t *testing.T, q *packetCaptureQueue, expected string) {
	t.Helper()
	pkt := q.waitUntil(t, func(p *protocol.Packet) bool {
		return p.OpCode == protocol.OpChat && len(p.Elements) >= 7 && p.Elements[1].Value == int16(2023)
	})
	if got, _ := pkt.GetString(6); got != expected {
		t.Fatalf("飘字提示 (1004/2023) 不符: got=%q want=%q", got, expected)
	}
}

func assertTeamRosterPacket(t *testing.T, pkt *protocol.Packet, wantSub, wantCount int8, leaderID int32, leaderName string) {
	t.Helper()
	if pkt.OpCode != protocol.OpTeamRoster || len(pkt.Elements) < 10 {
		t.Fatalf("期望 1026 队伍名单封包，实际收到: OpCode=%d Elements=%+v", pkt.OpCode, pkt.Elements)
	}
	if pkt.Elements[0].Tag != protocol.TagByte || pkt.Elements[0].Value != wantSub {
		t.Fatalf("1026[0] subCmd 不符: got=%+v want=%d", pkt.Elements[0], wantSub)
	}
	if pkt.Elements[1].Tag != protocol.TagByte || pkt.Elements[1].Value != wantCount {
		t.Fatalf("1026[1] count 不符: got=%+v want=%d", pkt.Elements[1], wantCount)
	}
	wantTags := []byte{
		protocol.TagByte, protocol.TagByte,
		protocol.TagString, protocol.TagInt1, protocol.TagInt1, protocol.TagInt1,
		protocol.TagShort2, protocol.TagShort2, protocol.TagInt1, protocol.TagInt1,
	}
	for i, wantTag := range wantTags {
		if pkt.Elements[i].Tag != wantTag {
			t.Fatalf("1026[%d] Tag 不符: got=%d want=%d", i, pkt.Elements[i].Tag, wantTag)
		}
	}
	if name, _ := pkt.GetString(2); name != leaderName {
		t.Fatalf("1026[2] 队员名称不符: got=%q want=%q", name, leaderName)
	}
	if id, _ := pkt.GetInt(3); id != leaderID {
		t.Fatalf("1026[3] 队员 CharID 不符: got=%d want=%d", id, leaderID)
	}
}

func assertTeamInviteOrApplyPacket(t *testing.T, pkt *protocol.Packet, wantSub int16, fromID int32, fromName string, wantSect int8) {
	t.Helper()
	if pkt.OpCode != protocol.OpTeamControl || len(pkt.Elements) < 6 {
		t.Fatalf("期望 1023/%d 封包，实际收到: OpCode=%d Elements=%+v", wantSub, pkt.OpCode, pkt.Elements)
	}
	if pkt.Elements[0].Tag != protocol.TagShort2 || pkt.Elements[0].Value != wantSub {
		t.Fatalf("1023[0] subCmd 不符: got=%+v want=%d", pkt.Elements[0], wantSub)
	}
	if pkt.Elements[1].Tag != protocol.TagInt1 || pkt.Elements[1].Value != fromID {
		t.Fatalf("1023[1] 发起者 ID 不符: got=%+v want=%d", pkt.Elements[1], fromID)
	}
	if pkt.Elements[2].Tag != protocol.TagString || pkt.Elements[2].Value != fromName {
		t.Fatalf("1023[2] 发起者名称不符: got=%+v want=%q", pkt.Elements[2], fromName)
	}
	if pkt.Elements[3].Tag != protocol.TagShort2 || pkt.Elements[4].Tag != protocol.TagByte {
		t.Fatalf("1023[3..4] 类型标签不符: %+v", pkt.Elements[3:5])
	}
	if pkt.Elements[5].Tag != protocol.TagByte || pkt.Elements[5].Value != wantSect {
		t.Fatalf("1023[5] 门派序号不符: got=%+v want=%d", pkt.Elements[5], wantSect)
	}
}

func waitLeaderAppearanceFlag(t *testing.T, q *packetCaptureQueue, leaderID int32, wantFlag bool) {
	t.Helper()
	pkt := q.waitUntil(t, func(p *protocol.Packet) bool {
		if p.OpCode != protocol.OpOtherPlayerAppearance {
			return false
		}
		id, ok := p.GetInt(0)
		if !ok || id != leaderID {
			return false
		}
		flags, okFlags := p.GetInt(2)
		if !okFlags {
			return false
		}
		hasFlag := (flags & 0x40) != 0
		return hasFlag == wantFlag
	})
	if pkt == nil {
		t.Fatalf("未等到目标 %d 的队长旗标更新", leaderID)
	}
}

// TestTeamCreateInviteAcceptLeaderFlagChatAndVitals 验证建队、邀请、入队、队长旗标、队伍聊天与气血同步完整链路
func TestTeamCreateInviteAcceptLeaderFlagChatAndVitals(t *testing.T) {
	app.ResetMultiplayerStateForTest()
	_, cleanup := setupTestGameEnvironment(t)
	defer cleanup()
	defer app.ResetMultiplayerStateForTest()
	defer app.OnlinePlayers.CloseAllSessions()

	listener, addr := startTestTCPServer(t)
	defer listener.Close()

	conn1, q1, char1ID := dialAndEnterWorld(t, addr, "team_flow_a", "天玄队长", 41, 1)
	defer conn1.Close()

	conn2, q2, char2ID := dialAndEnterWorld(t, addr, "team_flow_b", "蜀山剑友", 41, 1)
	defer conn2.Close()

	conn3, q3, char3ID := dialAndEnterWorld(t, addr, "team_flow_c", "路人甲", 32, 0)
	defer conn3.Close()

	assertOtherPlayerAppeared(t, q2, char1ID, "天玄队长", 41, 41, 40)
	assertOtherPlayerAppeared(t, q3, char1ID, "天玄队长", 41, 41, 40)
	assertOtherPlayerAppeared(t, q1, char2ID, "蜀山剑友", 41, 41, 40)
	assertOtherPlayerAppeared(t, q1, char3ID, "路人甲", 32, 41, 40)

	if err := protocol.WriteFrame(conn1, teamCmdPacket(0, char1ID)); err != nil {
		t.Fatalf("发送创建队伍失败: %v", err)
	}
	roster1 := q1.waitForOpCode(t, protocol.OpTeamRoster)
	assertTeamRosterPacket(t, roster1, 2, 1, char1ID, "天玄队长")
	waitLeaderAppearanceFlag(t, q2, char1ID, true)
	waitLeaderAppearanceFlag(t, q3, char1ID, true)

	if err := protocol.WriteFrame(conn1, teamCmdPacket(0, char1ID)); err != nil {
		t.Fatalf("发送重复建队失败: %v", err)
	}
	assertFloatingNoticeText(t, q1, "您已经有队伍了")

	if err := protocol.WriteFrame(conn1, teamCmdPacket(2, char2ID)); err != nil {
		t.Fatalf("发送邀请入队失败: %v", err)
	}
	assertFloatingNoticeText(t, q1, "组队邀请已发送。")
	invitePkt := q2.waitForOpCode(t, protocol.OpTeamControl)
	assertTeamInviteOrApplyPacket(t, invitePkt, 2, char1ID, "天玄队长", 4)

	if err := protocol.WriteFrame(conn2, teamCmdPacket(3, char1ID)); err != nil {
		t.Fatalf("发送同意入队失败: %v", err)
	}
	joinedRoster := q2.waitForOpCode(t, protocol.OpTeamRoster)
	assertTeamRosterPacket(t, joinedRoster, 2, 2, char1ID, "天玄队长")
	if id2, _ := joinedRoster.GetInt(11); id2 != char2ID {
		t.Fatalf("全量名单第二名成员 CharID 不符: got=%d want=%d", id2, char2ID)
	}
	incRoster := q1.waitForOpCode(t, protocol.OpTeamRoster)
	assertTeamRosterPacket(t, incRoster, 0, 1, char2ID, "蜀山剑友")

	followPkt := q2.waitUntil(t, func(p *protocol.Packet) bool {
		return p.OpCode == protocol.OpTeamControl && len(p.Elements) >= 2 && p.Elements[0].Value == int16(17)
	})
	if leaderInFollow, _ := followPkt.GetInt(1); leaderInFollow != char1ID {
		t.Fatalf("跟随指令目标队长不符: got=%d want=%d", leaderInFollow, char1ID)
	}

	if err := protocol.WriteFrame(conn1, chatSendPacket(2003, "天玄队长", "", "全体集合")); err != nil {
		t.Fatalf("发送队伍聊天失败: %v", err)
	}
	expectChatDelivery(t, q1, 2003, "天玄队长", "", "全体集合", "[队]天玄队长说：全体集合")
	expectChatDelivery(t, q2, 2003, "天玄队长", "", "全体集合", "[队]天玄队长说：全体集合")
	q3.assertNoPacketWithin(t, 80*time.Millisecond, func(pkt *protocol.Packet) bool {
		return pkt.OpCode == protocol.OpChat || pkt.OpCode == protocol.OpSystemNotice
	})

	sess1, ok := app.GlobalSceneHub.GetSession(char1ID)
	if !ok {
		t.Fatalf("无法获取队长在线会话")
	}
	sess1.SyncVitals()
	vitals := q2.waitUntil(t, func(p *protocol.Packet) bool {
		if p.OpCode != protocol.OpPlayerWealth || len(p.Elements) < 5 {
			return false
		}
		target, okT := p.GetInt(1)
		return okT && target == char1ID
	})
	if tagHP, _ := vitals.GetInt(3); tagHP != 10 {
		t.Fatalf("队友收到的 1017 气血状态首项标签应为 10，实际为: %d", tagHP)
	}
}

// TestTeamApplyAutoAcceptRejectKickTransferDisband 验证申请、自动入队、队长权限拦截、姓名邀请、移交、请离与解散
func TestTeamApplyAutoAcceptRejectKickTransferDisband(t *testing.T) {
	app.ResetMultiplayerStateForTest()
	_, cleanup := setupTestGameEnvironment(t)
	defer cleanup()
	defer app.ResetMultiplayerStateForTest()
	defer app.OnlinePlayers.CloseAllSessions()

	listener, addr := startTestTCPServer(t)
	defer listener.Close()

	conn1, q1, char1ID := dialAndEnterWorld(t, addr, "team_ops_a", "队长一号", 41, 1)
	defer conn1.Close()

	conn2, q2, char2ID := dialAndEnterWorld(t, addr, "team_ops_b", "队员二号", 32, 0)
	defer conn2.Close()

	conn3, q3, char3ID := dialAndEnterWorld(t, addr, "team_ops_c", "队员三号", 21, 1)
	defer conn3.Close()

	if err := protocol.WriteFrame(conn1, teamCmdPacket(0, char1ID)); err != nil {
		t.Fatalf("创建队伍失败: %v", err)
	}
	q1.waitForOpCode(t, protocol.OpTeamRoster)

	if err := protocol.WriteFrame(conn2, teamCmdPacket(6, char1ID)); err != nil {
		t.Fatalf("发送入队申请失败: %v", err)
	}
	assertFloatingNoticeText(t, q2, "入队申请已发送。")
	applyPkt := q1.waitForOpCode(t, protocol.OpTeamControl)
	assertTeamInviteOrApplyPacket(t, applyPkt, 6, char2ID, "队员二号", 3)

	if err := protocol.WriteFrame(conn1, teamCmdPacket(8, char2ID)); err != nil {
		t.Fatalf("拒绝入队申请失败: %v", err)
	}
	assertFloatingNoticeText(t, q2, "对方拒绝了您的申请")

	if err := protocol.WriteFrame(conn1, teamCmdPacket(13, char1ID)); err != nil {
		t.Fatalf("开启自动批准入队失败: %v", err)
	}
	if err := protocol.WriteFrame(conn2, teamCmdPacket(6, char1ID)); err != nil {
		t.Fatalf("发送自动入队申请失败: %v", err)
	}
	autoRoster := q2.waitForOpCode(t, protocol.OpTeamRoster)
	assertTeamRosterPacket(t, autoRoster, 2, 2, char1ID, "队长一号")
	q1.waitForOpCode(t, protocol.OpTeamRoster)

	if err := protocol.WriteFrame(conn2, teamCmdPacket(2, char3ID)); err != nil {
		t.Fatalf("非队长发邀请包失败: %v", err)
	}
	assertFloatingNoticeText(t, q2, "只有队长才能进行此操作")

	if err := protocol.WriteFrame(conn2, teamCmdPacket(12, char1ID)); err != nil {
		t.Fatalf("非队长发踢人包失败: %v", err)
	}
	assertFloatingNoticeText(t, q2, "只有队长才能进行此操作")

	inviteByName := protocol.NewPacket(protocol.OpTeamControl).
		AddShort(53).
		AddInt(0).
		AddString("队员三号")
	if err := protocol.WriteFrame(conn1, inviteByName); err != nil {
		t.Fatalf("通过名字邀请入队失败: %v", err)
	}
	assertFloatingNoticeText(t, q1, "组队邀请已发送。")
	invite3 := q3.waitForOpCode(t, protocol.OpTeamControl)
	assertTeamInviteOrApplyPacket(t, invite3, 2, char1ID, "队长一号", 4)

	if err := protocol.WriteFrame(conn3, teamCmdPacket(3, char1ID)); err != nil {
		t.Fatalf("队员三号同意入队失败: %v", err)
	}
	q3.waitForOpCode(t, protocol.OpTeamRoster)
	q1.waitForOpCode(t, protocol.OpTeamRoster)
	q2.waitForOpCode(t, protocol.OpTeamRoster)

	if err := protocol.WriteFrame(conn1, teamCmdPacket(34, char2ID)); err != nil {
		t.Fatalf("移交队长失败: %v", err)
	}
	for _, pairQ := range []*packetCaptureQueue{q1, q2, q3} {
		transferPkt := pairQ.waitUntil(t, func(p *protocol.Packet) bool {
			return p.OpCode == protocol.OpTeamControl && len(p.Elements) >= 2 && p.Elements[0].Value == int16(34)
		})
		if newLeader, _ := transferPkt.GetInt(1); newLeader != char2ID {
			t.Fatalf("移交队长目标不符: got=%d want=%d", newLeader, char2ID)
		}
	}
	waitLeaderAppearanceFlag(t, q1, char2ID, true)
	waitLeaderAppearanceFlag(t, q2, char1ID, false)

	if err := protocol.WriteFrame(conn2, teamCmdPacket(12, char3ID)); err != nil {
		t.Fatalf("新队长请离成员失败: %v", err)
	}
	assertFloatingNoticeText(t, q3, "您被请离了队伍")
	kickPkt := q1.waitUntil(t, func(p *protocol.Packet) bool {
		return p.OpCode == protocol.OpTeamControl && len(p.Elements) >= 2 && p.Elements[0].Value == int16(12)
	})
	if kickedID, _ := kickPkt.GetInt(1); kickedID != char3ID {
		t.Fatalf("请离通知目标不符: got=%d want=%d", kickedID, char3ID)
	}
	if app.GlobalTeamHub.InTeam(char3ID) {
		t.Fatalf("被请离成员 %d 仍存在于队伍中", char3ID)
	}

	if err := protocol.WriteFrame(conn2, teamCmdPacket(11, char2ID)); err != nil {
		t.Fatalf("队长解散队伍失败: %v", err)
	}
	for _, pairQ := range []*packetCaptureQueue{q1, q2} {
		pairQ.waitUntil(t, func(p *protocol.Packet) bool {
			return p.OpCode == protocol.OpTeamControl && len(p.Elements) >= 2 && p.Elements[0].Value == int16(11)
		})
	}
	if app.GlobalTeamHub.InTeam(char1ID) || app.GlobalTeamHub.InTeam(char2ID) {
		t.Fatalf("解散后仍有成员残留于队伍状态")
	}
}

// TestTeamFollowMovementAwayReturnAndLogoutTransfer 验证组队跟随连锁移动、跨图不推幽灵旗标、暂离归队、周围队伍无误建与队长下线顺延
func TestTeamFollowMovementAwayReturnAndLogoutTransfer(t *testing.T) {
	app.ResetMultiplayerStateForTest()
	t.Cleanup(func() {
		app.ResetMultiplayerStateForTest()
	})

	sess1, p1, q1, _ := newPipeChatSession(t, 8101, 8101, "领队游侠", 2)
	sess2, p2, q2, _ := newPipeChatSession(t, 8102, 8102, "跟班少侠", 2)
	sess3, p3, q3, _ := newPipeChatSession(t, 8103, 8103, "异图队友", 3)

	if changan, ok := app.GlobalMaps.GetMap(2); ok {
		sess1.SetSceneForTest(changan)
		sess2.SetSceneForTest(changan)
	}

	sess3.Dispatch(teamCmdPacket(50, p3.CharID))
	assertFloatingNoticeText(t, q3, "当前场景暂无其他队伍。")
	if app.GlobalTeamHub.InTeam(p3.CharID) {
		t.Fatalf("发送 1023/50 周围队伍查询不应该错误建队")
	}

	sess1.Dispatch(teamCmdPacket(0, p1.CharID))
	q1.waitForOpCode(t, protocol.OpTeamRoster)
	waitLeaderAppearanceFlag(t, q2, p1.CharID, true)
	q3.assertNoPacketWithin(t, 60*time.Millisecond, func(pkt *protocol.Packet) bool {
		return pkt.OpCode == protocol.OpOtherPlayerAppearance
	})

	for _, member := range []struct {
		sess   *app.GameSession
		player *app.Player
		q      *packetCaptureQueue
	}{
		{sess2, p2, q2},
		{sess3, p3, q3},
	} {
		sess1.Dispatch(teamCmdPacket(2, member.player.CharID))
		assertFloatingNoticeText(t, q1, "组队邀请已发送。")
		member.q.waitForOpCode(t, protocol.OpTeamControl)
		member.sess.Dispatch(teamCmdPacket(3, p1.CharID))
		member.q.waitForOpCode(t, protocol.OpTeamRoster)
		q1.waitForOpCode(t, protocol.OpTeamRoster)
		member.q.waitUntil(t, func(pkt *protocol.Packet) bool {
			return pkt.OpCode == protocol.OpTeamControl && len(pkt.Elements) >= 2 && pkt.Elements[0].Value == int16(17)
		})
	}

	movePkt := protocol.NewPacket(protocol.OpMovement).
		AddInt(p1.CharID).
		AddByte(0).
		AddByte(0).
		AddShort(42).
		AddShort(40).
		AddInt(2)
	sess1.Dispatch(movePkt)

	followMove := q2.waitForOpCode(t, protocol.OpTeamFollowMove)
	if leaderID, _ := followMove.GetInt(0); leaderID != p1.CharID {
		t.Fatalf("1038 队长 ID 不符: got=%d want=%d", leaderID, p1.CharID)
	}
	if fx, _ := followMove.GetShort(3); fx != 42 {
		t.Fatalf("1038 目标 X 不符: got=%d want=42", fx)
	}
	if fy, _ := followMove.GetShort(4); fy != 40 {
		t.Fatalf("1038 目标 Y 不符: got=%d want=40", fy)
	}
	if count, _ := followMove.GetByte(5); count != 1 {
		t.Fatalf("1038 仅应包含同图跟随队员，实际 count=%d", count)
	}
	if fid, _ := followMove.GetInt(6); fid != p2.CharID {
		t.Fatalf("1038 跟随队员 ID 不符: got=%d want=%d", fid, p2.CharID)
	}
	if p2.X != 41 || p2.Y != 40 {
		t.Fatalf("跟随队员坐标应停留在队长上一落点 (41,40)，实际=(%d,%d)", p2.X, p2.Y)
	}
	q3.assertNoPacketWithin(t, 60*time.Millisecond, func(pkt *protocol.Packet) bool {
		return pkt.OpCode == protocol.OpTeamFollowMove
	})

	sess1.Dispatch(teamCmdPacket(56, p1.CharID))
	assertFloatingNoticeText(t, q1, "队长无法暂离队伍")

	sess2.Dispatch(teamCmdPacket(56, p2.CharID))
	unfollow := q2.waitUntil(t, func(pkt *protocol.Packet) bool {
		return pkt.OpCode == protocol.OpTeamControl && len(pkt.Elements) >= 2 && pkt.Elements[0].Value == int16(18)
	})
	if len(unfollow.Elements) < 2 {
		t.Fatalf("暂离未下发 1023/18 停止跟随")
	}

	sess1.Dispatch(protocol.NewPacket(protocol.OpMovement).AddInt(p1.CharID).AddByte(0).AddByte(0).AddShort(43).AddShort(40).AddInt(2))
	q2.assertNoPacketWithin(t, 60*time.Millisecond, func(pkt *protocol.Packet) bool {
		return pkt.OpCode == protocol.OpTeamFollowMove
	})

	sess2.Dispatch(teamCmdPacket(55, p2.CharID))
	snapPkt := q2.waitUntil(t, func(pkt *protocol.Packet) bool {
		return pkt.OpCode == protocol.OpMovement && len(pkt.Elements) >= 5 && pkt.Elements[2].Value == int8(3)
	})
	if sx, _ := snapPkt.GetShort(3); sx != 43 {
		t.Fatalf("归队传送 X 不符: got=%d want=43", sx)
	}
	q2.waitUntil(t, func(pkt *protocol.Packet) bool {
		return pkt.OpCode == protocol.OpTeamControl && len(pkt.Elements) >= 2 && pkt.Elements[0].Value == int16(17)
	})

	sess1.Close()
	transferPkt := q2.waitUntil(t, func(pkt *protocol.Packet) bool {
		return pkt.OpCode == protocol.OpTeamControl && len(pkt.Elements) >= 2 && pkt.Elements[0].Value == int16(34)
	})
	if promoted, _ := transferPkt.GetInt(1); promoted != p2.CharID {
		t.Fatalf("队长下线后自动接任队长 ID 不符: got=%d want=%d", promoted, p2.CharID)
	}
	leavePkt := q2.waitUntil(t, func(pkt *protocol.Packet) bool {
		return pkt.OpCode == protocol.OpTeamControl && len(pkt.Elements) >= 2 && pkt.Elements[0].Value == int16(1)
	})
	if leaver, _ := leavePkt.GetInt(1); leaver != p1.CharID {
		t.Fatalf("离队通知角色 ID 不符: got=%d want=%d", leaver, p1.CharID)
	}
	if app.GlobalTeamHub.Leader(p2.CharID) != p2.CharID {
		t.Fatalf("顺延后队长应为 %d，实际=%d", p2.CharID, app.GlobalTeamHub.Leader(p2.CharID))
	}
	if app.GlobalTeamHub.InTeam(p1.CharID) {
		t.Fatalf("已下线原队长 %d 不应继续留在队伍索引中", p1.CharID)
	}
}

// TestTeamHubCapacityAndStaleInviteSafety 验证 5 人队伍上限与移交/离队后过期邀请安全性
func TestTeamHubCapacityAndStaleInviteSafety(t *testing.T) {
	hub := app.NewTeamHub()
	if _, _, err := hub.Create(1); err != nil {
		t.Fatalf("创建测试队伍失败: %v", err)
	}
	for id := int32(2); id <= 5; id++ {
		if _, _, err := hub.Invite(1, id); err != nil {
			t.Fatalf("邀请成员 %d 失败: %v", id, err)
		}
		if _, err := hub.AcceptInvite(id, 1); err != nil {
			t.Fatalf("成员 %d 入队失败: %v", id, err)
		}
	}
	if _, _, err := hub.Invite(1, 6); err == nil {
		t.Fatalf("超过 5 人上限仍允许邀请应返回错误")
	}
	if _, _, err := hub.Invite(2, 7); err == nil {
		t.Fatalf("非队长成员允许发起邀请应返回错误")
	}

	hub2 := app.NewTeamHub()
	if _, _, err := hub2.Create(10); err != nil {
		t.Fatalf("创建测试队伍2失败: %v", err)
	}
	if _, _, err := hub2.Invite(10, 11); err != nil {
		t.Fatalf("邀请成员11失败: %v", err)
	}
	if _, err := hub2.AcceptInvite(11, 10); err != nil {
		t.Fatalf("成员11入队失败: %v", err)
	}
	if _, _, err := hub2.Invite(10, 12); err != nil {
		t.Fatalf("邀请成员12失败: %v", err)
	}
	if _, err := hub2.Transfer(10, 11); err != nil {
		t.Fatalf("移交队长失败: %v", err)
	}
	if _, err := hub2.AcceptInvite(12, 10); err == nil {
		t.Fatalf("原队长移交后其旧邀请仍应失效")
	}
}
