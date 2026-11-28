package test

import (
	"net"
	"path/filepath"
	"testing"
	"time"

	"tw_wind/lib/app"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/protocol"
	"tw_wind/lib/storage"
	"tw_wind/lib/user"
)

// setupTestGameEnvironment 初始化测试专用的持久化存储与账号上下文
func setupTestGameEnvironment(t *testing.T) (storage.Store, func()) {
	t.Helper()
	dbDir := t.TempDir()
	dbPath := filepath.Join(dbDir, "test_play.db")

	store, err := storage.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("初始化测试 SQLite 数据库失败: %v", err)
	}

	app.GlobalStore = store
	user.SetDefaultStore(store)

	cleanup := func() {
		user.SetDefaultStore(nil)
		app.GlobalStore = nil
		_ = store.Close()
	}
	return store, cleanup
}

// startTestTCPServer 启动用于单测的临时本地 TCP 游戏监听器
func startTestTCPServer(t *testing.T) (net.Listener, string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("启动测试 TCP 监听器失败: %v", err)
	}

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go app.HandleGameConnection(conn)
		}
	}()

	return listener, listener.Addr().String()
}

// TestPlayGameSessionFullCycle 验证 TCP 握手、门票核验、创角、进大地图、漫游、加点及下线存档全周期
func TestPlayGameSessionFullCycle(t *testing.T) {
	store, cleanup := setupTestGameEnvironment(t)
	defer cleanup()

	listener, addr := startTestTCPServer(t)
	defer listener.Close()

	// 提前在账号体系中签发登录门票凭证
	acc, err := user.DefaultAccounts.AuthenticateOrRegister("tcp_tester", "TestPass123")
	if err != nil {
		t.Fatalf("账号认证失败: %v", err)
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

	// 发送首包 2 字节握手
	if _, err := clientConn.Write([]byte{0x00, 0x01}); err != nil {
		t.Fatalf("发送握手帧失败: %v", err)
	}

	// 发送凭证校验包（OpCode 1052）
	authPkt := protocol.NewPacket(protocol.OpLoginGateway)
	authPkt.AddInt(int32(acc.AccountID))
	authPkt.AddInt(ticket)
	if err := protocol.WriteFrame(clientConn, authPkt); err != nil {
		t.Fatalf("发送凭证包失败: %v", err)
	}

	// 初始账号无角色，服务端应推送创角引导面板包（OpCode 1082）
	guidePkt, err := protocol.ReadFrame(clientConn)
	if err != nil {
		t.Fatalf("读取首包失败: %v", err)
	}
	if guidePkt.OpCode != protocol.OpOpenCreationUI {
		t.Fatalf("期望收到创角引导 1082，实际收到: %d", guidePkt.OpCode)
	}
	nameInGuide, _ := guidePkt.GetString(0)
	if nameInGuide != "tcp_tester" {
		t.Fatalf("引导包中的用户名不符合预期: %s", nameInGuide)
	}

	// 客户端提交创建新角色请求（OpCode 1001）
	createPkt := protocol.NewPacket(protocol.OpCreateCharacter)
	createPkt.AddString("青莲剑仙")
	createPkt.AddInt(1001)
	createPkt.AddShort(41)
	createPkt.AddByte(1)
	createPkt.AddInt(0)
	createPkt.AddInt(0)
	createPkt.AddInt(0)
	createPkt.AddByte(0)
	if err := protocol.WriteFrame(clientConn, createPkt); err != nil {
		t.Fatalf("发送创角数据包失败: %v", err)
	}

	// 服务端依次推送创角系统公告（1044）与角色列表（1080）
	noticePkt, err := protocol.ReadFrame(clientConn)
	if err != nil {
		t.Fatalf("读取创角提示失败: %v", err)
	}
	if noticePkt.OpCode != protocol.OpSystemNotice {
		t.Fatalf("期望收到系统公告 1044，实际收到: %d", noticePkt.OpCode)
	}

	listPkt, err := protocol.ReadFrame(clientConn)
	if err != nil {
		t.Fatalf("读取角色列表失败: %v", err)
	}
	if listPkt.OpCode != protocol.OpCharacterList {
		t.Fatalf("期望收到角色列表 1080，实际收到: %d", listPkt.OpCode)
	}
	count, _ := listPkt.GetByte(0)
	if count != 1 {
		t.Fatalf("期望角色列表数量为 1，实际为: %d", count)
	}
	charID, ok := listPkt.GetInt(1)
	if !ok || charID <= 0 {
		t.Fatalf("角色编号异常: %d", charID)
	}
	charName, _ := listPkt.GetString(6)
	if charName != "青莲剑仙" {
		t.Fatalf("角色名称不符合预期: %s", charName)
	}

	// 选定角色正式进入游戏世界（OpCode 1081）
	selectPkt := protocol.NewPacket(protocol.OpSelectCharacter)
	selectPkt.AddInt(charID)
	if err := protocol.WriteFrame(clientConn, selectPkt); err != nil {
		t.Fatalf("发送选角包失败: %v", err)
	}

	// 进世界服务端按序下发地图场景（1110）、基础属性底包（1006）及站位同步（1005）
	mapPkt, err := protocol.ReadFrame(clientConn)
	if err != nil {
		t.Fatalf("读取地图信息失败: %v", err)
	}
	if mapPkt.OpCode != protocol.OpMapInfo {
		t.Fatalf("期望收到地图信息 1110，实际收到: %d", mapPkt.OpCode)
	}
	mapID, _ := mapPkt.GetInt(0)
	if mapID != tw_map.ChanganMapID {
		t.Fatalf("期望默认进入长安城 (2)，实际为: %d", mapID)
	}

	basePkt, err := protocol.ReadFrame(clientConn)
	if err != nil {
		t.Fatalf("读取基础属性失败: %v", err)
	}
	if basePkt.OpCode != protocol.OpPlayerBaseData {
		t.Fatalf("期望收到基础属性 1006，实际收到: %d", basePkt.OpCode)
	}
	subCmd, _ := basePkt.GetByte(0)
	if subCmd != 2 {
		t.Fatalf("期望基础属性子命令为 2，实际为: %d", subCmd)
	}

	var receivedNPCs bool
	var receivedAppearance bool
	var initMovePkt *protocol.Packet

	for {
		frame, err := protocol.ReadFrame(clientConn)
		if err != nil {
			t.Fatalf("读取进世界数据包异常: %v", err)
		}
		switch frame.OpCode {
		case protocol.OpNPCData:
			receivedNPCs = true
		case protocol.OpAppearance:
			receivedAppearance = true
		case protocol.OpMovement:
			initMovePkt = frame
		}
		if initMovePkt != nil {
			break
		}
	}
	if !receivedNPCs || !receivedAppearance {
		t.Fatalf("进世界未收到 NPC 数据(2030)或角色外观数据(1603): npc=%v, appearance=%v", receivedNPCs, receivedAppearance)
	}

	// 角色大地图行走漫游（OpCode 1005）
	moveReq := protocol.NewPacket(protocol.OpMovement)
	moveReq.AddInt(charID)
	moveReq.AddByte(0)
	moveReq.AddByte(0)
	moveReq.AddShort(25)
	moveReq.AddShort(10)
	moveReq.AddInt(tw_map.ChanganMapID)
	if err := protocol.WriteFrame(clientConn, moveReq); err != nil {
		t.Fatalf("发送行走请求失败: %v", err)
	}

	moveResp, err := protocol.ReadFrame(clientConn)
	if err != nil {
		t.Fatalf("读取行走同步失败: %v", err)
	}
	if moveResp.OpCode != protocol.OpMovement {
		t.Fatalf("期望收到行走广播 1005，实际收到: %d", moveResp.OpCode)
	}
	targetX, _ := moveResp.GetShort(3)
	targetY, _ := moveResp.GetShort(4)
	if targetX != 25 || targetY != 10 {
		t.Fatalf("移动目标坐标不符，期望 (25, 10)，实际 (%d, %d)", targetX, targetY)
	}

	// 心跳保活探测（OpCode 1074）
	hbReq := protocol.NewPacket(protocol.OpHeartbeat)
	hbReq.AddInt(888999)
	if err := protocol.WriteFrame(clientConn, hbReq); err != nil {
		t.Fatalf("发送心跳失败: %v", err)
	}
	hbResp, err := protocol.ReadFrame(clientConn)
	if err != nil {
		t.Fatalf("读取心跳响应失败: %v", err)
	}
	if hbResp.OpCode != protocol.OpHeartbeat {
		t.Fatalf("期望收到心跳 1074，实际收到: %d", hbResp.OpCode)
	}
	hbVal, _ := hbResp.GetInt(0)
	if hbVal != 888999 {
		t.Fatalf("心跳回显数据不一致: %d", hbVal)
	}

	// 自由潜能点分配（OpCode 1128）
	allocReq := protocol.NewPacket(protocol.OpAllocatePoints)
	allocReq.AddByte(0)
	allocReq.AddShort(1)
	allocReq.AddShort(1)
	allocReq.AddShort(1)
	allocReq.AddShort(1)
	allocReq.AddShort(1)
	if err := protocol.WriteFrame(clientConn, allocReq); err != nil {
		t.Fatalf("发送加点请求失败: %v", err)
	}

	allocNotice, err := protocol.ReadFrame(clientConn)
	if err != nil {
		t.Fatalf("读取加点通知失败: %v", err)
	}
	if allocNotice.OpCode != protocol.OpSystemNotice {
		t.Fatalf("期望收到加点公告 1044，实际收到: %d", allocNotice.OpCode)
	}

	allocBase, err := protocol.ReadFrame(clientConn)
	if err != nil {
		t.Fatalf("读取加点后属性底包失败: %v", err)
	}
	if allocBase.OpCode != protocol.OpPlayerBaseData {
		t.Fatalf("期望收到加点后属性刷新 1006，实际收到: %d", allocBase.OpCode)
	}
	allocSubCmd, _ := allocBase.GetByte(0)
	if allocSubCmd != 1 {
		t.Fatalf("期望收到加点后属性面板 1006 SubCmd 1，实际收到: %d", allocSubCmd)
	}

	allocUI, err := protocol.ReadFrame(clientConn)
	if err != nil {
		t.Fatalf("读取加点后 UI 注入包失败: %v", err)
	}
	if allocUI.OpCode != protocol.OpUITextInjector {
		t.Fatalf("期望收到 UI 动态注入包 2500，实际收到: %d", allocUI.OpCode)
	}

	// 客户端断开连接，触发自动下线持久化
	_ = clientConn.Close()
	time.Sleep(150 * time.Millisecond)

	savedRec, err := store.GetCharacter(charID)
	if err != nil {
		t.Fatalf("下线后从数据库检索角色记录失败: %v", err)
	}
	savedPlayer, err := app.NewPlayerFromRecord(savedRec)
	if err != nil {
		t.Fatalf("还原角色实体失败: %v", err)
	}
	if savedPlayer.Build.BuildOne.Strength != 1 || savedPlayer.Build.BuildOne.UnassignedPoints != 0 {
		t.Fatalf("下线持久化属性不正确: %+v", savedPlayer.Build.BuildOne)
	}
	if savedRec.X != 25 || savedRec.Y != 10 {
		t.Fatalf("下线持久化坐标不正确: (%d, %d)", savedRec.X, savedRec.Y)
	}
}

// TestPlayObstacleCollision 验证大地图阻挡碰撞校验，不可向障碍硬岩迈进
func TestPlayObstacleCollision(t *testing.T) {
	_, cleanup := setupTestGameEnvironment(t)
	defer cleanup()

	listener, addr := startTestTCPServer(t)
	defer listener.Close()

	acc, _ := user.DefaultAccounts.AuthenticateOrRegister("walker_hero", "WalkPass123")
	ticket, _ := user.DefaultAccounts.IssueTicket(acc.AccountID, acc.Username)

	clientConn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("连接测试服务器失败: %v", err)
	}
	defer clientConn.Close()
	_ = clientConn.SetDeadline(time.Now().Add(5 * time.Second))

	_, _ = clientConn.Write([]byte{0x00, 0x01})

	authPkt := protocol.NewPacket(protocol.OpLoginGateway)
	authPkt.AddInt(int32(acc.AccountID))
	authPkt.AddInt(ticket)
	_ = protocol.WriteFrame(clientConn, authPkt)
	_, _ = protocol.ReadFrame(clientConn)

	createPkt := protocol.NewPacket(protocol.OpCreateCharacter)
	createPkt.AddString("踏风行者")
	createPkt.AddInt(1001)
	createPkt.AddShort(41)
	createPkt.AddByte(1)
	_ = protocol.WriteFrame(clientConn, createPkt)
	_, _ = protocol.ReadFrame(clientConn)
	listPkt, _ := protocol.ReadFrame(clientConn)
	charID, _ := listPkt.GetInt(1)

	selectPkt := protocol.NewPacket(protocol.OpSelectCharacter)
	selectPkt.AddInt(charID)
	_ = protocol.WriteFrame(clientConn, selectPkt)

	// 消费进世界初始化数据包直至收到 1005 初始站位
	for {
		frame, err := protocol.ReadFrame(clientConn)
		if err != nil {
			t.Fatalf("消费进世界初始化数据包失败: %v", err)
		}
		if frame.OpCode == protocol.OpMovement {
			break
		}
	}

	// 尝试向全图硬岩阻挡边界 (0, 0) 移动
	obstacleMoveReq := protocol.NewPacket(protocol.OpMovement)
	obstacleMoveReq.AddInt(charID)
	obstacleMoveReq.AddByte(0)
	obstacleMoveReq.AddByte(0)
	obstacleMoveReq.AddShort(0)
	obstacleMoveReq.AddShort(0)
	obstacleMoveReq.AddInt(tw_map.ChanganMapID)
	_ = protocol.WriteFrame(clientConn, obstacleMoveReq)

	// 发送心跳作为序列屏障，验证阻挡未产生移动广播
	barrierHb := protocol.NewPacket(protocol.OpHeartbeat)
	barrierHb.AddInt(777111)
	_ = protocol.WriteFrame(clientConn, barrierHb)

	nextPkt, err := protocol.ReadFrame(clientConn)
	if err != nil {
		t.Fatalf("读取数据包失败: %v", err)
	}
	if nextPkt.OpCode != protocol.OpHeartbeat {
		t.Fatalf("期望越过障碍后首个收包为心跳 1074，实际收到: %d", nextPkt.OpCode)
	}

	_ = clientConn.Close()
	time.Sleep(50 * time.Millisecond)
}

// TestPlayPortalTransition 验证触碰长安城传送门时自动切图并下发新地图元数据
func TestPlayPortalTransition(t *testing.T) {
	_, cleanup := setupTestGameEnvironment(t)
	defer cleanup()

	// 注册目标切图场景（地图编号 3：蜀灵神州）
	shulingScene := tw_map.NewMapScene(3, "蜀灵神州")
	shulingScene.SetMapSize(100, 100)
	app.GlobalMaps.Register(shulingScene)

	listener, addr := startTestTCPServer(t)
	defer listener.Close()

	acc, _ := user.DefaultAccounts.AuthenticateOrRegister("portal_traveler", "TravelPass123")
	ticket, _ := user.DefaultAccounts.IssueTicket(acc.AccountID, acc.Username)

	clientConn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("连接测试服务器失败: %v", err)
	}
	defer clientConn.Close()
	_ = clientConn.SetDeadline(time.Now().Add(5 * time.Second))

	_, _ = clientConn.Write([]byte{0x00, 0x01})

	authPkt := protocol.NewPacket(protocol.OpLoginGateway)
	authPkt.AddInt(int32(acc.AccountID))
	authPkt.AddInt(ticket)
	_ = protocol.WriteFrame(clientConn, authPkt)
	_, _ = protocol.ReadFrame(clientConn)

	createPkt := protocol.NewPacket(protocol.OpCreateCharacter)
	createPkt.AddString("传送行者")
	createPkt.AddInt(1001)
	createPkt.AddShort(41)
	createPkt.AddByte(1)
	_ = protocol.WriteFrame(clientConn, createPkt)
	_, _ = protocol.ReadFrame(clientConn)
	listPkt, _ := protocol.ReadFrame(clientConn)
	charID, _ := listPkt.GetInt(1)

	selectPkt := protocol.NewPacket(protocol.OpSelectCharacter)
	selectPkt.AddInt(charID)
	_ = protocol.WriteFrame(clientConn, selectPkt)

	// 消费进世界初始化数据包直至收到 1005 初始站位
	for {
		frame, err := protocol.ReadFrame(clientConn)
		if err != nil {
			t.Fatalf("消费进世界初始化数据包失败: %v", err)
		}
		if frame.OpCode == protocol.OpMovement {
			break
		}
	}

	// 移动至长安城北门传送阵坐标 (32, 5)
	portalMoveReq := protocol.NewPacket(protocol.OpMovement)
	portalMoveReq.AddInt(charID)
	portalMoveReq.AddByte(0)
	portalMoveReq.AddByte(0)
	portalMoveReq.AddShort(32)
	portalMoveReq.AddShort(5)
	portalMoveReq.AddInt(tw_map.ChanganMapID)
	_ = protocol.WriteFrame(clientConn, portalMoveReq)

	// 触发传送后，服务端应下发新地图信息（1110）与切图后新坐标站位（1005）
	newMapPkt, err := protocol.ReadFrame(clientConn)
	if err != nil {
		t.Fatalf("读取传送后地图信息失败: %v", err)
	}
	if newMapPkt.OpCode != protocol.OpMapInfo {
		t.Fatalf("期望收到新地图 1110，实际收到: %d", newMapPkt.OpCode)
	}
	newMapID, _ := newMapPkt.GetInt(0)
	if newMapID != 3 {
		t.Fatalf("期望切图至蜀灵神州 (3)，实际为: %d", newMapID)
	}

	newMovePkt, err := protocol.ReadFrame(clientConn)
	if err != nil {
		t.Fatalf("读取传送后站位同步失败: %v", err)
	}
	if newMovePkt.OpCode != protocol.OpMovement {
		t.Fatalf("期望收到传送后站位 1005，实际收到: %d", newMovePkt.OpCode)
	}
	pX, _ := newMovePkt.GetShort(3)
	pY, _ := newMovePkt.GetShort(4)
	if pX != 12 || pY != 12 {
		t.Fatalf("传送落点坐标不符合预期: (%d, %d)", pX, pY)
	}

	_ = clientConn.Close()
	time.Sleep(50 * time.Millisecond)
}

// TestPlayInvalidTicketAuthentication 验证伪造或非法凭证连入时服务端安全阻断
func TestPlayInvalidTicketAuthentication(t *testing.T) {
	_, cleanup := setupTestGameEnvironment(t)
	defer cleanup()

	listener, addr := startTestTCPServer(t)
	defer listener.Close()

	clientConn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("连接测试服务器失败: %v", err)
	}
	defer clientConn.Close()
	_ = clientConn.SetDeadline(time.Now().Add(3 * time.Second))

	_, _ = clientConn.Write([]byte{0x00, 0x01})

	// 发送非法门票
	authPkt := protocol.NewPacket(protocol.OpLoginGateway)
	authPkt.AddInt(99999)
	authPkt.AddInt(1234567)
	_ = protocol.WriteFrame(clientConn, authPkt)

	noticePkt, err := protocol.ReadFrame(clientConn)
	if err != nil {
		t.Fatalf("读取拒绝提示失败: %v", err)
	}
	if noticePkt.OpCode != protocol.OpSystemNotice {
		t.Fatalf("期望收到系统警告 1044，实际收到: %d", noticePkt.OpCode)
	}

	// 凭证失效后服务端应主动关闭连接
	_, err = protocol.ReadFrame(clientConn)
	if err == nil {
		t.Fatalf("期望连接被服务端关闭，但仍能读取到数据帧")
	}
}

// TestPlaySectDescriptionAndNativeCreation 验证门派说明查询、原生八字段创角外显映射及选角列表头像装配
func TestPlaySectDescriptionAndNativeCreation(t *testing.T) {
	_, cleanup := setupTestGameEnvironment(t)
	defer cleanup()

	listener, addr := startTestTCPServer(t)
	defer listener.Close()

	acc, _ := user.DefaultAccounts.AuthenticateOrRegister("native_hero", "Pass123456")
	ticket, _ := user.DefaultAccounts.IssueTicket(acc.AccountID, acc.Username)

	clientConn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("连接测试服务器失败: %v", err)
	}
	defer clientConn.Close()
	_ = clientConn.SetDeadline(time.Now().Add(5 * time.Second))

	_, _ = clientConn.Write([]byte{0x00, 0x01})

	authPkt := protocol.NewPacket(protocol.OpLoginGateway)
	authPkt.AddInt(int32(acc.AccountID))
	authPkt.AddInt(ticket)
	_ = protocol.WriteFrame(clientConn, authPkt)
	_, _ = protocol.ReadFrame(clientConn)

	// 测试查询门派介绍（OpCode 1602，查询蜀山门派 4）
	sectQuery := protocol.NewPacket(protocol.OpSectDescription)
	sectQuery.AddByte(1)
	sectQuery.AddInt(4)
	if err := protocol.WriteFrame(clientConn, sectQuery); err != nil {
		t.Fatalf("发送门派查询请求失败: %v", err)
	}

	sectResp, err := protocol.ReadFrame(clientConn)
	if err != nil {
		t.Fatalf("读取门派查询响应失败: %v", err)
	}
	if sectResp.OpCode != protocol.OpSectDescription {
		t.Fatalf("期望收到门派说明 1602，实际收到: %d", sectResp.OpCode)
	}
	desc, _ := sectResp.GetString(2)
	if desc == "" {
		t.Fatalf("门派说明文本不能为空")
	}

	// 测试客户端原生 8 字段创角请求（以羽族女性为例：modelCode=8, sectID=41, avatarID=22）
	createReq := protocol.NewPacket(protocol.OpCreateCharacter)
	createReq.AddString("羽灵仙子")
	createReq.AddInt(8)     // 模型编码 8 -> 羽族女性
	createReq.AddByte(41)   // 门派编号 41
	createReq.AddByte(22)   // 头像编号 22
	createReq.AddInt(0)     // 客户端标记
	createReq.AddInt(40111) // 初始宠物野猪
	createReq.AddString("野猪")
	createReq.AddByte(0) // 槽位 0
	if err := protocol.WriteFrame(clientConn, createReq); err != nil {
		t.Fatalf("发送创角请求失败: %v", err)
	}

	noticePkt, err := protocol.ReadFrame(clientConn)
	if err != nil || noticePkt.OpCode != protocol.OpSystemNotice {
		t.Fatalf("期望收到创角通知，实际收到: %v, err: %v", noticePkt, err)
	}

	listPkt, err := protocol.ReadFrame(clientConn)
	if err != nil || listPkt.OpCode != protocol.OpCharacterList {
		t.Fatalf("期望收到角色列表，实际收到: %v, err: %v", listPkt, err)
	}

	// 校验映射结果：羽族女性应正确解析出 SpriteID=200422, Gender=0, HairID=22
	spriteID, _ := listPkt.GetInt(3)
	gender, _ := listPkt.GetByte(4)
	if spriteID != 200422 || gender != 0 {
		t.Fatalf("外显模型映射异常: SpriteID=%d (期望 200422), Gender=%d (期望 0)", spriteID, gender)
	}

	// 校验扩展字段第 8 项（extra 7，全局第 15 项）的发型头像
	hairID, _ := listPkt.GetInt(15)
	if hairID != 22 {
		t.Fatalf("发型头像字段未正确定位: HairID=%d (期望 22)", hairID)
	}

	// 测试角色删除功能（OpCode 1081 携带动作码 1）
	charID, _ := listPkt.GetInt(1)
	delReq := protocol.NewPacket(protocol.OpSelectCharacter)
	delReq.AddInt(charID)
	delReq.AddByte(1) // 动作码 1 表示删除
	if err := protocol.WriteFrame(clientConn, delReq); err != nil {
		t.Fatalf("发送删除角色请求失败: %v", err)
	}

	delNotice, err := protocol.ReadFrame(clientConn)
	if err != nil || delNotice.OpCode != protocol.OpSystemNotice {
		t.Fatalf("期望收到删除提示，实际收到: %v, err: %v", delNotice, err)
	}

	emptyListPkt, err := protocol.ReadFrame(clientConn)
	if err != nil || emptyListPkt.OpCode != protocol.OpOpenCreationUI {
		t.Fatalf("全部角色删除后期望回到创角引导 1082，实际收到: %v, err: %v", emptyListPkt, err)
	}

	_ = clientConn.Close()
	time.Sleep(50 * time.Millisecond)
}

// TestPlayerBaseDataAvatarPortraitMapping 验证全种族性别头像编号推导与登录基础信息包的头像、门派槽位下发
func TestPlayerBaseDataAvatarPortraitMapping(t *testing.T) {
	portraitCases := []struct {
		name       string
		spriteID   int32
		raceCode   int8
		gender     int8
		wantAvatar int16
	}{
		{name: "人族男性模型", spriteID: 100411, raceCode: app.RaceHuman, gender: 1, wantAvatar: 11},
		{name: "羽族男性模型", spriteID: 100412, raceCode: app.RaceFeather, gender: 1, wantAvatar: 12},
		{name: "海族男性模型", spriteID: 100413, raceCode: app.RaceSea, gender: 1, wantAvatar: 13},
		{name: "妖族男性模型", spriteID: 100414, raceCode: app.RaceDemon, gender: 1, wantAvatar: 14},
		{name: "人族女性模型", spriteID: 200421, raceCode: app.RaceHuman, gender: 0, wantAvatar: 21},
		{name: "羽族女性模型", spriteID: 200422, raceCode: app.RaceFeather, gender: 0, wantAvatar: 22},
		{name: "海族女性模型", spriteID: 200423, raceCode: app.RaceSea, gender: 0, wantAvatar: 23},
		{name: "妖族女性模型", spriteID: 200424, raceCode: app.RaceDemon, gender: 0, wantAvatar: 24},
		{name: "人族男性种族兜底", spriteID: 0, raceCode: app.RaceHuman, gender: 1, wantAvatar: 11},
		{name: "羽族男性种族兜底", spriteID: 0, raceCode: app.RaceFeather, gender: 1, wantAvatar: 12},
		{name: "海族男性种族兜底", spriteID: 0, raceCode: app.RaceSea, gender: 1, wantAvatar: 13},
		{name: "妖族男性种族兜底", spriteID: 0, raceCode: app.RaceDemon, gender: 1, wantAvatar: 14},
		{name: "人族女性种族兜底", spriteID: 0, raceCode: app.RaceHuman, gender: 0, wantAvatar: 21},
		{name: "羽族女性种族兜底", spriteID: 0, raceCode: app.RaceFeather, gender: 0, wantAvatar: 22},
		{name: "海族女性种族兜底", spriteID: 0, raceCode: app.RaceSea, gender: 0, wantAvatar: 23},
		{name: "妖族女性种族兜底", spriteID: 0, raceCode: app.RaceDemon, gender: 0, wantAvatar: 24},
	}

	for _, tc := range portraitCases {
		got := app.ResolvePlayerAvatarID(tc.spriteID, tc.raceCode, tc.gender)
		if got != tc.wantAvatar {
			t.Fatalf("%s 头像编号异常: got=%d, want=%d", tc.name, got, tc.wantAvatar)
		}
	}

	// 验证旧版存档 avatar=0 在从记录还原时会自动补齐头像编号
	p := app.NewPlayer(nil, 1001, 0, 1, "旧档测试", 54, 0, 200422)
	if p.AvatarID != 22 {
		t.Fatalf("NewPlayer 头像初始化异常: got=%d, want=22", p.AvatarID)
	}
	p.AvatarID = 0
	rec, err := p.ToRecord()
	if err != nil {
		t.Fatalf("导出测试角色存档失败: %v", err)
	}
	restored, err := app.NewPlayerFromRecord(rec)
	if err != nil {
		t.Fatalf("从记录还原角色失败: %v", err)
	}
	if restored.AvatarID != 22 {
		t.Fatalf("旧档还原头像补齐失败: got=%d, want=22", restored.AvatarID)
	}

	tcpCases := []struct {
		account    string
		charName   string
		modelCode  int32
		sectID     int8
		avatarByte int8
		wantAvatar int16
		wantSectID int16
	}{
		{
			account:    "portrait_female_feather",
			charName:   "羽族仙女",
			modelCode:  8,
			sectID:     54,
			avatarByte: 22,
			wantAvatar: 22,
			wantSectID: 54,
		},
		{
			account:    "portrait_male_human",
			charName:   "人族剑侠",
			modelCode:  1,
			sectID:     41,
			avatarByte: 11,
			wantAvatar: 11,
			wantSectID: 41,
		},
	}

	_, cleanup := setupTestGameEnvironment(t)
	defer cleanup()

	listener, addr := startTestTCPServer(t)
	defer listener.Close()

	for _, tc := range tcpCases {
		acc, err := user.DefaultAccounts.AuthenticateOrRegister(tc.account, "Pass1234")
		if err != nil {
			t.Fatalf("注册账号 %s 失败: %v", tc.account, err)
		}
		ticket, err := user.DefaultAccounts.IssueTicket(acc.AccountID, acc.Username)
		if err != nil {
			t.Fatalf("签发门票失败: %v", err)
		}

		clientConn, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatalf("连接测试服务器失败: %v", err)
		}
		_ = clientConn.SetDeadline(time.Now().Add(5 * time.Second))

		if _, err := clientConn.Write([]byte{0x00, 0x01}); err != nil {
			_ = clientConn.Close()
			t.Fatalf("发送握手帧失败: %v", err)
		}

		authPkt := protocol.NewPacket(protocol.OpLoginGateway)
		authPkt.AddInt(int32(acc.AccountID))
		authPkt.AddInt(ticket)
		_ = protocol.WriteFrame(clientConn, authPkt)
		_, _ = protocol.ReadFrame(clientConn)

		createReq := protocol.NewPacket(protocol.OpCreateCharacter)
		createReq.AddString(tc.charName)
		createReq.AddInt(tc.modelCode)
		createReq.AddByte(tc.sectID)
		createReq.AddByte(tc.avatarByte)
		createReq.AddInt(0)
		createReq.AddInt(40111)
		createReq.AddString("野猪")
		createReq.AddByte(0)
		if err := protocol.WriteFrame(clientConn, createReq); err != nil {
			_ = clientConn.Close()
			t.Fatalf("发送创角请求失败: %v", err)
		}

		_, _ = protocol.ReadFrame(clientConn)
		listPkt, err := protocol.ReadFrame(clientConn)
		if err != nil || listPkt.OpCode != protocol.OpCharacterList {
			_ = clientConn.Close()
			t.Fatalf("期望收到角色列表，实际收到: %v, err=%v", listPkt, err)
		}
		charID, _ := listPkt.GetInt(1)

		selectPkt := protocol.NewPacket(protocol.OpSelectCharacter)
		selectPkt.AddInt(charID)
		if err := protocol.WriteFrame(clientConn, selectPkt); err != nil {
			_ = clientConn.Close()
			t.Fatalf("发送选角进图请求失败: %v", err)
		}

		var foundBaseData bool
		for {
			frame, err := protocol.ReadFrame(clientConn)
			if err != nil {
				_ = clientConn.Close()
				t.Fatalf("读取登录包失败: %v", err)
			}
			if frame.OpCode == protocol.OpPlayerBaseData {
				subCmd, _ := frame.GetByte(0)
				if subCmd == 2 {
					avatarElem, okAvatar := frame.GetShort(1)
					sectElem, okSect := frame.GetShort(8)
					if !okAvatar || !okSect {
						_ = clientConn.Close()
						t.Fatalf("OpPlayerBaseData(2) 缺少头像或门派字段: %+v", frame.Elements)
					}
					if avatarElem != tc.wantAvatar {
						_ = clientConn.Close()
						t.Fatalf("%s 登录包头像字段错误: got=%d, want=%d", tc.account, avatarElem, tc.wantAvatar)
					}
					if sectElem != tc.wantSectID {
						_ = clientConn.Close()
						t.Fatalf("%s 登录包门派字段错误: got=%d, want=%d", tc.account, sectElem, tc.wantSectID)
					}
					foundBaseData = true
				}
			}
			if frame.OpCode == protocol.OpMovement {
				break
			}
		}

		if !foundBaseData {
			_ = clientConn.Close()
			t.Fatalf("%s 进图流程未收到 OpPlayerBaseData(SubCmd=2)", tc.account)
		}

		_ = clientConn.Close()
		time.Sleep(50 * time.Millisecond)
	}
}
