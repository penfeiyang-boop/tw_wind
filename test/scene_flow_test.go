package test

import (
	"net"
	"testing"
	"time"
	"tw_wind/lib/app"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/protocol"
	"tw_wind/lib/user"
)

// TestSceneResourceAndCameraFlow 验证玩家进入大地图后 1617 瓦片资源、1010 镜头锚点与 1528 公告协议流
func TestSceneResourceAndCameraFlow(t *testing.T) {
	store, cleanup := setupTestGameEnvironment(t)
	defer cleanup()

	listener, addr := startTestTCPServer(t)
	defer listener.Close()

	acc, err := user.DefaultAccounts.AuthenticateOrRegister("scene_tester", "TestPass123")
	if err != nil {
		t.Fatalf("注册账号失败: %v", err)
	}

	p := app.NewPlayer(nil, acc.AccountID, 0, 0, "玄机行者", 51, 1, 100411)
	p.HairID = 11
	rec, err := p.ToRecord()
	if err != nil {
		t.Fatalf("构建角色模型失败: %v", err)
	}
	charRec, err := store.CreateCharacter(acc.AccountID, 0, rec)
	if err != nil {
		t.Fatalf("预创角色失败: %v", err)
	}

	ticket, err := user.DefaultAccounts.IssueTicket(acc.AccountID, acc.Username)
	if err != nil {
		t.Fatalf("签发门票失败: %v", err)
	}

	clientConn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("连接测试服务器失败: %v", err)
	}
	defer clientConn.Close()
	_ = clientConn.SetDeadline(time.Now().Add(5 * time.Second))

	// 握手帧
	if _, err := clientConn.Write([]byte{0x00, 0x01}); err != nil {
		t.Fatalf("发送握手帧失败: %v", err)
	}

	// 1. 门票认证
	authPkt := protocol.NewPacket(protocol.OpLoginGateway).AddInt(int32(acc.AccountID)).AddInt(ticket)
	if err := protocol.WriteFrame(clientConn, authPkt); err != nil {
		t.Fatalf("发送凭证验证失败: %v", err)
	}
	roleListPkt, err := protocol.ReadFrame(clientConn)
	if err != nil || roleListPkt.OpCode != protocol.OpCharacterList {
		t.Fatalf("预期角色列表 1080 响应异常: %v", err)
	}

	// 2. 选择角色踏入世界
	selectPkt := protocol.NewPacket(protocol.OpSelectCharacter).AddInt(charRec.CharID)
	if err := protocol.WriteFrame(clientConn, selectPkt); err != nil {
		t.Fatalf("发送选角请求失败: %v", err)
	}

	// 消费入界广播底包序列 (1110, 1006, 2030, 1603, 1005)
	for {
		pkt, err := protocol.ReadFrame(clientConn)
		if err != nil {
			t.Fatalf("读取入界底包失败: %v", err)
		}
		if pkt.OpCode == protocol.OpMovement {
			break
		}
	}

	// 3. 模拟客户端发送 OpCode 1617（请求主场景瓦片资产与过场线）
	req1617 := protocol.NewPacket(protocol.OpSceneResource).AddShort(3).AddShort(0)
	if err := protocol.WriteFrame(clientConn, req1617); err != nil {
		t.Fatalf("发送 1617 失败: %v", err)
	}

	// 校验 1617 响应
	resp1617, err := protocol.ReadFrame(clientConn)
	if err != nil || resp1617.OpCode != protocol.OpSceneResource {
		t.Fatalf("预期收到 1617 响应，实际收到: %v", resp1617)
	}
	subCmd1617, _ := resp1617.GetShort(0)
	faVal, _ := resp1617.GetInt(1)
	if subCmd1617 != 1 || faVal != 0 {
		t.Fatalf("1617 协议参数不符合客户端规格: subCmd=%d, fa=%d", subCmd1617, faVal)
	}

	// 校验 1407 map.c
	pkt1407C, err := protocol.ReadFrame(clientConn)
	if err != nil || pkt1407C.OpCode != protocol.OpMapAssets {
		t.Fatalf("预期收到 map.c (1407)，实际为: %v", pkt1407C)
	}
	sub12, _ := pkt1407C.GetByte(0)
	if sub12 != 12 {
		t.Fatalf("map.c 子指令码预期为 12，实际为: %d", sub12)
	}

	// 校验 1407 map.g
	pkt1407G, err := protocol.ReadFrame(clientConn)
	if err != nil || pkt1407G.OpCode != protocol.OpMapAssets {
		t.Fatalf("预期收到 map.g (1407)，实际为: %v", pkt1407G)
	}
	sub16, _ := pkt1407G.GetByte(0)
	if sub16 != 16 {
		t.Fatalf("map.g 子指令码预期为 16，实际为: %d", sub16)
	}

	// 校验 1126 传送阵
	portalsPkt, err := protocol.ReadFrame(clientConn)
	if err != nil || portalsPkt.OpCode != protocol.OpMapPortals {
		t.Fatalf("预期收到传送阵 1126，实际为: %v", portalsPkt)
	}

	// 校验 1010 SubCmd 137 (相机重锚定消黑屏)
	anchor137, err := protocol.ReadFrame(clientConn)
	if err != nil || anchor137.OpCode != protocol.OpCameraAnchor {
		t.Fatalf("预期收到 1010 SubCmd 137，实际为: %v", anchor137)
	}
	scVal, _ := anchor137.GetShort(6)
	if scVal != 137 {
		t.Fatalf("预期相机锚点子操作码为 137，实际为: %d", scVal)
	}

	// 4. 模拟客户端发送 OpCode 1010 SubCmd 105（汇报地图拼合渲染完成，等待开帘）
	req105 := protocol.NewPacket(protocol.OpCameraAnchor).
		AddInt(0).
		AddInt(charRec.CharID).
		AddShort(41).
		AddShort(40).
		AddShort(0).
		AddInt(0).
		AddShort(105)
	if err := protocol.WriteFrame(clientConn, req105); err != nil {
		t.Fatalf("发送 1010(105) 失败: %v", err)
	}

	// 消费 105 回报后下发的一系列开帘包 (1126, 2030..., 1044)
	gotPortalsAfter105 := false
	gotNoticeAfter105 := false
	maxOpenPackets := len(tw_map.NewChanganCityMap().NPCs) + 32
	for i := 0; i < maxOpenPackets; i++ {
		pkt, err := protocol.ReadFrame(clientConn)
		if err != nil {
			break
		}
		if pkt.OpCode == protocol.OpMapPortals {
			gotPortalsAfter105 = true
		}
		if pkt.OpCode == protocol.OpSystemNotice {
			gotNoticeAfter105 = true
			if gotPortalsAfter105 {
				break
			}
		}
	}
	if !gotPortalsAfter105 || !gotNoticeAfter105 {
		t.Fatalf("未能在 105 渲染回报后完整接收到传送阵包与 1044 迎宾公告")
	}

	// 5. 模拟客户端发送 OpCode 1528（公告查询）
	req1528 := protocol.NewPacket(protocol.OpAnnouncementQuery)
	if err := protocol.WriteFrame(clientConn, req1528); err != nil {
		t.Fatalf("发送 1528 失败: %v", err)
	}

	resp1527Text, err := protocol.ReadFrame(clientConn)
	if err != nil || resp1527Text.OpCode != protocol.OpAnnouncementResp {
		t.Fatalf("预期收到公告正文 1527，实际为: %v", resp1527Text)
	}
	sub2, _ := resp1527Text.GetByte(0)
	if sub2 != 2 {
		t.Fatalf("预期公告正文子操作码为 2，实际为: %d", sub2)
	}

	resp1527End, err := protocol.ReadFrame(clientConn)
	if err != nil || resp1527End.OpCode != protocol.OpAnnouncementResp {
		t.Fatalf("预期收到公告散席 1527，实际为: %v", resp1527End)
	}
	sub3, _ := resp1527End.GetByte(0)
	if sub3 != 3 {
		t.Fatalf("预期公告散席子操作码为 3，实际为: %d", sub3)
	}
}

// TestGenerateSyntheticMapAssets 验证地图资产序列化成合规的 STORE 模式 ZIP
func TestGenerateSyntheticMapAssets(t *testing.T) {
	scene := tw_map.NewChanganCityMap()
	zipC, zipG := tw_map.GenerateSyntheticMapAssets(scene)
	if len(zipC) < 30 || len(zipG) < 30 {
		t.Fatalf("生成的 map.c / map.g 数据过短")
	}
	// 验证 PK Zip Magic: 0x50, 0x4B, 0x03, 0x04
	if zipC[0] != 0x50 || zipC[1] != 0x4B || zipC[2] != 0x03 || zipC[3] != 0x04 {
		t.Fatalf("map.c 头部不是合规 PK Zip")
	}
	if zipG[0] != 0x50 || zipG[1] != 0x4B || zipG[2] != 0x03 || zipG[3] != 0x04 {
		t.Fatalf("map.g 头部不是合规 PK Zip")
	}
}

// TestCharacterAttributesAndSmoothMovement 验证人物属性面板不触发传送、移动平滑无相机抖动以及障碍物回正
func TestCharacterAttributesAndSmoothMovement(t *testing.T) {
	store, cleanup := setupTestGameEnvironment(t)
	defer cleanup()

	listener, addr := startTestTCPServer(t)
	defer listener.Close()

	acc, err := user.DefaultAccounts.AuthenticateOrRegister("move_tester", "TestPass123")
	if err != nil {
		t.Fatalf("注册测试账号失败: %v", err)
	}

	p := app.NewPlayer(nil, acc.AccountID, 0, 0, "飞步天问", 41, 1, 100411)
	p.HairID = 11
	rec, err := p.ToRecord()
	if err != nil {
		t.Fatalf("构建角色模型失败: %v", err)
	}
	charRec, err := store.CreateCharacter(acc.AccountID, 0, rec)
	if err != nil {
		t.Fatalf("预创角色失败: %v", err)
	}

	ticket, err := user.DefaultAccounts.IssueTicket(acc.AccountID, acc.Username)
	if err != nil {
		t.Fatalf("签发门票失败: %v", err)
	}

	clientConn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("连接测试服务器失败: %v", err)
	}
	defer clientConn.Close()
	_ = clientConn.SetDeadline(time.Now().Add(5 * time.Second))

	if _, err := clientConn.Write([]byte{0x00, 0x01}); err != nil {
		t.Fatalf("发送握手帧失败: %v", err)
	}

	authPkt := protocol.NewPacket(protocol.OpLoginGateway).AddInt(int32(acc.AccountID)).AddInt(ticket)
	if err := protocol.WriteFrame(clientConn, authPkt); err != nil {
		t.Fatalf("发送凭证验证失败: %v", err)
	}
	_, _ = protocol.ReadFrame(clientConn)

	selectPkt := protocol.NewPacket(protocol.OpSelectCharacter).AddInt(charRec.CharID)
	if err := protocol.WriteFrame(clientConn, selectPkt); err != nil {
		t.Fatalf("发送选角请求失败: %v", err)
	}

	// 消费初始进入场景时下发的广播底包 (1110, 1006 SubCmd 2, 2030..., 1603, 1005)
	for {
		pkt, err := protocol.ReadFrame(clientConn)
		if err != nil {
			t.Fatalf("读取入界底包失败: %v", err)
		}
		if pkt.OpCode == protocol.OpMovement {
			break
		}
	}

	// 客户端首度回报地图渲染完成（SubCmd 105），触发开帘并下发传送阵与 NPC
	first105 := protocol.NewPacket(protocol.OpCameraAnchor).
		AddInt(0).
		AddInt(charRec.CharID).
		AddShort(41).
		AddShort(40).
		AddShort(0).
		AddInt(0).
		AddShort(105)
	if err := protocol.WriteFrame(clientConn, first105); err != nil {
		t.Fatalf("发送初始 105 回报失败: %v", err)
	}

	// 消费首次 105 开帘包直至收到迎宾公告 1044
	for {
		pkt, err := protocol.ReadFrame(clientConn)
		if err != nil {
			t.Fatalf("读取开帘数据包失败: %v", err)
		}
		if pkt.OpCode == protocol.OpSystemNotice {
			break
		}
	}

	// 客户端点击人物属性面板（发送 OpCode 1006 SubCmd 1）
	attrReq := protocol.NewPacket(protocol.OpPlayerBaseData).AddByte(1)
	if err := protocol.WriteFrame(clientConn, attrReq); err != nil {
		t.Fatalf("发送人物属性面板请求失败: %v", err)
	}

	attrResp, err := protocol.ReadFrame(clientConn)
	if err != nil || attrResp.OpCode != protocol.OpPlayerBaseData {
		t.Fatalf("预期收到属性面板响应 1006，实际收到: %v", attrResp)
	}
	subCmd, _ := attrResp.GetByte(0)
	if subCmd != 1 {
		t.Fatalf("属性面板子指令预期为 1，实际为: %d (若收到 2 则会误触发客户端实体重建与传送)", subCmd)
	}

	// 紧随属性面板数据包下发 UI 文本排版注入包（OpCode 2500）
	uiPkt, err := protocol.ReadFrame(clientConn)
	if err != nil || uiPkt.OpCode != protocol.OpUITextInjector {
		t.Fatalf("预期收到 UI 动态排版注入包 2500，实际收到: %v", uiPkt)
	}
	uiID1, _ := uiPkt.GetInt(1)
	if uiID1 != 8021 {
		t.Fatalf("UI 注入包首个目标容器预期为 8021，实际为: %d", uiID1)
	}

	// 客户端执行平滑移动一步（从 41, 40 移至 42, 40）
	moveStepReq := protocol.NewPacket(protocol.OpMovement).
		AddInt(charRec.CharID).
		AddByte(0).
		AddByte(0).
		AddShort(42).
		AddShort(40).
		AddInt(tw_map.ChanganMapID)
	if err := protocol.WriteFrame(clientConn, moveStepReq); err != nil {
		t.Fatalf("发送行走请求失败: %v", err)
	}

	moveResp, err := protocol.ReadFrame(clientConn)
	if err != nil || moveResp.OpCode != protocol.OpMovement {
		t.Fatalf("预期收到平稳移动响应 1005，实际收到: %v", moveResp)
	}
	byFlag, _ := moveResp.GetByte(2)
	if byFlag != 0 {
		t.Fatalf("平稳移动标志预期为 0，实际为: %d", byFlag)
	}
	respX, _ := moveResp.GetShort(3)
	respY, _ := moveResp.GetShort(4)
	if respX != 42 || respY != 40 {
		t.Fatalf("移动后坐标不符合预期: (%d, %d)", respX, respY)
	}

	// 客户端向障碍物方向撞击（长安城边界阻挡），服务端安全忽略不推进坐标
	blockedReq := protocol.NewPacket(protocol.OpMovement).
		AddInt(charRec.CharID).
		AddByte(0).
		AddByte(0).
		AddShort(0).
		AddShort(0).
		AddInt(tw_map.ChanganMapID)
	if err := protocol.WriteFrame(clientConn, blockedReq); err != nil {
		t.Fatalf("发送阻挡移动测试失败: %v", err)
	}

	// 模拟客户端重复发送 SubCmd 105（防抖与防循环机制测试）
	dup105 := protocol.NewPacket(protocol.OpCameraAnchor).
		AddInt(0).
		AddInt(charRec.CharID).
		AddShort(42).
		AddShort(40).
		AddShort(0).
		AddInt(0).
		AddShort(105)
	if err := protocol.WriteFrame(clientConn, dup105); err != nil {
		t.Fatalf("发送重复 105 失败: %v", err)
	}

	// 发送探测心跳以确证服务端没有吐出冗余的 1010(137) 或重复开帘包
	hbReq := protocol.NewPacket(protocol.OpHeartbeat).AddInt(123456)
	if err := protocol.WriteFrame(clientConn, hbReq); err != nil {
		t.Fatalf("发送心跳失败: %v", err)
	}

	hbResp, err := protocol.ReadFrame(clientConn)
	if err != nil || hbResp.OpCode != protocol.OpHeartbeat {
		t.Fatalf("预期直接响应心跳 1074（证明无 105 循环回冲包），实际为: %v", hbResp)
	}
	hbEcho, _ := hbResp.GetInt(0)
	if hbEcho != 123456 {
		t.Fatalf("心跳回显数据不一致，实际为: %d", hbEcho)
	}

	_ = clientConn.Close()
	time.Sleep(50 * time.Millisecond)
}
