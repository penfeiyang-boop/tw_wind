package config

import (
	"fmt"
	"strings"
)

// 回血与回蓝药品模板编号，对应客户端 5261616.png 药罐切片帧索引
const (
	PotionSmallHPID  int32 = 2001002618 // 5261616 第 18 帧红色药罐，金创药
	PotionMediumHPID int32 = 2001002621 // 5261616 第 21 帧红粉药罐，大金创药
	PotionLargeHPID  int32 = 2001002620 // 5261616 第 20 帧红色药罐，九转回春丹
	PotionSmallMPID  int32 = 2001002622 // 5261616 第 22 帧蓝色药罐，回气丹
	PotionLargeMPID  int32 = 2001002623 // 5261616 第 23 帧深蓝药罐，大回气丹

	LegacyPotionHPID int32 = 1000001
	LegacyPotionMPID int32 = 1000002
)

// PotionSpec 描述回血与回蓝药品的基础配置、恢复数值及售卖价格
type PotionSpec struct {
	TemplateID  int32
	Name        string
	RestoreHP   int32
	RestoreMP   int32
	PriceSilver int32
	Description string
}

// PotionCatalog 定义长安药铺开放售卖的红蓝药品目录
var PotionCatalog = []PotionSpec{
	{
		TemplateID:  PotionSmallHPID,
		Name:        "金创药",
		RestoreHP:   500,
		PriceSilver: 100,
		Description: "外伤灵药，使用后恢复 500 点气血",
	},
	{
		TemplateID:  PotionMediumHPID,
		Name:        "大金创药",
		RestoreHP:   2000,
		PriceSilver: 300,
		Description: "上等疗伤丹药，使用后恢复 2000 点气血",
	},
	{
		TemplateID:  PotionLargeHPID,
		Name:        "九转回春丹",
		RestoreHP:   5000,
		PriceSilver: 600,
		Description: "仙家回春妙药，使用后恢复 5000 点气血",
	},
	{
		TemplateID:  PotionSmallMPID,
		Name:        "回气丹",
		RestoreMP:   500,
		PriceSilver: 100,
		Description: "凝神回元丹药，使用后恢复 500 点法力",
	},
	{
		TemplateID:  PotionLargeMPID,
		Name:        "大回气丹",
		RestoreMP:   2000,
		PriceSilver: 300,
		Description: "高纯聚灵宝丹，使用后恢复 2000 点法力",
	},
}

var potionSpecMap = func() map[int32]*PotionSpec {
	m := make(map[int32]*PotionSpec, len(PotionCatalog)+2)
	for i := range PotionCatalog {
		spec := &PotionCatalog[i]
		m[spec.TemplateID] = spec
	}
	m[LegacyPotionHPID] = &PotionSpec{
		TemplateID:  LegacyPotionHPID,
		Name:        "金创药",
		RestoreHP:   300,
		PriceSilver: 100,
		Description: "疗伤圣药，使用后恢复 300 点气血",
	}
	m[LegacyPotionMPID] = &PotionSpec{
		TemplateID:  LegacyPotionMPID,
		Name:        "回气丹",
		RestoreMP:   150,
		PriceSilver: 150,
		Description: "聚气凝神，使用后恢复 150 点法力",
	}
	return m
}()

// GetPotionSpec 按模板编号查询药品恢复配置，兼容新版 5261616 图集编号与旧版药品编号
func GetPotionSpec(templateID int32) (*PotionSpec, bool) {
	spec, ok := potionSpecMap[templateID]
	return spec, ok
}

// FormatPotionDetailDescription 生成药品在商店或背包中的详情展示文本（OpCode 1032）
func FormatPotionDetailDescription(spec *PotionSpec, count int32) string {
	if spec == nil {
		return ""
	}
	lines := []string{
		spec.Name,
		"*9位置：*0随身",
	}
	if spec.RestoreHP > 0 {
		lines = append(lines, fmt.Sprintf("*9功效：*2恢复气血 +%d", spec.RestoreHP))
	}
	if spec.RestoreMP > 0 {
		lines = append(lines, fmt.Sprintf("*9功效：*3恢复法力 +%d", spec.RestoreMP))
	}
	if count > 0 {
		lines = append(lines, fmt.Sprintf("*9数量：*0%d", count))
	}
	if spec.Description != "" {
		lines = append(lines, "*9描述：*0"+spec.Description)
	}
	return strings.Join(lines, "_")
}
