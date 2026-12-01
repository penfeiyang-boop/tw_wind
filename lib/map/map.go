package tw_map

import (
	"fmt"
	"strings"
	"sync"
)

// SpritePiece 描述单个瓦片切片在等角组合实体中的拼接准则
type SpritePiece struct {
	ImageID   int16 `json:"image_id"`  // 贴图库资源编号
	OffsetX   int8  `json:"offset_x"`  // 横向中轴平移像素 X
	OffsetY   int8  `json:"offset_y"`  // 纵向挂置偏移像素 Y
	Transform int8  `json:"transform"` // 空间变换掩码：0为常规绘制，1为水平对称镜像
}

// TilePaletteItem 地图栅格调色板条目，支持简单单瓦片与多切片拼接的复合建筑实体
type TilePaletteItem struct {
	PaletteIndex int16         `json:"palette_index"` // 调色板编号
	ImageID      int16         `json:"image_id"`      // 单一地表默认图片编号
	LayerType    int8          `json:"layer_type"`    // 渲染层级：0为地表平铺，1为纵深建筑，2为地表装饰物
	GridWidth    int8          `json:"grid_width"`    // 物理占据网格跨宽
	GridHeight   int8          `json:"grid_height"`   // 物理占据网格跨高
	Pieces       []SpritePiece `json:"pieces"`        // 若为复合组件，此处包含其拼装切片清单
}

// PortalZone 场景之间切换与传送的空间传送跳点
type PortalZone struct {
	SourceX     int16  `json:"source_x"`      // 触发传送的原地图坐标 X
	SourceY     int16  `json:"source_y"`      // 触发传送的原地图坐标 Y
	TargetMapID int32  `json:"target_map_id"` // 目标地图场景编号
	TargetX     int16  `json:"target_x"`      // 传送至目标地图的落地坐标 X
	TargetY     int16  `json:"target_y"`      // 传送至目标地图的落地坐标 Y
	PortalName  string `json:"portal_name"`   // 传送点标牌说明
}

// NPCAppearancePart NPC 附带的额外外显部件（如武器分层等）
type NPCAppearancePart struct {
	Slot    int8  `json:"slot"`     // 部件栏位
	ImageID int32 `json:"image_id"` // 部件贴图资源编号
}

// MapNPC 场景中部署的可交互 NPC 实体
type MapNPC struct {
	ID              int32               `json:"id"`                         // NPC 全局唯一编号
	Name            string              `json:"name"`                       // NPC 对外显示名称
	ModelID         int32               `json:"model_id"`                   // NPC 模型资源号
	X               int16               `json:"x"`                          // 所在地图坐标 X
	Y               int16               `json:"y"`                          // 所在地图坐标 Y
	InteractionType int16               `json:"interaction_type"`          // 交互类型：1对话，2任务/战斗，3商店，4功能
	WeaponClass     int16               `json:"weapon_class,omitempty"`     // 武器类型
	Parts           []NPCAppearancePart `json:"parts,omitempty"`            // 额外外观部件
}

// MapScene 封装天问 20x10 等角斜交坐标地貌、建筑与障碍物理矩阵的高层场景实体
type MapScene struct {
	mu                sync.RWMutex      `json:"-"`
	MapID             int32             `json:"map_id"`              // 场景地图唯一编号
	MapName           string            `json:"map_name"`            // 地图展示名称
	GridWidth         int16             `json:"grid_width"`          // 网格横向宽度
	GridHeight        int16             `json:"grid_height"`         // 网格纵向高度
	TileWidth         int16             `json:"tile_width"`          // 钻石等角面标准长跨度（默认 20 像素）
	TileHeight        int16             `json:"tile_height"`         // 钻石等角面纵向高深度（默认 10 像素）
	DefaultSpawnX     int16             `json:"default_spawn_x"`     // 默认降生网格坐标 X
	DefaultSpawnY     int16             `json:"default_spawn_y"`     // 默认降生网格坐标 Y
	Palette           []TilePaletteItem `json:"palette"`             // 调色板组件池
	TerrainMatrix     [][]int16         `json:"terrain_matrix"`      // 栅格贴地对应的调色板索引
	ObstacleMatrix    [][]bool          `json:"obstacle_matrix"`     // 栅格阻碍状态：true 表示不可通行
	Portals           []PortalZone      `json:"portals"`             // 传送点列表
	NPCs              []MapNPC          `json:"npcs"`                // 场景内所有 NPC 列表
	BackgroundMusicID int16             `json:"background_music_id"` // 背景音乐编号
}

// NewMapScene 创建指定 ID 与名称的空场景实体
func NewMapScene(mapID int32, mapName string) *MapScene {
	return &MapScene{
		MapID:             mapID,
		MapName:           mapName,
		TileWidth:         20,
		TileHeight:        10,
		BackgroundMusicID: 10,
		Palette:           make([]TilePaletteItem, 0),
		Portals:           make([]PortalZone, 0),
		NPCs:              make([]MapNPC, 0),
	}
}

// SetMapSize 初始化地图长宽网格，重置地表矩阵与阻碍矩阵
func (m *MapScene) SetMapSize(width, height int16) *MapScene {
	m.GridWidth = width
	m.GridHeight = height
	m.TerrainMatrix = make([][]int16, height)
	m.ObstacleMatrix = make([][]bool, height)
	for i := int16(0); i < height; i++ {
		m.TerrainMatrix[i] = make([]int16, width)
		m.ObstacleMatrix[i] = make([]bool, width)
	}
	return m
}

// SetMapBackground 使用指定地表材质整铺刷染全图底膜，默认可通行
func (m *MapScene) SetMapBackground(textureImageID int16) *MapScene {
	idx := m.registerSingleTilePalette(textureImageID, 0, 1, 1)
	for y := int16(0); y < m.GridHeight; y++ {
		for x := int16(0); x < m.GridWidth; x++ {
			m.TerrainMatrix[y][x] = idx
			m.ObstacleMatrix[y][x] = false
		}
	}
	return m
}

// SetCoordContent 在指定坐标配置特定地块内容（出生点、道路、障碍或传送门）
func (m *MapScene) SetCoordContent(x, y int16, contentKind string, args ...any) *MapScene {
	if !m.InBounds(x, y) {
		return m
	}

	switch strings.ToLower(contentKind) {
	case "spawn", "起点", "出生点":
		m.DefaultSpawnX = x
		m.DefaultSpawnY = y
		m.ObstacleMatrix[y][x] = false

	case "road", "地面", "道路":
		texID := int16(110)
		if len(args) >= 1 {
			if id, ok := toInt16(args[0]); ok {
				texID = id
			}
		}
		idx := m.registerSingleTilePalette(texID, 0, 1, 1)
		m.TerrainMatrix[y][x] = idx
		m.ObstacleMatrix[y][x] = false

	case "obstacle", "障碍":
		texID := int16(17)
		if len(args) >= 1 {
			if id, ok := toInt16(args[0]); ok {
				texID = id
			}
		}
		idx := m.registerSingleTilePalette(texID, 2, 1, 1)
		m.TerrainMatrix[y][x] = idx
		m.ObstacleMatrix[y][x] = true

	case "portal", "传送", "出口":
		targetID := int32(1)
		targetX := int16(10)
		targetY := int16(10)
		name := "前往 外城"
		if len(args) >= 1 {
			if id, ok := toInt32(args[0]); ok {
				targetID = id
			}
		}
		if len(args) >= 2 {
			if tx, ok := toInt16(args[1]); ok {
				targetX = tx
			}
		}
		if len(args) >= 3 {
			if ty, ok := toInt16(args[2]); ok {
				targetY = ty
			}
		}
		if len(args) >= 4 {
			if str, ok := args[3].(string); ok {
				name = str
			}
		}
		m.Portals = append(m.Portals, PortalZone{
			SourceX:     x,
			SourceY:     y,
			TargetMapID: targetID,
			TargetX:     targetX,
			TargetY:     targetY,
			PortalName:  name,
		})
		m.ObstacleMatrix[y][x] = false
	}
	return m
}

// SetCoordSplicedComponent 将散切图元切片拼装为综合建筑或装饰件挂载到指定坐标
func (m *MapScene) SetCoordSplicedComponent(x, y int16, isObstacle bool, layerType, gridW, gridH int8, pieces ...SpritePiece) *MapScene {
	if !m.InBounds(x, y) {
		return m
	}
	idx := m.registerSplicedPalette(layerType, gridW, gridH, pieces)
	m.TerrainMatrix[y][x] = idx
	m.ObstacleMatrix[y][x] = isObstacle
	return m
}

// AddNPC 向场景中登记注册一位交互 NPC
func (m *MapScene) AddNPC(npc MapNPC) *MapScene {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i := range m.NPCs {
		if m.NPCs[i].ID == npc.ID {
			m.NPCs[i] = npc
			return m
		}
	}
	m.NPCs = append(m.NPCs, npc)
	return m
}

// GetNPC 按照全局编号获取 NPC 信息
func (m *MapScene) GetNPC(npcID int32) (*MapNPC, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, n := range m.NPCs {
		if n.ID == npcID {
			return &n, true
		}
	}
	return nil, false
}

// InBounds 判断指定网格坐标是否位于地图合法边界内
func (m *MapScene) InBounds(x, y int16) bool {
	return m != nil && x >= 0 && y >= 0 && x < m.GridWidth && y < m.GridHeight
}

// IsObstacle 查询指定坐标是否处于阻碍不可通行状态
func (m *MapScene) IsObstacle(x, y int16) bool {
	if !m.InBounds(x, y) {
		return true
	}
	return m.ObstacleMatrix[y][x]
}

// FindNearestWalkable 从指定坐标向外逐圈查找最近的可通行且不陷入死角的坐标，若未找到则返回地图默认出生点
func (m *MapScene) FindNearestWalkable(x, y int16) (int16, int16) {
	if m == nil {
		return x, y
	}
	if !m.IsObstacle(x, y) {
		return x, y
	}
	cx, cy := x, y
	if cx < 0 {
		cx = 0
	} else if cx >= m.GridWidth {
		cx = m.GridWidth - 1
	}
	if cy < 0 {
		cy = 0
	} else if cy >= m.GridHeight {
		cy = m.GridHeight - 1
	}
	hasExit := func(tx, ty int16) bool {
		return !m.IsObstacle(tx-1, ty) || !m.IsObstacle(tx+1, ty) || !m.IsObstacle(tx, ty-1) || !m.IsObstacle(tx, ty+1)
	}
	maxRadius := m.GridWidth
	if m.GridHeight > maxRadius {
		maxRadius = m.GridHeight
	}
	for r := int16(0); r <= maxRadius; r++ {
		bestDist := int32(1 << 30)
		var bestX, bestY int16
		found := false
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				if dx != -r && dx != r && dy != -r && dy != r {
					continue
				}
				nx, ny := cx+dx, cy+dy
				if m.IsObstacle(nx, ny) || !hasExit(nx, ny) {
					continue
				}
				dist := int32(dx)*int32(dx) + int32(dy)*int32(dy)
				if dist < bestDist {
					bestDist = dist
					bestX, bestY = nx, ny
					found = true
				}
			}
		}
		if found {
			return bestX, bestY
		}
	}
	return m.DefaultSpawnX, m.DefaultSpawnY
}

// GetPortal 查询指定坐标点是否有传送阵
func (m *MapScene) GetPortal(x, y int16) (*PortalZone, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, p := range m.Portals {
		if p.SourceX == x && p.SourceY == y {
			return &p, true
		}
	}
	return nil, false
}

// FormatToProtocol1617String 返回匹配天问底层协议 1617 的传送点下发描述串
func (m *MapScene) FormatToProtocol1617String() string {
	if len(m.Portals) == 0 {
		return "0_0@0_0"
	}
	var res []string
	for _, p := range m.Portals {
		res = append(res, fmt.Sprintf("%d_%d_%d_%d_%d", p.SourceX, p.SourceY, p.TargetMapID, p.TargetX, p.TargetY))
	}
	return strings.Join(res, "@")
}

func (m *MapScene) registerSingleTilePalette(imageID int16, layer, gridW, gridH int8) int16 {
	for _, it := range m.Palette {
		if len(it.Pieces) == 0 && it.ImageID == imageID && it.LayerType == layer {
			return it.PaletteIndex
		}
	}
	newIdx := int16(len(m.Palette))
	m.Palette = append(m.Palette, TilePaletteItem{
		PaletteIndex: newIdx,
		ImageID:      imageID,
		LayerType:    layer,
		GridWidth:    gridW,
		GridHeight:   gridH,
	})
	return newIdx
}

func (m *MapScene) registerSplicedPalette(layer, gridW, gridH int8, pieces []SpritePiece) int16 {
	for _, it := range m.Palette {
		if len(it.Pieces) > 0 && it.LayerType == layer && it.GridWidth == gridW && it.GridHeight == gridH && spritePiecesEqual(it.Pieces, pieces) {
			return it.PaletteIndex
		}
	}
	newIdx := int16(len(m.Palette))
	m.Palette = append(m.Palette, TilePaletteItem{
		PaletteIndex: newIdx,
		ImageID:      0,
		LayerType:    layer,
		GridWidth:    gridW,
		GridHeight:   gridH,
		Pieces:       pieces,
	})
	return newIdx
}

func spritePiecesEqual(a, b []SpritePiece) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (m *MapScene) forEachCell(x0, y0, x1, y1 int16, visit func(x, y int16)) {
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if m.InBounds(x, y) {
				visit(x, y)
			}
		}
	}
}

func (m *MapScene) fillRect(x0, y0, x1, y1, imageID int16, blocked bool) {
	paletteIndex := m.registerSingleTilePalette(imageID, 0, 1, 1)
	m.forEachCell(x0, y0, x1, y1, func(x, y int16) {
		m.TerrainMatrix[y][x] = paletteIndex
		m.ObstacleMatrix[y][x] = blocked
	})
}

func (m *MapScene) clearRect(x0, y0, x1, y1 int16) {
	m.forEachCell(x0, y0, x1, y1, func(x, y int16) {
		m.TerrainMatrix[y][x] = -1
		m.ObstacleMatrix[y][x] = true
	})
}

func (m *MapScene) setObstacleRect(x0, y0, x1, y1 int16, blocked bool) {
	m.forEachCell(x0, y0, x1, y1, func(x, y int16) {
		m.ObstacleMatrix[y][x] = blocked
	})
}

func (m *MapScene) singleImageAt(x, y int16) int16 {
	if !m.InBounds(x, y) {
		return 0
	}
	index := m.TerrainMatrix[y][x]
	if index < 0 || int(index) >= len(m.Palette) || len(m.Palette[index].Pieces) > 0 {
		return 0
	}
	return m.Palette[index].ImageID
}

func (m *MapScene) hasNeighbour(x, y int16, match func(x, y int16) bool) bool {
	for dy := int16(-1); dy <= 1; dy++ {
		for dx := int16(-1); dx <= 1; dx++ {
			if (dx != 0 || dy != 0) && m.InBounds(x+dx, y+dy) && match(x+dx, y+dy) {
				return true
			}
		}
	}
	return false
}

func toInt16(v any) (int16, bool) {
	switch val := v.(type) {
	case int16:
		return val, true
	case int:
		return int16(val), true
	case int32:
		return int16(val), true
	case int64:
		return int16(val), true
	case uint16:
		return int16(val), true
	case float64:
		return int16(val), true
	}
	return 0, false
}

func toInt32(v any) (int32, bool) {
	switch val := v.(type) {
	case int32:
		return val, true
	case int:
		return int32(val), true
	case int16:
		return int32(val), true
	case int64:
		return int32(val), true
	case uint32:
		return int32(val), true
	case float64:
		return int32(val), true
	}
	return 0, false
}

