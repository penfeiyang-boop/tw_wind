package test

import (
	"testing"
	tw_map "tw_wind/lib/map"
)

// TestChanganMapBasicProperties 验证长安城一线基础参数、规格尺寸及出生点通行状态
func TestChanganMapBasicProperties(t *testing.T) {
	scene := tw_map.NewChanganCityMap()

	if scene.MapID != tw_map.ChanganMapID {
		t.Errorf("地图编号不符合预期: 期望 %d, 实际为 %d", tw_map.ChanganMapID, scene.MapID)
	}

	if scene.MapName != "长安城一线" {
		t.Errorf("地图名称不匹配: %s", scene.MapName)
	}

	if scene.GridWidth != 76 || scene.GridHeight != 84 {
		t.Errorf("地图规格尺寸异常: %dx%d", scene.GridWidth, scene.GridHeight)
	}

	if scene.DefaultSpawnX != tw_map.ChanganSpawnX || scene.DefaultSpawnY != tw_map.ChanganSpawnY {
		t.Errorf("出生点坐标异常: (%d, %d)", scene.DefaultSpawnX, scene.DefaultSpawnY)
	}

	if scene.IsObstacle(tw_map.ChanganSpawnX, tw_map.ChanganSpawnY) {
		t.Errorf("出生点 (%d, %d) 应当是可通行的，不能设为阻挡", tw_map.ChanganSpawnX, tw_map.ChanganSpawnY)
	}
}

// TestChanganMapNPCs 验证长安城常驻 NPC 部署、重点模型及坐标精准度
func TestChanganMapNPCs(t *testing.T) {
	scene := tw_map.NewChanganCityMap()

	if len(scene.NPCs) < 20 {
		t.Fatalf("长安城 NPC 数量不足，期望至少 20 位，实际只有 %d 位", len(scene.NPCs))
	}

	arenaMaster, ok := scene.GetNPC(70021)
	if !ok {
		t.Fatalf("未找到擂主 (NPC 70021)")
	}
	if (arenaMaster.Name != "擂主梓豪" && arenaMaster.Name != "擂主盈溪べ风") || arenaMaster.X != 30 || arenaMaster.Y != 10 {
		t.Errorf("擂主属性不符合预期: %+v", arenaMaster)
	}
	if arenaMaster.WeaponClass != 5 || len(arenaMaster.Parts) != 2 {
		t.Errorf("擂主武器与外显分层异常: %+v", arenaMaster)
	}

	portalNPC, ok := scene.GetNPC(70011)
	if !ok || portalNPC.Name != "门派传送" || portalNPC.X != 52 || portalNPC.Y != 56 {
		t.Errorf("门派传送 NPC 配置异常: %+v", portalNPC)
	}

	tutorNPC, ok := scene.GetNPC(70024)
	if !ok || tutorNPC.Name != "升级导师" || tutorNPC.X != 10 || tutorNPC.Y != 48 {
		t.Errorf("升级导师 NPC 配置异常: %+v", tutorNPC)
	}
}

// TestChanganMapPortalsAndFormat 验证长安城北门跳点配置与协议 1617 格式化串
func TestChanganMapPortalsAndFormat(t *testing.T) {
	scene := tw_map.NewChanganCityMap()

	portal, ok := scene.GetPortal(32, 5)
	if !ok {
		t.Fatalf("未在 (32, 5) 坐标点检索到北门传送阵")
	}
	if portal.TargetMapID != 3 || portal.TargetX != 12 || portal.TargetY != 12 {
		t.Errorf("传送目标场景与坐标异常: %+v", portal)
	}

	protoStr := scene.FormatToProtocol1617String()
	if protoStr != "32_5_3_12_12" {
		t.Errorf("协议 1617 传送点输出格式不匹配: %s", protoStr)
	}
}

// TestChanganMapObstaclesAndBridges 验证运河水体阻挡、拱桥桥面同行及边界隔离
func TestChanganMapObstaclesAndBridges(t *testing.T) {
	scene := tw_map.NewChanganCityMap()

	// 运河水面中心 (17, 2) 应当为不可通过阻碍
	if !scene.IsObstacle(17, 2) {
		t.Errorf("运河水面 (17, 2) 应当是阻挡不可通行的")
	}

	// 拱桥桥面中央 (21, 20) 应当是畅通可通行的
	if scene.IsObstacle(21, 20) {
		t.Errorf("拱桥桥面 (21, 20) 应当是可通行的")
	}

	// 可游玩区域外的边界 (72, 80) 应当被严格阻挡
	if !scene.IsObstacle(72, 80) {
		t.Errorf("边界外网格 (72, 80) 应当被阻碍隔离")
	}
}

