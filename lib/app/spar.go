package app

import (
	"fmt"
	"log"
	"math"
	"sync"
	"time"

	"tw_wind/config"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

const (
	sparSubInvite  int8 = 1 // 服务端推送：通知被邀请方弹出切磋确认界面
	sparSubApply   int8 = 2 // 客户端请求：向目标玩家或试炼 NPC 发起切磋
	sparSubConfirm int8 = 3 // 双向子指令：组队目标切磋二次确认
	sparSubReject  int8 = 4 // 客户端应答：拒绝切磋邀请
	sparSubAccept  int8 = 5 // 客户端应答：接受切磋邀请并开战

	sparMinNormalDamage int32 = 10
)

// SparInviteHub 管理在线玩家之间的待处理切磋邀请索引
type SparInviteHub struct {
	mu      sync.Mutex
	pending map[int32]int32
}

// GlobalSparHub 全局切磋邀请协调中心单例
var GlobalSparHub = NewSparInviteHub()

// NewSparInviteHub 创建新的切磋邀请协调中心实例
func NewSparInviteHub() *SparInviteHub {
	return &SparInviteHub{
		pending: make(map[int32]int32),
	}
}

// Reset 清空所有尚未应答的切磋邀请状态
func (h *SparInviteHub) Reset() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pending = make(map[int32]int32)
}

// SetPending 登记发起方对目标角色的一条有效切磋邀请
func (h *SparInviteHub) SetPending(targetID, inviterID int32) {
	if targetID <= 0 || inviterID <= 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pending[targetID] = inviterID
}

// ConsumePending 校验并原子消费指定双方的待处理切磋邀请
func (h *SparInviteHub) ConsumePending(targetID, inviterID int32) bool {
	if targetID <= 0 || inviterID <= 0 {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	recorded, ok := h.pending[targetID]
	if !ok || recorded != inviterID {
		return false
	}
	delete(h.pending, targetID)
	return true
}

// ClearMatching 在拒绝或失效时清理匹配的切磋邀请记录
func (h *SparInviteHub) ClearMatching(targetID, inviterID int32) bool {
	if targetID <= 0 || inviterID <= 0 {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	recorded, ok := h.pending[targetID]
	if !ok || recorded != inviterID {
		return false
	}
	delete(h.pending, targetID)
	return true
}

// ClearCharacter 清理某角色作为邀请方或受邀方的全部未决切磋邀请
func (h *SparInviteHub) ClearCharacter(charID int32) {
	if charID <= 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.pending, charID)
	for targetID, inviterID := range h.pending {
		if inviterID == charID {
			delete(h.pending, targetID)
		}
	}
}

type sparFighter struct {
	session      *GameSession
	player       *Player
	unitID       int32
	camp         int16
	name         string
	modelID      int32
	sectID       int16
	avatarID     int16
	level        int16
	hp           int32
	maxHP        int32
	mp           int32
	maxMP        int32
	sp           int16
	maxSP        int16
	physAtk      int32
	magAtk       int32
	physDef      int32
	magDef       int32
	physCrit     int16
	magCrit      int16
	speed        int16
	savedHP      int32
	savedMP      int32
	savedSP      int16
	toggleSkill  string
	skills       map[int32]*LearnedSkill
	buffs        []ActiveBuff
	cooldowns    map[int32]int32
	pendingCmd   *sparSubmittedCommand
	autoBattle   bool
	autoCmd      *BattleCommand
	autoTimer    *time.Timer
	ackReceived  bool
	defending    bool
}

func (f *sparFighter) stopAutoTimer() {
	if f != nil && f.autoTimer != nil {
		f.autoTimer.Stop()
		f.autoTimer = nil
	}
}

type sparSubmittedCommand struct {
	cmd       BattleCommand
	logic     *config.SkillLogic
	skillName string
	skillLvl  int16
	itemHeal  int32
	itemMana  int32
	itemName  string
	isAuto    bool
}

type sparOutboundPacket struct {
	dst *GameSession
	pkt *protocol.Packet
}

// SparBattle 维护两名玩家实时同步回合制切磋的完整状态机
type SparBattle struct {
	mu            sync.Mutex
	fighters      [2]*sparFighter
	round         int32
	nextEffectKey int16
	turnOpenedAt  time.Time
	awaitingAck   bool
	pendingEnd    bool
	winnerIdx     int
	fledIdx       int
	finished      bool
}

func lockSessionsInOrder(a, b *GameSession) {
	if a == nil && b == nil {
		return
	}
	if a == b || b == nil {
		a.mu.Lock()
		return
	}
	if a == nil {
		b.mu.Lock()
		return
	}
	if a.id < b.id {
		a.mu.Lock()
		b.mu.Lock()
		return
	}
	b.mu.Lock()
	a.mu.Lock()
}

func unlockSessionsInOrder(a, b *GameSession) {
	if a == nil && b == nil {
		return
	}
	if a == b || b == nil {
		a.mu.Unlock()
		return
	}
	if a == nil {
		b.mu.Unlock()
		return
	}
	if a.id < b.id {
		b.mu.Unlock()
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	b.mu.Unlock()
}

func newSparInvitePacket(from scenePlayerSnapshot) *protocol.Packet {
	level := int16(from.Level)
	if level <= 0 {
		level = 1
	}
	sectCode := from.SectCode
	if sectCode <= 0 || sectCode > 8 {
		sectCode = 1
	}
	return protocol.NewPacket(protocol.OpSparPacket).
		AddByte(sparSubInvite).
		AddInt(from.CharID).
		AddInt(from.CharID).
		AddByte(1).
		AddString(from.Name).
		AddShort(level).
		AddShort(int16(sectCode))
}

// handleSparPacket 处理玩家切磋邀请、拒绝与应战全部子协议（OpCode 1157）
func (s *GameSession) handleSparPacket(pkt *protocol.Packet) {
	if pkt == nil || len(pkt.Elements) == 0 {
		return
	}
	subCmdVal, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	subCmd := int8(subCmdVal)

	if len(pkt.Elements) < 2 {
		return
	}

	switch subCmd {
	case sparSubApply, sparSubConfirm:
		peerIdx := 1
		if len(pkt.Elements) >= 3 {
			peerIdx = 2
		}
		targetVal, ok := pkt.GetInteger(peerIdx)
		if !ok {
			return
		}
		s.handleSparApply(int32(targetVal))
	case sparSubReject, sparSubAccept:
		inviterVal, ok := pkt.GetInteger(1)
		if !ok {
			return
		}
		inviterID := int32(inviterVal)
		if subCmd == sparSubReject {
			s.handleSparReject(inviterID)
		} else {
			s.handleSparAccept(inviterID)
		}
	}
}

func (s *GameSession) handleSparApply(targetID int32) {
	s.mu.Lock()
	if s.closed.Load() || s.stage != StageInWorld || s.player == nil {
		s.mu.Unlock()
		return
	}
	if s.battle != nil && s.battle.active {
		s.mu.Unlock()
		s.SendSystemNotice("正在战斗中，无法发起切磋。")
		return
	}
	if def, found := npc.GetNPC(targetID); found {
		s.StartTrialBattle(def)
		s.mu.Unlock()
		return
	}
	if targetID <= 0 || targetID == s.player.CharID {
		s.mu.Unlock()
		s.SendSystemNotice("无法对自己发起切磋。")
		return
	}
	fromSnap, ok := s.snapshotFromPlayer()
	s.mu.Unlock()
	if !ok {
		return
	}

	targetSession, found := GlobalSceneHub.GetSession(targetID)
	if !found || targetSession == nil {
		s.SendSystemNotice("对方当前不在线，无法切磋。")
		return
	}

	targetSession.mu.Lock()
	if targetSession.closed.Load() || targetSession.stage != StageInWorld || targetSession.player == nil {
		targetSession.mu.Unlock()
		s.SendSystemNotice("对方当前不在线，无法切磋。")
		return
	}
	if targetSession.battle != nil && targetSession.battle.active {
		targetSession.mu.Unlock()
		s.SendSystemNotice("对方正在战斗中，请稍后再试。")
		return
	}
	targetMapID := targetSession.player.MapID
	targetName := targetSession.player.Name
	targetSession.mu.Unlock()

	if targetMapID != fromSnap.MapID {
		s.SendSystemNotice("对方与你不在同一场景，无法面对面切磋。")
		return
	}

	GlobalSparHub.SetPending(targetID, fromSnap.CharID)
	_ = targetSession.SendPacket(newSparInvitePacket(fromSnap))
	s.SendSystemNotice(fmt.Sprintf("已向【%s】发出切磋邀请，等待对方回应。", targetName))
}

func (s *GameSession) handleSparReject(inviterID int32) {
	s.mu.Lock()
	if s.closed.Load() || s.stage != StageInWorld || s.player == nil {
		s.mu.Unlock()
		return
	}
	selfID := s.player.CharID
	selfName := s.player.Name
	s.mu.Unlock()

	if !GlobalSparHub.ClearMatching(selfID, inviterID) {
		return
	}

	if inviterSession, ok := GlobalSceneHub.GetSession(inviterID); ok && inviterSession != nil {
		inviterName := ""
		inviterSession.mu.Lock()
		if inviterSession.player != nil {
			inviterName = inviterSession.player.Name
		}
		inviterSession.mu.Unlock()
		inviterSession.SendSystemNotice(fmt.Sprintf("【%s】拒绝了你的切磋邀请。", selfName))
		if inviterName != "" {
			s.SendSystemNotice(fmt.Sprintf("你已拒绝【%s】的切磋邀请。", inviterName))
			return
		}
	}
	s.SendSystemNotice("你已拒绝切磋邀请。")
}

func (s *GameSession) handleSparAccept(inviterID int32) {
	s.mu.Lock()
	if s.closed.Load() || s.stage != StageInWorld || s.player == nil {
		s.mu.Unlock()
		return
	}
	if s.battle != nil && s.battle.active {
		s.mu.Unlock()
		s.SendSystemNotice("正在战斗中，无法接受切磋。")
		return
	}
	selfID := s.player.CharID
	s.mu.Unlock()

	if inviterID <= 0 || inviterID == selfID {
		return
	}
	if !GlobalSparHub.ConsumePending(selfID, inviterID) {
		s.SendSystemNotice("切磋邀请已过期或已被取消。")
		return
	}

	inviterSession, ok := GlobalSceneHub.GetSession(inviterID)
	if !ok || inviterSession == nil {
		s.SendSystemNotice("发起切磋的玩家已下线。")
		return
	}

	startPvPSparBattle(inviterSession, s)
}

func buildSparFighter(s *GameSession, camp int16) *sparFighter {
	p := s.player
	p.RecalculateStats()

	modelID := p.SpriteID
	if modelID <= 0 {
		modelID = trialPlayerModelID
	}
	name := p.Name
	if name == "" {
		name = "玩家"
	}

	savedHP, savedMP, savedSP := p.HP, p.MP, p.SP
	battleHP := savedHP
	if battleHP <= 0 {
		battleHP = p.TotalStats.MaxHP
	}
	if battleHP <= 0 {
		battleHP = 100
	}
	maxHP := p.TotalStats.MaxHP
	if maxHP < battleHP {
		maxHP = battleHP
	}

	battleMP := savedMP
	if battleMP < 0 {
		battleMP = 0
	}
	maxMP := p.TotalStats.MaxMP
	if maxMP < battleMP {
		maxMP = battleMP
	}

	maxSP := p.TotalStats.MaxSP
	if maxSP <= 0 {
		maxSP = 150
	}

	toggleSkill := s.activeToggleSkill
	if toggleSkill == "" && p.Skills.Skills != nil {
		for _, sk := range p.Skills.Skills {
			if sk != nil && sk.AutoCast && IsSkillToggleable(sk.Name) {
				toggleSkill = sk.Name
				break
			}
		}
	}

	skillsCopy := make(map[int32]*LearnedSkill, len(p.Skills.Skills))
	for k, sk := range p.Skills.Skills {
		if sk != nil {
			cp := *sk
			skillsCopy[k] = &cp
		}
	}

	return &sparFighter{
		session:     s,
		player:      p,
		unitID:      p.CharID,
		camp:        camp,
		name:        name,
		modelID:     modelID,
		sectID:      p.SectID,
		avatarID:    ResolvePlayerAvatarID(p.SpriteID, p.RaceCode, p.Gender),
		level:       int16(p.Level),
		hp:          battleHP,
		maxHP:       maxHP,
		mp:          battleMP,
		maxMP:       maxMP,
		sp:          savedSP,
		maxSP:       maxSP,
		physAtk:     p.TotalStats.PhysAtk,
		magAtk:      p.TotalStats.MagAtk,
		physDef:     p.TotalStats.PhysDef,
		magDef:      p.TotalStats.MagDef,
		physCrit:    p.TotalStats.PhysCrit,
		magCrit:     p.TotalStats.MagCrit,
		speed:       p.TotalStats.Speed,
		savedHP:     savedHP,
		savedMP:     savedMP,
		savedSP:     savedSP,
		toggleSkill: toggleSkill,
		skills:      skillsCopy,
		cooldowns:   make(map[int32]int32),
	}
}

func startPvPSparBattle(host, guest *GameSession) {
	if host == nil || guest == nil || host == guest {
		return
	}

	lockSessionsInOrder(host, guest)

	if host.closed.Load() || host.stage != StageInWorld || host.player == nil {
		unlockSessionsInOrder(host, guest)
		guest.SendSystemNotice("发起切磋的玩家已离开。")
		return
	}
	if guest.closed.Load() || guest.stage != StageInWorld || guest.player == nil {
		unlockSessionsInOrder(host, guest)
		host.SendSystemNotice("接受切磋的玩家已离开。")
		return
	}
	if (host.battle != nil && host.battle.active) || (guest.battle != nil && guest.battle.active) {
		unlockSessionsInOrder(host, guest)
		host.SendSystemNotice("其中一方已进入战斗，无法开始切磋。")
		guest.SendSystemNotice("其中一方已进入战斗，无法开始切磋。")
		return
	}
	if host.player.MapID != guest.player.MapID {
		unlockSessionsInOrder(host, guest)
		host.SendSystemNotice("双方不在同一场景，无法开启切磋。")
		guest.SendSystemNotice("双方不在同一场景，无法开启切磋。")
		return
	}

	f0 := buildSparFighter(host, 1)
	f1 := buildSparFighter(guest, 2)

	sb := &SparBattle{
		fighters:      [2]*sparFighter{f0, f1},
		round:         1,
		nextEffectKey: 1,
		turnOpenedAt:  time.Now(),
		winnerIdx:     -1,
		fledIdx:       -1,
	}

	now := time.Now()
	host.battle = &BattleSession{
		active:        true,
		round:         1,
		nextEffectKey: 1,
		playerUnitID:  f0.unitID,
		enemyUnitID:   f1.unitID,
		enemyName:     f1.name,
		enemies: []BattleEnemyCombatant{{
			ID:       f1.unitID,
			Position: 1,
			Name:     f1.name,
			Level:    f1.level,
			Sect:     f1.sectID,
			ModelID:  f1.modelID,
			HP:       f1.hp,
			MaxHP:    f1.maxHP,
			MP:       f1.mp,
			MaxMP:    f1.maxMP,
			PhysAtk:  f1.physAtk,
			MagAtk:   f1.magAtk,
			PhysDef:  f1.physDef,
			MagDef:   f1.magDef,
			Speed:    f1.speed,
		}},
		cooldowns:       make(map[int32]int32),
		turnOpenedAt:    now,
		isSpar:          true,
		sparPeerSession: guest,
		spar:            sb,
	}
	host.player.State = StateWaitingCommand
	host.suppressNextBattleMapReload = false

	guest.battle = &BattleSession{
		active:        true,
		round:         1,
		nextEffectKey: 1,
		playerUnitID:  f1.unitID,
		enemyUnitID:   f0.unitID,
		enemyName:     f0.name,
		enemies: []BattleEnemyCombatant{{
			ID:       f0.unitID,
			Position: 1,
			Name:     f0.name,
			Level:    f0.level,
			Sect:     f0.sectID,
			ModelID:  f0.modelID,
			HP:       f0.hp,
			MaxHP:    f0.maxHP,
			MP:       f0.mp,
			MaxMP:    f0.maxMP,
			PhysAtk:  f0.physAtk,
			MagAtk:   f0.magAtk,
			PhysDef:  f0.physDef,
			MagDef:   f0.magDef,
			Speed:    f0.speed,
		}},
		cooldowns:       make(map[int32]int32),
		turnOpenedAt:    now,
		isSpar:          true,
		sparPeerSession: host,
		spar:            sb,
	}
	guest.player.State = StateWaitingCommand
	guest.suppressNextBattleMapReload = false

	GlobalSparHub.ClearCharacter(f0.unitID)
	GlobalSparHub.ClearCharacter(f1.unitID)
	unlockSessionsInOrder(host, guest)

	host.sendCharacterSkillList()
	guest.sendCharacterSkillList()

	sb.start()
	log.Printf("[Spar] 玩家 %s (ID: %d) 与 %s (ID: %d) 开启双人切磋", f0.name, f0.unitID, f1.name, f1.unitID)
}

func (sb *SparBattle) start() {
	sb.mu.Lock()
	out := make([]sparOutboundPacket, 0, 12)
	for _, viewer := range sb.fighters {
		out = append(out, sparOutboundPacket{viewer.session, newBattleResetPacket(viewer.unitID)})
		for _, f := range sb.fighters {
			pkt := newBattleCombatantPacket(
				f.unitID,
				f.modelID,
				f.level,
				f.avatarID,
				f.camp,
				f.hp,
				f.maxHP,
				f.mp,
				f.maxMP,
				f.unitID,
				f.name,
				f.sp,
				1,
				1,
			)
			out = append(out, sparOutboundPacket{viewer.session, pkt})
			out = append(out, sparOutboundPacket{viewer.session, newPlayerArmorAppearancePacket(f.unitID, resolvePlayerArmorAppearance(f.player), false)})
			weaponClass, weaponImageID, weaponEffectID := resolvePlayerWeaponAppearance(f.player)
			for _, wPkt := range buildPlayerWeaponAppearancePackets(f.unitID, f.modelID, weaponClass, weaponImageID, weaponEffectID, false) {
				out = append(out, sparOutboundPacket{viewer.session, wPkt})
			}
		}
	}

	var introEffects []BattleEffect
	for _, f := range sb.fighters {
		if f.toggleSkill == "" {
			continue
		}
		logic := config.GetSkillLogic(f.toggleSkill)
		if logic == nil || logic.Buff == nil {
			continue
		}
		lvl := int16(1)
		if sk, ok := f.skills[logic.ClientID]; ok && sk != nil && sk.Level > 0 {
			lvl = sk.Level
		}
		ab := buildActiveBuffFromSkill(logic, f.toggleSkill, lvl)
		addOrRefreshBuffInSlice(&f.buffs, ab)
		introEffects = append(introEffects, buffBattleEffect(f.unitID, ab, ab.DisplayText))
	}
	if len(introEffects) > 0 {
		immPkt := newBattleImmediateEffectsPacket(introEffects...)
		for _, viewer := range sb.fighters {
			out = append(out, sparOutboundPacket{viewer.session, immPkt})
		}
	}

	for _, viewer := range sb.fighters {
		out = append(out, sparOutboundPacket{viewer.session, newBattleEnterTurnPacket(viewer.unitID, sb.round)})
	}
	sb.mu.Unlock()

	sendSparOutbound(out)
}

func sendSparOutbound(out []sparOutboundPacket) {
	for _, item := range out {
		if item.dst != nil && item.pkt != nil {
			_ = item.dst.SendPacket(item.pkt)
		}
	}
}

func (sb *SparBattle) takeEffectKeyLocked() int16 {
	key := sb.nextEffectKey
	if key <= 0 {
		key = 1
	}
	sb.nextEffectKey++
	if sb.nextEffectKey <= 0 {
		sb.nextEffectKey = 1
	}
	return key
}

func (sb *SparBattle) fighterIndexLocked(s *GameSession) int {
	for i, f := range sb.fighters {
		if f != nil && f.session == s {
			return i
		}
	}
	return -1
}

// ApplyToggleSkill 在切磋进行中开启常驻开关技增益并同步给双方客户端
func (sb *SparBattle) ApplyToggleSkill(s *GameSession, skillName string, logic *config.SkillLogic, lvl int16) {
	if sb == nil || s == nil || logic == nil || logic.Buff == nil {
		return
	}
	sb.mu.Lock()
	if sb.finished {
		sb.mu.Unlock()
		return
	}
	idx := sb.fighterIndexLocked(s)
	if idx < 0 {
		sb.mu.Unlock()
		return
	}
	f := sb.fighters[idx]
	ab := buildActiveBuffFromSkill(logic, skillName, lvl)
	addOrRefreshBuffInSlice(&f.buffs, ab)
	immPkt := newBattleImmediateEffectsPacket(buffBattleEffect(f.unitID, ab, ab.DisplayText))
	out := []sparOutboundPacket{
		{sb.fighters[0].session, immPkt},
		{sb.fighters[1].session, immPkt},
	}
	sb.mu.Unlock()

	sendSparOutbound(out)
}

func (sb *SparBattle) queueActionWithEffectsLocked(
	out *[]sparOutboundPacket,
	attackerID int32,
	actionType int32,
	attackerEffect int32,
	targetID int32,
	targetEffect int32,
	actionName string,
	effects ...BattleEffect,
) {
	if actionName == "" {
		actionName = trialNormalAttackName
	}
	if actionType <= 0 {
		if targetEffect > 100 {
			actionType = battleActionSkill
		} else {
			actionType = battleActionNormal
		}
	}
	effectKey := sb.takeEffectKeyLocked()
	var effPkt *protocol.Packet
	if len(effects) > 0 {
		effPkt = newBattleEffectsPacket(effectKey, effects...)
	}
	actPkt := newBattleActionPacket(sb.round, attackerID, targetID, actionType, attackerEffect, targetEffect, effectKey, actionName)
	for _, viewer := range sb.fighters {
		if effPkt != nil {
			*out = append(*out, sparOutboundPacket{viewer.session, effPkt})
		}
		*out = append(*out, sparOutboundPacket{viewer.session, actPkt})
	}
}

func (sb *SparBattle) ReopenTurnForAutoCancel(s *GameSession) {
	if sb == nil || s == nil {
		return
	}
	sb.mu.Lock()
	if sb.finished {
		sb.mu.Unlock()
		return
	}
	idx := sb.fighterIndexLocked(s)
	if idx < 0 {
		sb.mu.Unlock()
		return
	}
	f := sb.fighters[idx]
	f.stopAutoTimer()
	f.autoBattle = false
	f.autoCmd = nil
	if sb.awaitingAck || sb.pendingEnd {
		sb.mu.Unlock()
		return
	}
	f.pendingCmd = nil
	pkt := newBattleEnterTurnPacket(f.unitID, sb.round)
	sb.mu.Unlock()
	_ = s.SendPacket(pkt)
}

func (sb *SparBattle) scheduleFighterAutoTurnLocked(idx int, expectedRound int32) {
	if sb == nil || idx < 0 || idx >= len(sb.fighters) {
		return
	}
	f := sb.fighters[idx]
	if f == nil || !f.autoBattle || sb.finished || sb.awaitingAck || sb.pendingEnd {
		return
	}
	f.stopAutoTimer()
	delay := autoBattleTurnDelay
	if delay <= 0 {
		delay = 500 * time.Millisecond
	}
	f.autoTimer = time.AfterFunc(delay, func() {
		sb.executeScheduledAutoTurn(idx, expectedRound)
	})
}

func (sb *SparBattle) executeScheduledAutoTurn(idx int, expectedRound int32) {
	if sb == nil || idx < 0 || idx >= len(sb.fighters) {
		return
	}
	sb.mu.Lock()
	if sb.finished || sb.awaitingAck || sb.pendingEnd || sb.round != expectedRound {
		sb.mu.Unlock()
		return
	}
	f := sb.fighters[idx]
	opp := sb.fighters[1-idx]
	if f == nil || opp == nil || !f.autoBattle || f.pendingCmd != nil {
		sb.mu.Unlock()
		return
	}
	f.stopAutoTimer()
	var autoCmd BattleCommand
	if f.autoCmd != nil {
		autoCmd = *f.autoCmd
	} else {
		autoCmd = BattleCommand{
			Action:         battleActionNormal,
			ActorID:        f.unitID,
			ActorPosition:  1,
			TargetID:       opp.unitID,
			TargetPosition: 1,
			Confirmed:      1,
		}
	}
	sess := f.session
	oppID := opp.unitID
	sb.mu.Unlock()

	if sess == nil || sess.closed.Load() {
		return
	}
	sess.mu.Lock()
	if sess.closed.Load() || sess.battle == nil || !sess.battle.active || sess.battle.spar != sb {
		sess.mu.Unlock()
		return
	}
	autoCmd.Side = int8(expectedRound)
	autoCmd.ActorID = sess.battle.playerUnitID
	autoCmd.TargetID = oppID
	autoCmd.TargetPosition = 1
	autoCmd.Manual = false
	autoCmd.Legacy = false
	sess.applyConfiguredAutoSkillToCommand(&autoCmd)
	if (autoCmd.Action == battleActionNormal || autoCmd.Action == battleActionSkill) &&
		(autoCmd.TargetID == 0 || autoCmd.TargetID == autoCmd.ActorID) {
		autoCmd.TargetID = oppID
		autoCmd.TargetPosition = 1
	}
	autoCopy := autoCmd
	sess.battle.autoBattle = true
	sess.battle.autoPlayerCmd = &autoCopy
	sub := sess.buildSparSubmittedCommandLocked(sess.battle, autoCmd)
	sub.isAuto = true
	sess.mu.Unlock()

	sb.SubmitCommand(sess, sub)
}

func (sb *SparBattle) IsTurnTimedOut() bool {
	if sb == nil {
		return false
	}
	sb.mu.Lock()
	defer sb.mu.Unlock()
	return !sb.finished && !sb.awaitingAck && !sb.turnOpenedAt.IsZero() && time.Since(sb.turnOpenedAt) >= battleAutoTimeout
}

// SubmitCommand 提交单方切磋回合操作并在双方就绪后同步结算整回合
func (sb *SparBattle) SubmitCommand(s *GameSession, sub *sparSubmittedCommand) {
	if sb == nil || s == nil || sub == nil {
		return
	}

	sb.mu.Lock()
	if sb.finished {
		sb.mu.Unlock()
		return
	}
	idx := sb.fighterIndexLocked(s)
	if idx < 0 {
		sb.mu.Unlock()
		return
	}
	actor := sb.fighters[idx]
	opp := sb.fighters[1-idx]
	actor.stopAutoTimer()

	if sub.cmd.Action == battleActionFlee {
		sb.fighters[0].stopAutoTimer()
		sb.fighters[1].stopAutoTimer()
		sb.finished = true
		sb.winnerIdx = 1 - idx
		sb.fledIdx = idx
		sb.mu.Unlock()
		sb.finishWithOutcome(1-idx, idx, "")
		return
	}

	if sb.awaitingAck || sb.pendingEnd || actor.pendingCmd != nil {
		sb.mu.Unlock()
		return
	}

	sub.cmd.ActorID = actor.unitID
	if (sub.cmd.Action == battleActionNormal || sub.cmd.Action == battleActionSkill) &&
		(sub.cmd.TargetID == 0 || sub.cmd.TargetID == actor.unitID) {
		sub.cmd.TargetID = opp.unitID
	}
	if sub.isAuto {
		actor.autoBattle = true
		cmdCopy := sub.cmd
		actor.autoCmd = &cmdCopy
	} else if sub.cmd.Manual {
		actor.autoBattle = false
		actor.autoCmd = nil
	}
	actor.pendingCmd = sub

	if opp.pendingCmd == nil {
		sb.mu.Unlock()
		return
	}

	out := sb.completeRoundLocked()
	sb.mu.Unlock()

	sendSparOutbound(out)
}

func (f *sparFighter) toCombatStats(isMagical bool) config.BattleStats {
	base := config.BattleStats{
		ID:              f.unitID,
		Level:           int32(f.level),
		HP:              f.hp,
		MaxHP:           f.maxHP,
		MP:              f.mp,
		MaxMP:           f.maxMP,
		PhysicalAttack:  f.physAtk,
		MagicalAttack:   f.magAtk,
		PhysicalDefense: f.physDef,
		MagicalDefense:  f.magDef,
	}
	crit := 0.08 + float64(f.magCrit)/10000.0
	if !isMagical {
		crit = 0.08 + float64(f.physCrit)/10000.0
	}
	base.CritRate = crit
	return applyBuffsToCombatStats(f.buffs, base, isMagical)
}

func (f *sparFighter) effectiveSpeed() int32 {
	spd := int32(f.speed)
	for _, bf := range f.buffs {
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		for _, eff := range bf.Effects {
			if eff.EffectKey == "速度" {
				v := eff.Calc(bf.SkillLevel)
				if eff.IsPercent {
					spd += int32(math.Round(float64(f.speed) * v))
				} else {
					spd += int32(math.Round(v))
				}
			}
		}
	}
	return spd
}

func (sb *SparBattle) completeRoundLocked() []sparOutboundPacket {
	out := make([]sparOutboundPacket, 0, 12)
	for _, f := range sb.fighters {
		f.defending = f.pendingCmd != nil && f.pendingCmd.cmd.Action == battleActionDefend
	}

	order := [2]int{0, 1}
	if sb.fighters[1].effectiveSpeed() > sb.fighters[0].effectiveSpeed() {
		order = [2]int{1, 0}
	}

	for _, actorIdx := range order {
		actor := sb.fighters[actorIdx]
		target := sb.fighters[1-actorIdx]
		sub := actor.pendingCmd
		if sub == nil || actor.hp <= 0 {
			continue
		}

		sb.executeFighterActionLocked(&out, actor, target, sub)
		if target.hp <= 0 {
			sb.pendingEnd = true
			sb.winnerIdx = actorIdx
			break
		}
	}

	if !sb.pendingEnd {
		for idx, f := range sb.fighters {
			sb.tickFighterEndOfRoundLocked(&out, idx, f)
			if f.hp <= 0 && !sb.pendingEnd {
				sb.pendingEnd = true
				sb.winnerIdx = 1 - idx
			}
		}
	}

	sb.awaitingAck = true
	sb.fighters[0].ackReceived = false
	sb.fighters[1].ackReceived = false
	playPkt := newBattleRoundPlayPacket(sb.round)
	out = append(out,
		sparOutboundPacket{sb.fighters[0].session, playPkt},
		sparOutboundPacket{sb.fighters[1].session, playPkt},
	)
	return out
}

func (sb *SparBattle) executeFighterActionLocked(out *[]sparOutboundPacket, actor, target *sparFighter, sub *sparSubmittedCommand) {
	cmd := sub.cmd
	switch cmd.Action {
	case battleActionDefend:
		actor.sp = clampInt16(int32(actor.sp)+int32(defaultBattleDefendSPGain), 0, int32(actor.maxSP))
		sb.queueActionWithEffectsLocked(
			out,
			actor.unitID,
			battleActionDefend,
			0,
			0,
			0,
			"防御",
			actionMarkerBattleEffect(actor.unitID),
		)

	case battleActionUseItem:
		if sub.itemHeal <= 0 && sub.itemMana <= 0 {
			sb.queueActionWithEffectsLocked(
				out,
				actor.unitID,
				battleActionUseItem,
				0,
				actor.unitID,
				0,
				"空包",
				actionMarkerBattleEffect(actor.unitID),
			)
			return
		}
		effects := applyConsumableRestoreEffects(actor.unitID, &actor.hp, actor.maxHP, &actor.mp, actor.maxMP, sub.itemHeal, sub.itemMana)
		itemName := sub.itemName
		if itemName == "" {
			itemName = "金创药"
		}
		sb.queueActionWithEffectsLocked(
			out,
			actor.unitID,
			battleActionUseItem,
			0,
			actor.unitID,
			0,
			itemName,
			effects...,
		)

	case battleActionSkill:
		if sb.executeSparSkillLocked(out, actor, target, sub) {
			return
		}
		sb.executeSparNormalAttackLocked(out, actor, target)

	default:
		sb.executeSparNormalAttackLocked(out, actor, target)
	}
}

func (sb *SparBattle) executeSparSkillLocked(out *[]sparOutboundPacket, actor, target *sparFighter, sub *sparSubmittedCommand) bool {
	logic := sub.logic
	if logic == nil {
		return false
	}
	costMP := defaultBattleSkillMPCost
	if logic.CostMP > 0 {
		costMP = logic.CostMP
	}
	if actor.mp < costMP {
		return false
	}

	actor.mp -= costMP
	actor.sp = clampInt16(int32(actor.sp)+int32(defaultBattleSkillSPGain), 0, int32(actor.maxSP))

	isMagical := logic.Formula.EffectType != config.EffectTypePhysicalDamage
	caster := actor.toCombatStats(isMagical)
	caster.DamageBonus += calcSkillDamageBonusFromBuffs(actor.buffs, logic)

	var candidates []config.BattleStats
	primaryTargetID := target.unitID
	if logic.Scope == config.SkillScopeAlly || logic.Scope == config.SkillScopeSelf {
		primaryTargetID = actor.unitID
		candidates = append(candidates, caster)
	} else {
		defender := target.toCombatStats(isMagical)
		candidates = append(candidates, defender)
	}

	skillLevel := sub.skillLvl
	if skillLevel <= 0 {
		skillLevel = 1
	}
	plan := logic.Execute(caster, int32(skillLevel), primaryTargetID, candidates)
	var effects []BattleEffect

	for _, hit := range plan.Hits {
		if hit.IsHeal {
			actual := hit.Amount
			if actor.hp+actual > actor.maxHP {
				actual = actor.maxHP - actor.hp
			}
			if actual < 0 {
				actual = 0
			}
			actor.hp += actual
			effects = append(effects, healingBattleEffect(actor.unitID, actual))
			continue
		}
		if logic.Formula.EffectType != 0 {
			dmg := hit.Amount
			if target.defending {
				dmg = (dmg + 1) / 2
			}
			if dmg < sparMinNormalDamage {
				dmg = sparMinNormalDamage
			}
			target.hp -= dmg
			effCode := battleNormalEffectCode
			if target.hp <= 0 {
				target.hp = 0
				effCode = battleLethalEffectCode
			}
			effects = append(effects, damageBattleEffect(target.unitID, dmg, effCode))
		}
	}

	if logic.Buff != nil {
		ab := buildActiveBuffFromSkill(logic, sub.skillName, skillLevel)
		if logic.Buff.TargetSelf || logic.Scope == config.SkillScopeSelf || logic.Scope == config.SkillScopeAlly {
			addOrRefreshBuffInSlice(&actor.buffs, ab)
			effects = append(effects, buffBattleEffect(actor.unitID, ab, ab.DisplayText))
		} else {
			addOrRefreshBuffInSlice(&target.buffs, ab)
			effects = append(effects, buffBattleEffect(target.unitID, ab, ab.DisplayText))
		}
	}

	if mpEffect, ok := resourceBattleEffect(actor.unitID, "MP", costMP); ok {
		effects = append(effects, mpEffect)
	}

	actionTarget := primaryTargetID
	if len(plan.Hits) > 0 {
		actionTarget = plan.Hits[0].TargetID
	}
	sb.queueActionWithEffectsLocked(
		out,
		actor.unitID,
		battleActionSkill,
		plan.AttackerEffect,
		actionTarget,
		plan.TargetEffect,
		sub.skillName,
		effects...,
	)
	return true
}

func (sb *SparBattle) executeSparNormalAttackLocked(out *[]sparOutboundPacket, actor, target *sparFighter) {
	attacker := actor.toCombatStats(false)
	defender := target.toCombatStats(false)
	dmg := attacker.PhysicalAttack - defender.PhysicalDefense/2 + int32(actor.level)*4
	if defender.DefenseBonus > 0 {
		dmg = int32(math.Round(float64(dmg) * math.Max(0.2, 1.0-defender.DefenseBonus)))
	}
	if target.defending {
		dmg = (dmg + 1) / 2
	}
	if dmg < sparMinNormalDamage {
		dmg = sparMinNormalDamage
	}

	target.hp -= dmg
	actor.sp = clampInt16(int32(actor.sp)+int32(defaultBattleAttackSPGain), 0, int32(actor.maxSP))

	effCode := battleNormalEffectCode
	if target.hp <= 0 {
		target.hp = 0
		effCode = battleLethalEffectCode
	}
	sb.queueActionWithEffectsLocked(
		out,
		actor.unitID,
		battleActionNormal,
		0,
		target.unitID,
		0,
		trialNormalAttackName,
		damageBattleEffect(target.unitID, dmg, effCode),
	)
}

func (sb *SparBattle) tickFighterEndOfRoundLocked(out *[]sparOutboundPacket, idx int, f *sparFighter) {
	for skillID, rem := range f.cooldowns {
		if rem <= 1 {
			delete(f.cooldowns, skillID)
		} else {
			f.cooldowns[skillID] = rem - 1
		}
	}
	if len(f.buffs) == 0 {
		return
	}

	var tickEffects []BattleEffect
	kept := make([]ActiveBuff, 0, len(f.buffs))
	for _, bf := range f.buffs {
		if bf.IsPermanent {
			kept = append(kept, bf)
			continue
		}
		if bf.RemainingTurns <= 0 {
			continue
		}
		switch bf.BuffType {
		case config.BuffTypeRegenHP:
			heal := bf.Value
			if heal > 0 && f.hp > 0 {
				if f.hp+heal > f.maxHP {
					heal = f.maxHP - f.hp
				}
				if heal > 0 {
					f.hp += heal
					tickEffects = append(tickEffects, healingBattleEffect(f.unitID, heal))
				}
			}
		case config.BuffTypeRegenMP:
			mana := bf.Value
			if mana > 0 {
				if f.mp+mana > f.maxMP {
					mana = f.maxMP - f.mp
				}
				if mana > 0 {
					f.mp += mana
					tickEffects = append(tickEffects, BattleEffect{
						EntityID:   f.unitID,
						Display:    mana,
						EffectType: battleEffectCurrentMP,
						Delta:      mana,
						Text:       fmt.Sprintf("+%d", mana),
					})
				}
			}
		case config.BuffTypeDotDamage:
			dmg := bf.Value
			if dmg <= 0 {
				dmg = sparMinNormalDamage
			}
			f.hp -= dmg
			effCode := battleNormalEffectCode
			if f.hp <= 0 {
				f.hp = 0
				effCode = battleLethalEffectCode
			}
			tickEffects = append(tickEffects, damageBattleEffect(f.unitID, dmg, effCode))
		}

		bf.RemainingTurns--
		tickEffects = append(tickEffects, buffTickBattleEffect(f.unitID, bf))
		if bf.RemainingTurns > 0 {
			kept = append(kept, bf)
		}
	}
	f.buffs = kept

	if len(tickEffects) > 0 {
		oppID := sb.fighters[1-idx].unitID
		sb.queueActionWithEffectsLocked(
			out,
			f.unitID,
			battleActionDefend,
			0,
			oppID,
			0,
			"状态结算",
			tickEffects...,
		)
	}
}

// HandleAck 记录客户端动画播放完成确认并在双方确认后推进或结束切磋
func (sb *SparBattle) HandleAck(s *GameSession) {
	if sb == nil || s == nil {
		return
	}
	sb.mu.Lock()
	if sb.finished || !sb.awaitingAck {
		sb.mu.Unlock()
		return
	}
	idx := sb.fighterIndexLocked(s)
	if idx < 0 {
		sb.mu.Unlock()
		return
	}
	sb.fighters[idx].ackReceived = true
	if !sb.fighters[0].ackReceived || !sb.fighters[1].ackReceived {
		sb.mu.Unlock()
		return
	}

	if sb.pendingEnd {
		sb.fighters[0].stopAutoTimer()
		sb.fighters[1].stopAutoTimer()
		sb.finished = true
		winnerIdx := sb.winnerIdx
		fledIdx := sb.fledIdx
		sb.mu.Unlock()
		sb.finishWithOutcome(winnerIdx, fledIdx, "")
		return
	}

	sb.awaitingAck = false
	sb.round++
	for _, f := range sb.fighters {
		f.pendingCmd = nil
		f.defending = false
	}
	sb.turnOpenedAt = time.Now()
	out := []sparOutboundPacket{
		{sb.fighters[0].session, newBattleEnterTurnPacket(sb.fighters[0].unitID, sb.round)},
		{sb.fighters[1].session, newBattleEnterTurnPacket(sb.fighters[1].unitID, sb.round)},
	}
	for i, f := range sb.fighters {
		if f != nil && f.autoBattle {
			sb.scheduleFighterAutoTurnLocked(i, sb.round)
		}
	}
	sb.mu.Unlock()

	sendSparOutbound(out)
}

// HandleDisconnect 在任意参战方掉线或关闭连接时立即安全收束切磋
func (sb *SparBattle) HandleDisconnect(s *GameSession) {
	if sb == nil || s == nil {
		return
	}
	sb.mu.Lock()
	if sb.finished {
		sb.mu.Unlock()
		return
	}
	dcIdx := sb.fighterIndexLocked(s)
	if dcIdx < 0 {
		sb.mu.Unlock()
		return
	}
	sb.fighters[0].stopAutoTimer()
	sb.fighters[1].stopAutoTimer()
	sb.finished = true
	winnerIdx := 1 - dcIdx
	dcName := sb.fighters[dcIdx].name
	sb.mu.Unlock()

	sb.finishWithOutcome(winnerIdx, -1, dcName)
}

func (sb *SparBattle) finishWithOutcome(winnerIdx, fledIdx int, disconnectedName string) {
	f0, f1 := sb.fighters[0], sb.fighters[1]
	f0.stopAutoTimer()
	f1.stopAutoTimer()
	s0, s1 := f0.session, f1.session

	lockSessionsInOrder(s0, s1)
	restoreFighterSession := func(f *sparFighter) bool {
		if f == nil || f.session == nil || f.player == nil {
			return false
		}
		f.player.HP = clampPositiveInt32(f.savedHP, 1, f.player.TotalStats.MaxHP)
		f.player.MP = clampNonNegativeInt32(f.savedMP, f.player.TotalStats.MaxMP)
		f.player.SP = clampInt16(int32(f.savedSP), 0, int32(f.player.TotalStats.MaxSP))
		f.player.State = StateNone
		f.session.battle = nil
		f.session.suppressNextBattleMapReload = true
		return !f.session.closed.Load()
	}
	alive0 := restoreFighterSession(f0)
	alive1 := restoreFighterSession(f1)
	unlockSessionsInOrder(s0, s1)

	notifyAndSync := func(idx int, f, opp *sparFighter, alive bool) {
		if !alive || f == nil || f.session == nil {
			return
		}
		_ = f.session.SendPacket(newBattleFinishPacket(f.unitID))
		f.session.mu.Lock()
		f.session.SyncVitals()
		f.session.SyncWealth()
		if disconnectedName != "" && idx == winnerIdx {
			msg := fmt.Sprintf("对手【%s】已离开游戏，切磋自动结束，双方状态已恢复。", disconnectedName)
			f.session.SendSystemNotice(msg)
			f.session.SendFloatingNotice(msg)
		} else if fledIdx >= 0 {
			if idx == fledIdx {
				msg := fmt.Sprintf("你已主动撤离与【%s】的切磋，状态已恢复。", opp.name)
				f.session.SendSystemNotice(msg)
				f.session.SendFloatingNotice(msg)
			} else {
				msg := fmt.Sprintf("【%s】在切磋中主动撤退，你获胜了！双方状态已恢复。", opp.name)
				f.session.SendSystemNotice(msg)
				f.session.SendFloatingNotice(msg)
			}
		} else if idx == winnerIdx {
			f.session.SendSystemNotice(fmt.Sprintf("切磋大捷！你成功击败了【%s】，双方气血与状态已恢复。", opp.name))
			f.session.SendFloatingNotice(fmt.Sprintf("在与%s切磋中,你技高一筹胜出", opp.name))
		} else {
			f.session.SendSystemNotice(fmt.Sprintf("切磋惜败：不敌【%s】，已为你自动恢复切磋前全部状态。", opp.name))
			f.session.SendFloatingNotice(fmt.Sprintf("在与%s切磋中,你技不如人落败", opp.name))
		}
		_ = f.session.SavePlayer()
		f.session.mu.Unlock()
	}

	notifyAndSync(0, f0, f1, alive0)
	notifyAndSync(1, f1, f0, alive1)

	if disconnectedName == "" && fledIdx < 0 && (winnerIdx == 0 || winnerIdx == 1) {
		winner := sb.fighters[winnerIdx]
		loser := sb.fighters[1-winnerIdx]
		if winner != nil && loser != nil {
			broadcastSparWorldNotice(winner.name, loser.name, s0, s1)
		}
	}
}

// broadcastSparWorldNotice 向全服在线玩家的世界频道下发切磋胜负系统白字播报
func broadcastSparWorldNotice(winnerName, loserName string, participants ...*GameSession) {
	msg := fmt.Sprintf("*0经过一番龙争虎斗，玩家%s趁对手破绽一出，攻其不备，将玩家%s击败，大获全胜！", winnerName, loserName)
	pkt := newChatPacket(chatChannelWorld, "系统", "", msg)
	delivered := make(map[*GameSession]bool)

	for _, entry := range GlobalSceneHub.ListAllEntries(0) {
		if entry.session == nil || delivered[entry.session] {
			continue
		}
		if entry.session.shouldReceiveChat(chatChannelWorld, 0) {
			_ = entry.session.SendPacket(pkt)
			delivered[entry.session] = true
		}
	}

	for _, sess := range participants {
		if sess == nil || delivered[sess] {
			continue
		}
		if sess.shouldReceiveChat(chatChannelWorld, 0) {
			_ = sess.SendPacket(pkt)
			delivered[sess] = true
		}
	}
}

// GetSparFighterVitals 返回当前切磋战场中玩家与对手的实时生命、法力与怒气快照
func (s *GameSession) GetSparFighterVitals() (selfHP, selfMP int32, selfSP int16, oppHP, oppMP int32, ok bool) {
	s.mu.Lock()
	var spar *SparBattle
	if s.battle != nil {
		spar = s.battle.spar
	}
	s.mu.Unlock()
	if spar == nil {
		return 0, 0, 0, 0, 0, false
	}

	spar.mu.Lock()
	defer spar.mu.Unlock()
	if spar.finished {
		return 0, 0, 0, 0, 0, false
	}
	idx := spar.fighterIndexLocked(s)
	if idx < 0 {
		return 0, 0, 0, 0, 0, false
	}
	me := spar.fighters[idx]
	opp := spar.fighters[1-idx]
	return me.hp, me.mp, me.sp, opp.hp, opp.mp, true
}

func clampPositiveInt32(val, minVal, maxVal int32) int32 {
	if val < minVal {
		val = minVal
	}
	if maxVal > 0 && val > maxVal {
		val = maxVal
	}
	return val
}

func clampNonNegativeInt32(val, maxVal int32) int32 {
	if val < 0 {
		val = 0
	}
	if maxVal > 0 && val > maxVal {
		val = maxVal
	}
	return val
}
