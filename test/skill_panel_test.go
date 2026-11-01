package test

import (
	"bytes"
	"net"
	"testing"
	"time"

	"tw_wind/lib/app"
	"tw_wind/lib/protocol"
)

// setupTestGameSession 创建一个测试专用的游戏世界已登录会话
func setupTestGameSession(t *testing.T, sectCode int8) (*app.GameSession, *app.Player, net.Conn, net.Conn) {
	clientConn, serverConn := net.Pipe()

	sectID := int16(sectCode)*10 + 1
	player := app.NewPlayer(serverConn, 1001, 0, 1, "测试剑仙", sectID, 1, 100411)
	player.Build.BuildOne.UnassignedPoints = 20
	player.Exp = 50000

	session := app.NewGameSession(serverConn)
	session.SetPlayerForTest(player)
	session.SetStageForTest(app.StageInWorld)

	return session, player, clientConn, serverConn
}

// readNextFramedPacket 从网络流中读取下一个协议封包
func readNextFramedPacket(t *testing.T, conn net.Conn, timeout time.Duration) *protocol.Packet {
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	pkt, err := protocol.ReadFrame(conn)
	if err != nil {
		t.Fatalf("读取网络帧失败: %v", err)
	}
	return pkt
}

// drainPackets 读取当前连接中所有已缓冲的待收数据包
func drainPackets(conn net.Conn, timeout time.Duration) []*protocol.Packet {
	var packets []*protocol.Packet
	for {
		_ = conn.SetReadDeadline(time.Now().Add(timeout))
		pkt, err := protocol.ReadFrame(conn)
		if err != nil {
			break
		}
		packets = append(packets, pkt)
	}
	return packets
}

func TestStatAllocationNativeAndLegacy(t *testing.T) {
	session, player, clientConn, serverConn := setupTestGameSession(t, app.SectShushan)
	defer clientConn.Close()
	defer serverConn.Close()

	go func() {
		for {
			pkt, err := protocol.ReadFrame(serverConn)
			if err != nil {
				return
			}
			session.Dispatch(pkt)
		}
	}()

	// 原生 7 字段客户端加点封包 [CharID, SpecCode=1, Str=3, Def=2, Vit=1, Intel=0, Agi=0]
	nativeAlloc := protocol.NewPacket(protocol.OpAllocatePoints)
	nativeAlloc.AddInt(player.CharID)
	nativeAlloc.AddShort(1)
	nativeAlloc.AddShort(3)
	nativeAlloc.AddShort(2)
	nativeAlloc.AddShort(1)
	nativeAlloc.AddShort(0)
	nativeAlloc.AddShort(0)

	_ = protocol.WriteFrame(clientConn, nativeAlloc)

	// 接收系统提示与属性面板
	packets := drainPackets(clientConn, 200*time.Millisecond)
	if len(packets) < 2 {
		t.Fatalf("期望收到系统通知与属性面板刷新包，实际收到 %d 个包", len(packets))
	}

	foundNotice := false
	foundAttrPanel := false
	foundChromeInjector := false
	for _, pkt := range packets {
		if pkt.OpCode == protocol.OpSystemNotice {
			foundNotice = true
		}
		if pkt.OpCode == protocol.OpPlayerBaseData {
			foundAttrPanel = true
		}
		if pkt.OpCode == protocol.OpUITextInjector {
			foundChromeInjector = true
		}
	}

	if !foundNotice || !foundAttrPanel || !foundChromeInjector {
		t.Errorf("加点反馈封包缺失: notice=%v, attr=%v, injector=%v", foundNotice, foundAttrPanel, foundChromeInjector)
	}

	if player.Build.BuildOne.Strength != 3 || player.Build.BuildOne.Defense != 2 || player.Build.BuildOne.Vitality != 1 {
		t.Errorf("五维数值未正确叠加: %+v", player.Build.BuildOne)
	}
	if player.Build.BuildOne.UnassignedPoints != 14 {
		t.Errorf("潜能点扣减不符，期望剩余 14，实际: %d", player.Build.BuildOne.UnassignedPoints)
	}

	// 6 字段加点封包 [Spec=0, Str=1, Def=1, Vit=1, Intel=1, Agi=1]
	legacyAlloc := protocol.NewPacket(protocol.OpAllocatePoints)
	legacyAlloc.AddByte(0)
	legacyAlloc.AddShort(1)
	legacyAlloc.AddShort(1)
	legacyAlloc.AddShort(1)
	legacyAlloc.AddShort(1)
	legacyAlloc.AddShort(1)

	_ = protocol.WriteFrame(clientConn, legacyAlloc)

	_ = drainPackets(clientConn, 200*time.Millisecond)
	if player.Build.BuildOne.UnassignedPoints != 9 {
		t.Errorf("二次加点扣减不符，期望剩余 9，实际: %d", player.Build.BuildOne.UnassignedPoints)
	}
}

func TestStatAllocationValidationAndRejection(t *testing.T) {
	session, player, clientConn, serverConn := setupTestGameSession(t, app.SectKunlun)
	defer clientConn.Close()
	defer serverConn.Close()

	go func() {
		for {
			pkt, err := protocol.ReadFrame(serverConn)
			if err != nil {
				return
			}
			session.Dispatch(pkt)
		}
	}()

	player.Build.BuildOne.UnassignedPoints = 5

	// 请求超出剩余点数的超额加点
	overAlloc := protocol.NewPacket(protocol.OpAllocatePoints)
	overAlloc.AddInt(player.CharID)
	overAlloc.AddShort(1)
	overAlloc.AddShort(10)
	overAlloc.AddShort(0)
	overAlloc.AddShort(0)
	overAlloc.AddShort(0)
	overAlloc.AddShort(0)

	_ = protocol.WriteFrame(clientConn, overAlloc)

	packets := drainPackets(clientConn, 200*time.Millisecond)
	if len(packets) == 0 {
		t.Fatal("期望收到潜能点不足警告")
	}

	// 点数未被扣减
	if player.Build.BuildOne.UnassignedPoints != 5 {
		t.Errorf("超额加点被异常放行，剩余点数: %d", player.Build.BuildOne.UnassignedPoints)
	}

	// 角色编号不匹配的假冒加点封包
	spoofAlloc := protocol.NewPacket(protocol.OpAllocatePoints)
	spoofAlloc.AddInt(99999)
	spoofAlloc.AddShort(1)
	spoofAlloc.AddShort(1)
	spoofAlloc.AddShort(0)
	spoofAlloc.AddShort(0)
	spoofAlloc.AddShort(0)
	spoofAlloc.AddShort(0)

	_ = protocol.WriteFrame(clientConn, spoofAlloc)

	_ = drainPackets(clientConn, 200*time.Millisecond)
	if player.Build.BuildOne.UnassignedPoints != 5 {
		t.Errorf("假冒角色加点被异常执行，剩余点数: %d", player.Build.BuildOne.UnassignedPoints)
	}
}

func TestManualLevelUpFullFlow(t *testing.T) {
	session, player, clientConn, serverConn := setupTestGameSession(t, app.SectShushan)
	defer clientConn.Close()
	defer serverConn.Close()

	go func() {
		for {
			pkt, err := protocol.ReadFrame(serverConn)
			if err != nil {
				return
			}
			session.Dispatch(pkt)
		}
	}()

	player.Level = 1
	player.Exp = 50 // 不足 1 升 2 级的经验
	player.Build.BuildOne.UnassignedPoints = 0

	// 发送手动升级指令 [Short 3]
	lvlReq := protocol.NewPacket(protocol.OpManualLevelUp)
	lvlReq.AddShort(3)
	_ = protocol.WriteFrame(clientConn, lvlReq)

	packets := drainPackets(clientConn, 200*time.Millisecond)
	if player.Level != 1 {
		t.Fatalf("经验不足时不应升级，当前等级: %d", player.Level)
	}

	// 充沛经验后再次升级
	player.Exp = 100000
	reqExp := app.ExperienceRequiredForLevel(1)

	_ = protocol.WriteFrame(clientConn, lvlReq)
	packets = drainPackets(clientConn, 200*time.Millisecond)

	if player.Level != 2 {
		t.Fatalf("升级成功后等级应为 2，实际: %d", player.Level)
	}
	if player.Build.BuildOne.UnassignedPoints != 5 {
		t.Fatalf("升级后应赠予 5 点潜能点，实际: %d", player.Build.BuildOne.UnassignedPoints)
	}
	if player.Exp != 100000-reqExp {
		t.Fatalf("升级后经验扣减不符，期望: %d，实际: %d", 100000-reqExp, player.Exp)
	}

	foundLevelUpResult := false
	for _, pkt := range packets {
		if pkt.OpCode == protocol.OpManualLevelUp && len(pkt.Elements) >= 12 {
			foundLevelUpResult = true
			charID, _ := pkt.GetInteger(0)
			if int32(charID) != player.CharID {
				t.Errorf("升级回包角色编号不符: %d", charID)
			}
		}
	}
	if !foundLevelUpResult {
		t.Errorf("未收到原生 1129 升级属性提升弹窗封包")
	}
}

func TestOpenSkillPanelAndChromePackets(t *testing.T) {
	session, _, clientConn, serverConn := setupTestGameSession(t, app.SectKunlun)
	defer clientConn.Close()
	defer serverConn.Close()

	go func() {
		for {
			pkt, err := protocol.ReadFrame(serverConn)
			if err != nil {
				return
			}
			session.Dispatch(pkt)
		}
	}()

	// 触发客户端点击菜单技能 [1103 SubCmd 15]
	openPkt := protocol.NewPacket(protocol.OpSkillPacket)
	openPkt.AddByte(15)
	_ = protocol.WriteFrame(clientConn, openPkt)

	packets := drainPackets(clientConn, 300*time.Millisecond)

	var foundList16, foundCombat14, foundPet0, foundUIAsset, foundOpenForm, foundChrome2500, foundTable2500 bool
	for _, pkt := range packets {
		switch pkt.OpCode {
		case protocol.OpSkillPacket:
			if sub, ok := pkt.GetByte(0); ok {
				if sub == 16 {
					foundList16 = true
					// 验证 13 字段结构
					count, _ := pkt.GetByte(1)
					if count > 0 && len(pkt.Elements) >= 2+int(count)*13 {
						name, _ := pkt.GetString(2)
						if name == "" {
							t.Errorf("技能名称解析为空")
						}
					}
				} else if sub == 14 {
					foundCombat14 = true
				} else if sub == 0 {
					foundPet0 = true
				}
			}
		case protocol.OpMapAssets:
			if sub, ok := pkt.GetByte(0); ok && sub == 44 {
				foundUIAsset = true
				rawZip, _ := pkt.GetBytes(2)
				unzipped := app.UnzipStoredBytes(rawZip)
				if len(unzipped) == 0 {
					t.Errorf("解包 187.ui 资产失败")
				}
			}
		case protocol.OpUIForm:
			if sub, ok := pkt.GetShort(0); ok && sub == 1 {
				if formID, ok := pkt.GetInteger(1); ok && int32(formID) == app.SkillListFormID {
					foundOpenForm = true
				}
			}
		case protocol.OpUITextInjector:
			if widgetID, ok := pkt.GetInteger(1); ok {
				if int32(widgetID) == app.SkillListFormBase {
					foundChrome2500 = true
				} else if int32(widgetID) == app.SkillListTable {
					foundTable2500 = true
				}
			}
		}
	}

	if !foundList16 || !foundCombat14 || !foundPet0 {
		t.Errorf("技能列表封包缺失: 16=%v, 14=%v, 0=%v", foundList16, foundCombat14, foundPet0)
	}
	if !foundUIAsset || !foundOpenForm {
		t.Errorf("Form 187 UI下发或打开封包缺失: asset=%v, open=%v", foundUIAsset, foundOpenForm)
	}
	if !foundChrome2500 || !foundTable2500 {
		t.Errorf("排版文字注入缺失: chrome=%v, table=%v", foundChrome2500, foundTable2500)
	}
}

func TestSkillPanelTabSwitchingAndPagination(t *testing.T) {
	session, _, clientConn, serverConn := setupTestGameSession(t, app.SectKunlun)
	defer clientConn.Close()
	defer serverConn.Close()

	go func() {
		for {
			pkt, err := protocol.ReadFrame(serverConn)
			if err != nil {
				return
			}
			session.Dispatch(pkt)
		}
	}()

	// 先打开技能面板
	openPkt := protocol.NewPacket(protocol.OpSkillPacket)
	openPkt.AddByte(15)
	_ = protocol.WriteFrame(clientConn, openPkt)
	_ = drainPackets(clientConn, 200*time.Millisecond)

	// 点击门修页签 [1608 SubCmd 2 ResourceID 187001]
	tabMenXiu := protocol.NewPacket(protocol.OpUIForm)
	tabMenXiu.AddShort(2)
	tabMenXiu.AddInt(app.SkillTabMenXiu)
	_ = protocol.WriteFrame(clientConn, tabMenXiu)

	packets := drainPackets(clientConn, 200*time.Millisecond)
	foundClose := false
	foundReopen := false
	for _, pkt := range packets {
		if pkt.OpCode == protocol.OpUIForm {
			if sub, ok := pkt.GetShort(0); ok {
				if sub == 5 {
					foundClose = true
				} else if sub == 1 {
					foundReopen = true
				}
			}
		}
	}
	if !foundClose || !foundReopen {
		t.Errorf("切换标签页应重塑表单: close=%v, reopen=%v", foundClose, foundReopen)
	}

	// 点击下一页 [1608 SubCmd 2 ResourceID 187004]
	nextPage := protocol.NewPacket(protocol.OpUIForm)
	nextPage.AddShort(2)
	nextPage.AddInt(app.SkillPageNext)
	_ = protocol.WriteFrame(clientConn, nextPage)

	packets = drainPackets(clientConn, 200*time.Millisecond)
	if len(packets) == 0 {
		t.Fatalf("翻页未下发更新封包")
	}

	// 点击关闭技能界面 [1608 SubCmd 2 ResourceID 187013]
	closePkt := protocol.NewPacket(protocol.OpUIForm)
	closePkt.AddShort(2)
	closePkt.AddInt(app.SkillSoftRight)
	_ = protocol.WriteFrame(clientConn, closePkt)

	packets = drainPackets(clientConn, 200*time.Millisecond)
	foundFinalClose := false
	for _, pkt := range packets {
		if pkt.OpCode == protocol.OpUIForm {
			if sub, ok := pkt.GetShort(0); ok && sub == 5 {
				foundFinalClose = true
			}
		}
	}
	if !foundFinalClose {
		t.Errorf("点击返回未正确发出 1608/5 关闭指令")
	}
}

func TestSkillDetailInspectionAndUpgrade(t *testing.T) {
	session, player, clientConn, serverConn := setupTestGameSession(t, app.SectShushan)
	defer clientConn.Close()
	defer serverConn.Close()

	go func() {
		for {
			pkt, err := protocol.ReadFrame(serverConn)
			if err != nil {
				return
			}
			session.Dispatch(pkt)
		}
	}()

	// 打开技能主面板
	openPkt := protocol.NewPacket(protocol.OpSkillPacket)
	openPkt.AddByte(15)
	_ = protocol.WriteFrame(clientConn, openPkt)
	_ = drainPackets(clientConn, 200*time.Millisecond)

	// 点击第一行技能表格 [1608 SubCmd 2 ResourceID 187005 Extra 20]
	rowClick := protocol.NewPacket(protocol.OpUIForm)
	rowClick.AddShort(2)
	rowClick.AddInt(app.SkillListTable)
	rowClick.AddInt(20)
	_ = protocol.WriteFrame(clientConn, rowClick)

	packets := drainPackets(clientConn, 200*time.Millisecond)
	foundDetailChrome := false
	for _, pkt := range packets {
		if pkt.OpCode == protocol.OpUITextInjector {
			if chromeStr, ok := pkt.GetString(3); ok && (chromeStr == "技能详情_@_@返回" || bytes.Contains([]byte(chromeStr), []byte("技能详情"))) {
				foundDetailChrome = true
			}
		}
	}
	if !foundDetailChrome {
		t.Errorf("进入技能详情界面未收到技能详情文字注入")
	}

	// 点击升一级按钮 [1608 SubCmd 2 ResourceID 187046]
	upgClick := protocol.NewPacket(protocol.OpUIForm)
	upgClick.AddShort(2)
	upgClick.AddInt(app.SkillDetailUpgrade)
	_ = protocol.WriteFrame(clientConn, upgClick)

	_ = drainPackets(clientConn, 200*time.Millisecond)

	// 验证御剑诀等级已升至 2 级
	var yujian *app.LearnedSkill
	for _, sk := range player.Skills.Skills {
		if sk.Name == "御剑诀" {
			yujian = sk
			break
		}
	}
	if yujian == nil || yujian.Level != 2 {
		t.Errorf("升一级未生效，当前技能状态: %+v", yujian)
	}

	// 点击升满级按钮 [1608 SubCmd 2 ResourceID 187047]
	maxClick := protocol.NewPacket(protocol.OpUIForm)
	maxClick.AddShort(2)
	maxClick.AddInt(app.SkillDetailUpgradeMax)
	_ = protocol.WriteFrame(clientConn, maxClick)

	_ = drainPackets(clientConn, 200*time.Millisecond)
	if yujian.Level != 20 {
		t.Errorf("升满级未生效，期望 20 级，实际: %d 级", yujian.Level)
	}
}

func TestSkillAutoCastToggleNativePacket(t *testing.T) {
	session, _, clientConn, serverConn := setupTestGameSession(t, app.SectKunlun)
	defer clientConn.Close()
	defer serverConn.Close()

	go func() {
		for {
			pkt, err := protocol.ReadFrame(serverConn)
			if err != nil {
				return
			}
			session.Dispatch(pkt)
		}
	}()

	// 开启常驻/自动施放招式 [1103 SubCmd 12, ClientID 111081, Enabled 1]
	togglePkt := protocol.NewPacket(protocol.OpSkillPacket)
	togglePkt.AddByte(12)
	togglePkt.AddInt(111081)
	togglePkt.AddByte(1)

	_ = protocol.WriteFrame(clientConn, togglePkt)

	resp := readNextFramedPacket(t, clientConn, 500*time.Millisecond)
	if resp.OpCode != protocol.OpSkillPacket {
		t.Fatalf("期望收到 1103 操作码回包，实际收到: %d", resp.OpCode)
	}
	sub, _ := resp.GetByte(0)
	cID, _ := resp.GetInteger(1)
	en, _ := resp.GetByte(2)

	if sub != 12 || int32(cID) != 111081 || en != 1 {
		t.Errorf("自动招式配置响应不符: sub=%d, id=%d, en=%d", sub, cID, en)
	}
}
