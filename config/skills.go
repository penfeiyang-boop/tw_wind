package config

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// SkillScope 表示技能的作用目标阵营
type SkillScope int

const (
	// SkillScopeEnemy 作用于敌方目标，执行扣血与伤害结算
	SkillScopeEnemy SkillScope = 1
	// SkillScopeAlly 作用于友方阵营，执行辅助加血或增益
	SkillScopeAlly SkillScope = 2
	// SkillScopeSelf 仅作用于施法者自身
	SkillScopeSelf SkillScope = 3
)

// SkillTargetMode 表示技能的目标选择模式
type SkillTargetMode int

const (
	// SkillTargetSingle 单体目标
	SkillTargetSingle SkillTargetMode = 1
	// SkillTargetMulti 多目标群攻
	SkillTargetMulti SkillTargetMode = 2
	// SkillTargetAll 全体存活目标
	SkillTargetAll SkillTargetMode = 3
	// SkillTargetRandom 随机目标
	SkillTargetRandom SkillTargetMode = 4
)

// SkillEffectType 表示技能的伤害与结算类型
type SkillEffectType int

const (
	// EffectTypePhysicalDamage 物理伤害类型
	EffectTypePhysicalDamage SkillEffectType = 1
	// EffectTypeMagicalDamage 法术伤害类型
	EffectTypeMagicalDamage SkillEffectType = 2
	// EffectTypeHealHP 气血恢复类型
	EffectTypeHealHP SkillEffectType = 3
	// EffectTypeHealMP 法力恢复类型
	EffectTypeHealMP SkillEffectType = 4
	// EffectTypeTrueDamage 真实伤害类型
	EffectTypeTrueDamage SkillEffectType = 5
)

const (
	// SkillMotionDash 冲刺出招动作
	SkillMotionDash int32 = 1
	// SkillMotionCast 原地施法动作
	SkillMotionCast int32 = 99
)

const (
	// VisualBurst 星爆光效
	VisualBurst int32 = 201000
	// VisualYellowSlash 经典黄斩光效
	VisualYellowSlash int32 = 201002
	// VisualHeal 葫芦加血光效
	VisualHeal int32 = 205000
	// VisualHealFlash 葫芦闪光光效
	VisualHealFlash int32 = 205001
	// VisualFireGround 地面火爆光效
	VisualFireGround int32 = 206002
	// VisualFirePillar 火柱光效
	VisualFirePillar int32 = 206003
	// VisualFirePillars 三火柱光效
	VisualFirePillars int32 = 206004
	// VisualFirework 烟花爆光效
	VisualFirework int32 = 206005
	// VisualIceThrust 冰剑突刺光效
	VisualIceThrust int32 = 207004
	// VisualFlySwords 飞剑四散光效
	VisualFlySwords int32 = 207005
	// VisualCrescent 新月星芒光效
	VisualCrescent int32 = 207010
	// VisualBlade 弧斩刀光光效
	VisualBlade int32 = 207011
	// VisualTaiji 太极光效
	VisualTaiji int32 = 207017
	// VisualLightning 落雷光效
	VisualLightning int32 = 208000
	// VisualTornado 龙卷光效
	VisualTornado int32 = 208001
	// VisualWaterfall 水瀑光效
	VisualWaterfall int32 = 208002
	// VisualRockFall 落石光效
	VisualRockFall int32 = 209000
	// VisualBoulders 巨石轰击光效
	VisualBoulders int32 = 209003
	// VisualPurpleStar 紫星阵光效
	VisualPurpleStar int32 = 209004
	// VisualIceCones 冰锥突起光效
	VisualIceCones int32 = 209007
	// VisualColorRain 彩雨箭光效
	VisualColorRain int32 = 209019
	// VisualBoomerang 回旋刃光效
	VisualBoomerang int32 = 209023
	// VisualGoldDragon 金龙卷光效
	VisualGoldDragon int32 = 209027
	// VisualAegis 阵盘护盾光效
	VisualAegis int32 = 216000
	// VisualAegisStars 三星护体光效
	VisualAegisStars int32 = 216001
	// VisualHeart 红心恢复标记
	VisualHeart int32 = 305000
	// VisualSkull 牛头威慑标记
	VisualSkull int32 = 306000
	// VisualPoison 绿毒云标记
	VisualPoison int32 = 307000
	// VisualHalo 黄环光环标记
	VisualHalo int32 = 309000
)

// BuffType 表示增益或异常状态大类
type BuffType int

const (
	// BuffTypeCustom 自定义增益
	BuffTypeCustom BuffType = 0
	// BuffTypeDamageBonus 全伤害提升百分比
	BuffTypeDamageBonus BuffType = 1
	// BuffTypeMagicalBonus 法术伤害提升百分比
	BuffTypeMagicalBonus BuffType = 2
	// BuffTypePhysicalBonus 物理伤害提升百分比
	BuffTypePhysicalBonus BuffType = 3
	// BuffTypeElementBonus 指定属性法术伤害加成
	BuffTypeElementBonus BuffType = 4
	// BuffTypeDefenseBonus 受到伤害减免百分比
	BuffTypeDefenseBonus BuffType = 5
	// BuffTypeCritRateBonus 暴击几率提升
	BuffTypeCritRateBonus BuffType = 6
	// BuffTypeCritDamageBonus 暴击伤害倍率提升
	BuffTypeCritDamageBonus BuffType = 7
	// BuffTypeRegenHP 每回合自动生命恢复
	BuffTypeRegenHP BuffType = 8
	// BuffTypeRegenMP 每回合自动法力恢复
	BuffTypeRegenMP BuffType = 9
	// BuffTypeDotDamage 每回合持续中毒与掉血
	BuffTypeDotDamage BuffType = 10
	// BuffTypeMagicalCritRate 法术暴击几率提升
	BuffTypeMagicalCritRate BuffType = 11
	// BuffTypePhysicalCritRate 物理暴击几率提升
	BuffTypePhysicalCritRate BuffType = 12
)

// BuffEffectStat 表示复合增益中的单个属性项
type BuffEffectStat struct {
	// EffectKey 属性关键字，如 法攻、法暴、减伤、回血 等
	EffectKey string
	// BaseValue 起始基础数值
	BaseValue float64
	// LevelGrowth 每级技能成长值
	LevelGrowth float64
	// IsPercent 是否为百分比比例
	IsPercent bool
	// UsesLevelMinusOne 是否按等级减一计算成长幅度
	UsesLevelMinusOne bool
}

// Calc 根据技能等级动态计算实际数值
func (s BuffEffectStat) Calc(level int32) float64 {
	if level < 1 {
		level = 1
	}
	lvlFactor := float64(level)
	if s.UsesLevelMinusOne {
		lvlFactor = float64(level - 1)
	}
	return s.BaseValue + s.LevelGrowth*lvlFactor
}

// SkillBuffConfig 技能附带的持续增益状态参数
type SkillBuffConfig struct {
	// TargetSelf 是否施加给施法者自身
	TargetSelf bool
	// Name 状态名称
	Name string
	// BuffType 增益类型
	BuffType BuffType
	// Element 关联的五行属性
	Element string
	// TargetSkills 指定受增益生效的技能名单列表
	TargetSkills []string
	// Rate 比例加成
	Rate float64
	// Value 固定点数加成
	Value int32
	// Duration 持续回合数
	Duration int
	// IsPermanent 是否为常驻整场战斗
	IsPermanent bool
	// DisplayText 施放时飘字文本
	DisplayText string
	// DisplayVisual 客户端头顶光效编号
	DisplayVisual int32
	// Effects 复合多属性效果列表
	Effects []BuffEffectStat
}

// SkillFormula 技能战斗数值计算公式参数
type SkillFormula struct {
	// EffectType 效果类型
	EffectType SkillEffectType
	// BaseAmount 基础数值
	BaseAmount int32
	// AttackRate 攻击力加成倍率
	AttackRate float64
	// LevelScaling 每级数值成长
	LevelScaling int32
	// Variance 浮动比例范围
	Variance float64
	// CanCrit 是否支持触发暴击
	CanCrit bool
	// CritMultiplier 暴击倍率
	CritMultiplier float64
	// DefenseRate 防御减免换算系数
	DefenseRate float64
}

// SkillVisuals 技能释放时的动作表现与命中光效
type SkillVisuals struct {
	// ActionType 施法动作，冲刺或原地施法
	ActionType int32
	// AttackerEffect 施法者身上光效
	AttackerEffect int32
	// TargetEffect 受击命中目标身上的光效编号
	TargetEffect int32
}

// SkillLogic 完整的技能战斗逻辑模型
type SkillLogic struct {
	// Sect 所属门派
	Sect string
	// ClientID 客户端下发协议编号
	ClientID int32
	// Name 技能中文名称
	Name string
	// Scope 作用对象阵营
	Scope SkillScope
	// TargetMode 目标选择模式
	TargetMode SkillTargetMode
	// TargetCount 默认命中目标人数
	TargetCount int
	// TargetCountFunc 根据技能等级动态计算目标人数的钩子
	TargetCountFunc func(level int32) int
	// CostMP 释放消耗法力
	CostMP int32
	// AutoCastWithoutTarget 是否免选目标秒发
	AutoCastWithoutTarget bool
	// TargetKindOverride 显式覆盖客户端目标交互模式 Kind
	TargetKindOverride int8
	// Element 技能元素属性
	Element string
	// Formula 伤害与治疗计算公式
	Formula SkillFormula
	// Buff 附带的增益状态
	Buff *SkillBuffConfig
	// Visuals 视觉与动作表现
	Visuals SkillVisuals
}

// SkillConfigRow 对应 skills.csv 表格中的一行原始记录
type SkillConfigRow struct {
	// Sect 所属门派
	Sect string `csv:"门派"`
	// Name 技能中文名称
	Name string `csv:"技能名称"`
	// TargetMode 目标模式
	TargetMode string `csv:"目标模式"`
	// TargetCount 目标人数
	TargetCount int `csv:"目标人数"`
	// Scope 作用对象
	Scope string `csv:"作用对象"`
	// EffectType 伤害类型
	EffectType string `csv:"伤害类型"`
	// CostMP 消耗法力
	CostMP int32 `csv:"消耗MP"`
	// BaseAmount 基础威力
	BaseAmount int32 `csv:"基础威力"`
	// AttackRate 加成系数
	AttackRate float64 `csv:"加成系数"`
	// LevelScaling 每级成长
	LevelScaling int32 `csv:"每级成长"`
	// CritMultiplier 暴击倍率
	CritMultiplier float64 `csv:"暴击倍率"`
	// TargetEffect 特效编号
	TargetEffect int32 `csv:"特效编号"`
	// TargetEffectStr 原始填写的特效编号字符串
	TargetEffectStr string
	// BuffDisplayVisual 解析出的头顶光效编号
	BuffDisplayVisual int32
	// ActionType 施法动作
	ActionType string `csv:"施法动作"`
	// BuffTarget 增益目标
	BuffTarget string `csv:"增益目标"`
	// TargetSkills 增益作用技能范围
	TargetSkills string `csv:"作用技能"`
	// BuffRateStr 增益加成原始字符串
	BuffRateStr string `csv:"增益加成"`
	// BuffRate 解析出的增益比率
	BuffRate float64
	// BuffDurationStr 持续回合原始字符串
	BuffDurationStr string `csv:"持续回合"`
	// BuffDuration 持续回合数值
	BuffDuration int
	// BuffText 增益头顶飘字
	BuffText string `csv:"增益飘字"`
	// BuffName 增益名称
	BuffName string `csv:"增益名称"`
	// BuffType 兼容旧表格增益类型列
	BuffType string `csv:"增益类型"`
	// Tab Form 187 技能面板所属标签页（门技、门修、通修、生活）
	Tab string `csv:"页签"`
	// Page 技能面板内的分页编号（从 0 开始）
	Page int `csv:"页码"`
	// Slot 在当前分页内的行槽位编号（0 至 4）
	Slot int `csv:"槽位"`
	// MaxLevel 当前招式或心法的等级上限
	MaxLevel int16 `csv:"等级上限"`
	// IconID 客户端贴图资源编号（sheet/10000*100 + frame）
	IconID int32 `csv:"图标编号"`
	// CanToggle 是否属于常驻生效技能（进入战斗自动施放，不占回合）
	CanToggle bool `csv:"常驻开关"`
	// DisplayName 面板渲染时展示的别名
	DisplayName string `csv:"显示别名"`
}

type keyAliasInfo struct {
	canonical string
	aliases   []string
	isPercent bool
}

var effectKeyTable = []keyAliasInfo{
	{
		canonical: "法暴",
		aliases:   []string{"法术暴击率", "法术暴击几率", "法术暴击", "法暴率", "法暴"},
		isPercent: true,
	},
	{
		canonical: "法伤",
		aliases:   []string{"法术伤害加成", "法术伤害", "法术加成", "法强加成", "全法伤害", "法伤", "法强"},
		isPercent: true,
	},
	{
		canonical: "法攻",
		aliases:   []string{"法术攻击力", "法术攻击", "法攻点数", "法术点数", "法攻"},
		isPercent: false,
	},
	{
		canonical: "物暴",
		aliases:   []string{"物理暴击率", "物理暴击几率", "物理暴击", "物暴率", "物暴"},
		isPercent: true,
	},
	{
		canonical: "物伤",
		aliases:   []string{"物理伤害加成", "物理伤害", "物理加成", "物强加成", "全物伤害", "物伤", "物强"},
		isPercent: true,
	},
	{
		canonical: "物攻",
		aliases:   []string{"物理攻击力", "物理攻击", "物攻点数", "物理点数", "物攻", "攻击力"},
		isPercent: false,
	},
	{
		canonical: "暴伤",
		aliases:   []string{"暴击伤害加成", "暴击伤害倍率", "暴击伤害", "暴伤加成", "暴伤倍率", "暴伤"},
		isPercent: true,
	},
	{
		canonical: "暴击",
		aliases:   []string{"暴击率", "暴击几率", "全暴击", "暴击"},
		isPercent: true,
	},
	{
		canonical: "减伤",
		aliases:   []string{"受到伤害减免", "伤害减免", "防御减免", "减伤", "免伤", "护盾", "金钟"},
		isPercent: true,
	},
	{
		canonical: "回血",
		aliases:   []string{"每回合回血", "生命恢复", "自动回血", "持续回血", "回血点数", "回春", "回血"},
		isPercent: false,
	},
	{
		canonical: "回蓝",
		aliases:   []string{"每回合回蓝", "真气恢复", "自动回蓝", "持续回蓝", "回蓝点数", "聚气", "回蓝"},
		isPercent: false,
	},
	{
		canonical: "持续伤害",
		aliases:   []string{"每回合掉血", "持续掉血", "中毒伤害", "持续伤害", "流血", "灼烧", "中毒", "掉血", "毒"},
		isPercent: false,
	},
	{
		canonical: "增伤",
		aliases:   []string{"造成伤害提升", "伤害提升", "全伤害加成", "全伤害", "增伤", "全增伤"},
		isPercent: true,
	},
}

// parseRateOrValue 智能解析加成字段，支持百分比与固定点数
func parseRateOrValue(raw string) (rate float64, val int32) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, 0
	}
	isPercent := strings.HasSuffix(s, "%")
	s = strings.TrimPrefix(s, "+")
	s = strings.TrimSuffix(s, "%")
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, 0
	}
	if isPercent {
		return f / 100.0, 0
	}
	if f > 0 && f <= 1.0 {
		return f, 0
	}
	return f / 100.0, int32(f)
}

// splitCompositeFormula 将多效果表达式拆分为独立子效果
func splitCompositeFormula(raw string) []string {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return nil
	}
	clean = strings.NewReplacer("；", ";", "，", ";", ",", ";", "|", ";", "\n", ";").Replace(clean)

	runes := []rune(clean)
	var b strings.Builder
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == '-' {
			sub := strings.TrimSpace(string(runes[i+1:]))
			isSeparator := false
			for _, info := range effectKeyTable {
				for _, alias := range info.aliases {
					if strings.HasPrefix(sub, alias) {
						isSeparator = true
						break
					}
				}
				if isSeparator {
					break
				}
			}
			if isSeparator {
				b.WriteRune(';')
				continue
			}
		}
		b.WriteRune(r)
	}

	parts := strings.Split(b.String(), ";")
	var results []string
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			results = append(results, trimmed)
		}
	}
	return results
}

// parseSingleBuffEffect 解析单个效果子表达式
func parseSingleBuffEffect(item string) *BuffEffectStat {
	item = strings.TrimSpace(item)
	item = strings.Trim(item, "\"'")
	if item == "" {
		return nil
	}

	matchedKey := ""
	isDefaultPercent := false
	remainder := ""

	for _, info := range effectKeyTable {
		for _, alias := range info.aliases {
			if strings.HasPrefix(item, alias) {
				matchedKey = info.canonical
				isDefaultPercent = info.isPercent
				remainder = strings.TrimSpace(item[len(alias):])
				break
			}
		}
		if matchedKey != "" {
			break
		}
	}

	if matchedKey == "" && (strings.Contains(item, ":") || strings.Contains(item, "：")) {
		sep := ":"
		if !strings.Contains(item, ":") {
			sep = "："
		}
		pair := strings.SplitN(item, sep, 2)
		left := strings.TrimSpace(pair[0])
		for _, info := range effectKeyTable {
			for _, alias := range info.aliases {
				if strings.Contains(left, alias) {
					matchedKey = info.canonical
					isDefaultPercent = info.isPercent
					remainder = strings.TrimSpace(pair[1])
					break
				}
			}
			if matchedKey != "" {
				break
			}
		}
	}

	if matchedKey == "" {
		return nil
	}

	formula := strings.TrimLeft(remainder, ":：= \t")
	if formula == "" {
		return nil
	}

	usesMinusOne := strings.Contains(formula, "级-1") ||
		strings.Contains(formula, "level-1") ||
		strings.Contains(formula, "lv-1") ||
		strings.Contains(formula, "L-1") ||
		strings.Contains(formula, "l-1")

	cleanFormula := formula
	replacements := []string{
		"*(级-1)", "", "*（级-1）", "", "*(level-1)", "", "*(lv-1)", "", "*(L-1)", "", "*(l-1)", "",
		"*级", "", "*等级", "", "*level", "", "*lv", "", "*L", "", "*l", "",
		"/级", "", "/等级", "",
		"级", "", "等级", "", "level", "", "lv", "",
	}
	for i := 0; i < len(replacements); i += 2 {
		cleanFormula = strings.ReplaceAll(cleanFormula, replacements[i], replacements[i+1])
	}
	cleanFormula = strings.TrimSpace(cleanFormula)
	cleanFormula = strings.TrimPrefix(cleanFormula, "+")

	basePart := ""
	growthPart := ""
	if idx := strings.Index(cleanFormula, "+"); idx >= 0 {
		basePart = strings.TrimSpace(cleanFormula[:idx])
		growthPart = strings.TrimSpace(cleanFormula[idx+1:])
	} else if idx := strings.LastIndex(cleanFormula, "-"); idx > 0 {
		basePart = strings.TrimSpace(cleanFormula[:idx])
		growthPart = strings.TrimSpace(cleanFormula[idx:])
	} else {
		basePart = cleanFormula
	}

	isPercent := isDefaultPercent
	if strings.HasSuffix(basePart, "%") {
		isPercent = true
	}
	cleanBase := strings.TrimSuffix(strings.TrimSpace(basePart), "%")
	cleanBase = strings.TrimPrefix(cleanBase, "+")
	baseVal, err := strconv.ParseFloat(cleanBase, 64)
	if err != nil {
		return nil
	}
	if isPercent {
		if strings.HasSuffix(basePart, "%") || baseVal > 1.0 {
			baseVal = baseVal / 100.0
		}
	}

	growthVal := float64(0)
	if growthPart != "" {
		growthHasPercent := strings.HasSuffix(growthPart, "%")
		cleanGrowth := strings.TrimSuffix(strings.TrimSpace(growthPart), "%")
		cleanGrowth = strings.TrimPrefix(cleanGrowth, "+")
		gVal, gErr := strconv.ParseFloat(cleanGrowth, 64)
		if gErr == nil {
			if growthHasPercent {
				growthVal = gVal / 100.0
			} else if isPercent {
				if gVal > 0.5 {
					growthVal = gVal / 100.0
				} else {
					growthVal = gVal
				}
			} else {
				growthVal = gVal
			}
		}
	}

	return &BuffEffectStat{
		EffectKey:         matchedKey,
		BaseValue:         baseVal,
		LevelGrowth:       growthVal,
		IsPercent:         isPercent,
		UsesLevelMinusOne: usesMinusOne,
	}
}

// ParseCompositeBuffEffects 解析复合增益表达式，支持任意多个子效果
func ParseCompositeBuffEffects(raw string) []BuffEffectStat {
	parts := splitCompositeFormula(raw)
	if len(parts) == 0 {
		return nil
	}
	var results []BuffEffectStat
	for _, p := range parts {
		if stat := parseSingleBuffEffect(p); stat != nil {
			results = append(results, *stat)
		}
	}
	return results
}

func isEffectKeyword(s string) bool {
	s = strings.TrimSpace(s)
	switch s {
	case "复合", "所有", "全部", "全", "全体", "友方", "敌方", "自身", "增益", "被动", "状态", "属性",
		"法术", "物理", "法攻", "法暴", "法伤", "物攻", "物暴", "物伤", "减伤", "暴伤", "暴击",
		"回血", "回蓝", "持续伤害", "增伤", "治疗", "中毒", "护盾", "金钟", "聚气", "回春",
		"雷", "火", "水", "风", "冰", "毒":
		return true
	}
	return false
}

// NormalizeBattleEffectID 将多余位数的特效编号标准化为协议号
func NormalizeBattleEffectID(id int32) int32 {
	if id >= 1_000_000 && id%10_000 == 0 {
		return id / 10
	}
	return id
}

// ToSkillLogic 将表格中的单行配置转换为执行态的 SkillLogic 结构体
func (r SkillConfigRow) ToSkillLogic() *SkillLogic {
	logic := &SkillLogic{
		Sect:   r.Sect,
		Name:   r.Name,
		CostMP: r.CostMP,
	}

	scopeStr := strings.TrimSpace(r.Scope)
	switch {
	case strings.Contains(scopeStr, "友") || strings.EqualFold(scopeStr, "Ally"):
		logic.Scope = SkillScopeAlly
	case strings.Contains(scopeStr, "自") || strings.EqualFold(scopeStr, "Self"):
		logic.Scope = SkillScopeSelf
	default:
		logic.Scope = SkillScopeEnemy
	}

	if (strings.Contains(r.EffectType, "增益") || strings.Contains(r.EffectType, "buff")) && (strings.Contains(r.BuffTarget, "自") || scopeStr == "") {
		logic.Scope = SkillScopeSelf
	}

	logic.TargetCount = r.TargetCount
	if logic.TargetCount <= 0 {
		logic.TargetCount = 1
	}
	modeStr := strings.TrimSpace(r.TargetMode)
	switch {
	case strings.Contains(modeStr, "全") || logic.TargetCount >= 10:
		logic.TargetMode = SkillTargetAll
	case strings.Contains(modeStr, "多") || logic.TargetCount > 1:
		logic.TargetMode = SkillTargetMulti
	default:
		logic.TargetMode = SkillTargetSingle
	}

	if r.Name == "万剑归宗" {
		logic.TargetCountFunc = func(level int32) int {
			if level < 5 {
				return 3
			} else if level < 10 {
				return 4
			}
			return 5
		}
	}

	var effectType SkillEffectType
	typeStr := strings.TrimSpace(r.EffectType)
	switch {
	case strings.Contains(typeStr, "增益") || strings.Contains(typeStr, "buff") || strings.Contains(typeStr, "状态"):
		effectType = 0
	case strings.Contains(typeStr, "疗") || strings.Contains(typeStr, "血") || strings.EqualFold(typeStr, "Heal"):
		effectType = EffectTypeHealHP
	case strings.Contains(typeStr, "物") || strings.EqualFold(typeStr, "Physical"):
		effectType = EffectTypePhysicalDamage
	default:
		effectType = EffectTypeMagicalDamage
	}

	critMult := r.CritMultiplier
	if critMult <= 0 && effectType != EffectTypeHealHP && effectType != 0 {
		critMult = 1.50
	}

	atkRate := r.AttackRate
	if atkRate <= 0 && effectType != EffectTypeHealHP && effectType != 0 {
		atkRate = 1.00
	}

	logic.Formula = SkillFormula{
		EffectType:     effectType,
		BaseAmount:     r.BaseAmount,
		AttackRate:     atkRate,
		LevelScaling:   r.LevelScaling,
		Variance:       0.05,
		CanCrit:        effectType != EffectTypeHealHP && effectType != 0,
		CritMultiplier: critMult,
		DefenseRate:    1.0,
	}

	action := SkillMotionCast
	if strings.Contains(r.ActionType, "冲") || strings.Contains(r.ActionType, "2") || strings.EqualFold(r.ActionType, "dash") {
		action = SkillMotionDash
	}

	targetEffect := r.TargetEffect
	if targetEffect <= 0 {
		targetEffect = VisualLightning
	}

	logic.Visuals = SkillVisuals{
		ActionType:   action,
		TargetEffect: NormalizeBattleEffectID(targetEffect),
	}

	rate, val := parseRateOrValue(r.BuffRateStr)
	if rate == 0 && r.BuffRate != 0 {
		rate = r.BuffRate
	}

	targetSkillsStr := strings.TrimSpace(r.TargetSkills)
	if targetSkillsStr == "" {
		targetSkillsStr = strings.TrimSpace(r.BuffType)
	}

	if rate != 0 || val != 0 || r.BuffText != "" || targetSkillsStr != "" || r.BuffName != "" {
		bType := BuffTypeDamageBonus
		elem := ""
		displayVisual := int32(10)
		if r.BuffDisplayVisual > 0 {
			displayVisual = r.BuffDisplayVisual
		}
		var targetSkillList []string

		cleanSkills := strings.NewReplacer("-", ",", "－", ",", "，", ",", "、", ",", "；", ",", ";", ",", "|", ",").Replace(targetSkillsStr)
		if strings.Contains(cleanSkills, ",") {
			parts := strings.Split(cleanSkills, ",")
			for _, p := range parts {
				if trimmed := strings.TrimSpace(p); trimmed != "" && !isEffectKeyword(trimmed) {
					targetSkillList = append(targetSkillList, trimmed)
				}
			}
		}

		dispText := strings.TrimSpace(r.BuffText)

		if len(targetSkillList) > 0 {
			bType = BuffTypeDamageBonus
			displayVisual = 10
		} else if targetSkillsStr != "" {
			switch {
			case strings.Contains(targetSkillsStr, "回血") || strings.Contains(targetSkillsStr, "自动回血") || strings.Contains(targetSkillsStr, "生命恢复") || strings.Contains(targetSkillsStr, "回春") || strings.Contains(targetSkillsStr, "持续回血"):
				bType = BuffTypeRegenHP
				displayVisual = 44
				if dispText == "" {
					if val > 0 {
						dispText = fmt.Sprintf("回春+%d", val)
					} else if rate > 0 {
						dispText = fmt.Sprintf("回春+%.0f%%", rate*100)
					}
				}
			case strings.Contains(targetSkillsStr, "回蓝") || strings.Contains(targetSkillsStr, "自动回蓝") || strings.Contains(targetSkillsStr, "真气恢复") || strings.Contains(targetSkillsStr, "聚气") || strings.Contains(targetSkillsStr, "持续回蓝"):
				bType = BuffTypeRegenMP
				displayVisual = 30
				if dispText == "" {
					if val > 0 {
						dispText = fmt.Sprintf("聚气+%d", val)
					} else if rate > 0 {
						dispText = fmt.Sprintf("聚气+%.0f%%", rate*100)
					}
				}
			case strings.Contains(targetSkillsStr, "毒") || strings.Contains(targetSkillsStr, "持续伤害") || strings.Contains(targetSkillsStr, "流血") || strings.Contains(targetSkillsStr, "灼烧"):
				bType = BuffTypeDotDamage
				displayVisual = 23
				if dispText == "" {
					if val > 0 {
						dispText = fmt.Sprintf("中毒-%d", val)
					} else if rate > 0 {
						dispText = fmt.Sprintf("中毒-%.0f%%", rate*100)
					}
				}
			case strings.Contains(targetSkillsStr, "法术暴击") || strings.Contains(targetSkillsStr, "法暴"):
				bType = BuffTypeMagicalCritRate
				elem = "法术"
				displayVisual = 40
				if dispText == "" {
					if rate > 0 {
						dispText = fmt.Sprintf("法暴+%.0f%%", rate*100)
					} else if val > 0 {
						dispText = fmt.Sprintf("法暴+%d%%", val)
					}
				}
			case strings.Contains(targetSkillsStr, "物理暴击") || strings.Contains(targetSkillsStr, "物暴"):
				bType = BuffTypePhysicalCritRate
				elem = "物理"
				displayVisual = 40
				if dispText == "" {
					if rate > 0 {
						dispText = fmt.Sprintf("物暴+%.0f%%", rate*100)
					} else if val > 0 {
						dispText = fmt.Sprintf("物暴+%d%%", val)
					}
				}
			case strings.Contains(targetSkillsStr, "暴伤") || strings.Contains(targetSkillsStr, "暴击伤害"):
				bType = BuffTypeCritDamageBonus
				displayVisual = 40
				if dispText == "" && rate > 0 {
					dispText = fmt.Sprintf("暴伤+%.0f%%", rate*100)
				}
			case strings.Contains(targetSkillsStr, "暴"):
				bType = BuffTypeCritRateBonus
				displayVisual = 40
				if dispText == "" && rate > 0 {
					dispText = fmt.Sprintf("暴击+%.0f%%", rate*100)
				}
			case strings.Contains(targetSkillsStr, "防") || strings.Contains(targetSkillsStr, "减伤") || strings.Contains(targetSkillsStr, "金钟") || strings.Contains(targetSkillsStr, "护盾"):
				bType = BuffTypeDefenseBonus
				displayVisual = 41
				if dispText == "" && rate > 0 {
					dispText = fmt.Sprintf("减伤+%.0f%%", rate*100)
				}
			case targetSkillsStr == "雷" || strings.Contains(targetSkillsStr, "雷系") || strings.Contains(targetSkillsStr, "雷法"):
				bType = BuffTypeElementBonus
				elem = "雷"
				displayVisual = 10
			case targetSkillsStr == "火" || strings.Contains(targetSkillsStr, "火系") || strings.Contains(targetSkillsStr, "火法"):
				bType = BuffTypeElementBonus
				elem = "火"
				displayVisual = 10
			case targetSkillsStr == "水" || strings.Contains(targetSkillsStr, "水系") || strings.Contains(targetSkillsStr, "水法") || strings.Contains(targetSkillsStr, "冰"):
				bType = BuffTypeElementBonus
				elem = "水"
				displayVisual = 10
			case targetSkillsStr == "风" || strings.Contains(targetSkillsStr, "风系") || strings.Contains(targetSkillsStr, "风法"):
				bType = BuffTypeElementBonus
				elem = "风"
				displayVisual = 10
			case strings.Contains(targetSkillsStr, "法术") || strings.Contains(targetSkillsStr, "全法") || strings.Contains(targetSkillsStr, "法攻") || strings.Contains(targetSkillsStr, "法强") || strings.Contains(targetSkillsStr, "法伤"):
				bType = BuffTypeMagicalBonus
				elem = "法术"
				displayVisual = 10
				if dispText == "" {
					if val > 0 && !strings.HasSuffix(strings.TrimSpace(r.BuffRateStr), "%") {
						dispText = fmt.Sprintf("法攻+%d", val)
					} else if rate > 0 {
						dispText = fmt.Sprintf("法强+%.0f%%", rate*100)
					}
				}
			case strings.Contains(targetSkillsStr, "物理") || strings.Contains(targetSkillsStr, "全物") || strings.Contains(targetSkillsStr, "物攻") || strings.Contains(targetSkillsStr, "物伤"):
				bType = BuffTypePhysicalBonus
				elem = "物理"
				displayVisual = 10
				if dispText == "" {
					if val > 0 && !strings.HasSuffix(strings.TrimSpace(r.BuffRateStr), "%") {
						dispText = fmt.Sprintf("物攻+%d", val)
					} else if rate > 0 {
						dispText = fmt.Sprintf("物攻+%.0f%%", rate*100)
					}
				}
			case strings.Contains(targetSkillsStr, "全") || strings.Contains(targetSkillsStr, "所有"):
				bType = BuffTypeDamageBonus
				displayVisual = 10
			case isEffectKeyword(targetSkillsStr):
				targetSkillList = nil
				bType = BuffTypeDamageBonus
				displayVisual = 10
			default:
				targetSkillList = []string{targetSkillsStr}
				bType = BuffTypeDamageBonus
				displayVisual = 10
			}
		}

		if (bType == BuffTypeMagicalBonus || bType == BuffTypePhysicalBonus) && val > 0 && !strings.HasSuffix(strings.TrimSpace(r.BuffRateStr), "%") {
			rate = 0
		}

		durStr := strings.TrimSpace(r.BuffDurationStr)
		isPermanent := false
		duration := r.BuffDuration
		if strings.Contains(durStr, "永久") || strings.Contains(durStr, "整场") || strings.Contains(durStr, "无限") || strings.Contains(durStr, "常驻") || durStr == "0" || durStr == "-1" || durStr == "99" || strings.Contains(r.BuffRateStr, "永久") {
			isPermanent = true
			duration = 99
		} else if durStr == "" {
			if bType == BuffTypeRegenHP || bType == BuffTypeRegenMP || bType == BuffTypeCritRateBonus || bType == BuffTypeCritDamageBonus || bType == BuffTypeDefenseBonus || bType == BuffTypeMagicalCritRate || bType == BuffTypePhysicalCritRate {
				isPermanent = true
				duration = 99
			} else if duration <= 0 {
				duration = 3
			}
		} else if duration <= 0 {
			duration = 3
		}

		buffName := r.BuffName
		if buffName == "" {
			buffName = r.Name + "状态"
		}

		targetSelf := true
		targetStr := strings.TrimSpace(r.BuffTarget)
		if strings.Contains(targetStr, "敌") || strings.Contains(targetStr, "目") || strings.EqualFold(targetStr, "target") {
			targetSelf = false
		} else if strings.Contains(targetStr, "友") || strings.Contains(targetStr, "队") || strings.Contains(targetStr, "全") || strings.Contains(targetStr, "众") || strings.Contains(targetStr, "所有") || strings.EqualFold(targetStr, "team") || strings.EqualFold(targetStr, "ally") || strings.EqualFold(targetStr, "all") {
			targetSelf = false
		} else if logic.Scope == SkillScopeAlly && !strings.Contains(targetStr, "自") && !strings.EqualFold(targetStr, "self") {
			targetSelf = false
		}

		compositeEffects := ParseCompositeBuffEffects(r.BuffRateStr)
		if len(compositeEffects) == 0 {
			compositeEffects = ParseCompositeBuffEffects(targetSkillsStr)
		}

		hasEffect := func(key string) bool {
			for _, eff := range compositeEffects {
				if eff.EffectKey == key {
					return true
				}
			}
			return false
		}

		if r.BaseAmount > 0 || r.LevelScaling > 0 {
			if (strings.Contains(targetSkillsStr, "法攻") || strings.Contains(targetSkillsStr, "法术")) && !hasEffect("法攻") {
				compositeEffects = append(compositeEffects, BuffEffectStat{
					EffectKey:   "法攻",
					BaseValue:   float64(r.BaseAmount),
					LevelGrowth: float64(r.LevelScaling),
					IsPercent:   false,
				})
			}
			if (strings.Contains(targetSkillsStr, "物攻") || strings.Contains(targetSkillsStr, "物理")) && !hasEffect("物攻") {
				compositeEffects = append(compositeEffects, BuffEffectStat{
					EffectKey:   "物攻",
					BaseValue:   float64(r.BaseAmount),
					LevelGrowth: float64(r.LevelScaling),
					IsPercent:   false,
				})
			}
			if (strings.Contains(targetSkillsStr, "回血") || strings.Contains(targetSkillsStr, "治疗")) && !hasEffect("回血") {
				compositeEffects = append(compositeEffects, BuffEffectStat{
					EffectKey:   "回血",
					BaseValue:   float64(r.BaseAmount),
					LevelGrowth: float64(r.LevelScaling),
					IsPercent:   false,
				})
			}
		}

		if len(compositeEffects) > 0 {
			if isEffectKeyword(targetSkillsStr) {
				targetSkillList = nil
			}
			hasCrit := false
			hasDef := false
			hasHeal := false
			hasMana := false
			hasDot := false
			hasAtk := false
			for _, eff := range compositeEffects {
				switch eff.EffectKey {
				case "法攻", "物攻", "攻击", "增伤":
					hasAtk = true
				case "法暴", "物暴", "暴击":
					hasCrit = true
				case "减伤", "防御":
					hasDef = true
				case "回血", "治疗":
					hasHeal = true
				case "回蓝":
					hasMana = true
				case "持续伤害":
					hasDot = true
				}
			}
			if r.BuffDisplayVisual > 0 {
				displayVisual = r.BuffDisplayVisual
			} else {
				if hasAtk {
					displayVisual = 10
				} else if hasDef {
					displayVisual = 41
				} else if hasHeal {
					displayVisual = 44
				} else if hasCrit {
					displayVisual = 40
				} else if hasMana {
					displayVisual = 30
				} else if hasDot {
					displayVisual = 23
				} else {
					displayVisual = 10
				}
			}
		}

		if dispText == "" {
			if rate > 0 {
				label := elem + "强"
				if elem == "" {
					label = "增伤"
				}
				dispText = fmt.Sprintf("%s+%.0f%%", label, rate*100)
			}
		}

		logic.Buff = &SkillBuffConfig{
			TargetSelf:    targetSelf,
			Name:          buffName,
			BuffType:      bType,
			Element:       elem,
			TargetSkills:  targetSkillList,
			Rate:          rate,
			Value:         val,
			Duration:      duration,
			IsPermanent:   isPermanent,
			DisplayText:   dispText,
			DisplayVisual: displayVisual,
			Effects:       compositeEffects,
		}
	}

	return logic
}

// DetermineSkillKind 计算技能下发给客户端的目标选择交互模式 Kind
func DetermineSkillKind(logic *SkillLogic) int8 {
	if logic == nil {
		return 21
	}
	if logic.TargetKindOverride != 0 {
		return logic.TargetKindOverride
	}
	isAlly := (logic.Scope == SkillScopeAlly || logic.Scope == SkillScopeSelf)
	if isAlly {
		if logic.Scope == SkillScopeSelf || logic.AutoCastWithoutTarget {
			return 2
		}
		return 11
	}
	if logic.AutoCastWithoutTarget {
		return 3
	}
	return 21
}

// DeriveSkillVisuals 计算技能的目标受击光效编号与施法动作模式
func DeriveSkillVisuals(name string, sect int) (int32, int32) {
	if logic := GetSkillLogic(name); logic != nil && logic.Visuals.TargetEffect > 0 {
		castType := int32(0)
		if logic.Visuals.ActionType == SkillMotionDash {
			castType = 2
		}
		return logic.Visuals.TargetEffect, castType
	}
	if strings.Contains(name, "御剑") || strings.Contains(name, "剑") {
		return VisualYellowSlash, 0
	}
	if strings.Contains(name, "枪") || strings.Contains(name, "突") || strings.Contains(name, "横扫") || strings.Contains(name, "无双") {
		return VisualIceThrust, 2
	}
	if strings.Contains(name, "火") || strings.Contains(name, "焰") || strings.Contains(name, "阳") {
		return VisualFirePillar, 0
	}
	if strings.Contains(name, "雷") || strings.Contains(name, "电") {
		return VisualLightning, 0
	}
	if strings.Contains(name, "风") {
		return VisualTornado, 0
	}
	if strings.Contains(name, "水") || strings.Contains(name, "冰") || strings.Contains(name, "霜") {
		return VisualIceCones, 0
	}
	if strings.Contains(name, "露") || strings.Contains(name, "春") ||
		strings.Contains(name, "回魂") || strings.Contains(name, "海纳") {
		return VisualHeal, 0
	}
	if strings.Contains(name, "龙") {
		return VisualGoldDragon, 0
	}
	if strings.Contains(name, "箭") || strings.Contains(name, "穿杨") {
		return VisualBlade, 2
	}
	return VisualBurst, 0
}

var (
	skillMu                   sync.RWMutex
	registeredSkillsByName    = make(map[string]*SkillConfigRow)
	registeredSkillsBySect    = make(map[string][]*SkillConfigRow)
	registeredSkillLogics     = make(map[string]*SkillLogic)
	registeredSkillLogicsByID = make(map[int32]*SkillLogic)
	registeredSkillsList      []*SkillConfigRow
	lastLoadedCSVPath         string
	lastLoadedModTime         time.Time
)

// RegisterSkillLogic 注册或更新战斗技能逻辑，同步建立名称与客户端编号索引
func RegisterSkillLogic(logic *SkillLogic) {
	if logic == nil {
		return
	}
	skillMu.Lock()
	defer skillMu.Unlock()
	if logic.Name != "" {
		registeredSkillLogics[logic.Name] = logic
	}
	if logic.ClientID != 0 {
		registeredSkillLogicsByID[logic.ClientID] = logic
	}
}

// RegisterSkillLogicByName 按技能名称注册战斗逻辑，若已有客户端编号则自动继承并同步编号索引
func RegisterSkillLogicByName(name string, logic *SkillLogic) {
	if logic == nil || name == "" {
		return
	}
	skillMu.Lock()
	defer skillMu.Unlock()
	logic.Name = name
	if old, exists := registeredSkillLogics[name]; exists && old != nil && old.ClientID != 0 && logic.ClientID == 0 {
		logic.ClientID = old.ClientID
	}
	registeredSkillLogics[name] = logic
	if logic.ClientID != 0 {
		registeredSkillLogicsByID[logic.ClientID] = logic
	}
}

// GetSkillLogicByID 根据客户端技能编号查询已注册的技能战斗逻辑
func GetSkillLogicByID(clientID int32) *SkillLogic {
	skillMu.RLock()
	defer skillMu.RUnlock()
	return registeredSkillLogicsByID[clientID]
}

// RegisterSkillRow 注册一条技能配置记录并同步构建战斗逻辑
func RegisterSkillRow(row SkillConfigRow) {
	skillMu.Lock()
	defer skillMu.Unlock()

	rCopy := row
	registeredSkillsByName[row.Name] = &rCopy

	hasCombatConfig := row.TargetMode != "" ||
		row.EffectType != "" ||
		row.BaseAmount > 0 ||
		row.AttackRate > 0 ||
		row.BuffRateStr != "" ||
		row.TargetSkills != "" ||
		row.BuffText != "" ||
		row.TargetEffect > 0

	existingLogic := registeredSkillLogics[row.Name]
	if hasCombatConfig || existingLogic == nil {
		newLogic := row.ToSkillLogic()
		if existingLogic != nil && existingLogic.ClientID != 0 && newLogic.ClientID == 0 {
			newLogic.ClientID = existingLogic.ClientID
		}
		registeredSkillLogics[row.Name] = newLogic
		if newLogic.ClientID != 0 {
			registeredSkillLogicsByID[newLogic.ClientID] = newLogic
		}
	}

	found := false
	for i, existing := range registeredSkillsList {
		if existing.Name == row.Name {
			registeredSkillsList[i] = &rCopy
			found = true
			break
		}
	}
	if !found {
		registeredSkillsList = append(registeredSkillsList, &rCopy)
	}

	sectList := registeredSkillsBySect[row.Sect]
	sectFound := false
	for i, existing := range sectList {
		if existing.Name == row.Name {
			sectList[i] = &rCopy
			sectFound = true
			break
		}
	}
	if !sectFound {
		registeredSkillsBySect[row.Sect] = append(sectList, &rCopy)
	}
}

// GetSkill 根据技能名称获取已加载的技能配置
func GetSkill(name string) (*SkillConfigRow, bool) {
	skillMu.RLock()
	defer skillMu.RUnlock()
	row, ok := registeredSkillsByName[name]
	return row, ok
}

// GetSkillLogic 根据技能名称获取已转换的战斗逻辑
func GetSkillLogic(name string) *SkillLogic {
	skillMu.RLock()
	defer skillMu.RUnlock()
	return registeredSkillLogics[name]
}

// GetSkillsBySect 获取指定门派下的所有技能配置列表
func GetSkillsBySect(sect string) []*SkillConfigRow {
	skillMu.RLock()
	defer skillMu.RUnlock()
	src := registeredSkillsBySect[sect]
	result := make([]*SkillConfigRow, len(src))
	copy(result, src)
	return result
}

// GetAllSkills 获取已注册的所有技能配置列表
func GetAllSkills() []*SkillConfigRow {
	skillMu.RLock()
	defer skillMu.RUnlock()
	result := make([]*SkillConfigRow, len(registeredSkillsList))
	copy(result, registeredSkillsList)
	return result
}

// ClearSkills 清空当前已注册的技能列表
func ClearSkills() {
	skillMu.Lock()
	defer skillMu.Unlock()
	registeredSkillsByName = make(map[string]*SkillConfigRow)
	registeredSkillsBySect = make(map[string][]*SkillConfigRow)
	registeredSkillLogics = make(map[string]*SkillLogic)
	registeredSkillLogicsByID = make(map[int32]*SkillLogic)
	registeredSkillsList = nil
}

// DefaultSectSkillRows 包含所有门派的核心默认技能配置，在无外部文件时提供安全回退
var DefaultSectSkillRows = []SkillConfigRow{
	{Sect: "昆仑", Name: "三昧真火", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "法术", CostMP: 20, BaseAmount: 260, AttackRate: 1.40, LevelScaling: 25, CritMultiplier: 1.60, TargetEffect: 206003, ActionType: "原地"},
	{Sect: "昆仑", Name: "天火燎原", TargetMode: "全体", TargetCount: 10, Scope: "敌方", EffectType: "法术", CostMP: 25, BaseAmount: 180, AttackRate: 1.05, LevelScaling: 18, CritMultiplier: 1.50, TargetEffect: 206002, ActionType: "原地"},
	{Sect: "昆仑", Name: "唤雷咒", TargetMode: "单体", TargetCount: 1, Scope: "自身", EffectType: "纯增益", CostMP: 20, BaseAmount: 220, AttackRate: 1.25, LevelScaling: 20, CritMultiplier: 1.55, TargetEffect: 208000, ActionType: "原地", BuffTarget: "自身", TargetSkills: "九天神雷-雷霆万钧", BuffRateStr: "30%", BuffDuration: 4, BuffText: "雷"},
	{Sect: "昆仑", Name: "雷霆万钧", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "法术", CostMP: 20, BaseAmount: 300, AttackRate: 1.50, LevelScaling: 30, CritMultiplier: 2.00, TargetEffect: 208000, ActionType: "原地"},
	{Sect: "昆仑", Name: "九天神雷", TargetMode: "多目标", TargetCount: 5, Scope: "敌方", EffectType: "法术", CostMP: 25, BaseAmount: 210, AttackRate: 1.15, LevelScaling: 22, CritMultiplier: 1.60, TargetEffect: 208000, ActionType: "原地"},
	{Sect: "昆仑", Name: "火神护体", TargetMode: "单体", TargetCount: 1, Scope: "自身", EffectType: "治疗", CostMP: 120, BaseAmount: 150, AttackRate: 0.00, LevelScaling: 20, CritMultiplier: 1.00, TargetEffect: 216001, ActionType: "原地"},
	{Sect: "昆仑", Name: "飞仙护体", TargetMode: "全体", TargetCount: 10, Scope: "友方", EffectType: "纯增益", CostMP: 0, BaseAmount: 0, AttackRate: 0.00, LevelScaling: 0, CritMultiplier: 1.00, TargetEffect: 216000, TargetEffectStr: "216000-41", BuffDisplayVisual: 41, ActionType: "原地", BuffTarget: "友方", TargetSkills: "复合", BuffRateStr: "减伤:5%+0.2%*级-回血:50+5*级", BuffDurationStr: "永久", BuffText: "飞仙"},
	{Sect: "昆仑", Name: "雷神护体", TargetMode: "全体", TargetCount: 10, Scope: "友方", EffectType: "纯增益", CostMP: 0, BaseAmount: 0, AttackRate: 0.00, LevelScaling: 0, CritMultiplier: 1.00, TargetEffect: 208000, TargetEffectStr: "208000-10", BuffDisplayVisual: 10, ActionType: "原地", BuffTarget: "友方", TargetSkills: "复合", BuffRateStr: "法攻:50+2*级-法暴:10%+0.2%*级", BuffDurationStr: "永久", BuffText: "雷神"},
	{Sect: "昆仑", Name: "火海刀山", TargetMode: "全体", TargetCount: 10, Scope: "敌方", EffectType: "法术", CostMP: 30, BaseAmount: 150, AttackRate: 0.90, LevelScaling: 15, CritMultiplier: 1.50, TargetEffect: 206004, ActionType: "原地"},

	{Sect: "蜀山", Name: "御剑诀", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "物理", CostMP: 15, BaseAmount: 200, AttackRate: 1.30, LevelScaling: 20, CritMultiplier: 1.50, TargetEffect: 201002, ActionType: "冲刺"},
	{Sect: "蜀山", Name: "万剑归宗", TargetMode: "多目标", TargetCount: 5, Scope: "敌方", EffectType: "物理", CostMP: 25, BaseAmount: 160, AttackRate: 1.10, LevelScaling: 16, CritMultiplier: 1.55, TargetEffect: 207005, ActionType: "原地"},

	{Sect: "蓬莱", Name: "海纳百川", TargetMode: "单体", TargetCount: 1, Scope: "友方", EffectType: "治疗", CostMP: 20, BaseAmount: 300, AttackRate: 1.50, LevelScaling: 35, CritMultiplier: 1.00, TargetEffect: 205000, ActionType: "原地"},
	{Sect: "蓬莱", Name: "如沐春风", TargetMode: "多目标", TargetCount: 3, Scope: "友方", EffectType: "治疗", CostMP: 25, BaseAmount: 200, AttackRate: 1.10, LevelScaling: 25, CritMultiplier: 1.00, TargetEffect: 203017, ActionType: "原地"},
	{Sect: "蓬莱", Name: "甘露咒", TargetMode: "单体", TargetCount: 1, Scope: "友方", EffectType: "治疗", CostMP: 15, BaseAmount: 400, AttackRate: 1.80, LevelScaling: 40, CritMultiplier: 1.00, TargetEffect: 205000, ActionType: "原地"},
	{Sect: "蓬莱", Name: "三花聚顶", TargetMode: "全体", TargetCount: 5, Scope: "友方", EffectType: "治疗", CostMP: 30, BaseAmount: 250, AttackRate: 1.20, LevelScaling: 30, CritMultiplier: 1.00, TargetEffect: 205001, ActionType: "原地"},
	{Sect: "蓬莱", Name: "烈风舞", TargetMode: "多目标", TargetCount: 5, Scope: "敌方", EffectType: "法术", CostMP: 20, BaseAmount: 240, AttackRate: 1.30, LevelScaling: 22, CritMultiplier: 1.50, TargetEffect: 208001, ActionType: "原地"},

	{Sect: "无双", Name: "无双突", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "物理", CostMP: 15, BaseAmount: 280, AttackRate: 1.45, LevelScaling: 26, CritMultiplier: 1.65, TargetEffect: 207004, ActionType: "冲刺"},
	{Sect: "无双", Name: "横扫千军", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "物理", CostMP: 20, BaseAmount: 190, AttackRate: 1.15, LevelScaling: 18, CritMultiplier: 1.50, TargetEffect: 201002, ActionType: "冲刺"},
	{Sect: "无双", Name: "威震四方", TargetMode: "多目标", TargetCount: 5, Scope: "敌方", EffectType: "物理", CostMP: 25, BaseAmount: 170, AttackRate: 1.05, LevelScaling: 16, CritMultiplier: 1.50, TargetEffect: 306000, ActionType: "原地"},

	{Sect: "碧云", Name: "东风破", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "物理", CostMP: 15, BaseAmount: 210, AttackRate: 1.35, LevelScaling: 22, CritMultiplier: 1.70, TargetEffect: 209023, ActionType: "冲刺"},
	{Sect: "碧云", Name: "暴雨梨花", TargetMode: "多目标", TargetCount: 4, Scope: "敌方", EffectType: "物理", CostMP: 20, BaseAmount: 150, AttackRate: 1.00, LevelScaling: 15, CritMultiplier: 1.50, TargetEffect: 209019, ActionType: "原地"},
	{Sect: "碧云", Name: "金钟罩", TargetMode: "单体", TargetCount: 1, Scope: "自身", EffectType: "治疗", CostMP: 15, BaseAmount: 200, AttackRate: 0.00, LevelScaling: 25, CritMultiplier: 1.00, TargetEffect: 216000, ActionType: "原地"},

	{Sect: "影舞", Name: "百步穿杨", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "物理", CostMP: 15, BaseAmount: 250, AttackRate: 1.50, LevelScaling: 28, CritMultiplier: 1.80, TargetEffect: 207011, ActionType: "冲刺"},
	{Sect: "影舞", Name: "乘风破浪", TargetMode: "多目标", TargetCount: 3, Scope: "敌方", EffectType: "物理", CostMP: 20, BaseAmount: 180, AttackRate: 1.10, LevelScaling: 18, CritMultiplier: 1.50, TargetEffect: 208001, ActionType: "冲刺"},
	{Sect: "影舞", Name: "漫天星雨", TargetMode: "多目标", TargetCount: 5, Scope: "敌方", EffectType: "物理", CostMP: 25, BaseAmount: 160, AttackRate: 1.05, LevelScaling: 16, CritMultiplier: 1.50, TargetEffect: 209004, ActionType: "原地"},
	{Sect: "影舞", Name: "龙啸九天", TargetMode: "全体", TargetCount: 5, Scope: "敌方", EffectType: "物理", CostMP: 30, BaseAmount: 230, AttackRate: 1.30, LevelScaling: 25, CritMultiplier: 1.50, TargetEffect: 209027, ActionType: "原地"},

	{Sect: "星魂", Name: "丧魂斩", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "法术", CostMP: 15, BaseAmount: 240, AttackRate: 1.35, LevelScaling: 24, CritMultiplier: 1.65, TargetEffect: 207011, ActionType: "冲刺"},
	{Sect: "星魂", Name: "无影催命", TargetMode: "多目标", TargetCount: 3, Scope: "敌方", EffectType: "法术", CostMP: 20, BaseAmount: 170, AttackRate: 1.10, LevelScaling: 17, CritMultiplier: 1.50, TargetEffect: 207010, ActionType: "原地"},
	{Sect: "星魂", Name: "疾影索魂", TargetMode: "多目标", TargetCount: 5, Scope: "敌方", EffectType: "法术", CostMP: 25, BaseAmount: 160, AttackRate: 1.00, LevelScaling: 16, CritMultiplier: 1.50, TargetEffect: 207017, ActionType: "原地"},

	{Sect: "天玄", Name: "裂地咒", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "法术", CostMP: 15, BaseAmount: 250, AttackRate: 1.35, LevelScaling: 25, CritMultiplier: 1.60, TargetEffect: 201004, ActionType: "原地"},
	{Sect: "天玄", Name: "飞沙走石", TargetMode: "多目标", TargetCount: 4, Scope: "敌方", EffectType: "法术", CostMP: 20, BaseAmount: 175, AttackRate: 1.10, LevelScaling: 18, CritMultiplier: 1.50, TargetEffect: 209000, ActionType: "原地"},
	{Sect: "天玄", Name: "冥王暴杀", TargetMode: "多目标", TargetCount: 5, Scope: "敌方", EffectType: "法术", CostMP: 25, BaseAmount: 210, AttackRate: 1.25, LevelScaling: 22, CritMultiplier: 1.50, TargetEffect: 209003, ActionType: "原地"},
	{Sect: "天玄", Name: "气冲霄汉", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "法术", CostMP: 15, BaseAmount: 230, AttackRate: 1.30, LevelScaling: 22, CritMultiplier: 1.55, TargetEffect: 206005, ActionType: "原地"},
	{Sect: "天玄", Name: "风卷残云", TargetMode: "多目标", TargetCount: 3, Scope: "敌方", EffectType: "法术", CostMP: 20, BaseAmount: 180, AttackRate: 1.15, LevelScaling: 19, CritMultiplier: 1.50, TargetEffect: 208001, ActionType: "原地"},
	{Sect: "天玄", Name: "莹雪追风", TargetMode: "多目标", TargetCount: 4, Scope: "敌方", EffectType: "法术", CostMP: 20, BaseAmount: 165, AttackRate: 1.05, LevelScaling: 17, CritMultiplier: 1.50, TargetEffect: 209007, ActionType: "原地"},
}

var csvHeaders = []string{
	"门派", "技能名称", "目标模式", "目标人数", "作用对象",
	"伤害类型", "消耗MP", "基础威力", "加成系数", "每级成长",
	"暴击倍率", "特效编号", "施法动作", "增益目标", "作用技能",
	"增益加成", "持续回合", "增益飘字",
	"页签", "页码", "槽位", "等级上限", "图标编号", "常驻开关", "显示别名",
}

func parseSkillConfigRow(record []string, colMap map[string]int) (SkillConfigRow, bool) {
	getCol := func(names ...string) string {
		for _, name := range names {
			if idx, ok := colMap[name]; ok && idx < len(record) {
				return strings.TrimSpace(record[idx])
			}
		}
		return ""
	}

	name := getCol("技能名称", "Name", "name")
	if name == "" || strings.HasPrefix(name, "#") || strings.HasPrefix(name, "//") {
		return SkillConfigRow{}, false
	}

	row := SkillConfigRow{
		Sect:         getCol("门派", "Sect"),
		Name:         name,
		TargetMode:   getCol("目标模式", "TargetMode"),
		Scope:        getCol("作用对象", "Scope"),
		EffectType:   getCol("伤害类型", "EffectType"),
		ActionType:   getCol("施法动作", "ActionType"),
		BuffTarget:   getCol("增益目标", "BuffTarget", "加给谁"),
		TargetSkills: getCol("作用技能", "TargetSkills", "增益类型", "BuffType"),
		BuffRateStr:  getCol("增益加成", "BuffRate", "提升比例"),
		BuffText:     getCol("增益飘字", "BuffText", "飘字提示"),
		BuffName:     getCol("增益名称", "BuffName"),
	}

	if val, err := strconv.Atoi(getCol("目标人数", "TargetCount")); err == nil {
		row.TargetCount = val
	}
	if val, err := strconv.ParseInt(getCol("消耗MP", "CostMP"), 10, 32); err == nil {
		row.CostMP = int32(val)
	}
	if val, err := strconv.ParseInt(getCol("基础威力", "BaseAmount"), 10, 32); err == nil {
		row.BaseAmount = int32(val)
	}
	if val, err := strconv.ParseFloat(getCol("加成系数", "AttackRate"), 64); err == nil {
		row.AttackRate = val
	}
	if val, err := strconv.ParseInt(getCol("每级成长", "LevelScaling"), 10, 32); err == nil {
		row.LevelScaling = int32(val)
	}
	if val, err := strconv.ParseFloat(getCol("暴击倍率", "CritMultiplier"), 64); err == nil {
		row.CritMultiplier = val
	}
	effRaw := getCol("特效编号", "TargetEffect", "特效", "动画编号", "光效编号", "特效ID")
	row.TargetEffectStr = effRaw

	parseEffectCode := func(s string) (effectID int32, displayVisual int32) {
		s = strings.TrimSpace(s)
		if s == "" {
			return 0, 0
		}
		for _, sep := range []string{"-", ",", "/", "、", " "} {
			if strings.Contains(s, sep) {
				parts := strings.Split(s, sep)
				if len(parts) >= 2 {
					id1, _ := strconv.Atoi(strings.TrimSpace(parts[0]))
					id2, _ := strconv.Atoi(strings.TrimSpace(parts[1]))
					if id1 >= 100 && id2 > 0 && id2 < 100 {
						return int32(id1), int32(id2)
					} else if id2 >= 100 && id1 > 0 && id1 < 100 {
						return int32(id2), int32(id1)
					}
				}
			}
		}

		switch {
		case strings.Contains(s, "绿箭头") || strings.Contains(s, "绿色箭头") || strings.Contains(s, "向上箭头") || strings.Contains(s, "小箭头"):
			return 10, 10
		case strings.Contains(s, "红箭头") || strings.Contains(s, "红色箭头") || strings.Contains(s, "向下箭头"):
			return 20, 20
		case strings.Contains(s, "聚气") || strings.Contains(s, "蓝标") || strings.Contains(s, "法力"):
			return 30, 30
		case strings.Contains(s, "暴击") || strings.Contains(s, "星标"):
			return 40, 40
		case strings.Contains(s, "金钟") || strings.Contains(s, "金光") || strings.Contains(s, "护盾") || strings.Contains(s, "光环"):
			return 41, 41
		case strings.Contains(s, "爱心") || strings.Contains(s, "红心") || strings.Contains(s, "回春"):
			return 44, 44
		case strings.Contains(s, "毒") || strings.Contains(s, "绿毒"):
			return 23, 23
		}

		if val, err := strconv.ParseInt(s, 10, 32); err == nil {
			if val > 0 && val < 100 {
				return int32(val), int32(val)
			}
			return int32(val), 0
		}
		return 0, 0
	}

	row.TargetEffect, row.BuffDisplayVisual = parseEffectCode(effRaw)
	durCol := getCol("持续回合", "BuffDuration", "持续时间")
	row.BuffDurationStr = durCol
	if val, err := strconv.Atoi(durCol); err == nil {
		row.BuffDuration = val
	}

	if row.ActionType == "友方" || row.ActionType == "自身" || row.ActionType == "敌方" || row.ActionType == "队友" || row.ActionType == "全队" {
		if row.BuffTarget == "复合" || strings.Contains(row.TargetSkills, ":") || strings.Contains(row.BuffRateStr, "永久") || strings.Contains(row.BuffRateStr, "回合") {
			row.BuffText = row.BuffDurationStr
			row.BuffDurationStr = row.BuffRateStr
			if v, err := strconv.Atoi(row.BuffDurationStr); err == nil {
				row.BuffDuration = v
			} else {
				row.BuffDuration = 0
			}
			row.BuffRateStr = row.TargetSkills
			row.TargetSkills = row.BuffTarget
			row.BuffTarget = row.ActionType
			row.ActionType = "原地"
		}
	}

	row.Tab = getCol("页签", "Tab", "标签", "类别")
	if val, err := strconv.Atoi(getCol("页码", "Page", "分页面")); err == nil {
		row.Page = val
	}
	if val, err := strconv.Atoi(getCol("槽位", "Slot", "行号", "排序")); err == nil {
		row.Slot = val
	}
	if val, err := strconv.ParseInt(getCol("等级上限", "MaxLevel", "满级"), 10, 16); err == nil {
		row.MaxLevel = int16(val)
	}
	if val, err := strconv.ParseInt(getCol("图标编号", "IconID", "图标", "切片编号"), 10, 32); err == nil {
		row.IconID = int32(val)
	}
	toggleStr := getCol("常驻开关", "CanToggle", "开关", "常驻")
	row.CanToggle = (toggleStr == "是" || toggleStr == "1" || toggleStr == "true" || toggleStr == "开")
	row.DisplayName = getCol("显示别名", "DisplayName", "别名")

	return row, true
}

// ReadSkillRowsFromCSV 从 CSV 配置文件中读取全部技能配置，兼容 BOM、UTF-8 与 GBK 编码
func ReadSkillRowsFromCSV(filePath string) ([]SkillConfigRow, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	if !utf8.Valid(data) {
		decoder := simplifiedchinese.GB18030.NewDecoder()
		if utf8Bytes, err := decoder.Bytes(data); err == nil {
			data = utf8Bytes
		}
	} else {
		data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	}

	delimiter := rune(',')
	if idx := bytes.IndexByte(data, '\n'); idx > 0 {
		firstLine := data[:idx]
		if bytes.Contains(firstLine, []byte("\t")) {
			delimiter = '\t'
		} else if bytes.Contains(firstLine, []byte(";")) {
			delimiter = ';'
		}
	}

	reader := csv.NewReader(bytes.NewReader(data))
	reader.Comma = delimiter
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true

	headers, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("read csv headers: %w", err)
	}

	colMap := make(map[string]int)
	for i, h := range headers {
		cleanH := strings.Trim(strings.TrimSpace(h), "\ufeff\"'")
		colMap[cleanH] = i
	}

	var rows []SkillConfigRow
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}
		if len(record) == 0 {
			continue
		}

		if row, ok := parseSkillConfigRow(record, colMap); ok {
			rows = append(rows, row)
		}
	}

	return rows, nil
}

// SaveSkillsToCSV 将技能配置列表写回 CSV 文件，附带 UTF-8 BOM 避免乱码
func SaveSkillsToCSV(filePath string, rows []SkillConfigRow) error {
	dir := filepath.Dir(filePath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("create dir %s: %w", dir, err)
		}
	}

	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})

	writer := csv.NewWriter(&buf)
	if err := writer.Write(csvHeaders); err != nil {
		return err
	}

	for _, r := range rows {
		rateStr := r.BuffRateStr
		if rateStr == "" && r.BuffRate != 0 {
			rateStr = fmt.Sprintf("%.0f%%", r.BuffRate*100)
		}

		targetSkills := r.TargetSkills
		if targetSkills == "" {
			targetSkills = r.BuffType
		}

		durText := r.BuffDurationStr
		if durText == "" {
			if r.BuffDuration > 0 {
				durText = strconv.Itoa(r.BuffDuration)
			}
		}

		effVal := strconv.Itoa(int(r.TargetEffect))
		if r.TargetEffectStr != "" {
			effVal = r.TargetEffectStr
		} else if r.BuffDisplayVisual > 0 && r.TargetEffect > 0 && r.TargetEffect != r.BuffDisplayVisual {
			effVal = fmt.Sprintf("%d-%d", r.TargetEffect, r.BuffDisplayVisual)
		} else if r.TargetEffect == 0 && r.BuffDisplayVisual > 0 {
			effVal = strconv.Itoa(int(r.BuffDisplayVisual))
		}

		toggleStr := "否"
		if r.CanToggle {
			toggleStr = "是"
		}
		record := []string{
			r.Sect,
			r.Name,
			r.TargetMode,
			strconv.Itoa(r.TargetCount),
			r.Scope,
			r.EffectType,
			strconv.Itoa(int(r.CostMP)),
			strconv.Itoa(int(r.BaseAmount)),
			strconv.FormatFloat(r.AttackRate, 'f', 2, 64),
			strconv.Itoa(int(r.LevelScaling)),
			strconv.FormatFloat(r.CritMultiplier, 'f', 2, 64),
			effVal,
			r.ActionType,
			r.BuffTarget,
			targetSkills,
			rateStr,
			durText,
			r.BuffText,
			r.Tab,
			strconv.Itoa(r.Page),
			strconv.Itoa(r.Slot),
			strconv.Itoa(int(r.MaxLevel)),
			strconv.Itoa(int(r.IconID)),
			toggleStr,
			r.DisplayName,
		}
		if err := writer.Write(record); err != nil {
			return err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return err
	}

	return os.WriteFile(filePath, buf.Bytes(), 0644)
}

// FindSkillsCSVPath 智能定位技能 CSV 文件路径
func FindSkillsCSVPath() string {
	if env := os.Getenv("SKILLS_CSV_PATH"); env != "" {
		if _, err := os.Stat(env); err == nil {
			return env
		}
	}
	candidates := []string{
		filepath.Join("config", "skills.csv"),
		"skills.csv",
		filepath.Join("..", "config", "skills.csv"),
		filepath.Join("..", "..", "config", "skills.csv"),
		filepath.Join("data", "skills.csv"),
		filepath.Join("..", "data", "skills.csv"),
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return filepath.Join("config", "skills.csv")
}

// LoadSkillsFromCSV 从指定路径载入 CSV 技能并更新全局注册表
func LoadSkillsFromCSV(filePath string) (int, error) {
	rows, err := ReadSkillRowsFromCSV(filePath)
	if err != nil {
		return 0, err
	}

	for _, row := range rows {
		RegisterSkillRow(row)
	}

	skillMu.Lock()
	lastLoadedCSVPath = filePath
	if fi, err := os.Stat(filePath); err == nil {
		lastLoadedModTime = fi.ModTime()
	}
	skillMu.Unlock()

	return len(rows), nil
}

// ReloadSkills 重新从上次加载或默认发现的路径重载技能表
func ReloadSkills() (int, error) {
	skillMu.RLock()
	path := lastLoadedCSVPath
	skillMu.RUnlock()
	if path == "" {
		path = FindSkillsCSVPath()
	}
	return LoadSkillsFromCSV(path)
}

// CheckAndReloadIfModified 检查技能 CSV 是否发生变动，若有变动则自动重载
func CheckAndReloadIfModified() bool {
	skillMu.RLock()
	path := lastLoadedCSVPath
	prevMod := lastLoadedModTime
	skillMu.RUnlock()

	if path == "" {
		path = FindSkillsCSVPath()
	}
	fi, err := os.Stat(path)
	if err != nil {
		return false
	}
	if !fi.ModTime().After(prevMod) {
		return false
	}
	count, err := LoadSkillsFromCSV(path)
	if err == nil {
		log.Printf("[SkillConfig] 技能配置文件更新热重载完成: %s (共 %d 个技能)", path, count)
		return true
	}
	return false
}

// InitSkills 在系统启动时初始化技能配置表
func InitSkills() error {
	registerDefaultSectBattleSkillLogics()
	path := FindSkillsCSVPath()
	if _, err := os.Stat(path); err == nil {
		count, err := LoadSkillsFromCSV(path)
		if err == nil {
			log.Printf("[SkillConfig] 成功从外部配置文件加载技能: %s (共 %d 个技能)", path, count)
			return nil
		}
		log.Printf("[SkillConfig] 从外部配置文件加载失败，回退内置数据: %v", err)
	} else {
		if err := SaveSkillsToCSV(path, DefaultSectSkillRows); err == nil {
			log.Printf("[SkillConfig] 初始化导出默认技能配置文件: %s", path)
		}
	}

	for _, row := range DefaultSectSkillRows {
		RegisterSkillRow(row)
	}
	log.Printf("[SkillConfig] 已装载内置默认技能数据 (共 %d 个技能)", len(DefaultSectSkillRows))
	return nil
}

func init() {
	registerDefaultSectBattleSkillLogics()
	for _, row := range DefaultSectSkillRows {
		RegisterSkillRow(row)
	}
	path := FindSkillsCSVPath()
	if _, err := os.Stat(path); err == nil {
		LoadSkillsFromCSV(path)
	}
}

