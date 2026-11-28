package config

import (
	"fmt"
	"strings"
)

// 装备凹槽与五等镶嵌灵石静态编号配置（映射客户端 ba.a((byte)2, protoID) 宝石范围与 5211616.png 第 5 帧）
const (
	MaxEquipmentSockets int8 = 6

	GemSpeedLevel5ID   int32 = -1991915191 // 无符号 2303052105，五等速度石
	GemPhysAtkLevel5ID int32 = -1991815191 // 无符号 2303152105，五等攻击石
	GemMagAtkLevel5ID  int32 = -1991715191 // 无符号 2303252105，五等法攻石
	GemMaxHPLevel5ID   int32 = -1991615191 // 无符号 2303352105，五等生命石

	legacyGemSpeedLevel5ID   int32 = 2100012105
	legacyGemPhysAtkLevel5ID int32 = 2100022105
	legacyGemMagAtkLevel5ID  int32 = 2100032105
	legacyGemMaxHPLevel5ID   int32 = 2100042105
)

// GemTemplate 描述可镶嵌至装备凹槽的灵石静态模板与属性加成
type GemTemplate struct {
	TemplateID  int32
	Name        string
	Level       int8
	StatKey     string
	StatName    string
	Value       int32
	Description string
}

// SocketEntry 描述装备单个凹槽的镶嵌状态与属性明细，用于详情展示与网络渲染
type SocketEntry struct {
	SlotIndex int8
	GemID     int32
	GemName   string
	StatName  string
	Value     int32
}

var gemTemplateList = []*GemTemplate{
	{
		TemplateID:  GemSpeedLevel5ID,
		Name:        "五等速度石",
		Level:       5,
		StatKey:     "speed",
		StatName:    "速度",
		Value:       5,
		Description: "五等灵石，可在天工铸造师处镶嵌至装备凹槽，速度 +5",
	},
	{
		TemplateID:  GemPhysAtkLevel5ID,
		Name:        "五等攻击石",
		Level:       5,
		StatKey:     "phys_atk",
		StatName:    "攻击",
		Value:       10,
		Description: "五等灵石，可在天工铸造师处镶嵌至装备凹槽，攻击 +10",
	},
	{
		TemplateID:  GemMagAtkLevel5ID,
		Name:        "五等法攻石",
		Level:       5,
		StatKey:     "mag_atk",
		StatName:    "法攻",
		Value:       10,
		Description: "五等灵石，可在天工铸造师处镶嵌至装备凹槽，法攻 +10",
	},
	{
		TemplateID:  GemMaxHPLevel5ID,
		Name:        "五等生命石",
		Level:       5,
		StatKey:     "max_hp",
		StatName:    "生命",
		Value:       20,
		Description: "五等灵石，可在天工铸造师处镶嵌至装备凹槽，生命 +20",
	},
}

var gemTemplateMap = func() map[int32]*GemTemplate {
	m := make(map[int32]*GemTemplate, len(gemTemplateList)*2)
	for _, g := range gemTemplateList {
		m[g.TemplateID] = g
	}
	m[legacyGemSpeedLevel5ID] = gemTemplateList[0]
	m[legacyGemPhysAtkLevel5ID] = gemTemplateList[1]
	m[legacyGemMagAtkLevel5ID] = gemTemplateList[2]
	m[legacyGemMaxHPLevel5ID] = gemTemplateList[3]
	return m
}()

// GetGemTemplate 按模板编号查询镶嵌灵石静态配置
func GetGemTemplate(templateID int32) (*GemTemplate, bool) {
	tpl, ok := gemTemplateMap[templateID]
	return tpl, ok
}

// IsGemTemplateID 判断给定模板编号是否属于可镶嵌灵石
func IsGemTemplateID(templateID int32) bool {
	_, ok := gemTemplateMap[templateID]
	return ok
}

// NormalizeGemTemplateID 将旧版灵石编号统一映射为当前原生客户端识别的标准灵石模板编号
func NormalizeGemTemplateID(templateID int32) int32 {
	if tpl, ok := gemTemplateMap[templateID]; ok && tpl != nil {
		return tpl.TemplateID
	}
	return templateID
}

// AllGemTemplates 返回当前开放售卖与镶嵌的全部灵石模板切片副本
func AllGemTemplates() []*GemTemplate {
	out := make([]*GemTemplate, len(gemTemplateList))
	copy(out, gemTemplateList)
	return out
}

// FormatGemDetailDescription 生成灵石在商店或随身背包中的物品详情文本（OpCode 1032）
func FormatGemDetailDescription(tpl *GemTemplate, count int32) string {
	if tpl == nil {
		return ""
	}
	lines := []string{
		tpl.Name,
		"*9位置：*0随身",
		fmt.Sprintf("*9等级：*0%d等", tpl.Level),
		fmt.Sprintf("*9属性：*3%s +%d", tpl.StatName, tpl.Value),
	}
	if count > 0 {
		lines = append(lines, fmt.Sprintf("*9数量：*0%d", count))
	}
	lines = append(lines, "*9描述：*0"+tpl.Description)
	return strings.Join(lines, "_")
}

// AppendSocketDetailLines 将装备已开启的凹槽与镶嵌灵石明细追加至物品详情行切片
func AppendSocketDetailLines(lines []string, socketCount int8, sockets []SocketEntry) []string {
	totalSlots := socketCount
	for _, s := range sockets {
		if s.SlotIndex > totalSlots {
			totalSlots = s.SlotIndex
		}
	}
	if int8(len(sockets)) > totalSlots {
		totalSlots = int8(len(sockets))
	}
	if totalSlots <= 0 {
		return lines
	}
	if totalSlots > MaxEquipmentSockets {
		totalSlots = MaxEquipmentSockets
	}

	slotMap := make(map[int8]SocketEntry, len(sockets))
	for _, s := range sockets {
		if s.SlotIndex > 0 {
			slotMap[s.SlotIndex] = s
		}
	}

	for slotIdx := int8(1); slotIdx <= totalSlots; slotIdx++ {
		prefix := "　　　"
		if slotIdx == 1 {
			prefix = "*9凹槽："
		}
		if entry, ok := slotMap[slotIdx]; ok && entry.GemID != 0 && entry.GemName != "" {
			lines = append(lines, fmt.Sprintf("%s*0凹槽%d：%s", prefix, slotIdx, entry.GemName))
			if entry.StatName != "" && entry.Value > 0 {
				lines = append(lines, fmt.Sprintf("　　　*3%s +%d", entry.StatName, entry.Value))
			}
		} else {
			lines = append(lines, fmt.Sprintf("%s*0凹槽%d：空", prefix, slotIdx))
		}
	}
	return lines
}
