package tw_map

import "tw_wind/lib/npc"

// 长安城一线地图规格与默认降生出生点常量定义
const (
	ChanganMapID  int32 = 2  // 长安城全局地图编号
	ChanganSpawnX int16 = 41 // 默认出生网格坐标 X
	ChanganSpawnY int16 = 40 // 默认出生网格坐标 Y

	changanMapWidth   int16 = 76 // 地图全网格总宽度
	changanMapHeight  int16 = 84 // 地图全网格总高度
	changanPlayableX1 int16 = 71 // 可游玩行动边界最大坐标 X
	changanPlayableY1 int16 = 77 // 可游玩行动边界最大坐标 Y

	changanPlaza       int16 = 471 // 主城中央石板广场地表纹理
	changanGrass       int16 = 474 // 绿化草坪地表纹理
	changanPlotBorder  int16 = 348 // 草坪外沿黄色镶边与运河沿岸压顶砖
	changanHerringbone int16 = 314 // 人字形铺石路面
	changanCurb        int16 = 238 // 人字石路外围镶边马路牙石
	changanStoneStrip  int16 = 238 // 广场条形石道
	changanWater       int16 = 20  // 运河流动水面
	changanWaterRipple int16 = 21  // 运河微波水面
	changanBankFace    int16 = 349 // 运河跌水侧立面金带装饰

	changanBridgeDeck       int16 = 237 // 拱桥青石桥面
	changanBridgeRiser      int16 = 233 // 桥阶梯竖立面
	changanBridgeSideFace   int16 = 235 // 桥身东侧外立面
	changanBridgeArch       int16 = 88  // 水上拱洞洞门
	changanBridgeBalustrade int16 = 80  // 汉白玉桥侧石护栏

	changanStatue       int16 = 301 // 汉白玉武将雕像
	changanPot          int16 = 93  // 雕花花盆
	changanPotFlowers   int16 = 39  // 盆中粉红名花
	changanFlowerOrange int16 = 37  // 橙色小花
	changanFlowerRed    int16 = 38  // 红花绿叶
	changanFlowerWhite  int16 = 40  // 白色灵花
	changanGrassSpecks  int16 = 264 // 草地点缀嫩草斑点
	changanJadeDragon   int16 = 440 // 碧玉盘龙镇物雕像
	changanStoneLion    int16 = 559 // 守门石狮
	changanLanternPole  int16 = 212 // 朱红灯笼立杆
	changanLantern      int16 = 270 // 红色悬挂圆灯笼
	changanSignPole     int16 = 211 // 店铺招牌立杆
	changanHangingSign  int16 = 239 // 垂挂式幌子题匾
	changanGravel       int16 = 216 // 深色碎石小广场
	changanArenaFace    int16 = 351 // 擂台金蓝拱拱立面
	changanArenaTop     int16 = 352 // 擂台青碧琉璃台面
	changanArenaCorner  int16 = 354 // 擂台转角琉璃台面
	changanArenaEdge    int16 = 357 // 擂台边沿琉璃台面
	changanArenaSide    int16 = 355 // 擂台侧翼琉璃台面
	changanGoldUmbrella int16 = 436 // 金黄集市遮阳伞
	changanStallCrate   int16 = 424 // 蔬果木箱货摊
	changanBokChoy      int16 = 102 // 青菜白菜堆
	changanPeppers      int16 = 105 // 悬挂红辣椒串
	changanShrub        int16 = 423 // 观赏景观灌木
	changanBasket       int16 = 413 // 竹制草编篓
	changanPebbles      int16 = 46  // 散落鹅卵石

	changanHallRoof      int16 = 288 // 厅堂红色琉璃瓦坡面
	changanHallRidge     int16 = 245 // 厅堂白色山墙折角屋脊
	changanHallRidgeBeam int16 = 246 // 厅堂白色直段屋脊
	changanHallHorn      int16 = 324 // 屋脊翘角
	changanHallLattice   int16 = 218 // 金色花格窗扇
	changanHallDoor      int16 = 222 // 朱红雕花门扇
	changanHallPlinth    int16 = 256 // 墙基青灰砖
	changanHallGableCap  int16 = 255 // 山墙顶层浅灰砖
	changanHallWallRed   int16 = 258 // 山墙深红砖木墙
	changanHallWallTrim  int16 = 259 // 山墙红白收边墙
	changanPillarBase    int16 = 321 // 立柱石础
	changanPillarShaft   int16 = 309 // 朱红立柱柱身
	changanCourtGrey     int16 = 238 // 庭院灰色条石
	changanPalaceEaveEnd int16 = 441 // 皇城门楼金色飞檐端头
	changanPalaceEaveMid int16 = 442 // 皇城门楼金色屋脊中段
	changanPalacePillar  int16 = 439 // 皇城门楼朱红立柱
	changanGreenTub      int16 = 71  // 集市竹编青菜簸箕
	changanWoodTable     int16 = 99  // 东市路边木案台
	changanWoodBowl      int16 = 391 // 案台陶盆
	changanClothRack     int16 = 390 // 东市蓝布晾架
	changanQuenchTub     int16 = 569 // 铁匠淬火木桶
	changanClayJar       int16 = 210 // 路边陶瓮

	pieceMirror         int8  = 1  // 水平镜像翻转掩码
	changanBridgeNorthY int16 = 16 // 拱桥北端起始 Y 坐标
)

// changanBridgeProfile 拱桥各行桥面像素高度，中间高两端起阶
var changanBridgeProfile = []int16{3, 6, 9, 12, 12, 12, 12, 12, 12, 12, 9, 6, 3}

// changanGrassPlots 草坪绿地分布矩形集合
var changanGrassPlots = [][4]int16{
	{10, 0, 13, 3},
	{6, 4, 14, 28},
	{15, 7, 21, 9},
	{11, 29, 19, 37},
	{21, 34, 24, 35},
	{42, 32, 54, 37},
	{45, 0, 47, 5},
	{53, 0, 60, 9},
	{61, 8, 63, 9},
	{45, 10, 63, 13},
	{54, 14, 63, 37},
	{58, 38, 63, 44},
	{69, 8, 71, 44},
	{69, 51, 71, 72},
	{57, 51, 63, 67},
	{42, 60, 56, 67},
	{49, 57, 56, 59},
	{45, 73, 71, 77},
}

// changanStonePavings 人字形灰砖大道路段矩形集合
var changanStonePavings = [][][4]int16{
	{{0, 0, 5, 28}, {3, 15, 11, 21}},
	{{64, 8, 68, 44}},
	{{64, 51, 68, 72}, {52, 63, 56, 67}, {42, 68, 68, 72}},
}

// changanCanals 穿城而过的各段运河与水体矩形集合
var changanCanals = [][4]int16{
	{16, 0, 17, 5},
	{18, 3, 21, 5},
	{17, 12, 22, 13},
	{17, 14, 18, 17},
	{17, 18, 52, 26},
	{30, 12, 33, 14},
	{45, 7, 51, 9},
	{49, 1, 51, 9},
	{47, 14, 53, 16},
}

// changanBridges 跨越主运河的三座大型拱桥跨度范围
var changanBridges = [][2]int16{{19, 24}, {30, 35}, {42, 46}}

var changanGravelSquare = [4]int16{53, 64, 55, 66}
var changanArena = [4]int16{31, 11, 3, 3}
var changanNorthApron = [4]int16{20, -3, 43, -1}

// changanPalaceWing 描述北侧皇城门楼的一段金檐殿宇
type changanPalaceWing struct {
	x, y, span, liftY int16
	withPillars       bool
}

// changanPalaceWings 长安城北门中殿与左右金檐配殿配置
var changanPalaceWings = []changanPalaceWing{
	{x: 27, y: 0, span: 5, liftY: 0, withPillars: false},
	{x: 39, y: 1, span: 8, liftY: 16, withPillars: false},
	{x: 44, y: 2, span: 5, liftY: 0, withPillars: true},
}

// changanEastHouseAnchors 东北角完整九开间红瓦府邸三段防裁剪锚点坐标（全部位于正坐标 y=2 且满足 (60,8) 视口不裁剪）
var changanEastHouseAnchors = [3][2]int16{{63, 2}, {66, 2}, {67, 2}}

// changanHouseCourt 东北角府邸门前五排黄灰相间条石庭院
var changanHouseCourt = [4]int16{61, 3, 71, 7}

type changanFlowerBed struct {
	patch, bed [4]int16
	perSide    int16
	flowers    []int16
}

func (b changanFlowerBed) pieces() []SpritePiece {
	ax, ay := b.patch[2], b.patch[3]
	pieces := flatTilePieces(b.patch[0]-ax, b.patch[1]-ay, 0, 0, changanPlotBorder)
	pieces = append(pieces, flatTilePieces(b.bed[0]-ax, b.bed[1]-ay, b.bed[2]-ax, b.bed[3]-ay, changanGrass)...)
	return append(pieces, flowerPieces(b.bed[0]-ax, b.bed[1]-ay, b.bed[2]-ax, b.bed[3]-ay, b.perSide, b.flowers...)...)
}

var changanFlowerBeds = []changanFlowerBed{
	{patch: [4]int16{52, 56, 55, 59}, bed: [4]int16{53, 57, 54, 58}, perSide: 2, flowers: []int16{changanPotFlowers, changanPotFlowers, changanFlowerRed}},
	{patch: [4]int16{42, 61, 45, 64}, bed: [4]int16{43, 62, 44, 63}, perSide: 1, flowers: []int16{changanFlowerOrange}},
	{patch: [4]int16{44, 33, 47, 36}, bed: [4]int16{45, 34, 46, 35}, perSide: 1, flowers: []int16{changanFlowerRed}},
}

type changanFlowerSpot struct {
	x, y, image int16
}

var changanFlowerSpots = func() []changanFlowerSpot {
	spots := []changanFlowerSpot{
		{46, 61, changanFlowerWhite}, {46, 60, changanFlowerRed},
		{50, 62, changanFlowerOrange}, {51, 63, changanFlowerOrange}, {57, 51, changanFlowerOrange},
		{53, 73, changanFlowerOrange}, {57, 76, changanFlowerOrange}, {70, 52, changanFlowerOrange}, {70, 53, changanFlowerOrange},
		{65, 76, changanFlowerWhite}, {66, 76, changanFlowerWhite}, {67, 75, changanFlowerWhite},
		{21, 34, changanFlowerRed}, {22, 34, changanFlowerRed}, {22, 35, changanFlowerRed},
		{18, 37, changanFlowerOrange}, {19, 36, changanFlowerOrange}, {18, 29, changanFlowerOrange},
		{13, 28, changanFlowerOrange}, {14, 27, changanFlowerOrange},
		{55, 31, changanPotFlowers}, {55, 30, changanFlowerOrange}, {56, 31, changanFlowerOrange}, {52, 35, changanFlowerOrange},
		{70, 8, changanFlowerOrange}, {71, 8, changanFlowerWhite}, {69, 9, changanFlowerWhite}, {70, 9, changanFlowerWhite}, {71, 9, changanFlowerWhite},
		{70, 20, changanFlowerOrange}, {70, 36, changanFlowerWhite}, {71, 36, changanFlowerWhite},
		{68, 73, changanPebbles},
	}
	for _, c := range [][2]int16{
		{45, 66}, {48, 66}, {49, 64}, {49, 65}, {50, 63}, {50, 64}, {51, 64},
		{53, 60}, {54, 60}, {55, 60}, {55, 61}, {56, 60}, {57, 56}, {57, 57}, {58, 55}, {58, 53},
		{49, 74}, {49, 75}, {50, 73}, {50, 74}, {51, 73}, {51, 74}, {52, 74}, {52, 75}, {53, 74}, {55, 74}, {55, 76},
		{57, 67}, {58, 66}, {57, 73}, {61, 75}, {61, 76}, {63, 74}, {64, 75}, {61, 58}, {62, 62}, {69, 58}, {69, 66}, {70, 61}, {70, 62}, {70, 65},
		{12, 34}, {14, 23}, {14, 25}, {14, 26}, {16, 31}, {19, 29}, {19, 30}, {19, 31}, {19, 32}, {23, 35},
		{42, 35}, {42, 37}, {43, 37},
		{49, 36}, {50, 35}, {51, 36}, {53, 37},
		{57, 13}, {58, 12}, {60, 17}, {61, 18}, {61, 24}, {62, 25},
	} {
		spots = append(spots, changanFlowerSpot{c[0], c[1], changanGrassSpecks})
	}
	return spots
}()

type changanSceneryItem struct {
	x, y, footW, footH int16
	pieces             []SpritePiece
}

func changanScenery() []changanSceneryItem {
	return []changanSceneryItem{
		{43, 48, 2, 2, statuePedestalPieces(-2, 4)},
		{24, 48, 2, 2, statuePedestalPieces(10, 9)},
		{22, 2, 2, 2, stoneLionPieces(4, -3, false)},
		{45, 3, 2, 2, stoneLionPieces(0, -2, true)},
		{42, 60, 1, 1, jadeDragonPieces(-3, 0)},
		{63, 51, 1, 1, lanternPolePieces(-9, -1)},
		{62, 44, 1, 1, lanternPolePieces(3, 2)},
		{70, 51, 1, 1, signPolePieces(6, 5)},
		{55, 22, 1, 1, umbrellaStallPieces(5, -12)},
		{56, 19, 1, 1, greenTubPieces(0, 2)},
		{70, 29, 1, 1, clothRackPieces(0, 4)},
		{70, 31, 1, 1, woodTablePieces(0, 4)},
		{70, 33, 1, 1, quenchTubPieces(0, 4)},
		{71, 34, 1, 1, clayJarPieces(-4, 4)},
		{53, 34, 1, 1, shrubPieces(5, -5)},
		{55, 33, 1, 1, basketPieces(2, -8)},
		{71, 74, 1, 1, shrubPieces(-8, -14)},
	}
}

// changanNPCs 从全局 NPC 注册表生成长安城常驻交互 NPC 列表，保持地图层与业务逻辑单一数据源
func changanNPCs() []MapNPC {
	specs := npc.GetMapSpecs(ChanganMapID)
	result := make([]MapNPC, 0, len(specs))
	for _, spec := range specs {
		var parts []NPCAppearancePart
		if len(spec.Parts) > 0 {
			parts = make([]NPCAppearancePart, 0, len(spec.Parts))
			for _, pt := range spec.Parts {
				parts = append(parts, NPCAppearancePart{
					Slot:    pt.Slot,
					ImageID: pt.ImageID,
				})
			}
		}
		result = append(result, MapNPC{
			ID:              spec.ID,
			Name:            spec.Name,
			ModelID:         spec.ModelID,
			X:               spec.X,
			Y:               spec.Y,
			InteractionType: spec.InteractionType,
			WeaponClass:     spec.WeaponClass,
			Parts:           parts,
		})
	}
	return result
}

// NewChanganCityMap 构建完整的长安城一线核心大地图（地图编号 2）
func NewChanganCityMap() *MapScene {
	scene := NewMapScene(ChanganMapID, "长安城一线")
	scene.SetMapSize(changanMapWidth, changanMapHeight)
	scene.SetMapBackground(changanPlaza)
	scene.clearRect(changanPlayableX1+1, 0, changanMapWidth-1, changanMapHeight-1)
	scene.clearRect(0, changanPlayableY1+1, changanMapWidth-1, changanMapHeight-1)

	for _, plot := range changanGrassPlots {
		scene.fillRect(plot[0], plot[1], plot[2], plot[3], changanGrass, false)
	}
	borderPlots(scene, changanPlaza, changanGrass, changanPlotBorder)

	for _, paving := range changanStonePavings {
		placeStonePaving(scene, paving...)
	}
	// 东侧预留出口通道（y=45..50）上下黄边贯通，断开人字石路直通东边界
	scene.fillRect(64, 45, 68, 45, changanPlotBorder, false)
	scene.fillRect(64, 50, 68, 50, changanPlotBorder, false)

	scene.fillRect(25, 0, 25, 15, changanStoneStrip, false)
	scene.fillRect(39, 0, 39, 15, changanStoneStrip, false)

	placeNorthApron(scene, changanNorthApron[0], changanNorthApron[1], changanNorthApron[2], changanNorthApron[3])

	for _, canal := range changanCanals {
		paintCanal(scene, canal[0], canal[1], canal[2], canal[3])
	}
	finishCanalBanks(scene)

	for _, bridge := range changanBridges {
		placeArchedBridge(scene, bridge[0], bridge[1], changanBridgeNorthY)
	}

	scene.fillRect(changanGravelSquare[0], changanGravelSquare[1], changanGravelSquare[2], changanGravelSquare[3], changanGravel, false)

	placeArena(scene, changanArena[0], changanArena[1], changanArena[2], changanArena[3])

	scene.fillRect(61, 0, 70, 2, changanPlotBorder, true)
	scene.clearRect(71, 0, 71, 2)
	for y := changanHouseCourt[1]; y <= changanHouseCourt[3]; y++ {
		image := changanPlotBorder
		if y%2 == 0 {
			image = changanCourtGrey
		}
		scene.fillRect(changanHouseCourt[0], y, changanHouseCourt[2], y, image, false)
	}

	for _, wing := range changanPalaceWings {
		scene.placeSceneryPreservingDecor(wing.x, wing.y, wing.span, 1, palaceGatePieces(wing.span, wing.liftY, wing.withPillars)...)
	}
	houseA1, houseA2, houseA3 := redHallSections()
	scene.placeSceneryPreservingDecorWithDepth(changanEastHouseAnchors[0][0], changanEastHouseAnchors[0][1], 3, 3, 3, houseA1...)
	scene.placeSceneryPreservingDecorWithDepth(changanEastHouseAnchors[1][0], changanEastHouseAnchors[1][1], 3, 3, 3, houseA2...)
	scene.placeSceneryPreservingDecorWithDepth(changanEastHouseAnchors[2][0], changanEastHouseAnchors[2][1], 3, 3, 3, houseA3...)
	scene.setObstacleRect(61, 0, 70, 2, true)

	for _, s := range changanScenery() {
		placeScenery(scene, s.x, s.y, s.footW, s.footH, s.pieces...)
	}

	for _, bed := range changanFlowerBeds {
		placeGroundDecor(scene, bed.patch[2], bed.patch[3], bed.patch[2]-bed.patch[0]+1, bed.patch[3]-bed.patch[1]+1, bed.pieces()...)
	}

	for _, spot := range changanFlowerSpots {
		placeGroundDecor(scene, spot.x, spot.y, 1, 1, flowerPieces(0, 0, 0, 0, 1, spot.image)...)
	}

	// 部署北门传送阵：通往蜀灵神州（地图编号 3）
	scene.SetCoordContent(32, 5, "portal", int32(3), int16(12), int16(12), "长安城北门·蜀灵神州")

	// 设置全图边界硬岩不可通过阻挡
	scene.setObstacleRect(0, 0, changanPlayableX1, 0, true)
	scene.setObstacleRect(0, changanPlayableY1, changanPlayableX1, changanPlayableY1, true)
	scene.setObstacleRect(0, 0, 0, changanPlayableY1, true)
	scene.setObstacleRect(changanPlayableX1, 0, changanPlayableX1, changanPlayableY1, true)

	// 设置降生出生点
	scene.SetCoordContent(ChanganSpawnX, ChanganSpawnY, "spawn")

	// 部署全套长安城交互 NPC
	for _, npc := range changanNPCs() {
		scene.AddNPC(npc)
	}

	return scene
}

func borderPlots(m *MapScene, baseImageID, plotImageID, borderImageID int16) {
	var border [][2]int16
	m.forEachCell(0, 0, m.GridWidth-1, m.GridHeight-1, func(x, y int16) {
		if m.singleImageAt(x, y) == baseImageID && m.hasNeighbour(x, y, func(nx, ny int16) bool {
			return m.singleImageAt(nx, ny) == plotImageID
		}) {
			border = append(border, [2]int16{x, y})
		}
	})
	for _, cell := range border {
		m.fillRect(cell[0], cell[1], cell[0], cell[1], borderImageID, false)
	}
}

func placeStonePaving(m *MapScene, rects ...[4]int16) {
	inside := func(x, y int16) bool {
		for _, r := range rects {
			if x >= r[0] && x <= r[2] && y >= r[1] && y <= r[3] {
				return true
			}
		}
		return false
	}
	for _, r := range rects {
		m.forEachCell(r[0], r[1], r[2], r[3], func(x, y int16) {
			image := changanHerringbone
			if !inside(x-1, y) || !inside(x+1, y) || !inside(x, y-1) || !inside(x, y+1) {
				image = changanCurb
			}
			m.fillRect(x, y, x, y, image, false)
		})
	}
}

func paintCanal(m *MapScene, x0, y0, x1, y1 int16) {
	m.forEachCell(x0, y0, x1, y1, func(x, y int16) {
		image := changanWater
		if (x+2*y)%5 == 0 {
			image = changanWaterRipple
		}
		m.fillRect(x, y, x, y, image, true)
	})
}

func cellIsWater(m *MapScene, x, y int16) bool {
	image := m.singleImageAt(x, y)
	return image == changanWater || image == changanWaterRipple
}

func finishCanalBanks(m *MapScene) {
	type bank struct {
		x, y        int16
		south, east bool
	}
	var banks []bank
	m.forEachCell(0, 0, m.GridWidth-1, m.GridHeight-1, func(x, y int16) {
		if m.TerrainMatrix[y][x] < 0 || cellIsWater(m, x, y) || !m.hasNeighbour(x, y, func(nx, ny int16) bool { return cellIsWater(m, nx, ny) }) {
			return
		}
		banks = append(banks, bank{x: x, y: y, south: cellIsWater(m, x, y+1), east: cellIsWater(m, x+1, y)})
	})
	for _, b := range banks {
		if !b.south && !b.east {
			m.fillRect(b.x, b.y, b.x, b.y, changanPlotBorder, false)
			continue
		}
		m.SetCoordSplicedComponent(b.x, b.y, false, 1, 1, 1, canalBankPieces(b.south, b.east)...)
	}
}

func canalBankPieces(waterSouth, waterEast bool) []SpritePiece {
	pieces := []SpritePiece{groundPiece(changanPlotBorder)}
	if waterSouth {
		pieces = append(pieces, SpritePiece{ImageID: changanBankFace, OffsetX: -10, OffsetY: -5})
	}
	if waterEast {
		pieces = append(pieces, mirroredIsometricSprite(changanBankFace, 10, 0, 5, 0, 0))
	}
	return pieces
}

func placeArchedBridge(m *MapScene, x0, x1, y0 int16) {
	waterRows := 0
	for row := range changanBridgeProfile {
		y := y0 + int16(row)
		sx0, sx1 := bridgeRowSpan(m, x0, x1, y, row)
		ground := changanPlotBorder
		if cellIsWater(m, sx1, y) {
			ground = changanWater
			waterRows++
		}
		m.forEachCell(sx0, y, sx1-1, y, func(x, cy int16) {
			if !cellIsWater(m, x, cy) {
				m.fillRect(x, cy, x, cy, changanPlotBorder, false)
			}
		})
		m.setObstacleRect(sx0, y, sx1, y, false)
		archHere := ground == changanWater && waterRows%3 == 2
		width := sx1 - sx0 + 1
		m.SetCoordSplicedComponent(sx1, y, false, 2, int8(width), 1, bridgeRowPieces(width, row, ground, archHere)...)
	}
}

func bridgeRowSpan(m *MapScene, x0, x1, y int16, row int) (int16, int16) {
	if changanBridgeProfile[row] > 6 {
		return x0, x1
	}
	if !cellIsWater(m, x0-1, y) {
		x0--
	}
	if !cellIsWater(m, x1+1, y) {
		x1++
	}
	return x0, x1
}

func bridgeRowPieces(width int16, row int, groundImageID int16, archHere bool) []SpritePiece {
	h := changanBridgeProfile[row]
	skin := stoneBoxSkin
	if row+1 < len(changanBridgeProfile) && changanBridgeProfile[row+1] >= h {
		skin.leftFace = nil
	}
	pieces := []SpritePiece{groundPiece(groundImageID)}
	pieces = append(pieces, raisedBoxPieces(width, 1, h, skin)...)
	if archHere {
		pieces = append(pieces, isometricSprite(changanBridgeArch, -2, 2-h, 0, 0, 0))
	}
	return append(pieces,
		isometricSprite(changanBridgeBalustrade, -12, -24-h, -(width-1), 0, 0),
		isometricSprite(changanBridgeBalustrade, -2, -20-h, 0, 0, 0),
	)
}

func placeArena(m *MapScene, x, y, w, d int16) {
	m.forEachCell(x-w+1, y-d+1, x, y, func(cx, cy int16) {
		m.fillRect(cx, cy, cx, cy, groundUnder(m, cx, cy), false)
	})
	m.placeGroundDecor(x, y, w, d, raisedBoxPieces(w, d, 16, arenaSkin(w, d))...)
}

func (m *MapScene) placeGroundDecor(x, y, footW, footH int16, pieces ...SpritePiece) {
	m.placeGroundedOnLayer(x, y, groundUnder(m, x, y), false, 2, int8(footW), int8(footH), pieces...)
}

func (m *MapScene) placeScenery(x, y, footW, footH int16, pieces ...SpritePiece) {
	m.placeGroundedOnLayer(x, y, groundUnder(m, x, y), true, 1, int8(footW), int8(footH), pieces...)
	m.setObstacleRect(x-footW+1, y-footH+1, x, y, true)
}

// placeSceneryPreservingDecor 在指定坐标部署纵深建筑，同时保留该格既有的地表装饰切片，避免北沿地面出现缺口
func (m *MapScene) placeSceneryPreservingDecor(x, y, footW, footH int16, pieces ...SpritePiece) {
	m.placeSceneryPreservingDecorWithDepth(x, y, footW, footH, footH, pieces...)
}

// placeSceneryPreservingDecorWithDepth 部署带指定遮挡纵深 sortH 的建筑组件，阻挡仅作用于 footW×footH
func (m *MapScene) placeSceneryPreservingDecorWithDepth(x, y, footW, footH, sortH int16, pieces ...SpritePiece) {
	var base []SpritePiece
	if m.InBounds(x, y) {
		if idx := m.TerrainMatrix[y][x]; idx >= 0 && int(idx) < len(m.Palette) && len(m.Palette[idx].Pieces) > 0 {
			base = append(base, m.Palette[idx].Pieces...)
		}
	}
	if len(base) == 0 {
		base = append(base, groundPiece(groundUnder(m, x, y)))
	}
	combined := make([]SpritePiece, 0, len(base)+len(pieces))
	combined = append(combined, base...)
	combined = append(combined, pieces...)
	m.SetCoordSplicedComponent(x, y, true, 1, int8(footW), int8(sortH), combined...)
	m.setObstacleRect(x-footW+1, y-footH+1, x, y, true)
}

func placeScenery(m *MapScene, x, y, footW, footH int16, pieces ...SpritePiece) {
	m.placeScenery(x, y, footW, footH, pieces...)
}

func placeGroundDecor(m *MapScene, x, y, footW, footH int16, pieces ...SpritePiece) {
	m.placeGroundDecor(x, y, footW, footH, pieces...)
}

func (m *MapScene) placeGroundedOnLayer(x, y, groundImageID int16, blocked bool, layerType, gridW, gridH int8, pieces ...SpritePiece) {
	grounded := make([]SpritePiece, 0, len(pieces)+1)
	grounded = append(grounded, groundPiece(groundImageID))
	grounded = append(grounded, pieces...)
	m.SetCoordSplicedComponent(x, y, blocked, layerType, gridW, gridH, grounded...)
}

func groundUnder(m *MapScene, x, y int16) int16 {
	if image := m.singleImageAt(x, y); image != 0 {
		return image
	}
	return changanPlaza
}

func placeNorthApron(m *MapScene, x0, y0, x1, y1 int16) {
	edge := make(map[int16]int16)
	for x := x0; x <= x1-y0; x++ {
		edge[x] = groundUnder(m, x, 0)
	}
	for ax := x0 - y1; ax <= x1-y0; ax++ {
		var pieces []SpritePiece
		for vy := y0; vy <= y1; vy++ {
			if vx := ax + vy; vx >= x0 && vx <= x1 {
				pieces = append(pieces, flatTop(edge[vx])(vy, vy, 0))
			}
		}
		m.placeGroundedOnLayer(ax, 0, edge[ax], true, 2, 1, 1, pieces...)
	}
}

type boxSkin struct {
	top       func(dx, dy, h int16) SpritePiece
	leftFace  func(dx, h int16) []SpritePiece
	rightFace func(dy, h int16) []SpritePiece
}

var stoneBoxSkin = boxSkin{
	top: flatTop(changanBridgeDeck),
	leftFace: func(dx, h int16) []SpritePiece {
		return []SpritePiece{isometricSprite(changanBridgeRiser, -10, 5-h, dx, 0, 0)}
	},
	rightFace: func(dy, h int16) []SpritePiece {
		return []SpritePiece{mirroredIsometricSprite(changanBridgeSideFace, 10, 0, 5-h, 0, dy)}
	},
}

func arenaSkin(w, d int16) boxSkin {
	plain := flatTop(changanArenaTop)
	top := func(dx, dy, h int16) SpritePiece {
		back, left := dy == -(d-1), dx == -(w-1)
		switch {
		case back && left:
			return isometricSprite(changanArenaCorner, -10, -h-2, dx, dy, 0)
		case left && dy == 0:
			return isometricSprite(changanArenaSide, -10, -h-2, dx, dy, 0)
		case back && dx == 0:
			return mirroredIsometricSprite(changanArenaSide, 20, -10, -h-2, dx, dy)
		case left:
			return isometricSprite(changanArenaEdge, -10, -h-2, dx, dy, 0)
		case back:
			return mirroredIsometricSprite(changanArenaEdge, 20, -10, -h-2, dx, dy)
		}
		return plain(dx, dy, h)
	}
	return boxSkin{
		top: top,
		leftFace: func(dx, h int16) []SpritePiece {
			return []SpritePiece{isometricSprite(changanArenaFace, -9, 5-h, dx, 0, 0)}
		},
		rightFace: func(dy, h int16) []SpritePiece {
			return []SpritePiece{mirroredIsometricSprite(changanArenaFace, 8, 1, 5-h, 0, dy)}
		},
	}
}

func flatTop(imageID int16) func(dx, dy, h int16) SpritePiece {
	return func(dx, dy, h int16) SpritePiece {
		return isometricSprite(imageID, -10, -h, dx, dy, 0)
	}
}

func flatTilePieces(dx0, dy0, dx1, dy1, imageID int16) []SpritePiece {
	top := flatTop(imageID)
	var pieces []SpritePiece
	for dy := dy0; dy <= dy1; dy++ {
		for dx := dx0; dx <= dx1; dx++ {
			pieces = append(pieces, top(dx, dy, 0))
		}
	}
	return pieces
}

func raisedBoxPieces(w, d, h int16, skin boxSkin) []SpritePiece {
	var pieces []SpritePiece
	for dy := -(d - 1); dy <= 0; dy++ {
		for dx := -(w - 1); dx <= 0; dx++ {
			pieces = append(pieces, skin.top(dx, dy, h))
		}
	}
	if skin.leftFace != nil {
		for dx := -(w - 1); dx <= 0; dx++ {
			pieces = append(pieces, skin.leftFace(dx, h)...)
		}
	}
	if skin.rightFace != nil {
		for dy := -(d - 1); dy <= 0; dy++ {
			pieces = append(pieces, skin.rightFace(dy, h)...)
		}
	}
	return pieces
}

func isometricSprite(imageID, baseX, baseY, dx, dy int16, transform int8) SpritePiece {
	return SpritePiece{
		ImageID:   imageID,
		OffsetX:   int8(baseX + 10*(dx-dy)),
		OffsetY:   int8(baseY - 10 + 5*(dx+dy)),
		Transform: transform,
	}
}

func mirroredIsometricSprite(imageID, width, baseX, baseY, dx, dy int16) SpritePiece {
	piece := isometricSprite(imageID, baseX, baseY, dx, dy, pieceMirror)
	piece.OffsetX = int8(-int16(piece.OffsetX) - width)
	return piece
}

func groundPiece(imageID int16) SpritePiece {
	return SpritePiece{ImageID: imageID, OffsetX: -10, OffsetY: -10}
}

func standingSprite(imageID, bx, by, ox, oy, mirrorWidth int16) SpritePiece {
	if mirrorWidth > 0 {
		left := ox - (mirrorWidth - 1 - bx)
		return SpritePiece{ImageID: imageID, OffsetX: int8(-left - mirrorWidth), OffsetY: int8(oy - by - 10), Transform: pieceMirror}
	}
	return SpritePiece{ImageID: imageID, OffsetX: int8(ox - bx), OffsetY: int8(oy - by - 10)}
}

func stoneLionPieces(ox, oy int16, mirrored bool) []SpritePiece {
	mirrorWidth := int16(0)
	if mirrored {
		mirrorWidth = 42
	}
	return []SpritePiece{standingSprite(changanStoneLion, 24, 56, ox, oy, mirrorWidth)}
}

func jadeDragonPieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{standingSprite(changanJadeDragon, 12, 61, ox, oy, 0)}
}

func lanternPolePieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{
		standingSprite(changanLanternPole, 9, 50, ox, oy, 0),
		standingSprite(changanLantern, 12, 30, ox, oy-37, 0),
	}
}

func signPolePieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{
		standingSprite(changanSignPole, 6, 56, ox, oy, 0),
		standingSprite(changanHangingSign, 5, 0, ox+9, oy-54, 0),
	}
}

func flowerPotPieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{
		standingSprite(changanPot, 7, 15, ox, oy, 0),
		standingSprite(changanPotFlowers, 8, 16, ox, oy-10, 0),
	}
}

var changanFlowerBase = map[int16][2]int16{
	changanFlowerOrange: {8, 11}, changanFlowerRed: {8, 14}, changanPotFlowers: {8, 16},
	changanFlowerWhite: {8, 15}, changanGrassSpecks: {5, 6}, changanPebbles: {7, 8},
}

func flowerPieces(dx0, dy0, dx1, dy1, perSide int16, images ...int16) []SpritePiece {
	n := 2 * perSide
	var pieces []SpritePiece
	for sum := n * (dx0 + dy0); sum <= n*(dx1+dy1+2); sum++ {
		for p := n * dx0; p < n*(dx1+1); p++ {
			q := sum - p
			if p%2 == 0 || q%2 == 0 || q < n*dy0 || q >= n*(dy1+1) {
				continue
			}
			image := images[len(pieces)%len(images)]
			base := changanFlowerBase[image]
			pieces = append(pieces, standingSprite(image, base[0], base[1], 10*(p-q)/n, 5*(p+q)/n, 0))
		}
	}
	return pieces
}

func umbrellaStallPieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{
		standingSprite(changanPeppers, 4, 18, ox-6, oy-18, 0),
		standingSprite(changanStallCrate, 17, 24, ox, oy, 0),
		standingSprite(changanBokChoy, 5, 14, ox+1, oy-16, 0),
		standingSprite(changanBokChoy, 5, 14, ox+9, oy-16, 0),
		standingSprite(changanGoldUmbrella, 27, 25, ox+9, oy-35, 0),
	}
}

func shrubPieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{standingSprite(changanShrub, 19, 28, ox, oy, 0)}
}

func basketPieces(ox, oy int16) []SpritePiece {
	var pieces []SpritePiece
	for _, b := range [][2]int16{{-11, -8}, {10, -9}, {0, 0}} {
		pieces = append(pieces, standingSprite(changanBasket, 8, 22, ox+b[0], oy+b[1], 0))
	}
	return pieces
}

func greenTubPieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{standingSprite(changanGreenTub, 18, 14, ox, oy, 0)}
}

func woodTablePieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{
		standingSprite(changanWoodTable, 10, 24, ox, oy, 0),
		standingSprite(changanWoodBowl, 9, 13, ox, oy-14, 0),
	}
}

func clothRackPieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{standingSprite(changanClothRack, 10, 36, ox, oy, 0)}
}

func quenchTubPieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{standingSprite(changanQuenchTub, 13, 24, ox, oy, 0)}
}

func clayJarPieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{standingSprite(changanClayJar, 8, 14, ox, oy, 0)}
}

// palaceGatePieces 拼装北侧皇城门楼：金脊飞檐与红瓦坡面组合，按需附带前侧朱红立柱与灰石墩座，整体退入城北两格
func palaceGatePieces(spanTiles, liftY int16, withPillars bool) []SpritePiece {
	var pieces []SpritePiece
	if withPillars {
		ox, oy := int16(12), 22-liftY
		pieces = append(pieces,
			standingSprite(changanPillarBase, 5, 17, ox, oy, 0),
			standingSprite(changanPalacePillar, 4, 16, ox, oy-8, 0),
			standingSprite(changanPalacePillar, 4, 16, ox, oy-22, 0),
		)
		for _, dxPier := range [2]int16{-(spanTiles - 1), -(spanTiles - 2)} {
			pieces = append(pieces, isometricSprite(changanBridgeBalustrade, -14, -4-liftY, dxPier, 0, 0))
		}
	}
	for step := spanTiles - 1; step >= 1; step-- {
		pieces = append(pieces, mirroredIsometricSprite(changanPalaceEaveMid, 56, -24, -46-liftY, -step, 0))
	}
	pieces = append(pieces, mirroredIsometricSprite(changanPalaceEaveEnd, 66, -24, -46-liftY, 0, 0))
	for step := spanTiles - 1; step >= 0; step-- {
		pieces = append(pieces, isometricSprite(changanHallRoof, -24, -43-liftY, -step, 0, 0))
	}
	return shiftPieces(pieces, 20, -10)
}

// redHallSections 分三处视口安全锚点 (63,2)、(66,2)、(67,2) 拼装东北角完整九开间红瓦府邸，全部落于合法正坐标 y=2 内并完整闭合山墙与通长白脊
func redHallSections() ([]SpritePiece, []SpritePiece, []SpritePiece) {
	const originX, originY int16 = 70, 2
	var a1, a2, a3 []SpritePiece

	// 直接以 int16 换算到目标锚点坐标，避免中间结果提前截断为 int8 溢出
	isoAt := func(imageID, baseX, baseY, dx, dy, ax, ay int16) SpritePiece {
		return isometricSprite(imageID, baseX, baseY, dx+(originX-ax), dy+(originY-ay), 0)
	}
	misoAt := func(imageID, width, baseX, baseY, dx, dy, ax, ay int16) SpritePiece {
		return mirroredIsometricSprite(imageID, width, baseX, baseY, dx+(originX-ax), dy+(originY-ay))
	}
	standAt := func(imageID, bx, by, ox, oy, ax, ay int16) SpritePiece {
		ddx := 10 * ((originX - originY) - (ax - ay))
		ddy := 5 * ((originX + originY) - (ax + ay))
		return standingSprite(imageID, bx, by, ox+ddx, oy+ddy, 0)
	}

	// 右侧紧贴前右角柱的完整三维深红砖木山墙与无缝白灰山尖
	for dy := int16(-2); dy <= 0; dy++ {
		a3 = append(a3,
			misoAt(changanHallWallRed, 10, 0, -3, -1, dy, 67, 2),
			misoAt(changanHallWallRed, 10, 0, -14, -1, dy, 67, 2),
			misoAt(changanHallWallTrim, 10, 0, -25, -1, dy, 67, 2),
			misoAt(changanHallGableCap, 10, 0, -35, -1, dy, 67, 2),
			misoAt(changanHallGableCap, 10, 0, -42, -1, dy, 67, 2),
		)
	}
	a3 = append(a3,
		misoAt(changanHallGableCap, 10, 0, -47, -1, -1, 67, 2),
		misoAt(changanHallGableCap, 10, 0, -49, -1, -2, 67, 2),
	)

	// 正面墙基与九扇完整对称立面（三花格窗 + 三雕花门 + 三花格窗）
	for dx := int16(-9); dx < 0; dx++ {
		panel := changanHallLattice
		if dx >= -6 && dx <= -4 {
			panel = changanHallDoor
		}
		switch {
		case dx <= -7:
			a1 = append(a1, isoAt(changanHallPlinth, -10, -4, dx, 0, 63, 2), misoAt(panel, 10, -10, -34, dx, 0, 63, 2))
		case dx <= -4:
			a2 = append(a2, isoAt(changanHallPlinth, -10, -4, dx, 0, 66, 2), misoAt(panel, 10, -10, -34, dx, 0, 66, 2))
		default:
			a3 = append(a3, isoAt(changanHallPlinth, -10, -4, dx, 0, 67, 2), misoAt(panel, 10, -10, -34, dx, 0, 67, 2))
		}
	}

	// 左右两根前檐朱红立柱
	for _, pillar := range [2]struct {
		ox, oy, ax, ay int16
		isLeft         bool
	}{{-99, -40, 63, 2, true}, {-8, 5, 67, 2, false}} {
		col := []SpritePiece{
			standAt(changanPillarBase, 5, 17, pillar.ox, pillar.oy, pillar.ax, pillar.ay),
			standAt(changanPillarShaft, 4, 11, pillar.ox, pillar.oy-9, pillar.ax, pillar.ay),
			standAt(changanPillarShaft, 4, 11, pillar.ox, pillar.oy-19, pillar.ax, pillar.ay),
			standAt(changanPillarShaft, 4, 11, pillar.ox, pillar.oy-29, pillar.ax, pillar.ay),
			standAt(changanPillarShaft, 4, 11, pillar.ox, pillar.oy-36, pillar.ax, pillar.ay),
		}
		if pillar.isLeft {
			a1 = append(a1, col...)
		} else {
			a3 = append(a3, col...)
		}
	}

	// 右侧收边白脊与前后双层深坡红瓦
	a3 = append(a3,
		misoAt(changanHallRidgeBeam, 18, 2, -60, -1, -1, 67, 2),
		misoAt(changanHallRidgeBeam, 18, -3, -51, -1, 0, 67, 2),
	)
	for dx := int16(-9); dx < 0; dx++ {
		switch {
		case dx <= -7:
			a1 = append(a1, isoAt(changanHallRoof, -14, -64, dx, -1, 63, 2), isoAt(changanHallRoof, -14, -57, dx, 0, 63, 2))
		case dx <= -4:
			a2 = append(a2, isoAt(changanHallRoof, -14, -64, dx, -1, 66, 2), isoAt(changanHallRoof, -14, -57, dx, 0, 66, 2))
		default:
			a3 = append(a3, isoAt(changanHallRoof, -14, -64, dx, -1, 67, 2), isoAt(changanHallRoof, -14, -57, dx, 0, 67, 2))
		}
	}

	// 左侧白色折角山墙脊、无缝通长顶脊与左端翘角（每段顶脊归属各自锚点以免被后一锚点红瓦遮盖）
	a1 = append(a1,
		isoAt(changanHallRidge, -16, -68, -9, -1, 63, 2),
		isoAt(changanHallHorn, 2, -82, -9, -1, 63, 2),
	)
	for dx := int16(-8); dx < 0; dx++ {
		switch {
		case dx <= -7:
			a1 = append(a1, isoAt(changanHallRidgeBeam, -2, -68, dx, -1, 63, 2))
		case dx <= -4:
			a2 = append(a2, isoAt(changanHallRidgeBeam, -2, -68, dx, -1, 66, 2))
		default:
			a3 = append(a3, isoAt(changanHallRidgeBeam, -2, -68, dx, -1, 67, 2))
		}
	}

	return a1, a2, a3
}

func statuePedestalPieces(shiftX, shiftY int16) []SpritePiece {
	h := int16(14)
	pieces := flowerPotPieces(20, -12)
	pieces = append(pieces, raisedBoxPieces(2, 2, h, stoneBoxSkin)...)
	pieces = append(pieces, standingSprite(changanStatue, 27, 78, 0, 2-h, 0))
	for _, pot := range [][2]int16{{-31, -5}, {31, -5}, {0, 9}} {
		pieces = append(pieces, flowerPotPieces(pot[0], pot[1])...)
	}
	return shiftPieces(pieces, shiftX, shiftY)
}

func shiftPieces(pieces []SpritePiece, dx, dy int16) []SpritePiece {
	for i := range pieces {
		if pieces[i].Transform&pieceMirror != 0 {
			pieces[i].OffsetX -= int8(dx)
		} else {
			pieces[i].OffsetX += int8(dx)
		}
		pieces[i].OffsetY += int8(dy)
	}
	return pieces
}
