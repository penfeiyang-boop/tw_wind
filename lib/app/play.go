package app

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"sync"
	"time"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/protocol"
	"tw_wind/lib/storage"
	"tw_wind/lib/user"
)

// SessionStage 客户端在长连接会话中所处的状态机阶段
type SessionStage int8

const (
	StageHandshake  SessionStage = 0 // 刚刚建立底层连接，等待握手
	StageAuthWait   SessionStage = 1 // 握手完成，等待门票凭证校验
	StageRoleSelect SessionStage = 2 // 凭证校验通过，停留在选角与创角页面
	StageInWorld    SessionStage = 3 // 已选定角色踏入大地图，处于常态漫游状态
	StageClosed     SessionStage = 4 // 会话已终止注销
)

// MapManager 场景大地图中控管理器
type MapManager struct {
	mu     sync.RWMutex
	scenes map[int32]*tw_map.MapScene
}

// GlobalMaps 全局单例地图场景注册表
var GlobalMaps = NewMapManager()

// NewMapManager 创建并注册初始场景
func NewMapManager() *MapManager {
	mgr := &MapManager{
		scenes: make(map[int32]*tw_map.MapScene),
	}
	mgr.Register(tw_map.NewChanganCityMap())
	return mgr
}

// Register 向管理器中登记场景
func (m *MapManager) Register(scene *tw_map.MapScene) {
	if scene == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.scenes[scene.MapID] = scene
}

// GetMap 依据地图编号获取场景实体
func (m *MapManager) GetMap(mapID int32) (*tw_map.MapScene, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.scenes[mapID]
	return s, ok
}

// GameSession 代表单个 TCP 长连接会话，维持玩家即时状态机与数据交互
type GameSession struct {
	conn       net.Conn
	stage      SessionStage
	accountID  int64
	username   string
	player     *Player
	scene      *tw_map.MapScene
	sceneReady bool
	mu         sync.Mutex
	writeMu    sync.Mutex
	closed     bool

	skillPageOpen     bool
	skillListPage     int
	skillListTab      int
	skillDetailOpen   bool
	skillDetailRow    int
	activeToggleSkill string
}

// NewGameSession 为新接入的 TCP 连接创建会话实体
func NewGameSession(conn net.Conn) *GameSession {
	return &GameSession{
		conn:  conn,
		stage: StageHandshake,
	}
}

// SetPlayerForTest 设置测试会话的角色实体
func (s *GameSession) SetPlayerForTest(p *Player) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.player = p
}

// SetStageForTest 设置测试会话的状态机阶段
func (s *GameSession) SetStageForTest(stage SessionStage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stage = stage
}

// HandleGameConnection 承接每一个连入 5912 端口的 TCP 客户端，运行主事件循环与调度
func HandleGameConnection(conn net.Conn) {
	session := NewGameSession(conn)
	session.Run()
}

// Run 启动 TCP 长连接的主接收循环，直至客户端主动断开或出现不可逆网络错误
func (s *GameSession) Run() {
	defer s.Close()

	remoteAddr := s.conn.RemoteAddr().String()
	log.Printf("[GameSocket:5912] 客户端建立连接: %s", remoteAddr)

	if err := s.readHandshake(); err != nil {
		log.Printf("[GameSocket:5912] 客户端握手失败: %v (%s)", err, remoteAddr)
		return
	}

	s.mu.Lock()
	s.stage = StageAuthWait
	s.mu.Unlock()

	for {
		pkt, err := protocol.ReadFrame(s.conn)
		if err != nil {
			if errors.Is(err, io.EOF) {
				log.Printf("[GameSocket:5912] 客户端正常断开连接: %s", remoteAddr)
			} else {
				log.Printf("[GameSocket:5912] 读取网络帧异常: %v (%s)", err, remoteAddr)
			}
			break
		}

		s.Dispatch(pkt)
	}
}

// readHandshake 读取客户端首发的 2 字节标准握手包
func (s *GameSession) readHandshake() error {
	var handshake [2]byte
	_, err := io.ReadFull(s.conn, handshake[:])
	return err
}

// SendPacket 安全加锁并向客户端输出序列化网络帧
func (s *GameSession) SendPacket(pkt *protocol.Packet) error {
	if pkt == nil {
		return nil
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return protocol.WriteFrame(s.conn, pkt)
}

// SendSystemNotice 向客户端推送屏幕浮动公告或系统提示横幅
func (s *GameSession) SendSystemNotice(msg string) {
	pkt := protocol.NewPacket(protocol.OpSystemNotice)
	pkt.AddInt(0)
	pkt.AddInt(0)
	pkt.AddString(msg)
	pkt.AddInt(0)
	_ = s.SendPacket(pkt)
}

// Dispatch 游戏核心调度器，按协议操作码分流处理全部客户端请求
func (s *GameSession) Dispatch(pkt *protocol.Packet) {
	if pkt == nil {
		return
	}

	switch pkt.OpCode {
	case protocol.OpHeartbeat:
		s.handleHeartbeat(pkt)

	case protocol.OpLoginGateway:
		s.handleTicketAuth(pkt)

	case protocol.OpSectDescription:
		s.handleSectDescription(pkt)

	case protocol.OpCreateCharacter:
		s.handleCreateCharacter(pkt)

	case protocol.OpSelectCharacter:
		s.handleSelectCharacter(pkt)

	case protocol.OpMovement:
		s.handleMovement(pkt)

	case protocol.OpAllocatePoints:
		s.handleAllocatePoints(pkt)

	case protocol.OpManualLevelUp:
		s.handleManualLevelUp(pkt)

	case protocol.OpPlayerBaseData:
		s.handlePlayerBaseDataQuery(pkt)

	case protocol.OpSkillPacket:
		s.handleSkillPacket(pkt)

	case protocol.OpUIForm:
		s.handleUIForm(pkt)

	case protocol.OpCameraAnchor:
		s.handleCameraAnchor(pkt)

	case protocol.OpSceneResource:
		s.handleSceneResource(pkt)

	case protocol.OpAnnouncementQuery:
		s.handleAnnouncementQuery(pkt)

	default:
		log.Printf("[GameDispatcher] 收到操作码 %d 暂未实现特殊业务响应，予以安全忽略", pkt.OpCode)
	}
}

// handleHeartbeat 网络心跳处理，原样回传保活时间戳
func (s *GameSession) handleHeartbeat(pkt *protocol.Packet) {
	_ = s.SendPacket(pkt)
}

// handleSectDescription 处理门派资料与推荐加点说明查询（OpCode 1602）
func (s *GameSession) handleSectDescription(pkt *protocol.Packet) {
	if s.stage != StageRoleSelect {
		return
	}

	sectIDVal, ok := pkt.GetInteger(1)
	if !ok {
		if v, ok0 := pkt.GetInteger(0); ok0 {
			sectIDVal = v
		} else {
			return
		}
	}

	sectID := int(sectIDVal)
	desc := SectDescription(sectID)

	resp := protocol.NewPacket(protocol.OpSectDescription)
	resp.AddByte(1)
	resp.AddInt(int32(sectID))
	resp.AddString(desc)
	resp.AddInt(0)

	_ = s.SendPacket(resp)
}

// handleTicketAuth 接收 HTTP 5911 登录颁发的 Ticket 并核验凭据
func (s *GameSession) handleTicketAuth(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageAuthWait {
		return
	}

	if len(pkt.Elements) < 2 {
		s.SendSystemNotice("登录凭据格式不完整。")
		return
	}

	var accountID int64
	if v, ok := pkt.GetInt(0); ok {
		accountID = int64(v)
	}
	ticket, ok := pkt.GetInt(1)
	if !ok || ticket <= 0 {
		s.SendSystemNotice("登录门票无效。")
		return
	}

	acc, verified := user.VerifyTicket(ticket)
	if !verified || acc == nil || (accountID > 0 && acc.AccountID != accountID) {
		s.SendSystemNotice("门票验证未通过或已过期，请重新登录。")
		_ = s.conn.Close()
		return
	}

	s.accountID = acc.AccountID
	s.username = acc.Username
	s.stage = StageRoleSelect

	log.Printf("[GameDispatcher] 账号 %s (ID: %d) TCP 门票校验通过，进入选角阶段", s.username, s.accountID)
	s.sendCharacterList()
}

// sendCharacterList 检索并向客户端推送当前账号下的角色列表（最多 3 个槽位）
func (s *GameSession) sendCharacterList() {
	store := GlobalStore
	if store == nil || s.accountID <= 0 {
		return
	}

	summaries, err := store.GetAccountCharacters(s.accountID)
	if err != nil {
		s.SendSystemNotice("获取角色列表失败，请稍后重试。")
		return
	}

	// 若当前账号尚无角色，引导客户端打开创角初始面板
	if len(summaries) == 0 {
		guidePkt := protocol.NewPacket(protocol.OpOpenCreationUI)
		guidePkt.AddString(s.username)
		_ = s.SendPacket(guidePkt)
		return
	}

	// 组装协议 1080 标准角色列表封包
	resp := protocol.NewPacket(protocol.OpCharacterList)
	resp.AddByte(int8(len(summaries)))

	for _, sm := range summaries {
		hairID := ResolveAvatarID(sm.SpriteID, sm.Gender)

		resp.AddInt(sm.CharID)
		resp.AddInt(int32(sm.Level))
		resp.AddInt(sm.SpriteID)
		resp.AddByte(sm.Gender)
		resp.AddShort(sm.SectID)
		resp.AddString(sm.Name)
		resp.AddByte(sm.SlotIndex)

		// 客户端为每个槽位预留 15 个扩展字段，其中第 8 项（extra 7，全局第 15 项）承载发饰与头像编号
		for extra := 0; extra < 15; extra++ {
			if extra == 7 {
				resp.AddInt(hairID)
			} else {
				resp.AddInt(0)
			}
		}
	}

	_ = s.SendPacket(resp)
}

// handleCreateCharacter 处理客户端创建新角色请求（OpCode 1001）
func (s *GameSession) handleCreateCharacter(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	store := GlobalStore
	if s.stage != StageRoleSelect || store == nil {
		s.SendSystemNotice("请停留在选角页面进行创角。")
		return
	}

	name, ok := pkt.GetString(0)
	if !ok || name == "" {
		s.SendSystemNotice("角色名称不合规。")
		return
	}

	rawModel, _ := pkt.GetInteger(1)
	rawSect, _ := pkt.GetInteger(2)
	rawAvatar, _ := pkt.GetInteger(3)

	var (
		spriteID int32
		avatarID int32
		gender   int8
		sectID   int16 = int16(rawSect)
	)

	if rawSect <= 0 {
		sectID = 41 // 默认蜀山人族
	}

	// 若原始传值是客户端标准 modelCode (1..8)，按权威映射表解析
	if rawModel >= 1 && rawModel <= 8 {
		appDef := Appearances[rawModel-1]
		spriteID = appDef.SpriteID
		avatarID = appDef.AvatarID
		gender = appDef.Gender
		// 若 sectID 仅提供了门派编号 1..8，则补全个位种族码
		if sectID <= 8 {
			sectID = int16(sectID*10 + int16(appDef.Race))
		}
	} else if rawModel >= 100000 {
		// 客户端直接提供了高位资源 ID（如 100411, 200422）
		spriteID = int32(rawModel)
		gender = int8(rawAvatar)
		if gender != 0 && gender != 1 {
			if spriteID >= 200000 {
				gender = 0
			} else {
				gender = 1
			}
		}
		avatarID = ResolveAvatarID(spriteID, gender)
	} else {
		// 容错兜底：默认蜀山人族剑侠
		spriteID = 100411
		avatarID = 11
		gender = 1
	}

	// 槽位选择：若客户端提供了指定槽位则校验，否则自动分配第一个空闲槽位
	slotIndex := int8(-1)
	if len(pkt.Elements) >= 8 {
		if sVal, ok := pkt.GetInteger(7); ok && sVal >= 0 && sVal <= 2 {
			slotIndex = int8(sVal)
		}
	}

	existing, err := store.GetAccountCharacters(s.accountID)
	if err != nil {
		s.SendSystemNotice("查询槽位失败。")
		return
	}
	if len(existing) >= 3 {
		s.SendSystemNotice("当前账号角色槽位已满（最多容纳 3 个角色）。")
		return
	}

	if slotIndex < 0 {
		occupied := make(map[int8]bool)
		for _, ex := range existing {
			occupied[ex.SlotIndex] = true
		}
		for i := int8(0); i <= 2; i++ {
			if !occupied[i] {
				slotIndex = i
				break
			}
		}
	}

	p := NewPlayer(s.conn, s.accountID, slotIndex, 0, name, sectID, gender, spriteID)
	p.HairID = avatarID
	rec, err := p.ToRecord()
	if err != nil {
		s.SendSystemNotice("生成角色快照失败。")
		return
	}

	createdRec, err := store.CreateCharacter(s.accountID, slotIndex, rec)
	if err != nil {
		if errors.Is(err, storage.ErrDuplicateCharName) {
			s.SendSystemNotice("该角色名已被其他玩家占用。")
		} else {
			s.SendSystemNotice("角色创建失败，请稍后重试。")
		}
		return
	}

	p.CharID = createdRec.CharID
	s.SendSystemNotice(fmt.Sprintf("角色 %s 创建成功！", p.Name))
	s.sendCharacterList()
}

// handleSelectCharacter 处理选角与踏入世界或角色删除（OpCode 1081）
func (s *GameSession) handleSelectCharacter(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	store := GlobalStore
	if s.stage != StageRoleSelect || store == nil {
		return
	}

	charIDVal, ok := pkt.GetInteger(0)
	if !ok || charIDVal <= 0 {
		s.SendSystemNotice("所选角色编号无效。")
		return
	}
	charID := int32(charIDVal)

	// 校验是否为角色删除操作（操作动作码 1）
	if len(pkt.Elements) >= 2 {
		if action, ok := pkt.GetInteger(1); ok && action == 1 {
			if err := store.DeleteCharacter(s.accountID, charID); err != nil {
				s.SendSystemNotice("删除角色失败。")
			} else {
				s.SendSystemNotice("角色删除成功。")
				s.sendCharacterList()
			}
			return
		}
	}

	rec, err := store.GetCharacter(charID)
	if err != nil || rec == nil || rec.AccountID != s.accountID {
		s.SendSystemNotice("角色不存在或不属于当前账号。")
		return
	}

	player, err := NewPlayerFromRecord(rec)
	if err != nil {
		s.SendSystemNotice("加载角色属性失败。")
		return
	}

	player.Conn = s.conn

	// 注册到在线管理器（若同一账号在其他端在线，将触发自动顶号剔除旧连接）
	OnlinePlayers.OnPlayerLogin(s.accountID, player)

	// 选定并装载目标地图场景（默认降落至长安城一线）
	targetMapID := player.MapID
	if targetMapID <= 0 {
		targetMapID = tw_map.ChanganMapID
	}
	scene, ok := GlobalMaps.GetMap(targetMapID)
	if !ok {
		scene, _ = GlobalMaps.GetMap(tw_map.ChanganMapID)
	}

	s.player = player
	s.scene = scene
	s.sceneReady = false
	s.stage = StageInWorld

	log.Printf("[GameDispatcher] 玩家 %s (ID: %d) 正式进入场景: %s (MapID: %d, 坐标: %d, %d)",
		player.Name, player.CharID, scene.MapName, scene.MapID, player.X, player.Y)

	// 下发地图场景元数据（OpCode 1110）
	s.sendMapInfo(scene.MapID, scene.MapName)

	// 下发全套角色初始核心状态底包（OpCode 1006 SubCmd 2）
	s.sendPlayerBaseData(player)

	// 部署并下发场景中的全部常驻 NPC（OpCode 2030）
	s.sendMapNPCs()

	// 下发角色基础外观与武器手持图层（OpCode 1603）
	s.sendPlayerAppearance()

	// 确认并同步初始站位坐标（OpCode 1005）
	s.sendMovement(player.CharID, player.X, player.Y, scene.MapID)
}

// sendMapNPCs 向客户端下发当前地图中的全部交互 NPC（OpCode 2030）
func (s *GameSession) sendMapNPCs() {
	if s.scene == nil {
		return
	}
	for _, npc := range s.scene.NPCs {
		pkt := protocol.NewPacket(protocol.OpNPCData)
		pkt.AddInt(npc.ID)
		pkt.AddShort(npc.X)
		pkt.AddShort(npc.Y)
		pkt.AddInt(npc.ModelID)
		pkt.AddShort(npc.InteractionType)
		pkt.AddShort(npc.WeaponClass)
		pkt.AddString(npc.Name)
		pkt.AddInt(0)
		pkt.AddInt(0)
		pkt.AddInt(0)
		pkt.AddByte(0)
		pkt.AddInt(0)
		pkt.AddInt(0)
		pkt.AddShort(4)
		pkt.AddByte(int8(len(npc.Parts)))
		for _, part := range npc.Parts {
			pkt.AddByte(part.Slot)
			pkt.AddInt(part.ImageID)
		}
		_ = s.SendPacket(pkt)
	}
}

// sendPlayerAppearance 下发角色外观图层与手持武器装配（OpCode 1603）
func (s *GameSession) sendPlayerAppearance() {
	if s.player == nil {
		return
	}
	charID := s.player.CharID

	// 羽翼动态外显图层
	wingPkt := protocol.NewPacket(protocol.OpAppearance)
	wingPkt.AddByte(1)
	wingPkt.AddInt(charID)
	wingPkt.AddByte(0)
	wingPkt.AddByte(3)
	wingPkt.AddByte(17)       // 翅膀主图层
	wingPkt.AddInt(9010000)   // 主羽翼切片
	wingPkt.AddByte(40)       // 镜像图层
	wingPkt.AddInt(9010000)   // 镜像羽翼切片
	wingPkt.AddByte(41)       // 强调色图层
	wingPkt.AddInt(9020000)   // 辅助羽翼切片
	wingPkt.AddByte(0)
	_ = s.SendPacket(wingPkt)

	// 武器外观图层
	weaponImageID := StarterWeaponWorldImage(int(s.player.SectCode))
	weaponPkt := protocol.NewPacket(protocol.OpAppearance)
	weaponPkt.AddByte(1)
	weaponPkt.AddInt(charID)
	weaponPkt.AddByte(4)      // 武器挂载槽位
	weaponPkt.AddByte(1)
	weaponPkt.AddByte(13)     // 武器外显部件
	weaponPkt.AddInt(weaponImageID)
	weaponPkt.AddByte(0)
	_ = s.SendPacket(weaponPkt)
}

// sendMapInfo 下发当前所在场景编号与冠名（OpCode 1110）
func (s *GameSession) sendMapInfo(mapID int32, mapName string) {
	pkt := protocol.NewPacket(protocol.OpMapInfo)
	pkt.AddInt(mapID)
	pkt.AddInt(0)
	pkt.AddInt(mapID)
	pkt.AddString(mapName)
	_ = s.SendPacket(pkt)
}

// sendPlayerBaseData 下发角色全套生命能量与核心资产数据（OpCode 1006 SubCmd 2）
func (s *GameSession) sendPlayerBaseData(p *Player) {
	resp := protocol.NewPacket(protocol.OpPlayerBaseData)
	resp.AddByte(2) // SubCmd = 2
	resp.AddShort(p.SectID)
	resp.AddInt(p.CharID)
	resp.AddInt(p.SpriteID)
	resp.AddString(p.Name)
	resp.AddByte(p.Level)
	resp.AddByte(p.SectCode)
	resp.AddInt(0)
	resp.AddShort(p.SectID)
	resp.AddShort(0)
	resp.AddInt(p.HP)
	resp.AddInt(p.TotalStats.MaxHP)
	resp.AddInt(p.MP)
	resp.AddInt(p.TotalStats.MaxMP)
	resp.AddShort(p.SP)
	resp.AddInt(int32(p.Wealth.SilverCoins))
	resp.AddInt(0)
	resp.AddInt(p.Wealth.ImmortalCrystals)
	resp.AddInt(0)
	resp.AddInt(0)
	resp.AddString(p.Title)
	resp.AddByte(1)
	resp.AddByte(p.PK.Mode)

	for i := 23; i <= 25; i++ {
		resp.AddInt(0)
	}
	resp.AddByte(p.RealmBadge)
	for i := 27; i <= 34; i++ {
		resp.AddInt(0)
	}

	resp.AddShort(p.X)
	resp.AddShort(p.Y)
	resp.AddInt(0)
	resp.AddInt(0)
	resp.AddByte(p.RealmBadge)
	resp.AddInt(int32(p.Wealth.ReserveCoins))
	resp.AddByte(0)
	resp.AddString("")
	resp.AddShort(120)
	resp.AddByte(0)
	resp.AddInt(0)
	resp.AddByte(0)
	resp.AddByte(1)

	for i := 48; i <= 55; i++ {
		resp.AddInt(0)
	}

	_ = s.SendPacket(resp)
}

// sendMovement 下发角色坐标移动同步包（OpCode 1005）
func (s *GameSession) sendMovement(charID int32, x, y int16, mapID int32) {
	moveResp := protocol.NewPacket(protocol.OpMovement)
	moveResp.AddInt(charID)
	moveResp.AddByte(0)
	moveResp.AddByte(0)
	moveResp.AddShort(x)
	moveResp.AddShort(y)
	moveResp.AddInt(mapID)
	_ = s.SendPacket(moveResp)
}

// sendMovementCorrection 下发坐标修正强制定位包（OpCode 1005 by=3）
func (s *GameSession) sendMovementCorrection(charID int32, x, y int16, mapID int32) {
	moveResp := protocol.NewPacket(protocol.OpMovement)
	moveResp.AddInt(charID)
	moveResp.AddByte(0)
	moveResp.AddByte(3)
	moveResp.AddShort(x)
	moveResp.AddShort(y)
	moveResp.AddInt(mapID)
	_ = s.SendPacket(moveResp)
}

// handleMovement 校验并处理角色大地图行走与碰撞
func (s *GameSession) handleMovement(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil || s.scene == nil {
		return
	}

	if len(pkt.Elements) < 5 {
		return
	}

	targetX, okX := pkt.GetShort(3)
	targetY, okY := pkt.GetShort(4)
	if !okX || !okY {
		return
	}

	// 物理碰撞校验：不可向障碍硬岩或绝境迈进
	if s.scene.IsObstacle(targetX, targetY) {
		return
	}

	s.player.X = targetX
	s.player.Y = targetY

	// 检查是否踩中传送门跳点
	if portal, ok := s.scene.GetPortal(targetX, targetY); ok {
		log.Printf("[GameDispatcher] 玩家 %s 触动传送阵 [%s] -> 地图 %d (%d, %d)",
			s.player.Name, portal.PortalName, portal.TargetMapID, portal.TargetX, portal.TargetY)
		s.switchMap(portal.TargetMapID, portal.TargetX, portal.TargetY)
		return
	}

	s.sendMovement(s.player.CharID, targetX, targetY, s.scene.MapID)
}

// switchMap 执行角色跨场景切图转场
func (s *GameSession) switchMap(targetMapID int32, targetX, targetY int16) {
	newScene, ok := GlobalMaps.GetMap(targetMapID)
	if !ok {
		s.SendSystemNotice("目标场景未开放。")
		return
	}

	s.sceneReady = false
	s.player.MapID = targetMapID
	s.player.X = targetX
	s.player.Y = targetY
	s.scene = newScene

	s.sendMapInfo(newScene.MapID, newScene.MapName)
	s.sendMovement(s.player.CharID, targetX, targetY, targetMapID)
	s.sendMapPortals()
	s.sendMapNPCs()
	s.sendCameraAnchor(137)
}

// handleCameraAnchor 处理客户端镜头定位请求、场景瓦片加载完成回调与传送阵踏入（OpCode 1010）
func (s *GameSession) handleCameraAnchor(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil {
		return
	}

	subCmd := int16(137)
	if len(pkt.Elements) >= 7 {
		if sc, ok := pkt.GetInteger(6); ok {
			subCmd = int16(sc)
		}
	}

	if subCmd == 105 {
		if s.sceneReady {
			return
		}
		s.sceneReady = true
		log.Printf("[GameDispatcher] 玩家 %s (ID: %d) 地图图面渲染完毕回报 (SubCmd 105)，部署传送阵与实体",
			s.player.Name, s.player.CharID)
		s.sendMapPortals()
		s.sendMapNPCs()
		s.SendSystemNotice("恭迎仙友降临天问修真仙境！世间万安！")
		return
	}

	if subCmd == 130 && len(pkt.Elements) >= 6 {
		targetMapID := int32(0)
		if v, ok := pkt.GetInteger(5); ok {
			targetMapID = int32(v)
		}
		targetX, targetY := int16(41), int16(40)
		if targetMapID == 3 {
			targetX, targetY = 12, 12
		} else if targetMapID == 4 {
			targetX, targetY = 8, 8
		}
		log.Printf("[GameDispatcher] 玩家 %s 踏入传送光阵 (SubCmd 130) -> 目标地图: %d", s.player.Name, targetMapID)
		s.switchMap(targetMapID, targetX, targetY)
		return
	}

	if subCmd == 137 {
		return
	}

	s.sendCameraAnchor(subCmd)
}

// sendCameraAnchor 确认并同步玩家相机镜头锚点，消除黑屏并释放操控锁（OpCode 1010）
func (s *GameSession) sendCameraAnchor(subCmd int16) {
	if s.player == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpCameraAnchor)
	pkt.AddInt(0)
	pkt.AddInt(s.player.CharID)
	pkt.AddShort(s.player.X)
	pkt.AddShort(s.player.Y)
	pkt.AddShort(0)
	pkt.AddInt(0)
	pkt.AddShort(subCmd)
	_ = s.SendPacket(pkt)
}

// handleSceneResource 处理场景图元、碰撞网格与瓦片资源的下发（OpCode 1617）
func (s *GameSession) handleSceneResource(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil {
		return
	}

	scene := s.scene
	if scene == nil {
		scene, _ = GlobalMaps.GetMap(tw_map.ChanganMapID)
		s.scene = scene
	}

	log.Printf("[GameDispatcher] 正在为玩家 %s (ID: %d) 下发场景瓦片与阻碍物理数据: %s (MapID: %d)",
		s.player.Name, s.player.CharID, scene.MapName, scene.MapID)

	resp1617 := protocol.NewPacket(protocol.OpSceneResource)
	resp1617.AddShort(1)
	resp1617.AddInt(0)
	resp1617.AddString(scene.FormatToProtocol1617String())
	_ = s.SendPacket(resp1617)

	zipC, zipG := tw_map.GenerateSyntheticMapAssets(scene)
	resp1407C := protocol.NewPacket(protocol.OpMapAssets).AddByte(12).AddByte(0).AddBytes(zipC)
	_ = s.SendPacket(resp1407C)

	resp1407G := protocol.NewPacket(protocol.OpMapAssets).AddByte(16).AddByte(0).AddBytes(zipG)
	_ = s.SendPacket(resp1407G)

	s.sendMapPortals()
	s.sendCameraAnchor(137)
}

// sendMapPortals 向客户端下发当前地图中所有传送阵法光标与落地点（OpCode 1126 SubCmd 0）
func (s *GameSession) sendMapPortals() {
	if s.scene == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpMapPortals)
	pkt.AddByte(0)
	pkt.AddByte(int8(len(s.scene.Portals)))
	for _, p := range s.scene.Portals {
		pkt.AddByte(int8(p.TargetMapID))
		pkt.AddShort(p.SourceX)
		pkt.AddShort(p.SourceY)
		pkt.AddShort(0)
	}
	_ = s.SendPacket(pkt)
}

// handleAnnouncementQuery 处理客户端公告传音或信道开关（OpCode 1528）
func (s *GameSession) handleAnnouncementQuery(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(pkt.Elements) == 3 {
		if subCmd, ok := pkt.GetInteger(0); ok && subCmd == 1 {
			return
		}
	}

	resp1 := protocol.NewPacket(protocol.OpAnnouncementResp)
	resp1.AddByte(2)
	resp1.AddString("恭迎天问仙友降临仙境！世间万安！")
	_ = s.SendPacket(resp1)

	resp2 := protocol.NewPacket(protocol.OpAnnouncementResp)
	resp2.AddByte(3)
	_ = s.SendPacket(resp2)
}

// parseStatAllocationPacket 兼容原生 7 字段与标准 6 字段加点网络封包
func parseStatAllocationPacket(pkt *protocol.Packet, currentCharID int32) (spec int8, str, def, vit, intel, agi int16, ok bool) {
	if pkt == nil {
		return 0, 0, 0, 0, 0, 0, false
	}
	if len(pkt.Elements) == 7 {
		charID, ok1 := pkt.GetInteger(0)
		if !ok1 || int32(charID) != currentCharID {
			return 0, 0, 0, 0, 0, 0, false
		}
		specCode, ok2 := pkt.GetInteger(1)
		if !ok2 {
			return 0, 0, 0, 0, 0, 0, false
		}
		switch specCode {
		case 1:
			spec = 0
		case 3:
			spec = 1
		case 0:
			spec = 0
		default:
			return 0, 0, 0, 0, 0, 0, false
		}
		vals := make([]int16, 5)
		for i := 0; i < 5; i++ {
			v, ok := pkt.GetInteger(i + 2)
			if !ok || v < 0 || v > 32767 {
				return 0, 0, 0, 0, 0, 0, false
			}
			vals[i] = int16(v)
		}
		return spec, vals[0], vals[1], vals[2], vals[3], vals[4], true
	} else if len(pkt.Elements) == 6 {
		specVal, ok := pkt.GetInteger(0)
		if !ok || (specVal != 0 && specVal != 1) {
			return 0, 0, 0, 0, 0, 0, false
		}
		spec = int8(specVal)
		vals := make([]int16, 5)
		for i := 0; i < 5; i++ {
			v, ok := pkt.GetInteger(i + 1)
			if !ok || v < 0 || v > 32767 {
				return 0, 0, 0, 0, 0, 0, false
			}
			vals[i] = int16(v)
		}
		return spec, vals[0], vals[1], vals[2], vals[3], vals[4], true
	}
	return 0, 0, 0, 0, 0, 0, false
}

// handleAllocatePoints 处理玩家自由潜能点分配（OpCode 1128）
func (s *GameSession) handleAllocatePoints(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil {
		return
	}

	spec, str, def, vit, intel, agi, ok := parseStatAllocationPacket(pkt, s.player.CharID)
	if !ok {
		s.SendSystemNotice("加点数据格式无效。")
		s.sendCharacterAttributesPanel()
		return
	}

	if err := s.player.AllocatePoints(spec, str, def, vit, intel, agi); err != nil {
		s.SendSystemNotice(err.Error())
		s.sendCharacterAttributesPanel()
		return
	}

	if GlobalStore != nil {
		if rec, err := s.player.ToRecord(); err == nil {
			if err := GlobalStore.SaveCharacter(rec); err == nil {
				s.player.Revision = rec.Revision
			}
		}
	}

	s.SendSystemNotice("属性加点成功！")
	s.sendCharacterAttributesPanel()
}

type levelUpSnapshot struct {
	maxHP   int32
	physAtk int32
	physDef int32
	magAtk  int32
	magDef  int32
	speed   int32
}

func captureLevelUpSnapshot(p *Player) levelUpSnapshot {
	if p == nil {
		return levelUpSnapshot{}
	}
	return levelUpSnapshot{
		maxHP:   p.TotalStats.MaxHP,
		physAtk: p.TotalStats.PhysAtk,
		physDef: p.TotalStats.PhysDef,
		magAtk:  p.TotalStats.MagAtk,
		magDef:  p.TotalStats.MagDef,
		speed:   int32(p.TotalStats.Speed),
	}
}

func levelUpDelta(after, before int32) int16 {
	d := after - before
	if d < 0 {
		return 0
	}
	if d > 32767 {
		return 32767
	}
	return int16(d)
}

func newCharacterLevelUpResultPacket(charID int32, before, after levelUpSnapshot) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpManualLevelUp)
	pkt.AddInt(charID)
	pkt.AddShort(0)
	pkt.AddShort(0)
	pkt.AddShort(levelUpDelta(after.maxHP, before.maxHP))
	pkt.AddShort(0)
	pkt.AddShort(levelUpDelta(after.physAtk, before.physAtk))
	pkt.AddShort(levelUpDelta(after.physDef, before.physDef))
	pkt.AddShort(levelUpDelta(after.speed, before.speed))
	pkt.AddShort(0)
	pkt.AddShort(0)
	pkt.AddShort(levelUpDelta(after.magAtk, before.magAtk))
	pkt.AddShort(levelUpDelta(after.magDef, before.magDef))
	return pkt
}

// handleManualLevelUp 处理角色手动点击升级突破（OpCode 1129）
func (s *GameSession) handleManualLevelUp(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil {
		return
	}

	p := s.player
	if p.Level >= 120 {
		s.SendSystemNotice("角色已达到最高等级上限（120级），无法继续升级。")
		s.sendCharacterAttributesPanel()
		return
	}

	reqExp := ExperienceRequiredForLevel(int(p.Level))
	if p.Exp < reqExp {
		shortage := reqExp - p.Exp
		s.SendSystemNotice(fmt.Sprintf("修为经验不足，升到 %d 级还差 %d 点。当前经验 %d/%d", p.Level+1, shortage, p.Exp, reqExp))
		s.sendCharacterAttributesPanel()
		return
	}

	p.Exp -= reqExp
	before := captureLevelUpSnapshot(p)
	p.LevelUp()
	after := captureLevelUpSnapshot(p)

	if GlobalStore != nil {
		if rec, err := p.ToRecord(); err == nil {
			if err := GlobalStore.SaveCharacter(rec); err == nil {
				p.Revision = rec.Revision
			}
		}
	}

	_ = s.SendPacket(newCharacterLevelUpResultPacket(p.CharID, before, after))
	s.sendCharacterAttributesPanel()
	s.SendSystemNotice(fmt.Sprintf("恭喜升级！当前等级: %d 级，获得 5 点自由属性点！", p.Level))
}

// sendCharacterAttributesPanel 下发角色加点属性面板与动态排版文本（OpCode 1006 SubCmd 1 与 OpCode 2500）
func (s *GameSession) sendCharacterAttributesPanel() {
	if s.player == nil {
		return
	}
	p := s.player
	p.RecalculateStats()

	specUnlocked := int8(0)
	if p.Build.SpecUnlocked {
		specUnlocked = 1
	}

	attrResp := protocol.NewPacket(protocol.OpPlayerBaseData)
	attrResp.AddByte(1) // 属性面板子指令 1
	attrResp.AddInt(p.CharID)
	attrResp.AddByte(p.Level)
	attrResp.AddShort(p.Build.BuildOne.Strength)
	attrResp.AddShort(p.Build.BuildOne.Defense)
	attrResp.AddShort(p.Build.BuildOne.Vitality)
	attrResp.AddShort(p.Build.BuildOne.Intellect)
	attrResp.AddShort(p.Build.BuildOne.Agility)
	attrResp.AddShort(p.Build.BuildOne.UnassignedPoints)
	attrResp.AddShort(p.Build.EquipmentBonus.Strength)
	attrResp.AddShort(p.Build.EquipmentBonus.Defense)
	attrResp.AddShort(p.Build.EquipmentBonus.Vitality)
	attrResp.AddShort(p.Build.EquipmentBonus.Intellect)
	attrResp.AddShort(p.Build.EquipmentBonus.Agility)
	attrResp.AddInt(p.TotalStats.PhysAtk)
	attrResp.AddShort(p.Build.BuildTwo.Strength)
	attrResp.AddShort(p.Build.BuildTwo.Defense)
	attrResp.AddShort(p.Build.BuildTwo.Vitality)
	attrResp.AddShort(p.Build.BuildTwo.Intellect)
	attrResp.AddShort(p.Build.BuildTwo.Agility)
	attrResp.AddShort(p.Build.BuildTwo.UnassignedPoints)
	attrResp.AddByte(p.Build.ActiveSpec)
	attrResp.AddByte(specUnlocked)
	attrResp.AddInt(0)
	attrResp.AddInt(0)
	attrResp.AddInt(0)
	_ = s.SendPacket(attrResp)

	headerText := fmt.Sprintf("0　　%s@%d@10_@0%s_@0%s", p.Name, p.CharID, p.RaceName(), p.SectName())
	tabStrings := p.FormatAttributeTabStrings()

	uiResp := protocol.NewPacket(protocol.OpUITextInjector)
	uiResp.AddByte(0)
	uiResp.AddInt(8021) // 顶部姓名、种族与门派展示表单
	uiResp.AddShort(1)
	uiResp.AddString(headerText)
	uiResp.AddInt(8005) // 右侧四大属性页签纯文本展示区
	uiResp.AddShort(int16(len(tabStrings)))
	for _, tabStr := range tabStrings {
		uiResp.AddString(tabStr)
	}
	_ = s.SendPacket(uiResp)
}

// handlePlayerBaseDataQuery 处理角色核心数据与属性面板查询（OpCode 1006）
func (s *GameSession) handlePlayerBaseDataQuery(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil {
		return
	}

	subCmd := int8(-1)
	if len(pkt.Elements) >= 1 {
		if b, ok := pkt.GetByte(0); ok {
			subCmd = b
		} else if val, ok := pkt.GetInteger(0); ok {
			subCmd = int8(val)
		}
	}

	// 客户端打开或刷新人物属性面板（SubCmd 0 或 1）
	if subCmd == 1 || subCmd == 0 || len(pkt.Elements) == 0 {
		s.sendCharacterAttributesPanel()
		return
	}

	s.player.RecalculateStats()
	s.sendPlayerBaseData(s.player)
}

// Close 安全注销玩家在线状态、异步保存持久化数据并关闭 Socket
func (s *GameSession) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return
	}
	s.closed = true
	s.stage = StageClosed

	if s.player != nil && s.accountID > 0 {
		OnlinePlayers.OnPlayerLogout(s.accountID)

		store := GlobalStore
		if store != nil {
			s.player.LastSaveTime = time.Now().UnixMilli()
			if rec, err := s.player.ToRecord(); err == nil {
				if err := store.SaveCharacter(rec); err != nil {
					log.Printf("[GameSession] 玩家 %s 下线存档失败: %v", s.player.Name, err)
				} else {
					log.Printf("[GameSession] 玩家 %s (ID: %d) 下线数据自动保存成功", s.player.Name, s.player.CharID)
				}
			}
		}
	}

	_ = s.conn.Close()
}
