package test

import (
	"net"
	"strings"
	"testing"
	"time"

	"tw_wind/lib/app"
	"tw_wind/lib/protocol"
	"tw_wind/lib/user"
)

func chatSendPacket(channel int16, sender, target, message string) *protocol.Packet {
	return protocol.NewPacket(protocol.OpChat).
		AddInt(0).
		AddShort(channel).
		AddShort(0).
		AddInt(0).
		AddString(sender).
		AddString(target).
		AddString(message)
}

func assertChatPacket(t *testing.T, pkt *protocol.Packet, channel int16, sender, target, message string) {
	t.Helper()
	if pkt.OpCode != protocol.OpChat {
		t.Fatalf("期望聊天协议 1004，实际收到 %d", pkt.OpCode)
	}
	if len(pkt.Elements) != 8 {
		t.Fatalf("1004 下发字段数量异常: got=%d want=8", len(pkt.Elements))
	}
	want := []struct {
		index int
		tag   byte
		value any
	}{
		{0, protocol.TagInt1, int32(0)},
		{1, protocol.TagShort2, channel},
		{2, protocol.TagShort2, int16(0)},
		{3, protocol.TagInt1, int32(0)},
		{4, protocol.TagString, sender},
		{5, protocol.TagString, target},
		{6, protocol.TagString, message},
		{7, protocol.TagByte, int8(0)},
	}
	for _, field := range want {
		got := pkt.Elements[field.index]
		if got.Tag != field.tag || got.Value != field.value {
			t.Fatalf("1004[%d] = tag %d value %v, want tag %d value %v", field.index, got.Tag, got.Value, field.tag, field.value)
		}
	}
}

func expectChatDelivery(t *testing.T, q *packetCaptureQueue, channel int16, sender, target, message, hud string) {
	t.Helper()
	chatPkt := q.waitForOpCode(t, protocol.OpChat)
	assertChatPacket(t, chatPkt, channel, sender, target, message)

	hudPkt := q.waitForOpCode(t, protocol.OpSystemNotice)
	if len(hudPkt.Elements) < 3 || hudPkt.Elements[2].Value != hud {
		t.Fatalf("聊天提示条 1044 不符: got=%+v want=%q", hudPkt.Elements, hud)
	}
}

func assertNoticeText(t *testing.T, q *packetCaptureQueue, expected string) {
	t.Helper()
	pkt := q.waitForOpCode(t, protocol.OpSystemNotice)
	if len(pkt.Elements) < 3 || pkt.Elements[2].Value != expected {
		t.Fatalf("系统提示 1044 不符: got=%+v want=%q", pkt.Elements, expected)
	}
}

func newPipeChatSession(t *testing.T, accountID int64, charID int32, name string, mapID int32) (*app.GameSession, *app.Player, *packetCaptureQueue, net.Conn) {
	t.Helper()
	serverConn, clientConn := net.Pipe()
	t.Cleanup(func() {
		_ = clientConn.Close()
		_ = serverConn.Close()
	})
	_ = clientConn.SetDeadline(time.Now().Add(5 * time.Second))

	player := app.NewPlayer(serverConn, accountID, 0, charID, name, 41, 1, 100411)
	player.MapID = mapID
	sess := app.NewGameSession(serverConn)
	sess.SetPlayerForTest(player)
	sess.SetStageForTest(app.StageInWorld)
	q := startPacketCapture(clientConn)
	sess.SyncSceneForTest()
	t.Cleanup(func() {
		sess.Close()
	})

	return sess, player, q, clientConn
}

// TestWorldGeneralAndPrivateChatFlow 验证世界频道、综合频道、私聊及世界冷却与防伪造逻辑
func TestWorldGeneralAndPrivateChatFlow(t *testing.T) {
	app.ResetMultiplayerStateForTest()
	_, cleanup := setupTestGameEnvironment(t)
	defer cleanup()
	defer app.ResetMultiplayerStateForTest()
	defer app.OnlinePlayers.CloseAllSessions()

	listener, addr := startTestTCPServer(t)
	defer listener.Close()

	conn1, q1, char1ID := dialAndEnterWorld(t, addr, "chat_flow_a", "少侠甲", 41, 1)
	defer conn1.Close()

	conn2, q2, char2ID := dialAndEnterWorld(t, addr, "chat_flow_b", "少侠乙", 32, 0)
	defer conn2.Close()

	assertOtherPlayerAppeared(t, q2, char1ID, "少侠甲", 41, 41, 40)
	assertOtherPlayerAppeared(t, q1, char2ID, "少侠乙", 32, 41, 40)

	if err := protocol.WriteFrame(conn1, chatSendPacket(2021, "伪造名", "", "天下太平")); err != nil {
		t.Fatalf("发送世界聊天失败: %v", err)
	}
	expectChatDelivery(t, q1, 2021, "少侠甲", "", "天下太平", "[世]少侠甲说：天下太平")
	expectChatDelivery(t, q2, 2021, "少侠甲", "", "天下太平", "[世]少侠甲说：天下太平")

	if err := protocol.WriteFrame(conn1, chatSendPacket(2021, "少侠甲", "", "第二条")); err != nil {
		t.Fatalf("发送冷却期世界聊天失败: %v", err)
	}
	assertNoticeText(t, q1, "对不起，世界消息每分钟只可以发送一条消息")

	if err := protocol.WriteFrame(conn1, chatSendPacket(2001, "少侠甲", "少侠乙", "密语")); err != nil {
		t.Fatalf("发送私聊失败: %v", err)
	}
	expectChatDelivery(t, q2, 2001, "少侠甲", "少侠乙", "密语", "[私]少侠甲对少侠乙说：密语")
	q1.assertNoPacketWithin(t, 80*time.Millisecond, func(pkt *protocol.Packet) bool {
		return pkt.OpCode == protocol.OpChat || pkt.OpCode == protocol.OpSystemNotice
	})

	if err := protocol.WriteFrame(conn2, chatSendPacket(2000, "少侠乙", "", "同图问候")); err != nil {
		t.Fatalf("发送综合聊天失败: %v", err)
	}
	expectChatDelivery(t, q1, 2000, "少侠乙", "", "同图问候", "[综]少侠乙说：同图问候")
	expectChatDelivery(t, q2, 2000, "少侠乙", "", "同图问候", "[综]少侠乙说：同图问候")
}

// TestPrivateChatValidationAndOfflineTargets 验证私聊空目标、自语、不存在与离线目标提示
func TestPrivateChatValidationAndOfflineTargets(t *testing.T) {
	app.ResetMultiplayerStateForTest()
	store, cleanup := setupTestGameEnvironment(t)
	defer cleanup()
	defer app.ResetMultiplayerStateForTest()
	defer app.OnlinePlayers.CloseAllSessions()

	listener, addr := startTestTCPServer(t)
	defer listener.Close()

	conn1, q1, _ := dialAndEnterWorld(t, addr, "chat_priv_a", "灵剑客", 41, 1)
	defer conn1.Close()

	if err := protocol.WriteFrame(conn1, chatSendPacket(2001, "灵剑客", "", "喂")); err != nil {
		t.Fatalf("发送空目标私聊失败: %v", err)
	}
	assertNoticeText(t, q1, "请输入私聊玩家名字！")

	if err := protocol.WriteFrame(conn1, chatSendPacket(2001, "灵剑客", "灵剑客", "自言自语")); err != nil {
		t.Fatalf("发送自语私聊失败: %v", err)
	}
	assertNoticeText(t, q1, "您现在操作的是自己！")

	if err := protocol.WriteFrame(conn1, chatSendPacket(2001, "灵剑客", "查无此人", "在吗")); err != nil {
		t.Fatalf("发送不存在目标私聊失败: %v", err)
	}
	assertNoticeText(t, q1, "目标不存在！")

	offAcc, err := user.DefaultAccounts.AuthenticateOrRegister("chat_priv_off", "TestPass123")
	if err != nil {
		t.Fatalf("注册离线测试账号失败: %v", err)
	}
	offPlayer := app.NewPlayer(nil, offAcc.AccountID, 0, 0, "离线散修", 41, 1, 100411)
	offRec, err := offPlayer.ToRecord()
	if err != nil {
		t.Fatalf("构建离线角色记录失败: %v", err)
	}
	if _, err := store.CreateCharacter(offAcc.AccountID, 0, offRec); err != nil {
		t.Fatalf("保存离线角色失败: %v", err)
	}

	if err := protocol.WriteFrame(conn1, chatSendPacket(2001, "灵剑客", "离线散修", "在吗")); err != nil {
		t.Fatalf("发送离线目标私聊失败: %v", err)
	}
	assertNoticeText(t, q1, "对方不在线")
}

// TestGeneralChatMapIsolationAndChannelToggle 验证同图频道地图隔离与 OpCode 1528 频道接收开关
func TestGeneralChatMapIsolationAndChannelToggle(t *testing.T) {
	app.ResetMultiplayerStateForTest()
	t.Cleanup(func() {
		app.ResetMultiplayerStateForTest()
	})

	sess1, _, q1, _ := newPipeChatSession(t, 7101, 7101, "长安行者", 2)
	sess2, p2, q2, _ := newPipeChatSession(t, 7102, 7102, "郊外散仙", 3)

	sess1.Dispatch(chatSendPacket(2000, "长安行者", "", "长安限定"))
	expectChatDelivery(t, q1, 2000, "长安行者", "", "长安限定", "[综]长安行者说：长安限定")
	q2.assertNoPacketWithin(t, 80*time.Millisecond, func(pkt *protocol.Packet) bool {
		return pkt.OpCode == protocol.OpChat || pkt.OpCode == protocol.OpSystemNotice
	})

	toggleOff := protocol.NewPacket(protocol.OpAnnouncementQuery).
		AddByte(1).
		AddShort(2021).
		AddByte(0)
	sess2.Dispatch(toggleOff)
	q2.assertNoPacketWithin(t, 60*time.Millisecond, func(pkt *protocol.Packet) bool {
		return pkt.OpCode == protocol.OpAnnouncementResp
	})
	if p2.Config.ReceiveWorldChat {
		t.Fatalf("关闭世界频道接收后 Config.ReceiveWorldChat 应为 false")
	}

	sess1.Dispatch(chatSendPacket(0, "长安行者", "", "跨图问候"))
	expectChatDelivery(t, q1, 2021, "长安行者", "", "跨图问候", "[世]长安行者说：跨图问候")
	q2.assertNoPacketWithin(t, 80*time.Millisecond, func(pkt *protocol.Packet) bool {
		return pkt.OpCode == protocol.OpChat || pkt.OpCode == protocol.OpSystemNotice
	})

	toggleOn := protocol.NewPacket(protocol.OpAnnouncementQuery).
		AddByte(1).
		AddShort(2021).
		AddByte(1)
	sess2.Dispatch(toggleOn)
	if !p2.Config.ReceiveWorldChat {
		t.Fatalf("重新开启世界频道接收后 Config.ReceiveWorldChat 应为 true")
	}

	sess3, _, q3, _ := newPipeChatSession(t, 7103, 7103, "南海修士", 4)
	sess3.Dispatch(chatSendPacket(2021, "南海修士", "", "四海同春"))
	expectChatDelivery(t, q3, 2021, "南海修士", "", "四海同春", "[世]南海修士说：四海同春")
	expectChatDelivery(t, q1, 2021, "南海修士", "", "四海同春", "[世]南海修士说：四海同春")
	expectChatDelivery(t, q2, 2021, "南海修士", "", "四海同春", "[世]南海修士说：四海同春")
}

// TestChatInputLimitsMuteAndTeamChannel 验证空消息、字数上限、禁言状态、队伍频道及未登记场景回显
func TestChatInputLimitsMuteAndTeamChannel(t *testing.T) {
	app.ResetMultiplayerStateForTest()
	t.Cleanup(func() {
		app.ResetMultiplayerStateForTest()
	})

	sess1, p1, q1, _ := newPipeChatSession(t, 7201, 7201, "队友甲", 2)
	sess2, p2, q2, _ := newPipeChatSession(t, 7202, 7202, "队友乙", 3)
	_, _, q3, _ := newPipeChatSession(t, 7203, 7203, "路人丙", 2)

	sess1.Dispatch(chatSendPacket(2000, "队友甲", "", "   "))
	assertNoticeText(t, q1, "无法发送空消息")

	longMsg := strings.Repeat("仙", 501)
	sess1.Dispatch(chatSendPacket(2000, "队友甲", "", longMsg))
	assertNoticeText(t, q1, "您所输入的字符超过了当前规定的字符上限,请重新输入")

	sess1.Dispatch(chatSendPacket(2004, "队友甲", "", "帮派消息"))
	assertNoticeText(t, q1, "该频道尚未开放。")

	sess1.Dispatch(chatSendPacket(2003, "队友甲", "", "无队试发"))
	assertNoticeText(t, q1, "您不在队伍中")

	p1.Team.TeamID = 8801
	p2.Team.TeamID = 8801
	sess1.Dispatch(chatSendPacket(2003, "队友甲", "", "集合推进"))
	expectChatDelivery(t, q1, 2003, "队友甲", "", "集合推进", "[队]队友甲说：集合推进")
	expectChatDelivery(t, q2, 2003, "队友甲", "", "集合推进", "[队]队友甲说：集合推进")
	q3.assertNoPacketWithin(t, 80*time.Millisecond, func(pkt *protocol.Packet) bool {
		return pkt.OpCode == protocol.OpChat || pkt.OpCode == protocol.OpSystemNotice
	})

	p1.AccountStatus = 1
	sess1.Dispatch(chatSendPacket(2000, "队友甲", "", "禁言测试"))
	assertNoticeText(t, q1, "你已被禁言")

	p2.Social.Blacklist = []int32{p1.CharID}
	p1.AccountStatus = 0
	sess1.Dispatch(chatSendPacket(2001, "队友甲", "队友乙", "拉黑测试"))
	assertNoticeText(t, q1, "对方不在线")

	app.GlobalSceneHub.Unregister(sess2, p2.CharID)
	sess2.Dispatch(chatSendPacket(2021, "队友乙", "", "离线 hub 回显"))
	expectChatDelivery(t, q2, 2021, "队友乙", "", "离线 hub 回显", "[世]队友乙说：离线 hub 回显")
	expectChatDelivery(t, q1, 2021, "队友乙", "", "离线 hub 回显", "[世]队友乙说：离线 hub 回显")
	expectChatDelivery(t, q3, 2021, "队友乙", "", "离线 hub 回显", "[世]队友乙说：离线 hub 回显")
}
