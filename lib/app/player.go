package app

import (
	"errors"
	"fmt"
	"log"
	"math"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"tw_wind/config"
	"tw_wind/lib/npc"
)

// 四大种族定义
const (
	RaceHuman   int8 = 1 // 人族：攻守兼备，体质与物防均衡
	RaceDemon   int8 = 2 // 妖族：蛮力与强体，物理攻击与气血成长最高
	RaceSea     int8 = 3 // 海族：厚甲坚韧，物理防御与法术防御成长最高
	RaceFeather int8 = 4 // 羽族：身法飘逸，法术攻击与出手速度最高
)

// 八大门派定义
const (
	SectWushuang int8 = 1 // 无双：善使长枪，攻守兼备
	SectYingwu   int8 = 2 // 影舞：善使双刃，迅捷暴击
	SectBiyun    int8 = 3 // 碧云：善使灵弓，远程狙杀
	SectShushan  int8 = 4 // 蜀山：善使飞剑，仙剑合一
	SectKunlun   int8 = 5 // 昆仑：善使法杖，道法玄妙
	SectPenglai  int8 = 6 // 蓬莱：善使灵环，治疗辅助
	SectXinghun  int8 = 7 // 星魂：善使引魂幡，控场封印
	SectTianxuan int8 = 8 // 天玄：善使短杖，阵法御敌
)

// RaceName 返回种族中文名称
func RaceName(race int8) string {
	switch race {
	case RaceHuman:
		return "人族"
	case RaceDemon:
		return "妖族"
	case RaceSea:
		return "海族"
	case RaceFeather:
		return "羽族"
	default:
		return "未知种族"
	}
}

// SectName 返回门派中文名称
func SectName(sect int8) string {
	switch sect {
	case SectWushuang:
		return "无双"
	case SectYingwu:
		return "影舞"
	case SectBiyun:
		return "碧云"
	case SectShushan:
		return "蜀山"
	case SectKunlun:
		return "昆仑"
	case SectPenglai:
		return "蓬莱"
	case SectXinghun:
		return "星魂"
	case SectTianxuan:
		return "天玄"
	default:
		return "未知门派"
	}
}

// SectDescription 门派背景与推荐加点说明
func SectDescription(sect int) string {
	code := sect / 10
	if code == 0 {
		code = sect
	}
	switch int8(code) {
	case SectWushuang:
		return "无双善使枪术，推荐加点：力量、防御、体力"
	case SectYingwu:
		return "影舞善使刃术，推荐加点：力量、敏捷、体力"
	case SectBiyun:
		return "碧云善使弓术，推荐加点：力量、敏捷、体力"
	case SectShushan:
		return "蜀山善使剑术，推荐加点：力量、体力、智力"
	case SectKunlun:
		return "昆仑善使杖术，推荐加点：智力、防御、体力"
	case SectPenglai:
		return "蓬莱善使环术，推荐加点：智力、体力、防御"
	case SectXinghun:
		return "星魂善使幡术，推荐加点：智力、敏捷、防御"
	case SectTianxuan:
		return "天玄善使短杖，推荐加点：智力、防御、体力"
	default:
		return "门派资料暂未收录"
	}
}

// RaceCoefficients 种族专属属性成长系数表
// 天问中不同种族的加点收益完全不同，通过系数差异体现种族特色
type RaceCoefficients struct {
	StrengthAttack float64 // 力量对物理攻击力的转换比
	StrengthSpeed  float64 // 力量对出手速度的微量加成
	DefensePDef    float64 // 防御对物理防御力的转换比
	DefenseMDef    float64 // 防御对法术防御力的转换比
	DefenseSpeed   float64 // 防御对速度的微量加成
	VitalityHP     float64 // 体力对气血上限的转换比
	VitalityMDef   float64 // 体力对法术防御力的转换比
	VitalitySpeed  float64 // 体力对速度的微量加成
	IntellectAtk   float64 // 智力对法术攻击力的转换比
	IntellectSpeed float64 // 智力对速度的转换比
	AgilitySpeed   float64 // 敏捷对出手速度的转换比
	AgilityEvasion float64 // 敏捷对闪避几率的转换比
}

// GetRaceCoefficients 获取天问四大种族的官方成长换算系数
func GetRaceCoefficients(race int8) RaceCoefficients {
	switch race {
	case RaceHuman:
		// 人族属性均衡，防御与体质表现优异
		return RaceCoefficients{
			StrengthAttack: 2.0, StrengthSpeed: 0.1,
			DefensePDef: 3.15, DefenseMDef: 1.9, DefenseSpeed: 0.1,
			VitalityHP: 10.5, VitalityMDef: 1.25, VitalitySpeed: 0.1,
			IntellectAtk: 2.0, IntellectSpeed: 0,
			AgilitySpeed: 0.7, AgilityEvasion: 1.0,
		}
	case RaceDemon:
		// 妖族物理杀伤与气血成长冠绝全服，力量加成高达 2.1，气血高达 11.0
		return RaceCoefficients{
			StrengthAttack: 2.1, StrengthSpeed: 0.1,
			DefensePDef: 3.0, DefenseMDef: 1.9, DefenseSpeed: 0.1,
			VitalityHP: 11.0, VitalityMDef: 1.1, VitalitySpeed: 0.1,
			IntellectAtk: 2.0, IntellectSpeed: 0,
			AgilitySpeed: 0.7, AgilityEvasion: 1.0,
		}
	case RaceSea:
		// 海族防御护甲最高，物理防御加成高达 3.3，法防加成 1.4
		return RaceCoefficients{
			StrengthAttack: 1.9, StrengthSpeed: 0.1,
			DefensePDef: 3.3, DefenseMDef: 1.9, DefenseSpeed: 0.1,
			VitalityHP: 10.5, VitalityMDef: 1.4, VitalitySpeed: 0.1,
			IntellectAtk: 1.9, IntellectSpeed: 0,
			AgilitySpeed: 0.7, AgilityEvasion: 1.0,
		}
	case RaceFeather:
		// 羽族法术攻击高达 2.1，出手迅捷，闪避率高
		return RaceCoefficients{
			StrengthAttack: 2.0, StrengthSpeed: 0.1,
			DefensePDef: 3.0, DefenseMDef: 1.9, DefenseSpeed: 0.1,
			VitalityHP: 10.0, VitalityMDef: 1.4, VitalitySpeed: 0.1,
			IntellectAtk: 2.1, IntellectSpeed: 0,
			AgilitySpeed: 0.7, AgilityEvasion: 1.0,
		}
	default:
		return RaceCoefficients{
			StrengthAttack: 2.0, StrengthSpeed: 0.1,
			DefensePDef: 3.0, DefenseMDef: 1.9, DefenseSpeed: 0.1,
			VitalityHP: 10.0, VitalityMDef: 1.25, VitalitySpeed: 0.1,
			IntellectAtk: 2.0, IntellectSpeed: 0,
			AgilitySpeed: 0.7, AgilityEvasion: 1.0,
		}
	}
}

// CombatStats 角色、随从与怪物的完整战斗攻防与元素属性
type CombatStats struct {
	MaxHP          int32 // 生命值上限
	MaxMP          int32 // 法力值上限
	MaxSP          int16 // 怒气值上限，标准固定为 150，用于释放愤怒特技与法宝绝技
	PhysAtk        int32 // 物理攻击力
	MagAtk         int32 // 法术攻击力
	PhysDef        int32 // 物理防御力
	MagDef         int32 // 法术防御力
	Speed          int16 // 出手速度，回合制按速度从高到低决定行动先后
	Hit            int16 // 命中几率
	Dodge          int16 // 闪避几率
	PhysCrit       int16 // 物理暴击几率，万分比单位（如 500 代表 5%）
	MagCrit        int16 // 法术暴击几率，万分比单位
	CritDamage     int16 // 暴击伤害倍率，万分比单位（基础值 15000 代表 150%）
	PhysCritResist int16 // 物理抗暴几率，万分比单位
	MagCritResist  int16 // 法术抗暴几率，万分比单位
	SealHit        int16 // 封印命中几率，万分比单位
	SealResist     int16 // 封印抗性几率，万分比单位
	HealPower      int16 // 治疗强度，提升治疗技能效果

	DamageBonus      int16 // 全系最终增伤比例，万分比单位
	PhysDamageBonus  int16 // 物理增伤比例，万分比单位
	MagDamageBonus   int16 // 法术增伤比例，万分比单位
	DamageReduce     int16 // 全系最终减伤比例，万分比单位
	PhysDamageReduce int16 // 物理伤害减免比例，万分比单位
	MagDamageReduce  int16 // 法术伤害减免比例，万分比单位
	PhysFlatDamage   int32 // 物理致伤固定附加伤害点数
	MagFlatDamage    int32 // 法术致伤固定附加伤害点数

	HPRegen int32 // 回合初气血自然回复量
	MPRegen int32 // 回合初法力自然回复量

	// 元素暴击几率（百分比单位）
	LightningCrit int8 // 雷暴几率
	WindCrit      int8 // 风暴几率
	FireCrit      int8 // 火暴几率
	WaterCrit     int8 // 水暴几率
	EarthCrit     int8 // 土暴几率

	// 元素攻击点数（附加固定属性伤害）
	LightningAtk int32 // 雷攻点数
	WindAtk      int32 // 风攻点数
	FireAtk      int32 // 火攻点数
	WaterAtk     int32 // 水攻点数
	EarthAtk     int32 // 土攻点数

	// 元素抗性减免（万分比单位）
	LightningResist int16 // 雷系抗性
	WindResist      int16 // 风系抗性
	FireResist      int16 // 火系抗性
	WaterResist     int16 // 水系抗性
	EarthResist     int16 // 土系抗性

	// 百分比上限加成
	MaxHPPercent int16 // 生命上限百分比加成，万分比单位（如 500 表示 +5%）
	MaxMPPercent int16 // 法力上限百分比加成，万分比单位

	// 回合制特色攻防机制
	CounterRate       int16 // 物理反击几率，万分比单位
	CounterDamageRate int16 // 物理反击伤害比例，万分比单位（基础值 10000 代表 100% 普攻伤害）
	ReflectRate       int16 // 受到攻击时的反震几率，万分比单位
	ReflectDamageRate int16 // 受到攻击时的反震伤害比例，万分比单位（基础值 5000 代表反震 50% 受击伤害）
	LifestealRate     int16 // 物理与法术吸血比例，万分比单位
	SPCostReduce      int16 // 特技怒气消耗降低比例，万分比单位（如愤怒特效 2000 表示降低 20%）
	GodBlessRate      int16 // 致命伤触发神佑复活几率，万分比单位
	PhysPenetrate     int16 // 物理穿透，忽视目标护甲比例，万分比单位
	MagPenetrate      int16 // 法术穿透，忽视目标法防比例，万分比单位
}

// Add 将外部属性累加至当前数值集合
func (s *CombatStats) Add(other CombatStats) {
	s.MaxHP += other.MaxHP
	s.MaxMP += other.MaxMP
	s.MaxSP += other.MaxSP
	s.PhysAtk += other.PhysAtk
	s.MagAtk += other.MagAtk
	s.PhysDef += other.PhysDef
	s.MagDef += other.MagDef
	s.Speed += other.Speed
	s.Hit += other.Hit
	s.Dodge += other.Dodge
	s.PhysCrit += other.PhysCrit
	s.MagCrit += other.MagCrit
	s.CritDamage += other.CritDamage
	s.PhysCritResist += other.PhysCritResist
	s.MagCritResist += other.MagCritResist
	s.SealHit += other.SealHit
	s.SealResist += other.SealResist
	s.HealPower += other.HealPower
	s.DamageBonus += other.DamageBonus
	s.PhysDamageBonus += other.PhysDamageBonus
	s.MagDamageBonus += other.MagDamageBonus
	s.DamageReduce += other.DamageReduce
	s.PhysDamageReduce += other.PhysDamageReduce
	s.MagDamageReduce += other.MagDamageReduce
	s.PhysFlatDamage += other.PhysFlatDamage
	s.MagFlatDamage += other.MagFlatDamage
	s.HPRegen += other.HPRegen
	s.MPRegen += other.MPRegen
	s.LightningCrit += other.LightningCrit
	s.WindCrit += other.WindCrit
	s.FireCrit += other.FireCrit
	s.WaterCrit += other.WaterCrit
	s.EarthCrit += other.EarthCrit
	s.LightningAtk += other.LightningAtk
	s.WindAtk += other.WindAtk
	s.FireAtk += other.FireAtk
	s.WaterAtk += other.WaterAtk
	s.EarthAtk += other.EarthAtk
	s.LightningResist += other.LightningResist
	s.WindResist += other.WindResist
	s.FireResist += other.FireResist
	s.WaterResist += other.WaterResist
	s.EarthResist += other.EarthResist
	s.MaxHPPercent += other.MaxHPPercent
	s.MaxMPPercent += other.MaxMPPercent
	s.CounterRate += other.CounterRate
	s.CounterDamageRate += other.CounterDamageRate
	s.ReflectRate += other.ReflectRate
	s.ReflectDamageRate += other.ReflectDamageRate
	s.LifestealRate += other.LifestealRate
	s.SPCostReduce += other.SPCostReduce
	s.GodBlessRate += other.GodBlessRate
	s.PhysPenetrate += other.PhysPenetrate
	s.MagPenetrate += other.MagPenetrate
}

// StatModifier 属性修饰器接口，任何为角色增加属性的子系统均需实现
type StatModifier interface {
	GetBonusStats() CombatStats
}

// StatPoints 五维基础加点属性
type StatPoints struct {
	Strength         int16 // 力量加点
	Defense          int16 // 防御加点
	Vitality         int16 // 体力加点
	Intellect        int16 // 智力加点
	Agility          int16 // 敏捷加点
	UnassignedPoints int16 // 未分配潜能点
}

// ToCombatStats 严格按照种族专属成长系数将五维点数折算为真实战斗攻防数值
func (p *StatPoints) ToCombatStats(raceCode int8, level int8) CombatStats {
	coeff := GetRaceCoefficients(raceCode)

	// 角色随等级成长自带的隐藏基础点数：基数 24 + 角色等级
	hiddenBase := int64(24 + int(level))

	totalStrength := hiddenBase + int64(p.Strength)
	totalDefense := hiddenBase + int64(p.Defense)
	totalVitality := hiddenBase + int64(p.Vitality)
	totalIntellect := hiddenBase + int64(p.Intellect)
	totalAgility := hiddenBase + int64(p.Agility)

	var s CombatStats
	s.MaxHP = int32(math.Round(float64(totalVitality) * coeff.VitalityHP))
	s.MaxMP = 80  // 角色法力基础上限
	s.MaxSP = 150 // 怒气上限固定 150

	s.PhysAtk = int32(math.Round(float64(totalStrength) * coeff.StrengthAttack))
	s.MagAtk = int32(math.Round(float64(totalIntellect) * coeff.IntellectAtk))
	s.PhysDef = int32(math.Round(float64(totalDefense) * coeff.DefensePDef))
	s.MagDef = int32(math.Round(float64(totalDefense)*coeff.DefenseMDef + float64(totalVitality)*coeff.VitalityMDef))

	// 出手速度由全维度加权合成（敏捷为主，力量、防御、体力微量加成）
	spd := float64(totalStrength)*coeff.StrengthSpeed +
		float64(totalDefense)*coeff.DefenseSpeed +
		float64(totalVitality)*coeff.VitalitySpeed +
		float64(totalIntellect)*coeff.IntellectSpeed +
		float64(totalAgility)*coeff.AgilitySpeed

	s.Speed = int16(math.Round(spd))
	s.Hit = 100 // 基础命中基准
	s.Dodge = int16(math.Round(float64(totalAgility) * coeff.AgilityEvasion))
	s.CritDamage = 15000        // 基础暴击倍率 150%
	s.CounterDamageRate = 10000 // 基础反击伤害倍率 100%
	s.ReflectDamageRate = 5000  // 基础反震伤害比例 50%
	return s
}

// DualBuild 角色双心法加点方案及装备附加点数管理
type DualBuild struct {
	BuildOne       StatPoints // 第一套基础加点方案，如全力任务流
	BuildTwo       StatPoints // 第二套基础加点方案，如血敏生存PK流
	ActiveSpec     int8       // 当前选中的方案编号：0 为方案一，1 为方案二
	SpecUnlocked   bool       // 双心法是否已解锁
	EquipmentBonus StatPoints // 装备与法宝附加的基础五维属性（用于加点面板绿字展示）
}

// GetBonusStats 依照当前激活的心法方案与种族折算战斗数值
func (db *DualBuild) GetBonusStats(raceCode int8, level int8) CombatStats {
	points := db.BuildOne
	if db.ActiveSpec == 1 {
		points = db.BuildTwo
	}
	combined := StatPoints{
		Strength:  points.Strength + db.EquipmentBonus.Strength,
		Defense:   points.Defense + db.EquipmentBonus.Defense,
		Vitality:  points.Vitality + db.EquipmentBonus.Vitality,
		Intellect: points.Intellect + db.EquipmentBonus.Intellect,
		Agility:   points.Agility + db.EquipmentBonus.Agility,
	}
	return combined.ToCombatStats(raceCode, level)
}

// EquipSlot 角色装备栏位定义，对应客户端装备格与协议槽位
type EquipSlot int8

const (
	EquipSlotNone     EquipSlot = 0  // 非装备或未装备
	EquipSlotHelmet   EquipSlot = 1  // 头盔类（头部，对应客户端槽位 1）
	EquipSlotShoulder EquipSlot = 2  // 肩甲类（护肩，对应客户端槽位 2）
	EquipSlotArmor    EquipSlot = 3  // 盔甲类（衣服，对应客户端槽位 3）
	EquipSlotBelt     EquipSlot = 4  // 腰带类（腰带，对应客户端槽位 4）
	EquipSlotPants    EquipSlot = 5  // 裤子类（护腿，对应客户端槽位 5）
	EquipSlotNecklace EquipSlot = 6  // 项链类（项链，对应客户端槽位 6）
	EquipSlotCloak    EquipSlot = 7  // 披风类（披风，对应客户端槽位 7）
	EquipSlotBracer   EquipSlot = 8  // 护腕类（护腕，对应客户端槽位 8）
	EquipSlotGloves   EquipSlot = 9  // 手套类（手套，对应客户端槽位 9）
	EquipSlotShoes    EquipSlot = 10 // 靴子类（鞋子，对应客户端槽位 10）
	EquipSlotRingLeft EquipSlot = 11 // 戒指类（戒指，对应客户端槽位 11）
	EquipSlotRingRgt  EquipSlot = 12 // 饰品类（耳环/玉佩，对应客户端槽位 12）
	EquipSlotWeapon   EquipSlot = 13 // 武器类（主手武器，对应客户端槽位 13）
	EquipSlotTalisman EquipSlot = 15 // 法宝/仙衣类（法宝，对应客户端槽位 15）
	EquipSlotArtifact EquipSlot = 15 // 法宝/神器兼容别名（对应客户端槽位 15）
	EquipSlotWing     EquipSlot = 17 // 翅膀类（羽翼，对应客户端槽位 17）
)

// ItemType 物品大类定义
type ItemType int8

const (
	ItemTypeGeneral    ItemType = 0 // 杂物材料
	ItemTypeEquip      ItemType = 1 // 武器防具
	ItemTypeConsumable ItemType = 2 // 气血法力药品
	ItemTypeEssence    ItemType = 3 // 魔精
	ItemTypeSoul       ItemType = 4 // 武魂碎片
)

// InlaidGem 装备镶嵌的宝石或魔精实体
type InlaidGem struct {
	SlotIndex int8        // 镶嵌孔位下标
	GemID     int32       // 宝石道具模板编号
	Name      string      // 宝石名称，例如火红晶、太阳石、舍利子、光芒石
	Level     int8        // 宝石段数或等级
	Bonus     CombatStats // 宝石提供的数值攻防加成
}

// Item 物品实体数据
type Item struct {
	InstanceID     int64          // 全局唯一流水号
	TemplateID     int32          // 策划配置模板编号
	Name           string         // 物品名称
	Type           ItemType       // 物品大类
	Slot           EquipSlot      // 若为装备，对应的装备栏位
	RequiredLevel  int16          // 穿戴需求等级
	RequiredSect   int8           // 门派限制，0 为通用
	RequiredGender int8           // 穿戴性别限制：0为通用，1为男性，2为女性
	Quality        int8           // 装备品质：1凡品，2良品，3上品，4精品，5仙品
	Score          int32          // 装备综合战力评分
	Count          int32          // 堆叠数量
	MaxStack       int32          // 堆叠上限
	IsBind         bool           // 是否绑定
	Durability     int16          // 当前耐久度
	MaxDurability  int16          // 耐久度上限
	EnhanceLevel   int16                      // 强化等级，强化提升基础攻防
	IsIdentified   bool                       // 装备是否已完成资质鉴定
	Qualifications []config.QualificationEntry // 鉴定生成的各属性百分比资质词条
	BonusPoints    StatPoints     // 装备附带的基础五维属性加成（力量、防御、体力、智力、敏捷）
	Stats          CombatStats    // 附加攻防数值
	SocketCount    int8           // 已开启的装备凹槽数量（0 至 6）
	InlaidGems     []InlaidGem    // 装备镶嵌的宝石或魔精列表
	AppraisalStats CombatStats    // 鉴定或洗炼生成的附加战斗攻防词条
	AppraisalBonus StatPoints     // 鉴定或洗炼生成的附加五维属性（力量、敏捷等绿字）
	SpecialSkills  []int32        // 附带特技编号列表（消耗怒气施放）
	SpecialEffects []int32        // 附带特效编号列表（如神佑、愤怒、简易、必杀）
	CreatorName    string         // 打造签名者角色名
	Ext            map[string]any // 扩展字典（孔位开孔数、洗炼历史等）
}

func normalizeLegacyWingTemplateID(templateID int32) (int32, int8, bool) {
	if templateID < 1900000000 || templateID > 1999999999 {
		return templateID, 0, false
	}
	prefix := templateID / 100000
	qDigit := (templateID / 10000) % 10
	tail := templateID % 10000
	if qDigit < 5 || qDigit > 9 || (tail != 3300 && tail != 3301 && tail != 3302) {
		return templateID, 0, false
	}
	inferredQuality := int8(qDigit - 4)
	switch prefix {
	case 19000:
		return 1903950000 + tail, inferredQuality, true
	case 19080:
		return 1907950000 + tail, inferredQuality, true
	default:
		return templateID, 0, false
	}
}

func (item *Item) applyComputedBaseStats(tpl *config.EquipmentTemplate, quality int8) {
	if item == nil || tpl == nil {
		return
	}
	computed := tpl.ComputeStats(quality, 0)
	item.Stats.PhysAtk = computed.PhysAtk
	item.Stats.MagAtk = computed.MagAtk
	item.Stats.PhysDef = computed.PhysDef
	item.Stats.MagDef = computed.MagDef
	item.Stats.MaxHP = computed.MaxHP
	item.Stats.MaxMP = computed.MaxMP
	item.Stats.Speed = int16(computed.Speed)
	item.Stats.Hit = int16(computed.Hit)
	item.Stats.Dodge = int16(computed.Dodge)
	item.Stats.PhysCrit = int16(computed.Crit) * 100
}

// SyncMetaFromTemplate 从配置模板同步装备的槽位、需求等级、门派与默认品质等静态元信息
func (item *Item) SyncMetaFromTemplate() {
	if item == nil || item.TemplateID <= 0 {
		return
	}
	migrated := false
	if nextID, inferredQ, ok := normalizeLegacyWingTemplateID(item.TemplateID); ok {
		item.TemplateID = nextID
		if item.Quality <= 0 && inferredQ > 0 {
			item.Quality = inferredQ
		}
		migrated = true
	}
	tpl, ok := config.GetEquipmentTemplate(item.TemplateID)
	if (!ok || tpl == nil) && item.Name != "" && item.Slot != EquipSlotNone {
		if matched, found := config.FindEquipmentTemplateByMeta(item.Name, int8(item.Slot), item.RequiredLevel); found && matched != nil {
			item.TemplateID = matched.TemplateID
			tpl = matched
			ok = true
			migrated = true
		}
	}
	if !ok || tpl == nil {
		return
	}
	if tpl.Name != "" && (item.Name == "" || migrated) {
		item.Name = tpl.Name
	}
	if tpl.Slot > 0 {
		item.Slot = EquipSlot(tpl.Slot)
	}
	if tpl.RequiredLevel > 0 {
		item.RequiredLevel = tpl.RequiredLevel
	}
	if tpl.RequiredSect != "" {
		item.RequiredSect = config.ParseSectCode(tpl.RequiredSect)
	}
	if item.Quality <= 0 {
		item.Quality = config.ParseQualityTier(tpl.Quality)
	}
	if tpl.MaxDurability > 0 && (item.MaxDurability <= 0 || migrated) {
		item.MaxDurability = tpl.MaxDurability
		if item.Durability <= 0 || item.Durability > tpl.MaxDurability {
			item.Durability = tpl.MaxDurability
		}
	}
	item.applyComputedBaseStats(tpl, item.Quality)
}

// CanAppraise 判断当前物品是否允许执行资质鉴定（羽翼及非装备均不可鉴定）
func (item *Item) CanAppraise() bool {
	if item == nil {
		return false
	}
	if item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return false
	}
	if item.Slot == EquipSlotWing {
		return false
	}
	if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil {
		return tpl.CanAppraise()
	}
	return true
}

// GetTotalStats 综合计算装备的基础属性、品质与强化增幅、资质百分比、宝石镶嵌以及鉴定附加属性
func (item *Item) GetTotalStats() CombatStats {
	if item == nil {
		return CombatStats{}
	}

	var total CombatStats
	if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil {
		computed := tpl.ComputeStats(item.Quality, item.EnhanceLevel)
		total = CombatStats{
			PhysAtk:  computed.PhysAtk,
			MagAtk:   computed.MagAtk,
			PhysDef:  computed.PhysDef,
			MagDef:   computed.MagDef,
			MaxHP:    computed.MaxHP,
			MaxMP:    computed.MaxMP,
			Speed:    int16(computed.Speed),
			Hit:      int16(computed.Hit),
			Dodge:    int16(computed.Dodge),
			PhysCrit: int16(computed.Crit) * 100,
		}
	} else {
		total = item.Stats
		if item.EnhanceLevel > 0 {
			rate := float64(item.EnhanceLevel) * (config.DefaultUpgradePctPerLevel / 100.0)
			total.PhysAtk += int32(math.Round(float64(item.Stats.PhysAtk) * rate))
			total.MagAtk += int32(math.Round(float64(item.Stats.MagAtk) * rate))
			total.PhysDef += int32(math.Round(float64(item.Stats.PhysDef) * rate))
			total.MagDef += int32(math.Round(float64(item.Stats.MagDef) * rate))
			total.MaxHP += int32(math.Round(float64(item.Stats.MaxHP) * rate))
			total.MaxMP += int32(math.Round(float64(item.Stats.MaxMP) * rate))
			total.Hit += int16(math.Round(float64(item.Stats.Hit) * rate))
		}
	}

	if item.CanAppraise() && item.IsIdentified && len(item.Qualifications) > 0 {
		applyQualBonus := func(base int32, pct int16) int32 {
			if base <= 0 || pct <= 0 {
				return base
			}
			bonus := int32(math.Round(float64(base) * float64(pct) / 100.0))
			if bonus < 1 {
				bonus = 1
			}
			return base + bonus
		}
		for _, q := range item.Qualifications {
			switch q.StatKey {
			case "phys_atk":
				total.PhysAtk = applyQualBonus(total.PhysAtk, q.Percent)
			case "mag_atk":
				total.MagAtk = applyQualBonus(total.MagAtk, q.Percent)
			case "phys_def":
				total.PhysDef = applyQualBonus(total.PhysDef, q.Percent)
			case "mag_def":
				total.MagDef = applyQualBonus(total.MagDef, q.Percent)
			case "max_hp":
				total.MaxHP = applyQualBonus(total.MaxHP, q.Percent)
			case "max_mp":
				total.MaxMP = applyQualBonus(total.MaxMP, q.Percent)
			case "speed":
				total.Speed = int16(applyQualBonus(int32(total.Speed), q.Percent))
			case "hit":
				total.Hit = int16(applyQualBonus(int32(total.Hit), q.Percent))
			case "dodge":
				total.Dodge = int16(applyQualBonus(int32(total.Dodge), q.Percent))
			case "crit":
				total.PhysCrit = int16(applyQualBonus(int32(total.PhysCrit), q.Percent))
			}
		}
	}

	// 宝石与魔精镶嵌属性累加
	for _, gem := range item.InlaidGems {
		total.Add(gem.Bonus)
	}

	// 鉴定附加攻防属性词条累加
	total.Add(item.AppraisalStats)

	return total
}

// CalculateScore 计算装备综合战力评分
func (item *Item) CalculateScore() int32 {
	if item == nil {
		return 0
	}
	stats := item.GetTotalStats()
	score := stats.PhysAtk*2 + stats.MagAtk*2 + stats.PhysDef*2 + stats.MagDef*2 + stats.MaxHP/5 + int32(stats.Speed)*3
	if item.Quality > 0 {
		score = int32(float64(score) * (1.0 + float64(item.Quality)*0.1))
	}
	if item.EnhanceLevel > 0 {
		score += int32(item.EnhanceLevel) * 50
	}
	item.Score = score
	return score
}

// GetTotalBonusPoints 获取装备基础与鉴定附加的完整五维点数
func (item *Item) GetTotalBonusPoints() StatPoints {
	if item == nil {
		return StatPoints{}
	}
	return StatPoints{
		Strength:  item.BonusPoints.Strength + item.AppraisalBonus.Strength,
		Defense:   item.BonusPoints.Defense + item.AppraisalBonus.Defense,
		Vitality:  item.BonusPoints.Vitality + item.AppraisalBonus.Vitality,
		Intellect: item.BonusPoints.Intellect + item.AppraisalBonus.Intellect,
		Agility:   item.BonusPoints.Agility + item.AppraisalBonus.Agility,
	}
}

// Inventory 通用容器，用于随身背包、仓库、已穿装备与魔精槽
type Inventory struct {
	Name     string          // 容器名称
	Capacity int16           // 最大格子数
	Slots    map[int16]*Item // 格子索引与物品的映射
	mu       sync.RWMutex    // 容器操作互斥锁
}

func NewInventory(name string, capacity int16) *Inventory {
	return &Inventory{
		Name:     name,
		Capacity: capacity,
		Slots:    make(map[int16]*Item),
	}
}

func (inv *Inventory) Expand(extra int16) {
	inv.mu.Lock()
	defer inv.mu.Unlock()
	inv.Capacity += extra
}

func (inv *Inventory) GetBonusStats() CombatStats {
	inv.mu.RLock()
	defer inv.mu.RUnlock()

	var total CombatStats
	for _, item := range inv.Slots {
		if item != nil {
			total.Add(item.GetTotalStats())
		}
	}
	return total
}

// GetSlotItem 线程安全地返回指定装备栏位当前穿戴的物品指针
func (inv *Inventory) GetSlotItem(slot EquipSlot) *Item {
	if inv == nil {
		return nil
	}
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	return inv.Slots[int16(slot)]
}

// GetBonusPoints 计算并汇总当前容器中所有装备附带的五维加点点数
func (inv *Inventory) GetBonusPoints() StatPoints {
	inv.mu.RLock()
	defer inv.mu.RUnlock()

	var total StatPoints
	for _, item := range inv.Slots {
		if item != nil {
			pts := item.GetTotalBonusPoints()
			total.Strength += pts.Strength
			total.Defense += pts.Defense
			total.Vitality += pts.Vitality
			total.Intellect += pts.Intellect
			total.Agility += pts.Agility
		}
	}
	return total
}

// MartialSoul 武魂系统，维护十三星宿等级、当前套装档位与附体属性
type MartialSoul struct {
	SoulID    int32          // 武魂编号
	Name      string         // 武魂名称
	Stage     int16          // 当前武魂套装档位
	Star      int16          // 最高武魂槽位等级
	SlotStars []int16        // 十三件武魂槽位当前等级
	Bonus     CombatStats    // 附体属性
	Skills    []int32        // 觉醒招式
	ExtFields map[string]any // 扩展参数
}

// GetBonusStats 返回武魂系统当前缓存的装备部位百分比属性加成
func (ms *MartialSoul) GetBonusStats() CombatStats {
	if ms == nil {
		return CombatStats{}
	}
	return ms.Bonus
}

// EnsureMartialSoul 确保角色持有完整十三星宿槽位的武魂数据结构
func (p *Player) EnsureMartialSoul() *MartialSoul {
	if p == nil {
		return nil
	}
	if p.Soul == nil {
		p.Soul = &MartialSoul{
			SoulID: 1,
			Name:   "天梁",
		}
	}
	if len(p.Soul.SlotStars) < WuhunSlotCount {
		padded := make([]int16, WuhunSlotCount)
		copy(padded, p.Soul.SlotStars)
		p.Soul.SlotStars = padded
	} else if len(p.Soul.SlotStars) > WuhunSlotCount {
		p.Soul.SlotStars = p.Soul.SlotStars[:WuhunSlotCount]
	}
	p.SyncMartialSoulSummary()
	return p.Soul
}

// SyncMartialSoulSummary 根据十三槽位等级同步武魂名称、套装档位与附体装备百分比加成
func (p *Player) SyncMartialSoulSummary() {
	if p == nil || p.Soul == nil {
		return
	}
	ms := p.Soul
	var maxLevel int16
	var maxSlot int
	for idx, lvl := range ms.SlotStars {
		if lvl < 0 {
			ms.SlotStars[idx] = 0
			lvl = 0
		} else if lvl > WuhunMaxLevel {
			ms.SlotStars[idx] = WuhunMaxLevel
			lvl = WuhunMaxLevel
		}
		if lvl > maxLevel {
			maxLevel = lvl
			maxSlot = idx
		}
	}
	ms.Stage = WuhunSetTier(ms.SlotStars)
	ms.Star = maxLevel
	if maxSlot >= 0 && maxSlot < len(WuhunSlotDefs) {
		ms.Name = WuhunSlotDefs[maxSlot].StarName
	}
	ms.Bonus = ComputeWuhunEquipmentBonus(p.Equipment, ms.SlotStars)
}

// Wing 羽翼翅膀系统，对应协议 1603 的三层羽翼模型外观与绝技
type Wing struct {
	WingID       int32       // 羽翼编号
	Name         string      // 羽翼名称
	Level        int16       // 羽翼阶级
	SpriteID     int32       // 外观模型编号
	StatBonus    CombatStats // 翅膀属性
	Skills       []int32     // 羽翼特技
	MirrorPartID int8        // 镜像羽层编号
	AccentPartID int8        // 装饰流光层编号
}

func (w *Wing) GetBonusStats() CombatStats {
	if w == nil {
		return CombatStats{}
	}
	return w.StatBonus
}

// Mount 坐骑系统
type Mount struct {
	MountID   int32       // 坐骑编号
	Name      string      // 坐骑名称
	SpriteID  int32       // 坐骑模型资源号
	IsRiding  bool        // 是否处于骑乘状态
	StatBonus CombatStats // 骑乘提供的属性加成
}

func (m *Mount) GetBonusStats() CombatStats {
	if m != nil && m.IsRiding {
		return m.StatBonus
	}
	return CombatStats{}
}

// CultivationLevel 角色与宠物的四项核心修炼等级
type CultivationLevel struct {
	AttackLevel  int8 // 攻法修炼等级，按百分比提升造成的物理与法术伤害
	DefenseLevel int8 // 物防修炼等级，按百分比减免受到的物理伤害
	MagDefLevel  int8 // 法防修炼等级，按百分比减免受到的法术伤害
	SealResLevel int8 // 抗封修炼等级，按万分比提升抵御封印咒法的概率
}

// GetBonusStats 计算修炼等级对角色战斗攻防与伤害比例的加成
func (c CultivationLevel) GetBonusStats() CombatStats {
	var s CombatStats

	// 攻法修炼：每级提升 2% 伤害加成（200 万分比），并提升 5 点物理与法术攻击力以及暴击率
	if c.AttackLevel > 0 {
		lvl := int16(c.AttackLevel)
		s.DamageBonus += lvl * 200
		s.PhysAtk += int32(lvl) * 5
		s.MagAtk += int32(lvl) * 5
		s.PhysCrit += lvl * 20
		s.MagCrit += lvl * 20
	}

	// 物防修炼：每级提升 2% 物理减伤比例，并提升 5 点物理防御力与抗暴率
	if c.DefenseLevel > 0 {
		lvl := int16(c.DefenseLevel)
		s.PhysDamageReduce += lvl * 200
		s.PhysDef += int32(lvl) * 5
		s.PhysCritResist += lvl * 20
	}

	// 法防修炼：每级提升 2% 法术减伤比例，并提升 5 点法术防御力与法术抗暴
	if c.MagDefLevel > 0 {
		lvl := int16(c.MagDefLevel)
		s.MagDamageReduce += lvl * 200
		s.MagDef += int32(lvl) * 5
		s.MagCritResist += lvl * 20
	}

	// 抗封修炼：每级提升 2% 封印抗性几率
	if c.SealResLevel > 0 {
		s.SealResist += int16(c.SealResLevel) * 200
	}

	return s
}

// 辅助生活技能编号常量定义
const (
	LifeSkillFitness    int32 = 101 // 强身术：按百分比提升气血上限
	LifeSkillMeditation int32 = 102 // 冥想术：提升法力上限点数
	LifeSkillAlchemy    int32 = 103 // 炼药术：提高炼制高品质药品的成功率
	LifeSkillCooking    int32 = 104 // 烹饪术：提高烹制珍馐美馔的品质
	LifeSkillForging    int32 = 105 // 打造术：制造高品质武器
	LifeSkillTailoring  int32 = 106 // 裁缝术：制造高品质铠甲护具
	LifeSkillBreathing  int32 = 107 // 调息术：每回合初气血自然回复
	LifeSkillFocus      int32 = 108 // 凝神术：每回合初法力自然回复
)

// TitleDefinition 称号属性与配置定义
type TitleDefinition struct {
	TitleID     int32       // 称号全局唯一编号
	Name        string      // 称号名称
	Bonus       CombatStats // 佩戴称号时提供的属性加成
	Description string      // 称号获取说明或来历
}

// Wealth 角色经济系统、生产精力与声望数值
type Wealth struct {
	SilverCoins       int64 // 银两，日常可交易流通货币
	ReserveCoins      int64 // 储备金，专用绑定消费货币，仅能用于招式精进与突破
	ImmortalCrystals  int32 // 仙晶，充值元宝
	TongBao           int32 // 通宝（通宝禄），可用于猎魔等消费
	RechargePoints    int32 // 充值累计积分
	Cultivation       int32 // 修为点数，用于提升门派技能等级
	Aura              int32 // 灵气点数，可通过灵气石补充
	Stamina           int16 // 当前体力，用于烹饪做菜、炼药、打造装备
	MaxStamina        int16 // 最大体力
	VitalityEnergy    int16 // 当前活力，用于帮派打工与辅助技艺
	MaxVitalityEnergy int16 // 最大活力
	SectContribution  int32 // 门派师门贡献度
	GuildContribution int32 // 帮派贡献度，用于升级帮派修炼与学习生活辅助技能
	Popularity        int32 // 人气功德值
	ChivalryPoints    int32 // 侠义值，协助低等级玩家通关剧情或降妖获得
	ArenaPoints       int32 // 比武与论剑荣誉积分
}

// LearnedSkill 已习得技能
type LearnedSkill struct {
	SkillID     int32       // 技能编号
	Name        string      // 技能名称
	Level       int16       // 技能当前等级
	Proficiency int32       // 技能熟练度
	CostType    int8        // 消耗类型：0为法力(MP)，1为生命(HP)，2为怒气(SP)
	CostValue   int32       // 技能施放消耗数值
	AutoCast    bool        // 自动战斗中是否设为默认施放
	BonusStats  CombatStats // 随招式等级成长的常驻攻防与暴击属性
}

type SkillBook struct {
	Skills        map[int32]*LearnedSkill
	DefaultAction int32 // 挂机默认招式编号，0 代表普通攻击
}

// QuestStatus 任务流转状态
type QuestStatus int8

const (
	QuestStatusAvailable QuestStatus = 0 // 达到条件可接取
	QuestStatusAccepted  QuestStatus = 1 // 任务进行中
	QuestStatusReady     QuestStatus = 2 // 目标已达成，等待交付
	QuestStatusCompleted QuestStatus = 3 // 已领奖完成
)

type PlayerQuest struct {
	QuestID  string
	Name     string
	Status   QuestStatus
	Progress map[string]int32
}

// AutoHealConfig 挂机自愈配置
type AutoHealConfig struct {
	Enabled     bool // 是否开启自动吃药
	HPThreshold int8 // 气血百分比警戒线
	MPThreshold int8 // 法力百分比警戒线
}

// ClientGameConfig 客户端基础设置偏好
type ClientGameConfig struct {
	EnableMusic      bool // 是否开启背景音乐
	EnableSFX        bool // 是否开启游戏音效
	ReceiveWorldChat bool // 是否接收世界频道聊天
}

// PKSystem PK 模式与红名机制
type PKSystem struct {
	Mode    int8  // 对战模式：0和平，1善恶组队，2自由混战
	PKValue int16 // 罪恶红名值，击杀白名玩家会增加
}

// TeamInfo 组队与大地图跑图跟随
type TeamInfo struct {
	TeamID      int64 // 队伍编号
	IsLeader    bool  // 是否队长
	LeaderID    int32 // 队长角色编号
	FormationID int16 // 阵法编号
	IsFollowing bool  // 大地图是否跟随队长
}

// SocialInfo 角色社交网络与宗族背景
type SocialInfo struct {
	Spouse       string  // 配偶姓名
	GuildID      int64   // 帮派编号
	GuildName    string  // 帮派名称
	FamilyName   string  // 家族名称
	PreviousName string  // 曾用名记录
	Friends      []int32 // 好友列表
	Blacklist    []int32 // 黑名单
}

// BattleState 战斗状态机
type BattleState int8

const (
	StateNone            BattleState = 0 // 大地图自由漫游
	StateWaitingCommand  BattleState = 1 // 等待玩家下达回合指令
	StateExecutingAction BattleState = 2 // 双方按出手速度结算动作与伤害
	StateRoundEnd        BattleState = 3 // 回合结算与状态衰减
	StateBattleEnded     BattleState = 4 // 战斗结束退出
)

// CombatBuff 战场持续增益、减益与控制状态
type CombatBuff struct {
	BuffID     int32   // 状态效果编号
	Name       string  // 状态名称（如：定身、剧毒、金刚护体）
	Duration   int8    // 剩余持续回合数
	EffectType int8    // 效果分类：0控场封印, 1属性增减, 2持续掉血, 3持续回血, 4护盾减伤
	Value      int32   // 固定数值加成或每回合结算量
	Rate       float64 // 百分比加成比例
}

// CombatUnit 通用战场参战单位，玩家、怪物与宠物全复用
type CombatUnit struct {
	UnitID            int32        // 战场临时站位编号（1至10）
	EntityID          int32        // 映射的大地图实体编号（Player 的 CharID 或 Pet 的 PetID）
	EntityType        int8         // 实体类型：0为玩家，1为宠物，2为怪物
	Name              string       // 单位名称
	Level             int8         // 等级
	IsEnemy           bool         // 是否属于敌方阵营
	Position          int16        // 战场阵位编号：我方 1-5 角色、6-10 宠物，敌方 1-10
	HP                int32        // 当前生命值
	MP                int32        // 当前法力值
	SP                int16        // 当前怒气值
	Stats             CombatStats  // 战斗属性面板（上限与攻防抗性）
	IsAlive           bool         // 是否存活
	IsDefending       bool         // 本回合是否处于主动防御姿态（伤害减半）
	CanCastSkill      bool         // 是否能够施放法术（为 false 表示受法术封印/定身）
	CanPhysicalAttack bool         // 是否能够进行物理普攻（为 false 表示受物理封印/错骨）
	CanUseItem        bool         // 是否能够使用战斗道具（为 false 表示受禁药影响）
	IsConfused        bool         // 是否处于混乱状态（随机攻击在场存活单位）
	GhostCountdown    int8         // 鬼魂倒地等待复活的回合数，0 为未倒地或非鬼魂
	Buffs             []CombatBuff // 身上当前生效的持续状态列表
	SkillIDs          []int32      // 可用招式列表
}

// Player 游戏角色核心实体
type Player struct {
	mu sync.RWMutex `json:"-"` // 角色整体数据并发读写锁

	// 网络与账号
	Conn           net.Conn   `json:"-"` // 底层 TCP 网络连接
	AccountID      int64      // 所属账号唯一编号
	SlotIndex      int8       // 选角栏位下标（0、1、2）
	Username       string     // 账号登录名
	AuthToken      string     // 会话鉴权令牌
	AccountStatus  int8       // 账号状态：0正常，1禁言，2封禁
	VipLevel       int8       // 账号 VIP 特权等级
	IsSafetyLocked bool       // 是否处于二级密码安全锁保护状态
	CreateTime     int64      // 角色创建时间戳（毫秒）
	LastLoginTime  int64      // 上次登入时间戳（毫秒）
	LastSaveTime   int64      // 上次存档时间戳（毫秒）
	Revision       int64      // 存档数据版本号（用于乐观锁防脏写）
	ConnLock       sync.Mutex `json:"-"` // Socket 发包互斥锁

	// 外观与身份
	CharID         int32           // 角色流水编号
	Name           string          // 角色姓名
	SectID         int16           // 门派与种族复合编号，十位代表门派，个位代表种族
	SectCode       int8            // 门派编号（1至8）
	RaceCode       int8            // 种族编号（1人族 2妖族 3海族 4羽族）
	Gender         int8            // 性别：0为女性，1为男性
	SpriteID       int32           // 角色模型资源编号
	AvatarID       int32           // 头像编号
	HairID         int32           // 发型装饰编号
	Title          string          // 头顶称号显示名称
	TitleID        int32           // 当前佩戴称号编号
	TitleBonus     CombatStats     // 当前佩戴称号附带的属性加成
	UnlockedTitles map[int32]int64 // 已解锁称号编号与获得时间戳
	RealmBadge     int8            // 实力徽章等级（对应客户端 5961515.png 0「民」至 13「天」）
	Reincarnation  int8            // 转生阶数

	// 当前即时生存状态
	HP int32 // 当前生命值
	MP int32 // 当前法力值
	SP int16 // 当前怒气值

	// 缓存战斗总属性
	TotalStats CombatStats // 当前角色全套计算后的完整战斗属性缓存

	// 等级历程
	Level        int8  // 当前等级
	Exp          int64 // 当前经验值
	NextLevelExp int64 // 升下一级所需经验

	// 空间坐标
	MapID        int32 // 所在场景编号
	X            int16 // 坐标 X
	Y            int16 // 坐标 Y
	Direction    int16 // 朝向
	MountVisible bool  // 坐骑是否在大地图显示外显

	// 裸装属性与五维方案
	Build DualBuild // 双心法五维加点方案

	// 容器系统
	Bag                 *Inventory // 随身背包
	Equipment           *Inventory // 已穿装备栏
	Storage             *Inventory // 随身仓库
	EssenceSlot         *Inventory // 魔精槽位
	BagExpandCount      int8       // 随身背包已扩容次数（0 至 3，每次增加 9 格）
	MaterialExpandCount int8       // 材料背包已扩容次数（0 至 5，每次增加 9 格）

	// 伴随与外显
	Mounts       []*Mount     // 坐骑列表
	CurrentMount *Mount       // 当前坐骑
	Soul         *MartialSoul // 觉醒武魂
	Mohun        *MohunSystem // 魔魂系统
	Wing         *Wing        // 羽翼翅膀

	// 财富与日常模块
	Wealth          Wealth                  // 银两储备与精力
	Skills          SkillBook               // 技能招式书
	LifeSkills      map[int32]int16         // 辅助生活技能等级（强身、冥想、炼药等）
	Cultivations    CultivationLevel        // 角色攻防与抗性修炼等级
	PetCultivations CultivationLevel        // 宠物攻防与抗性修炼等级
	Quests          map[string]*PlayerQuest // 任务状态记录表
	AutoHeal        AutoHealConfig          // 挂机自动吃药
	AutoBattle      bool                    // 是否开启挂机自动战斗
	Config          ClientGameConfig        // 客户端系统偏好设置
	PK              PKSystem                // PK 模式与红名
	Team            TeamInfo                // 组队与跟随
	Social          SocialInfo              // 社交与帮派

	// 战斗状态机
	State BattleState `json:"-"`

	// 扩展组件
	Modifiers  []StatModifier `json:"-"` // 属性加成修饰器集合
	Components map[string]any // 万能组件池
	ExtData    map[string]any // 临时扩展数据
}

// ExperienceRequiredForLevel 计算角色升到下一级所需的标准经验值
func ExperienceRequiredForLevel(level int) int64 {
	if level < 1 || level >= 125 {
		return 0
	}
	return int64(100 * level * level)
}

// NewPlayer 初始化 1 级新角色
func NewPlayer(conn net.Conn, accountID int64, slotIndex int8, charID int32, name string, sectID int16, gender int8, spriteID int32) *Player {
	sectCode := int8(sectID / 10)
	raceCode := int8(sectID % 10)

	now := time.Now()
	p := &Player{
		Conn:          conn,
		AccountID:     accountID,
		SlotIndex:     slotIndex,
		Revision:      1,
		CharID:        charID,
		Name:          name,
		AccountStatus: 0,
		CreateTime:    now.UnixMilli(),
		SectID:        sectID,
		SectCode:      sectCode,
		RaceCode:      raceCode,
		Gender:        gender,
		SpriteID:      spriteID,
		HairID:        spriteID,
		AvatarID:      int32(ResolvePlayerAvatarID(spriteID, raceCode, gender)),
		Title:         "新秀",
		TitleID:       1001,
		TitleBonus:    CombatStats{MaxHP: 50},
		UnlockedTitles: map[int32]int64{
			1001: now.Unix(),
		},
		Level:        1,
		Exp:          0,
		NextLevelExp: ExperienceRequiredForLevel(1),
		MapID:        2,
		X:            41,
		Y:            40,
		Direction:    2,
		MountVisible: true,

		Build: DualBuild{
			BuildOne: StatPoints{
				Strength:         0,
				Defense:          0,
				Vitality:         0,
				Intellect:        0,
				Agility:          0,
				UnassignedPoints: 5,
			},
			SpecUnlocked: false,
		},

		Bag:         NewInventory("随身背包", DefaultBagCapacity),
		Equipment:   NewInventory("已穿装备", 16),
		Storage:     NewInventory("随身仓库", 60),
		EssenceSlot: NewInventory("魔精镶嵌槽", 8),

		Mounts: make([]*Mount, 0),

		Wealth: Wealth{
			SilverCoins:       1000,
			ReserveCoins:      5000,
			ImmortalCrystals:  0,
			RechargePoints:    0,
			Cultivation:       0,
			Stamina:           100,
			MaxStamina:        100,
			VitalityEnergy:    100,
			MaxVitalityEnergy: 100,
			SectContribution:  0,
			GuildContribution: 0,
			Popularity:        100,
			ChivalryPoints:    0,
			ArenaPoints:       0,
		},

		Skills: SkillBook{
			Skills: make(map[int32]*LearnedSkill),
		},
		LifeSkills: make(map[int32]int16),
		Quests:     make(map[string]*PlayerQuest),

		AutoHeal: AutoHealConfig{
			Enabled:     true,
			HPThreshold: 30,
			MPThreshold: 20,
		},
		AutoBattle: false,
		Config: ClientGameConfig{
			EnableMusic:      true,
			EnableSFX:        true,
			ReceiveWorldChat: true,
		},
		PK: PKSystem{
			Mode:    0,
			PKValue: 0,
		},
		Social: SocialInfo{
			Friends:   make([]int32, 0),
			Blacklist: make([]int32, 0),
		},

		Components: make(map[string]any),
		ExtData:    make(map[string]any),
	}

	p.RegisterModifier(p.Equipment)
	p.RegisterModifier(p.EssenceSlot)

	// 计算全量属性并初始化即时生存指标
	p.RecalculateStats()
	p.HP = p.TotalStats.MaxHP
	p.MP = p.TotalStats.MaxMP
	p.SP = 0

	return p
}

// AllocatePoints 对应天问协议 1128 加点请求：校验并向指定心法方案分配潜能点
func (p *Player) AllocatePoints(spec int8, str, def, vit, intel, agi int16) error {
	totalCost := str + def + vit + intel + agi
	if totalCost <= 0 {
		return errors.New("分配点数必须大于零")
	}

	if spec == 1 && !p.Build.SpecUnlocked {
		return errors.New("第二套心法方案尚未解锁")
	}

	targetBuild := &p.Build.BuildOne
	if spec == 1 {
		targetBuild = &p.Build.BuildTwo
	}

	if targetBuild.UnassignedPoints < totalCost {
		return fmt.Errorf("潜能点不足，当前剩余: %d，请求分配: %d", targetBuild.UnassignedPoints, totalCost)
	}

	targetBuild.UnassignedPoints -= totalCost
	targetBuild.Strength += str
	targetBuild.Defense += def
	targetBuild.Vitality += vit
	targetBuild.Intellect += intel
	targetBuild.Agility += agi

	p.RecalculateStats()
	return nil
}

// LevelUp 角色升级处理：提升等级、发放潜能点、重算经验阈值并刷新气血法力
func (p *Player) LevelUp() {
	if p.Level >= 125 {
		return
	}
	p.Level++
	p.Build.BuildOne.UnassignedPoints += 5
	if p.Build.SpecUnlocked {
		p.Build.BuildTwo.UnassignedPoints += 5
	}
	p.NextLevelExp = ExperienceRequiredForLevel(int(p.Level))

	p.RecalculateStats()
	p.HP = p.TotalStats.MaxHP
	p.MP = p.TotalStats.MaxMP

	log.Printf("[Player] 角色 %s 升级至 %d 级，获得 5 点自由潜能点", p.Name, p.Level)
}

func (p *Player) SectName() string {
	return SectName(p.SectCode)
}

func (p *Player) RaceName() string {
	return RaceName(p.RaceCode)
}

func (p *Player) RegisterModifier(mod StatModifier) {
	if mod != nil {
		p.Modifiers = append(p.Modifiers, mod)
	}
}

// ReincarnationDescription 返回转世阶数的展示文本
func (p *Player) ReincarnationDescription() string {
	switch p.Reincarnation {
	case 0:
		return "未转世"
	case 1:
		return "一转破凡"
	case 2:
		return "二转伏魔"
	case 3:
		return "三转飞仙"
	default:
		return fmt.Sprintf("%d转金仙", p.Reincarnation)
	}
}

// RecalculateStats 刷新角色全维战斗攻防属性，重算缓存并校正气血与法力上限
func (p *Player) RecalculateStats() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.Equipment != nil {
		p.Build.EquipmentBonus = p.Equipment.GetBonusPoints()
	}
	p.TotalStats = p.computeTotalStatsLocked()
	p.RealmBadge = StrengthBadgeFromPower(ComputePlayerPowerBreakdown(p).GrandTotal)

	if p.HP > p.TotalStats.MaxHP || p.HP == 0 {
		p.HP = p.TotalStats.MaxHP
	}
	if p.MP > p.TotalStats.MaxMP || p.MP == 0 {
		p.MP = p.TotalStats.MaxMP
	}
	if p.SP > p.TotalStats.MaxSP {
		p.SP = p.TotalStats.MaxSP
	}
}

// GetTotalStats 计算并返回角色当前的最终完整战斗攻防数值
func (p *Player) GetTotalStats() CombatStats {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.computeTotalStatsLocked()
}

func (p *Player) computeTotalStatsLocked() CombatStats {
	build := p.Build
	if p.Equipment != nil {
		build.EquipmentBonus = p.Equipment.GetBonusPoints()
	}

	// 以种族专属成长加点为基础基底
	total := build.GetBonusStats(p.RaceCode, p.Level)

	// 累加外挂修饰器（已穿装备、魔精槽等）
	for _, mod := range p.Modifiers {
		if mod != nil {
			total.Add(mod.GetBonusStats())
		}
	}

	if p.Soul != nil {
		if len(p.Soul.SlotStars) > 0 {
			total.Add(ComputeWuhunEquipmentBonus(p.Equipment, p.Soul.SlotStars))
		} else {
			total.Add(p.Soul.Bonus)
		}
	}

	if p.Mohun != nil {
		total.Add(ComputeMohunEquippedBonus(p.Mohun))
	}

	if p.Wing != nil {
		total.Add(p.Wing.GetBonusStats())
	}

	if p.CurrentMount != nil {
		total.Add(p.CurrentMount.GetBonusStats())
	}

	// 累加当前佩戴称号属性加成
	total.Add(p.TitleBonus)

	// 累加角色修炼属性加成
	total.Add(p.Cultivations.GetBonusStats())

	// 累加招式技能被动常驻攻防与暴击加成
	for _, skill := range p.Skills.Skills {
		if skill != nil {
			total.Add(skill.BonusStats)
		}
	}

	// 辅助生活技能加成：强身术提升气血百分比，冥想术提升法力上限
	if fitnessLvl, ok := p.LifeSkills[LifeSkillFitness]; ok && fitnessLvl > 0 {
		rate := float64(fitnessLvl) * 0.01
		total.MaxHP += int32(math.Round(float64(total.MaxHP) * rate))
	}
	if medLvl, ok := p.LifeSkills[LifeSkillMeditation]; ok && medLvl > 0 {
		total.MaxMP += int32(medLvl) * 20
	}

	// 汇总装备与被动技能附带的百分比生命与法力加成
	if total.MaxHPPercent > 0 {
		total.MaxHP += int32(math.Round(float64(total.MaxHP) * float64(total.MaxHPPercent) / 10000.0))
	}
	if total.MaxMPPercent > 0 {
		total.MaxMP += int32(math.Round(float64(total.MaxMP) * float64(total.MaxMPPercent) / 10000.0))
	}

	// 累加武魂套装对五项核心属性的百分比增幅
	if p.Soul != nil && len(p.Soul.SlotStars) > 0 {
		ApplyWuhunSetBonus(&total, WuhunSetTier(p.Soul.SlotStars))
	}

	return total
}

// FormatAttributeTabStrings 严格遵守天问官方客户端人物属性面板（Screen 8 Element 8005）
// 的排版格式，生成基础、攻防、元素、高级四大页签的多行定界展示字符串
func (p *Player) FormatAttributeTabStrings() []string {
	stats := p.TotalStats
	if stats.MaxHP == 0 {
		stats = p.GetTotalStats()
	}

	power := p.CalculateCombatPower()
	tab0 := fmt.Sprintf("0*0等级：%d_战力：%d_称号：%s_生命：%d/%d_法力：%d/%d_怒气：%d/%d_转世：%s_升级经验：%d_实际经验：%d",
		p.Level,
		power,
		p.Title,
		p.HP, stats.MaxHP,
		p.MP, stats.MaxMP,
		p.SP, stats.MaxSP,
		p.ReincarnationDescription(),
		p.NextLevelExp,
		p.Exp,
	)

	tab1 := fmt.Sprintf("1*0攻击：%d_法攻：%d_防御：%d_法防：%d_速度：%d_命中：%d_闪躲：%d_物暴几率：%.1f%%_法暴几率：%.1f%%",
		stats.PhysAtk,
		stats.MagAtk,
		stats.PhysDef,
		stats.MagDef,
		stats.Speed,
		stats.Hit,
		stats.Dodge,
		float64(stats.PhysCrit)/100.0,
		float64(stats.MagCrit)/100.0,
	)

	tab2 := fmt.Sprintf("2*0雷暴几率：%d%%_风暴几率：%d%%_火暴几率：%d%%_水暴几率：%d%%_土暴几率：%d%%",
		stats.LightningCrit,
		stats.WindCrit,
		stats.FireCrit,
		stats.WaterCrit,
		stats.EarthCrit,
	)

	tab3 := fmt.Sprintf("3*0银两：%d_储备金：%d_充值积分：%d_仙晶：%d_修为：%d_体力：%d/%d_活力：%d/%d_门贡：%d_人气(功德)：%d_PK值：%d_配偶：%s_帮派：%s_家族：%s_曾用名：%s",
		p.Wealth.SilverCoins,
		p.Wealth.ReserveCoins,
		p.Wealth.RechargePoints,
		p.Wealth.ImmortalCrystals,
		p.Wealth.Cultivation,
		p.Wealth.Stamina, p.Wealth.MaxStamina,
		p.Wealth.VitalityEnergy, p.Wealth.MaxVitalityEnergy,
		p.Wealth.SectContribution,
		p.Wealth.Popularity,
		p.PK.PKValue,
		p.Social.Spouse,
		p.Social.GuildName,
		p.Social.FamilyName,
		p.Social.PreviousName,
	)

	return []string{tab0, tab1, tab2, tab3}
}

// ToCombatUnit 将玩家转换为通用战场参战单位
func (p *Player) ToCombatUnit(unitID int32) *CombatUnit {
	stats := p.TotalStats
	if stats.MaxHP == 0 {
		stats = p.GetTotalStats()
	}
	return &CombatUnit{
		UnitID:            unitID,
		EntityID:          p.CharID,
		EntityType:        0,
		Name:              p.Name,
		Level:             p.Level,
		IsEnemy:           false,
		Position:          int16(unitID),
		HP:                p.HP,
		MP:                p.MP,
		SP:                p.SP,
		Stats:             stats,
		IsAlive:           p.HP > 0,
		IsDefending:       false,
		CanCastSkill:      true,
		CanPhysicalAttack: true,
		CanUseItem:        true,
		IsConfused:        false,
		GhostCountdown:    0,
		Buffs:             make([]CombatBuff, 0),
		SkillIDs:          make([]int32, 0),
	}
}

// PlayerManager 在线玩家连接池与顶号管理器
type PlayerManager struct {
	mu       sync.RWMutex
	players  map[int64]*Player
	sessions map[int64]*GameSession
}

var OnlinePlayers = &PlayerManager{
	players:  make(map[int64]*Player),
	sessions: make(map[int64]*GameSession),
}

// OnPlayerLogin 注册在线角色；若存在旧连接则触发顶号关闭
func (pm *PlayerManager) OnPlayerLogin(accountID int64, newPlayer *Player) {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	if oldPlayer, exists := pm.players[accountID]; exists && oldPlayer != nil {
		if oldPlayer.Conn != nil {
			log.Printf("[PlayerManager] 账号 %d 触发顶号，强制断开旧连接: %s", accountID, oldPlayer.Conn.RemoteAddr())
			_ = oldPlayer.Conn.Close()
		}
	}

	pm.players[accountID] = newPlayer
	log.Printf("[PlayerManager] 账号 %d (%s, %s-%s, 等级: %d) 成功上线",
		accountID, newPlayer.Name, newPlayer.RaceName(), newPlayer.SectName(), newPlayer.Level)
}

// OnPlayerLogout 从在线玩家列表中注销指定账号
func (pm *PlayerManager) OnPlayerLogout(accountID int64) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	delete(pm.players, accountID)
	delete(pm.sessions, accountID)
	log.Printf("[PlayerManager] 账号 %d 已从在线列表中注销", accountID)
}

// KickExistingSession 踢出同账号既有在线会话并等待其完成下线存档清理
func (pm *PlayerManager) KickExistingSession(accountID int64, current *GameSession) {
	if accountID <= 0 {
		return
	}
	pm.mu.Lock()
	oldSession := pm.sessions[accountID]
	var oldConn net.Conn
	if oldSession != nil && oldSession != current {
		delete(pm.sessions, accountID)
		delete(pm.players, accountID)
	} else if oldSession == nil {
		if oldPlayer, ok := pm.players[accountID]; ok && oldPlayer != nil && oldPlayer.Conn != nil && (current == nil || oldPlayer.Conn != current.conn) {
			oldConn = oldPlayer.Conn
			delete(pm.players, accountID)
		}
	}
	pm.mu.Unlock()

	if oldSession != nil && oldSession != current {
		log.Printf("[PlayerManager] 账号 %d 触发顶号，等待旧会话存档并断开", accountID)
		oldSession.Close()
		return
	}
	if oldConn != nil {
		_ = oldConn.Close()
	}
}

// RegisterSession 绑定当前账号的活跃会话与角色实例
func (pm *PlayerManager) RegisterSession(accountID int64, s *GameSession, newPlayer *Player) {
	if accountID <= 0 || newPlayer == nil {
		return
	}
	pm.mu.Lock()
	var staleConn net.Conn
	if oldPlayer, exists := pm.players[accountID]; exists && oldPlayer != nil && oldPlayer != newPlayer && oldPlayer.Conn != nil {
		if s == nil || oldPlayer.Conn != s.conn {
			staleConn = oldPlayer.Conn
		}
	}
	pm.players[accountID] = newPlayer
	if s != nil {
		pm.sessions[accountID] = s
	}
	pm.mu.Unlock()

	if staleConn != nil {
		_ = staleConn.Close()
	}
	log.Printf("[PlayerManager] 账号 %d (%s, %s-%s, 等级: %d) 成功上线",
		accountID, newPlayer.Name, newPlayer.RaceName(), newPlayer.SectName(), newPlayer.Level)
}

// UnregisterSession 仅当在线表仍指向当前会话或角色时才执行注销，防止旧连接误删新连接
func (pm *PlayerManager) UnregisterSession(accountID int64, s *GameSession, p *Player) {
	if accountID <= 0 {
		return
	}
	removed := false
	pm.mu.Lock()
	if curSess, ok := pm.sessions[accountID]; ok && curSess == s {
		delete(pm.sessions, accountID)
		removed = true
	}
	if curPlayer, ok := pm.players[accountID]; ok && (p == nil || curPlayer == p) {
		delete(pm.players, accountID)
		removed = true
	}
	pm.mu.Unlock()

	if removed {
		log.Printf("[PlayerManager] 账号 %d 已从在线列表中注销", accountID)
	}
}

// CloseAllSessions 在停服阶段优雅关闭全部活跃在线会话并落盘存档
func (pm *PlayerManager) CloseAllSessions() {
	pm.mu.RLock()
	active := make([]*GameSession, 0, len(pm.sessions))
	for _, s := range pm.sessions {
		if s != nil {
			active = append(active, s)
		}
	}
	pm.mu.RUnlock()

	for _, s := range active {
		s.Close()
	}
}

// FindItemDetailByInstanceID 在全部在线角色中按物品精确流水号查找并格式化物品详情
func (pm *PlayerManager) FindItemDetailByInstanceID(id int64) (int32, string, bool) {
	return pm.FindItemDetailByInstanceIDForViewer(id, 0)
}

// FindItemDetailByInstanceIDForViewer 在全部在线角色中按精确流水号查找并按查看者门派渲染物品详情
func (pm *PlayerManager) FindItemDetailByInstanceIDForViewer(id int64, viewerSect int8) (int32, string, bool) {
	if pm == nil || id <= 0 {
		return 0, "", false
	}

	pm.mu.RLock()
	online := make([]*Player, 0, len(pm.players))
	for _, p := range pm.players {
		if p != nil {
			online = append(online, p)
		}
	}
	pm.mu.RUnlock()

	for _, p := range online {
		if protoID, desc, ok := p.FormatItemDetailByInstanceIDForViewer(id, viewerSect); ok {
			return protoID, desc, true
		}
	}
	return 0, "", false
}

// FindPlayerByCharID 在当前在线角色表与场景会话表中按角色编号查找玩家实体
func (pm *PlayerManager) FindPlayerByCharID(charID int32) (*Player, bool) {
	if pm == nil || charID <= 0 {
		return nil, false
	}
	pm.mu.RLock()
	for _, p := range pm.players {
		if p != nil && p.CharID == charID {
			pm.mu.RUnlock()
			return p, true
		}
	}
	for _, sess := range pm.sessions {
		if sess != nil && sess.player != nil && sess.player.CharID == charID {
			p := sess.player
			pm.mu.RUnlock()
			return p, true
		}
	}
	pm.mu.RUnlock()
	return nil, false
}

// FindPlayerByName 在当前在线角色表与场景会话表中按角色姓名查找玩家实体
func (pm *PlayerManager) FindPlayerByName(name string) (*Player, bool) {
	targetName := strings.TrimSpace(name)
	if pm == nil || targetName == "" {
		return nil, false
	}
	pm.mu.RLock()
	for _, p := range pm.players {
		if p != nil && p.Name == targetName {
			pm.mu.RUnlock()
			return p, true
		}
	}
	for _, sess := range pm.sessions {
		if sess != nil && sess.player != nil && sess.player.Name == targetName {
			p := sess.player
			pm.mu.RUnlock()
			return p, true
		}
	}
	pm.mu.RUnlock()
	return nil, false
}

// GetID 返回玩家全局唯一角色编号
func (p *Player) GetID() int32 {
	return p.CharID
}

// GetName 返回玩家角色名称
func (p *Player) GetName() string {
	return p.Name
}

// GetLevel 返回玩家当前修为等级
func (p *Player) GetLevel() int8 {
	return p.Level
}

// GetSilver 返回玩家当前流通银两余额
func (p *Player) GetSilver() int64 {
	return p.Wealth.SilverCoins
}

// AddSilver 增加玩家流通银两
func (p *Player) AddSilver(amount int64) {
	if amount <= 0 {
		return
	}
	p.Wealth.SilverCoins += amount
}

// DeductSilver 扣减玩家流通银两，余额不足时返回 false
func (p *Player) DeductSilver(amount int64) bool {
	if amount <= 0 {
		return true
	}
	if p.Wealth.SilverCoins < amount {
		return false
	}
	p.Wealth.SilverCoins -= amount
	return true
}

// GetExp 返回玩家当前累积经验
func (p *Player) GetExp() int64 {
	return p.Exp
}

// AddExp 增加玩家经验
func (p *Player) AddExp(amount int64) {
	if amount <= 0 {
		return
	}
	p.Exp += amount
}

// GetPosition 返回玩家当前地图场景编号与坐标
func (p *Player) GetPosition() (int32, int16, int16) {
	return p.MapID, p.X, p.Y
}

// GetCrystals 获取玩家当前所持仙晶余额
func (p *Player) GetCrystals() int32 {
	return p.Wealth.ImmortalCrystals
}

// AddCrystals 增加玩家仙晶余额
func (p *Player) AddCrystals(amount int32) {
	if amount <= 0 {
		return
	}
	p.Wealth.ImmortalCrystals += amount
}

// DeductCrystals 扣除玩家仙晶，余额不足时返回 false
func (p *Player) DeductCrystals(amount int32) bool {
	if amount <= 0 {
		return true
	}
	if p.Wealth.ImmortalCrystals < amount {
		return false
	}
	p.Wealth.ImmortalCrystals -= amount
	return true
}

// GetTongBao 获取玩家当前所持通宝余额
func (p *Player) GetTongBao() int32 {
	return p.Wealth.TongBao
}

// AddTongBao 增加玩家通宝余额
func (p *Player) AddTongBao(amount int32) {
	if amount <= 0 {
		return
	}
	p.Wealth.TongBao += amount
}

// DeductTongBao 扣除玩家通宝，余额不足时返回 false
func (p *Player) DeductTongBao(amount int32) bool {
	if amount <= 0 {
		return true
	}
	if p.Wealth.TongBao < amount {
		return false
	}
	p.Wealth.TongBao -= amount
	return true
}

// EquipItem 将装备直接装配至玩家对应装备槽位并重新计算全套属性
func (p *Player) EquipItem(item *Item) *Item {
	if item == nil || p.Equipment == nil {
		return nil
	}
	item.CalculateScore()

	p.Equipment.mu.Lock()
	oldItem := p.Equipment.Slots[int16(item.Slot)]
	p.Equipment.Slots[int16(item.Slot)] = item
	p.Equipment.mu.Unlock()

	p.RecalculateStats()
	return oldItem
}

// GetFirstEquippedItem 获取玩家身上当前穿戴的首件装备（优先主手武器，次选防具）
func (p *Player) GetFirstEquippedItem() (*Item, bool) {
	if p.Equipment == nil {
		return nil, false
	}
	p.Equipment.mu.RLock()
	defer p.Equipment.mu.RUnlock()

	if weapon, ok := p.Equipment.Slots[int16(EquipSlotWeapon)]; ok && weapon != nil {
		return weapon, true
	}

	for _, it := range p.Equipment.Slots {
		if it != nil {
			return it, true
		}
	}
	return nil, false
}

// NewEquipmentItemFromTemplate 按装备模板与品质阶位实例化一件全新装备
func NewEquipmentItemFromTemplate(templateID int32, qualityTier int8) (*Item, error) {
	tpl, ok := config.GetEquipmentTemplate(templateID)
	if !ok || tpl == nil {
		return nil, fmt.Errorf("未找到装备模板 %d", templateID)
	}
	if qualityTier <= 0 {
		qualityTier = config.ParseQualityTier(tpl.Quality)
	}
	if qualityTier > config.QualityImmortal {
		qualityTier = config.QualityImmortal
	}

	dur := tpl.MaxDurability
	if dur <= 0 {
		dur = 120
	}
	computed := tpl.ComputeStats(qualityTier, 0)
	item := &Item{
		InstanceID:    NextItemInstanceID(),
		TemplateID:    tpl.TemplateID,
		Name:          tpl.Name,
		Type:          ItemTypeEquip,
		Slot:          EquipSlot(tpl.Slot),
		RequiredLevel: tpl.RequiredLevel,
		RequiredSect:  config.ParseSectCode(tpl.RequiredSect),
		Quality:       qualityTier,
		IsIdentified:  false,
		Durability:    dur,
		MaxDurability: dur,
		Stats: CombatStats{
			PhysAtk:  computed.PhysAtk,
			MagAtk:   computed.MagAtk,
			PhysDef:  computed.PhysDef,
			MagDef:   computed.MagDef,
			MaxHP:    computed.MaxHP,
			MaxMP:    computed.MaxMP,
			Speed:    int16(computed.Speed),
			Hit:      int16(computed.Hit),
			Dodge:    int16(computed.Dodge),
			PhysCrit: int16(computed.Crit) * 100,
		},
	}
	item.CalculateScore()
	return item, nil
}

// ValidateEquipRequirements 校验角色当前等级与门派是否满足装备的穿戴条件
func (p *Player) ValidateEquipRequirements(item *Item) error {
	if p == nil || item == nil {
		return fmt.Errorf("装备或角色状态异常")
	}
	item.SyncMetaFromTemplate()

	if item.RequiredLevel > 0 && int16(p.Level) < item.RequiredLevel {
		return fmt.Errorf("等级不足！穿戴【%s】需要 %d 级（当前 %d 级）", item.Name, item.RequiredLevel, p.Level)
	}
	if item.RequiredSect > 0 && p.SectCode > 0 && !config.CanSectEquip(item.RequiredSect, p.SectCode) {
		return fmt.Errorf("门派不符！穿戴【%s】限%s使用", item.Name, config.SectDisplayName(item.RequiredSect))
	}
	return nil
}

// EnhanceFirstEquippedItem 装备追加与强化功能已关闭，统一拒绝强化并返回提示错误
func (p *Player) EnhanceFirstEquippedItem() (*Item, error) {
	return nil, fmt.Errorf("装备追加与强化功能已关闭")
}

// ClearAllEquipmentEnhancements 清理角色装备栏、随身背包、仓库与魔精槽中的历史强化等级并重算基础属性
func (p *Player) ClearAllEquipmentEnhancements() bool {
	if p == nil {
		return false
	}
	changed := false
	for _, inv := range []*Inventory{p.Equipment, p.Bag, p.Storage, p.EssenceSlot} {
		if inv == nil {
			continue
		}
		inv.mu.Lock()
		for _, it := range inv.Slots {
			if it == nil || it.EnhanceLevel == 0 {
				continue
			}
			it.EnhanceLevel = 0
			it.SyncMetaFromTemplate()
			if tpl, hasTpl := config.GetEquipmentTemplate(it.TemplateID); hasTpl && tpl != nil {
				it.applyComputedBaseStats(tpl, it.Quality)
			}
			it.CalculateScore()
			changed = true
		}
		inv.mu.Unlock()
	}
	return changed
}

// UpgradeItemQuality 提升随身背包中指定实例装备的品质阶位（凡品 -> 良品 -> 上品 -> 精品 -> 仙品）
func (p *Player) UpgradeItemQuality(instanceID int64) (*Item, int8, int8, error) {
	if p == nil {
		return nil, 0, 0, fmt.Errorf("角色未就绪")
	}
	if _, _, inEquip := p.FindEquippedItem(instanceID); inEquip {
		return nil, 0, 0, fmt.Errorf("仅限随身背包中的装备可进行提品或升级，请先卸下至背包")
	}
	item, _, ok := p.FindBagItem(instanceID)
	if !ok || item == nil {
		return nil, 0, 0, fmt.Errorf("仅限随身背包中的装备可提升品质，未在背包中找到该装备")
	}
	if item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return nil, 0, 0, fmt.Errorf("该物品不是可锻造的装备")
	}

	item.SyncMetaFromTemplate()
	oldQuality := item.Quality
	if oldQuality < config.QualityCommon {
		oldQuality = config.QualityCommon
	}
	if oldQuality >= config.QualityImmortal {
		return nil, oldQuality, oldQuality, fmt.Errorf("【%s】已达到最高品质（仙品），无法继续提升品质", item.Name)
	}

	newQuality := oldQuality + 1
	item.Quality = newQuality
	if tpl, hasTpl := config.GetEquipmentTemplate(item.TemplateID); hasTpl {
		item.applyComputedBaseStats(tpl, newQuality)
	}
	item.CalculateScore()
	p.RecalculateStats()
	return item, oldQuality, newQuality, nil
}

// UpgradeItemEnhance 装备追加与强化功能已关闭，统一拒绝强化并返回提示错误
func (p *Player) UpgradeItemEnhance(instanceID int64) (*Item, int16, error) {
	return nil, 0, fmt.Errorf("装备追加与强化功能已关闭")
}

// UpgradeItemLevelTier 将随身背包中指定实例装备升级至下一穿戴等级段，升阶后穿戴受角色等级限制校验
func (p *Player) UpgradeItemLevelTier(instanceID int64) (*Item, string, int16, error) {
	if p == nil {
		return nil, "", 0, fmt.Errorf("角色未就绪")
	}
	if _, _, inEquip := p.FindEquippedItem(instanceID); inEquip {
		return nil, "", 0, fmt.Errorf("仅限随身背包中的装备可升级，请先卸下至背包")
	}
	item, _, ok := p.FindBagItem(instanceID)
	if !ok || item == nil {
		return nil, "", 0, fmt.Errorf("仅限随身背包中的装备可升级，未在背包中找到该装备")
	}

	item.SyncMetaFromTemplate()
	tpl, hasTpl := config.GetEquipmentTemplate(item.TemplateID)
	if !hasTpl || tpl == nil {
		return nil, item.Name, item.RequiredLevel, fmt.Errorf("%s 暂不支持继续升级", item.Name)
	}

	nextTpl, hasNext := config.FindNextLevelTemplate(tpl, p.SectCode)
	if !hasNext || nextTpl == nil {
		return nil, item.Name, item.RequiredLevel, fmt.Errorf("%s 已是最高等级装备，无需继续升级", item.Name)
	}

	oldName := item.Name
	item.TemplateID = nextTpl.TemplateID
	item.Name = nextTpl.Name
	item.Slot = EquipSlot(nextTpl.Slot)
	item.RequiredLevel = nextTpl.RequiredLevel
	item.RequiredSect = config.ParseSectCode(nextTpl.RequiredSect)
	item.EnhanceLevel = 0
	if nextTpl.MaxDurability > 0 {
		item.MaxDurability = nextTpl.MaxDurability
		item.Durability = nextTpl.MaxDurability
	}
	item.SyncMetaFromTemplate()
	if item.IsIdentified {
		item.Qualifications = nextTpl.AdaptQualifications(item.Quality, item.Qualifications)
	}
	item.CalculateScore()
	p.RecalculateStats()
	return item, oldName, item.RequiredLevel, nil
}

// AppraiseBagItem 为随身背包中的未鉴定装备执行首次资质鉴定，生成各属性资质词条
func (p *Player) AppraiseBagItem(instanceID int64) (*Item, []config.QualificationEntry, error) {
	if p == nil {
		return nil, nil, fmt.Errorf("角色未就绪")
	}
	if _, _, inEquip := p.FindEquippedItem(instanceID); inEquip {
		return nil, nil, fmt.Errorf("仅限随身背包中的装备可鉴定，请先卸下至背包")
	}
	item, _, ok := p.FindBagItem(instanceID)
	if !ok || item == nil {
		return nil, nil, fmt.Errorf("未在背包中找到该装备，请重新放入")
	}
	if item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return nil, nil, fmt.Errorf("该物品不是可鉴定的装备")
	}

	if !item.CanAppraise() {
		return nil, nil, fmt.Errorf("羽翼类装备无法鉴定")
	}
	if item.IsIdentified {
		return nil, nil, fmt.Errorf("【%s】已经鉴定过，无法重复鉴定", item.Name)
	}
	item.SyncMetaFromTemplate()
	if item.Quality < config.QualityCommon {
		item.Quality = config.QualityCommon
	}

	var quals []config.QualificationEntry
	if tpl, hasTpl := config.GetEquipmentTemplate(item.TemplateID); hasTpl && tpl != nil {
		quals = tpl.RollQualifications(item.Quality)
	} else {
		fallbackStats := []struct {
			key  string
			name string
			val  int32
		}{
			{key: "phys_atk", name: "攻击", val: item.Stats.PhysAtk},
			{key: "mag_atk", name: "法攻", val: item.Stats.MagAtk},
			{key: "phys_def", name: "物防", val: item.Stats.PhysDef},
			{key: "mag_def", name: "法防", val: item.Stats.MagDef},
			{key: "max_hp", name: "气血", val: item.Stats.MaxHP},
			{key: "max_mp", name: "法力", val: item.Stats.MaxMP},
			{key: "speed", name: "速度", val: int32(item.Stats.Speed)},
			{key: "hit", name: "命中", val: int32(item.Stats.Hit)},
			{key: "dodge", name: "闪避", val: int32(item.Stats.Dodge)},
			{key: "crit", name: "暴击", val: int32(item.Stats.PhysCrit)},
		}
		sharedTier := config.RollQualificationTier(item.Quality)
		for _, fs := range fallbackStats {
			if fs.val <= 0 {
				continue
			}
			quals = append(quals, config.QualificationEntry{
				StatKey:  fs.key,
				StatName: fs.name,
				TierName: sharedTier,
				Percent:  config.RollQualificationPercentForTier(sharedTier),
			})
		}
	}

	item.IsIdentified = true
	item.Qualifications = quals
	item.CalculateScore()
	p.RecalculateStats()
	return item, quals, nil
}

func gemStatDisplayFromBonus(bonus CombatStats) (string, int32) {
	switch {
	case bonus.Speed != 0:
		return "速度", int32(bonus.Speed)
	case bonus.PhysAtk != 0:
		return "攻击", bonus.PhysAtk
	case bonus.MagAtk != 0:
		return "法攻", bonus.MagAtk
	case bonus.MaxHP != 0:
		return "生命", bonus.MaxHP
	case bonus.PhysDef != 0:
		return "物防", bonus.PhysDef
	case bonus.MagDef != 0:
		return "法防", bonus.MagDef
	case bonus.MaxMP != 0:
		return "法力", bonus.MaxMP
	default:
		return "", 0
	}
}

func gemBonusFromTemplate(tpl *config.GemTemplate) CombatStats {
	if tpl == nil {
		return CombatStats{}
	}
	switch tpl.StatKey {
	case "speed":
		return CombatStats{Speed: int16(tpl.Value)}
	case "phys_atk":
		return CombatStats{PhysAtk: tpl.Value}
	case "mag_atk":
		return CombatStats{MagAtk: tpl.Value}
	case "max_hp":
		return CombatStats{MaxHP: tpl.Value}
	default:
		return CombatStats{}
	}
}

// normalizeItemLegacyGems 将旧版灵石与消耗品模板编号统一迁移至原生客户端兼容的标准编号
func normalizeItemLegacyGems(item *Item) {
	if item == nil {
		return
	}
	if item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		item.TemplateID = config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(item.TemplateID))
		return
	}
	for i := range item.InlaidGems {
		item.InlaidGems[i].GemID = config.NormalizeGemTemplateID(item.InlaidGems[i].GemID)
	}
}

// FindEquipmentByInstanceID 按物品流水号在已穿戴装备栏与随身背包中检索装备实体
func (p *Player) FindEquipmentByInstanceID(instanceID int64) (*Item, bool, int16, bool) {
	if p == nil || instanceID == 0 {
		return nil, false, 0, false
	}
	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		for slot, it := range p.Equipment.Slots {
			if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) && (it.Type == ItemTypeEquip || it.Slot != EquipSlotNone) {
				p.Equipment.mu.RUnlock()
				return it, true, slot, true
			}
		}
		p.Equipment.mu.RUnlock()
	}
	if p.Bag != nil {
		p.Bag.mu.RLock()
		for slot, it := range p.Bag.Slots {
			if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) && (it.Type == ItemTypeEquip || it.Slot != EquipSlotNone) {
				p.Bag.mu.RUnlock()
				return it, false, slot, true
			}
		}
		p.Bag.mu.RUnlock()
	}
	return nil, false, 0, false
}

// BuildSocketEntries 整理装备当前已开启的凹槽与镶嵌灵石展示条目，供详情格式化使用
func (item *Item) BuildSocketEntries() []config.SocketEntry {
	if item == nil {
		return nil
	}
	count := item.SocketCount
	for _, gem := range item.InlaidGems {
		if gem.SlotIndex > count {
			count = gem.SlotIndex
		}
	}
	if int8(len(item.InlaidGems)) > count {
		count = int8(len(item.InlaidGems))
	}
	if count <= 0 {
		return nil
	}
	if count > config.MaxEquipmentSockets {
		count = config.MaxEquipmentSockets
	}

	entries := make([]config.SocketEntry, 0, len(item.InlaidGems))
	used := make(map[int8]bool, len(item.InlaidGems))
	for _, gem := range item.InlaidGems {
		slotIdx := gem.SlotIndex
		if slotIdx <= 0 || slotIdx > count || used[slotIdx] {
			slotIdx = 0
			for cand := int8(1); cand <= count; cand++ {
				if !used[cand] {
					slotIdx = cand
					break
				}
			}
		}
		if slotIdx <= 0 {
			continue
		}
		used[slotIdx] = true

		gemName := gem.Name
		statName, val := gemStatDisplayFromBonus(gem.Bonus)
		if tpl, ok := config.GetGemTemplate(gem.GemID); ok && tpl != nil {
			if gemName == "" {
				gemName = tpl.Name
			}
			statName = tpl.StatName
			val = tpl.Value
		}
		entries = append(entries, config.SocketEntry{
			SlotIndex: slotIdx,
			GemID:     gem.GemID,
			GemName:   gemName,
			StatName:  statName,
			Value:     val,
		})
	}
	return entries
}

// OpenBagItemSocket 为随身背包中指定装备开启一个新凹槽，单件装备最多支持 6 个凹槽
func (p *Player) OpenBagItemSocket(instanceID int64) (*Item, int8, error) {
	if p == nil {
		return nil, 0, fmt.Errorf("角色未就绪")
	}
	if _, _, inEquip := p.FindEquippedItem(instanceID); inEquip {
		return nil, 0, fmt.Errorf("仅限随身背包中的装备可开启凹槽，请先卸下至背包")
	}
	item, _, ok := p.FindBagItem(instanceID)
	if !ok || item == nil {
		return nil, 0, fmt.Errorf("未在背包中找到该装备，请重新放入")
	}
	if item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return nil, 0, fmt.Errorf("该物品不是可开凹槽的装备")
	}

	item.SyncMetaFromTemplate()
	if item.SocketCount >= config.MaxEquipmentSockets {
		return nil, item.SocketCount, fmt.Errorf("【%s】已开启全部 %d 个凹槽", item.Name, config.MaxEquipmentSockets)
	}

	item.SocketCount++
	item.CalculateScore()
	return item, item.SocketCount, nil
}

// InlayBagGem 将背包中的灵石镶嵌到指定背包装备的首个空闲凹槽中，并按需扣减或清理消耗完的灵石堆叠
func (p *Player) InlayBagGem(equipInstanceID int64, gemInstanceID int64) (equip *Item, slotIndex int8, gemTpl *config.GemTemplate, gemRemoved bool, removedGemID int64, err error) {
	if p == nil || p.Bag == nil {
		return nil, 0, nil, false, 0, fmt.Errorf("角色背包系统未就绪")
	}
	if _, _, inEquip := p.FindEquippedItem(equipInstanceID); inEquip {
		return nil, 0, nil, false, 0, fmt.Errorf("仅限随身背包中的装备可镶嵌灵石，请先卸下至背包")
	}
	equip, _, ok := p.FindBagItem(equipInstanceID)
	if !ok || equip == nil {
		return nil, 0, nil, false, 0, fmt.Errorf("未在背包中找到该装备，请重新放入")
	}
	if equip.Type != ItemTypeEquip && equip.Slot == EquipSlotNone {
		return nil, 0, nil, false, 0, fmt.Errorf("该物品不是可镶嵌的装备")
	}
	slotIndex, gemTpl, gemRemoved, removedGemID, err = p.inlayGemOnItem(equip, gemInstanceID, 0)
	return equip, slotIndex, gemTpl, gemRemoved, removedGemID, err
}

// InlayGemToSlot 将背包中的灵石镶嵌至已穿戴或背包内装备的指定凹槽（targetSlot<=0 时自动选用首个空闲凹槽）
func (p *Player) InlayGemToSlot(equipInstanceID int64, gemInstanceID int64, targetSlot int8) (equip *Item, isEquipped bool, slotIndex int8, gemTpl *config.GemTemplate, gemRemoved bool, removedGemID int64, err error) {
	if p == nil || p.Bag == nil {
		return nil, false, 0, nil, false, 0, fmt.Errorf("角色背包系统未就绪")
	}
	var found bool
	equip, isEquipped, _, found = p.FindEquipmentByInstanceID(equipInstanceID)
	if !found || equip == nil {
		return nil, false, 0, nil, false, 0, fmt.Errorf("未找到可镶嵌的装备")
	}
	slotIndex, gemTpl, gemRemoved, removedGemID, err = p.inlayGemOnItem(equip, gemInstanceID, targetSlot)
	return equip, isEquipped, slotIndex, gemTpl, gemRemoved, removedGemID, err
}

func (p *Player) inlayGemOnItem(equip *Item, gemInstanceID int64, targetSlot int8) (slotIndex int8, gemTpl *config.GemTemplate, gemRemoved bool, removedGemID int64, err error) {
	equip.SyncMetaFromTemplate()
	normalizeItemLegacyGems(equip)
	if equip.SocketCount <= 0 {
		return 0, nil, false, 0, fmt.Errorf("【%s】尚未开启凹槽，请先开启凹槽", equip.Name)
	}

	maxSlot := equip.SocketCount
	if maxSlot > config.MaxEquipmentSockets {
		maxSlot = config.MaxEquipmentSockets
	}

	occupied := make(map[int8]bool, len(equip.InlaidGems))
	for _, g := range equip.InlaidGems {
		sIdx := g.SlotIndex
		if sIdx <= 0 || sIdx > maxSlot || occupied[sIdx] {
			for cand := int8(1); cand <= maxSlot; cand++ {
				if !occupied[cand] {
					sIdx = cand
					break
				}
			}
		}
		if sIdx > 0 {
			occupied[sIdx] = true
		}
	}

	chosenSlot := int8(0)
	if targetSlot > 0 {
		if targetSlot > maxSlot {
			return 0, nil, false, 0, fmt.Errorf("【%s】尚未开启第 %d 个凹槽", equip.Name, targetSlot)
		}
		if occupied[targetSlot] {
			return 0, nil, false, 0, fmt.Errorf("该凹槽已镶嵌灵石，请先摘取后再镶嵌")
		}
		chosenSlot = targetSlot
	} else {
		for sIdx := int8(1); sIdx <= maxSlot; sIdx++ {
			if !occupied[sIdx] {
				chosenSlot = sIdx
				break
			}
		}
		if chosenSlot <= 0 {
			return 0, nil, false, 0, fmt.Errorf("【%s】已开启的 %d 个凹槽已全部镶嵌满", equip.Name, equip.SocketCount)
		}
	}

	p.Bag.mu.Lock()
	var gemSlot int16
	var gemItem *Item
	for slot, it := range p.Bag.Slots {
		if it != nil && (it.InstanceID == gemInstanceID || int32(it.InstanceID) == int32(gemInstanceID)) {
			gemSlot = slot
			gemItem = it
			break
		}
	}
	if gemItem == nil || gemItem.Type == ItemTypeEquip || gemItem.Slot != EquipSlotNone || gemItem.Count < 1 {
		p.Bag.mu.Unlock()
		return 0, nil, false, 0, fmt.Errorf("请先选择可镶嵌的灵石")
	}
	tpl, ok := config.GetGemTemplate(gemItem.TemplateID)
	if !ok || tpl == nil {
		p.Bag.mu.Unlock()
		return 0, nil, false, 0, fmt.Errorf("请先选择可镶嵌的灵石")
	}

	gemItem.TemplateID = tpl.TemplateID
	gemItem.Count--
	if gemItem.Count <= 0 {
		delete(p.Bag.Slots, gemSlot)
		gemRemoved = true
		removedGemID = gemItem.InstanceID
	}
	p.Bag.mu.Unlock()

	equip.InlaidGems = append(equip.InlaidGems, InlaidGem{
		SlotIndex: chosenSlot,
		GemID:     tpl.TemplateID,
		Name:      tpl.Name,
		Level:     tpl.Level,
		Bonus:     gemBonusFromTemplate(tpl),
	})
	equip.CalculateScore()
	p.RecalculateStats()
	return chosenSlot, tpl, gemRemoved, removedGemID, nil
}

// ExtractGemFromSlot 从已穿戴或背包内装备的指定凹槽摘取灵石并放回随身背包
func (p *Player) ExtractGemFromSlot(equipInstanceID int64, slotIndex int8) (equip *Item, isEquipped bool, gemTpl *config.GemTemplate, err error) {
	if p == nil || p.Bag == nil {
		return nil, false, nil, fmt.Errorf("角色背包系统未就绪")
	}
	var found bool
	equip, isEquipped, _, found = p.FindEquipmentByInstanceID(equipInstanceID)
	if !found || equip == nil {
		return nil, false, nil, fmt.Errorf("未找到目标装备")
	}

	equip.SyncMetaFromTemplate()
	normalizeItemLegacyGems(equip)
	if equip.SocketCount <= 0 || slotIndex <= 0 || slotIndex > equip.SocketCount {
		return nil, isEquipped, nil, fmt.Errorf("凹槽编号无效，无法摘取灵石")
	}

	used := make(map[int8]bool, len(equip.InlaidGems))
	targetIdx := -1
	for i := range equip.InlaidGems {
		resolvedSlot := equip.InlaidGems[i].SlotIndex
		if resolvedSlot <= 0 || resolvedSlot > equip.SocketCount || used[resolvedSlot] {
			resolvedSlot = 0
			for cand := int8(1); cand <= equip.SocketCount; cand++ {
				if !used[cand] {
					resolvedSlot = cand
					break
				}
			}
		}
		if resolvedSlot > 0 {
			used[resolvedSlot] = true
			if resolvedSlot == slotIndex {
				targetIdx = i
				break
			}
		}
	}
	if targetIdx < 0 {
		return nil, isEquipped, nil, fmt.Errorf("该凹槽尚未镶嵌灵石")
	}

	removed := equip.InlaidGems[targetIdx]
	tpl, ok := config.GetGemTemplate(removed.GemID)
	if !ok || tpl == nil {
		statName, val := gemStatDisplayFromBonus(removed.Bonus)
		tpl = &config.GemTemplate{
			TemplateID:  config.NormalizeGemTemplateID(removed.GemID),
			Name:        removed.Name,
			Level:       removed.Level,
			StatName:    statName,
			Value:       val,
			Description: fmt.Sprintf("%s（%s +%d）", removed.Name, statName, val),
		}
		if tpl.Name == "" {
			tpl.Name = "灵石"
		}
	}

	if addErr := p.AddBagConsumable(tpl.TemplateID, tpl.Name, 1, tpl.Description); addErr != nil {
		return nil, isEquipped, nil, fmt.Errorf("随身背包已满，无法取回灵石")
	}

	equip.InlaidGems = append(equip.InlaidGems[:targetIdx], equip.InlaidGems[targetIdx+1:]...)
	equip.CalculateScore()
	p.RecalculateStats()
	return equip, isEquipped, tpl, nil
}

// CalculateCombatPower 综合计算角色整体战斗力评分
func (p *Player) CalculateCombatPower() int32 {
	stats := p.TotalStats
	if stats.MaxHP == 0 {
		stats = p.GetTotalStats()
	}

	power := int32(0)
	power += stats.PhysAtk * 2
	power += stats.MagAtk * 2
	power += int32(float64(stats.PhysDef) * 1.5)
	power += int32(float64(stats.MagDef) * 1.5)
	power += stats.MaxHP / 5
	power += stats.MaxMP / 10
	power += int32(stats.Speed) * 2
	power += int32(stats.Hit) + int32(stats.Dodge)
	power += int32(stats.PhysCrit+stats.MagCrit) / 10

	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		for _, item := range p.Equipment.Slots {
			if item != nil {
				power += item.CalculateScore()
			}
		}
		p.Equipment.mu.RUnlock()
	}

	return power
}

const (
	minItemInstanceID int64 = 100000001
	maxItemInstanceID int64 = 799999999
)

var globalItemSeq int64 = minItemInstanceID

func init() {
	globalItemSeq = 100000000 + (time.Now().Unix()%60000)*10000
}

// NextItemInstanceID 生成全局递增且严格落在客户端物品安全区间内的物品流水号
func NextItemInstanceID() int64 {
	for {
		cur := atomic.LoadInt64(&globalItemSeq)
		next := cur + 1
		if next >= maxItemInstanceID || next < minItemInstanceID {
			next = minItemInstanceID
		}
		if atomic.CompareAndSwapInt64(&globalItemSeq, cur, next) {
			return next
		}
	}
}

// FindEquippedItem 在已穿装备栏按流水号或模板编号检索装备实体
func (p *Player) FindEquippedItem(id int64) (*Item, int16, bool) {
	if p == nil || p.Equipment == nil {
		return nil, 0, false
	}
	p.Equipment.mu.RLock()
	defer p.Equipment.mu.RUnlock()

	for slot, it := range p.Equipment.Slots {
		if it != nil && (it.InstanceID == id || int32(it.InstanceID) == int32(id)) {
			return it, slot, true
		}
	}
	for slot, it := range p.Equipment.Slots {
		if it != nil && it.TemplateID == int32(id) {
			return it, slot, true
		}
	}
	return nil, 0, false
}

// FindBagItem 在随身背包中按流水号或模板编号检索物品实体
func (p *Player) FindBagItem(id int64) (*Item, int16, bool) {
	if p == nil || p.Bag == nil {
		return nil, 0, false
	}
	p.Bag.mu.RLock()
	defer p.Bag.mu.RUnlock()

	for slot, it := range p.Bag.Slots {
		if it != nil && (it.InstanceID == id || int32(it.InstanceID) == int32(id)) {
			return it, slot, true
		}
	}
	targetTemplate := config.NormalizeConsumableTemplateID(int32(id))
	for slot, it := range p.Bag.Slots {
		if it != nil && config.NormalizeConsumableTemplateID(it.TemplateID) == targetTemplate {
			return it, slot, true
		}
	}
	return nil, 0, false
}

// FindItem 在角色已穿装备或随身背包中按流水号或模板编号查找物品实体
func (p *Player) FindItem(id int64) (*Item, bool, int16, bool) {
	if it, slot, ok := p.FindEquippedItem(id); ok {
		return it, true, slot, true
	}
	if it, slot, ok := p.FindBagItem(id); ok {
		return it, false, slot, true
	}
	return nil, false, 0, false
}

func (p *Player) effectiveSectCode() int8 {
	if p == nil {
		return 0
	}
	if p.SectCode > 0 {
		return p.SectCode
	}
	if p.SectID >= 10 {
		return int8(p.SectID / 10)
	}
	return 0
}

func resolveItemRequiredSect(item *Item) int8 {
	if item == nil {
		return 0
	}
	if item.RequiredSect > 0 {
		return item.RequiredSect
	}
	if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil {
		return config.ParseSectCode(tpl.RequiredSect)
	}
	return 0
}

// formatItemDetailSnapshot 以只读方式构建单个物品的原型编号与详情文案，不修改物品状态以保证读锁安全
func formatItemDetailSnapshot(item *Item, viewerSect int8) (int32, string) {
	if item == nil {
		return 0, ""
	}
	if gemTpl, ok := config.GetGemTemplate(item.TemplateID); ok && item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return config.NormalizeGemTemplateID(item.TemplateID), config.FormatGemDetailDescription(gemTpl, item.Count)
	}
	if potionSpec, ok := config.GetPotionSpec(item.TemplateID); ok && potionSpec != nil && item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return config.NormalizeConsumableTemplateID(item.TemplateID), config.FormatPotionDetailDescription(potionSpec, item.Count)
	}
	if item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return item.TemplateID, formatItemFallbackForViewer(item, viewerSect)
	}
	protoID := config.ClientPrototypeID(item.TemplateID, item.Quality)
	tpl, ok := config.GetEquipmentTemplate(item.TemplateID)
	if (!ok || tpl == nil) && item.Name != "" && item.Slot != EquipSlotNone {
		if matched, found := config.FindEquipmentTemplateByMeta(item.Name, int8(item.Slot), item.RequiredLevel); found && matched != nil {
			tpl = matched
			ok = true
			protoID = config.ClientPrototypeID(tpl.TemplateID, item.Quality)
		}
	}
	if ok && tpl != nil {
		return protoID, tpl.FormatDetailDescriptionForViewer(
			item.Quality,
			item.EnhanceLevel,
			item.Durability,
			item.IsIdentified,
			item.Qualifications,
			item.SocketCount,
			item.BuildSocketEntries(),
			viewerSect,
		)
	}
	return protoID, formatItemFallbackForViewer(item, viewerSect)
}

// FormatItemDetailSnapshotByInstanceID 在角色已穿装备与随身背包中按精确流水号查找并按查看者门派格式化物品详情与门派限制
func (p *Player) FormatItemDetailSnapshotByInstanceID(id int64, viewerSect int8) (int32, string, int8, bool) {
	if p == nil || id <= 0 {
		return 0, "", 0, false
	}

	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		for _, it := range p.Equipment.Slots {
			if it != nil && (it.InstanceID == id || int32(it.InstanceID) == int32(id)) {
				protoID, desc := formatItemDetailSnapshot(it, viewerSect)
				reqSect := resolveItemRequiredSect(it)
				p.Equipment.mu.RUnlock()
				return protoID, desc, reqSect, true
			}
		}
		p.Equipment.mu.RUnlock()
	}

	if p.Bag != nil {
		p.Bag.mu.RLock()
		for _, it := range p.Bag.Slots {
			if it != nil && (it.InstanceID == id || int32(it.InstanceID) == int32(id)) {
				protoID, desc := formatItemDetailSnapshot(it, viewerSect)
				reqSect := resolveItemRequiredSect(it)
				p.Bag.mu.RUnlock()
				return protoID, desc, reqSect, true
			}
		}
		p.Bag.mu.RUnlock()
	}

	return 0, "", 0, false
}

// FormatItemDetailByInstanceID 在角色已穿装备与随身背包中仅按精确流水号查找并格式化物品详情
func (p *Player) FormatItemDetailByInstanceID(id int64) (int32, string, bool) {
	return p.FormatItemDetailByInstanceIDForViewer(id, p.effectiveSectCode())
}

// FormatItemDetailByInstanceIDForViewer 在角色已穿装备与随身背包中按精确流水号查找并按查看者门派格式化物品详情
func (p *Player) FormatItemDetailByInstanceIDForViewer(id int64, viewerSect int8) (int32, string, bool) {
	protoID, desc, _, ok := p.FormatItemDetailSnapshotByInstanceID(id, viewerSect)
	return protoID, desc, ok
}

// FormatItemDetailByTemplateID 在角色已穿装备与随身背包中按模板编号查找并格式化物品详情
func (p *Player) FormatItemDetailByTemplateID(templateID int32) (int32, string, bool) {
	return p.FormatItemDetailByTemplateIDForViewer(templateID, p.effectiveSectCode())
}

// FormatItemDetailByTemplateIDForViewer 在角色已穿装备与随身背包中按模板编号查找并按查看者门派格式化物品详情
func (p *Player) FormatItemDetailByTemplateIDForViewer(templateID int32, viewerSect int8) (int32, string, bool) {
	if p == nil || templateID == 0 {
		return 0, "", false
	}
	normalizedTarget := config.NormalizeConsumableTemplateID(templateID)

	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		for _, it := range p.Equipment.Slots {
			if it != nil && config.NormalizeConsumableTemplateID(it.TemplateID) == normalizedTarget {
				protoID, desc := formatItemDetailSnapshot(it, viewerSect)
				p.Equipment.mu.RUnlock()
				return protoID, desc, true
			}
		}
		p.Equipment.mu.RUnlock()
	}

	if p.Bag != nil {
		p.Bag.mu.RLock()
		for _, it := range p.Bag.Slots {
			if it != nil && config.NormalizeConsumableTemplateID(it.TemplateID) == normalizedTarget {
				protoID, desc := formatItemDetailSnapshot(it, viewerSect)
				p.Bag.mu.RUnlock()
				return protoID, desc, true
			}
		}
		p.Bag.mu.RUnlock()
	}

	return 0, "", false
}

// AddBagItem 将物品放入随身背包首个未占用的空格
func (p *Player) AddBagItem(item *Item) (int16, error) {
	if p == nil || p.Bag == nil {
		return 0, fmt.Errorf("随身背包尚未就绪")
	}
	if item == nil {
		return 0, fmt.Errorf("物品为空")
	}

	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	capacity := p.Bag.Capacity
	if capacity <= 0 {
		capacity = DefaultBagCapacity
	}

	for i := int16(1); i <= capacity; i++ {
		if _, occupied := p.Bag.Slots[i]; !occupied {
			p.Bag.Slots[i] = item
			return i, nil
		}
	}
	return 0, fmt.Errorf("随身背包已满，无法容纳更多物品")
}

// 背包页签类型与扩容配置，对应客户端背包网格每行 9 格与各页签基础行数
const (
	BagSlotsPerRow         int16 = 9
	DefaultBagRows         int16 = 3
	DefaultBagCapacity     int16 = DefaultBagRows * BagSlotsPerRow
	MaxBagExpandCount      int8  = 3
	DefaultMaterialRows    int16 = 1
	MaxMaterialExpandCount int8  = 5

	BagTabMain     int8 = 1 // 随身背包页签
	BagTabMaterial int8 = 2 // 材料背包页签
	BagTabQuest    int8 = 4 // 任务背包页签
	BagTabTemp     int8 = 8 // 临时背包页签
)

var bagExpandCrystalCosts = [5]int32{20, 50, 100, 180, 300}

// BagExpandCode 返回客户端人物基础属性槽位 9 约定的背包扩容编码（百位为随身背包扩容次数，十位为材料背包扩容次数）
func (p *Player) BagExpandCode() int16 {
	if p == nil {
		return 0
	}
	p.mu.RLock()
	bagExp := p.BagExpandCount
	matExp := p.MaterialExpandCount
	p.mu.RUnlock()

	if bagExp < 0 {
		bagExp = 0
	} else if bagExp > MaxBagExpandCount {
		bagExp = MaxBagExpandCount
	}
	if matExp < 0 {
		matExp = 0
	} else if matExp > MaxMaterialExpandCount {
		matExp = MaxMaterialExpandCount
	}
	return int16(bagExp)*100 + int16(matExp)*10
}

// ExpandBagTab 按客户端背包页签类型校验上限、扣除仙晶并永久扩容对应背包容量
func (p *Player) ExpandBagTab(tabType int8) (cost int32, newCapacity int16, tabName string, err error) {
	if p == nil {
		return 0, 0, "", fmt.Errorf("角色尚未就绪")
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	switch tabType {
	case BagTabMain:
		if p.BagExpandCount < 0 {
			p.BagExpandCount = 0
		}
		if p.BagExpandCount >= MaxBagExpandCount {
			return 0, 0, "随身背包", fmt.Errorf("随身背包扩容已达上限")
		}
		cost = bagExpandCrystalCosts[p.BagExpandCount]
		if p.Wealth.ImmortalCrystals < cost {
			return 0, 0, "随身背包", fmt.Errorf("仙晶不足，本次扩容需要 %d 仙晶，当前仅有 %d 仙晶", cost, p.Wealth.ImmortalCrystals)
		}
		p.Wealth.ImmortalCrystals -= cost
		p.BagExpandCount++
		newCapacity = (DefaultBagRows + int16(p.BagExpandCount)) * BagSlotsPerRow
		if p.Bag != nil {
			p.Bag.mu.Lock()
			p.Bag.Capacity = newCapacity
			p.Bag.mu.Unlock()
		}
		return cost, newCapacity, "随身背包", nil

	case BagTabMaterial:
		if p.MaterialExpandCount < 0 {
			p.MaterialExpandCount = 0
		}
		if p.MaterialExpandCount >= MaxMaterialExpandCount {
			return 0, 0, "材料背包", fmt.Errorf("材料背包扩容已达上限")
		}
		cost = bagExpandCrystalCosts[p.MaterialExpandCount]
		if p.Wealth.ImmortalCrystals < cost {
			return 0, 0, "材料背包", fmt.Errorf("仙晶不足，本次扩容需要 %d 仙晶，当前仅有 %d 仙晶", cost, p.Wealth.ImmortalCrystals)
		}
		p.Wealth.ImmortalCrystals -= cost
		p.MaterialExpandCount++
		newCapacity = (DefaultMaterialRows + int16(p.MaterialExpandCount)) * BagSlotsPerRow
		return cost, newCapacity, "材料背包", nil

	case BagTabQuest, BagTabTemp:
		return 0, 0, "", fmt.Errorf("该背包页签已达扩容上限，无法继续扩容")

	default:
		return 0, 0, "", fmt.Errorf("未知的背包页签类型，无法扩容")
	}
}

// MoveBagItem 在角色随身背包中移动或互换两个槽位的物品
func (p *Player) MoveBagItem(fromGridSlot int16, toGridSlot int16, id1 int64, id2 int64) bool {
	if p == nil || p.Bag == nil {
		return false
	}
	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	fromKey := fromGridSlot + 1
	toKey := toGridSlot + 1

	if id1 > 0 {
		for slot, it := range p.Bag.Slots {
			if it != nil && (it.InstanceID == id1 || int32(it.InstanceID) == int32(id1)) {
				fromKey = slot
				break
			}
		}
	}

	item1, exists1 := p.Bag.Slots[fromKey]
	if !exists1 || item1 == nil {
		return false
	}

	var item2 *Item
	if id2 > 0 {
		for slot, it := range p.Bag.Slots {
			if it != nil && (it.InstanceID == id2 || int32(it.InstanceID) == int32(id2)) {
				toKey = slot
				item2 = it
				break
			}
		}
	} else {
		item2 = p.Bag.Slots[toKey]
	}

	p.Bag.Slots[toKey] = item1
	if item2 != nil {
		p.Bag.Slots[fromKey] = item2
	} else {
		delete(p.Bag.Slots, fromKey)
	}

	return true
}

// OrganizeBag 对随身背包进行紧凑重排，将有效物品归拢至靠前的连续槽位
func (p *Player) OrganizeBag() []*Item {
	if p == nil || p.Bag == nil {
		return nil
	}
	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	var items []*Item
	capacity := p.Bag.Capacity
	if capacity <= 0 {
		capacity = DefaultBagCapacity
	}
	for i := int16(1); i <= capacity; i++ {
		if it, ok := p.Bag.Slots[i]; ok && it != nil {
			items = append(items, it)
		}
	}

	p.Bag.Slots = make(map[int16]*Item)
	for idx, it := range items {
		p.Bag.Slots[int16(idx+1)] = it
	}

	return items
}

// RemoveBagItem 从角色随身背包中移除指定实例编号的物品，返回被移除的物品及原格位
func (p *Player) RemoveBagItem(instanceID int64) (*Item, int16, error) {
	if p == nil || p.Bag == nil {
		return nil, 0, fmt.Errorf("角色背包系统未就绪")
	}
	if instanceID <= 0 {
		return nil, 0, fmt.Errorf("随身背包中未找到该物品")
	}

	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	for bagSlot, it := range p.Bag.Slots {
		if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
			delete(p.Bag.Slots, bagSlot)
			return it, bagSlot, nil
		}
	}
	return nil, 0, fmt.Errorf("随身背包中未找到该物品")
}

// EquipItemFromBag 从随身背包中穿戴装备至对应装备栏位，若已有装备则自动替换回收至背包
func (p *Player) EquipItemFromBag(instanceID int64) (*Item, *Item, error) {
	if p == nil || p.Bag == nil || p.Equipment == nil {
		return nil, nil, fmt.Errorf("角色装备系统未就绪")
	}

	p.Bag.mu.Lock()
	var bagSlot int16 = -1
	var targetItem *Item
	for slot, it := range p.Bag.Slots {
		if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID) || it.TemplateID == int32(instanceID)) {
			bagSlot = slot
			targetItem = it
			break
		}
	}

	if targetItem == nil {
		p.Bag.mu.Unlock()
		return nil, nil, fmt.Errorf("随身背包中未找到该物品")
	}

	targetItem.SyncMetaFromTemplate()

	if targetItem.Slot <= 0 || targetItem.Slot > 17 {
		p.Bag.mu.Unlock()
		return nil, nil, fmt.Errorf("该物品不可作为装备穿戴")
	}

	if err := p.ValidateEquipRequirements(targetItem); err != nil {
		p.Bag.mu.Unlock()
		return nil, nil, err
	}

	delete(p.Bag.Slots, bagSlot)
	p.Bag.mu.Unlock()

	targetItem.CalculateScore()

	p.Equipment.mu.Lock()
	oldItem := p.Equipment.Slots[int16(targetItem.Slot)]
	p.Equipment.Slots[int16(targetItem.Slot)] = targetItem
	p.Equipment.mu.Unlock()

	if oldItem != nil {
		p.Bag.mu.Lock()
		p.Bag.Slots[bagSlot] = oldItem
		p.Bag.mu.Unlock()
	}

	p.RecalculateStats()
	return targetItem, oldItem, nil
}

// UnequipItemToBag 将已穿戴装备卸下并收回随身背包
func (p *Player) UnequipItemToBag(slot EquipSlot, instanceID int64) (*Item, error) {
	if p == nil || p.Bag == nil || p.Equipment == nil {
		return nil, fmt.Errorf("角色装备系统未就绪")
	}

	p.Bag.mu.RLock()
	bagCount := len(p.Bag.Slots)
	capVal := int(p.Bag.Capacity)
	p.Bag.mu.RUnlock()
	if bagCount >= capVal {
		return nil, fmt.Errorf("随身背包已满，请先清理包裹空间")
	}

	p.Equipment.mu.Lock()
	var targetItem *Item
	targetSlot := int16(slot)
	if targetSlot > 0 {
		targetItem = p.Equipment.Slots[targetSlot]
		if targetItem != nil && instanceID > 0 && targetItem.InstanceID != instanceID && int32(targetItem.InstanceID) != int32(instanceID) && targetItem.TemplateID != int32(instanceID) {
			targetItem = nil
		}
	}
	if targetItem == nil && instanceID > 0 {
		for s, it := range p.Equipment.Slots {
			if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID) || it.TemplateID == int32(instanceID)) {
				targetSlot = s
				targetItem = it
				break
			}
		}
	}

	if targetItem == nil {
		p.Equipment.mu.Unlock()
		return nil, fmt.Errorf("未找到穿戴在身的对应装备")
	}

	delete(p.Equipment.Slots, targetSlot)
	p.Equipment.mu.Unlock()

	if _, err := p.AddBagItem(targetItem); err != nil {
		p.Equipment.mu.Lock()
		p.Equipment.Slots[targetSlot] = targetItem
		p.Equipment.mu.Unlock()
		return nil, err
	}

	p.RecalculateStats()
	return targetItem, nil
}

func buildItemFromEquippedInfo(info npc.EquippedItemInfo) *Item {
	instID := info.InstanceID
	if instID <= 0 {
		instID = NextItemInstanceID()
	}
	item := &Item{
		InstanceID:    instID,
		TemplateID:    info.TemplateID,
		Name:          info.Name,
		Type:          ItemTypeEquip,
		Slot:          EquipSlot(info.Slot),
		EnhanceLevel:  info.EnhanceLevel,
		IsIdentified:  false,
		Durability:    200,
		MaxDurability: 200,
		Stats: CombatStats{
			MaxHP:   info.Stats.MaxHP,
			MaxMP:   info.Stats.MaxMP,
			PhysAtk: info.Stats.PhysAtk,
			PhysDef: info.Stats.PhysDef,
			MagAtk:  info.Stats.MagAtk,
			MagDef:  info.Stats.MagDef,
			Speed:   info.Stats.Speed,
		},
	}

	if tpl, ok := config.GetEquipmentTemplate(info.TemplateID); ok && tpl != nil {
		item.SyncMetaFromTemplate()
		if item.Quality <= 0 {
			item.Quality = config.ParseQualityTier(tpl.Quality)
		}
		if tpl.MaxDurability > 0 {
			item.MaxDurability = tpl.MaxDurability
			item.Durability = tpl.MaxDurability
		}
	} else {
		item.Quality = config.QualityCommon
	}
	return item
}

// EquipGear 满足 npc.PlayerBridge 接口，将购买或获得的装备装配上身，若已有旧装备则替换回背包
func (p *Player) EquipGear(info npc.EquippedItemInfo) error {
	item := buildItemFromEquippedInfo(info)
	if err := p.ValidateEquipRequirements(item); err != nil {
		return err
	}

	oldItem := p.EquipItem(item)
	if oldItem != nil {
		_, _ = p.AddBagItem(oldItem)
	}
	return nil
}

// AddBagGear 满足 npc.PlayerBridge 接口，将购买或获得的装备直接放入角色随身背包
func (p *Player) AddBagGear(info npc.EquippedItemInfo) error {
	item := buildItemFromEquippedInfo(info)
	item.CalculateScore()
	_, err := p.AddBagItem(item)
	return err
}

// AddBagConsumable 满足 npc.PlayerBridge 接口，将购买或获赠的消耗品/杂货叠加或拆堆放入随身背包
func (p *Player) AddBagConsumable(prototypeID int32, name string, count int32, description string) error {
	if count <= 0 {
		return nil
	}
	if p == nil || p.Bag == nil {
		return fmt.Errorf("随身背包尚未就绪")
	}

	prototypeID = config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(prototypeID))
	const defaultMaxStack int32 = 99
	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	capacity := p.Bag.Capacity
	if capacity <= 0 {
		capacity = DefaultBagCapacity
	}

	var partialStacks []*Item
	var freeRoom int64
	var emptySlots []int16
	for slot := int16(1); slot <= capacity; slot++ {
		it, exists := p.Bag.Slots[slot]
		if !exists || it == nil {
			emptySlots = append(emptySlots, slot)
			freeRoom += int64(defaultMaxStack)
			continue
		}
		if it.Type == ItemTypeEquip || it.Slot != EquipSlotNone || config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(it.TemplateID)) != prototypeID {
			continue
		}
		maxStack := it.MaxStack
		if maxStack <= 0 {
			maxStack = defaultMaxStack
		}
		if it.Count < maxStack {
			partialStacks = append(partialStacks, it)
			freeRoom += int64(maxStack - it.Count)
		}
	}

	if freeRoom < int64(count) {
		return fmt.Errorf("随身背包已满，无法容纳更多物品")
	}

	remain := count
	for _, it := range partialStacks {
		if remain <= 0 {
			break
		}
		it.TemplateID = prototypeID
		if config.IsGemTemplateID(prototypeID) {
			it.Type = ItemTypeGeneral
		}
		maxStack := it.MaxStack
		if maxStack <= 0 {
			maxStack = defaultMaxStack
			it.MaxStack = maxStack
		}
		add := maxStack - it.Count
		if add > remain {
			add = remain
		}
		it.Count += add
		remain -= add
	}

	itemType := ItemTypeConsumable
	if config.IsGemTemplateID(prototypeID) {
		itemType = ItemTypeGeneral
	}
	for _, slot := range emptySlots {
		if remain <= 0 {
			break
		}
		stackCnt := remain
		if stackCnt > defaultMaxStack {
			stackCnt = defaultMaxStack
		}
		item := &Item{
			InstanceID: NextItemInstanceID(),
			TemplateID: prototypeID,
			Name:       name,
			Type:       itemType,
			Slot:       EquipSlotNone,
			Count:      stackCnt,
			MaxStack:   defaultMaxStack,
		}
		if spec, ok := config.GetPotionSpec(prototypeID); ok && spec != nil {
			item.Stats.MaxHP = spec.RestoreHP
			item.Stats.MaxMP = spec.RestoreMP
		} else if prototypeID == 1000001 || strings.Contains(name, "金创药") {
			item.Stats.MaxHP = 300
		} else if prototypeID == 1000002 || strings.Contains(name, "回气丹") {
			item.Stats.MaxMP = 150
		}
		if description != "" {
			item.Ext = map[string]any{"description": description}
		}
		p.Bag.Slots[slot] = item
		remain -= stackCnt
	}
	return nil
}

// resolveConsumableRestore 解析消耗品单次使用可恢复的气血与法力数值
func resolveConsumableRestore(item *Item) (hpGain, mpGain int32) {
	if item == nil {
		return 0, 0
	}
	hpGain = item.Stats.MaxHP
	mpGain = item.Stats.MaxMP
	if hpGain <= 0 && mpGain <= 0 {
		if spec, ok := config.GetPotionSpec(item.TemplateID); ok && spec != nil {
			hpGain = spec.RestoreHP
			mpGain = spec.RestoreMP
		}
	}
	if hpGain <= 0 && strings.Contains(item.Name, "金创药") {
		hpGain = 300
	}
	if mpGain <= 0 && strings.Contains(item.Name, "回气丹") {
		mpGain = 150
	}
	return hpGain, mpGain
}

// ConsumeBagConsumableWithSync 在随身背包中按流水号或模板编号消耗一件非装备消耗品，并返回剩余数量与客户端网格槽位索引
func (p *Player) ConsumeBagConsumableWithSync(id int64) (*Item, int16, int16, bool) {
	if p == nil || p.Bag == nil || id <= 0 {
		return nil, 0, 0, false
	}

	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	consumeAt := func(slot int16, it *Item) (*Item, int16, int16, bool) {
		remaining := int16(0)
		if it.Count > 1 {
			it.Count--
			remaining = int16(it.Count)
		} else {
			delete(p.Bag.Slots, slot)
		}
		gridSlot := slot - 1
		if gridSlot < 0 {
			gridSlot = 0
		}
		return it, remaining, gridSlot, true
	}

	for slot, it := range p.Bag.Slots {
		if it == nil || it.Type == ItemTypeEquip || it.Slot != EquipSlotNone {
			continue
		}
		if it.InstanceID == id || int32(it.InstanceID) == int32(id) {
			return consumeAt(slot, it)
		}
	}
	for slot, it := range p.Bag.Slots {
		if it == nil || it.Type == ItemTypeEquip || it.Slot != EquipSlotNone {
			continue
		}
		if it.TemplateID == int32(id) {
			return consumeAt(slot, it)
		}
	}
	return nil, 0, 0, false
}

// ConsumeBagConsumable 在随身背包中按流水号或模板编号检索并消耗一件非装备消耗品
func (p *Player) ConsumeBagConsumable(id int64) (*Item, bool) {
	it, _, _, ok := p.ConsumeBagConsumableWithSync(id)
	return it, ok
}

// ConsumableUseResult 描述单次或批量使用随身背包消耗品后的数值变化与剩余堆叠信息
type ConsumableUseResult struct {
	Item              *Item
	UsedCount         int32
	HPRestored        int32
	MPRestored        int32
	CultivationGained int32
	AuraGained        int32
	Remaining         int16
	GridSlot          int16
}

func addInt32Clamped(cur int32, delta int64) (nextVal, gained int32) {
	if delta <= 0 {
		return cur, 0
	}
	sum := int64(cur) + delta
	if sum > math.MaxInt32 {
		sum = math.MaxInt32
	}
	if sum < int64(cur) {
		return cur, 0
	}
	return int32(sum), int32(sum - int64(cur))
}

// UseBagConsumable 在非战斗状态下使用 1 个随身背包中的药品或修为灵气类消耗品
func (p *Player) UseBagConsumable(instanceID int64) (ConsumableUseResult, error) {
	return p.UseBagConsumableCount(instanceID, 1)
}

// UseBagConsumableCount 在非战斗状态下按指定数量使用随身背包中的消耗品
func (p *Player) UseBagConsumableCount(instanceID int64, count int32) (ConsumableUseResult, error) {
	var res ConsumableUseResult
	if p == nil || p.Bag == nil || instanceID <= 0 {
		return res, fmt.Errorf("未找到要使用的物品")
	}
	if count <= 0 {
		return res, fmt.Errorf("使用数量必须大于 0")
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	var (
		targetSlot int16
		targetItem *Item
	)
	for slot, it := range p.Bag.Slots {
		if it == nil || it.Type != ItemTypeConsumable || it.Slot != EquipSlotNone {
			continue
		}
		if it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID) {
			targetSlot = slot
			targetItem = it
			break
		}
	}
	if targetItem == nil {
		return res, fmt.Errorf("该物品无法直接使用")
	}
	if count > targetItem.Count {
		return res, fmt.Errorf("背包中【%s】数量不足（当前仅有 %d 个）", targetItem.Name, targetItem.Count)
	}

	usedCount := count
	if spec, ok := config.GetPotionSpec(targetItem.TemplateID); ok && spec != nil && (spec.GainCultivation > 0 || spec.GainAura > 0) && spec.RestoreHP <= 0 && spec.RestoreMP <= 0 {
		cultDelta := int64(spec.GainCultivation) * int64(usedCount)
		auraDelta := int64(spec.GainAura) * int64(usedCount)
		p.Wealth.Cultivation, res.CultivationGained = addInt32Clamped(p.Wealth.Cultivation, cultDelta)
		p.Wealth.Aura, res.AuraGained = addInt32Clamped(p.Wealth.Aura, auraDelta)
		if res.CultivationGained <= 0 && res.AuraGained <= 0 {
			return res, fmt.Errorf("当前数值已达上限，无需使用【%s】", targetItem.Name)
		}
	} else {
		if usedCount > 1 {
			return res, fmt.Errorf("【%s】暂不支持批量使用", targetItem.Name)
		}
		hpGain, mpGain := resolveConsumableRestore(targetItem)
		if hpGain <= 0 && mpGain <= 0 {
			return res, fmt.Errorf("【%s】无法直接使用", targetItem.Name)
		}

		maxHP := p.TotalStats.MaxHP
		maxMP := p.TotalStats.MaxMP
		if hpGain > 0 && maxHP > p.HP {
			res.HPRestored = hpGain
			if p.HP+res.HPRestored > maxHP {
				res.HPRestored = maxHP - p.HP
			}
		}
		if mpGain > 0 && maxMP > p.MP {
			res.MPRestored = mpGain
			if p.MP+res.MPRestored > maxMP {
				res.MPRestored = maxMP - p.MP
			}
		}
		if res.HPRestored <= 0 && res.MPRestored <= 0 {
			return res, fmt.Errorf("当前气血和法力已满，无需使用【%s】", targetItem.Name)
		}

		p.HP += res.HPRestored
		p.MP += res.MPRestored
	}

	remaining := int16(0)
	if targetItem.Count > usedCount {
		targetItem.Count -= usedCount
		remaining = int16(targetItem.Count)
	} else {
		delete(p.Bag.Slots, targetSlot)
	}
	gridSlot := targetSlot - 1
	if gridSlot < 0 {
		gridSlot = 0
	}
	res.Item = targetItem
	res.UsedCount = usedCount
	res.Remaining = remaining
	res.GridSlot = gridSlot
	return res, nil
}

func (p *Player) dailyClaimCountLocked(key string) int {
	if p.ExtData == nil {
		return 0
	}
	raw, ok := p.ExtData["daily_claims"]
	if !ok || raw == nil {
		return 0
	}
	switch claims := raw.(type) {
	case map[string]int:
		return claims[key]
	case map[string]any:
		switch val := claims[key].(type) {
		case float64:
			return int(val)
		case int:
			return val
		case int64:
			return int(val)
		}
	}
	return 0
}

// CanClaimDailyReward 满足 npc.PlayerBridge 接口，校验今日在该 NPC 处的领取次数是否未达上限
func (p *Player) CanClaimDailyReward(npcID int32, maxDaily int) bool {
	if p == nil || maxDaily <= 0 {
		return true
	}
	p.mu.RLock()
	defer p.mu.RUnlock()

	key := fmt.Sprintf("%s:%d", time.Now().Format("2006-01-02"), npcID)
	return p.dailyClaimCountLocked(key) < maxDaily
}

// RecordDailyRewardClaim 满足 npc.PlayerBridge 接口，记录角色今日在该 NPC 处领取奖励的次数
func (p *Player) RecordDailyRewardClaim(npcID int32) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.ExtData == nil {
		p.ExtData = make(map[string]any)
	}
	key := fmt.Sprintf("%s:%d", time.Now().Format("2006-01-02"), npcID)
	claims := make(map[string]int)
	switch existing := p.ExtData["daily_claims"].(type) {
	case map[string]int:
		for k, v := range existing {
			claims[k] = v
		}
	case map[string]any:
		for k, v := range existing {
			switch val := v.(type) {
			case float64:
				claims[k] = int(val)
			case int:
				claims[k] = val
			case int64:
				claims[k] = int(val)
			}
		}
	}
	claims[key]++
	p.ExtData["daily_claims"] = claims
}

// GetFirstGear 满足 npc.PlayerBridge 接口，获取穿戴的首件装备简明信息
func (p *Player) GetFirstGear() (*npc.EquippedItemInfo, bool) {
	it, ok := p.GetFirstEquippedItem()
	if !ok || it == nil {
		return nil, false
	}
	stats := it.GetTotalStats()
	return &npc.EquippedItemInfo{
		InstanceID:   it.InstanceID,
		TemplateID:   it.TemplateID,
		Name:         it.Name,
		Slot:         int8(it.Slot),
		EnhanceLevel: it.EnhanceLevel,
		Score:        it.Score,
		Stats: npc.CombatStats{
			MaxHP:   stats.MaxHP,
			MaxMP:   stats.MaxMP,
			PhysAtk: stats.PhysAtk,
			PhysDef: stats.PhysDef,
			MagAtk:  stats.MagAtk,
			MagDef:  stats.MagDef,
			Speed:   stats.Speed,
		},
	}, true
}

// EnhanceGear 满足 npc.PlayerBridge 接口；装备追加与强化功能已关闭，直接返回错误
func (p *Player) EnhanceGear() (*npc.EquippedItemInfo, error) {
	return nil, fmt.Errorf("装备追加与强化功能已关闭")
}

// GetCombatPower 返回角色综合战斗力
func (p *Player) GetCombatPower() int32 {
	return p.CalculateCombatPower()
}



func (pm *PlayerManager) GetPlayer(accountID int64) (*Player, bool) {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	p, ok := pm.players[accountID]
	return p, ok
}
