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
	conn      net.Conn
	stage     SessionStage
	accountID int64
	username  string
	player    *Player
	scene     *tw_map.MapScene
	mu        sync.Mutex
	writeMu   sync.Mutex
	closed    bool
}

// NewGameSession 为新接入的 TCP 连接创建会话实体
func NewGameSession(conn net.Conn) *GameSession {
	return &GameSession{
		conn:  conn,
		stage: StageHandshake,
	}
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

	case protocol.OpCreateCharacter:
		s.handleCreateCharacter(pkt)

	case protocol.OpSelectCharacter:
		s.handleSelectCharacter(pkt)

	case protocol.OpMovement:
		s.handleMovement(pkt)

	case protocol.OpAllocatePoints:
		s.handleAllocatePoints(pkt)

	case protocol.OpPlayerBaseData:
		s.handlePlayerBaseDataQuery(pkt)

	default:
		log.Printf("[GameDispatcher] 收到操作码 %d 暂未实现特殊业务响应，予以安全忽略", pkt.OpCode)
	}
}

// handleHeartbeat 网络心跳处理，原样回传保活时间戳
func (s *GameSession) handleHeartbeat(pkt *protocol.Packet) {
	_ = s.SendPacket(pkt)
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
		resp.AddInt(sm.CharID)
		resp.AddInt(int32(sm.Level))
		resp.AddInt(sm.SpriteID)
		resp.AddByte(sm.Gender)
		resp.AddShort(sm.SectID)
		resp.AddString(sm.Name)
		resp.AddByte(sm.SlotIndex)

		// 客户端为每个槽位预留 15 个扩展字段
		for extra := 0; extra < 15; extra++ {
			resp.AddInt(0)
		}
	}

	_ = s.SendPacket(resp)
}

// handleCreateCharacter 处理客户端创建新角色请求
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

	sectIDVal, ok := pkt.GetShort(2)
	if !ok {
		sectIDVal = 41 // 默认蜀山人族
	}

	genderVal, ok := pkt.GetByte(3)
	if !ok {
		genderVal = 1 // 默认男性
	}

	spriteVal, ok := pkt.GetInt(1)
	if !ok || spriteVal == 0 {
		spriteVal = 1001
	}

	// 槽位选择：若客户端提供了指定槽位则校验，否则自动分配第一个空闲槽位
	slotIndex := int8(-1)
	if len(pkt.Elements) >= 8 {
		if sVal, ok := pkt.GetByte(7); ok && sVal >= 0 && sVal <= 2 {
			slotIndex = sVal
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

	p := NewPlayer(s.conn, s.accountID, slotIndex, 0, name, sectIDVal, genderVal, spriteVal)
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

// handleSelectCharacter 处理选角并正式踏入游戏世界
func (s *GameSession) handleSelectCharacter(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	store := GlobalStore
	if s.stage != StageRoleSelect || store == nil {
		return
	}

	charID, ok := pkt.GetInt(0)
	if !ok || charID <= 0 {
		s.SendSystemNotice("所选角色编号无效。")
		return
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
	s.stage = StageInWorld

	log.Printf("[GameDispatcher] 玩家 %s (ID: %d) 正式进入场景: %s (MapID: %d, 坐标: %d, %d)",
		player.Name, player.CharID, scene.MapName, scene.MapID, player.X, player.Y)

	// 下发地图场景元数据（OpCode 1110）
	s.sendMapInfo(scene.MapID, scene.MapName)

	// 下发全套角色初始核心状态底包（OpCode 1006 SubCmd 2）
	s.sendPlayerBaseData(player)

	// 确认并同步初始站位坐标（OpCode 1005）
	s.sendMovement(player.CharID, player.X, player.Y, scene.MapID)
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

	s.player.MapID = targetMapID
	s.player.X = targetX
	s.player.Y = targetY
	s.scene = newScene

	s.sendMapInfo(newScene.MapID, newScene.MapName)
	s.sendMovement(s.player.CharID, targetX, targetY, targetMapID)
}

// handleAllocatePoints 处理玩家自由潜能点分配（OpCode 1128）
func (s *GameSession) handleAllocatePoints(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil {
		return
	}

	spec, _ := pkt.GetByte(0)
	str, _ := pkt.GetShort(1)
	def, _ := pkt.GetShort(2)
	vit, _ := pkt.GetShort(3)
	intel, _ := pkt.GetShort(4)
	agi, _ := pkt.GetShort(5)

	if err := s.player.AllocatePoints(spec, str, def, vit, intel, agi); err != nil {
		s.SendSystemNotice(err.Error())
		return
	}

	// 即时持久化保存加点结果
	if GlobalStore != nil {
		if rec, err := s.player.ToRecord(); err == nil {
			if err := GlobalStore.SaveCharacter(rec); err == nil {
				s.player.Revision = rec.Revision
			}
		}
	}

	s.SendSystemNotice("属性加点成功！")
	s.sendPlayerBaseData(s.player)
}

// handlePlayerBaseDataQuery 处理玩家主动查询或刷新属性请求（OpCode 1006）
func (s *GameSession) handlePlayerBaseDataQuery(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil {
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
