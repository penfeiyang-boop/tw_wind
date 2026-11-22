package app

import (
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"tw_wind/config"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

const (
	trialEnemyUnitID         int32 = 70002
	trialPetUnitID           int32 = 50001
	trialPlayerModelID       int32 = 100411
	petModelSourceID         int32 = 312800
	mountModelSourceID       int32 = 803806
	trialPetPosition         int16 = 6
	trialPetHP               int32 = 28888
	trialPetMP               int32 = 6800
	trialPetAttackDamage     int32 = 300
	trialPetAttackMPCost     int32 = 120
	trialPetAttackName             = "灵龙闪"
	trialNormalAttackName          = "普通攻击"

	battleNormalEffectCode int32 = 0
	battleLethalEffectCode int32 = 2

	battleActionNormal  int32 = 1
	battleActionDefend  int32 = 2
	battleActionUseItem int32 = 3
	battleActionGuard   int32 = 9
	battleActionSkill   int32 = 99
	battleActionFlee    int32 = 201

	battleEffectCurrentHP int32 = 22
	battleEffectCurrentMP int32 = 31
	battleEffectMaxMP     int32 = 32
	battleEffectCurrentSP int32 = 33
	battleEffectCooldown  int32 = 37
	battleEffectStatus    int32 = 50
	battleAutoTimeout           = 25 * time.Second

	battleSubCmdReset     int8 = 0
	battleSubCmdEnterTurn int8 = 1
	battleSubCmdPlayRound int8 = 2
	battleSubCmdFinish    int8 = 4

	BattleOutcomeContinue int8 = 0
	BattleOutcomeVictory  int8 = 1
	BattleOutcomeDefeat   int8 = 2
	BattleOutcomeFled     int8 = 3

	defaultBattlePlayerHitDamage int32 = 240
	defaultBattleSkillHitDamage  int32 = 320
	defaultBattleEnemyHitDamage  int32 = 36
	defaultBattleDefendDamage    int32 = 12
	defaultBattleHealAmount      int32 = 240
	defaultBattleSkillMPCost     int32 = 15
	defaultBattleSkillSPGain     int16 = 15
	defaultBattleAttackSPGain    int16 = 10
	defaultBattleDefendSPGain    int16 = 5
)

var autoBattleTurnDelay = 500 * time.Millisecond

// SetAutoBattleTurnDelayForTest 在集成测试中临时调整自动战斗回合推进延迟并返回恢复函数
func SetAutoBattleTurnDelayForTest(d time.Duration) func() {
	prev := autoBattleTurnDelay
	if d > 0 {
		autoBattleTurnDelay = d
	}
	return func() {
		autoBattleTurnDelay = prev
	}
}

// ActiveBuff 描述参战单位身上当前挂载的战斗状态效果
type ActiveBuff struct {
	SkillID        int32                   // 施加该状态的技能客户端编号
	Name           string                  // 状态名称
	BuffType       config.BuffType         // 状态主分类
	Element        string                  // 关联五行属性
	TargetSkills   []string                // 指定受加成的技能名称列表
	Rate           float64                 // 比例加成系数
	Value          int32                   // 固定数值加成
	RemainingTurns int                     // 剩余持续回合数
	IsPermanent    bool                    // 是否整场战斗常驻有效
	DisplayText    string                  // 客户端飘字文案
	DisplayVisual  int32                   // 客户端状态光效编号
	SkillLevel     int32                   // 施放时的技能等级
	Effects        []config.BuffEffectStat // 复合多属性增益子项列表
}

// BattleAllyCombatant 描述我方阵营参战角色或组队盟友实体
type BattleAllyCombatant struct {
	ID            int32        // 战场参战单位唯一编号（与角色 CharID 一致）
	CharacterID   int32        // 对应角色流水号
	Position      int16        // 我方阵位（1至5为角色，6至10为宠物）
	Name          string       // 角色名称
	Title         string       // 称号文本
	Level         int16        // 等级
	Sect          int16        // 门派与种族复合码
	Gender        int8         // 性别
	ModelID       int32        // 模型资源编号
	HairID        int32        // 发饰头像编号
	WeaponImageID int32        // 武器外显贴图编号
	HP            int32        // 当前生命值
	MaxHP         int32        // 生命值上限
	MP            int32        // 当前法力值
	MaxMP         int32        // 法力值上限
	SP            int16        // 当前怒气值
	MaxSP         int16        // 怒气值上限
	PhysAtk       int32        // 物理攻击力
	MagAtk        int32        // 法术攻击力
	PhysDef       int32        // 物理防御力
	MagDef        int32        // 法术防御力
	PhysCrit      int16        // 物理暴击万分比
	MagCrit       int16        // 法术暴击万分比
	Buffs         []ActiveBuff // 当前生效的持续状态列表
}

// BattleEnemyCombatant 描述敌方阵营参战怪物或对手实体
type BattleEnemyCombatant struct {
	ID       int32        // 战场敌方单位唯一编号
	NPCID    int32        // 关联的地图 NPC 编号
	Position int16        // 敌方阵位（1至10）
	Name     string       // 敌方单位名称
	Title    string       // 敌方头衔
	Level    int16        // 等级
	Sect     int16        // 敌方门派外观标识
	ModelID  int32        // 外观模型资源编号
	HP       int32        // 当前生命值
	MaxHP    int32        // 生命值上限
	MP       int32        // 当前法力值
	MaxMP    int32        // 法力值上限
	PhysAtk  int32        // 物理攻击力
	MagAtk   int32        // 法术攻击力
	PhysDef  int32        // 物理防御力
	MagDef   int32        // 法术防御力
	Speed    int16        // 出手速度
	Buffs    []ActiveBuff // 当前生效的持续状态列表
}

// BattleCommand 封装客户端通过 OpCode 1041 提交的单步战斗操作指令
type BattleCommand struct {
	Action         int32 // 动作类型（普攻 1、防御 2、道具 3、护卫 9、技能 99、逃跑/自动 201）
	Side           int8  // 阵营或回合标记
	ActorID        int32 // 行动发起者单位编号
	ActorPosition  int32 // 行动发起者阵位类型（1=人物，2=宠物）
	TargetID       int32 // 目标单位编号
	TargetPosition int32 // 目标阵位类型（1=人物，2=宠物，4=敌方）
	SkillID        int32 // 技能编号或道具编号
	SkillLevel     int32 // 技能等级
	Confirmed      int8  // 指令确认标记
	Manual         bool  // 是否为手动 10 字段指令
	Trailing       int32 // 尾部保留字段
	Legacy         bool  // 是否为测试/旧版简化指令
	IsReady101     bool  // 是否为 1041/101 就绪回执
}

// BattleEffect 描述 OpCode 1059 与 OpCode 1060 中单条伤害、恢复、资源或状态变动记录
type BattleEffect struct {
	EntityID   int32  // 承受效果的单位编号
	Display    int32  // 客户端表现数值或状态图标编号
	Code       int32  // 动作结果码（0=普通，2=致死，100+=状态唯一码）
	EffectType int32  // 效果类型（22=HP，31=MP，32=MaxMP，33=SP，37=冷却，50=头顶状态）
	Delta      int32  // 变动量（负数扣血/扣蓝，正数恢复或状态回合*10）
	Text       string // 飘字文本（如 "-300"、"+200"、"仙剑护体"）
	Trailing   int32  // 尾部标志（通常为 1）
}

// BattleSession 维护单场回合制战斗的完整实时状态机
type BattleSession struct {
	active              bool
	round               int32
	nextEffectKey       int16
	npcDef              *npc.Definition
	playerUnitID        int32
	petUnitID           int32
	enemyUnitID         int32
	enemyNPCID          int32
	enemyName           string
	enemyTitle          string
	enemyLevel          int16
	enemySect           int16
	enemyModelID        int32
	enemyHP             int32
	enemyMaxHP          int32
	enemyMP             int32
	enemyMaxMP          int32
	allies              []BattleAllyCombatant
	enemies             []BattleEnemyCombatant
	petName             string
	petLevel            int16
	petModelID          int32
	petHP               int32
	petMaxHP            int32
	petMP               int32
	petMaxMP            int32
	petPhysAtk          int32
	petMagAtk           int32
	petPhysDef          int32
	petMagDef           int32
	petBuffs            []ActiveBuff
	playerBuffs         []ActiveBuff
	pendingPlayerCmd    *BattleCommand
	pendingPetCmd       *BattleCommand
	autoPlayerCmd       *BattleCommand
	autoPetCmd          *BattleCommand
	autoTurnTimer       *time.Timer
	turnOpenedAt        time.Time
	awaitingAck         bool
	pendingEnd          bool
	outcome             int8
	autoBattle               bool
	autoSkillClearedInBattle bool
	preferPanelAutoSkill     bool  // 战斗期间通过技能面板最新切换自动招式时优先采用技能面板配置
	hasAutoClientCmd         bool  // 本场战斗是否已收到过客户端自动战斗指令
	lastAutoClientAction     int32 // 上次自动战斗指令中客户端上传的原始动作类型
	lastAutoClientSkillID    int32 // 上次自动战斗指令中客户端上传的原始技能ID
	requirePetCommand        bool
	cooldowns           map[int32]int32
	isSpar              bool
	sparPeerSession     *GameSession
	spar                *SparBattle
}

func (b *BattleSession) stopAutoTurnTimer() {
	if b != nil && b.autoTurnTimer != nil {
		b.autoTurnTimer.Stop()
		b.autoTurnTimer = nil
	}
}

func (b *BattleSession) takeEffectKey() int16 {
	if b == nil {
		return 1
	}
	key := b.nextEffectKey
	if key <= 0 {
		key = 1
	}
	if key == 32767 {
		b.nextEffectKey = 1
	} else {
		b.nextEffectKey = key + 1
	}
	return key
}

func (b *BattleSession) aliveEnemies() []BattleEnemyCombatant {
	if b == nil {
		return nil
	}
	out := make([]BattleEnemyCombatant, 0, len(b.enemies))
	for _, e := range b.enemies {
		if e.HP > 0 {
			out = append(out, e)
		}
	}
	return out
}

func (b *BattleSession) firstLivingEnemy() *BattleEnemyCombatant {
	if b == nil {
		return nil
	}
	for i := range b.enemies {
		if b.enemies[i].HP > 0 {
			return &b.enemies[i]
		}
	}
	return nil
}

func (b *BattleSession) findEnemy(id int32) *BattleEnemyCombatant {
	if b == nil {
		return nil
	}
	for i := range b.enemies {
		if b.enemies[i].ID == id && b.enemies[i].HP > 0 {
			return &b.enemies[i]
		}
	}
	return b.firstLivingEnemy()
}

func (b *BattleSession) syncPrimaryEnemy() {
	if b == nil || len(b.enemies) == 0 {
		return
	}
	if alive := b.firstLivingEnemy(); alive != nil {
		b.enemyUnitID = alive.ID
		b.enemyNPCID = alive.NPCID
		b.enemyName = alive.Name
		b.enemyTitle = alive.Title
		b.enemyLevel = alive.Level
		b.enemyModelID = alive.ModelID
		b.enemyHP = alive.HP
		b.enemyMaxHP = alive.MaxHP
		b.enemyMP = alive.MP
		b.enemyMaxMP = alive.MaxMP
		return
	}
	b.enemyHP = 0
}

func (b *BattleSession) allEnemiesDead() bool {
	return b == nil || b.firstLivingEnemy() == nil
}

func addOrRefreshBuffInSlice(list *[]ActiveBuff, buff ActiveBuff) {
	if list == nil {
		return
	}
	for i := range *list {
		if (*list)[i].Name == buff.Name {
			(*list)[i] = buff
			return
		}
	}
	*list = append(*list, buff)
}

func buildActiveBuffFromSkill(logic *config.SkillLogic, skillName string, skillLevel int16) ActiveBuff {
	duration := logic.Buff.Duration
	if logic.Buff.IsPermanent || duration <= 0 {
		duration = 99
	}
	ab := ActiveBuff{
		SkillID:        logic.ClientID,
		Name:           logic.Buff.Name,
		BuffType:       logic.Buff.BuffType,
		Element:        logic.Buff.Element,
		TargetSkills:   logic.Buff.TargetSkills,
		Rate:           logic.Buff.Rate,
		Value:          logic.Buff.Value,
		RemainingTurns: duration,
		IsPermanent:    logic.Buff.IsPermanent,
		DisplayText:    logic.Buff.DisplayText,
		DisplayVisual:  logic.Buff.DisplayVisual,
		SkillLevel:     int32(skillLevel),
		Effects:        logic.Buff.Effects,
	}
	if ab.Name == "" {
		ab.Name = skillName
	}
	if ab.DisplayText == "" {
		ab.DisplayText = skillName
	}
	return ab
}

func (b *BattleSession) addOrRefreshBuff(isAlly bool, targetID int32, buff ActiveBuff) {
	if b == nil {
		return
	}
	if isAlly {
		if targetID == b.playerUnitID {
			addOrRefreshBuffInSlice(&b.playerBuffs, buff)
		} else if targetID == b.petUnitID {
			addOrRefreshBuffInSlice(&b.petBuffs, buff)
		}
		for i := range b.allies {
			if b.allies[i].ID == targetID {
				addOrRefreshBuffInSlice(&b.allies[i].Buffs, buff)
				return
			}
		}
		return
	}

	for i := range b.enemies {
		if b.enemies[i].ID == targetID {
			addOrRefreshBuffInSlice(&b.enemies[i].Buffs, buff)
			return
		}
	}
}

func calcSkillDamageBonusFromBuffs(buffs []ActiveBuff, logic *config.SkillLogic) float64 {
	if logic == nil || len(buffs) == 0 {
		return 0
	}

	bonus := 0.0
	for _, bf := range buffs {
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		if len(bf.TargetSkills) > 0 {
			for _, ts := range bf.TargetSkills {
				if ts == logic.Name || strings.Contains(logic.Name, ts) {
					if bf.Rate > 0 {
						bonus += bf.Rate
					}
					break
				}
			}
		}

		for _, eff := range bf.Effects {
			if !eff.IsPercent {
				continue
			}
			switch eff.EffectKey {
			case "增伤":
				bonus += eff.Calc(bf.SkillLevel)
			case "法伤":
				if logic.Formula.EffectType == config.EffectTypeMagicalDamage {
					bonus += eff.Calc(bf.SkillLevel)
				}
			case "物伤":
				if logic.Formula.EffectType == config.EffectTypePhysicalDamage {
					bonus += eff.Calc(bf.SkillLevel)
				}
			}
		}

		if len(bf.Effects) == 0 && len(bf.TargetSkills) == 0 {
			switch bf.BuffType {
			case config.BuffTypeDamageBonus:
				bonus += bf.Rate
			case config.BuffTypeMagicalBonus:
				if logic.Formula.EffectType == config.EffectTypeMagicalDamage {
					bonus += bf.Rate
				}
			case config.BuffTypePhysicalBonus:
				if logic.Formula.EffectType == config.EffectTypePhysicalDamage {
					bonus += bf.Rate
				}
			case config.BuffTypeElementBonus:
				if bf.Element != "" && (bf.Element == logic.Element || strings.Contains(logic.Name, bf.Element)) {
					bonus += bf.Rate
				}
			}
		}
	}
	return bonus
}

func (b *BattleSession) getDamageBonusForSkill(actorID int32, logic *config.SkillLogic) float64 {
	if b == nil || logic == nil {
		return 0
	}
	var buffs []ActiveBuff
	if actorID == b.playerUnitID {
		buffs = b.playerBuffs
	} else if actorID == b.petUnitID {
		buffs = b.petBuffs
	} else {
		for _, a := range b.allies {
			if a.ID == actorID {
				buffs = a.Buffs
				break
			}
		}
	}
	return calcSkillDamageBonusFromBuffs(buffs, logic)
}

func (b *BattleSession) getBuffedCombatStats(unitID int32, base config.BattleStats, isMagical bool) config.BattleStats {
	if b == nil {
		return base
	}
	var buffs []ActiveBuff
	if unitID == b.playerUnitID {
		buffs = b.playerBuffs
	} else if unitID == b.petUnitID {
		buffs = b.petBuffs
	} else {
		for _, e := range b.enemies {
			if e.ID == unitID {
				buffs = e.Buffs
				break
			}
		}
	}
	return applyBuffsToCombatStats(buffs, base, isMagical)
}

func applyBuffsToCombatStats(buffs []ActiveBuff, base config.BattleStats, isMagical bool) config.BattleStats {
	out := base
	var physAtkPct, magAtkPct, physDefPct, magDefPct float64

	for _, bf := range buffs {
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		for _, eff := range bf.Effects {
			v := eff.Calc(bf.SkillLevel)
			switch eff.EffectKey {
			case "物攻":
				if eff.IsPercent {
					physAtkPct += v
				} else {
					out.PhysicalAttack += int32(math.Round(v))
				}
			case "法攻":
				if eff.IsPercent {
					magAtkPct += v
				} else {
					out.MagicalAttack += int32(math.Round(v))
				}
			case "物防":
				if eff.IsPercent {
					physDefPct += v
				} else {
					out.PhysicalDefense += int32(math.Round(v))
				}
			case "法防":
				if eff.IsPercent {
					magDefPct += v
				} else {
					out.MagicalDefense += int32(math.Round(v))
				}
			case "全防":
				if eff.IsPercent {
					physDefPct += v
					magDefPct += v
				} else {
					delta := int32(math.Round(v))
					out.PhysicalDefense += delta
					out.MagicalDefense += delta
				}
			case "物暴":
				if !isMagical {
					out.CritRate += v
				}
			case "法暴":
				if isMagical {
					out.CritRate += v
				}
			case "暴击":
				out.CritRate += v
			case "暴伤":
				out.CritDamageBonus += v
			case "闪避":
				out.DodgeRate += v
			case "减伤":
				out.DefenseBonus += v
			case "增伤":
				out.DamageBonus += v
			}
		}

		if len(bf.Effects) == 0 {
			switch bf.BuffType {
			case config.BuffTypeDefenseBonus:
				out.DefenseBonus += bf.Rate
			case config.BuffTypeCritRateBonus:
				out.CritRate += bf.Rate
			case config.BuffTypePhysicalCritRate:
				if !isMagical {
					out.CritRate += bf.Rate
				}
			case config.BuffTypeMagicalCritRate:
				if isMagical {
					out.CritRate += bf.Rate
				}
			case config.BuffTypeCritDamageBonus:
				out.CritDamageBonus += bf.Rate
			}
		}
	}

	if physAtkPct != 0 {
		out.PhysicalAttack = int32(math.Round(float64(out.PhysicalAttack) * (1.0 + physAtkPct)))
	}
	if magAtkPct != 0 {
		out.MagicalAttack = int32(math.Round(float64(out.MagicalAttack) * (1.0 + magAtkPct)))
	}
	if physDefPct != 0 {
		out.PhysicalDefense = int32(math.Round(float64(out.PhysicalDefense) * (1.0 + physDefPct)))
	}
	if magDefPct != 0 {
		out.MagicalDefense = int32(math.Round(float64(out.MagicalDefense) * (1.0 + magDefPct)))
	}
	return out
}

func buffCode(buff ActiveBuff) int32 {
	code := int32(100 + buff.BuffType)
	if code == 2 || code == 10 {
		code = 101
	}
	return code
}

func buffDisplay(buff ActiveBuff) int32 {
	if buff.DisplayVisual > 0 {
		return buff.DisplayVisual
	}
	switch buff.BuffType {
	case config.BuffTypeRegenHP:
		return 44
	case config.BuffTypeDefenseBonus:
		return 41
	case config.BuffTypeCritRateBonus, config.BuffTypeCritDamageBonus, config.BuffTypeMagicalCritRate, config.BuffTypePhysicalCritRate:
		return 40
	case config.BuffTypeRegenMP:
		return 30
	case config.BuffTypeDotDamage:
		return 23
	default:
		if buff.Rate < 0 {
			return 20
		}
		return 10
	}
}

func damageBattleEffect(targetID, damage, effectCode int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    damage,
		Code:       effectCode,
		EffectType: battleEffectCurrentHP,
		Delta:      -damage,
		Text:       fmt.Sprintf("-%d", damage),
		Trailing:   1,
	}
}

func healingBattleEffect(targetID, heal int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    heal,
		Code:       0,
		EffectType: battleEffectCurrentHP,
		Delta:      heal,
		Text:       fmt.Sprintf("+%d", heal),
		Trailing:   1,
	}
}

func resourceBattleEffect(targetID int32, resourceType string, cost int32) (BattleEffect, bool) {
	if cost <= 0 {
		return BattleEffect{}, false
	}
	effectType := battleEffectCurrentMP
	switch resourceType {
	case "HP":
		effectType = battleEffectCurrentHP
	case "MP":
		effectType = battleEffectCurrentMP
	case "SP":
		effectType = battleEffectCurrentSP
	default:
		return BattleEffect{}, false
	}
	return BattleEffect{
		EntityID:   targetID,
		Display:    cost,
		Code:       0,
		EffectType: effectType,
		Delta:      -cost,
		Text:       fmt.Sprintf("-%d", cost),
		Trailing:   1,
	}, true
}

func buffBattleEffect(targetID int32, buff ActiveBuff, displayText string) BattleEffect {
	duration := int32(buff.RemainingTurns)
	if buff.IsPermanent {
		duration = 99
	} else if duration <= 0 {
		duration = 3
	}
	if displayText == "" {
		displayText = buff.DisplayText
	}
	if displayText == "" {
		displayText = buff.Name
	}
	return BattleEffect{
		EntityID:   targetID,
		Display:    buffDisplay(buff),
		Code:       buffCode(buff),
		EffectType: battleEffectStatus,
		Delta:      duration * 10,
		Text:       displayText,
		Trailing:   1,
	}
}

func buffTickBattleEffect(targetID int32, buff ActiveBuff) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    buffDisplay(buff),
		Code:       buffCode(buff),
		EffectType: battleEffectStatus,
		Delta:      0,
		Text:       "",
		Trailing:   0,
	}
}

func cooldownBattleEffect(targetID, packedSkillID, rounds int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       packedSkillID,
		EffectType: battleEffectCooldown,
		Delta:      rounds,
		Text:       "",
		Trailing:   1,
	}
}

func actionMarkerBattleEffect(targetID int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: battleEffectCurrentHP,
		Delta:      0,
		Text:       "",
		Trailing:   1,
	}
}

func appendBattleEffect(pkt *protocol.Packet, effect BattleEffect) {
	pkt.AddInt(effect.EntityID).
		AddInt(effect.Display).
		AddInt(effect.Code).
		AddInt(effect.EffectType).
		AddInt(effect.Delta).
		AddString(effect.Text).
		AddInt(effect.Trailing)
}

func newBattleEffectsPacket(effectKey int16, effects ...BattleEffect) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpBattleEffect).
		AddShort(effectKey).
		AddInt(int32(len(effects)))
	for _, effect := range effects {
		appendBattleEffect(pkt, effect)
	}
	return pkt
}

func newBattleImmediateEffectsPacket(effects ...BattleEffect) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpBattleInstant).
		AddInt(0).
		AddShort(int16(len(effects)))
	for _, effect := range effects {
		pkt.AddInt(effect.EntityID).
			AddInt(effect.Display).
			AddInt(effect.Code).
			AddShort(int16(effect.EffectType)).
			AddInt(effect.Delta).
			AddString(effect.Text).
			AddInt(effect.Trailing)
	}
	return pkt
}

func newBattleResetPacket(playerID int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleControl).
		AddByte(battleSubCmdReset).
		AddInt(playerID).
		AddByte(0).
		AddInt(0).
		AddInt(0).
		AddInt(0).
		AddInt(0).
		AddByte(0)
}

func newBattleEnterTurnPacket(playerID, round int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleControl).
		AddByte(battleSubCmdEnterTurn).
		AddInt(playerID).
		AddByte(0).
		AddInt(round).
		AddInt(30).
		AddInt(0).
		AddInt(0)
}

func newBattleRoundPlayPacket(round int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleControl).
		AddByte(battleSubCmdPlayRound).
		AddInt(1500).
		AddByte(0).
		AddInt(1500).
		AddInt(round).
		AddInt(0).
		AddInt(0)
}

func newBattleFinishPacket(playerID int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleControl).
		AddByte(battleSubCmdFinish).
		AddInt(playerID).
		AddByte(0).
		AddInt(0).
		AddInt(0).
		AddInt(0).
		AddInt(0)
}

func newBattleCombatantPacket(
	entityID, modelID int32,
	sect, camp int16,
	currentHP, maxHP, currentMP, maxMP, unitID int32,
	name string,
	currentSP, combatantType, position int16,
) *protocol.Packet {
	controlMarker := int8(1)
	if combatantType == 2 {
		controlMarker = 102
	}
	return protocol.NewPacket(protocol.OpBattleUnit).
		AddInt(entityID).
		AddInt(modelID).
		AddInt(0).
		AddInt(0).
		AddInt(currentHP).
		AddByte(120).
		AddShort(sect).
		AddShort(camp).
		AddInt(0).
		AddShort(0).
		AddString(name).
		AddShort(currentSP).
		AddShort(combatantType).
		AddShort(position).
		AddInt(unitID).
		AddInt(currentMP).
		AddInt(maxHP).
		AddInt(maxMP).
		AddByte(controlMarker).
		AddInt(0).
		AddByte(0)
}

// sendPlayerPets 下发角色守护宠物与坐骑初始数据（OpCode 1130 SubCmd 61 与 OpCode 1127 SubCmd 1/14）
func (s *GameSession) sendPlayerPets() {
	if s.player == nil {
		return
	}
	charID := s.player.CharID

	initDiv := protocol.NewPacket(protocol.OpPetControl).AddShort(61).AddShort(10)
	_ = s.SendPacket(initDiv)

	petsAndMounts := []struct {
		id        int32
		modelID   int32
		name      string
		level     int16
		status    int8
		following int8
		effectID  int32
		petType   int16
	}{
		{trialPetUnitID, petModelSourceID, "精灵龙", 118, 1, 0, 20001, 0},
		{60001, mountModelSourceID, "Mount", 120, 1, 0, 20001, 1},
	}

	for _, p := range petsAndMounts {
		pkt := protocol.NewPacket(protocol.OpPetData).
			AddShort(1).
			AddInt(p.id).
			AddInt(p.modelID).
			AddInt(charID).
			AddString(p.name).
			AddShort(p.level).
			AddByte(p.status).
			AddByte(0).
			AddByte(p.following).
			AddInt(100).
			AddInt(p.effectID).
			AddShort(p.petType).
			AddInt(0).
			AddInt(999).
			AddByte(0).
			AddInt(0).
			AddByte(0).
			AddInt(2000)
		_ = s.SendPacket(pkt)

		if p.status == 1 {
			syncStats := protocol.NewPacket(protocol.OpPetData).
				AddShort(14).
				AddInt(p.id).
				AddInt(trialPetHP).
				AddInt(trialPetHP).
				AddInt(trialPetMP).
				AddInt(trialPetMP).
				AddByte(0)
			_ = s.SendPacket(syncStats)
		}
	}
}

func (s *GameSession) sendBattleCombatants() {
	if s.battle == nil || s.player == nil {
		return
	}
	b := s.battle
	p := s.player

	playerModel := p.SpriteID
	if playerModel <= 0 {
		playerModel = trialPlayerModelID
	}
	playerName := p.Name
	if playerName == "" {
		playerName = "玩家"
	}

	_ = s.SendPacket(newBattleCombatantPacket(
		b.playerUnitID,
		playerModel,
		p.SectID,
		1,
		p.HP,
		p.TotalStats.MaxHP,
		p.MP,
		p.TotalStats.MaxMP,
		b.playerUnitID,
		playerName,
		p.SP,
		1,
		1,
	))

	if b.petHP > 0 && b.petUnitID != 0 {
		_ = s.SendPacket(newBattleCombatantPacket(
			b.playerUnitID,
			b.petModelID,
			0,
			1,
			b.petHP,
			b.petMaxHP,
			b.petMP,
			b.petMaxMP,
			b.petUnitID,
			b.petName,
			0,
			2,
			trialPetPosition,
		))
	}

	for i, enemy := range b.enemies {
		pos := enemy.Position
		if pos < 1 {
			pos = int16(i + 1)
		}
		modelID := enemy.ModelID
		if modelID <= 0 {
			modelID = trialPlayerModelID
		}
		sect := enemy.Sect
		if sect == 0 {
			sect = 41
		}
		_ = s.SendPacket(newBattleCombatantPacket(
			enemy.ID,
			modelID,
			sect,
			2,
			enemy.HP,
			enemy.MaxHP,
			enemy.MP,
			enemy.MaxMP,
			enemy.ID,
			enemy.Name,
			0,
			4,
			pos,
		))
	}
}

func (s *GameSession) sendBattleActionWithEffects(
	attackerID int32,
	actionType int32,
	attackerEffect int32,
	targetID int32,
	targetEffect int32,
	actionName string,
	effects ...BattleEffect,
) {
	if s.battle == nil {
		return
	}
	effectKey := s.battle.takeEffectKey()
	if len(effects) > 0 {
		_ = s.SendPacket(newBattleEffectsPacket(effectKey, effects...))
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
	pkt := newBattleActionPacket(
		s.battle.round,
		attackerID,
		targetID,
		actionType,
		attackerEffect,
		targetEffect,
		effectKey,
		actionName,
	)
	_ = s.SendPacket(pkt)
}

func newBattleActionPacket(
	round, attackerID, targetID, actionType, attackerEffect, targetEffect int32,
	effectKey int16,
	actionName string,
) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleAction).
		AddInt(round).
		AddInt(attackerID).
		AddInt(targetID).
		AddInt(0).
		AddInt(0).
		AddInt(actionType).
		AddInt(0).
		AddInt(1).
		AddInt(attackerEffect).
		AddInt(targetEffect).
		AddInt(int32(effectKey)).
		AddString(actionName)
}

func (s *GameSession) applyStartOfBattleToggleSkill() {
	if s.battle == nil || s.player == nil {
		return
	}
	toggleName := s.activeToggleSkill
	if toggleName == "" && s.player.Skills.Skills != nil {
		for _, sk := range s.player.Skills.Skills {
			if sk != nil && sk.AutoCast && IsSkillToggleable(sk.Name) {
				toggleName = sk.Name
				break
			}
		}
	}
	if toggleName == "" {
		return
	}

	logic := config.GetSkillLogic(toggleName)
	if logic == nil || logic.Buff == nil {
		return
	}

	lvl, _ := s.LookupLearnedSkillLevel(toggleName, logic.ClientID)
	if lvl <= 0 {
		lvl = 1
	}

	ab := buildActiveBuffFromSkill(logic, toggleName, lvl)

	s.battle.addOrRefreshBuff(true, s.battle.playerUnitID, ab)
	introEffects := []BattleEffect{
		buffBattleEffect(s.battle.playerUnitID, ab, ab.DisplayText),
	}
	if !logic.Buff.TargetSelf && s.battle.petHP > 0 && s.battle.petUnitID != 0 {
		s.battle.addOrRefreshBuff(true, s.battle.petUnitID, ab)
		introEffects = append(introEffects, buffBattleEffect(s.battle.petUnitID, ab, ab.DisplayText))
	}

	_ = s.SendPacket(newBattleImmediateEffectsPacket(introEffects...))
	s.SendSystemNotice(fmt.Sprintf("系统：【%s】已在进入战斗时启动，永久增益已生效！", toggleName))
}

// StartTrialBattle 实现 npc.SessionBridge 接口，针对指定试炼或战斗类 NPC 启动回合制战斗
func (s *GameSession) StartTrialBattle(npcDef *npc.Definition) bool {
	if s.player == nil || npcDef == nil {
		return false
	}
	if s.battle != nil && s.battle.active {
		return true
	}

	enemyName := npcDef.Name
	if enemyName == "" {
		enemyName = "试炼剑客"
	}
	enemyLevel := npcDef.Stats.Level
	if enemyLevel <= 0 {
		enemyLevel = 5
	}
	enemyMaxHP := npcDef.Stats.MaxHP
	if enemyMaxHP <= 0 {
		enemyMaxHP = 600
	}
	enemyHP := npcDef.Stats.HP
	if enemyHP <= 0 {
		enemyHP = enemyMaxHP
	}
	enemyMaxMP := npcDef.Stats.MaxMP
	if enemyMaxMP <= 0 {
		enemyMaxMP = 300
	}
	enemyMP := npcDef.Stats.MP
	if enemyMP <= 0 {
		enemyMP = enemyMaxMP
	}
	physAtk := npcDef.Stats.PhysAtk
	if physAtk <= 0 {
		physAtk = 80
	}
	magAtk := npcDef.Stats.MagAtk
	if magAtk <= 0 {
		magAtk = 60
	}
	physDef := npcDef.Stats.PhysDef
	if physDef <= 0 {
		physDef = 50
	}
	magDef := npcDef.Stats.MagDef
	if magDef <= 0 {
		magDef = 50
	}

	const enemyCount = 10
	enemies := make([]BattleEnemyCombatant, enemyCount)
	for i := 0; i < enemyCount; i++ {
		name := enemyName
		if i > 0 {
			name = fmt.Sprintf("%s%d", enemyName, i+1)
		}
		enemies[i] = BattleEnemyCombatant{
			ID:       trialEnemyUnitID + int32(i),
			NPCID:    npcDef.ID,
			Position: int16(i + 1),
			Name:     name,
			Title:    npcDef.Title,
			Level:    enemyLevel,
			Sect:     41,
			ModelID:  trialPlayerModelID,
			HP:       enemyHP,
			MaxHP:    enemyMaxHP,
			MP:       enemyMP,
			MaxMP:    enemyMaxMP,
			PhysAtk:  physAtk,
			MagAtk:   magAtk,
			PhysDef:  physDef,
			MagDef:   magDef,
			Speed:    npcDef.Stats.Speed,
		}
	}

	return s.StartBattleWithEnemies(npcDef, enemies)
}

// StartBattleWithEnemies 使用指定敌方阵容拉起完整回合制战斗
func (s *GameSession) StartBattleWithEnemies(npcDef *npc.Definition, enemies []BattleEnemyCombatant) bool {
	if s.player == nil || len(enemies) == 0 {
		return false
	}

	config.CheckAndReloadIfModified()
	s.ensureCharacterSkills()
	s.sendCharacterSkillList()
	s.sendPlayerPets()

	p := s.player
	p.RecalculateStats()
	if p.TotalStats.MaxHP < 5000 {
		p.TotalStats.MaxHP = 5000
	}
	if p.HP <= 0 || p.HP < p.TotalStats.MaxHP {
		p.HP = p.TotalStats.MaxHP
	}
	if p.TotalStats.MaxMP < 2500 {
		p.TotalStats.MaxMP = 2500
	}
	if p.MP < 500 {
		p.MP = p.TotalStats.MaxMP
	}

	for i := range enemies {
		if enemies[i].ID == 0 {
			enemies[i].ID = trialEnemyUnitID + int32(i)
		}
		if enemies[i].Position <= 0 {
			enemies[i].Position = int16(i + 1)
		}
		if enemies[i].ModelID <= 0 {
			enemies[i].ModelID = trialPlayerModelID
		}
		if enemies[i].Sect == 0 {
			enemies[i].Sect = 41
		}
		if enemies[i].MaxHP <= 0 {
			enemies[i].MaxHP = 600
		}
		if enemies[i].HP <= 0 {
			enemies[i].HP = enemies[i].MaxHP
		}
	}

	primary := enemies[0]
	s.battle = &BattleSession{
		active:            true,
		round:             1,
		nextEffectKey:     1,
		npcDef:            npcDef,
		playerUnitID:      p.CharID,
		petUnitID:         trialPetUnitID,
		enemyUnitID:       primary.ID,
		enemyNPCID:        primary.NPCID,
		enemyName:         primary.Name,
		enemyTitle:        primary.Title,
		enemyLevel:        primary.Level,
		enemySect:         primary.Sect,
		enemyModelID:      primary.ModelID,
		enemyHP:           primary.HP,
		enemyMaxHP:        primary.MaxHP,
		enemyMP:           primary.MP,
		enemyMaxMP:        primary.MaxMP,
		enemies:           enemies,
		petName:           "精灵龙",
		petLevel:          118,
		petModelID:        petModelSourceID,
		petHP:             trialPetHP,
		petMaxHP:          trialPetHP,
		petMP:             trialPetMP,
		petMaxMP:          trialPetMP,
		petPhysAtk:        trialPetAttackDamage,
		petMagAtk:         trialPetAttackDamage,
		petPhysDef:        80,
		petMagDef:         80,
		requirePetCommand: true,
		cooldowns:         make(map[int32]int32),
		turnOpenedAt:      time.Now(),
	}
	s.player.State = StateWaitingCommand
	s.suppressNextBattleMapReload = false

	_ = s.SendPacket(newBattleResetPacket(p.CharID))
	s.sendBattleCombatants()
	s.applyStartOfBattleToggleSkill()
	_ = s.SendPacket(newBattleEnterTurnPacket(p.CharID, s.battle.round))

	log.Printf("[Battle] 玩家 %s (ID: %d) 进入回合制战斗: 对阵 %s (HP: %d/%d)",
		p.Name, p.CharID, primary.Name, primary.HP, primary.MaxHP)
	return true
}

func parseBattleCommandPacket(pkt *protocol.Packet, battle *BattleSession) (BattleCommand, bool) {
	if pkt == nil || battle == nil || pkt.OpCode != protocol.OpBattleCommand || len(pkt.Elements) == 0 {
		return BattleCommand{}, false
	}

	if len(pkt.Elements) == 1 {
		action, ok := pkt.GetInteger(0)
		if !ok {
			return BattleCommand{}, false
		}
		return BattleCommand{
			Action:         int32(action),
			ActorID:        battle.playerUnitID,
			ActorPosition:  1,
			TargetID:       battle.enemyUnitID,
			TargetPosition: 4,
			Confirmed:      1,
			Legacy:         true,
		}, true
	}

	if len(pkt.Elements) == 2 {
		sub, ok0 := pkt.GetInteger(0)
		if ok0 && sub == 101 {
			return BattleCommand{IsReady101: true}, true
		}
		return BattleCommand{}, false
	}

	if len(pkt.Elements) == 3 {
		action, ok0 := pkt.GetInteger(0)
		side, ok1 := pkt.GetInteger(1)
		actorID, ok2 := pkt.GetInteger(2)
		if !ok0 || !ok1 || !ok2 {
			return BattleCommand{}, false
		}
		return BattleCommand{
			Action:  int32(action),
			Side:    int8(side),
			ActorID: int32(actorID),
		}, true
	}

	// 兼容 7 字段测试封包：[SubCmd, Round, ActorID, Action, TargetID, Param, Extra]
	if len(pkt.Elements) == 7 {
		_, ok0 := pkt.GetInteger(0)
		round, ok1 := pkt.GetInteger(1)
		actorID, ok2 := pkt.GetInteger(2)
		action, ok3 := pkt.GetInteger(3)
		targetID, ok4 := pkt.GetInteger(4)
		param, ok5 := pkt.GetInteger(5)
		_, ok6 := pkt.GetInteger(6)
		if !ok0 || !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 {
			return BattleCommand{}, false
		}
		act := int32(action)
		if act == 4 {
			act = battleActionSkill
		}
		actorPos := int32(1)
		resolvedActor := battle.playerUnitID
		if int32(actorID) == 200 || int32(actorID) == battle.petUnitID {
			actorPos = 2
			resolvedActor = battle.petUnitID
		}
		resolvedTarget := int32(targetID)
		if resolvedTarget == 300 || resolvedTarget == 70001 {
			resolvedTarget = battle.enemyUnitID
		}
		return BattleCommand{
			Action:         act,
			Side:           int8(round),
			ActorID:        resolvedActor,
			ActorPosition:  actorPos,
			TargetID:       resolvedTarget,
			TargetPosition: 4,
			SkillID:        int32(param),
			SkillLevel:     1,
			Confirmed:      1,
			Manual:         true,
			Legacy:         true,
		}, true
	}

	if len(pkt.Elements) != 9 && len(pkt.Elements) != 10 {
		return BattleCommand{}, false
	}

	vals := make([]int32, len(pkt.Elements))
	for i := range pkt.Elements {
		v, ok := pkt.GetInteger(i)
		if !ok {
			return BattleCommand{}, false
		}
		vals[i] = int32(v)
	}

	manual := len(pkt.Elements) == 10
	trailing := int32(0)
	if manual {
		trailing = vals[9]
	}

	return BattleCommand{
		Action:         vals[0],
		Side:           int8(vals[1]),
		ActorID:        vals[2],
		ActorPosition:  vals[3],
		TargetID:       vals[4],
		TargetPosition: vals[5],
		SkillID:        vals[6],
		SkillLevel:     vals[7],
		Confirmed:      1,
		Manual:         manual,
		Trailing:       trailing,
	}, true
}

func (s *GameSession) resolveBattleSkill(cmd BattleCommand) (*config.SkillLogic, string, int16) {
	if logic := config.GetSkillLogicByID(cmd.SkillID); logic != nil {
		lvl, _ := s.LookupLearnedSkillLevel(logic.Name, cmd.SkillID)
		if lvl <= 0 {
			lvl = 1
		}
		return logic, logic.Name, lvl
	}
	if s.player != nil && s.player.Skills.Skills != nil {
		if sk, ok := s.player.Skills.Skills[cmd.SkillID]; ok && sk != nil {
			logic := config.GetSkillLogic(sk.Name)
			lvl := sk.Level
			if lvl <= 0 {
				lvl = 1
			}
			return logic, sk.Name, lvl
		}
	}
	logic := config.GetSkillLogic("御剑诀")
	lvl, _ := s.LookupLearnedSkillLevel("御剑诀", 111081)
	if lvl <= 0 {
		lvl = 1
	}
	return logic, "御剑诀", lvl
}

func (s *GameSession) calculatePlayerNormalAttackDamage(enemy *BattleEnemyCombatant) int32 {
	if s.player == nil {
		return defaultBattlePlayerHitDamage
	}
	baseStats := config.BattleStats{
		ID:              s.battle.playerUnitID,
		Level:           int32(s.player.Level),
		HP:              s.player.HP,
		MaxHP:           s.player.TotalStats.MaxHP,
		MP:              s.player.MP,
		MaxMP:           s.player.TotalStats.MaxMP,
		PhysicalAttack:  s.player.TotalStats.PhysAtk,
		MagicalAttack:   s.player.TotalStats.MagAtk,
		PhysicalDefense: s.player.TotalStats.PhysDef,
		MagicalDefense:  s.player.TotalStats.MagDef,
	}
	buffed := s.battle.getBuffedCombatStats(s.battle.playerUnitID, baseStats, false)
	def := int32(40)
	if enemy != nil && enemy.PhysDef > 0 {
		def = enemy.PhysDef
	}
	dmg := buffed.PhysicalAttack - def/2 + int32(s.player.Level)*12
	if dmg < defaultBattlePlayerHitDamage {
		dmg = defaultBattlePlayerHitDamage
	}
	return dmg
}

func (s *GameSession) executePlayerBattleCommand(cmd BattleCommand) (bool, int8) {
	p := s.player
	b := s.battle

	switch cmd.Action {
	case battleActionDefend:
		p.SP = clampInt16(int32(p.SP)+int32(defaultBattleDefendSPGain), 0, int32(p.TotalStats.MaxSP))
		s.sendBattleActionWithEffects(
			b.playerUnitID,
			battleActionDefend,
			0,
			0,
			0,
			"防御",
			actionMarkerBattleEffect(b.playerUnitID),
		)
		return true, BattleOutcomeContinue

	case battleActionUseItem:
		var (
			item *Item
			ok   bool
		)
		if cmd.SkillID > 0 {
			item, ok = p.ConsumeBagConsumable(int64(cmd.SkillID))
		}
		if !ok || item == nil {
			s.SendSystemNotice("随身背包中没有可用的战斗药品。")
			return false, BattleOutcomeContinue
		}
		healAmount := defaultBattleHealAmount
		itemName := item.Name
		if item.Stats.MaxHP > 0 {
			healAmount = item.Stats.MaxHP
		}

		targetID := b.playerUnitID
		if cmd.TargetID == b.petUnitID && b.petHP > 0 {
			targetID = b.petUnitID
			if b.petHP+healAmount > b.petMaxHP {
				healAmount = b.petMaxHP - b.petHP
			}
			if healAmount < 0 {
				healAmount = 0
			}
			b.petHP += healAmount
		} else {
			if p.HP+healAmount > p.TotalStats.MaxHP {
				healAmount = p.TotalStats.MaxHP - p.HP
			}
			if healAmount < 0 {
				healAmount = 0
			}
			p.HP += healAmount
		}

		s.sendBattleActionWithEffects(
			b.playerUnitID,
			battleActionUseItem,
			0,
			targetID,
			0,
			itemName,
			healingBattleEffect(targetID, healAmount),
		)
		return false, BattleOutcomeContinue

	case battleActionSkill:
		logic, skillName, skillLevel := s.resolveBattleSkill(cmd)
		costMP := defaultBattleSkillMPCost
		if logic != nil && logic.CostMP > 0 {
			costMP = logic.CostMP
		}
		if p.MP >= costMP && logic != nil {
			p.MP -= costMP
			p.SP = clampInt16(int32(p.SP)+int32(defaultBattleSkillSPGain), 0, int32(p.TotalStats.MaxSP))

			isMagical := logic.Formula.EffectType != config.EffectTypePhysicalDamage
			baseCrit := 0.08 + float64(p.TotalStats.MagCrit)/10000.0
			if !isMagical {
				baseCrit = 0.08 + float64(p.TotalStats.PhysCrit)/10000.0
			}
			physAtk := p.TotalStats.PhysAtk
			if physAtk < 180 {
				physAtk = 180 + int32(p.Level)*15
			}
			magAtk := p.TotalStats.MagAtk
			if magAtk < 180 {
				magAtk = 180 + int32(p.Level)*15
			}

			baseCaster := config.BattleStats{
				ID:              b.playerUnitID,
				Level:           int32(p.Level),
				HP:              p.HP,
				MaxHP:           p.TotalStats.MaxHP,
				MP:              p.MP,
				MaxMP:           p.TotalStats.MaxMP,
				PhysicalAttack:  physAtk,
				MagicalAttack:   magAtk,
				PhysicalDefense: p.TotalStats.PhysDef,
				MagicalDefense:  p.TotalStats.MagDef,
				CritRate:        baseCrit,
				DamageBonus:     b.getDamageBonusForSkill(b.playerUnitID, logic),
			}
			caster := b.getBuffedCombatStats(b.playerUnitID, baseCaster, isMagical)

			var candidates []config.BattleStats
			primaryTargetID := cmd.TargetID
			if logic.Scope == config.SkillScopeAlly || logic.Scope == config.SkillScopeSelf {
				if primaryTargetID != b.playerUnitID && primaryTargetID != b.petUnitID {
					primaryTargetID = b.playerUnitID
				}
				candidates = append(candidates, caster)
				if b.petHP > 0 {
					candidates = append(candidates, config.BattleStats{
						ID:    b.petUnitID,
						Level: int32(b.petLevel),
						HP:    b.petHP,
						MaxHP: b.petMaxHP,
						MP:    b.petMP,
						MaxMP: b.petMaxMP,
					})
				}
			} else {
				enemy := b.findEnemy(primaryTargetID)
				if enemy != nil {
					primaryTargetID = enemy.ID
				}
				for _, e := range b.enemies {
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
					candidates = append(candidates, b.getBuffedCombatStats(e.ID, eb, isMagical))
				}
			}

			plan := logic.Execute(caster, int32(skillLevel), primaryTargetID, candidates)
			var effects []BattleEffect

			for _, hit := range plan.Hits {
				if hit.IsHeal {
					if hit.TargetID == b.petUnitID && b.petHP > 0 {
						actual := hit.Amount
						if b.petHP+actual > b.petMaxHP {
							actual = b.petMaxHP - b.petHP
						}
						if actual < 0 {
							actual = 0
						}
						b.petHP += actual
						effects = append(effects, healingBattleEffect(b.petUnitID, actual))
					} else {
						actual := hit.Amount
						if p.HP+actual > p.TotalStats.MaxHP {
							actual = p.TotalStats.MaxHP - p.HP
						}
						if actual < 0 {
							actual = 0
						}
						p.HP += actual
						effects = append(effects, healingBattleEffect(b.playerUnitID, actual))
					}
				} else if logic.Formula.EffectType != 0 {
					dmg := hit.Amount
					if dmg <= 0 {
						dmg = defaultBattleSkillHitDamage
					}
					for i := range b.enemies {
						if b.enemies[i].ID == hit.TargetID && b.enemies[i].HP > 0 {
							b.enemies[i].HP -= dmg
							effCode := battleNormalEffectCode
							if b.enemies[i].HP <= 0 {
								b.enemies[i].HP = 0
								effCode = battleLethalEffectCode
							}
							effects = append(effects, damageBattleEffect(hit.TargetID, dmg, effCode))
							break
						}
					}
				}
			}

			if logic.Buff != nil {
				ab := buildActiveBuffFromSkill(logic, skillName, skillLevel)

				if logic.Buff.TargetSelf || logic.Scope == config.SkillScopeSelf {
					b.addOrRefreshBuff(true, b.playerUnitID, ab)
					effects = append(effects, buffBattleEffect(b.playerUnitID, ab, ab.DisplayText))
				} else if logic.Scope == config.SkillScopeAlly {
					for _, hit := range plan.Hits {
						b.addOrRefreshBuff(true, hit.TargetID, ab)
						effects = append(effects, buffBattleEffect(hit.TargetID, ab, ab.DisplayText))
					}
				} else {
					for _, hit := range plan.Hits {
						b.addOrRefreshBuff(false, hit.TargetID, ab)
						effects = append(effects, buffBattleEffect(hit.TargetID, ab, ab.DisplayText))
					}
				}
			}

			if mpEffect, ok := resourceBattleEffect(b.playerUnitID, "MP", costMP); ok {
				effects = append(effects, mpEffect)
			}

			actionTarget := primaryTargetID
			if len(plan.Hits) > 0 {
				actionTarget = plan.Hits[0].TargetID
			}
			b.syncPrimaryEnemy()
			s.sendBattleActionWithEffects(
				b.playerUnitID,
				battleActionSkill,
				plan.AttackerEffect,
				actionTarget,
				plan.TargetEffect,
				skillName,
				effects...,
			)
			if b.allEnemiesDead() {
				return false, BattleOutcomeVictory
			}
			return false, BattleOutcomeContinue
		}
		fallthrough

	default:
		enemy := b.findEnemy(cmd.TargetID)
		if enemy == nil {
			return false, BattleOutcomeVictory
		}
		dmg := s.calculatePlayerNormalAttackDamage(enemy)
		enemy.HP -= dmg
		effCode := battleNormalEffectCode
		if enemy.HP <= 0 {
			enemy.HP = 0
			effCode = battleLethalEffectCode
		}
		b.syncPrimaryEnemy()
		s.sendBattleActionWithEffects(
			b.playerUnitID,
			battleActionNormal,
			0,
			enemy.ID,
			0,
			trialNormalAttackName,
			damageBattleEffect(enemy.ID, dmg, effCode),
		)
		if b.allEnemiesDead() {
			return false, BattleOutcomeVictory
		}
		return false, BattleOutcomeContinue
	}
}

func (s *GameSession) executePetBattleCommand(cmd *BattleCommand, fallbackTargetID int32) (bool, int8) {
	b := s.battle
	if b == nil || b.petHP <= 0 || b.allEnemiesDead() {
		return false, BattleOutcomeContinue
	}

	if cmd != nil && cmd.Action == battleActionGuard {
		s.sendBattleActionWithEffects(
			b.petUnitID,
			battleActionGuard,
			0,
			b.playerUnitID,
			0,
			"护卫",
			actionMarkerBattleEffect(b.petUnitID),
		)
		return true, BattleOutcomeContinue
	}

	targetID := fallbackTargetID
	if cmd != nil && cmd.TargetID != 0 {
		targetID = cmd.TargetID
	}
	enemy := b.findEnemy(targetID)
	if enemy == nil {
		return false, BattleOutcomeVictory
	}

	dmg := b.petPhysAtk
	if dmg <= 0 {
		dmg = trialPetAttackDamage
	}
	enemy.HP -= dmg
	effCode := battleNormalEffectCode
	if enemy.HP <= 0 {
		enemy.HP = 0
		effCode = battleLethalEffectCode
	}
	b.syncPrimaryEnemy()

	effects := []BattleEffect{damageBattleEffect(enemy.ID, dmg, effCode)}
	if b.petMP >= trialPetAttackMPCost {
		b.petMP -= trialPetAttackMPCost
		if mpEff, ok := resourceBattleEffect(b.petUnitID, "MP", trialPetAttackMPCost); ok {
			effects = append(effects, mpEff)
		}
	}

	s.sendBattleActionWithEffects(
		b.petUnitID,
		battleActionNormal,
		0,
		enemy.ID,
		0,
		trialPetAttackName,
		effects...,
	)

	if b.allEnemiesDead() {
		return false, BattleOutcomeVictory
	}
	return false, BattleOutcomeContinue
}

func (s *GameSession) executeEnemyBattleTurn(playerDefending, petGuarding bool) int8 {
	b := s.battle
	p := s.player
	if b == nil || p == nil || b.allEnemiesDead() {
		return BattleOutcomeVictory
	}

	var livingEnemies []*BattleEnemyCombatant
	for i := range b.enemies {
		if b.enemies[i].HP > 0 {
			livingEnemies = append(livingEnemies, &b.enemies[i])
		}
	}
	if len(livingEnemies) == 0 {
		return BattleOutcomeVictory
	}

	buffedPlayer := b.getBuffedCombatStats(b.playerUnitID, config.BattleStats{
		ID:              b.playerUnitID,
		HP:              p.HP,
		MaxHP:           p.TotalStats.MaxHP,
		PhysicalDefense: p.TotalStats.PhysDef,
		MagicalDefense:  p.TotalStats.MagDef,
	}, false)

	for idx, enemy := range livingEnemies {
		baseDmg := enemy.PhysAtk - buffedPlayer.PhysicalDefense/3
		if baseDmg < defaultBattleEnemyHitDamage {
			baseDmg = defaultBattleEnemyHitDamage
		}
		playerDmg := baseDmg
		petDmg := int32(0)

		if petGuarding && b.petHP > 0 {
			playerDmg = int32(math.Max(1, float64(baseDmg)*0.2))
			petDmg = int32(math.Max(1, float64(baseDmg)*0.3))
		}
		if playerDefending {
			playerDmg = int32(math.Max(1, float64(playerDmg)*0.3))
		}
		if buffedPlayer.DefenseBonus > 0 {
			reduce := buffedPlayer.DefenseBonus
			if reduce > 0.85 {
				reduce = 0.85
			}
			playerDmg = int32(math.Max(1, math.Round(float64(playerDmg)*(1.0-reduce))))
		}

		p.HP -= playerDmg
		playerCode := battleNormalEffectCode
		if p.HP <= 0 {
			p.HP = 0
			playerCode = battleLethalEffectCode
		}
		effects := []BattleEffect{damageBattleEffect(b.playerUnitID, playerDmg, playerCode)}

		if petGuarding && b.petHP > 0 && petDmg > 0 {
			b.petHP -= petDmg
			petCode := battleNormalEffectCode
			if b.petHP <= 0 {
				b.petHP = 0
				petCode = battleLethalEffectCode
			}
			effects = append(effects, damageBattleEffect(b.petUnitID, petDmg, petCode))
		}

		// 在本回合最后一名存活敌方出手完毕后，统一结算玩家身上的持续回血、回蓝与状态回合递减
		if idx == len(livingEnemies)-1 && p.HP > 0 {
			for i := range b.playerBuffs {
				bf := &b.playerBuffs[i]
				if bf.RemainingTurns <= 0 && !bf.IsPermanent {
					continue
				}
				for _, eff := range bf.Effects {
					v := eff.Calc(bf.SkillLevel)
					switch eff.EffectKey {
					case "回血":
						heal := int32(math.Round(v))
						if eff.IsPercent && p.TotalStats.MaxHP > 0 {
							heal = int32(math.Round(float64(p.TotalStats.MaxHP) * v))
						}
						if heal > 0 && p.HP > 0 {
							if p.HP+heal > p.TotalStats.MaxHP {
								heal = p.TotalStats.MaxHP - p.HP
							}
							if heal > 0 {
								p.HP += heal
								effects = append(effects, healingBattleEffect(b.playerUnitID, heal))
							}
						}
					case "回蓝":
						mana := int32(math.Round(v))
						if eff.IsPercent && p.TotalStats.MaxMP > 0 {
							mana = int32(math.Round(float64(p.TotalStats.MaxMP) * v))
						}
						if mana > 0 && p.HP > 0 {
							if p.MP+mana > p.TotalStats.MaxMP {
								mana = p.TotalStats.MaxMP - p.MP
							}
							if mana > 0 {
								p.MP += mana
								effects = append(effects, BattleEffect{
									EntityID:   b.playerUnitID,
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
					effects = append(effects, buffTickBattleEffect(b.playerUnitID, *bf))
					bf.RemainingTurns--
				}
			}
		}

		s.sendBattleActionWithEffects(
			enemy.ID,
			battleActionNormal,
			0,
			b.playerUnitID,
			0,
			trialNormalAttackName,
			effects...,
		)

		if p.HP <= 0 {
			p.HP = 1
			return BattleOutcomeDefeat
		}
	}

	return BattleOutcomeContinue
}

func (s *GameSession) completeBattleRound(playerCmd BattleCommand, petCmd *BattleCommand) {
	if s.battle == nil || !s.battle.active {
		return
	}
	s.battle.stopAutoTurnTimer()
	s.player.State = StateExecutingAction
	s.battle.pendingPlayerCmd = nil
	s.battle.pendingPetCmd = nil

	playerDefending, outcome := s.executePlayerBattleCommand(playerCmd)
	petGuarding := false
	if outcome == BattleOutcomeContinue && s.battle.petHP > 0 {
		petGuarding, outcome = s.executePetBattleCommand(petCmd, playerCmd.TargetID)
	}
	if outcome == BattleOutcomeContinue && !s.battle.allEnemiesDead() {
		outcome = s.executeEnemyBattleTurn(playerDefending, petGuarding)
	}

	if outcome != BattleOutcomeContinue {
		s.battle.pendingEnd = true
		s.battle.outcome = outcome
	}

	_ = s.SendPacket(newBattleRoundPlayPacket(s.battle.round))
	s.battle.awaitingAck = true
}

func (s *GameSession) scheduleAutoBattleTurnLocked(expectedRound int32) {
	b := s.battle
	if b == nil || !b.active || b.spar != nil || !b.autoBattle || b.awaitingAck || b.pendingEnd {
		return
	}
	b.stopAutoTurnTimer()
	delay := autoBattleTurnDelay
	if delay <= 0 {
		delay = 500 * time.Millisecond
	}
	targetBattle := b
	b.autoTurnTimer = time.AfterFunc(delay, func() {
		s.executeScheduledAutoTurn(targetBattle, expectedRound)
	})
}

func (s *GameSession) executeScheduledAutoTurn(targetBattle *BattleSession, expectedRound int32) {
	if s == nil || targetBattle == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed.Load() || s.stage != StageInWorld || s.player == nil {
		return
	}
	b := s.battle
	if b == nil || b != targetBattle || !b.active || b.spar != nil || b.awaitingAck || b.pendingEnd || !b.autoBattle || b.round != expectedRound {
		return
	}
	b.stopAutoTurnTimer()

	var autoCmd BattleCommand
	if b.pendingPlayerCmd != nil {
		autoCmd = *b.pendingPlayerCmd
	} else if b.autoPlayerCmd != nil {
		autoCmd = *b.autoPlayerCmd
	} else {
		autoCmd = BattleCommand{
			Action:         battleActionNormal,
			ActorID:        b.playerUnitID,
			ActorPosition:  1,
			TargetID:       b.enemyUnitID,
			TargetPosition: 4,
			Confirmed:      1,
		}
	}
	autoCmd.Side = int8(b.round)
	autoCmd.ActorID = b.playerUnitID
	autoCmd.Manual = false
	autoCmd.Legacy = false
	s.applyConfiguredAutoSkillToCommand(&autoCmd)

	if autoCmd.Action == battleActionNormal || autoCmd.Action == battleActionSkill {
		targetAlive := false
		if autoCmd.TargetID != 0 && autoCmd.TargetID != b.playerUnitID && autoCmd.TargetID != b.petUnitID {
			for i := range b.enemies {
				if b.enemies[i].ID == autoCmd.TargetID && b.enemies[i].HP > 0 {
					targetAlive = true
					break
				}
			}
		}
		if !targetAlive {
			if enemy := b.firstLivingEnemy(); enemy != nil {
				autoCmd.TargetID = enemy.ID
				autoCmd.TargetPosition = 4
			}
		}
	}
	autoCopy := autoCmd
	b.autoPlayerCmd = &autoCopy

	var petCmd *BattleCommand
	if b.pendingPetCmd != nil {
		cp := *b.pendingPetCmd
		petCmd = &cp
	} else if b.autoPetCmd != nil {
		cp := *b.autoPetCmd
		cp.Side = int8(b.round)
		if cp.TargetID == 0 || cp.TargetID == b.playerUnitID || cp.TargetID == b.petUnitID {
			if enemy := b.firstLivingEnemy(); enemy != nil {
				cp.TargetID = enemy.ID
				cp.TargetPosition = 4
			}
		}
		petCmd = &cp
	}

	s.completeBattleRound(autoCmd, petCmd)
}

func (s *GameSession) buildSparSubmittedCommandLocked(b *BattleSession, cmd BattleCommand) *sparSubmittedCommand {
	sub := &sparSubmittedCommand{cmd: cmd}
	switch cmd.Action {
	case battleActionSkill:
		logic, skillName, skillLevel := s.resolveBattleSkill(cmd)
		sub.logic = logic
		sub.skillName = skillName
		sub.skillLvl = skillLevel
	case battleActionUseItem:
		if cmd.SkillID > 0 {
			if item, ok := s.player.ConsumeBagConsumable(int64(cmd.SkillID)); ok && item != nil {
				sub.itemName = item.Name
				sub.itemHeal = defaultBattleHealAmount
				if item.Stats.MaxHP > 0 {
					sub.itemHeal = item.Stats.MaxHP
				}
			}
		}
	}
	return sub
}

func (s *GameSession) dispatchSparCommandLocked(pkt *protocol.Packet, b *BattleSession) {
	spar := b.spar
	cmd, ok := parseBattleCommandPacket(pkt, b)
	if !ok {
		s.mu.Unlock()
		spar.ReopenTurnForAutoCancel(s)
		return
	}
	if cmd.IsReady101 {
		s.mu.Unlock()
		return
	}

	if cmd.Action == battleActionFlee {
		if cmd.Manual || cmd.Legacy || cmd.TargetID < 0 {
			s.mu.Unlock()
			spar.SubmitCommand(s, &sparSubmittedCommand{cmd: cmd})
			return
		}
		if spar.IsTurnTimedOut() {
			b.autoBattle = true
			autoCmd := BattleCommand{
				Action:         battleActionNormal,
				Side:           int8(b.round),
				ActorID:        b.playerUnitID,
				ActorPosition:  1,
				TargetID:       b.enemyUnitID,
				TargetPosition: 1,
				Confirmed:      1,
			}
			s.applyConfiguredAutoSkillToCommand(&autoCmd)
			b.autoPlayerCmd = &autoCmd
			sub := s.buildSparSubmittedCommandLocked(b, autoCmd)
			sub.isAuto = true
			s.mu.Unlock()
			spar.SubmitCommand(s, sub)
			return
		}
		b.pendingPlayerCmd = nil
		b.autoBattle = false
		b.autoPlayerCmd = nil
		if cmd.ActorID == b.petUnitID && b.petUnitID != 0 {
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()
		spar.ReopenTurnForAutoCancel(s)
		return
	}

	cmd.ActorID = b.playerUnitID
	if (cmd.Action == battleActionNormal || cmd.Action == battleActionSkill) &&
		(cmd.TargetID == b.playerUnitID || cmd.TargetID == 0) {
		if enemy := b.firstLivingEnemy(); enemy != nil {
			cmd.TargetID = enemy.ID
			cmd.TargetPosition = 1
		}
	}
	isAuto := !cmd.Manual && !cmd.Legacy
	if isAuto {
		s.recordAutoClientSelection(cmd)
		s.applyConfiguredAutoSkillToCommand(&cmd)
		b.autoBattle = true
		autoCopy := cmd
		b.autoPlayerCmd = &autoCopy
	} else if cmd.Manual {
		b.autoBattle = false
		b.autoPlayerCmd = nil
	}

	sub := s.buildSparSubmittedCommandLocked(b, cmd)
	sub.isAuto = isAuto
	s.mu.Unlock()
	spar.SubmitCommand(s, sub)
}

// handleBattleCommandPacket 处理客户端提交的回合战斗操作指令（OpCode 1041）
func (s *GameSession) handleBattleCommandPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	if s.stage != StageInWorld || s.player == nil || s.battle == nil || !s.battle.active {
		s.mu.Unlock()
		return
	}
	b := s.battle
	if b.spar != nil {
		s.dispatchSparCommandLocked(pkt, b)
		return
	}
	defer s.mu.Unlock()

	cmd, ok := parseBattleCommandPacket(pkt, b)
	if !ok {
		_ = s.SendPacket(newBattleEnterTurnPacket(b.playerUnitID, b.round))
		return
	}
	if cmd.IsReady101 {
		return
	}

	if cmd.Action == battleActionFlee {
		b.stopAutoTurnTimer()
		// 手动 10 字段逃跑指令、旧版单字段逃跑或 TargetID < 0 撤退指令直接结束战斗
		if cmd.Manual || cmd.Legacy || cmd.TargetID < 0 {
			s.finishBattle(BattleOutcomeFled)
			return
		}
		// 3 字段 [201, side, actorID] 为客户端取消自动战斗或回合超时自动出手通知
		if !b.awaitingAck && !b.turnOpenedAt.IsZero() && time.Since(b.turnOpenedAt) >= battleAutoTimeout {
			b.autoBattle = true
			autoCmd := BattleCommand{
				Action:         battleActionNormal,
				Side:           int8(b.round),
				ActorID:        b.playerUnitID,
				ActorPosition:  1,
				TargetID:       b.enemyUnitID,
				TargetPosition: 4,
				Confirmed:      1,
			}
			s.applyConfiguredAutoSkillToCommand(&autoCmd)
			b.autoPlayerCmd = &autoCmd
			s.completeBattleRound(autoCmd, nil)
			return
		}
		b.autoBattle = false
		b.autoPlayerCmd = nil
		b.autoPetCmd = nil
		if b.awaitingAck || b.pendingEnd || (cmd.ActorID == b.petUnitID && b.petUnitID != 0) {
			return
		}
		b.pendingPlayerCmd = nil
		b.pendingPetCmd = nil
		_ = s.SendPacket(newBattleEnterTurnPacket(b.playerUnitID, b.round))
		return
	}

	if b.awaitingAck || b.pendingEnd {
		return
	}

	// 自动战斗下客户端可能把自身或宠物作为临时占位目标，统一修正为当前存活敌方单位
	if (cmd.Action == battleActionNormal || cmd.Action == battleActionSkill) &&
		(cmd.TargetID == b.playerUnitID || cmd.TargetID == b.petUnitID || cmd.TargetID == 0) {
		if enemy := b.firstLivingEnemy(); enemy != nil {
			cmd.TargetID = enemy.ID
			cmd.TargetPosition = 4
		}
	}

	if cmd.ActorID == b.petUnitID || cmd.ActorPosition == 2 {
		if !cmd.Manual && !cmd.Legacy {
			petCopy := cmd
			b.autoPetCmd = &petCopy
		} else if cmd.Manual {
			b.autoPetCmd = nil
		}
		b.pendingPetCmd = &cmd
		if b.pendingPlayerCmd == nil {
			return
		}
	} else {
		cmd.ActorID = b.playerUnitID
		if !cmd.Manual && !cmd.Legacy {
			s.recordAutoClientSelection(cmd)
			s.applyConfiguredAutoSkillToCommand(&cmd)
			b.autoBattle = true
			autoCopy := cmd
			b.autoPlayerCmd = &autoCopy
		} else if cmd.Manual {
			b.stopAutoTurnTimer()
			b.autoBattle = false
			b.autoPlayerCmd = nil
			b.autoPetCmd = nil
		}
		b.pendingPlayerCmd = &cmd
		if b.requirePetCommand && b.petHP > 0 && b.pendingPetCmd == nil {
			if b.autoBattle {
				s.scheduleAutoBattleTurnLocked(b.round)
			}
			return
		}
	}

	if b.pendingPlayerCmd == nil {
		return
	}
	playerCmd := *b.pendingPlayerCmd
	petCmd := b.pendingPetCmd
	s.completeBattleRound(playerCmd, petCmd)
}

// handleBattleControlPacket 处理客户端战斗回合动画播放完毕确认协议（OpCode 1040 SubCmd 2）
func (s *GameSession) handleBattleControlPacket(pkt *protocol.Packet) {
	s.mu.Lock()

	if s.stage != StageInWorld || s.player == nil || pkt == nil || len(pkt.Elements) == 0 {
		s.mu.Unlock()
		return
	}
	subCmd, ok := pkt.GetInteger(0)
	if !ok || int8(subCmd) != battleSubCmdPlayRound {
		s.mu.Unlock()
		return
	}
	if s.battle != nil && s.battle.active && s.battle.spar != nil {
		spar := s.battle.spar
		s.mu.Unlock()
		spar.HandleAck(s)
		return
	}
	s.handleBattleTurnAck()
	s.mu.Unlock()
}

func (s *GameSession) handleBattleTurnAck() {
	b := s.battle
	if b == nil || !b.active {
		return
	}
	b.awaitingAck = false
	if b.pendingEnd {
		s.finishBattle(b.outcome)
		return
	}

	b.round++
	b.pendingPlayerCmd = nil
	b.pendingPetCmd = nil
	b.turnOpenedAt = time.Now()
	s.player.State = StateWaitingCommand
	_ = s.SendPacket(newBattleEnterTurnPacket(b.playerUnitID, b.round))
	if b.autoBattle {
		s.scheduleAutoBattleTurnLocked(b.round)
	}
}

// getConfiguredAutoBattleSkill 获取玩家当前勾选的自动战斗主动技能
func (s *GameSession) getConfiguredAutoBattleSkill() (*LearnedSkill, *config.SkillLogic) {
	if s.player == nil || s.player.Skills.Skills == nil {
		return nil, nil
	}
	for _, sk := range s.player.Skills.Skills {
		if sk != nil && sk.AutoCast && !IsSkillToggleable(sk.Name) {
			logic := config.GetSkillLogic(sk.Name)
			if logic == nil && sk.SkillID > 0 {
				logic = config.GetSkillLogicByID(sk.SkillID)
			}
			return sk, logic
		}
	}
	return nil, nil
}

// recordAutoClientSelection 记录客户端在自动战斗指令中上传的原始招式并仲裁优先级
func (s *GameSession) recordAutoClientSelection(cmd BattleCommand) {
	if s.battle == nil {
		return
	}
	b := s.battle
	if b.hasAutoClientCmd && (cmd.Action != b.lastAutoClientAction || cmd.SkillID != b.lastAutoClientSkillID) {
		b.preferPanelAutoSkill = false
		if cmd.Action == battleActionSkill && cmd.SkillID > 0 {
			b.autoSkillClearedInBattle = false
		} else if (cmd.Action == battleActionNormal || cmd.Action == 0) && b.lastAutoClientAction == battleActionSkill {
			b.autoSkillClearedInBattle = true
		}
	}
	b.hasAutoClientCmd = true
	b.lastAutoClientAction = cmd.Action
	b.lastAutoClientSkillID = cmd.SkillID
}

// applyConfiguredAutoSkillToCommand 将玩家勾选的自动战斗招式实时同步到自动战斗指令中
func (s *GameSession) applyConfiguredAutoSkillToCommand(cmd *BattleCommand) {
	if cmd == nil || s.battle == nil {
		return
	}
	b := s.battle
	if !b.preferPanelAutoSkill && (cmd.Action != battleActionNormal && cmd.Action != 0 || b.autoSkillClearedInBattle) {
		if b.autoSkillClearedInBattle && cmd.Action == battleActionSkill {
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
			cmd.TargetID = b.playerUnitID
			cmd.TargetPosition = 1
		} else if enemy := b.firstLivingEnemy(); enemy != nil {
			cmd.TargetID = enemy.ID
			cmd.TargetPosition = 4
		}
		return
	}

	if b.autoSkillClearedInBattle && cmd.Action == battleActionSkill {
		cmd.Action = battleActionNormal
		cmd.SkillID = 0
		cmd.SkillLevel = 0
	}
	if enemy := b.firstLivingEnemy(); enemy != nil {
		cmd.TargetID = enemy.ID
		cmd.TargetPosition = 4
	}
}

// onBattleAutoSkillUpdated 在战斗中实时响应玩家修改自动释放招式或常驻开关技能
func (s *GameSession) onBattleAutoSkillUpdated(clientID int32, enabled bool) {
	if s.battle == nil || !s.battle.active {
		return
	}
	b := s.battle

	if logic := config.GetSkillLogicByID(clientID); logic != nil && IsSkillToggleable(logic.Name) {
		if enabled {
			if b.spar != nil {
				lvl, _ := s.LookupLearnedSkillLevel(logic.Name, logic.ClientID)
				if lvl <= 0 {
					lvl = 1
				}
				b.spar.ApplyToggleSkill(s, logic.Name, logic, lvl)
			} else {
				s.applyStartOfBattleToggleSkill()
			}
		}
		return
	}

	if !enabled {
		b.autoSkillClearedInBattle = true
	} else {
		b.autoSkillClearedInBattle = false
	}

	b.preferPanelAutoSkill = true
	if b.autoPlayerCmd != nil {
		s.applyConfiguredAutoSkillToCommand(b.autoPlayerCmd)
	}
	if b.pendingPlayerCmd != nil && !b.pendingPlayerCmd.Manual && !b.pendingPlayerCmd.Legacy {
		s.applyConfiguredAutoSkillToCommand(b.pendingPlayerCmd)
	}
}

func (s *GameSession) finishBattle(outcome int8) {
	if s.battle == nil {
		return
	}
	s.battle.stopAutoTurnTimer()
	playerUnitID := s.battle.playerUnitID
	enemyName := s.battle.enemyName
	npcDef := s.battle.npcDef
	s.battle.active = false
	s.battle.pendingEnd = false
	s.battle.awaitingAck = false
	s.battle.pendingPlayerCmd = nil
	s.battle.pendingPetCmd = nil
	s.battle.autoPlayerCmd = nil
	s.battle.autoPetCmd = nil
	s.battle.autoBattle = false
	s.battle = nil
	s.player.State = StateNone
	s.suppressNextBattleMapReload = true

	_ = s.SendPacket(newBattleFinishPacket(playerUnitID))

	switch outcome {
	case BattleOutcomeVictory:
		if npcDef != nil && npcDef.Battle != nil {
			battleCfg := npcDef.Battle
			if battleCfg.WinExp > 0 {
				s.player.AddExp(battleCfg.WinExp)
			}
			if battleCfg.WinSilver > 0 {
				s.player.AddSilver(battleCfg.WinSilver)
			}
			s.SyncExperience()
			s.SyncWealth()
			victoryMsg := fmt.Sprintf("试炼大捷！战胜【%s】，获得修为经验 %d 点，银两 %d 两！",
				enemyName, battleCfg.WinExp, battleCfg.WinSilver)
			s.SendSystemNotice(victoryMsg)
			if battleCfg.DefeatMessage != "" {
				s.SendSystemNotice(battleCfg.DefeatMessage)
			}
		} else {
			s.SyncWealth()
			s.SendSystemNotice(fmt.Sprintf("战斗胜利：成功击败【%s】！", enemyName))
		}
	case BattleOutcomeDefeat:
		s.SyncWealth()
		s.SendSystemNotice(fmt.Sprintf("战斗失利：不敌【%s】，已为你保住一缕元气。", enemyName))
	case BattleOutcomeFled:
		s.SyncWealth()
		s.SendSystemNotice(fmt.Sprintf("已脱离与【%s】的战斗。", enemyName))
	default:
		s.SyncWealth()
	}

	_ = s.SavePlayer()
}

// LookupLearnedSkillLevel 查询玩家已修习技能的等级
func (s *GameSession) LookupLearnedSkillLevel(skillName string, skillID int32) (int16, bool) {
	if s.player == nil || s.player.Skills.Skills == nil {
		return 1, false
	}
	if skillID > 0 {
		if sk, ok := s.player.Skills.Skills[skillID]; ok && sk != nil && sk.Level > 0 {
			return sk.Level, true
		}
	}
	for _, sk := range s.player.Skills.Skills {
		if sk != nil && sk.Name == skillName && sk.Level > 0 {
			return sk.Level, true
		}
	}
	return 1, false
}

// clampInt16 将整数截断在指定的 int16 区间内
func clampInt16(val, minVal, maxVal int32) int16 {
	if val < minVal {
		return int16(minVal)
	}
	if val > maxVal {
		return int16(maxVal)
	}
	return int16(val)
}

