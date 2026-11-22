package config

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// EquipmentTemplate 定义装备模板的核心静态属性与战斗加成数值
type EquipmentTemplate struct {
	TemplateID     int32  // 模板编号
	Name           string // 装备名称
	PartName       string // 部位名称（武器、衣服、头部等）
	Slot           int8   // 对应客户端穿戴槽位
	RequiredLevel  int16  // 穿戴需求等级
	RequiredSect   string // 门派限制，空或“通用”表示无限制
	Quality        string // 品质等级（凡品、良品、上品、精品、仙品）
	MaxDurability  int16  // 耐久上限
	PhysAtk        int32  // 物理攻击基础加成
	MagAtk         int32  // 法术攻击基础加成
	PhysDef        int32  // 物理防御基础加成
	MagDef         int32  // 法术防御基础加成
	MaxHP          int32  // 生命上限加成
	MaxMP          int32  // 法力上限加成
	Speed          int32  // 出手速度加成
	Hit            int32  // 命中加成
	Dodge          int32  // 闪避加成
	Crit           int32  // 暴击加成
	SpecialEffects string // 特效标签，多个以逗号隔开
	SpecialSkills  string // 特技标签，多个以逗号隔开
	PriceCrystal   int32  // 仙晶参考售价
	PriceSilver    int64  // 银两参考售价
	Description    string // 物品背景描述
}

var (
	equipMu               sync.RWMutex
	equipmentTemplates    = make(map[int32]*EquipmentTemplate)
	equipmentTemplateList []*EquipmentTemplate
	lastLoadedEquipCSV    string
	lastLoadedEquipMod    time.Time
)

// FormatDetailDescription 构建供客户端协议（OpCode 1032）展示的带颜色富文本描述
// 行与行之间使用下划线（_）隔开，颜色控制符遵循天问客户端规范：
// *0 白色普通文本，*2 绿色寄售提示，*3 蓝绿色属性数值，*4 紫色特技特效，*5 橙金色高阶品质，*9 黄色标题与字段前缀
func (t *EquipmentTemplate) FormatDetailDescription(enhanceLevel int16, currentDurability int16) string {
	lines := make([]string, 0, 16)

	title := t.Name
	if enhanceLevel > 0 {
		title = fmt.Sprintf("+%d %s", enhanceLevel, t.Name)
	}
	lines = append(lines, title)

	lines = append(lines, "*9位置：*0"+t.PartName)
	lines = append(lines, "*9品质：*5"+t.Quality)
	lines = append(lines, fmt.Sprintf("*9等级：*0%d", t.RequiredLevel))

	if t.RequiredSect != "" && t.RequiredSect != "通用" {
		lines = append(lines, "*9门派：*0"+t.RequiredSect)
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

	rate := 1.0 + float64(enhanceLevel)*0.05
	physAtk := int32(math.Round(float64(t.PhysAtk) * rate))
	magAtk := int32(math.Round(float64(t.MagAtk) * rate))
	physDef := int32(math.Round(float64(t.PhysDef) * rate))
	magDef := int32(math.Round(float64(t.MagDef) * rate))
	maxHP := int32(math.Round(float64(t.MaxHP) * rate))

	appendAttribute("物攻", physAtk)
	appendAttribute("法攻", magAtk)
	appendAttribute("物防", physDef)
	appendAttribute("法防", magDef)
	appendAttribute("气血", maxHP)
	appendAttribute("法力", t.MaxMP)
	appendAttribute("速度", t.Speed)
	appendAttribute("命中", t.Hit)
	appendAttribute("闪避", t.Dodge)
	appendAttribute("暴击", t.Crit)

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
		lines = append(lines, "*9描述：*0"+t.Description)
	}

	if t.PriceCrystal > 0 {
		lines = append(lines, "*2可仙晶寄售")
	}

	return strings.Join(lines, "_")
}

// RegisterEquipmentTemplate 注册或覆盖单个装备配置模板
func RegisterEquipmentTemplate(tpl *EquipmentTemplate) {
	if tpl == nil || tpl.TemplateID <= 0 {
		return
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

// GetEquipmentTemplate 按模板编号查询装备配置
func GetEquipmentTemplate(templateID int32) (*EquipmentTemplate, bool) {
	equipMu.RLock()
	defer equipMu.RUnlock()
	tpl, ok := equipmentTemplates[templateID]
	return tpl, ok
}

// GetAllEquipmentTemplates 获取全量已注册装备模板列表副本
func GetAllEquipmentTemplates() []*EquipmentTemplate {
	equipMu.RLock()
	defer equipMu.RUnlock()
	result := make([]*EquipmentTemplate, len(equipmentTemplateList))
	copy(result, equipmentTemplateList)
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

// LoadEquipmentFromCSV 从 CSV 配置文件加载并解析全量装备模板
func LoadEquipmentFromCSV(filePath string) (int, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return 0, err
	}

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

	loadedCount := 0
	for lineIdx, record := range records[1:] {
		if len(record) < 4 || strings.TrimSpace(record[0]) == "" {
			continue
		}

		tplID, err := strconv.ParseInt(strings.TrimSpace(record[0]), 10, 32)
		if err != nil {
			log.Printf("[EquipmentConfig] 第 %d 行模板编号解析异常: %v", lineIdx+2, err)
			continue
		}

		slotVal, _ := strconv.ParseInt(strings.TrimSpace(record[3]), 10, 8)
		reqLevelVal, _ := strconv.ParseInt(getCSVField(record, 4), 10, 16)
		maxDurVal, _ := strconv.ParseInt(getCSVField(record, 7), 10, 16)
		physAtkVal, _ := strconv.ParseInt(getCSVField(record, 8), 10, 32)
		magAtkVal, _ := strconv.ParseInt(getCSVField(record, 9), 10, 32)
		physDefVal, _ := strconv.ParseInt(getCSVField(record, 10), 10, 32)
		magDefVal, _ := strconv.ParseInt(getCSVField(record, 11), 10, 32)
		maxHPVal, _ := strconv.ParseInt(getCSVField(record, 12), 10, 32)
		maxMPVal, _ := strconv.ParseInt(getCSVField(record, 13), 10, 32)
		speedVal, _ := strconv.ParseInt(getCSVField(record, 14), 10, 32)
		hitVal, _ := strconv.ParseInt(getCSVField(record, 15), 10, 32)
		dodgeVal, _ := strconv.ParseInt(getCSVField(record, 16), 10, 32)
		critVal, _ := strconv.ParseInt(getCSVField(record, 17), 10, 32)
		crystalVal, _ := strconv.ParseInt(getCSVField(record, 20), 10, 32)
		silverVal, _ := strconv.ParseInt(getCSVField(record, 21), 10, 64)

		tpl := &EquipmentTemplate{
			TemplateID:     int32(tplID),
			Name:           strings.TrimSpace(record[1]),
			PartName:       strings.TrimSpace(record[2]),
			Slot:           int8(slotVal),
			RequiredLevel:  int16(reqLevelVal),
			RequiredSect:   getCSVField(record, 5),
			Quality:        getCSVField(record, 6),
			MaxDurability:  int16(maxDurVal),
			PhysAtk:        int32(physAtkVal),
			MagAtk:         int32(magAtkVal),
			PhysDef:        int32(physDefVal),
			MagDef:         int32(magDefVal),
			MaxHP:          int32(maxHPVal),
			MaxMP:          int32(maxMPVal),
			Speed:          int32(speedVal),
			Hit:            int32(hitVal),
			Dodge:          int32(dodgeVal),
			Crit:           int32(critVal),
			SpecialEffects: getCSVField(record, 18),
			SpecialSkills:  getCSVField(record, 19),
			PriceCrystal:   int32(crystalVal),
			PriceSilver:    silverVal,
			Description:    getCSVField(record, 22),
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
		TemplateID:     1600090030,
		Name:           "飞仙青锋剑",
		PartName:       "武器",
		Slot:           13,
		RequiredLevel:  1,
		RequiredSect:   "通用",
		Quality:        "仙品",
		MaxDurability:  200,
		PhysAtk:        150,
		MagAtk:         120,
		Speed:          10,
		SpecialEffects: "珍宝",
		SpecialSkills:  "必中",
		PriceCrystal:   50,
		Description:    "汇聚四海清气淬炼的飞仙神剑，锋锐凌厉",
	},
	{
		TemplateID:     200090000,
		Name:           "玄黄赤练铠",
		PartName:       "衣服",
		Slot:           3,
		RequiredLevel:  1,
		RequiredSect:   "通用",
		Quality:        "仙品",
		MaxDurability:  200,
		PhysDef:        120,
		MagDef:         100,
		MaxHP:          500,
		SpecialEffects: "神佑",
		PriceCrystal:   50,
		Description:    "以地心玄铁与赤火精金锻造的宝甲，气血防御倍增",
	},
	{
		TemplateID:    10090001,
		Name:          "七星盘龙冠",
		PartName:      "头部",
		Slot:          1,
		RequiredLevel: 1,
		RequiredSect:  "通用",
		Quality:       "仙品",
		MaxDurability: 200,
		PhysDef:       80,
		MagDef:        80,
		MaxHP:         300,
		PriceCrystal:  50,
		Description:   "盘龙吐瑞，七星引路，提供坚不可摧的双防护持",
	},
	{
		TemplateID:    100090000,
		Name:          "七星盘龙冠",
		PartName:      "头部",
		Slot:          1,
		RequiredLevel: 1,
		RequiredSect:  "通用",
		Quality:       "仙品",
		MaxDurability: 200,
		PhysDef:       80,
		MagDef:        80,
		MaxHP:         300,
		PriceCrystal:  50,
		Description:   "盘龙吐瑞，七星引路，提供坚不可摧的双防护持",
	},
	{
		TemplateID:    600090020,
		Name:          "踏雪凌波履",
		PartName:      "鞋子",
		Slot:          10,
		RequiredLevel: 1,
		RequiredSect:  "通用",
		Quality:       "仙品",
		MaxDurability: 200,
		PhysDef:       40,
		MagDef:        40,
		Speed:         35,
		PriceCrystal:  50,
		Description:   "足踏飞雪，凌波微步，大幅提升身法速度",
	},
	{
		TemplateID:    700090020,
		Name:          "踏雪凌波履",
		PartName:      "鞋子",
		Slot:          10,
		RequiredLevel: 1,
		RequiredSect:  "通用",
		Quality:       "仙品",
		MaxDurability: 200,
		PhysDef:       40,
		Speed:         35,
		PriceCrystal:  50,
		Description:   "足踏飞雪，凌波微步，大幅提升身法速度",
	},
	{
		TemplateID:    800090005,
		Name:          "紫霄灵玉佩",
		PartName:      "项链",
		Slot:          6,
		RequiredLevel: 1,
		RequiredSect:  "通用",
		Quality:       "仙品",
		MaxDurability: 200,
		MagAtk:        130,
		MagDef:        60,
		MaxMP:         300,
		PriceCrystal:  50,
		Description:   "温润宝玉，内蕴紫霄雷灵，大幅提升法术攻击与法力",
	},
	{
		TemplateID:    800090010,
		Name:          "紫霄灵玉佩",
		PartName:      "项链",
		Slot:          6,
		RequiredLevel: 1,
		RequiredSect:  "通用",
		Quality:       "仙品",
		MaxDurability: 200,
		MagAtk:        130,
		MaxMP:         300,
		PriceCrystal:  50,
		Description:   "温润宝玉，内蕴紫霄雷灵，大幅提升法术攻击与法力",
	},
	{
		TemplateID:    1600090000,
		Name:          "无双长刀",
		PartName:      "武器",
		Slot:          13,
		RequiredLevel: 1,
		RequiredSect:  "无双营",
		Quality:       "良品",
		MaxDurability: 150,
		PhysAtk:       50,
		PhysDef:       10,
		PriceSilver:   500,
		Description:   "无双营精锐长刀，刚猛霸道",
	},
	{
		TemplateID:    1600090010,
		Name:          "影舞暗刃",
		PartName:      "武器",
		Slot:          13,
		RequiredLevel: 1,
		RequiredSect:  "影舞门",
		Quality:       "良品",
		MaxDurability: 150,
		PhysAtk:       45,
		Speed:         5,
		PriceSilver:   500,
		Description:   "影舞门刺客贴身短刃，锋利隐匿",
	},
	{
		TemplateID:    1600090020,
		Name:          "穿云猎弓",
		PartName:      "武器",
		Slot:          13,
		RequiredLevel: 1,
		RequiredSect:  "碧云宫",
		Quality:       "良品",
		MaxDurability: 150,
		PhysAtk:       42,
		MagAtk:        20,
		Speed:         2,
		Hit:           10,
		PriceSilver:   500,
		Description:   "碧云宫穿云宝弓，百步穿杨",
	},
	{
		TemplateID:    900006,
		Name:          "铁胎弓",
		PartName:      "武器",
		Slot:          13,
		RequiredLevel: 30,
		RequiredSect:  "碧云宫",
		Quality:       "仙品",
		MaxDurability: 180,
		PhysAtk:       226,
		Hit:           41,
		SpecialEffects: "珍宝",
		SpecialSkills:  "必中",
		PriceCrystal:  200,
		Description:   "在弓背镶入铁条，增加了射程和威力，拉弓略微费力",
	},
	{
		TemplateID:    900013,
		Name:          "大千焚魔混元至极剑",
		PartName:      "武器",
		Slot:          13,
		RequiredLevel: 80,
		RequiredSect:  "通用",
		Quality:       "仙品",
		MaxDurability: 300,
		PhysAtk:       520,
		MagAtk:        380,
		Speed:         50,
		Hit:           60,
		Crit:          50,
		SpecialEffects: "圣斩神雷",
		SpecialSkills:  "九日连珠烈煞",
		PriceCrystal:  500,
		Description:   "天外龙玄寒陨离合灵神剑，超绝杀招贯通九幽",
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

