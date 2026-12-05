package app

import (
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"tw_wind/config"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/npc"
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

	sessionHandshakeTimeout = 15 * time.Second
	sessionIdleTimeout      = 5 * time.Minute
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

var nextGameSessionID uint64

// GameSession 代表单个 TCP 长连接会话，维持玩家即时状态机与数据交互
type GameSession struct {
	id                uint64
	conn              net.Conn
	stage             SessionStage
	accountID         int64
	accountStatus     int8
	username          string
	player            *Player
	scene             *tw_map.MapScene
	sceneReady        bool
	mu                sync.Mutex
	writeMu           sync.Mutex
	closed            atomic.Bool
	closeOnce         sync.Once
	closeDone         chan struct{}
	lastWorldChatAt   time.Time
	mutedChatChannels map[int16]bool

	skillPageOpen     bool
	skillListPage     int
	skillListTab      int
	skillDetailOpen   bool
	skillDetailRow    int
	activeToggleSkill string

	forgePageOpen   bool
	forgeTab        int
	forgePage       int
	forgeDetailOpen bool
	forgeTargetID   int64
	forgeGemID      int64
	forgeNPCID      int32

	wuhunPageOpen     bool
	wuhunSelectedSlot int
	wuhunSubView      int

	mohunPageOpen           bool
	mohunTab                int
	mohunSubView            int
	mohunSelectedID          int64
	mohunSelectedEquipped    bool
	mohunSelectedInHunt      bool
	mohunSelectedInExchange  bool
	mohunSelectedSlot        int
	mohunHuntTier            int
	mohunExchangePage        int
	mohunExchangeSelectedIdx int
	mohunPendingHuntConfirm  bool
	mohunPendingHuntTier    int
	mohunPendingHuntCount   int

	advancedPageOpen         bool
	advancedTab              int
	seePlayerPageOpen        bool
	seePlayerTab             int
	seePlayerSubView         int
	seePlayerTargetID        int32
	seePlayerTargetName      string
	pendingBatchConsumableID int64

	battle                      *BattleSession
	suppressNextBattleMapReload bool
	hasSyncedRealmBadge         bool
	lastSyncedRealmBadge        int8
}

// NewGameSession 为新接入的 TCP 连接创建会话实体
func NewGameSession(conn net.Conn) *GameSession {
	return &GameSession{
		id:        atomic.AddUint64(&nextGameSessionID, 1),
		conn:      conn,
		stage:     StageHandshake,
		closeDone: make(chan struct{}),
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

// SetSceneForTest 设置测试会话当前所处地图场景实体
func (s *GameSession) SetSceneForTest(scene *tw_map.MapScene) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scene = scene
}

// IsInBattle 判断当前会话是否正处于有效回合制战斗中
func (s *GameSession) IsInBattle() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.battle != nil && s.battle.active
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
		_ = s.conn.SetReadDeadline(time.Now().Add(sessionIdleTimeout))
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
	_ = s.conn.SetReadDeadline(time.Now().Add(sessionHandshakeTimeout))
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

	case protocol.OpChat:
		s.handleChatPacket(pkt)

	case protocol.OpSelectCharacter:
		s.handleSelectCharacter(pkt)

	case protocol.OpMovement:
		s.handleMovement(pkt)

	case protocol.OpOtherPlayerAppearance:
		s.handleOtherPlayerAppearanceQuery(pkt)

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

	case protocol.OpNPCInteract:
		s.handleNPCInteract(pkt)

	case protocol.OpNPCDialog:
		s.handleNPCDialog(pkt)

	case protocol.OpTaskDialog:
		s.handleTaskDialog(pkt)

	case protocol.OpShopPacket:
		s.handleShopPacket(pkt)

	case protocol.OpItemDetail:
		s.handleItemDetail(pkt)

	case protocol.OpInventoryAction:
		s.handleInventoryAction(pkt)

	case protocol.OpBattleControl:
		s.handleBattleControlPacket(pkt)

	case protocol.OpBattleCommand:
		s.handleBattleCommandPacket(pkt)

	case protocol.OpSparPacket:
		s.handleSparPacket(pkt)

	case protocol.OpTeamControl:
		s.handleTeamPacket(pkt)

	case protocol.OpPetData, protocol.OpPetControl:
		// 宠物系统暂未开放，忽略客户端宠物请求且不下发占位宠物数据

	case protocol.OpMallPacket:
		s.handleMallPacket(pkt)

	case protocol.OpActivityPoll, protocol.OpMailPoll:
		// 客户端场景活动公告与邮件轮询协议，无待决事件时安全忽略

	default:
		log.Printf("[GameDispatcher] 收到操作码 %d 暂未实现特殊业务响应 (元素数: %d, 详情: %+v)", pkt.OpCode, len(pkt.Elements), pkt)
	}
}

// handleHeartbeat 网络心跳处理，原样回传保活时间戳
func (s *GameSession) handleHeartbeat(pkt *protocol.Packet) {
	_ = s.SendPacket(pkt)
}

// handleSectDescription 处理门派资料与推荐加点说明查询（OpCode 1602）
func (s *GameSession) handleSectDescription(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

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
	s.accountStatus = acc.Status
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
		listSpriteID := ResolveCharacterListSpriteID(sm.SpriteID)
		appearance := defaultCharacterListAppearance(sm.SpriteID, sm.Gender)
		if rec, err := store.GetCharacter(sm.CharID); err == nil && rec != nil {
			if loaded, loadErr := NewPlayerFromRecord(rec); loadErr == nil && loaded != nil {
				appearance = resolvePlayerCharacterListAppearance(loaded)
			}
		}

		resp.AddInt(sm.CharID)
		resp.AddInt(int32(sm.Level))
		resp.AddInt(listSpriteID)
		resp.AddByte(sm.Gender)
		resp.AddShort(sm.SectID)
		resp.AddString(sm.Name)
		resp.AddByte(sm.SlotIndex)

		// 客户端按固定部位映射顺序 {1,2,3,4,5,7,8,10,13,16,99,17,40,41} 及光环槽逐项装配选角预览外观
		extraSlots := [15]int32{
			0,
			0,
			appearance.Armor.ArmorID,
			appearance.Armor.BeltID,
			appearance.Armor.PantsID,
			appearance.Armor.CloakID,
			0,
			0,
			appearance.WeaponImageID,
			appearance.WeaponEffectID,
			0,
			appearance.WingMainID,
			appearance.WingMirrorID,
			appearance.WingAccentID,
			0,
		}
		for _, val := range extraSlots {
			resp.AddInt(val)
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

	// 顶号先同步落盘并关闭旧会话，避免新会话读取旧档案或被旧会话 Close 误删在线状态
	accountID := s.accountID
	s.mu.Unlock()
	OnlinePlayers.KickExistingSession(accountID, s)
	s.mu.Lock()
	if s.closed.Load() || s.stage != StageRoleSelect {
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

	// 注册到在线管理器，绑定当前会话与角色引用
	OnlinePlayers.RegisterSession(s.accountID, s, player)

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

	// 登录进图前清理历史装备强化等级并重算属性写回存档，避免下发过期的强化战力与外观
	if player.ClearAllEquipmentEnhancements() {
		player.RecalculateStats()
		_ = s.SavePlayer()
	}

	// 地图改版或边界收缩后，若存档坐标落入阻挡或界外，自动校正至最近的可通行落点并写回存档
	if scene != nil && (player.MapID != scene.MapID || scene.IsObstacle(player.X, player.Y)) {
		oldX, oldY := player.X, player.Y
		safeX, safeY := scene.FindNearestWalkable(player.X, player.Y)
		player.MapID = scene.MapID
		player.X = safeX
		player.Y = safeY
		_ = s.SavePlayer()
		log.Printf("[GameDispatcher] 玩家 %s (ID: %d) 存档坐标 (%d, %d) 不可通行，已自动校正至 (%d, %d)",
			player.Name, player.CharID, oldX, oldY, safeX, safeY)
	}

	log.Printf("[GameDispatcher] 玩家 %s (ID: %d) 正式进入场景: %s (MapID: %d, 坐标: %d, %d)",
		player.Name, player.CharID, scene.MapName, scene.MapID, player.X, player.Y)

	// 下发地图场景元数据（OpCode 1110）
	s.sendMapInfo(scene.MapID, scene.MapName)

	// 下发全套角色初始核心状态底包（OpCode 1006 SubCmd 2）
	s.sendPlayerBaseData(player)

	// 下发角色技能列表与战斗快捷栏数据（OpCode 1103）
	s.sendCharacterSkillList()

	// 部署并下发场景中的全部常驻 NPC（OpCode 2030）
	s.sendMapNPCs()

	// 下发角色已穿戴装备列表（OpCode 1008 SubCmd 1）
	s.sendPlayerEquips()

	// 下发角色基础外观与武器手持图层（OpCode 1603）
	s.sendPlayerAppearance()

	// 确认并同步初始站位坐标（OpCode 1005）
	s.sendMovement(player.CharID, player.X, player.Y, scene.MapID)

	// 注册并双向同步同地图其他玩家的外观与初始位置
	s.registerAndSyncSceneEntry()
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
func (s *GameSession) sendPlayerAppearance(extraClearClasses ...int8) {
	if s.player == nil {
		return
	}
	charID := s.player.CharID

	// 先下发羽翼外显图层（未穿戴时下发恢复地面姿态包），再挂载防具与武器手持图层
	wingEquipped, wingMainID, wingMirrorID, wingAccentID := resolvePlayerWingAppearance(s.player)
	_ = s.SendPacket(newPlayerWingAppearancePacket(charID, wingEquipped, wingMainID, wingMirrorID, wingAccentID))
	_ = s.SendPacket(newPlayerArmorAppearancePacket(charID, resolvePlayerArmorAppearance(s.player), wingEquipped))

	weaponClass, weaponImageID, weaponEffectID := resolvePlayerWeaponAppearance(s.player)
	for _, pkt := range buildPlayerWeaponAppearancePackets(charID, s.player.SpriteID, weaponClass, weaponImageID, weaponEffectID, wingEquipped, extraClearClasses...) {
		_ = s.SendPacket(pkt)
	}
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
	resp.AddShort(ResolvePlayerAvatarID(p.SpriteID, p.RaceCode, p.Gender))
	resp.AddInt(p.CharID)
	resp.AddInt(p.SpriteID)
	resp.AddString(p.Name)
	resp.AddByte(p.Level)
	resp.AddByte(p.SectCode)
	resp.AddInt(0)
	resp.AddShort(p.SectID)
	resp.AddShort(p.BagExpandCode())
	resp.AddInt(p.HP)
	resp.AddInt(p.TotalStats.MaxHP)
	resp.AddInt(p.MP)
	resp.AddInt(p.TotalStats.MaxMP)
	resp.AddShort(p.SP)
	resp.AddInt(clampInt64ToInt32(p.Wealth.SilverCoins))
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
	resp.AddInt(clampInt64ToInt32(p.Wealth.ReserveCoins))
	resp.AddByte(0)
	resp.AddString("")
	resp.AddShort(125)
	resp.AddByte(0)
	resp.AddInt(0)
	resp.AddByte(0)
	resp.AddByte(1)

	for i := 48; i <= 55; i++ {
		resp.AddInt(0)
	}

	_ = s.SendPacket(resp)
	s.hasSyncedRealmBadge = true
	s.lastSyncedRealmBadge = p.RealmBadge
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
	var (
		charID      int32
		mapID       int32
		oldX, oldY  int16
		targetX     int16
		targetY     int16
		moved       bool
		portalHit   bool
		portalMapID int32
		portalX     int16
		portalY     int16
	)

	s.mu.Lock()
	if s.stage != StageInWorld || s.player == nil || s.scene == nil || (s.battle != nil && s.battle.active) || len(pkt.Elements) < 5 {
		s.mu.Unlock()
		return
	}

	var okX, okY bool
	targetX, okX = pkt.GetShort(3)
	targetY, okY = pkt.GetShort(4)
	if !okX || !okY || s.scene.IsObstacle(targetX, targetY) {
		s.mu.Unlock()
		return
	}

	charID = s.player.CharID
	mapID = s.scene.MapID
	oldX, oldY = s.player.X, s.player.Y
	s.player.X = targetX
	s.player.Y = targetY

	if portal, ok := s.scene.GetPortal(targetX, targetY); ok {
		log.Printf("[GameDispatcher] 玩家 %s 触动传送阵 [%s] -> 地图 %d (%d, %d)",
			s.player.Name, portal.PortalName, portal.TargetMapID, portal.TargetX, portal.TargetY)
		if s.switchMap(portal.TargetMapID, portal.TargetX, portal.TargetY) {
			portalHit = true
			portalMapID = portal.TargetMapID
			portalX = portal.TargetX
			portalY = portal.TargetY
		}
	} else {
		s.sendMovement(charID, targetX, targetY, mapID)
		s.broadcastSceneMovement(mapID, charID, oldX, oldY, targetX, targetY)
		moved = true
	}
	s.mu.Unlock()

	if portalHit {
		s.leadTeamThroughPortal(charID, portalMapID, portalX, portalY)
		return
	}
	if moved {
		s.leadTeamFollow(charID, mapID, oldX, oldY, targetX, targetY)
	}
}

// switchMap 执行角色跨场景切图转场
func (s *GameSession) switchMap(targetMapID int32, targetX, targetY int16) bool {
	newScene, ok := GlobalMaps.GetMap(targetMapID)
	if !ok {
		s.SendSystemNotice("目标场景未开放。")
		return false
	}

	if newScene.IsObstacle(targetX, targetY) {
		targetX, targetY = newScene.FindNearestWalkable(targetX, targetY)
	}
	oldMapID := s.player.MapID
	s.sceneReady = false
	s.player.MapID = targetMapID
	s.player.X = targetX
	s.player.Y = targetY
	s.scene = newScene

	if snap, ok := s.snapshotFromPlayer(); ok {
		oldRecipients := GlobalSceneHub.SwitchMap(s, oldMapID, snap)
		broadcastPlayerLeaveToSessions(oldRecipients, snap.CharID, oldMapID)
	}

	s.sendMapInfo(newScene.MapID, newScene.MapName)
	s.sendMovement(s.player.CharID, targetX, targetY, targetMapID)
	s.sendMapPortals()
	s.sendMapNPCs()
	s.sendCameraAnchor(137)
	s.registerAndSyncSceneEntry()
	return true
}

// handleCameraAnchor 处理客户端镜头定位请求、场景瓦片加载完成回调与传送阵踏入（OpCode 1010）
func (s *GameSession) handleCameraAnchor(pkt *protocol.Packet) {
	s.mu.Lock()

	if s.stage != StageInWorld || s.player == nil {
		s.mu.Unlock()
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
			s.mu.Unlock()
			return
		}
		s.sceneReady = true
		log.Printf("[GameDispatcher] 玩家 %s (ID: %d) 地图图面渲染完毕回报 (SubCmd 105)，部署常驻实体",
			s.player.Name, s.player.CharID)
		s.sendMapPortals()
		s.sendMapNPCs()
		s.sendPlayerEquips()
		s.sendPlayerAppearance()
		s.sendCharacterAttributesPanel()
		s.sendCharacterSkillList()
		s.syncExistingScenePlayersToSelf()
		s.SendSystemNotice("恭迎仙友降临天问修真仙境！世间万安！")
		s.mu.Unlock()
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
		charID := s.player.CharID
		switched := s.switchMap(targetMapID, targetX, targetY)
		s.mu.Unlock()
		if switched {
			s.leadTeamThroughPortal(charID, targetMapID, targetX, targetY)
		}
		return
	}

	if subCmd == 137 {
		s.mu.Unlock()
		return
	}

	s.sendCameraAnchor(subCmd)
	s.mu.Unlock()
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

	if subCmd, ok := pkt.GetInteger(0); ok && subCmd == 5 {
		if (s.battle != nil && s.battle.active) || s.suppressNextBattleMapReload {
			s.suppressNextBattleMapReload = false
			return
		}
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
	if s.scene.MapID == tw_map.ChanganMapID {
		pkt.AddByte(0)
		_ = s.SendPacket(pkt)
		return
	}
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

	if channel, enabled, ok := parseChatChannelToggle(pkt); ok {
		if s.mutedChatChannels == nil {
			s.mutedChatChannels = make(map[int16]bool)
		}
		if enabled {
			delete(s.mutedChatChannels, channel)
		} else {
			s.mutedChatChannels[channel] = true
		}
		if channel == chatChannelWorld && s.player != nil {
			s.player.Config.ReceiveWorldChat = enabled
		}
		return
	}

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

	_ = s.SavePlayer()

	s.SendSystemNotice("属性加点成功！")
	s.sendCharacterAttributesPanel()
	s.SyncVitals()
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

	_ = s.SavePlayer()

	_ = s.SendPacket(newCharacterLevelUpResultPacket(p.CharID, before, after))
	s.sendCharacterAttributesPanel()
	s.SyncVitals()
	s.SendSystemNotice(fmt.Sprintf("恭喜升级！当前等级: %d 级，获得 5 点自由属性点！", p.Level))
}

// sendCharacterAttributesPanel 下发角色加点属性面板与动态排版文本（OpCode 1006 SubCmd 1 与 OpCode 2500）
func (s *GameSession) sendCharacterAttributesPanel() {
	if s.player == nil {
		return
	}
	p := s.player
	p.RecalculateStats()
	powerTotal := int32(ComputePlayerPowerBreakdown(p).GrandTotal)

	if !s.hasSyncedRealmBadge || s.lastSyncedRealmBadge != p.RealmBadge {
		_ = s.SendPacket(newRealmBadgeUpdatePacket(p.CharID, p.RealmBadge))
		s.hasSyncedRealmBadge = true
		s.lastSyncedRealmBadge = p.RealmBadge
		s.syncSceneRealmBadge()
	}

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
	attrResp.AddInt(powerTotal)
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

	// 仅重新计算属性与战力，严禁下发 sendPlayerBaseData (OpCode 1006 SubCmd 2)！
	// 客户端收到 OpCode 1006 SubCmd 2 后会判定为跨场景重载，反向向服务端发送 OpCode 1617 导致强行重新下发地图瓦片并黑屏切图
	s.player.RecalculateStats()
	s.sendCharacterAttributesPanel()
}

// handleMallPacket 处理客户端仙晶商城/VIP商店交互协议（OpCode 1508）
func (s *GameSession) handleMallPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil || pkt == nil {
		return
	}
	subVal, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	// SubCmd 5 为客户端请求仙晶商店在售商品列表
	if subVal == 5 {
		if err := npc.DispatchClick(s, 70026, 1); err != nil {
			log.Printf("[GameDispatcher] 玩家 %s 查询仙晶商城货单失败: %v", s.player.Name, err)
		}
		return
	}
	// SubCmd 3 为仙晶商店/VIP商店购买请求
	if subVal == 3 {
		protoVal, ok := pkt.GetInteger(2)
		if !ok {
			return
		}
		prototypeID := int32(protoVal)

		qtyVal, ok := pkt.GetInteger(3)
		if !ok || qtyVal <= 0 {
			qtyVal = 1
		}
		quantity := int32(qtyVal)

		log.Printf("[GameDispatcher] 玩家 %s 仙晶商店购买: NPC=70026 proto=%d qty=%d", s.player.Name, prototypeID, quantity)
		if err := npc.DispatchPurchase(s, 70026, prototypeID, quantity); err != nil {
			log.Printf("[GameDispatcher] 玩家 %s 仙晶购买物品 %d 失败: %v", s.player.Name, prototypeID, err)
		}
	}
}

// Close 安全注销玩家在线状态、通知同图玩家离场并保存持久化数据后关闭 Socket
func (s *GameSession) Close() {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		if s.closeDone != nil {
			defer close(s.closeDone)
		}
		s.mu.Lock()
		if s.closed.Load() {
			s.mu.Unlock()
			return
		}
		s.closed.Store(true)
		s.stage = StageClosed

		var activeSpar *SparBattle
		var activeTeamBattle *TeamBattle
		if s.battle != nil {
			s.battle.stopAutoTurnTimer()
			if s.battle.spar != nil {
				activeSpar = s.battle.spar
			}
			if s.battle.team != nil {
				activeTeamBattle = s.battle.team
			}
		}
		s.mu.Unlock()

		if activeSpar != nil {
			activeSpar.HandleDisconnect(s)
		}
		if activeTeamBattle != nil {
			activeTeamBattle.HandleDisconnect(s)
		}

		var charID int32
		var charName string
		var accountID int64
		var playerRef *Player
		s.mu.Lock()
		accountID = s.accountID
		if s.player != nil {
			charID = s.player.CharID
			charName = s.player.Name
			s.player.Team = TeamInfo{}
			playerRef = s.player
			if accountID > 0 && GlobalStore != nil {
				if err := s.SavePlayer(); err != nil {
					log.Printf("[GameSession] 玩家 %s 下线存档失败: %v", s.player.Name, err)
				} else {
					log.Printf("[GameSession] 玩家 %s (ID: %d) 下线数据自动保存成功", s.player.Name, charID)
				}
			}
		}
		s.mu.Unlock()

		if accountID > 0 {
			OnlinePlayers.UnregisterSession(accountID, s, playerRef)
		}
		if charID > 0 {
			s.broadcastTeamLeave(charID, charName)
			npc.ClearPending(charID)
			GlobalSparHub.ClearCharacter(charID)
			leftMapID, peers := GlobalSceneHub.Unregister(s, charID)
			broadcastPlayerLeaveToSessions(peers, charID, leftMapID)
		}

		if s.conn != nil {
			_ = s.conn.Close()
		}
	})
	if s.closeDone != nil {
		<-s.closeDone
	}
}

// handleNPCInteract 处理客户端点击 NPC 触发的交互协议（OpCode 2405）
func (s *GameSession) handleNPCInteract(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil {
		return
	}

	subCmd := int8(1)
	if sc, ok := pkt.GetInteger(0); ok {
		subCmd = int8(sc)
	}

	npcIDVal, ok := pkt.GetInteger(1)
	if !ok {
		return
	}
	npcID := int32(npcIDVal)

	if err := npc.DispatchClick(s, npcID, subCmd); err != nil {
		log.Printf("[GameDispatcher] 玩家 %s 点击 NPC %d 交互失败: %v", s.player.Name, npcID, err)
	}
}

// handleNPCDialog 处理客户端弹窗二次确认协议（OpCode 1176 SubCmd 4）
func (s *GameSession) handleNPCDialog(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil {
		return
	}

	if len(pkt.Elements) < 2 {
		return
	}

	npcIDVal, ok := pkt.GetInteger(1)
	if !ok {
		return
	}
	npcID := int32(npcIDVal)

	if npcID == MohunHuntConfirmDialogID {
		s.handleMohunHuntCrystalConfirm()
		return
	}

	if err := npc.DispatchConfirm(s, npcID); err != nil {
		log.Printf("[GameDispatcher] 玩家 %s 确认 NPC %d 弹窗失败: %v", s.player.Name, npcID, err)
	}
}

// handleShopPacket 处理客户端商品选购与商店交互协议（OpCode 1033）
func (s *GameSession) handleShopPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil {
		return
	}

	if len(pkt.Elements) < 2 {
		return
	}

	npcIDVal, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	npcID := int32(npcIDVal)

	action := int64(7)
	if a, ok := pkt.GetInteger(1); ok {
		action = a
	}

	// 客户端打开商店查询在售货架物品（Action == 7 或元素不足购买规格）
	if action == 7 || len(pkt.Elements) < 7 {
		if err := npc.DispatchClick(s, npcID, 1); err != nil {
			log.Printf("[GameDispatcher] 玩家 %s 查询 NPC %d 商店货品失败: %v", s.player.Name, npcID, err)
		}
		return
	}

	protoVal, ok := pkt.GetInteger(5)
	if !ok {
		return
	}
	prototypeID := int32(protoVal)

	qtyVal, ok := pkt.GetInteger(6)
	if !ok {
		return
	}
	quantity := int32(qtyVal)

	log.Printf("[GameDispatcher] 玩家 %s 商店购买: NPC=%d proto=%d qty=%d", s.player.Name, npcID, prototypeID, quantity)
	if err := npc.DispatchPurchase(s, npcID, prototypeID, quantity); err != nil {
		log.Printf("[GameDispatcher] 玩家 %s 购买 NPC %d 物品 %d 失败: %v", s.player.Name, npcID, prototypeID, err)
	}
}

// SendNotice 实现 npc.SessionBridge 接口，向客户端推送浮动通知
func (s *GameSession) SendNotice(msg string) {
	s.SendSystemNotice(msg)
}

// SendSysMsg 实现 npc.SessionBridge 接口，向客户端推送系统公告
func (s *GameSession) SendSysMsg(msg string) {
	s.SendSystemNotice(msg)
}

// GetPlayer 实现 npc.SessionBridge 接口，获取当前绑定的角色桥接实体
func (s *GameSession) GetPlayer() npc.PlayerBridge {
	if s.player == nil {
		return nil
	}
	return s.player
}

// SwitchScene 实现 npc.SessionBridge 接口，调度跨场景切图传送
func (s *GameSession) SwitchScene(targetMapID int32, targetX, targetY int16) bool {
	return s.switchMap(targetMapID, targetX, targetY)
}

// sendItemSyncPacket 构建并发送单件装备或背包道具同步协议（OpCode 1008 SubCmd 1）
// slot > 0 时客户端将其归入已穿装备栏（ax.b），slot == 0 时客户端将其归入随身背包（ax.a）
// gridSlot 指定其在随身背包网格容器中的具体槽位索引（0..79），避免道具图标堆叠在第一格
func (s *GameSession) sendItemSyncPacket(item *Item, slot int8, gridSlot int16) {
	if s.player == nil || item == nil {
		return
	}
	isEquip := item.Type == ItemTypeEquip || item.Slot != EquipSlotNone
	shortDur := item.Durability
	shortMaxDur := item.MaxDurability
	protoID := config.ClientPrototypeID(item.TemplateID, item.Quality)
	identifiedShort := int16(0)
	levelByte := int8(0)
	ucMonopoly := int16(0)
	if isEquip {
		if item.IsIdentified {
			identifiedShort = 1
		}
		if item.RequiredLevel > 0 {
			lvl := item.RequiredLevel
			if lvl > 255 {
				lvl = 255
			}
			levelByte = int8(uint8(lvl))
		}
	} else {
		cnt := item.Count
		if cnt <= 0 {
			cnt = 1
		}
		if cnt > math.MaxInt16 {
			cnt = math.MaxInt16
		}
		maxStack := item.MaxStack
		if maxStack <= 0 {
			maxStack = 99
		}
		if maxStack > math.MaxInt16 {
			maxStack = math.MaxInt16
		}
		shortDur = int16(cnt)
		shortMaxDur = int16(maxStack)
		protoID = config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(item.TemplateID))
		if maxStack > 1 {
			ucMonopoly = 0x80
		}
	}

	pkt := protocol.NewPacket(protocol.OpInventorySync)
	pkt.AddByte(1)                         // SubCmd 1
	pkt.AddInt(int32(item.InstanceID))     // 物品唯一实例流水号
	pkt.AddInt(s.player.CharID)            // 所属角色编号
	pkt.AddShort(shortDur)                 // 装备当前耐久度 / 道具堆叠数量
	pkt.AddShort(shortMaxDur)              // 装备耐久上限 / 道具堆叠上限
	pkt.AddByte(slot)                      // 装备栏位（0为背包格，1-17为已穿装备栏位）
	pkt.AddShort(gridSlot)                 // 容器网格槽位索引（0..79）
	pkt.AddShort(identifiedShort)          // 鉴定状态（0未鉴定，非0已鉴定）
	pkt.AddInt(0)                          // 锁定或有效期
	pkt.AddInt(int32(item.RequiredLevel))  // 穿戴需求等级
	pkt.AddInt(protoID)
	pkt.AddString(item.Name)               // 物品名称
	pkt.AddShort(ucMonopoly)               // 物品独占与叠堆标记（0x80 允许叠堆显示数量角标）
	userRule := int16(0)
	if !isEquip && item.Type == ItemTypeConsumable {
		userRule = 3140
		if spec, ok := config.GetPotionSpec(item.TemplateID); ok && spec != nil && spec.RestoreHP <= 0 && spec.RestoreMP <= 0 && (spec.GainCultivation > 0 || spec.GainAura > 0) {
			userRule = 1140
		}
	}
	pkt.AddShort(userRule)                 // 物品使用规则标记（红蓝药 3140 战内外通用，修为灵气类 1140 仅战外背包可用）
	pkt.AddByte(levelByte)                 // 客户端悬浮框展示的装备穿戴等级（无符号字节 0..255）
	boundByte := int8(0)
	if item.IsBind {
		boundByte = 1
	}
	pkt.AddByte(boundByte)                 // 绑定标记
	reqPro := int32(0)
	if isEquip {
		syncSect := int16(item.RequiredSect)
		if item.RequiredSect == config.SectGroupPhysical || item.RequiredSect == config.SectGroupMagic {
			syncSect = 0
		}
		reqPro = int32(syncSect)
	}
	pkt.AddInt(reqPro)                     // 穿戴门派限制代码（非装备道具为 0）
	pkt.AddByte(0)                         // 预留标记
	pkt.AddInt(0)                          // 预留扩展字段
	pkt.AddInt(0)                          // 预留扩展字段
	_ = s.SendPacket(pkt)
}

// sendPlayerEquips 下发角色身上全部已穿戴装备与随身背包物品（OpCode 1008 SubCmd 1）
func (s *GameSession) sendPlayerEquips() {
	if s.player == nil {
		return
	}

	if s.player.Equipment != nil {
		s.player.Equipment.mu.RLock()
		for _, item := range s.player.Equipment.Slots {
			if item != nil {
				s.sendItemSyncPacket(item, int8(item.Slot), 0)
			}
		}
		s.player.Equipment.mu.RUnlock()
	}

	if s.player.Bag != nil {
		s.player.Bag.mu.RLock()
		slots := make([]int16, 0, len(s.player.Bag.Slots))
		for slotIdx, item := range s.player.Bag.Slots {
			if item != nil {
				slots = append(slots, slotIdx)
			}
		}
		sort.Slice(slots, func(i, j int) bool { return slots[i] < slots[j] })
		for _, slotIdx := range slots {
			s.sendItemSyncPacket(s.player.Bag.Slots[slotIdx], 0, slotIdx-1)
		}
		s.player.Bag.mu.RUnlock()
	}
}

// handleItemDetail 处理客户端查看装备或道具属性详情协议（OpCode 1032）
func (s *GameSession) handleItemDetail(pkt *protocol.Packet) {
	s.mu.Lock()
	if s.stage != StageInWorld || s.player == nil {
		s.mu.Unlock()
		return
	}
	player := s.player
	s.mu.Unlock()

	if len(pkt.Elements) < 2 {
		return
	}
	rawID, ok := pkt.GetInteger(1)
	if !ok {
		return
	}
	itemID := int32(rawID)

	protoID, desc := resolveItemDetail(player, itemID)

	resPkt := protocol.NewPacket(protocol.OpItemDetail)
	resPkt.AddByte(1)
	resPkt.AddInt(protoID)
	resPkt.AddString(desc)
	_ = s.SendPacket(resPkt)
}

func resolveItemDetail(viewer *Player, itemID int32) (int32, string) {
	viewerSect := viewer.effectiveSectCode()
	if viewer != nil {
		if protoID, desc, ok := viewer.FormatItemDetailByInstanceIDForViewer(int64(itemID), viewerSect); ok {
			return protoID, desc
		}
	}
	if protoID, desc, ok := OnlinePlayers.FindItemDetailByInstanceIDForViewer(int64(itemID), viewerSect); ok {
		return protoID, desc
	}
	if protoID, desc, ok := GlobalSceneHub.FindItemDetailByInstanceIDForViewer(int64(itemID), viewerSect); ok {
		return protoID, desc
	}
	if protoID, desc, ok := GlobalChatItemLinks.LookupForViewer(itemID, viewerSect); ok {
		return protoID, desc
	}
	if viewer != nil {
		if protoID, desc, ok := viewer.FormatItemDetailByTemplateIDForViewer(itemID, viewerSect); ok {
			return protoID, desc
		}
	}
	if tpl, ok := config.GetEquipmentTemplate(itemID); ok {
		qTier := config.ParseQualityTier(tpl.Quality)
		if itemID >= 10000000 {
			digit := int8((itemID / 10000) % 10)
			if digit >= 5 && digit <= 9 {
				qTier = digit - 4
			}
		}
		return config.ClientPrototypeID(tpl.TemplateID, qTier), tpl.FormatDetailDescriptionForViewer(qTier, 0, tpl.MaxDurability, false, nil, 0, nil, viewerSect)
	}
	if gemTpl, ok := config.GetGemTemplate(itemID); ok && gemTpl != nil {
		return gemTpl.TemplateID, config.FormatGemDetailDescription(gemTpl, 0)
	}
	if potionSpec, ok := config.GetPotionSpec(itemID); ok && potionSpec != nil {
		return potionSpec.TemplateID, config.FormatPotionDetailDescription(potionSpec, 0)
	}
	return itemID, formatUnknownItem(itemID)
}

// handleInventoryAction 处理客户端穿戴、卸下、丢弃、移动与整理背包操作协议（OpCode 1009）
func (s *GameSession) handleInventoryAction(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil {
		return
	}
	if len(pkt.Elements) < 2 {
		return
	}
	subCmdVal, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	subCmd := int16(subCmdVal)

	switch subCmd {
	case 3:
		// 客户端丢弃随身背包物品（SubCmd 3: [Short 3, Int instanceID]）
		instanceIDVal, ok := pkt.GetInteger(1)
		if !ok {
			return
		}
		s.handleDropBagItem(int64(instanceIDVal))

	case 4, 5:
		instanceIDVal, ok := pkt.GetInteger(1)
		if !ok {
			return
		}
		if bagItem, _, ok := s.player.FindBagItem(int64(instanceIDVal)); ok && bagItem != nil && bagItem.Type == ItemTypeConsumable && bagItem.Slot == EquipSlotNone {
			s.handleUseConsumableItem(int64(instanceIDVal))
			return
		}
		s.handleEquipItem(int64(instanceIDVal))

	case 6, 145:
		instanceIDVal, ok := pkt.GetInteger(1)
		if !ok {
			return
		}
		slotVal := int8(0)
		if subCmd == 6 {
			// SubCmd 6: [Short 6, Int instanceID, Byte slot, Short count]
			if len(pkt.Elements) >= 3 {
				if sv, ok := pkt.GetInteger(2); ok {
					slotVal = int8(sv)
				}
			}
		} else {
			// SubCmd 145: [Short 145, Int instanceID, Int 0, Byte slot]
			if len(pkt.Elements) >= 4 {
				if sv, ok := pkt.GetInteger(3); ok {
					slotVal = int8(sv)
				}
			}
		}
		s.handleUnequipItem(slotVal, int64(instanceIDVal))

	case 28:
		// 客户端背包物品移动与互换（SubCmd 28: [Short 28, Int id1, Int id2, Byte 0, Short fromSlot, Short toSlot]）
		if len(pkt.Elements) < 6 {
			return
		}
		id1, _ := pkt.GetInteger(1)
		id2, _ := pkt.GetInteger(2)
		fromSlot, _ := pkt.GetInteger(4)
		toSlot, _ := pkt.GetInteger(5)

		if s.player.MoveBagItem(int16(fromSlot), int16(toSlot), int64(id1), int64(id2)) {
			_ = s.SavePlayer()
			log.Printf("[GameDispatcher] 玩家 %s 移动随身背包物品成功: 格子 %d (ID %d) -> 格子 %d (ID %d)", s.player.Name, fromSlot, id1, toSlot, id2)
		}

	case 56:
		// 客户端整理随身背包（SubCmd 56: [Short 56, Byte 1]）
		s.handleOrganizeBag()

	case 61:
		// 客户端请求背包扩容（SubCmd 61: [Short 61, Byte bagTabType]）
		bagTabType := BagTabMain
		if len(pkt.Elements) >= 2 {
			if v, ok := pkt.GetInteger(1); ok {
				bagTabType = int8(v)
			}
		}
		s.handleExpandBag(bagTabType)

	case 73:
		// 客户端点击原生背包/装备栏「镶嵌」菜单打开宝石镶嵌界面（SubCmd 73: [Short 73, Int equipInstanceID]）
		equipIDVal, ok := pkt.GetInteger(1)
		if !ok {
			return
		}
		s.handleOpenInlayPanel(int64(equipIDVal))

	case 71:
		// 客户端原生 Form 17 提交镶嵌指定凹槽（SubCmd 71: [Short 71, Int equipInstanceID, Int gemInstanceID, Byte slotIndex]）
		if len(pkt.Elements) < 4 {
			return
		}
		equipIDVal, ok1 := pkt.GetInteger(1)
		gemIDVal, ok2 := pkt.GetInteger(2)
		slotVal, ok3 := pkt.GetInteger(3)
		if !ok1 || !ok2 || !ok3 {
			return
		}
		s.handleNativeInlayGem(int64(equipIDVal), int64(gemIDVal), int8(slotVal))

	case 155:
		// 客户端原生 Form 17 提交摘取指定凹槽宝石（SubCmd 155: [Short 155, Int equipInstanceID, Short slotIndex]）
		if len(pkt.Elements) < 3 {
			return
		}
		equipIDVal, ok1 := pkt.GetInteger(1)
		slotVal, ok2 := pkt.GetInteger(2)
		if !ok1 || !ok2 {
			return
		}
		s.handleNativeExtractGem(int64(equipIDVal), int8(slotVal))

	case 74:
		// 客户端通知关闭原生 Form 17 宝石镶嵌界面（SubCmd 74）

	default:
		log.Printf("[GameDispatcher] 收到背包操作码 1009 未知子指令: %d (元素数: %d, 详情: %+v)", subCmd, len(pkt.Elements), pkt)
	}
}

// handleOpenInlayPanel 响应客户端背包或装备栏「镶嵌」指令（1009 SubCmd 73），校验凹槽后下发 Form 17 界面数据
func (s *GameSession) handleOpenInlayPanel(equipInstanceID int64) {
	if s.player == nil {
		return
	}
	equip, _, _, ok := s.player.FindEquipmentByInstanceID(equipInstanceID)
	if !ok || equip == nil {
		s.SendSystemNotice("该物品无法进行宝石镶嵌")
		return
	}
	equip.SyncMetaFromTemplate()
	normalizeItemLegacyGems(equip)
	if equip.SocketCount <= 0 {
		s.SendSystemNotice(fmt.Sprintf("【%s】尚未开启凹槽，请先前往长安天工铸造师处开启凹槽", equip.Name))
		return
	}
	s.sendInlayPanelData(equip)
}

// sendInlayPanelData 下发 OpInventoryAction (1009 SubCmd 73) 与 OpUITextInjector (2500) 填充原生 Form 17 宝石镶嵌面板
func (s *GameSession) sendInlayPanelData(equip *Item) {
	if s.player == nil || equip == nil {
		return
	}
	equip.SyncMetaFromTemplate()
	normalizeItemLegacyGems(equip)

	openPkt := protocol.NewPacket(protocol.OpInventoryAction)
	openPkt.AddShort(73)
	openPkt.AddInt(int32(equip.InstanceID))
	_ = s.SendPacket(openPkt)

	qTier := equip.Quality
	if qTier < config.QualityCommon {
		qTier = config.QualityCommon
	}
	clientProto := config.ClientPrototypeID(equip.TemplateID, qTier)
	entries := equip.BuildSocketEntries()

	iconPkt := protocol.NewPacket(protocol.OpUITextInjector)
	iconPkt.AddByte(0)
	iconPkt.AddInt(17001)
	iconPkt.AddShort(1)
	iconPkt.AddString(fmt.Sprintf("#%d@0", uint32(clientProto)))
	_ = s.SendPacket(iconPkt)

	titlePkt := protocol.NewPacket(protocol.OpUITextInjector)
	titlePkt.AddByte(0)
	titlePkt.AddInt(17002)
	titlePkt.AddShort(1)
	titlePkt.AddString(fmt.Sprintf("*%d%s（凹槽 %d/%d）", forgeTitleColorDigit(qTier), equip.Name, len(entries), equip.SocketCount))
	_ = s.SendPacket(titlePkt)

	slotMap := make(map[int8]config.SocketEntry, len(entries))
	for _, entry := range entries {
		slotMap[entry.SlotIndex] = entry
	}
	socketCount := equip.SocketCount
	if socketCount > config.MaxEquipmentSockets {
		socketCount = config.MaxEquipmentSockets
	}
	cells := make([]string, 0, int(socketCount)*2)
	for slotIdx := int8(1); slotIdx <= socketCount; slotIdx++ {
		if entry, ok := slotMap[slotIdx]; ok && entry.GemID != 0 {
			gemProto := uint32(config.NormalizeGemTemplateID(entry.GemID))
			cells = append(cells, fmt.Sprintf("#%d@0@%d", gemProto, gemProto))
			cells = append(cells, fmt.Sprintf("3凹槽%d：%s %s+%d", slotIdx, entry.GemName, entry.StatName, entry.Value))
		} else {
			cells = append(cells, "$5610000")
			cells = append(cells, fmt.Sprintf("0凹槽%d：未镶嵌", slotIdx))
		}
	}

	tablePkt := protocol.NewPacket(protocol.OpUITextInjector)
	tablePkt.AddByte(0)
	tablePkt.AddInt(17003)
	tablePkt.AddShort(1)
	tablePkt.AddString(strings.Join(cells, "_@"))
	_ = s.SendPacket(tablePkt)
}

// handleNativeInlayGem 处理客户端原生 Form 17 提交的指定凹槽镶嵌请求（OpInventoryAction 1009 SubCmd 71）
func (s *GameSession) handleNativeInlayGem(equipID, gemID int64, slotIdx int8) {
	if s.player == nil {
		return
	}
	equip, _, usedSlot, gemTpl, gemRemoved, removedGemID, err := s.player.InlayGemToSlot(equipID, gemID, slotIdx)
	if err != nil {
		s.SendSystemNotice(err.Error())
		if cur, _, _, ok := s.player.FindEquipmentByInstanceID(equipID); ok && cur != nil && cur.SocketCount > 0 {
			s.sendInlayPanelData(cur)
		}
		return
	}

	if gemRemoved {
		if s.forgeGemID == removedGemID || int32(s.forgeGemID) == int32(removedGemID) {
			s.forgeGemID = 0
		}
		ackPkt := protocol.NewPacket(protocol.OpInventoryAction)
		ackPkt.AddShort(3)
		ackPkt.AddInt(int32(removedGemID))
		_ = s.SendPacket(ackPkt)
	}

	s.SyncWealth()
	_ = s.SavePlayer()
	s.sendInlayPanelData(equip)
	s.SendSystemNotice(fmt.Sprintf("镶嵌成功：【%s】凹槽 %d 已镶嵌【%s】（%s +%d）", equip.Name, usedSlot, gemTpl.Name, gemTpl.StatName, gemTpl.Value))
}

// handleNativeExtractGem 处理客户端原生 Form 17 提交的摘取灵石请求（OpInventoryAction 1009 SubCmd 155）
func (s *GameSession) handleNativeExtractGem(equipID int64, slotIdx int8) {
	if s.player == nil {
		return
	}
	equip, _, gemTpl, err := s.player.ExtractGemFromSlot(equipID, slotIdx)
	if err != nil {
		s.SendSystemNotice(err.Error())
		return
	}

	s.SyncWealth()
	_ = s.SavePlayer()
	s.sendInlayPanelData(equip)
	s.SendSystemNotice(fmt.Sprintf("摘取成功：已将【%s】凹槽 %d 的【%s】取回随身背包", equip.Name, slotIdx, gemTpl.Name))
}

// handleEquipItem 执行从随身背包穿戴装备业务逻辑
func (s *GameSession) handleEquipItem(instanceID int64) {
	equippedItem, oldItem, err := s.player.EquipItemFromBag(instanceID)
	if err != nil {
		s.SendSystemNotice(err.Error())
		return
	}

	s.sendItemSyncPacket(equippedItem, int8(equippedItem.Slot), 0)

	if oldItem != nil {
		_, bagSlot, _ := s.player.FindBagItem(oldItem.InstanceID)
		gridSlot := int16(0)
		if bagSlot > 0 {
			gridSlot = bagSlot - 1
		}
		s.sendItemSyncPacket(oldItem, 0, gridSlot)
	}

	if isVisualEquipSlot(equippedItem.Slot) {
		var extraClear []int8
		if oldItem != nil && oldItem.Slot == EquipSlotWeapon {
			if oldClass, _, _ := resolveWeaponVisualByItem(oldItem, s.player.SectCode); oldClass > 0 {
				extraClear = append(extraClear, oldClass)
			}
		}
		s.sendPlayerAppearance(extraClear...)
		s.broadcastPlayerAppearance(extraClear...)
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()

	power := s.player.CalculateCombatPower()
	s.SendSystemNotice(fmt.Sprintf("穿戴【%s】成功，当前战斗力：%d", equippedItem.Name, power))
}

// handleUnequipItem 执行从身上卸下装备至随身背包业务逻辑
func (s *GameSession) handleUnequipItem(slot int8, instanceID int64) {
	unequippedItem, err := s.player.UnequipItemToBag(EquipSlot(slot), instanceID)
	if err != nil {
		s.SendSystemNotice(err.Error())
		return
	}

	// 下发卸下装备同步（slot == 0，客户端将其置入随身背包 ax.a）
	_, bagSlot, _ := s.player.FindBagItem(unequippedItem.InstanceID)
	gridSlot := int16(0)
	if bagSlot > 0 {
		gridSlot = bagSlot - 1
	}
	s.sendItemSyncPacket(unequippedItem, 0, gridSlot)

	// 回传 OpCode 1009 SubCmd 6 回执，客户端从已穿装备栏 ax.b 中剔除对应模型并刷新窗体
	ackPkt := protocol.NewPacket(protocol.OpInventoryAction)
	ackPkt.AddShort(6)
	ackPkt.AddInt(int32(unequippedItem.InstanceID))
	_ = s.SendPacket(ackPkt)

	if isVisualEquipSlot(unequippedItem.Slot) {
		var extraClear []int8
		if unequippedItem.Slot == EquipSlotWeapon {
			if oldClass, _, _ := resolveWeaponVisualByItem(unequippedItem, s.player.SectCode); oldClass > 0 {
				extraClear = append(extraClear, oldClass)
			}
		}
		s.sendPlayerAppearance(extraClear...)
		s.broadcastPlayerAppearance(extraClear...)
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()

	s.SendSystemNotice(fmt.Sprintf("已卸下【%s】放回随身背包", unequippedItem.Name))
}

// handleDropBagItem 执行从随身背包丢弃整格物品的业务逻辑，并下发 OpCode 1009 SubCmd 3 回执刷新客户端
func (s *GameSession) handleDropBagItem(instanceID int64) {
	droppedItem, _, err := s.player.RemoveBagItem(instanceID)
	if err != nil {
		s.SendSystemNotice(err.Error())
		return
	}

	if s.forgeTargetID == droppedItem.InstanceID || int32(s.forgeTargetID) == int32(droppedItem.InstanceID) {
		s.forgeTargetID = 0
	}
	if s.forgeGemID == droppedItem.InstanceID || int32(s.forgeGemID) == int32(droppedItem.InstanceID) {
		s.forgeGemID = 0
	}

	ackPkt := protocol.NewPacket(protocol.OpInventoryAction)
	ackPkt.AddShort(3)
	ackPkt.AddInt(int32(droppedItem.InstanceID))
	_ = s.SendPacket(ackPkt)

	_ = s.SavePlayer()
	s.SendSystemNotice(fmt.Sprintf("已丢弃【%s】", droppedItem.Name))
	log.Printf("[GameDispatcher] 玩家 %s 丢弃随身背包物品: %s (ID %d)", s.player.Name, droppedItem.Name, droppedItem.InstanceID)
}

// handleUseConsumableItem 处理客户端在随身背包中使用回血、回蓝及修为灵气类消耗品（1009 SubCmd 4/5）
func (s *GameSession) handleUseConsumableItem(instanceID int64) {
	if s.player == nil {
		return
	}
	if item, _, ok := s.player.FindBagItem(instanceID); ok && item != nil &&
		item.Type == ItemTypeConsumable && item.Slot == EquipSlotNone &&
		(item.InstanceID == instanceID || int32(item.InstanceID) == int32(instanceID)) &&
		config.IsCurrencyConsumable(item.TemplateID) && item.Count > 1 {
		s.pendingBatchConsumableID = item.InstanceID
		s.openBatchConsumableDialog(item)
		return
	}
	s.applyBagConsumableUse(instanceID, 1)
}

func (s *GameSession) sendTaskDialogPacket(usData int16, idxTask int8, ucAction int8, txt string) {
	pkt := protocol.NewPacket(protocol.OpTaskDialog)
	pkt.AddShort(0)
	pkt.AddShort(0)
	pkt.AddInt(0)
	pkt.AddShort(usData)
	pkt.AddByte(idxTask)
	pkt.AddByte(ucAction)
	pkt.AddString(txt)
	_ = s.SendPacket(pkt)
}

// openBatchConsumableDialog 下发 Form 6 原生输入弹窗（OpCode 2032），供玩家输入或一键全部使用货币型道具
func (s *GameSession) openBatchConsumableDialog(item *Item) {
	if s == nil || item == nil {
		return
	}
	unitText := "使用后可直接获得对应属性"
	if spec, ok := config.GetPotionSpec(item.TemplateID); ok && spec != nil {
		if spec.GainCultivation > 0 && spec.GainAura > 0 {
			unitText = fmt.Sprintf("每个增加 %d 点修为、%d 点灵气", spec.GainCultivation, spec.GainAura)
		} else if spec.GainCultivation > 0 {
			unitText = fmt.Sprintf("每个增加 %d 点修为", spec.GainCultivation)
		} else if spec.GainAura > 0 {
			unitText = fmt.Sprintf("每个增加 %d 点灵气", spec.GainAura)
		}
	}
	prompt := fmt.Sprintf("当前拥有【%s】%d 个（%s）。请输入要使用的数量，或选择全部使用：", item.Name, item.Count, unitText)
	s.sendTaskDialogPacket(0, 0, 1, prompt)
	s.sendTaskDialogPacket(4, 0, 3, "")
	s.sendTaskDialogPacket(0, 1, 2, "确认使用（按输入数量）")
	s.sendTaskDialogPacket(0, 2, 2, fmt.Sprintf("全部使用（%d 个）", item.Count))
	s.sendTaskDialogPacket(0, 0, 100, "")
}

// handleTaskDialog 处理 Form 6 原生输入弹窗的确认提交协议（OpCode 2032）
func (s *GameSession) handleTaskDialog(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil || len(pkt.Elements) < 6 {
		return
	}
	idxTaskVal, okTask := pkt.GetInteger(4)
	ucActionVal, okAction := pkt.GetInteger(5)
	if !okTask || !okAction || ucActionVal != 101 {
		return
	}

	instanceID := s.pendingBatchConsumableID
	s.pendingBatchConsumableID = 0
	if instanceID <= 0 {
		s.SendFloatingNotice("当前没有待确认的使用操作")
		return
	}

	item, _, ok := s.player.FindBagItem(instanceID)
	if !ok || item == nil || item.Type != ItemTypeConsumable || item.Slot != EquipSlotNone ||
		(item.InstanceID != instanceID && int32(item.InstanceID) != int32(instanceID)) {
		s.SendFloatingNotice("要使用的物品已不存在")
		return
	}

	var qty int32
	switch idxTaskVal {
	case 2:
		qty = item.Count
	case 1:
		rawInput, _ := pkt.GetString(6)
		trimmed := strings.TrimSpace(rawInput)
		if trimmed == "" {
			qty = 1
		} else {
			n, err := strconv.Atoi(trimmed)
			if err != nil || n <= 0 {
				s.SendFloatingNotice("请输入大于 0 的有效使用数量")
				return
			}
			if int32(n) > item.Count {
				s.SendFloatingNotice(fmt.Sprintf("数量超出持有上限，当前最多可使用 %d 个", item.Count))
				return
			}
			qty = int32(n)
		}
	default:
		return
	}

	s.applyBagConsumableUse(instanceID, qty)
}

func (s *GameSession) applyBagConsumableUse(instanceID int64, qty int32) {
	if s.player == nil {
		return
	}
	res, err := s.player.UseBagConsumableCount(instanceID, qty)
	if err != nil {
		s.SendSystemNotice(err.Error())
		s.SendFloatingNotice(err.Error())
		return
	}
	if res.Remaining == 0 {
		ackPkt := protocol.NewPacket(protocol.OpInventoryAction)
		ackPkt.AddShort(3)
		ackPkt.AddInt(int32(res.Item.InstanceID))
		_ = s.SendPacket(ackPkt)
	} else {
		s.sendItemSyncPacket(res.Item, 0, res.GridSlot)
	}

	if res.CultivationGained > 0 || res.AuraGained > 0 {
		s.sendCharacterAttributesPanel()
		_ = s.SavePlayer()

		var notice string
		switch {
		case res.CultivationGained > 0 && res.AuraGained > 0:
			notice = fmt.Sprintf("使用 %d 个【%s】，获得 %d 修为、%d 灵气！", res.UsedCount, res.Item.Name, res.CultivationGained, res.AuraGained)
		case res.CultivationGained > 0:
			notice = fmt.Sprintf("使用 %d 个【%s】，获得 %d 修为！", res.UsedCount, res.Item.Name, res.CultivationGained)
		default:
			notice = fmt.Sprintf("使用 %d 个【%s】，获得 %d 灵气！", res.UsedCount, res.Item.Name, res.AuraGained)
		}
		s.SendFloatingNotice(notice)
		s.SendSystemNotice(notice)
		return
	}

	s.SyncVitals()
	_ = s.SavePlayer()

	switch {
	case res.HPRestored > 0 && res.MPRestored > 0:
		s.SendSystemNotice(fmt.Sprintf("使用了【%s】，恢复了 %d 点气血、%d 点法力", res.Item.Name, res.HPRestored, res.MPRestored))
	case res.HPRestored > 0:
		s.SendSystemNotice(fmt.Sprintf("使用了【%s】，恢复了 %d 点气血", res.Item.Name, res.HPRestored))
	default:
		s.SendSystemNotice(fmt.Sprintf("使用了【%s】，恢复了 %d 点法力", res.Item.Name, res.MPRestored))
	}
}

// sendBagCapacityAndWealthSync 向客户端同步背包扩容编码及最新仙晶银两余额（OpCode 1017）
func (s *GameSession) sendBagCapacityAndWealthSync() {
	if s.player == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpPlayerWealth)
	pkt.AddByte(0)
	pkt.AddInt(s.player.CharID)
	pkt.AddInt(4)
	pkt.AddInt(9)
	pkt.AddInt(int32(s.player.BagExpandCode()))
	pkt.AddInt(15)
	pkt.AddInt(clampInt64ToInt32(s.player.Wealth.SilverCoins))
	pkt.AddInt(40)
	pkt.AddInt(clampInt64ToInt32(s.player.Wealth.ReserveCoins))
	pkt.AddInt(17)
	pkt.AddInt(s.player.Wealth.ImmortalCrystals)
	_ = s.SendPacket(pkt)
}

// handleExpandBag 处理背包页签扩容请求，扣除对应仙晶并刷新客户端背包容量与仙晶显示
func (s *GameSession) handleExpandBag(bagTabType int8) {
	if s.player == nil {
		return
	}
	cost, newCap, tabName, err := s.player.ExpandBagTab(bagTabType)
	s.sendBagCapacityAndWealthSync()
	if err != nil {
		s.SendSystemNotice(err.Error())
		return
	}

	_ = s.SavePlayer()
	s.SendSystemNotice(fmt.Sprintf("%s扩容成功！消耗 %d 仙晶，当前容量 %d 格。", tabName, cost, newCap))
	log.Printf("[GameDispatcher] 玩家 %s 扩容%s成功: 页签=%d, 消耗仙晶=%d, 新容量=%d, 编码=%d", s.player.Name, tabName, bagTabType, cost, newCap, s.player.BagExpandCode())
}

// handleOrganizeBag 执行随身背包紧凑重排，并向客户端下发每个道具的全新槽位（OpCode 1009 SubCmd 56）
func (s *GameSession) handleOrganizeBag() {
	if s.player == nil {
		return
	}
	items := s.player.OrganizeBag()
	_ = s.SavePlayer()

	for idx, it := range items {
		rspPkt := protocol.NewPacket(protocol.OpInventoryAction)
		rspPkt.AddShort(56)
		rspPkt.AddInt(int32(it.InstanceID))
		rspPkt.AddShort(int16(idx))
		_ = s.SendPacket(rspPkt)
	}
	log.Printf("[GameDispatcher] 玩家 %s 整理随身背包完成，共整理 %d 件物品", s.player.Name, len(items))
}

func formatItemFallback(item *Item) string {
	return formatItemFallbackForViewer(item, 0)
}

func formatItemFallbackForViewer(item *Item, viewerSect int8) string {
	if item == nil {
		return ""
	}
	if item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		if gemTpl, ok := config.GetGemTemplate(item.TemplateID); ok && gemTpl != nil {
			return config.FormatGemDetailDescription(gemTpl, item.Count)
		}
		cnt := item.Count
		if cnt <= 0 {
			cnt = 1
		}
		descText := "随身携带的修行物资"
		if item.Ext != nil {
			if raw, ok := item.Ext["description"].(string); ok && strings.TrimSpace(raw) != "" {
				descText = raw
			}
		}
		return strings.Join([]string{
			item.Name,
			"*9位置：*0随身",
			fmt.Sprintf("*9数量：*0%d", cnt),
			"*9描述：*0" + descText,
		}, "_")
	}

	colorTag := config.QualityColorTag(item.Quality)
	qualityName := config.QualityTierName(item.Quality)
	title := item.Name
	if item.EnhanceLevel > 0 {
		title = fmt.Sprintf("+%d %s", item.EnhanceLevel, item.Name)
	}
	lines := []string{
		title,
		"*9位置：*0" + EquipSlotName(item.Slot),
		"*9品质：" + colorTag + qualityName,
		fmt.Sprintf("*9等级：*0%d", item.RequiredLevel),
	}
	if item.RequiredSect > 0 {
		if sectVal := config.FormatSectDetailValueForViewer(config.SectDisplayName(item.RequiredSect), viewerSect); sectVal != "" {
			lines = append(lines, "*9门派："+sectVal)
		}
	}
	lines = append(lines, fmt.Sprintf("*9耐久：*0%d/%d", item.Durability, item.MaxDurability))
	// 兜底展示仅显示装备基础与强化属性，避免将镶嵌宝石与资质百分比重复计入“属性：”行
	baseStats := item.Stats
	if item.EnhanceLevel > 0 {
		rate := float64(item.EnhanceLevel) * (config.DefaultUpgradePctPerLevel / 100.0)
		baseStats.PhysAtk += int32(math.Round(float64(item.Stats.PhysAtk) * rate))
		baseStats.MagAtk += int32(math.Round(float64(item.Stats.MagAtk) * rate))
		baseStats.PhysDef += int32(math.Round(float64(item.Stats.PhysDef) * rate))
		baseStats.MagDef += int32(math.Round(float64(item.Stats.MagDef) * rate))
		baseStats.MaxHP += int32(math.Round(float64(item.Stats.MaxHP) * rate))
		baseStats.MaxMP += int32(math.Round(float64(item.Stats.MaxMP) * rate))
		baseStats.Hit += int16(math.Round(float64(item.Stats.Hit) * rate))
	}
	attrAdded := false
	addStatLine := func(label string, val int32) {
		if val <= 0 {
			return
		}
		if !attrAdded {
			lines = append(lines, fmt.Sprintf("*9属性：*3%s +%d", label, val))
			attrAdded = true
		} else {
			lines = append(lines, fmt.Sprintf("　　　*3%s +%d", label, val))
		}
	}
	addStatLine("攻击", baseStats.PhysAtk)
	addStatLine("法攻", baseStats.MagAtk)
	addStatLine("物防", baseStats.PhysDef)
	addStatLine("法防", baseStats.MagDef)
	addStatLine("气血", baseStats.MaxHP)
	addStatLine("法力", baseStats.MaxMP)
	addStatLine("速度", int32(baseStats.Speed))
	addStatLine("命中", int32(baseStats.Hit))
	addStatLine("闪避", int32(baseStats.Dodge))
	critDisplay := int32(baseStats.PhysCrit)
	if critDisplay >= 100 {
		critDisplay /= 100
	}
	addStatLine("暴击", critDisplay)
	if item.CanAppraise() {
		if !item.IsIdentified {
			lines = append(lines, "*9资质：*0未鉴定")
		} else if len(item.Qualifications) > 0 {
			for i, q := range item.Qualifications {
				prefix := "　　　"
				if i == 0 {
					prefix = "*9资质："
				}
				lines = append(lines, fmt.Sprintf("%s*6%s %s +%d%%", prefix, q.StatName, q.TierName, q.Percent))
			}
		}
	}
	lines = config.AppendSocketDetailLines(lines, item.SocketCount, item.BuildSocketEntries())
	lines = append(lines, "*9描述：*0蕴含玄奇道韵的修真异宝")
	return strings.Join(lines, "_")
}

func formatUnknownItem(itemID int32) string {
	return fmt.Sprintf("修真灵物 (编号 %d)_*9位置：*0随身_*9品质：*5上品_*9描述：*0天地造化所钟之物，蕴含无上修真玄机。_*2可仙晶寄售", itemID)
}

// EquipSlotName 返回装备槽位对应的规范中文名称
func EquipSlotName(slot EquipSlot) string {
	switch slot {
	case EquipSlotHelmet:
		return "头部"
	case EquipSlotShoulder:
		return "护肩"
	case EquipSlotArmor:
		return "衣服"
	case EquipSlotBelt:
		return "腰带"
	case EquipSlotPants:
		return "护腿"
	case EquipSlotNecklace:
		return "项链"
	case EquipSlotCloak:
		return "披风"
	case EquipSlotBracer:
		return "护腕"
	case EquipSlotGloves:
		return "手套"
	case EquipSlotShoes:
		return "鞋子"
	case EquipSlotRingLeft:
		return "戒指"
	case EquipSlotRingRgt:
		return "饰品"
	case EquipSlotWeapon:
		return "武器"
	case EquipSlotTalisman:
		return "法宝"
	case EquipSlotWing:
		return "翅膀"
	default:
		return "装备"
	}
}

func clampInt64ToInt32(v int64) int32 {
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	if v < math.MinInt32 {
		return math.MinInt32
	}
	return int32(v)
}

// SyncWealth 实现 npc.SessionBridge 接口，同步银两、仙晶与财富数据（OpCode 1017）并刷新属性面板
func (s *GameSession) SyncWealth() {
	if s.player == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpPlayerWealth)
	pkt.AddByte(0)
	pkt.AddInt(s.player.CharID)
	pkt.AddInt(3)
	pkt.AddInt(15)
	pkt.AddInt(clampInt64ToInt32(s.player.Wealth.SilverCoins))
	pkt.AddInt(40)
	pkt.AddInt(clampInt64ToInt32(s.player.Wealth.ReserveCoins))
	pkt.AddInt(17)
	pkt.AddInt(s.player.Wealth.ImmortalCrystals)
	_ = s.SendPacket(pkt)

	// 同步穿戴装备槽位与图标展示（OpCode 1008 SubCmd 1）
	s.sendPlayerEquips()

	// 即时向客户端下发刷新人物攻防生命与战力面板（OpCode 1006 SubCmd 1 与 OpCode 2500）
	s.sendCharacterAttributesPanel()

	_ = s.SavePlayer()
}

// SyncVitals 向客户端实时同步当前气血、法力、上限、怒气与实力徽章属性（OpCode 1017）
func (s *GameSession) SyncVitals() {
	if s.player == nil {
		return
	}
	p := s.player
	pkt := protocol.NewPacket(protocol.OpPlayerWealth)
	pkt.AddByte(0)
	pkt.AddInt(p.CharID)
	pkt.AddInt(6)
	pkt.AddInt(10)
	pkt.AddInt(p.HP)
	pkt.AddInt(11)
	pkt.AddInt(p.TotalStats.MaxHP)
	pkt.AddInt(12)
	pkt.AddInt(p.MP)
	pkt.AddInt(13)
	pkt.AddInt(p.TotalStats.MaxMP)
	pkt.AddInt(14)
	pkt.AddInt(int32(p.SP))
	pkt.AddInt(39)
	pkt.AddInt(int32(p.RealmBadge))
	_ = s.SendPacket(pkt)
	s.hasSyncedRealmBadge = true
	s.lastSyncedRealmBadge = p.RealmBadge
	s.syncSceneRealmBadge()
	s.broadcastTeamVitals(p.CharID, pkt)
}

// SyncExperience 实现 npc.SessionBridge 接口，同步角色经验与等级（OpCode 1017）
func (s *GameSession) SyncExperience() {
	if s.player == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpPlayerWealth)
	pkt.AddByte(0)
	pkt.AddInt(s.player.CharID)
	pkt.AddInt(2)
	pkt.AddInt(45)
	pkt.AddInt(clampInt64ToInt32(s.player.Exp))
	pkt.AddInt(5)
	pkt.AddInt(int32(s.player.Level))
	_ = s.SendPacket(pkt)

	_ = s.SavePlayer()
}

// SavePlayer 将当前玩家数据完整持久化至存储引擎并自动更新乐观锁版本号
func (s *GameSession) SavePlayer() error {
	store := GlobalStore
	if s.player == nil || store == nil {
		return nil
	}
	s.player.LastSaveTime = time.Now().UnixMilli()
	rec, err := s.player.ToRecord()
	if err != nil {
		return err
	}
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[GameSession] 玩家 %s 存档遭遇存储异常: %v", s.player.Name, r)
		}
	}()
	if err := store.SaveCharacter(rec); err != nil {
		log.Printf("[GameSession] 玩家 %s (ID: %d) 存档失败: %v", s.player.Name, s.player.CharID, err)
		return err
	}
	s.player.Revision = rec.Revision
	return nil
}

