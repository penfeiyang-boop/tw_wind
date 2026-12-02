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

	// 三座拱桥桥面中央应当是畅通可通行的
	for _, cell := range [][2]int16{{24, 20}, {34, 20}, {44, 22}} {
		if scene.IsObstacle(cell[0], cell[1]) {
			t.Errorf("拱桥桥面 (%d, %d) 应当是可通行的", cell[0], cell[1])
		}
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

	// 验证三座五格宽拱桥所有可通行格均已独立承载桥面切片、正确编码高程且切片偏移位于 aa.java 脏条带安全范围内
	for _, xRange := range [][2]int16{{22, 26}, {32, 36}, {42, 46}} {
		for y := int16(16); y <= 28; y++ {
			for x := xRange[0]; x <= xRange[1]; x++ {
				if scene.IsObstacle(x, y) {
					t.Errorf("拱桥可通行格 (%d, %d) 不应设为阻挡", x, y)
				}
				pidx := scene.TerrainMatrix[y][x]
				if pidx < 0 || int(pidx) >= len(scene.Palette) {
					t.Fatalf("拱桥坐标 (%d, %d) 缺少有效调色板索引", x, y)
				}
				item := scene.Palette[pidx]
				if (item.LayerType & 2) == 0 {
					t.Errorf("拱桥格 (%d, %d) LayerType=%d 未置位地表渲染标记位", x, y, item.LayerType)
				}
				elev := (item.LayerType >> 2) & 0x3F
				if elev <= 0 {
					t.Errorf("拱桥格 (%d, %d) 未编码桥面高程 (LayerType=%d)", x, y, item.LayerType)
				}
				if len(item.Pieces) < 2 {
					t.Errorf("拱桥格 (%d, %d) 未独立承载桥面切片，卷轴重绘时会被局部剔除", x, y)
				}
				for _, p := range item.Pieces {
					if p.OffsetX < -25 || p.OffsetX > 25 {
						t.Errorf("拱桥格 (%d, %d) 切片横向偏移 %d 超出卷轴安全范围", x, y, p.OffsetX)
					}
					if int(p.OffsetY) < -(20 + int(elev)) {
						t.Errorf("拱桥格 (%d, %d) 切片纵向偏移 %d 超出高程脏条带上限 -%d", x, y, p.OffsetY, 20+int(elev))
					}
				}
			}
		}
		// 临桥护栏所在水面格必须保持阻挡，且地表层护栏切片纵向偏移不得超出高程裁剪上限
		for _, fx := range [2]int16{xRange[0] - 1, xRange[1] + 1} {
			for y := int16(18); y <= 26; y++ {
				if !scene.IsObstacle(fx, y) {
					t.Errorf("临桥护栏水面格 (%d, %d) 应当保持阻挡", fx, y)
				}
				pidx := scene.TerrainMatrix[y][fx]
				if pidx < 0 || int(pidx) >= len(scene.Palette) {
					t.Fatalf("临桥护栏格 (%d, %d) 缺少有效调色板索引", fx, y)
				}
				item := scene.Palette[pidx]
				if (item.LayerType & 2) != 0 {
					elev := (item.LayerType >> 2) & 0x3F
					for _, p := range item.Pieces {
						if int(p.OffsetY) < -(20 + int(elev)) {
							t.Errorf("临桥护栏格 (%d, %d) 切片纵向偏移 %d 超出高程脏条带上限 -%d", fx, y, p.OffsetY, 20+int(elev))
						}
					}
				}
			}
		}
	}
	// 运河岸沿必须处于地表层（而非纵深层 1），防止岸沿黄砖遮挡相邻拱桥护栏
	for _, bank := range [][2]int16{{21, 17}, {31, 17}, {41, 17}, {27, 17}, {37, 17}, {47, 17}} {
		pidx := scene.TerrainMatrix[bank[1]][bank[0]]
		if pidx < 0 || int(pidx) >= len(scene.Palette) {
			t.Fatalf("运河岸沿 (%d, %d) 缺少有效调色板索引", bank[0], bank[1])
		}
		if scene.Palette[pidx].LayerType == 1 {
			t.Errorf("运河岸沿 (%d, %d) 不应使用纵深层 1，否则会覆盖邻接拱桥护栏", bank[0], bank[1])
		}
	}
}

// TestChanganMapWestAndSouthwestLayout 验证城西与西南区域的道路、城门、建筑阻挡、卷轴安全及视口裁剪边界
func TestChanganMapWestAndSouthwestLayout(t *testing.T) {
	scene := tw_map.NewChanganCityMap()

	// 客户端 aa.java 使用有符号 byte 读取地表网格索引，调色板总量须严格小于 128
	if len(scene.Palette) >= 128 {
		t.Errorf("调色板条目数量 %d 超出客户端有符号字节索引上限（需小于 128）", len(scene.Palette))
	}

	// 验证西市与西南人字石路、西门广场通道、南门通道、西北沙地与西南草坪过道保持畅通
	walkableCells := [][2]int16{
		{3, 10}, {3, 30}, {3, 42}, {1, 43}, {1, 47}, {3, 48}, {10, 48}, {12, 46}, {21, 48},
		{3, 55}, {3, 70}, {15, 70}, {25, 70}, {26, 76}, {32, 76}, {40, 76},
		{12, 33}, {13, 34}, {7, 51}, {7, 53}, {10, 56}, {18, 60}, {20, 65},
	}
	for _, cell := range walkableCells {
		if scene.IsObstacle(cell[0], cell[1]) {
			t.Errorf("城西或西南通行格 (%d, %d) 不应设为阻挡", cell[0], cell[1])
		}
	}

	// 验证西门与南门门楼紧邻的城内通道完整可通行
	for y := int16(41); y <= 52; y++ {
		if scene.IsObstacle(1, y) {
			t.Errorf("西门内侧通道 (1, %d) 应当保持可通行", y)
		}
	}
	for x := int16(26); x <= 40; x++ {
		if scene.IsObstacle(x, 76) {
			t.Errorf("南门内侧通道 (%d, 76) 应当保持可通行", x)
		}
	}

	// 验证西门、南门、西北阁楼、西南红瓦民居、树林、灯杆、西盘龙及集市陈设严格阻挡
	blockedCells := [][2]int16{
		{0, 21}, {0, 25}, {0, 27}, {0, 33}, {0, 44}, {0, 48}, {0, 51}, {0, 58},
		{27, 77}, {34, 77}, {38, 77},
		{5, 44}, {5, 49}, {11, 61}, {12, 61}, {11, 62}, {12, 62}, {25, 60},
		{10, 31}, {12, 30}, {13, 29}, {14, 30}, {16, 63}, {16, 75},
	}
	for _, cell := range blockedCells {
		if !scene.IsObstacle(cell[0], cell[1]) {
			t.Errorf("城西或西南建筑、门楼与景物占地 (%d, %d) 应当设为阻挡", cell[0], cell[1])
		}
	}

	// 验证西界地表裙边（x=0 的地表层格）已配置高程与横向宽度以防卷轴裁剪，且非桥梁西区可通行格高程均为零
	for y := int16(0); y <= 77; y++ {
		pidx := scene.TerrainMatrix[y][0]
		if pidx < 0 || int(pidx) >= len(scene.Palette) {
			t.Fatalf("城西边界 (0, %d) 缺少有效调色板索引", y)
		}
		item := scene.Palette[pidx]
		if (item.LayerType & 2) != 0 {
			elev := (item.LayerType >> 2) & 0x3F
			if elev < 16 || item.GridWidth < 4 {
				t.Errorf("城西裙边 (0, %d) 高程或宽度不足，卷轴重绘可能被裁剪: LayerType=%d, GridWidth=%d", y, item.LayerType, item.GridWidth)
			}
			for _, p := range item.Pieces {
				if int(p.OffsetY) < -(20 + int(elev)) {
					t.Errorf("城西裙边 (0, %d) 切片纵向偏移 %d 超出高程脏条带上限 -%d", y, p.OffsetY, 20+int(elev))
				}
			}
		}
	}
	for y := int16(0); y < scene.GridHeight; y++ {
		for x := int16(0); x <= 25; x++ {
			if scene.IsObstacle(x, y) || (x >= 22 && x <= 26 && y >= 16 && y <= 28) {
				continue
			}
			pidx := scene.TerrainMatrix[y][x]
			if pidx < 0 || int(pidx) >= len(scene.Palette) {
				continue
			}
			item := scene.Palette[pidx]
			if (item.LayerType&2) != 0 && ((item.LayerType>>2)&0x3F) != 0 {
				t.Errorf("西区非桥梁可通行格 (%d, %d) 不应编码非零高程: LayerType=%d", x, y, item.LayerType)
			}
		}
	}

	// 验证西南紫色与橙色逐格花坛保持地表层可通行且切片偏移处于卷轴安全范围内
	for _, bed := range [][4]int16{{12, 57, 14, 58}, {22, 62, 23, 63}} {
		for y := bed[1]; y <= bed[3]; y++ {
			for x := bed[0]; x <= bed[2]; x++ {
				if scene.IsObstacle(x, y) {
					t.Errorf("西南花坛格 (%d, %d) 应当保持可通行", x, y)
				}
				pidx := scene.TerrainMatrix[y][x]
				if pidx < 0 || int(pidx) >= len(scene.Palette) {
					t.Fatalf("西南花坛格 (%d, %d) 缺少有效调色板索引", x, y)
				}
				item := scene.Palette[pidx]
				if (item.LayerType & 2) == 0 {
					t.Errorf("西南花坛格 (%d, %d) 应处于地表装饰层而非纵深层: LayerType=%d", x, y, item.LayerType)
				}
				for _, p := range item.Pieces {
					if p.OffsetX < -20 || p.OffsetX > 20 || p.OffsetY < -20 {
						t.Errorf("西南花坛格 (%d, %d) 切片偏移 (%d, %d) 超出脏条带安全边界", x, y, p.OffsetX, p.OffsetY)
					}
				}
			}
		}
	}

	// 验证 240x320 视口下西门、南门及城西建筑锚点均满足 aa.java 纵深层可见边界，避免临界裁剪消失
	viewportChecks := []struct {
		label   string
		cx, cy  int
		anchors [][2]int16
	}{
		{"西门与西南红瓦民居", 3, 48, [][2]int16{{0, 44}, {0, 48}, {0, 51}, {0, 58}}},
		{"西北青瓦阁楼与秋枫向日葵", 6, 26, [][2]int16{{0, 21}, {0, 27}, {0, 33}}},
		{"南门三段金檐门楼", 32, 72, [][2]int16{{27, 77}, {34, 77}, {38, 77}}},
	}
	for _, vc := range viewportChecks {
		for _, a := range vc.anchors {
			pidx := scene.TerrainMatrix[a[1]][a[0]]
			if pidx < 0 || int(pidx) >= len(scene.Palette) || scene.Palette[pidx].LayerType != 1 {
				t.Errorf("%s 锚点 (%d, %d) 未挂载纵深层建筑切片", vc.label, a[0], a[1])
				continue
			}
			n4 := 10*(int(a[0])-int(a[1])) - 10*(vc.cx-vc.cy) + 120
			n5 := 5*(int(a[0])+int(a[1])) - 5*(vc.cx+vc.cy) + 160
			if n4 <= -40 || n4 >= 260 || n5 <= -20 || n5 >= 330 {
				t.Errorf("%s 锚点 (%d, %d) 在视口 (%d, %d) 处屏幕坐标 (%d, %d) 超出 aa.java 纵深层裁剪安全范围", vc.label, a[0], a[1], vc.cx, vc.cy, n4, n5)
			}
		}
	}
}

// TestChanganMapWestAndSouthwestNPCs 验证城西与西南新增 NPC 的坐标、模型、通行状态及全图无重名重位冲突
func TestChanganMapWestAndSouthwestNPCs(t *testing.T) {
	scene := tw_map.NewChanganCityMap()

	westNPCs := []struct {
		id      int32
		name    string
		modelID int32
		x, y    int16
	}{
		{70044, "西市织娘", 430320, 2, 27},
		{70045, "寻芳道长", 430207, 2, 30},
		{70046, "秋枫仙子", 430305, 1, 34},
		{70047, "西街武夫", 430219, 2, 38},
		{70048, "西门守将", 430107, 1, 43},
		{70049, "菜市屠夫", 430206, 14, 34},
		{70050, "赤霄天将", 430113, 18, 55},
		{70051, "金铃侍女", 430314, 30, 50},
		{70052, "算命仙师", 430207, 34, 56},
		{70053, "南门道长", 430207, 41, 68},
		{70054, "西巷游侠", 430231, 4, 54},
		{70055, "西坊掌柜", 430104, 2, 59},
		{70056, "西市司事", 430200, 7, 62},
		{70057, "百戏艺人", 430218, 7, 66},
		{70058, "城南儒生", 430217, 12, 66},
		{70059, "园丁货商", 430227, 16, 64},
		{70060, "青衣剑仙", 430323, 20, 60},
		{70061, "镇龙校尉", 430121, 26, 61},
		{70062, "南市青衣", 430205, 26, 66},
	}

	for _, want := range westNPCs {
		got, exists := scene.GetNPC(want.id)
		if !exists {
			t.Errorf("缺少长安西区或西南区 NPC %d (%s)", want.id, want.name)
			continue
		}
		if got.Name != want.name || got.ModelID != want.modelID || got.X != want.x || got.Y != want.y {
			t.Errorf("NPC %d 属性不符合预期: got=%+v want=%+v", want.id, got, want)
		}
		if scene.IsObstacle(got.X, got.Y) {
			t.Errorf("NPC %d (%s) 站位 (%d, %d) 落入阻挡格", got.ID, got.Name, got.X, got.Y)
		}
		pidx := scene.TerrainMatrix[got.Y][got.X]
		if pidx >= 0 && int(pidx) < len(scene.Palette) && scene.Palette[pidx].LayerType == 1 {
			t.Errorf("NPC %d (%s) 不应站在纵深层建筑锚点 (%d, %d) 上", got.ID, got.Name, got.X, got.Y)
		}
	}

	seenID := make(map[int32]bool, len(scene.NPCs))
	seenPos := make(map[[2]int16]int32, len(scene.NPCs))
	for _, n := range scene.NPCs {
		if seenID[n.ID] {
			t.Errorf("长安城出现重复 NPC 编号: %d (%s)", n.ID, n.Name)
		}
		seenID[n.ID] = true
		pos := [2]int16{n.X, n.Y}
		if prev, dup := seenPos[pos]; dup {
			t.Errorf("NPC %d (%s) 与 NPC %d 站位重叠于 (%d, %d)", n.ID, n.Name, prev, n.X, n.Y)
		}
		seenPos[pos] = n.ID
	}
}
