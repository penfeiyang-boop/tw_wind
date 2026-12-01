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

	if len(scene.Palette) >= 255 {
		t.Errorf("调色板条目数量 %d 超出单字节编码上限（需小于 255）", len(scene.Palette))
	}
	for _, item := range scene.Palette {
		if len(item.Pieces) > 255 {
			t.Errorf("调色板 %d 切片数量 %d 超出单字节上限", item.PaletteIndex, len(item.Pieces))
		}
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

	eastNPCs := []struct {
		id      int32
		name    string
		modelID int32
		x, y    int16
	}{
		{70034, "兑换员", 430104, 43, 9},
		{70026, "装备(无影碧)", 430227, 57, 16},
		{70039, "仓库管理员", 430101, 63, 7},
		{70040, "宠物仓库管理员", 430108, 70, 7},
		{70041, "红娘", 430302, 69, 15},
		{70042, "长安货郎", 430227, 69, 25},
		{70043, "长安行商", 430227, 69, 36},
		{70033, "云游真人", 430207, 69, 63},
	}
	for _, want := range eastNPCs {
		got, exists := scene.GetNPC(want.id)
		if !exists {
			t.Errorf("缺少长安东北区 NPC %d (%s)", want.id, want.name)
			continue
		}
		if got.Name != want.name || got.ModelID != want.modelID || got.X != want.x || got.Y != want.y {
			t.Errorf("NPC %d 属性不符合预期: got=%+v want=%+v", want.id, got, want)
		}
	}
	for _, n := range scene.NPCs {
		if scene.IsObstacle(n.X, n.Y) {
			t.Errorf("NPC %d (%s) 站位 (%d, %d) 不应落在阻挡格上", n.ID, n.Name, n.X, n.Y)
		}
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

	// 东北角红瓦府邸占地 (61..70, 0..2) 不可穿行，门前五排条石庭院 (61..70, 3..7) 与人字石路过道 (64..68, 8..44) 可通行
	for _, cell := range [][2]int16{{61, 2}, {66, 2}, {70, 2}} {
		if !scene.IsObstacle(cell[0], cell[1]) {
			t.Errorf("红瓦府邸占地 (%d, %d) 应当是阻挡的", cell[0], cell[1])
		}
	}
	for _, cell := range [][2]int16{{60, 8}, {61, 3}, {63, 7}, {68, 5}, {70, 7}, {66, 15}, {69, 15}, {66, 48}, {70, 47}, {66, 70}, {69, 63}, {57, 16}} {
		if scene.IsObstacle(cell[0], cell[1]) {
			t.Errorf("东北草坪、府邸庭院、人字石路或东侧预留传送通道 (%d, %d) 应当是可通行的", cell[0], cell[1])
		}
	}

	// 验证落入阻挡区或界外的旧存档坐标（如 (72, 9)）能够自动脱困校正到最近的可通行格
	safeX, safeY := scene.FindNearestWalkable(72, 9)
	if scene.IsObstacle(safeX, safeY) || safeX != 70 || safeY != 9 {
		t.Errorf("界外坐标 (72, 9) 脱困校正异常: got=(%d, %d), want=(70, 9)", safeX, safeY)
	}

	// 东北侧 L 形水池、下侧水渠与东市路边陈设应当阻挡
	for _, cell := range [][2]int16{{46, 8}, {50, 2}, {50, 15}, {56, 19}, {70, 29}, {70, 31}, {70, 33}, {71, 34}} {
		if !scene.IsObstacle(cell[0], cell[1]) {
			t.Errorf("水池或路边陈设 (%d, %d) 应当是阻挡的", cell[0], cell[1])
		}
	}

	// 北侧皇城门楼不可穿行，北门传送阵 (32, 5) 保持畅通
	if !scene.IsObstacle(27, 0) || !scene.IsObstacle(39, 1) || !scene.IsObstacle(44, 2) || scene.IsObstacle(32, 5) {
		t.Errorf("皇城门楼阻挡或北门传送阵通行状态异常")
	}
}

// TestChanganMapClientAnchorAndViewportBounds 验证客户端底角 Y 基准对齐 (-10, -10) 与 (60, 8) 视口不裁剪东北府邸
func TestChanganMapClientAnchorAndViewportBounds(t *testing.T) {
	scene := tw_map.NewChanganCityMap()
	zipC, _ := tw_map.GenerateSyntheticMapAssets(scene)
	// STORE ZIP 头部为 30 + len("map.c") = 35 字节，紧接 4 字节 map.c 头和首个单瓦片条目（5 字节头 + 2 字节图号 + OffsetX + OffsetY）
	const firstSingleOffsetX = 35 + 4 + 5 + 2
	if len(zipC) <= firstSingleOffsetX+1 {
		t.Fatalf("生成的 map.c 数据长度异常: %d", len(zipC))
	}
	if zipC[firstSingleOffsetX] != 0xF6 || zipC[firstSingleOffsetX+1] != 0xF6 {
		t.Errorf("单瓦片默认偏移未对齐客户端底角 (-10, -10): got=(0x%02X, 0x%02X)", zipC[firstSingleOffsetX], zipC[firstSingleOffsetX+1])
	}

	// 在 240x320 视口下玩家位于 (60, 8) 时，东北角府邸三处建筑锚点必须全部满足 n4 < 260 以免被 aa.java 剔除
	foundHouse := 0
	for y := int16(1); y <= 4; y++ {
		for x := int16(61); x <= 71; x++ {
			pidx := scene.TerrainMatrix[y][x]
			if pidx < 0 || int(pidx) >= len(scene.Palette) {
				continue
			}
			if scene.Palette[pidx].LayerType == 1 {
				foundHouse++
				n4 := 10*(int(x)-int(y)) - 10*(60-8) + 120
				if n4 >= 260 {
					t.Errorf("东北府邸锚点 (%d, %d) 在 (60, 8) 视口处 n4=%d >= 260，会触发客户端右边界裁剪消失", x, y, n4)
				}
			}
		}
	}
	if foundHouse != 3 {
		t.Errorf("期望东北府邸由三处建筑锚点组成，实际检测到 %d 个", foundHouse)
	}
}


