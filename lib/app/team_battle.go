package app

import (
	"fmt"
	"log"
	"math"
	"sort"
	"sync"
	"time"

	"tw_wind/config"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

type teamSubmittedCommand struct {
	cmd       BattleCommand
	logic     *config.SkillLogic
	skillName string
	skillLvl  int16
	itemHeal  int32
	itemMana  int32
	itemName  string
	isAuto    bool
}

type teamOutboundPacket struct {
	dst *GameSession
	pkt *protocol.Packet
}

type teamFighter struct {
	session               *GameSession
	player                *Player
	charID                int32
	position              int16
	name                  string
	sectID                int16
	avatarID              int16
	level                 int16
	modelID               int32
	hp                    int32
	maxHP                 int32
	mp                    int32
	maxMP                 int32
	sp                    int16
	maxSP                 int16
	physAtk               int32
	magAtk                int32
	physDef               int32
	magDef                int32
	physCrit              int16
	magCrit               int16
	physCritResist        int16
	magCritResist         int16
	physDamageReduce      int16
	magDamageReduce       int16
	physFlatDamage        int32
	magFlatDamage         int32
	speed                 int16
	buffs                 []ActiveBuff
	toggleSkill           string
	pendingCmd            *teamSubmittedCommand
	autoBattle            bool
	autoCmd               *BattleCommand
	autoTimer             *time.Timer
	ackReceived           bool
	defending             bool
	fled                  bool
	disconnected          bool
	autoSkillCleared      bool
	preferPanelAutoSkill  bool
	hasAutoClientCmd      bool
	lastAutoClientAction  int32
	lastAutoClientSkillID int32
}

func (f *teamFighter) stopAutoTimer() {
	if f != nil && f.autoTimer != nil {
		f.autoTimer.Stop()
		f.autoTimer = nil
	}
}

// TeamBattle 管理多玩家组队协同进入的实时同步回合制 PvE 战斗状态机
type TeamBattle struct {
	mu            sync.Mutex
	leaderID      int32
	npcDef        *npc.Definition
	fighters      []*teamFighter
	enemies       []BattleEnemyCombatant
	round         int32
	nextEffectKey int16
	turnOpenedAt  time.Time
	awaitingAck   bool
	pendingEnd    bool
	outcome       int8
	finished      bool
}

func newBattleReadyPacket(unitID int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleCommand).AddInt(101).AddInt(unitID)
}

func flushTeamPackets(out []teamOutboundPacket) {
	for _, msg := range out {
		if msg.dst != nil && msg.pkt != nil && !msg.dst.isClosed() {
			_ = msg.dst.SendPacket(msg.pkt)
		}
	}
}

func newTeamFighterFromPlayer(sess *GameSession, p *Player, pos int16) *teamFighter {
	p.RecalculateStats()
	if p.HP <= 0 {
		p.HP = p.TotalStats.MaxHP
	}
	if p.MP < 0 {
		p.MP = 0
	}

	modelID := p.SpriteID
	if modelID <= 0 {
		modelID = trialPlayerModelID
	}
	name := p.Name
	if name == "" {
		name = "玩家"
	}
	maxSP := p.TotalStats.MaxSP
	if maxSP <= 0 {
		maxSP = 100
	}
	speed := p.TotalStats.Speed
	if speed <= 0 {
		speed = 100
	}
	physAtk := p.TotalStats.PhysAtk
	if physAtk < 180 {
		physAtk = 180 + int32(p.Level)*15
	}
	magAtk := p.TotalStats.MagAtk
	if magAtk < 180 {
		magAtk = 180 + int32(p.Level)*15
	}

	return &teamFighter{
		session:     sess,
		player:      p,
		charID:      p.CharID,
		position:    pos,
		name:        name,
		sectID:      p.SectID,
		avatarID:    ResolvePlayerAvatarID(p.SpriteID, p.RaceCode, p.Gender),
		level:       int16(p.Level),
		modelID:     modelID,
		hp:          p.HP,
		maxHP:       p.TotalStats.MaxHP,
		mp:          p.MP,
		maxMP:       p.TotalStats.MaxMP,
		sp:          p.SP,
		maxSP:       maxSP,
		physAtk:     physAtk,
		magAtk:      magAtk,
		physDef:     p.TotalStats.PhysDef,
		magDef:      p.TotalStats.MagDef,
		physCrit:         p.TotalStats.PhysCrit,
		magCrit:          p.TotalStats.MagCrit,
		physCritResist:   p.TotalStats.PhysCritResist,
		magCritResist:    p.TotalStats.MagCritResist,
		physDamageReduce: p.TotalStats.PhysDamageReduce,
		magDamageReduce:  p.TotalStats.MagDamageReduce,
		physFlatDamage:   p.TotalStats.PhysFlatDamage,
		magFlatDamage:    p.TotalStats.MagFlatDamage,
		speed:            speed,
	}
}

func (s *GameSession) startTeamBattleWithEnemies(npcDef *npc.Definition, enemies []BattleEnemyCombatant, followerIDs []int32) bool {
	if s == nil || s.player == nil || len(enemies) == 0 || len(followerIDs) == 0 {
		return false
	}

	config.CheckAndReloadIfModified()
	p := s.player
	leaderMapID := p.MapID
	if s.scene != nil && s.scene.MapID > 0 {
		leaderMapID = s.scene.MapID
	}
	leaderX, leaderY := p.X, p.Y

	s.ensureCharacterSkills()
	s.sendCharacterSkillList()
	leaderFighter := newTeamFighterFromPlayer(s, p, 1)
	leaderFighter.toggleSkill = s.resolveToggleSkillNameLocked()

	fighters := make([]*teamFighter, 0, maxTeamMembers)
	fighters = append(fighters, leaderFighter)
	followers := make([]*teamFighter, 0, len(followerIDs))

	for _, memberID := range followerIDs {
		if len(fighters) >= maxTeamMembers {
			break
		}
		member, ok := GlobalSceneHub.GetSession(memberID)
		if !ok || member == nil || member == s || member.isClosed() {
			continue
		}

		member.mu.Lock()
		if member.closed.Load() || member.stage != StageInWorld || member.player == nil ||
			(member.battle != nil && member.battle.active) {
			member.mu.Unlock()
			continue
		}
		memberMapID := member.player.MapID
		if member.scene != nil && member.scene.MapID > 0 {
			memberMapID = member.scene.MapID
		}
		if memberMapID != leaderMapID {
			member.mu.Unlock()
			continue
		}

		member.player.X = leaderX
		member.player.Y = leaderY
		member.ensureCharacterSkills()
		member.sendCharacterSkillList()
		pos := int16(len(fighters) + 1)
		tf := newTeamFighterFromPlayer(member, member.player, pos)
		tf.toggleSkill = member.resolveToggleSkillNameLocked()
		member.mu.Unlock()

		GlobalSceneHub.UpdatePosition(memberID, leaderMapID, leaderX, leaderY)
		fighters = append(fighters, tf)
		followers = append(followers, tf)
	}

	if len(fighters) <= 1 {
		return false
	}

	normEnemies := make([]BattleEnemyCombatant, len(enemies))
	copy(normEnemies, enemies)
	for i := range normEnemies {
		if normEnemies[i].ID == 0 {
			normEnemies[i].ID = trialEnemyUnitID + int32(i)
		}
		if normEnemies[i].Position <= 0 {
			normEnemies[i].Position = int16(i + 1)
		}
		if normEnemies[i].ModelID <= 0 {
			normEnemies[i].ModelID = trialPlayerModelID
		}
		if normEnemies[i].Sect == 0 {
			normEnemies[i].Sect = 41
		}
		if normEnemies[i].MaxHP <= 0 {
			normEnemies[i].MaxHP = 600
		}
		if normEnemies[i].HP <= 0 {
			normEnemies[i].HP = normEnemies[i].MaxHP
		}
		if normEnemies[i].Level <= 0 {
			normEnemies[i].Level = 1
		}
	}

	tb := &TeamBattle{
		leaderID:      p.CharID,
		npcDef:        npcDef,
		fighters:      fighters,
		enemies:       normEnemies,
		round:         1,
		nextEffectKey: 1,
		turnOpenedAt:  time.Now(),
	}

	attachSessionBattle := func(sess *GameSession, tf *teamFighter) {
		primary := normEnemies[0]
		bsEnemies := make([]BattleEnemyCombatant, len(normEnemies))
		copy(bsEnemies, normEnemies)
		sess.battle = &BattleSession{
			active:        true,
			round:         1,
			nextEffectKey: 1,
			npcDef:        npcDef,
			playerUnitID:  tf.charID,
			enemyUnitID:   primary.ID,
			enemyNPCID:    primary.NPCID,
			enemyName:     primary.Name,
			enemyTitle:    primary.Title,
			enemyLevel:    primary.Level,
			enemySect:     primary.Sect,
			enemyModelID:  primary.ModelID,
			enemyHP:       primary.HP,
			enemyMaxHP:    primary.MaxHP,
			enemyMP:       primary.MP,
			enemyMaxMP:    primary.MaxMP,
			enemies:       bsEnemies,
			cooldowns:     make(map[int32]int32),
			turnOpenedAt:  tb.turnOpenedAt,
			team:          tb,
		}
		if sess.player != nil {
			sess.player.State = StateWaitingCommand
		}
		sess.suppressNextBattleMapReload = false
	}

	attachSessionBattle(s, leaderFighter)
	for _, tf := range followers {
		tf.session.mu.Lock()
		attachSessionBattle(tf.session, tf)
		tf.session.mu.Unlock()
	}

	var unitPackets []*protocol.Packet
	for _, tf := range fighters {
		unitPackets = append(unitPackets, newBattleCombatantPacket(
			tf.charID, tf.modelID, tf.level, tf.avatarID, 1,
			tf.hp, tf.maxHP, tf.mp, tf.maxMP,
			tf.charID, tf.name, tf.sp, 1, tf.position,
		))
		unitPackets = append(unitPackets, newPlayerArmorAppearancePacket(tf.charID, resolvePlayerArmorAppearance(tf.player), false))
		weaponClass, weaponImageID, weaponEffectID := resolvePlayerWeaponAppearance(tf.player)
		unitPackets = append(unitPackets, buildPlayerWeaponAppearancePackets(tf.charID, tf.modelID, weaponClass, weaponImageID, weaponEffectID, false)...)
	}
	for _, enemy := range normEnemies {
		unitPackets = append(unitPackets, newBattleCombatantPacket(
			enemy.ID, enemy.ModelID, enemy.Level, resolveBattleEnemyAvatarID(enemy.ModelID), 2,
			enemy.HP, enemy.MaxHP, enemy.MP, enemy.MaxMP,
			enemy.ID, enemy.Name, 0, 4, enemy.Position,
		))
	}

	introEffects := tb.computeStartToggleEffects()
	var introPkt *protocol.Packet
	if len(introEffects) > 0 {
		introPkt = newBattleImmediateEffectsPacket(introEffects...)
	}

	for _, tf := range fighters {
		if tf.session == nil || tf.session.isClosed() {
			continue
		}
		_ = tf.session.SendPacket(newBattleResetPacket(tf.charID))
		for _, pkt := range unitPackets {
			_ = tf.session.SendPacket(pkt)
		}
		if introPkt != nil {
			_ = tf.session.SendPacket(introPkt)
		}
		if tf.toggleSkill != "" {
			tf.session.SendSystemNotice(fmt.Sprintf("系统：【%s】已在进入战斗时启动，永久增益已生效！", tf.toggleSkill))
		}
		_ = tf.session.SendPacket(newBattleEnterTurnPacket(tf.charID, 1))
	}

	log.Printf("[Battle] 队伍战开启: 队长 %s (ID: %d, 共 %d 人) 对阵 %s (Lv: %d, HP: %d/%d, Atk: %d)",
		p.Name, p.CharID, len(fighters), normEnemies[0].Name, normEnemies[0].Level, normEnemies[0].HP, normEnemies[0].MaxHP, normEnemies[0].PhysAtk)
	return true
}

func (s *GameSession) resolveToggleSkillNameLocked() string {
	if s.activeToggleSkill != "" {
		return s.activeToggleSkill
	}
	if s.player != nil && s.player.Skills.Skills != nil {
		for _, sk := range s.player.Skills.Skills {
			if sk != nil && sk.AutoCast && IsSkillToggleable(sk.Name) {
				return sk.Name
			}
		}
	}
	return ""
}

func (tb *TeamBattle) computeStartToggleEffects() []BattleEffect {
	var out []BattleEffect
	for _, tf := range tb.fighters {
		if tf.toggleSkill == "" {
			continue
		}
		logic := config.GetSkillLogic(tf.toggleSkill)
		if logic == nil || logic.Buff == nil {
			continue
		}
		lvl := int16(1)
		if tf.player != nil && tf.player.Skills.Skills != nil {
			if sk, ok := tf.player.Skills.Skills[logic.ClientID]; ok && sk != nil && sk.Level > 0 {
				lvl = sk.Level
			}
		}
		ab := buildActiveBuffFromSkill(logic, tf.toggleSkill, lvl)
		addOrRefreshBuffInSlice(&tf.buffs, ab)
		out = append(out, buffBattleEffect(tf.charID, ab, ab.DisplayText))
	}
	return out
}

func (tb *TeamBattle) takeEffectKey() int16 {
	key := tb.nextEffectKey
	if key <= 0 {
		key = 1
	}
	if key == 32767 {
		tb.nextEffectKey = 1
	} else {
		tb.nextEffectKey = key + 1
	}
	return key
}

func (tb *TeamBattle) fighterBySessionLocked(sess *GameSession) (int, *teamFighter) {
	if tb == nil || sess == nil {
		return -1, nil
	}
	for i, f := range tb.fighters {
		if f.session == sess {
			return i, f
		}
	}
	return -1, nil
}

func (tb *TeamBattle) firstLivingEnemyLocked() *BattleEnemyCombatant {
	for i := range tb.enemies {
		if tb.enemies[i].HP > 0 {
			return &tb.enemies[i]
		}
	}
	return nil
}

func (tb *TeamBattle) findEnemyLocked(id int32) *BattleEnemyCombatant {
	for i := range tb.enemies {
		if tb.enemies[i].ID == id && tb.enemies[i].HP > 0 {
			return &tb.enemies[i]
		}
	}
	return tb.firstLivingEnemyLocked()
}

func (tb *TeamBattle) allEnemiesDeadLocked() bool {
	return tb.firstLivingEnemyLocked() == nil
}

func (tb *TeamBattle) activeFightersLocked() []*teamFighter {
	out := make([]*teamFighter, 0, len(tb.fighters))
	for _, f := range tb.fighters {
		if f != nil && !f.fled && !f.disconnected {
			out = append(out, f)
		}
	}
	return out
}

func (tb *TeamBattle) allPlayersDeadLocked() bool {
	for _, f := range tb.activeFightersLocked() {
		if f.hp > 0 {
			return false
		}
	}
	return true
}

func (tb *TeamBattle) allLivingReadyLocked() bool {
	hasActiveLiving := false
	for _, f := range tb.activeFightersLocked() {
		if f.hp <= 0 {
			continue
		}
		hasActiveLiving = true
		if f.pendingCmd == nil {
			return false
		}
	}
	return hasActiveLiving
}

func (tb *TeamBattle) emitAllLocked(out *[]teamOutboundPacket, pkt *protocol.Packet) {
	if pkt == nil {
		return
	}
	for _, f := range tb.activeFightersLocked() {
		if f.session != nil && !f.session.isClosed() {
			*out = append(*out, teamOutboundPacket{dst: f.session, pkt: pkt})
		}
	}
}

func (tb *TeamBattle) emitActionWithEffectsLocked(
	out *[]teamOutboundPacket,
	attackerID, actionType, attackerEffect, targetID, targetEffect int32,
	actionName string,
	effects ...BattleEffect,
) {
	effectKey := tb.takeEffectKey()
	if len(effects) > 0 {
		tb.emitAllLocked(out, newBattleEffectsPacket(effectKey, effects...))
	}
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
	tb.emitAllLocked(out, newBattleActionPacket(
		tb.round, attackerID, targetID, actionType, attackerEffect, targetEffect, effectKey, actionName,
	))
}

func (tb *TeamBattle) IsTurnTimedOut() bool {
	if tb == nil {
		return false
	}
	tb.mu.Lock()
	defer tb.mu.Unlock()
	return !tb.awaitingAck && !tb.turnOpenedAt.IsZero() && time.Since(tb.turnOpenedAt) >= battleAutoTimeout
}

func (tb *TeamBattle) ReopenTurnForAutoCancel(sess *GameSession) {
	if tb == nil || sess == nil {
		return
	}
	var out []teamOutboundPacket
	tb.mu.Lock()
	_, f := tb.fighterBySessionLocked(sess)
	if f != nil && !f.fled && !f.disconnected {
		f.stopAutoTimer()
		f.autoBattle = false
		f.autoCmd = nil
		if !tb.finished && !tb.awaitingAck && !tb.pendingEnd {
			f.pendingCmd = nil
			out = append(out, teamOutboundPacket{dst: sess, pkt: newBattleEnterTurnPacket(f.charID, tb.round)})
		}
	}
	tb.mu.Unlock()
	flushTeamPackets(out)
}

func (s *GameSession) buildTeamSubmittedCommandLocked(cmd BattleCommand) *teamSubmittedCommand {
	sub := &teamSubmittedCommand{cmd: cmd}
	switch cmd.Action {
	case battleActionSkill:
		logic, skillName, skillLevel := s.resolveBattleSkill(cmd)
		sub.logic = logic
		sub.skillName = skillName
		sub.skillLvl = skillLevel
	case battleActionUseItem:
		if cmd.SkillID > 0 {
			if item, remaining, gridSlot, ok := s.player.ConsumeBagConsumableWithSync(int64(cmd.SkillID)); ok && item != nil {
				s.syncConsumedBagItem(item, remaining, gridSlot)
				sub.itemName = item.Name
				sub.itemHeal, sub.itemMana = resolveBattleConsumableEffects(item)
			}
		}
	}
	return sub
}

func (s *GameSession) applyAutoConfigForTeamFighterLocked(tb *TeamBattle, cmd *BattleCommand) {
	if s == nil || tb == nil || cmd == nil {
		return
	}
	tb.mu.Lock()
	_, f := tb.fighterBySessionLocked(s)
	var preferPanel, autoCleared bool
	var enemyID int32
	if e := tb.firstLivingEnemyLocked(); e != nil {
		enemyID = e.ID
	}
	if f != nil {
		preferPanel = f.preferPanelAutoSkill
		autoCleared = f.autoSkillCleared
	}
	tb.mu.Unlock()

	if !preferPanel && (cmd.Action != battleActionNormal && cmd.Action != 0 || autoCleared) {
		if autoCleared && cmd.Action == battleActionSkill {
			cmd.Action = battleActionNormal
			cmd.SkillID = 0
			cmd.SkillLevel = 0
		}
		return
	}
	if sk, logic := s.getConfiguredAutoBattleSkill(); sk != nil {
		skillID := sk.SkillID
		if logic != nil && logic.ClientID > 0 {
			skillID = logic.ClientID
		}
		lvl := int32(sk.Level)
		if lvl <= 0 {
			lvl = 1
		}
		cmd.Action = battleActionSkill
		cmd.SkillID = skillID
		cmd.SkillLevel = lvl
		if logic != nil && (logic.Scope == config.SkillScopeAlly || logic.Scope == config.SkillScopeSelf) {
			cmd.TargetID = s.player.CharID
			cmd.TargetPosition = 1
		} else if enemyID > 0 {
			cmd.TargetID = enemyID
			cmd.TargetPosition = 4
		}
		return
	}
	if autoCleared && cmd.Action == battleActionSkill {
		cmd.Action = battleActionNormal
		cmd.SkillID = 0
		cmd.SkillLevel = 0
	}
	if enemyID > 0 {
		cmd.TargetID = enemyID
		cmd.TargetPosition = 4
	}
}

func (s *GameSession) dispatchTeamBattleCommandLocked(pkt *protocol.Packet, b *BattleSession) {
	tb := b.team
	cmd, ok := parseBattleCommandPacket(pkt, b)
	if !ok {
		s.mu.Unlock()
		tb.ReopenTurnForAutoCancel(s)
		return
	}
	if cmd.IsReady101 {
		s.mu.Unlock()
		return
	}

	if cmd.Action == battleActionFlee {
		if cmd.Manual || cmd.Legacy || cmd.TargetID < 0 {
			s.mu.Unlock()
			tb.SubmitPlayerCommand(s, &teamSubmittedCommand{cmd: cmd})
			return
		}
		if tb.IsTurnTimedOut() {
			autoCmd := BattleCommand{
				Action:         battleActionNormal,
				Side:           int8(tb.round),
				ActorID:        b.playerUnitID,
				ActorPosition:  1,
				TargetID:       b.enemyUnitID,
				TargetPosition: 4,
				Confirmed:      1,
			}
			s.applyAutoConfigForTeamFighterLocked(tb, &autoCmd)
			sub := s.buildTeamSubmittedCommandLocked(autoCmd)
			sub.isAuto = true
			s.mu.Unlock()
			tb.SubmitPlayerCommand(s, sub)
			return
		}
		if cmd.ActorPosition == 2 {
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()
		tb.ReopenTurnForAutoCancel(s)
		return
	}

	if cmd.ActorPosition == 2 {
		s.mu.Unlock()
		return
	}

	cmd.ActorID = b.playerUnitID
	cmd.ActorPosition = 1
	isAuto := !cmd.Manual && !cmd.Legacy
	if isAuto {
		tb.RecordClientAutoSelection(s, cmd)
		s.applyAutoConfigForTeamFighterLocked(tb, &cmd)
	}
	sub := s.buildTeamSubmittedCommandLocked(cmd)
	sub.isAuto = isAuto
	s.mu.Unlock()
	tb.SubmitPlayerCommand(s, sub)
}

func (tb *TeamBattle) RecordClientAutoSelection(sess *GameSession, cmd BattleCommand) {
	if tb == nil || sess == nil {
		return
	}
	tb.mu.Lock()
	defer tb.mu.Unlock()
	_, f := tb.fighterBySessionLocked(sess)
	if f == nil {
		return
	}
	if f.hasAutoClientCmd && (cmd.Action != f.lastAutoClientAction || cmd.SkillID != f.lastAutoClientSkillID) {
		f.preferPanelAutoSkill = false
		if cmd.Action == battleActionSkill && cmd.SkillID > 0 {
			f.autoSkillCleared = false
		} else if (cmd.Action == battleActionNormal || cmd.Action == 0) && f.lastAutoClientAction == battleActionSkill {
			f.autoSkillCleared = true
		}
	}
	f.hasAutoClientCmd = true
	f.lastAutoClientAction = cmd.Action
	f.lastAutoClientSkillID = cmd.SkillID
}

func (tb *TeamBattle) scheduleFighterAutoTurnLocked(idx int, expectedRound int32) {
	if tb == nil || idx < 0 || idx >= len(tb.fighters) || tb.finished || tb.awaitingAck || tb.pendingEnd {
		return
	}
	f := tb.fighters[idx]
	if f == nil || f.fled || f.disconnected || f.hp <= 0 || !f.autoBattle || f.session == nil || f.session.isClosed() {
		return
	}
	f.stopAutoTimer()
	delay := autoBattleTurnDelay
	if delay <= 0 {
		delay = 500 * time.Millisecond
	}
	f.autoTimer = time.AfterFunc(delay, func() {
		tb.executeScheduledAutoTurn(idx, expectedRound)
	})
}

func (tb *TeamBattle) executeScheduledAutoTurn(idx int, expectedRound int32) {
	if tb == nil || idx < 0 {
		return
	}
	tb.mu.Lock()
	if tb.finished || tb.awaitingAck || tb.pendingEnd || tb.round != expectedRound || idx >= len(tb.fighters) {
		tb.mu.Unlock()
		return
	}
	f := tb.fighters[idx]
	if f == nil || f.fled || f.disconnected || f.hp <= 0 || !f.autoBattle || f.session == nil || f.session.isClosed() {
		tb.mu.Unlock()
		return
	}
	f.stopAutoTimer()

	needPlayer := f.pendingCmd == nil

	var autoCmd BattleCommand
	if f.pendingCmd != nil {
		autoCmd = f.pendingCmd.cmd
	} else if f.autoCmd != nil {
		autoCmd = *f.autoCmd
	} else {
		autoCmd = BattleCommand{
			Action:         battleActionNormal,
			Side:           int8(tb.round),
			ActorID:        f.charID,
			ActorPosition:  1,
			TargetPosition: 4,
			Confirmed:      1,
		}
	}
	autoCmd.Side = int8(tb.round)
	autoCmd.ActorID = f.charID
	autoCmd.ActorPosition = 1
	autoCmd.Manual = false
	autoCmd.Legacy = false
	sess := f.session
	tb.mu.Unlock()

	if !needPlayer {
		return
	}

	sess.mu.Lock()
	if sess.closed.Load() || sess.player == nil || sess.battle == nil || sess.battle.team != tb {
		sess.mu.Unlock()
		return
	}
	sess.applyAutoConfigForTeamFighterLocked(tb, &autoCmd)
	sub := sess.buildTeamSubmittedCommandLocked(autoCmd)
	sub.isAuto = true
	sess.mu.Unlock()
	tb.SubmitPlayerCommand(sess, sub)
}

func (tb *TeamBattle) SubmitPlayerCommand(sess *GameSession, sub *teamSubmittedCommand) {
	if tb == nil || sess == nil || sub == nil {
		return
	}

	var out []teamOutboundPacket
	var finishedOutcome int8
	var participants []*teamFighter
	var fledFighter *teamFighter

	tb.mu.Lock()
	if tb.finished || tb.awaitingAck || tb.pendingEnd {
		tb.mu.Unlock()
		return
	}
	_, f := tb.fighterBySessionLocked(sess)
	if f == nil || f.fled || f.disconnected {
		tb.mu.Unlock()
		return
	}

	if sub.cmd.Action == battleActionFlee {
		f.stopAutoTimer()
		if f.charID == tb.leaderID {
			finishedOutcome = BattleOutcomeFled
			participants = tb.finishLocked(&out, BattleOutcomeFled)
			tb.mu.Unlock()
			flushTeamPackets(out)
			tb.postFinishRewardAndCleanup(finishedOutcome, participants)
			return
		}

		f.fled = true
		f.autoBattle = false
		f.autoCmd = nil
		f.pendingCmd = nil
		fledFighter = f
		out = append(out, teamOutboundPacket{dst: sess, pkt: newBattleFinishPacket(f.charID)})

		active := tb.activeFightersLocked()
		if len(active) == 0 {
			finishedOutcome = BattleOutcomeFled
			participants = tb.finishLocked(&out, BattleOutcomeFled)
			tb.mu.Unlock()
			flushTeamPackets(out)
			tb.releaseSingleFighterSession(fledFighter)
			tb.postFinishRewardAndCleanup(finishedOutcome, participants)
			return
		}
		if tb.allLivingReadyLocked() {
			tb.resolveRoundLocked(&out)
		}
		tb.mu.Unlock()
		flushTeamPackets(out)
		tb.releaseSingleFighterSession(fledFighter)
		return
	}

	if f.hp <= 0 {
		tb.mu.Unlock()
		return
	}

	cmd := sub.cmd
	if (cmd.Action == battleActionNormal || cmd.Action == battleActionSkill) &&
		(cmd.TargetID == f.charID || cmd.TargetID == 0) {
		if enemy := tb.firstLivingEnemyLocked(); enemy != nil {
			cmd.TargetID = enemy.ID
			cmd.TargetPosition = 4
		}
	}
	sub.cmd = cmd

	if sub.isAuto {
		f.autoBattle = true
		cp := cmd
		f.autoCmd = &cp
	} else if cmd.Manual {
		f.stopAutoTimer()
		f.autoBattle = false
		f.autoCmd = nil
	}

	f.pendingCmd = sub
	tb.emitAllLocked(&out, newBattleReadyPacket(f.charID))

	if tb.allLivingReadyLocked() {
		tb.resolveRoundLocked(&out)
	}
	tb.mu.Unlock()

	flushTeamPackets(out)
}

func (tb *TeamBattle) resolveRoundLocked(out *[]teamOutboundPacket) {
	for _, f := range tb.fighters {
		f.stopAutoTimer()
		f.defending = false
	}

	actors := make([]*teamFighter, 0, len(tb.fighters))
	for _, f := range tb.activeFightersLocked() {
		if f.hp > 0 && f.pendingCmd != nil {
			actors = append(actors, f)
		}
	}
	sort.SliceStable(actors, func(i, j int) bool {
		if actors[i].speed != actors[j].speed {
			return actors[i].speed > actors[j].speed
		}
		return actors[i].position < actors[j].position
	})

	for _, f := range actors {
		if tb.allEnemiesDeadLocked() {
			break
		}
		if f.hp <= 0 || f.pendingCmd == nil {
			continue
		}
		tb.executeFighterCommandLocked(out, f, f.pendingCmd)
		f.pendingCmd = nil
	}

	if !tb.allEnemiesDeadLocked() && !tb.allPlayersDeadLocked() {
		tb.executeEnemiesTurnLocked(out)
	}

	outcome := BattleOutcomeContinue
	if tb.allEnemiesDeadLocked() {
		outcome = BattleOutcomeVictory
	} else if tb.allPlayersDeadLocked() {
		outcome = BattleOutcomeDefeat
	}
	if outcome != BattleOutcomeContinue {
		tb.pendingEnd = true
		tb.outcome = outcome
	}

	for _, f := range tb.fighters {
		f.ackReceived = false
	}
	tb.emitAllLocked(out, newBattleRoundPlayPacket(tb.round))
	tb.awaitingAck = true
}

func (tb *TeamBattle) executeFighterCommandLocked(out *[]teamOutboundPacket, f *teamFighter, sub *teamSubmittedCommand) {
	cmd := sub.cmd
	switch cmd.Action {
	case battleActionDefend:
		f.defending = true
		f.sp = clampInt16(int32(f.sp)+int32(defaultBattleDefendSPGain), 0, int32(f.maxSP))
		tb.emitActionWithEffectsLocked(
			out, f.charID, battleActionDefend, 0, 0, 0, "防御",
			actionMarkerBattleEffect(f.charID),
		)

	case battleActionUseItem:
		if sub.itemName == "" {
			return
		}
		targetID := f.charID
		effects := applyConsumableRestoreEffects(targetID, &f.hp, f.maxHP, &f.mp, f.maxMP, sub.itemHeal, sub.itemMana)
		tb.emitActionWithEffectsLocked(
			out, f.charID, battleActionUseItem, 0, targetID, 0, sub.itemName,
			effects...,
		)

	case battleActionSkill:
		logic := sub.logic
		skillName := sub.skillName
		costMP := defaultBattleSkillMPCost
		if logic != nil && logic.CostMP > 0 {
			costMP = logic.CostMP
		}
		if logic != nil && f.mp >= costMP {
			f.mp -= costMP
			f.sp = clampInt16(int32(f.sp)+int32(defaultBattleSkillSPGain), 0, int32(f.maxSP))

			isMagical := logic.Formula.EffectType != config.EffectTypePhysicalDamage
			baseCrit := 0.08 + float64(f.magCrit)/10000.0
			if !isMagical {
				baseCrit = 0.08 + float64(f.physCrit)/10000.0
			}
			baseCaster := config.BattleStats{
				ID:              f.charID,
				Level:           int32(f.level),
				HP:              f.hp,
				MaxHP:           f.maxHP,
				MP:              f.mp,
				MaxMP:           f.maxMP,
				PhysicalAttack:  f.physAtk,
				MagicalAttack:   f.magAtk,
				PhysicalDefense: f.physDef,
				MagicalDefense:  f.magDef,
				CritRate:        baseCrit,
				DamageBonus:     calcSkillDamageBonusFromBuffs(f.buffs, logic),
			}
			caster := applyBuffsToCombatStats(f.buffs, baseCaster, isMagical)

			var candidates []config.BattleStats
			primaryTargetID := cmd.TargetID
			if logic.Scope == config.SkillScopeAlly || logic.Scope == config.SkillScopeSelf {
				candidates = append(candidates, caster)
				targetValid := false
				for _, ally := range tb.activeFightersLocked() {
					if ally.hp > 0 && ally.charID != f.charID {
						candidates = append(candidates, config.BattleStats{
							ID:    ally.charID,
							Level: int32(ally.level),
							HP:    ally.hp,
							MaxHP: ally.maxHP,
							MP:    ally.mp,
							MaxMP: ally.maxMP,
						})
					}
					if ally.hp > 0 && ally.charID == primaryTargetID {
						targetValid = true
					}
				}
				if !targetValid || logic.Scope == config.SkillScopeSelf {
					primaryTargetID = f.charID
				}
			} else {
				enemy := tb.findEnemyLocked(primaryTargetID)
				if enemy != nil {
					primaryTargetID = enemy.ID
				}
				for _, e := range tb.enemies {
					if e.HP <= 0 {
						continue
					}
					eb := config.BattleStats{
						ID:              e.ID,
						Level:           int32(e.Level),
						HP:              e.HP,
						MaxHP:           e.MaxHP,
						MP:              e.MP,
						MaxMP:           e.MaxMP,
						PhysicalAttack:  e.PhysAtk,
						MagicalAttack:   e.MagAtk,
						PhysicalDefense: e.PhysDef,
						MagicalDefense:  e.MagDef,
					}
					candidates = append(candidates, applyBuffsToCombatStats(e.Buffs, eb, isMagical))
				}
			}

			plan := logic.Execute(caster, int32(sub.skillLvl), primaryTargetID, candidates)
			var effects []BattleEffect

			for _, hit := range plan.Hits {
				if hit.IsHeal {
					tb.applyAllyHealLocked(&effects, hit.TargetID, hit.Amount)
				} else if logic.Formula.EffectType != 0 {
					dmg := hit.Amount
					if dmg <= 0 {
						dmg = defaultBattleSkillHitDamage
					}
					if !isMagical && f.physFlatDamage > 0 {
						dmg += f.physFlatDamage
					} else if isMagical && f.magFlatDamage > 0 {
						dmg += f.magFlatDamage
					}
					for i := range tb.enemies {
						if tb.enemies[i].ID == hit.TargetID && tb.enemies[i].HP > 0 {
							tb.enemies[i].HP -= dmg
							effCode := battleNormalEffectCode
							if tb.enemies[i].HP <= 0 {
								tb.enemies[i].HP = 0
								effCode = battleLethalEffectCode
							}
							effects = append(effects, damageBattleEffect(hit.TargetID, dmg, effCode))
							break
						}
					}
				}
			}

			if logic.Buff != nil {
				ab := buildActiveBuffFromSkill(logic, skillName, sub.skillLvl)
				if logic.Buff.TargetSelf || logic.Scope == config.SkillScopeSelf {
					addOrRefreshBuffInSlice(&f.buffs, ab)
					effects = append(effects, buffBattleEffect(f.charID, ab, ab.DisplayText))
				} else if logic.Scope == config.SkillScopeAlly {
					for _, hit := range plan.Hits {
						tb.applyAllyBuffLocked(hit.TargetID, ab)
						effects = append(effects, buffBattleEffect(hit.TargetID, ab, ab.DisplayText))
					}
				} else {
					for _, hit := range plan.Hits {
						for i := range tb.enemies {
							if tb.enemies[i].ID == hit.TargetID {
								addOrRefreshBuffInSlice(&tb.enemies[i].Buffs, ab)
								break
							}
						}
						effects = append(effects, buffBattleEffect(hit.TargetID, ab, ab.DisplayText))
					}
				}
			}

			if mpEff, ok := resourceBattleEffect(f.charID, "MP", costMP); ok {
				effects = append(effects, mpEff)
			}
			actionTarget := primaryTargetID
			if len(plan.Hits) > 0 {
				actionTarget = plan.Hits[0].TargetID
			}
			tb.emitActionWithEffectsLocked(
				out, f.charID, battleActionSkill, plan.AttackerEffect, actionTarget, plan.TargetEffect, skillName, effects...,
			)
			return
		}
		fallthrough

	default:
		enemy := tb.findEnemyLocked(cmd.TargetID)
		if enemy == nil {
			return
		}
		buffed := applyBuffsToCombatStats(f.buffs, config.BattleStats{
			ID:              f.charID,
			PhysicalAttack:  f.physAtk,
			MagicalAttack:   f.magAtk,
			PhysicalDefense: f.physDef,
			MagicalDefense:  f.magDef,
		}, false)
		def := int32(40)
		if enemy.PhysDef > 0 {
			def = enemy.PhysDef
		}
		dmg := buffed.PhysicalAttack - def/2 + int32(f.level)*12
		if dmg < defaultBattlePlayerHitDamage {
			dmg = defaultBattlePlayerHitDamage
		}
		if f.physFlatDamage > 0 {
			dmg += f.physFlatDamage
		}
		enemy.HP -= dmg
		effCode := battleNormalEffectCode
		if enemy.HP <= 0 {
			enemy.HP = 0
			effCode = battleLethalEffectCode
		}
		tb.emitActionWithEffectsLocked(
			out, f.charID, battleActionNormal, 0, enemy.ID, 0, trialNormalAttackName,
			damageBattleEffect(enemy.ID, dmg, effCode),
		)
	}
}

func (tb *TeamBattle) applyAllyHealLocked(effects *[]BattleEffect, targetID, amount int32) {
	for _, ally := range tb.fighters {
		if ally.charID == targetID {
			actual := amount
			if ally.hp+actual > ally.maxHP {
				actual = ally.maxHP - ally.hp
			}
			if actual < 0 {
				actual = 0
			}
			ally.hp += actual
			*effects = append(*effects, healingBattleEffect(targetID, actual))
			return
		}
	}
}

func (tb *TeamBattle) applyAllyBuffLocked(targetID int32, buff ActiveBuff) {
	for _, ally := range tb.fighters {
		if ally.charID == targetID {
			addOrRefreshBuffInSlice(&ally.buffs, buff)
			return
		}
	}
}

func (tb *TeamBattle) executeEnemiesTurnLocked(out *[]teamOutboundPacket) {
	var livingEnemies []*BattleEnemyCombatant
	for i := range tb.enemies {
		if tb.enemies[i].HP > 0 {
			livingEnemies = append(livingEnemies, &tb.enemies[i])
		}
	}
	if len(livingEnemies) == 0 {
		return
	}

	for idx, enemy := range livingEnemies {
		var livingTargets []*teamFighter
		for _, f := range tb.activeFightersLocked() {
			if f.hp > 0 {
				livingTargets = append(livingTargets, f)
			}
		}
		if len(livingTargets) == 0 {
			return
		}
		target := livingTargets[idx%len(livingTargets)]

		buffedTarget := applyBuffsToCombatStats(target.buffs, config.BattleStats{
			ID:              target.charID,
			HP:              target.hp,
			MaxHP:           target.maxHP,
			PhysicalDefense: target.physDef,
			MagicalDefense:  target.magDef,
		}, false)

		baseDmg := enemy.PhysAtk - buffedTarget.PhysicalDefense/3
		if baseDmg < defaultBattleEnemyHitDamage {
			baseDmg = defaultBattleEnemyHitDamage
		}
		playerDmg := baseDmg
		if target.defending {
			playerDmg = int32(math.Max(1, float64(playerDmg)*0.3))
		}
		if buffedTarget.DefenseBonus > 0 {
			reduce := buffedTarget.DefenseBonus
			if reduce > 0.85 {
				reduce = 0.85
			}
			playerDmg = int32(math.Max(1, math.Round(float64(playerDmg)*(1.0-reduce))))
		}
		if target.physDamageReduce > 0 {
			blockRate := float64(target.physDamageReduce) / 10000.0
			if blockRate > 0.85 {
				blockRate = 0.85
			}
			playerDmg = int32(math.Max(1, math.Round(float64(playerDmg)*(1.0-blockRate))))
		}

		target.hp -= playerDmg
		playerCode := battleNormalEffectCode
		if target.hp <= 0 {
			target.hp = 0
			playerCode = battleLethalEffectCode
		}
		effects := []BattleEffect{damageBattleEffect(target.charID, playerDmg, playerCode)}

		if idx == len(livingEnemies)-1 {
			tb.tickFightersEndOfTurnBuffsLocked(&effects)
		}

		tb.emitActionWithEffectsLocked(
			out, enemy.ID, battleActionNormal, 0, target.charID, 0, trialNormalAttackName, effects...,
		)
	}
}

func (tb *TeamBattle) tickFightersEndOfTurnBuffsLocked(effects *[]BattleEffect) {
	for _, f := range tb.activeFightersLocked() {
		if f.hp <= 0 {
			continue
		}
		for i := range f.buffs {
			bf := &f.buffs[i]
			if bf.RemainingTurns <= 0 && !bf.IsPermanent {
				continue
			}
			for _, eff := range bf.Effects {
				v := eff.Calc(bf.SkillLevel)
				switch eff.EffectKey {
				case "回血":
					heal := int32(math.Round(v))
					if eff.IsPercent && f.maxHP > 0 {
						heal = int32(math.Round(float64(f.maxHP) * v))
					}
					if heal > 0 {
						if f.hp+heal > f.maxHP {
							heal = f.maxHP - f.hp
						}
						if heal > 0 {
							f.hp += heal
							*effects = append(*effects, healingBattleEffect(f.charID, heal))
						}
					}
				case "回蓝":
					mana := int32(math.Round(v))
					if eff.IsPercent && f.maxMP > 0 {
						mana = int32(math.Round(float64(f.maxMP) * v))
					}
					if mana > 0 {
						if f.mp+mana > f.maxMP {
							mana = f.maxMP - f.mp
						}
						if mana > 0 {
							f.mp += mana
							*effects = append(*effects, BattleEffect{
								EntityID:   f.charID,
								Display:    mana,
								Code:       0,
								EffectType: battleEffectCurrentMP,
								Delta:      mana,
								Text:       fmt.Sprintf("+%d", mana),
								Trailing:   0,
							})
						}
					}
				}
			}
			if !bf.IsPermanent {
				*effects = append(*effects, buffTickBattleEffect(f.charID, *bf))
				bf.RemainingTurns--
			}
		}
	}
}

func (tb *TeamBattle) HandleAck(sess *GameSession) {
	if tb == nil || sess == nil {
		return
	}
	var out []teamOutboundPacket
	var finishedOutcome int8
	var participants []*teamFighter

	tb.mu.Lock()
	if tb.finished || !tb.awaitingAck {
		tb.mu.Unlock()
		return
	}
	_, f := tb.fighterBySessionLocked(sess)
	if f == nil || f.fled || f.disconnected {
		tb.mu.Unlock()
		return
	}
	f.ackReceived = true

	allAcked := true
	for _, af := range tb.activeFightersLocked() {
		if !af.ackReceived {
			allAcked = false
			break
		}
	}
	if !allAcked {
		tb.mu.Unlock()
		return
	}

	tb.awaitingAck = false
	if tb.pendingEnd {
		finishedOutcome = tb.outcome
		participants = tb.finishLocked(&out, finishedOutcome)
		tb.mu.Unlock()
		flushTeamPackets(out)
		tb.postFinishRewardAndCleanup(finishedOutcome, participants)
		return
	}

	tb.advanceRoundLocked(&out)
	tb.mu.Unlock()
	flushTeamPackets(out)
}

func (tb *TeamBattle) advanceRoundLocked(out *[]teamOutboundPacket) {
	tb.round++
	tb.turnOpenedAt = time.Now()
	for i, f := range tb.fighters {
		f.pendingCmd = nil
		f.defending = false
		f.ackReceived = false
		if !f.fled && !f.disconnected && f.session != nil && !f.session.isClosed() {
			*out = append(*out, teamOutboundPacket{dst: f.session, pkt: newBattleEnterTurnPacket(f.charID, tb.round)})
			if f.autoBattle && f.hp > 0 {
				tb.scheduleFighterAutoTurnLocked(i, tb.round)
			}
		}
	}
}

func (tb *TeamBattle) HandleDisconnect(sess *GameSession) {
	if tb == nil || sess == nil {
		return
	}
	var out []teamOutboundPacket
	var finishedOutcome int8
	var participants []*teamFighter
	var dcFighter *teamFighter

	tb.mu.Lock()
	if tb.finished {
		tb.mu.Unlock()
		return
	}
	_, f := tb.fighterBySessionLocked(sess)
	if f == nil || f.disconnected {
		tb.mu.Unlock()
		return
	}
	f.disconnected = true
	f.stopAutoTimer()
	f.pendingCmd = nil
	f.autoBattle = false
	dcFighter = f

	active := tb.activeFightersLocked()
	if len(active) == 0 {
		finishedOutcome = BattleOutcomeFled
		participants = tb.finishLocked(&out, BattleOutcomeFled)
		tb.mu.Unlock()
		flushTeamPackets(out)
		tb.releaseSingleFighterSession(dcFighter)
		tb.postFinishRewardAndCleanup(finishedOutcome, participants)
		return
	}

	if tb.awaitingAck {
		allAcked := true
		for _, af := range active {
			if !af.ackReceived {
				allAcked = false
				break
			}
		}
		if allAcked {
			tb.awaitingAck = false
			if tb.pendingEnd {
				finishedOutcome = tb.outcome
				participants = tb.finishLocked(&out, finishedOutcome)
				tb.mu.Unlock()
				flushTeamPackets(out)
				tb.releaseSingleFighterSession(dcFighter)
				tb.postFinishRewardAndCleanup(finishedOutcome, participants)
				return
			}
			tb.advanceRoundLocked(&out)
		}
	} else if !tb.pendingEnd && tb.allLivingReadyLocked() {
		tb.resolveRoundLocked(&out)
	}
	tb.mu.Unlock()

	flushTeamPackets(out)
	tb.releaseSingleFighterSession(dcFighter)
}

func (tb *TeamBattle) finishLocked(out *[]teamOutboundPacket, outcome int8) []*teamFighter {
	if tb.finished {
		return nil
	}
	tb.finished = true
	tb.awaitingAck = false
	tb.pendingEnd = false
	tb.outcome = outcome

	var participants []*teamFighter
	for _, f := range tb.fighters {
		if f == nil {
			continue
		}
		f.stopAutoTimer()
		f.pendingCmd = nil
		f.autoBattle = false
		if !f.fled {
			participants = append(participants, f)
			if !f.disconnected && f.session != nil && !f.session.isClosed() {
				*out = append(*out, teamOutboundPacket{dst: f.session, pkt: newBattleFinishPacket(f.charID)})
			}
		}
	}
	return participants
}

func (tb *TeamBattle) releaseSingleFighterSession(f *teamFighter) {
	if f == nil || f.session == nil {
		return
	}
	sess := f.session
	sess.mu.Lock()
	if sess.battle != nil && sess.battle.team == tb {
		sess.battle.active = false
		sess.battle = nil
	}
	if sess.player != nil {
		sess.player.State = StateNone
		if f.hp > 0 {
			sess.player.HP = f.hp
		} else {
			sess.player.HP = 1
		}
		sess.player.MP = f.mp
		sess.player.SP = f.sp
	}
	sess.suppressNextBattleMapReload = true
	closed := sess.closed.Load()
	sess.mu.Unlock()

	if !closed {
		sess.SyncWealth()
		sess.SyncVitals()
		_ = sess.SavePlayer()
		if f.fled {
			sess.SendSystemNotice(fmt.Sprintf("已脱离与【%s】的战斗。", tb.enemies[0].Name))
		}
	}
}

func (tb *TeamBattle) postFinishRewardAndCleanup(outcome int8, participants []*teamFighter) {
	enemyName := "敌方目标"
	if len(tb.enemies) > 0 && tb.enemies[0].Name != "" {
		enemyName = tb.enemies[0].Name
	}

	for _, f := range participants {
		if f == nil || f.session == nil {
			continue
		}
		sess := f.session
		sess.mu.Lock()
		if sess.battle != nil && sess.battle.team == tb {
			sess.battle.active = false
			sess.battle = nil
		}
		if sess.player != nil {
			sess.player.State = StateNone
			if f.hp > 0 {
				sess.player.HP = f.hp
			} else {
				sess.player.HP = 1
			}
			sess.player.MP = f.mp
			sess.player.SP = f.sp
			if outcome == BattleOutcomeVictory && tb.npcDef != nil && tb.npcDef.Battle != nil {
				if tb.npcDef.Battle.WinExp > 0 {
					sess.player.AddExp(tb.npcDef.Battle.WinExp)
				}
				if tb.npcDef.Battle.WinSilver > 0 {
					sess.player.AddSilver(tb.npcDef.Battle.WinSilver)
				}
			}
		}
		sess.suppressNextBattleMapReload = true
		closed := sess.closed.Load()
		sess.mu.Unlock()

		if closed || f.disconnected {
			continue
		}

		switch outcome {
		case BattleOutcomeVictory:
			if tb.npcDef != nil && tb.npcDef.Battle != nil {
				battleCfg := tb.npcDef.Battle
				sess.SyncExperience()
				sess.SyncWealth()
				sess.SendSystemNotice(fmt.Sprintf("试炼大捷！战胜【%s】，获得修为经验 %d 点，银两 %d 两！",
					enemyName, battleCfg.WinExp, battleCfg.WinSilver))
				if battleCfg.DefeatMessage != "" {
					sess.SendSystemNotice(battleCfg.DefeatMessage)
				}
			} else {
				sess.SyncWealth()
				sess.SendSystemNotice(fmt.Sprintf("战斗胜利：成功击败【%s】！", enemyName))
			}
		case BattleOutcomeDefeat:
			sess.SyncWealth()
			sess.SendSystemNotice(fmt.Sprintf("战斗失利：不敌【%s】，已为你保住一缕元气。", enemyName))
		case BattleOutcomeFled:
			sess.SyncWealth()
			sess.SendSystemNotice(fmt.Sprintf("已脱离与【%s】的战斗。", enemyName))
		default:
			sess.SyncWealth()
		}
		sess.SyncVitals()
		_ = sess.SavePlayer()
	}
}

func (tb *TeamBattle) ApplyToggleSkill(sess *GameSession, skillName string, logic *config.SkillLogic, skillLevel int16) {
	if tb == nil || sess == nil || logic == nil || logic.Buff == nil {
		return
	}
	var out []teamOutboundPacket
	var ab ActiveBuff
	tb.mu.Lock()
	if tb.finished {
		tb.mu.Unlock()
		return
	}
	_, f := tb.fighterBySessionLocked(sess)
	if f == nil || f.fled || f.disconnected {
		tb.mu.Unlock()
		return
	}
	ab = buildActiveBuffFromSkill(logic, skillName, skillLevel)
	addOrRefreshBuffInSlice(&f.buffs, ab)
	introEffects := []BattleEffect{buffBattleEffect(f.charID, ab, ab.DisplayText)}
	tb.emitAllLocked(&out, newBattleImmediateEffectsPacket(introEffects...))
	tb.mu.Unlock()

	flushTeamPackets(out)
	sess.SendSystemNotice(fmt.Sprintf("系统：【%s】已在进入战斗时启动，永久增益已生效！", skillName))
}

func (tb *TeamBattle) UpdateAutoSkillPreference(sess *GameSession, enabled bool) {
	if tb == nil || sess == nil {
		return
	}
	tb.mu.Lock()
	defer tb.mu.Unlock()
	if tb.finished {
		return
	}
	_, f := tb.fighterBySessionLocked(sess)
	if f == nil {
		return
	}
	f.autoSkillCleared = !enabled
	f.preferPanelAutoSkill = true
}
