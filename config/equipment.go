package config

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// 装备品质阶位常量，依次对应客户端凡品至仙品的五个品级
const (
	QualityCommon    int8 = 1
	QualityGood      int8 = 2
	QualityFine      int8 = 3
	QualityExquisite int8 = 4
	QualityImmortal  int8 = 5

	DefaultQualityPctPerStep  = 7.0
	DefaultUpgradePctPerLevel = 13.0

	// 鉴定资质档位名称常量
	QualTierFine      = "精良"
	QualTierGood      = "优质"
	QualTierExcellent = "卓越"
	QualTierPerfect   = "完美"

	// 物理与法术职业组门派编码，用于区分四物理派与四法术派共享装备
	SectGroupPhysical int8 = 101
	SectGroupMagic    int8 = 102
)

// QualificationEntry 描述装备鉴定后单条属性的资质档位与百分比加成
type QualificationEntry struct {
	StatKey  string `json:"stat_key"`  // 属性标识键（phys_atk, mag_atk, phys_def, mag_def, max_hp, max_mp, speed, hit, dodge, crit）
	StatName string `json:"stat_name"` // 详情面板展示名（攻击、法攻、物防、法防、气血、法力、速度、命中、闪避、暴击）
	TierName string `json:"tier_name"` // 资质档位名称（精良、优质、卓越、完美）
	Percent  int16  `json:"percent"`   // 百分比数值，如 18 表示 +18%
}

// EquipmentComputedStats 描述经由品质阶位与强化等级实时折算后的装备战斗属性
type EquipmentComputedStats struct {
	PhysAtk int32
	MagAtk  int32
	PhysDef int32
	MagDef  int32
	MaxHP   int32
	MaxMP   int32
	Speed   int32
	Hit     int32
	Dodge   int32
	Crit    int32
}

// EquipmentTemplate 定义装备模板的核心静态属性、成长系数与升级升阶关系
type EquipmentTemplate struct {
	TemplateID         int32   // 模板编号
	Name               string  // 装备名称
	PartName           string  // 部位名称（武器、衣服、头部等）
	Slot               int8    // 对应客户端穿戴槽位
	RequiredLevel      int16   // 穿戴需求等级
	RequiredSect       string  // 门派限制，空或“通用”表示无限制
	Quality            string  // 默认品质名称（凡品、良品、上品、精品、仙品）
	MaxDurability      int16   // 耐久上限
	PhysAtk            int32   // 凡品基准物理攻击
	MagAtk             int32   // 凡品基准法术攻击
	PhysDef            int32   // 凡品基准物理防御
	MagDef             int32   // 凡品基准法术防御
	MaxHP              int32   // 凡品基准生命上限
	MaxMP              int32   // 凡品基准法力上限
	Speed              int32   // 凡品基准出手速度
	Hit                int32   // 凡品基准命中加成
	Dodge              int32   // 凡品基准闪避加成
	Crit               int32   // 凡品基准暴击加成
	SpecialEffects     string  // 特效标签，多个以逗号隔开
	SpecialSkills      string  // 特技标签，多个以逗号隔开
	PriceCrystal       int32   // 仙晶参考售价
	PriceSilver        int64   // 银两参考售价
	Description        string  // 物品背景描述
	NextTemplateID     int32   // 升阶至下一等级段对应的模板编号
	QualityPctPerStep  float64 // 每提升一个品质阶位增加的百分比
	QualityFlatAtkDef  int32   // 每提升一个品质阶位叠加的固定攻防点数
	QualityFlatHPMP    int32   // 每提升一个品质阶位叠加的固定血蓝点数
	QualityFlatSub     int32   // 每提升一个品质阶位叠加的固定速度命中闪避暴击点数
	UpgradePctPerLevel float64 // 每次升级（强化加一）增加的百分比
	UpgradeFlatAtkDef  int32   // 每次升级叠加的固定攻防点数
	UpgradeFlatHPMP    int32   // 每次升级叠加的固定血蓝点数
	UpgradeFlatSub     int32   // 每次升级叠加的固定速度命中闪避暴击点数
}

var (
	equipMu               sync.RWMutex
	equipmentTemplates    = make(map[int32]*EquipmentTemplate)
	equipmentTemplateList []*EquipmentTemplate
	lastLoadedEquipCSV    string
	lastLoadedEquipMod    time.Time
)

// ParseQualityTier 将品质中文名称或数字文本解析为标准品质阶位（1 至 5）
func ParseQualityTier(quality string) int8 {
	q := strings.TrimSpace(quality)
	switch q {
	case "凡品", "1":
		return QualityCommon
	case "良品", "2":
		return QualityGood
	case "上品", "3":
		return QualityFine
	case "精品", "极品", "4":
		return QualityExquisite
	case "仙品", "神品", "5":
		return QualityImmortal
	default:
		return QualityCommon
	}
}

// QualityTierName 返回品质阶位对应的官方中文名称
func QualityTierName(tier int8) string {
	switch tier {
	case QualityGood:
		return "良品"
	case QualityFine:
		return "上品"
	case QualityExquisite:
		return "精品"
	case QualityImmortal:
		return "仙品"
	default:
		return "凡品"
	}
}

// QualityColorTag 返回客户端富文本中与品质匹配的配色控制符
func QualityColorTag(tier int8) string {
	switch tier {
	case QualityGood:
		return "*3"
	case QualityFine:
		return "*4"
	case QualityExquisite:
		return "*7"
	case QualityImmortal:
		return "*5"
	default:
		return "*0"
	}
}

// RollQualificationTier 根据装备品质抽取单次鉴定的统一资质档位，同件装备的所有属性共用该档位
func RollQualificationTier(qualityTier int8) string {
	roll := rand.IntN(100)
	if qualityTier >= QualityImmortal {
		if roll < 5 {
			return QualTierPerfect
		}
		if roll < 75 {
			return QualTierExcellent
		}
		return QualTierGood
	}
	if qualityTier == QualityExquisite {
		if roll < 5 {
			return QualTierExcellent
		}
		if roll < 75 {
			return QualTierGood
		}
		return QualTierFine
	}
	if roll < 50 {
		return QualTierGood
	}
	return QualTierFine
}

// RollQualificationPercentForTier 在指定资质档位对应的区间内抽取属性加成百分比
func RollQualificationPercentForTier(tierName string) int16 {
	switch tierName {
	case QualTierPerfect:
		return int16(17 + rand.IntN(4))
	case QualTierExcellent:
		return int16(13 + rand.IntN(4))
	case QualTierGood:
		return int16(9 + rand.IntN(4))
	default:
		return int16(5 + rand.IntN(4))
	}
}

func isValidQualificationPercentForTier(tierName string, pct int16) bool {
	switch tierName {
	case QualTierPerfect:
		return pct >= 17 && pct <= 20
	case QualTierExcellent:
		return pct >= 13 && pct <= 16
	case QualTierGood:
		return pct >= 9 && pct <= 12
	case QualTierFine:
		return pct >= 5 && pct <= 8
	default:
		return false
	}
}

// RollSingleQualification 根据装备当前品质抽取单条属性的资质档位与百分比数值
func RollSingleQualification(qualityTier int8) (string, int16) {
	tierName := RollQualificationTier(qualityTier)
	return tierName, RollQualificationPercentForTier(tierName)
}

type qualStatDescriptor struct {
	key  string
	name string
	val  int32
}

func collectQualBaseStats(stats EquipmentComputedStats) []qualStatDescriptor {
	candidates := []qualStatDescriptor{
		{key: "phys_atk", name: "攻击", val: stats.PhysAtk},
		{key: "mag_atk", name: "法攻", val: stats.MagAtk},
		{key: "phys_def", name: "物防", val: stats.PhysDef},
		{key: "mag_def", name: "法防", val: stats.MagDef},
		{key: "max_hp", name: "气血", val: stats.MaxHP},
		{key: "max_mp", name: "法力", val: stats.MaxMP},
		{key: "speed", name: "速度", val: stats.Speed},
		{key: "hit", name: "命中", val: stats.Hit},
		{key: "dodge", name: "闪避", val: stats.Dodge},
		{key: "crit", name: "暴击", val: stats.Crit},
	}
	out := make([]qualStatDescriptor, 0, len(candidates))
	for _, c := range candidates {
		if c.val > 0 {
			out = append(out, c)
		}
	}
	return out
}

// CanAppraise 返回当前装备是否支持资质鉴定（羽翼类装备不参与资质鉴定）
func (t *EquipmentTemplate) CanAppraise() bool {
	if t == nil {
		return false
	}
	if t.Slot == 17 {
		return false
	}
	part := strings.TrimSpace(t.PartName)
	return part != "羽毛" && part != "羽翼"
}

// RollQualifications 为当前装备模板的所有非零基础属性抽取统一档位的一组鉴定资质
func (t *EquipmentTemplate) RollQualifications(qualityTier int8) []QualificationEntry {
	if !t.CanAppraise() {
		return nil
	}
	descriptors := collectQualBaseStats(t.ComputeStats(qualityTier, 0))
	if len(descriptors) == 0 {
		return nil
	}
	sharedTier := RollQualificationTier(qualityTier)
	result := make([]QualificationEntry, 0, len(descriptors))
	for _, desc := range descriptors {
		result = append(result, QualificationEntry{
			StatKey:  desc.key,
			StatName: desc.name,
			TierName: sharedTier,
			Percent:  RollQualificationPercentForTier(sharedTier),
		})
	}
	return result
}

// AdaptQualifications 在已鉴定装备升级换阶后保持所有属性处于同一资质档位，并为新增属性补全同档位资质
func (t *EquipmentTemplate) AdaptQualifications(qualityTier int8, existing []QualificationEntry) []QualificationEntry {
	if !t.CanAppraise() {
		return nil
	}
	descriptors := collectQualBaseStats(t.ComputeStats(qualityTier, 0))
	if len(descriptors) == 0 {
		return nil
	}

	sharedTier := ""
	existingByKey := make(map[string]QualificationEntry, len(existing))
	for _, entry := range existing {
		if sharedTier == "" && isValidQualificationPercentForTier(entry.TierName, entry.Percent) {
			sharedTier = entry.TierName
		}
		if entry.StatKey != "" && entry.Percent > 0 {
			existingByKey[entry.StatKey] = entry
		}
	}
	if sharedTier == "" {
		sharedTier = RollQualificationTier(qualityTier)
	}

	result := make([]QualificationEntry, 0, len(descriptors))
	for _, desc := range descriptors {
		if prev, ok := existingByKey[desc.key]; ok {
			prev.StatName = desc.name
			prev.TierName = sharedTier
			if !isValidQualificationPercentForTier(sharedTier, prev.Percent) {
				prev.Percent = RollQualificationPercentForTier(sharedTier)
			}
			result = append(result, prev)
			continue
		}
		result = append(result, QualificationEntry{
			StatKey:  desc.key,
			StatName: desc.name,
			TierName: sharedTier,
			Percent:  RollQualificationPercentForTier(sharedTier),
		})
	}
	return result
}

// IsPhysicalSect 判断门派编号是否属于物理职业（无双城、影舞门、碧云宫、蜀山派）
func IsPhysicalSect(sectCode int8) bool {
	return sectCode >= 1 && sectCode <= 4
}

// IsMagicSect 判断门派编号是否属于法术职业（昆仑派、蓬莱派、星魂殿、天玄宗）
func IsMagicSect(sectCode int8) bool {
	return sectCode >= 5 && sectCode <= 8
}

// ParseSectCode 将门派名称解析为服务端内部门派编码（0 表示通用，1 至 8 为单门派，101/102 为物理/法术职业组）
func ParseSectCode(sect string) int8 {
	s := strings.TrimSpace(sect)
	if s == "" || s == "通用" || s == "不限" {
		return 0
	}

	physHits := 0
	for _, kw := range []string{"无双", "影舞", "碧云", "蜀山"} {
		if strings.Contains(s, kw) {
			physHits++
		}
	}
	magHits := 0
	for _, kw := range []string{"昆仑", "蓬莱", "星魂", "天玄"} {
		if strings.Contains(s, kw) {
			magHits++
		}
	}
	if strings.Contains(s, "物理") || (physHits >= 2 && magHits == 0) {
		return SectGroupPhysical
	}
	if strings.Contains(s, "法术") || strings.Contains(s, "法系") || (magHits >= 2 && physHits == 0) {
		return SectGroupMagic
	}

	switch {
	case strings.Contains(s, "无双"):
		return 1
	case strings.Contains(s, "影舞"):
		return 2
	case strings.Contains(s, "碧云"):
		return 3
	case strings.Contains(s, "蜀山"):
		return 4
	case strings.Contains(s, "昆仑"):
		return 5
	case strings.Contains(s, "蓬莱"):
		return 6
	case strings.Contains(s, "星魂"):
		return 7
	case strings.Contains(s, "天玄"):
		return 8
	default:
		if v, err := strconv.Atoi(s); err == nil {
			if (v >= 0 && v <= 8) || v == int(SectGroupPhysical) || v == int(SectGroupMagic) {
				return int8(v)
			}
		}
		return 0
	}
}

// CanSectEquip 判断指定门派角色是否允许穿戴目标门派限制的装备
func CanSectEquip(requiredSect int8, playerSect int8) bool {
	if requiredSect == 0 || playerSect == 0 {
		return true
	}
	if requiredSect == SectGroupPhysical {
		return IsPhysicalSect(playerSect)
	}
	if requiredSect == SectGroupMagic {
		return IsMagicSect(playerSect)
	}
	return requiredSect == playerSect
}

// SectDisplayName 根据门派或职业组编码返回规范展示名称
func SectDisplayName(sectCode int8) string {
	switch sectCode {
	case 1:
		return "无双城"
	case 2:
		return "影舞门"
	case 3:
		return "碧云宫"
	case 4:
		return "蜀山派"
	case 5:
		return "昆仑派"
	case 6:
		return "蓬莱派"
	case 7:
		return "星魂殿"
	case 8:
		return "天玄宗"
	case SectGroupPhysical:
		return "物理门派（无双城/影舞门/碧云宫/蜀山派）"
	case SectGroupMagic:
		return "法术门派（昆仑派/蓬莱派/星魂殿/天玄宗）"
	default:
		return "通用"
	}
}

// RequiredSectDetailText 返回物品详情界面展示的门派限制文案，通用装备返回空字符串
func RequiredSectDetailText(requiredSect string) string {
	code := ParseSectCode(requiredSect)
	switch code {
	case 0:
		return ""
	case SectGroupPhysical:
		return "无双城 影舞门 碧云宫 蜀山派"
	case SectGroupMagic:
		return "昆仑派 蓬莱派 星魂殿 天玄宗"
	default:
		trimmed := strings.TrimSpace(requiredSect)
		if trimmed != "" && trimmed != "通用" && trimmed != "不限" {
			return trimmed
		}
		return SectDisplayName(code)
	}
}

// SectDetailColorTag 返回物品详情中门派限制文案的颜色控制符（本门派可穿戴为白色 *0，跨门派禁止穿戴为红色 *2）
func SectDetailColorTag(requiredSect int8, viewerSect int8) string {
	if requiredSect > 0 && viewerSect > 0 && !CanSectEquip(requiredSect, viewerSect) {
		return "*2"
	}
	return "*0"
}

// FormatSectDetailValueForViewer 按查看者门派将装备门派限制中的各个门派名分别着色，所属门派标白 (*0)，其余门派标红 (*2)
func FormatSectDetailValueForViewer(requiredSect string, viewerSect int8) string {
	sectText := RequiredSectDetailText(requiredSect)
	if sectText == "" {
		return ""
	}
	if viewerSect <= 0 {
		return "*0" + sectText
	}
	parts := strings.Fields(sectText)
	if len(parts) == 0 {
		return "*0" + sectText
	}
	var b strings.Builder
	curTag := ""
	for i, name := range parts {
		if i > 0 {
			b.WriteByte(' ')
		}
		partCode := ParseSectCode(name)
		tag := "*2"
		if partCode == 0 || partCode == viewerSect {
			tag = "*0"
		}
		if tag != curTag {
			b.WriteString(tag)
			curTag = tag
		}
		b.WriteString(name)
	}
	return b.String()
}

// ApplyViewerSectColor 按查看者门派将已格式化的物品详情中的门派颜色控制符切换为逐门派标白或标红
func ApplyViewerSectColor(desc string, requiredSect int8, viewerSect int8) string {
	if desc == "" || requiredSect <= 0 {
		return desc
	}
	const prefix = "*9门派："
	idx := strings.Index(desc, prefix)
	if idx == -1 {
		return desc
	}
	sectVal := FormatSectDetailValueForViewer(SectDisplayName(requiredSect), viewerSect)
	if sectVal == "" {
		return desc
	}
	end := len(desc)
	if nextSep := strings.IndexByte(desc[idx:], '_'); nextSep != -1 {
		end = idx + nextSep
	}
	return desc[:idx] + prefix + sectVal + desc[end:]
}

// ClientPrototypeID 将标准装备模板编号与当前品质合成为客户端识别的品质外观编号
// 天问客户端依据万位数字 5 至 9 绘制白、绿、蓝、紫、橙金边框
func ClientPrototypeID(templateID int32, qualityTier int8) int32 {
	if templateID < 10000000 {
		return templateID
	}
	if qualityTier < QualityCommon {
		qualityTier = QualityCommon
	}
	if qualityTier > QualityImmortal {
		qualityTier = QualityImmortal
	}
	curDigit := (templateID / 10000) % 10
	if curDigit < 5 || curDigit > 9 {
		return templateID
	}
	targetDigit := int32(4 + qualityTier)
	return templateID + (targetDigit-curDigit)*10000
}

// ComputeStats 根据指定品质阶位与强化等级计算装备的最终战斗属性
func (t *EquipmentTemplate) ComputeStats(qualityTier int8, enhanceLevel int16) EquipmentComputedStats {
	if t == nil {
		return EquipmentComputedStats{}
	}

	baseTier := ParseQualityTier(t.Quality)
	if qualityTier < QualityCommon {
		qualityTier = baseTier
	}
	if qualityTier > QualityImmortal {
		qualityTier = QualityImmortal
	}
	if enhanceLevel < 0 {
		enhanceLevel = 0
	}

	qSteps := int(qualityTier) - int(baseTier)
	qRate := 1.0 + float64(qSteps)*(t.QualityPctPerStep/100.0)
	if qRate < 0.1 {
		qRate = 0.1
	}

	uRate := 1.0 + float64(enhanceLevel)*(t.UpgradePctPerLevel/100.0)
	if uRate < 0.1 {
		uRate = 0.1
	}

	calcAttr := func(base int32, qFlat int32, uFlat int32) int32 {
		if base <= 0 {
			return 0
		}
		qVal := int32(math.Round(float64(base)*qRate)) + int32(qSteps)*qFlat
		if qVal < 1 {
			qVal = 1
		}
		if enhanceLevel == 0 {
			return qVal
		}
		finalVal := int32(math.Round(float64(qVal)*uRate)) + int32(enhanceLevel)*uFlat
		if finalVal < 1 {
			finalVal = 1
		}
		return finalVal
	}

	return EquipmentComputedStats{
		PhysAtk: calcAttr(t.PhysAtk, t.QualityFlatAtkDef, t.UpgradeFlatAtkDef),
		MagAtk:  calcAttr(t.MagAtk, t.QualityFlatAtkDef, t.UpgradeFlatAtkDef),
		PhysDef: calcAttr(t.PhysDef, t.QualityFlatAtkDef, t.UpgradeFlatAtkDef),
		MagDef:  calcAttr(t.MagDef, t.QualityFlatAtkDef, t.UpgradeFlatAtkDef),
		MaxHP:   calcAttr(t.MaxHP, t.QualityFlatHPMP, t.UpgradeFlatHPMP),
		MaxMP:   calcAttr(t.MaxMP, t.QualityFlatHPMP, t.UpgradeFlatHPMP),
		Speed:   calcAttr(t.Speed, t.QualityFlatSub, t.UpgradeFlatSub),
		Hit:     calcAttr(t.Hit, t.QualityFlatSub, t.UpgradeFlatSub),
		Dodge:   calcAttr(t.Dodge, t.QualityFlatSub, t.UpgradeFlatSub),
		Crit:    calcAttr(t.Crit, t.QualityFlatSub, t.UpgradeFlatSub),
	}
}

// FormatDetailDescription 构建使用模板默认品质与指定强化的富文本详情（OpCode 1032）
func (t *EquipmentTemplate) FormatDetailDescription(enhanceLevel int16, currentDurability int16) string {
	return t.FormatDetailDescriptionForItem(ParseQualityTier(t.Quality), enhanceLevel, currentDurability)
}

// FormatDetailDescriptionForItem 根据指定品质阶位与强化等级构建客户端详情展示文本（OpCode 1032）
func (t *EquipmentTemplate) FormatDetailDescriptionForItem(qualityTier int8, enhanceLevel int16, currentDurability int16) string {
	return t.FormatDetailDescriptionFull(qualityTier, enhanceLevel, currentDurability, true, nil)
}

// FormatDetailDescriptionFull 构建包含装备基础属性、鉴定状态与资质词条的完整物品信息文本（OpCode 1032）
func (t *EquipmentTemplate) FormatDetailDescriptionFull(qualityTier int8, enhanceLevel int16, currentDurability int16, isIdentified bool, qualifications []QualificationEntry) string {
	return t.FormatDetailDescriptionWithSockets(qualityTier, enhanceLevel, currentDurability, isIdentified, qualifications, 0, nil)
}

// FormatDetailDescriptionWithSockets 构建包含装备基础属性、鉴定资质与凹槽宝石信息的完整物品信息文本（OpCode 1032）
func (t *EquipmentTemplate) FormatDetailDescriptionWithSockets(qualityTier int8, enhanceLevel int16, currentDurability int16, isIdentified bool, qualifications []QualificationEntry, socketCount int8, sockets []SocketEntry) string {
	return t.FormatDetailDescriptionForViewer(qualityTier, enhanceLevel, currentDurability, isIdentified, qualifications, socketCount, sockets, 0)
}

// FormatDetailDescriptionForViewer 按查看者门派编码构建装备详情文本，匹配门派的限制文案显示白色，其余门派显示红色
func (t *EquipmentTemplate) FormatDetailDescriptionForViewer(qualityTier int8, enhanceLevel int16, currentDurability int16, isIdentified bool, qualifications []QualificationEntry, socketCount int8, sockets []SocketEntry, viewerSect int8) string {
	if qualityTier < QualityCommon {
		qualityTier = ParseQualityTier(t.Quality)
	}
	if qualityTier > QualityImmortal {
		qualityTier = QualityImmortal
	}

	lines := make([]string, 0, 22)
	colorTag := QualityColorTag(qualityTier)
	qualityName := QualityTierName(qualityTier)

	title := t.Name
	if enhanceLevel > 0 {
		title = fmt.Sprintf("+%d %s", enhanceLevel, t.Name)
	}
	lines = append(lines, title)

	lines = append(lines, "*9位置：*0"+t.PartName)
	lines = append(lines, "*9品质："+colorTag+qualityName)
	lines = append(lines, fmt.Sprintf("*9等级：*0%d", t.RequiredLevel))

	if sectVal := FormatSectDetailValueForViewer(t.RequiredSect, viewerSect); sectVal != "" {
		lines = append(lines, "*9门派："+sectVal)
	}

	dur := currentDurability
	if dur <= 0 {
		dur = t.MaxDurability
	}
	lines = append(lines, fmt.Sprintf("*9耐久：*0%d/%d", dur, t.MaxDurability))

	hasAttrHeader := false
	appendAttribute := func(name string, val int32) {
		if val == 0 {
			return
		}
		sign := "+"
		if val < 0 {
			sign = ""
		}
		if !hasAttrHeader {
			lines = append(lines, fmt.Sprintf("*9属性：*3%s %s%d", name, sign, val))
			hasAttrHeader = true
		} else {
			lines = append(lines, fmt.Sprintf("　　　*3%s %s%d", name, sign, val))
		}
	}

	stats := t.ComputeStats(qualityTier, enhanceLevel)
	appendAttribute("攻击", stats.PhysAtk)
	appendAttribute("法攻", stats.MagAtk)
	appendAttribute("物防", stats.PhysDef)
	appendAttribute("法防", stats.MagDef)
	appendAttribute("气血", stats.MaxHP)
	appendAttribute("法力", stats.MaxMP)
	appendAttribute("速度", stats.Speed)
	appendAttribute("命中", stats.Hit)
	appendAttribute("闪避", stats.Dodge)
	appendAttribute("暴击", stats.Crit)

	if t.CanAppraise() {
		if !isIdentified {
			lines = append(lines, "*9资质：*0未鉴定")
		} else if len(qualifications) > 0 {
			for i, q := range qualifications {
				if i == 0 {
					lines = append(lines, fmt.Sprintf("*9资质：*6%s %s +%d%%", q.StatName, q.TierName, q.Percent))
				} else {
					lines = append(lines, fmt.Sprintf("　　　*6%s %s +%d%%", q.StatName, q.TierName, q.Percent))
				}
			}
		}
	}

	lines = AppendSocketDetailLines(lines, socketCount, sockets)

	if t.SpecialEffects != "" {
		effects := strings.Split(t.SpecialEffects, ",")
		for i, eff := range effects {
			eff = strings.TrimSpace(eff)
			if eff == "" {
				continue
			}
			if i == 0 {
				lines = append(lines, "*9特效：*4"+eff)
			} else {
				lines = append(lines, "　　　*4"+eff)
			}
		}
	}

	if t.SpecialSkills != "" {
		skills := strings.Split(t.SpecialSkills, ",")
		for i, sk := range skills {
			sk = strings.TrimSpace(sk)
			if sk == "" {
				continue
			}
			if i == 0 {
				lines = append(lines, "*9特技：*4"+sk)
			} else {
				lines = append(lines, "　　　*4"+sk)
			}
		}
	}

	if t.Description != "" {
		descText := t.Description
		if qualityTier != QualityCommon && strings.Contains(descText, "凡品") {
			descText = strings.ReplaceAll(descText, "凡品", qualityName)
		}
		lines = append(lines, "*9描述：*0"+descText)
	}

	if t.PriceCrystal > 0 || qualityTier >= QualityImmortal {
		lines = append(lines, "*2可仙晶寄售")
	}

	return strings.Join(lines, "_")
}

// RegisterEquipmentTemplate 注册或覆盖单个装备配置模板
func RegisterEquipmentTemplate(tpl *EquipmentTemplate) {
	if tpl == nil || tpl.TemplateID <= 0 {
		return
	}
	if tpl.Quality == "" {
		tpl.Quality = "凡品"
	}

	equipMu.Lock()
	defer equipMu.Unlock()

	if _, exists := equipmentTemplates[tpl.TemplateID]; !exists {
		equipmentTemplateList = append(equipmentTemplateList, tpl)
	} else {
		for i, item := range equipmentTemplateList {
			if item.TemplateID == tpl.TemplateID {
				equipmentTemplateList[i] = tpl
				break
			}
		}
	}
	equipmentTemplates[tpl.TemplateID] = tpl
}

// GetEquipmentTemplate 按模板编号查询装备配置，兼容客户端品质染色后的万位变体编号
func GetEquipmentTemplate(templateID int32) (*EquipmentTemplate, bool) {
	equipMu.RLock()
	defer equipMu.RUnlock()

	if tpl, ok := equipmentTemplates[templateID]; ok {
		return tpl, true
	}

	if templateID >= 10000000 {
		curDigit := (templateID / 10000) % 10
		if curDigit >= 5 && curDigit <= 9 {
			for _, targetDigit := range []int32{5, 9, 6, 7, 8} {
				altID := templateID + (targetDigit-curDigit)*10000
				if tpl, ok := equipmentTemplates[altID]; ok {
					return tpl, true
				}
			}
		}
	}
	return nil, false
}

// FindEquipmentTemplateByMeta 根据装备名称、槽位与需求等级检索最新装备模板，用于修复历史存档的过期模板编号
func FindEquipmentTemplateByMeta(name string, slot int8, reqLevel int16) (*EquipmentTemplate, bool) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return nil, false
	}

	equipMu.RLock()
	defer equipMu.RUnlock()

	var matched *EquipmentTemplate
	for _, tpl := range equipmentTemplates {
		if tpl == nil || tpl.Name != trimmed {
			continue
		}
		if slot > 0 && tpl.Slot != slot {
			continue
		}
		if reqLevel > 0 && tpl.RequiredLevel != reqLevel {
			continue
		}
		if matched == nil || tpl.TemplateID < matched.TemplateID {
			matched = tpl
		}
	}
	if matched != nil {
		return matched, true
	}
	return nil, false
}

// FindNextLevelTemplate 根据当前装备模板检索下一穿戴等级段的装备模板
func FindNextLevelTemplate(tpl *EquipmentTemplate, playerSectCode int8) (*EquipmentTemplate, bool) {
	if tpl == nil {
		return nil, false
	}
	if tpl.NextTemplateID > 0 {
		if nextTpl, ok := GetEquipmentTemplate(tpl.NextTemplateID); ok && nextTpl != nil {
			return nextTpl, true
		}
	}

	targetSect := ParseSectCode(tpl.RequiredSect)
	equipMu.RLock()
	defer equipMu.RUnlock()

	var best *EquipmentTemplate
	for _, cand := range equipmentTemplateList {
		if cand == nil || cand.Slot != tpl.Slot || cand.RequiredLevel <= tpl.RequiredLevel {
			continue
		}
		candSect := ParseSectCode(cand.RequiredSect)
		if targetSect != 0 {
			if candSect != targetSect {
				continue
			}
		} else if tpl.Slot == 13 && playerSectCode > 0 {
			if candSect != 0 && candSect != playerSectCode {
				continue
			}
		} else if candSect != 0 {
			continue
		}

		if best == nil || cand.RequiredLevel < best.RequiredLevel {
			best = cand
			continue
		}
		if cand.RequiredLevel == best.RequiredLevel && ParseQualityTier(cand.Quality) == QualityCommon && ParseQualityTier(best.Quality) != QualityCommon {
			best = cand
		}
	}
	if best != nil {
		return best, true
	}
	return nil, false
}

// GetAllEquipmentTemplates 获取全量已注册装备模板列表副本
func GetAllEquipmentTemplates() []*EquipmentTemplate {
	equipMu.RLock()
	defer equipMu.RUnlock()
	result := make([]*EquipmentTemplate, len(equipmentTemplateList))
	copy(result, equipmentTemplateList)
	return result
}

// GetSectStarterTemplates 返回指定门派及通用可用的初始与锻造器胚模板列表
func GetSectStarterTemplates(sectCode int8, maxReqLevel int16) []*EquipmentTemplate {
	equipMu.RLock()
	defer equipMu.RUnlock()

	result := make([]*EquipmentTemplate, 0, 16)
	for _, tpl := range equipmentTemplateList {
		if tpl == nil {
			continue
		}
		if ParseQualityTier(tpl.Quality) != QualityCommon {
			continue
		}
		if maxReqLevel > 0 && tpl.RequiredLevel > maxReqLevel {
			continue
		}
		reqSect := ParseSectCode(tpl.RequiredSect)
		if !CanSectEquip(reqSect, sectCode) {
			continue
		}
		result = append(result, tpl)
	}
	return result
}

// FindEquipmentCSVPath 探测装备配置 CSV 文件的物理存储位置
func FindEquipmentCSVPath() string {
	candidates := []string{
		filepath.Join("config", "equipment.csv"),
		filepath.Join("..", "config", "equipment.csv"),
		filepath.Join("..", "..", "config", "equipment.csv"),
		"equipment.csv",
	}
	for _, c := range candidates {
		if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
			return c
		}
	}
	return filepath.Join("config", "equipment.csv")
}

// LoadEquipmentFromCSV 从 CSV 配置文件加载并解析全量装备模板与品质升级规则
// 支持按表头列名自适应匹配，兼容新版完整公式表与旧版 23 列精简配置表
func LoadEquipmentFromCSV(filePath string) (int, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return 0, err
	}

	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})

	content := raw
	if !utf8.Valid(raw) {
		decoder := simplifiedchinese.GBK.NewDecoder()
		decoded, decodeErr := io.ReadAll(decoder.Reader(bytes.NewReader(raw)))
		if decodeErr == nil {
			content = decoded
		}
	}

	reader := csv.NewReader(bytes.NewReader(content))
	reader.TrimLeadingSpace = true
	reader.FieldsPerRecord = -1

	records, err := reader.ReadAll()
	if err != nil {
		return 0, err
	}

	if len(records) <= 1 {
		return 0, nil
	}

	colIndex := make(map[string]int, len(records[0]))
	for i, header := range records[0] {
		name := strings.TrimSpace(header)
		name = strings.TrimPrefix(name, "\uFEFF")
		if name != "" {
			colIndex[name] = i
		}
	}

	fieldByHeader := func(record []string, fallbackIdx int, names ...string) string {
		for _, name := range names {
			if idx, ok := colIndex[name]; ok {
				return getCSVField(record, idx)
			}
		}
		if len(colIndex) == 0 || fallbackIdx < len(record) {
			if _, hasKnownHeader := colIndex["模板编号"]; !hasKnownHeader {
				return getCSVField(record, fallbackIdx)
			}
			if fallbackIdx < 23 {
				return getCSVField(record, fallbackIdx)
			}
		}
		return ""
	}

	parseFloatOrDefault := func(rawVal string, def float64) float64 {
		rawVal = strings.TrimSpace(rawVal)
		if rawVal == "" {
			return def
		}
		rawVal = strings.TrimSuffix(rawVal, "%")
		v, parseErr := strconv.ParseFloat(rawVal, 64)
		if parseErr != nil {
			return def
		}
		return v
	}

	loadedCount := 0
	for lineIdx, record := range records[1:] {
		idStr := fieldByHeader(record, 0, "模板编号")
		if len(record) < 4 || idStr == "" {
			continue
		}

		tplID, err := strconv.ParseInt(idStr, 10, 32)
		if err != nil {
			log.Printf("[EquipmentConfig] 第 %d 行模板编号解析异常: %v", lineIdx+2, err)
			continue
		}

		slotVal, _ := strconv.ParseInt(fieldByHeader(record, 3, "槽位"), 10, 8)
		reqLevelVal, _ := strconv.ParseInt(fieldByHeader(record, 4, "需求等级"), 10, 16)
		maxDurVal, _ := strconv.ParseInt(fieldByHeader(record, 7, "耐久上限"), 10, 16)
		physAtkVal, _ := strconv.ParseInt(fieldByHeader(record, 8, "物理攻击", "凡品物攻"), 10, 32)
		magAtkVal, _ := strconv.ParseInt(fieldByHeader(record, 9, "法术攻击", "凡品法攻"), 10, 32)
		physDefVal, _ := strconv.ParseInt(fieldByHeader(record, 10, "物理防御", "凡品物防"), 10, 32)
		magDefVal, _ := strconv.ParseInt(fieldByHeader(record, 11, "法术防御", "凡品法防"), 10, 32)
		maxHPVal, _ := strconv.ParseInt(fieldByHeader(record, 12, "生命上限", "凡品气血"), 10, 32)
		maxMPVal, _ := strconv.ParseInt(fieldByHeader(record, 13, "法力上限", "凡品法力"), 10, 32)
		speedVal, _ := strconv.ParseInt(fieldByHeader(record, 14, "出手速度", "凡品速度"), 10, 32)
		hitVal, _ := strconv.ParseInt(fieldByHeader(record, 15, "命中", "凡品命中"), 10, 32)
		dodgeVal, _ := strconv.ParseInt(fieldByHeader(record, 16, "闪避", "凡品闪避"), 10, 32)
		critVal, _ := strconv.ParseInt(fieldByHeader(record, 17, "暴击", "凡品暴击"), 10, 32)
		crystalVal, _ := strconv.ParseInt(fieldByHeader(record, 20, "仙晶价格"), 10, 32)
		silverVal, _ := strconv.ParseInt(fieldByHeader(record, 21, "银两价格"), 10, 64)
		nextIDVal, _ := strconv.ParseInt(fieldByHeader(record, 23, "下一阶模板编号"), 10, 32)
		qFlatAtkDef, _ := strconv.ParseInt(fieldByHeader(record, 25, "品质每阶固定攻防"), 10, 32)
		qFlatHPMP, _ := strconv.ParseInt(fieldByHeader(record, 26, "品质每阶固定气血"), 10, 32)
		qFlatSub, _ := strconv.ParseInt(fieldByHeader(record, 27, "品质每阶固定副属性"), 10, 32)
		uFlatAtkDef, _ := strconv.ParseInt(fieldByHeader(record, 29, "升级每级固定攻防"), 10, 32)
		uFlatHPMP, _ := strconv.ParseInt(fieldByHeader(record, 30, "升级每级固定气血"), 10, 32)
		uFlatSub, _ := strconv.ParseInt(fieldByHeader(record, 31, "升级每级固定副属性"), 10, 32)

		qualityPct := parseFloatOrDefault(fieldByHeader(record, 24, "品质每阶百分比"), DefaultQualityPctPerStep)
		upgradePct := parseFloatOrDefault(fieldByHeader(record, 28, "升级每级百分比"), DefaultUpgradePctPerLevel)

		qualityStr := fieldByHeader(record, 6, "品质", "默认品质")
		if qualityStr == "" {
			qualityStr = "凡品"
		}

		tpl := &EquipmentTemplate{
			TemplateID:         int32(tplID),
			Name:               fieldByHeader(record, 1, "装备名称"),
			PartName:           fieldByHeader(record, 2, "部位"),
			Slot:               int8(slotVal),
			RequiredLevel:      int16(reqLevelVal),
			RequiredSect:       fieldByHeader(record, 5, "门派限制"),
			Quality:            qualityStr,
			MaxDurability:      int16(maxDurVal),
			PhysAtk:            int32(physAtkVal),
			MagAtk:             int32(magAtkVal),
			PhysDef:            int32(physDefVal),
			MagDef:             int32(magDefVal),
			MaxHP:              int32(maxHPVal),
			MaxMP:              int32(maxMPVal),
			Speed:              int32(speedVal),
			Hit:                int32(hitVal),
			Dodge:              int32(dodgeVal),
			Crit:               int32(critVal),
			SpecialEffects:     fieldByHeader(record, 18, "特效"),
			SpecialSkills:      fieldByHeader(record, 19, "特技"),
			PriceCrystal:       int32(crystalVal),
			PriceSilver:        silverVal,
			Description:        fieldByHeader(record, 22, "描述"),
			NextTemplateID:     int32(nextIDVal),
			QualityPctPerStep:  qualityPct,
			QualityFlatAtkDef:  int32(qFlatAtkDef),
			QualityFlatHPMP:    int32(qFlatHPMP),
			QualityFlatSub:     int32(qFlatSub),
			UpgradePctPerLevel: upgradePct,
			UpgradeFlatAtkDef:  int32(uFlatAtkDef),
			UpgradeFlatHPMP:    int32(uFlatHPMP),
			UpgradeFlatSub:     int32(uFlatSub),
		}

		RegisterEquipmentTemplate(tpl)
		loadedCount++
	}

	equipMu.Lock()
	lastLoadedEquipCSV = filePath
	if fi, err := os.Stat(filePath); err == nil {
		lastLoadedEquipMod = fi.ModTime()
	}
	equipMu.Unlock()

	return loadedCount, nil
}

// ReloadEquipment 重新载入装备配置
func ReloadEquipment() (int, error) {
	equipMu.RLock()
	path := lastLoadedEquipCSV
	equipMu.RUnlock()
	if path == "" {
		path = FindEquipmentCSVPath()
	}
	return LoadEquipmentFromCSV(path)
}

func getCSVField(record []string, idx int) string {
	if idx < len(record) {
		return strings.TrimSpace(record[idx])
	}
	return ""
}

// DefaultEquipmentTemplates 内置默认装备模板数据，确保无外部配置文件时依然可运行
var DefaultEquipmentTemplates = []*EquipmentTemplate{
	{
		TemplateID:         1600090030,
		Name:               "桃木剑",
		PartName:           "武器",
		Slot:               13,
		RequiredLevel:      1,
		RequiredSect:       "蜀山派",
		Quality:            "仙品",
		MaxDurability:      140,
		PhysAtk:            45,
		Hit:                6,
		SpecialEffects:     "珍宝",
		SpecialSkills:      "必中",
		PriceCrystal:       50,
		Description:        "百年桃木削制而成的入门长剑，轻灵趁手。",
		NextTemplateID:     1601050030,
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
	{
		TemplateID:         1600090000,
		Name:               "红缨枪",
		PartName:           "武器",
		Slot:               13,
		RequiredLevel:      1,
		RequiredSect:       "无双城",
		Quality:            "仙品",
		MaxDurability:      140,
		PhysAtk:            45,
		Hit:                6,
		PriceCrystal:       50,
		Description:        "白蜡木杆配精铁枪尖，红缨随风轻扬。",
		NextTemplateID:     1601050000,
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
	{
		TemplateID:         1600090010,
		Name:               "柳叶刃",
		PartName:           "武器",
		Slot:               13,
		RequiredLevel:      1,
		RequiredSect:       "影舞门",
		Quality:            "仙品",
		MaxDurability:      140,
		PhysAtk:            45,
		Hit:                6,
		PriceCrystal:       50,
		Description:        "刃身狭长如柳叶，轻巧锋锐，便于贴身施展。",
		NextTemplateID:     1601050010,
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
	{
		TemplateID:         1600090020,
		Name:               "檀木弓",
		PartName:           "武器",
		Slot:               13,
		RequiredLevel:      1,
		RequiredSect:       "碧云宫",
		Quality:            "仙品",
		MaxDurability:      140,
		PhysAtk:            45,
		Hit:                6,
		PriceCrystal:       50,
		Description:        "坚韧檀木弯制而成的猎弓，弓弦柔韧精准。",
		NextTemplateID:     1601050020,
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
	{
		TemplateID:         13590000,
		Name:               "精钢战盔",
		PartName:           "头部",
		Slot:               1,
		RequiredLevel:      35,
		RequiredSect:       "无双城 影舞门 碧云宫 蜀山派",
		Quality:            "仙品",
		MaxDurability:      160,
		PhysAtk:            21,
		MaxHP:              44,
		MaxMP:              126,
		PriceCrystal:       50,
		Description:        "精钢铸就，坚韧异常，百刃不侵。",
		NextTemplateID:     14550001,
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
	{
		TemplateID:         200090000,
		Name:               "轻皮甲",
		PartName:           "衣服",
		Slot:               3,
		RequiredLevel:      1,
		RequiredSect:       "通用",
		Quality:            "仙品",
		MaxDurability:      140,
		PhysDef:            18,
		Dodge:              6,
		SpecialEffects:     "神佑",
		PriceCrystal:       50,
		Description:        "韧皮缀合而成的贴身轻甲，扎实耐用。",
		NextTemplateID:     201050000,
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
	{
		TemplateID:         600090020,
		Name:               "青布鞋",
		PartName:           "鞋子",
		Slot:               10,
		RequiredLevel:      1,
		RequiredSect:       "通用",
		Quality:            "仙品",
		MaxDurability:      140,
		MagDef:             11,
		Speed:              1,
		PriceCrystal:       50,
		Description:        "千层底青布快鞋，轻便耐行。",
		NextTemplateID:     601050020,
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
	{
		TemplateID:         800090130,
		Name:               "青玉挂坠",
		PartName:           "项链",
		Slot:               6,
		RequiredLevel:      1,
		RequiredSect:       "昆仑派 蓬莱派 星魂殿 天玄宗",
		Quality:            "仙品",
		MaxDurability:      140,
		MagAtk:             3,
		MaxHP:              16,
		Hit:                9,
		PriceCrystal:       50,
		Description:        "山中青玉磨制的法系随身挂坠，触手生凉。",
		NextTemplateID:     801050130,
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
	{
		TemplateID:         1903953300,
		Name:               "曜崩之羽",
		PartName:           "羽毛",
		Slot:               17,
		RequiredLevel:      39,
		RequiredSect:       "通用",
		Quality:            "凡品",
		MaxDurability:      200,
		MagAtk:             78,
		MagDef:             137,
		SpecialSkills:      "风刃连舞",
		PriceCrystal:       50,
		Description:        "此羽毛有双层的光环，里面那一环为褐色外面的为橙色。",
		NextTemplateID:     1905953300,
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
	{
		TemplateID:         1602050030,
		Name:               "吴越剑",
		PartName:           "武器",
		Slot:               13,
		RequiredLevel:      20,
		RequiredSect:       "蜀山派",
		Quality:            "凡品",
		MaxDurability:      160,
		PhysAtk:            127,
		Hit:                23,
		PriceSilver:        1200,
		Description:        "吴越之地名剑，极其锐利",
		NextTemplateID:     1603050030,
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
	{
		TemplateID:         1612550039,
		Name:               "无极镇妖",
		PartName:           "武器",
		Slot:               13,
		RequiredLevel:      125,
		RequiredSect:       "蜀山派",
		Quality:            "凡品",
		MaxDurability:      380,
		PhysAtk:            771,
		Hit:                145,
		PriceSilver:        75000,
		Description:        "神界流落人间利器，蜀山镇派至宝",
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
}

func init() {
	for _, tpl := range DefaultEquipmentTemplates {
		RegisterEquipmentTemplate(tpl)
	}

	csvPath := FindEquipmentCSVPath()
	if _, err := os.Stat(csvPath); err == nil {
		if count, err := LoadEquipmentFromCSV(csvPath); err == nil {
			log.Printf("[EquipmentConfig] 成功载入外部装备配置表: %s (共 %d 件装备)", csvPath, count)
		}
	}
}
