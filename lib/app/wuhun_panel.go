package app

import (
	"bytes"
	"fmt"
	"math"
	"math/rand"
	"strings"

	"tw_wind/lib/protocol"
)

// 人物武魂窗体（Form 365）及交互控件、消耗与概率规则常量
const (
	WuhunFormID       int32 = 365
	WuhunFormBase     int32 = 365000
	WuhunMenuResource int32 = 365099

	WuhunSlotTableBase int32 = 365001
	WuhunAvatarWidget  int32 = 365014
	WuhunNameLabel     int32 = 365015
	WuhunSetLabel      int32 = 365016

	WuhunBtnSetInfo      int32 = 365021
	WuhunBtnStarInfo     int32 = 365022
	WuhunBtnSoulInfo     int32 = 365023
	WuhunBtnActivateInfo int32 = 365024

	WuhunSubBody      int32 = 365030
	WuhunSubBtnAction int32 = 365031
	WuhunSubBtnBack   int32 = 365032

	WuhunSoftLeft  int32 = 365097
	WuhunSoftRight int32 = 365098

	WuhunSlotCount                 = 13
	WuhunMaxLevel            int16 = 125
	WuhunBaseCostSilver      int64 = 1000
	WuhunCostGrowth                = 1.08
	WuhunSafeSuccessMaxLevel int16 = 40
	WuhunProtectStep         int16 = 5
	WuhunSetStep             int16 = 10

	wuhunSubViewMain       = 0
	wuhunSubViewSetInfo    = 1
	wuhunSubViewStarInfo   = 2
	wuhunSubViewSoulInfo   = 3
	wuhunSubViewActInfo    = 4
	wuhunSubViewSlotDetail = 5

	wuhunSlotPopupMenuSpec = "升级@1_查看属性@2"
	wuhunTableNoGridFlag   = 256
)

// WuhunSlotDef 描述单个星宿武魂槽位对应的部位、星宿名、客户端图标原型与界面坐标
type WuhunSlotDef struct {
	SlotIndex     int
	PartName      string
	StarName      string
	EquipSlot     EquipSlot
	ClientProtoID int32
	PosX          int16
	PosY          int16
}

// WuhunSlotDefs 定义全部 13 个星宿武魂槽位，与客户端 5731616 图集第 0..12 帧及角色穿戴栏位一一对应
var WuhunSlotDefs = [WuhunSlotCount]WuhunSlotDef{
	{SlotIndex: 0, PartName: "护肩", StarName: "天梁", EquipSlot: EquipSlotShoulder, ClientProtoID: -9996, PosX: 24, PosY: 38},
	{SlotIndex: 1, PartName: "头盔", StarName: "紫微", EquipSlot: EquipSlotHelmet, ClientProtoID: -9995, PosX: 54, PosY: 38},
	{SlotIndex: 2, PartName: "项链", StarName: "天机", EquipSlot: EquipSlotNecklace, ClientProtoID: -9994, PosX: 166, PosY: 38},
	{SlotIndex: 3, PartName: "披风", StarName: "天同", EquipSlot: EquipSlotCloak, ClientProtoID: -9993, PosX: 196, PosY: 38},
	{SlotIndex: 4, PartName: "武器", StarName: "破军", EquipSlot: EquipSlotWeapon, ClientProtoID: -9992, PosX: 24, PosY: 66},
	{SlotIndex: 5, PartName: "衣服", StarName: "天府", EquipSlot: EquipSlotArmor, ClientProtoID: -9991, PosX: 54, PosY: 66},
	{SlotIndex: 6, PartName: "护腿", StarName: "天相", EquipSlot: EquipSlotPants, ClientProtoID: -9990, PosX: 166, PosY: 66},
	{SlotIndex: 7, PartName: "腰带", StarName: "巨门", EquipSlot: EquipSlotBelt, ClientProtoID: -9989, PosX: 196, PosY: 66},
	{SlotIndex: 8, PartName: "护腕", StarName: "廉贞", EquipSlot: EquipSlotBracer, ClientProtoID: -9988, PosX: 24, PosY: 94},
	{SlotIndex: 9, PartName: "手套", StarName: "武曲", EquipSlot: EquipSlotGloves, ClientProtoID: -9987, PosX: 54, PosY: 94},
	{SlotIndex: 10, PartName: "鞋子", StarName: "贪狼", EquipSlot: EquipSlotShoes, ClientProtoID: -9986, PosX: 110, PosY: 94},
	{SlotIndex: 11, PartName: "戒指", StarName: "七杀", EquipSlot: EquipSlotRingLeft, ClientProtoID: -9985, PosX: 166, PosY: 94},
	{SlotIndex: 12, PartName: "饰品", StarName: "太阳", EquipSlot: EquipSlotRingRgt, ClientProtoID: -9984, PosX: 196, PosY: 94},
}

// WuhunUpgradeResult 记录单次武魂升级尝试的结果、消耗与掉级保护状态
type WuhunUpgradeResult struct {
	Slot        WuhunSlotDef
	OldLevel    int16
	NewLevel    int16
	Dropped     int16
	CostSilver  int64
	SuccessRate int
	Succeeded   bool
	Protected   bool
}

func wuhunRel(id int32) int8 {
	return int8(id - WuhunFormBase)
}

func isWuhunFormResource(resourceID int32) bool {
	return resourceID == WuhunFormID || (resourceID >= WuhunFormBase && resourceID < WuhunFormBase+1000)
}

// WuhunQualityTier 根据武魂等级返回与装备体系一致的品质编号、品阶名和客户端文本色号
func WuhunQualityTier(level int16) (quality int8, tierName string, colorDigit byte) {
	switch {
	case level >= 100:
		return 5, "仙品", '5'
	case level >= 79:
		return 4, "精品", '7'
	case level >= 59:
		return 3, "上品", '4'
	case level >= 39:
		return 2, "良品", '3'
	default:
		return 1, "凡品", '0'
	}
}

// WuhunGlowCode 返回客户端图标边框流光编码（0=凡品无边框、50=绿、70=蓝、90=紫、110=橙）
func WuhunGlowCode(level int16) int {
	switch {
	case level >= 100:
		return 110
	case level >= 79:
		return 90
	case level >= 59:
		return 70
	case level >= 39:
		return 50
	default:
		return 0
	}
}

// WuhunSlotCellSpec 生成客户端表格单元格识别的武魂图标渲染指令
func WuhunSlotCellSpec(slotIdx int, level int16) string {
	if slotIdx < 0 || slotIdx >= WuhunSlotCount {
		return ""
	}
	// 客户端 s.java 对 #proto 模式小于 40 的流光值会回落为蓝色框，凡品需走 %5731616@frame 加载无色框图标
	if level < 39 {
		return fmt.Sprintf("%%5731616@%d@0@%d", slotIdx, slotIdx)
	}
	return fmt.Sprintf("#%d@%d@0@%d", WuhunSlotDefs[slotIdx].ClientProtoID, WuhunGlowCode(level), slotIdx)
}

func scaleStatPercentInt32(val int32, rate float64) int32 {
	if val <= 0 || rate <= 0 {
		return 0
	}
	return int32(math.Round(float64(val) * rate))
}

func scaleStatPercentInt16(val int16, rate float64) int16 {
	if val <= 0 || rate <= 0 {
		return 0
	}
	return int16(math.Round(float64(val) * rate))
}

func scaleStatPercentInt8(val int8, rate float64) int8 {
	if val <= 0 || rate <= 0 {
		return 0
	}
	return int8(math.Round(float64(val) * rate))
}

// WuhunSlotEquipmentBonus 计算单个武魂槽位按当前等级（每级+1%）对对应穿戴装备提供的属性加成
func WuhunSlotEquipmentBonus(equip *Inventory, slot int, level int16) CombatStats {
	if equip == nil || slot < 0 || slot >= WuhunSlotCount || level <= 0 {
		return CombatStats{}
	}
	if level > WuhunMaxLevel {
		level = WuhunMaxLevel
	}
	item := equip.GetSlotItem(WuhunSlotDefs[slot].EquipSlot)
	if item == nil {
		return CombatStats{}
	}
	base := item.GetTotalStats()
	rate := float64(level) / 100.0
	return CombatStats{
		MaxHP:         scaleStatPercentInt32(base.MaxHP, rate),
		MaxMP:         scaleStatPercentInt32(base.MaxMP, rate),
		PhysAtk:       scaleStatPercentInt32(base.PhysAtk, rate),
		MagAtk:        scaleStatPercentInt32(base.MagAtk, rate),
		PhysDef:       scaleStatPercentInt32(base.PhysDef, rate),
		MagDef:        scaleStatPercentInt32(base.MagDef, rate),
		Speed:         scaleStatPercentInt16(base.Speed, rate),
		Hit:           scaleStatPercentInt16(base.Hit, rate),
		Dodge:         scaleStatPercentInt16(base.Dodge, rate),
		PhysCrit:      scaleStatPercentInt16(base.PhysCrit, rate),
		MagCrit:       scaleStatPercentInt16(base.MagCrit, rate),
		LightningCrit: scaleStatPercentInt8(base.LightningCrit, rate),
		WindCrit:      scaleStatPercentInt8(base.WindCrit, rate),
		FireCrit:      scaleStatPercentInt8(base.FireCrit, rate),
		WaterCrit:     scaleStatPercentInt8(base.WaterCrit, rate),
		EarthCrit:     scaleStatPercentInt8(base.EarthCrit, rate),
		MaxHPPercent:  scaleStatPercentInt16(base.MaxHPPercent, rate),
		MaxMPPercent:  scaleStatPercentInt16(base.MaxMPPercent, rate),
	}
}

// ComputeWuhunEquipmentBonus 汇总全部十三件武魂槽位对已穿戴装备提供的百分比增幅属性
func ComputeWuhunEquipmentBonus(equip *Inventory, slotLevels []int16) CombatStats {
	var total CombatStats
	if equip == nil {
		return total
	}
	for i := 0; i < WuhunSlotCount && i < len(slotLevels); i++ {
		total.Add(WuhunSlotEquipmentBonus(equip, i, slotLevels[i]))
	}
	return total
}

// WuhunSetTier 返回十三件武魂全部达成后的当前套装等级档位（满 10 级激活，每 10 级递增一档）
func WuhunSetTier(slotLevels []int16) int16 {
	if len(slotLevels) < WuhunSlotCount {
		return 0
	}
	minLevel := slotLevels[0]
	for i := 1; i < WuhunSlotCount; i++ {
		if slotLevels[i] < minLevel {
			minLevel = slotLevels[i]
		}
	}
	if minLevel < WuhunSetStep {
		return 0
	}
	return (minLevel / WuhunSetStep) * WuhunSetStep
}

// WuhunSetBonusPercent 返回当前武魂套装档位对五项核心属性的增幅百分比（10级=1.0%、20级=2.0%、30级=3.0%）
func WuhunSetBonusPercent(setTier int16) float64 {
	if setTier < WuhunSetStep {
		return 0
	}
	return float64(setTier) * 0.1
}

// ApplyWuhunSetBonus 将武魂套装百分比加成按攻击、法攻、生命、防御、法防五项应用至角色总属性
func ApplyWuhunSetBonus(stats *CombatStats, setTier int16) {
	if stats == nil || setTier < WuhunSetStep {
		return
	}
	rate := WuhunSetBonusPercent(setTier) / 100.0
	if rate <= 0 {
		return
	}
	stats.PhysAtk += scaleStatPercentInt32(stats.PhysAtk, rate)
	stats.MagAtk += scaleStatPercentInt32(stats.MagAtk, rate)
	stats.MaxHP += scaleStatPercentInt32(stats.MaxHP, rate)
	stats.PhysDef += scaleStatPercentInt32(stats.PhysDef, rate)
	stats.MagDef += scaleStatPercentInt32(stats.MagDef, rate)
}

// WuhunUpgradeCostSilver 返回将武魂从 curLevel 升至 curLevel+1 所需的银两消耗（1级起耗 1000，每级递增 1.08 倍）
func WuhunUpgradeCostSilver(curLevel int16) int64 {
	if curLevel < 0 {
		curLevel = 0
	}
	if curLevel > WuhunMaxLevel {
		curLevel = WuhunMaxLevel
	}
	val := float64(WuhunBaseCostSilver) * math.Pow(WuhunCostGrowth, float64(curLevel))
	const safeMax = float64(math.MaxInt64 / 2)
	if math.IsNaN(val) || math.IsInf(val, 0) || val >= safeMax {
		return math.MaxInt64 / 2
	}
	return int64(math.Round(val))
}

// WuhunUpgradeSuccessRate 返回当前武魂等级点击升级的成功百分比（0~40级 100%，超过40级为 100-(curLevel-40)%）
func WuhunUpgradeSuccessRate(curLevel int16) int {
	if curLevel <= WuhunSafeSuccessMaxLevel {
		return 100
	}
	rate := 100 - int(curLevel-WuhunSafeSuccessMaxLevel)
	if rate < 1 {
		return 1
	}
	return rate
}

// WuhunProtectFloor 返回当前等级的每 5 级安全保护下限（如 55 级下限为 55，56 级下限为 55）
func WuhunProtectFloor(curLevel int16) int16 {
	if curLevel <= 0 {
		return 0
	}
	return (curLevel / WuhunProtectStep) * WuhunProtectStep
}

// WuhunRollFailureDrop 根据 [0,99] 的随机骰子决定升级失败时的原始掉级数（50%不掉、25%掉1、20%掉2、5%掉3）
func WuhunRollFailureDrop(roll int) int16 {
	if roll < 50 {
		return 0
	}
	if roll < 75 {
		return 1
	}
	if roll < 95 {
		return 2
	}
	return 3
}

// UpgradeWuhunSlotWithRoll 使用可控随机值对指定武魂槽位执行一次单级强化，扣银两并同步穿戴装备与套装属性
func (p *Player) UpgradeWuhunSlotWithRoll(slot int, successRoll, dropRoll int) (WuhunUpgradeResult, error) {
	if p == nil {
		return WuhunUpgradeResult{}, fmt.Errorf("角色实例为空")
	}
	if slot < 0 || slot >= WuhunSlotCount {
		return WuhunUpgradeResult{}, fmt.Errorf("无效的武魂槽位: %d", slot)
	}

	def := WuhunSlotDefs[slot]
	ms := p.EnsureMartialSoul()
	cur := ms.SlotStars[slot]
	if cur >= WuhunMaxLevel {
		return WuhunUpgradeResult{Slot: def, OldLevel: cur, NewLevel: cur}, fmt.Errorf("%s武魂(%s)已达 %d 级上限", def.StarName, def.PartName, WuhunMaxLevel)
	}

	cost := WuhunUpgradeCostSilver(cur)
	if !p.DeductSilver(cost) {
		return WuhunUpgradeResult{Slot: def, OldLevel: cur, NewLevel: cur}, fmt.Errorf("银两不足，%s武魂(%s)升至 %d 级需要 %d 银两", def.StarName, def.PartName, cur+1, cost)
	}

	successRate := WuhunUpgradeSuccessRate(cur)
	res := WuhunUpgradeResult{
		Slot:        def,
		OldLevel:    cur,
		NewLevel:    cur,
		CostSilver:  cost,
		SuccessRate: successRate,
	}

	if successRate >= 100 || successRoll < successRate {
		ms.SlotStars[slot] = cur + 1
		res.NewLevel = cur + 1
		res.Succeeded = true
	} else {
		floor := WuhunProtectFloor(cur)
		if cur%WuhunProtectStep == 0 {
			res.Protected = true
			res.NewLevel = cur
		} else {
			rawDrop := WuhunRollFailureDrop(dropRoll)
			target := cur - rawDrop
			if target < floor {
				target = floor
				res.Protected = true
			}
			res.Dropped = cur - target
			res.NewLevel = target
			ms.SlotStars[slot] = target
		}
	}

	p.SyncMartialSoulSummary()
	p.RecalculateStats()
	return res, nil
}

// UpgradeWuhunSlot 对指定槽位武魂执行一次随机概率单级强化
func (p *Player) UpgradeWuhunSlot(slot int) (WuhunUpgradeResult, error) {
	return p.UpgradeWuhunSlotWithRoll(slot, rand.Intn(100), rand.Intn(100))
}

// BuildWuhunMainUI 构建人物武魂（Form 365）主界面二进制布局
func BuildWuhunMainUI(focusSlot int) []byte {
	if focusSlot < 0 || focusSlot >= WuhunSlotCount {
		focusSlot = 0
	}

	type slotNeighbors struct {
		left, right, up, down int8
	}
	nav := [WuhunSlotCount]slotNeighbors{
		0:  {uiNoNeighbor, wuhunRel(WuhunSlotTableBase + 1), uiNoNeighbor, wuhunRel(WuhunSlotTableBase + 4)},
		1:  {wuhunRel(WuhunSlotTableBase + 0), wuhunRel(WuhunSlotTableBase + 2), uiNoNeighbor, wuhunRel(WuhunSlotTableBase + 5)},
		2:  {wuhunRel(WuhunSlotTableBase + 1), wuhunRel(WuhunSlotTableBase + 3), uiNoNeighbor, wuhunRel(WuhunSlotTableBase + 6)},
		3:  {wuhunRel(WuhunSlotTableBase + 2), uiNoNeighbor, uiNoNeighbor, wuhunRel(WuhunSlotTableBase + 7)},
		4:  {uiNoNeighbor, wuhunRel(WuhunSlotTableBase + 5), wuhunRel(WuhunSlotTableBase + 0), wuhunRel(WuhunSlotTableBase + 8)},
		5:  {wuhunRel(WuhunSlotTableBase + 4), wuhunRel(WuhunSlotTableBase + 10), wuhunRel(WuhunSlotTableBase + 1), wuhunRel(WuhunSlotTableBase + 9)},
		6:  {wuhunRel(WuhunSlotTableBase + 10), wuhunRel(WuhunSlotTableBase + 7), wuhunRel(WuhunSlotTableBase + 2), wuhunRel(WuhunSlotTableBase + 11)},
		7:  {wuhunRel(WuhunSlotTableBase + 6), uiNoNeighbor, wuhunRel(WuhunSlotTableBase + 3), wuhunRel(WuhunSlotTableBase + 12)},
		8:  {uiNoNeighbor, wuhunRel(WuhunSlotTableBase + 9), wuhunRel(WuhunSlotTableBase + 4), wuhunRel(WuhunBtnSetInfo)},
		9:  {wuhunRel(WuhunSlotTableBase + 8), wuhunRel(WuhunSlotTableBase + 10), wuhunRel(WuhunSlotTableBase + 5), wuhunRel(WuhunBtnSetInfo)},
		10: {wuhunRel(WuhunSlotTableBase + 9), wuhunRel(WuhunSlotTableBase + 11), uiNoNeighbor, wuhunRel(WuhunBtnSetInfo)},
		11: {wuhunRel(WuhunSlotTableBase + 10), wuhunRel(WuhunSlotTableBase + 12), wuhunRel(WuhunSlotTableBase + 6), wuhunRel(WuhunBtnStarInfo)},
		12: {wuhunRel(WuhunSlotTableBase + 11), uiNoNeighbor, wuhunRel(WuhunSlotTableBase + 7), wuhunRel(WuhunBtnStarInfo)},
	}

	body := new(bytes.Buffer)
	var widgetCount byte

	for i := 0; i < WuhunSlotCount; i++ {
		def := WuhunSlotDefs[i]
		n := nav[i]
		writeUITable(body, WuhunSlotTableBase+int32(i), n.left, n.right, n.up, n.down, def.PosX, def.PosY, 20, 20, []int16{20}, []int8{20}, uiFlagButton)
		widgetCount++
	}

	writeUILabel(body, WuhunAvatarWidget, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 96, 34, 48, 58, uiFlagVisible, "")
	widgetCount++
	writeUILabel(body, WuhunNameLabel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 24, 130, 192, 18, uiFlagVisible, "名称:")
	widgetCount++
	writeUILabel(body, WuhunSetLabel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 24, 152, 192, 18, uiFlagVisible, "当前套装:")
	widgetCount++

	writeUILabel(body, WuhunBtnSetInfo, uiNoNeighbor, wuhunRel(WuhunBtnStarInfo), wuhunRel(WuhunSlotTableBase+9), wuhunRel(WuhunBtnSoulInfo), 28, 180, 86, 26, uiFlagButton, "套装说明")
	widgetCount++
	writeUILabel(body, WuhunBtnStarInfo, wuhunRel(WuhunBtnSetInfo), uiNoNeighbor, wuhunRel(WuhunSlotTableBase+11), wuhunRel(WuhunBtnActivateInfo), 126, 180, 86, 26, uiFlagButton, "升星说明")
	widgetCount++
	writeUILabel(body, WuhunBtnSoulInfo, uiNoNeighbor, wuhunRel(WuhunBtnActivateInfo), wuhunRel(WuhunBtnSetInfo), uiNoNeighbor, 28, 212, 86, 26, uiFlagButton, "武魂说明")
	widgetCount++
	writeUILabel(body, WuhunBtnActivateInfo, wuhunRel(WuhunBtnSoulInfo), uiNoNeighbor, wuhunRel(WuhunBtnStarInfo), uiNoNeighbor, 126, 212, 86, 26, uiFlagButton, "激活说明")
	widgetCount++

	writeUILabel(body, WuhunSoftLeft, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++
	writeUILabel(body, WuhunSoftRight, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 195, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	focusOffset := wuhunRel(WuhunSlotTableBase + int32(focusSlot))
	writeUIFormHeader(out, WuhunFormBase, 1, SkillFormWidth, SkillFormHeight, focusOffset, wuhunRel(WuhunSoftLeft), wuhunRel(WuhunSoftRight), SkillThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// BuildWuhunSubPageUI 构建武魂说明或单槽位属性子页面（Form 365）的二进制布局
func BuildWuhunSubPageUI(bodyText string, showAction bool, actionText string) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	bodyH := int16(224)
	focus := wuhunRel(WuhunSubBtnBack)
	if showAction {
		bodyH = 200
		focus = wuhunRel(WuhunSubBtnAction)
	}

	writeUIRichText(body, WuhunSubBody, 16, 28, 208, bodyH, uiFlagVisible, bodyText)
	widgetCount++

	if showAction {
		writeUILabel(body, WuhunSubBtnAction, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, wuhunRel(WuhunSubBtnBack), 24, 238, 90, 24, uiFlagButton, actionText)
		widgetCount++
		writeUILabel(body, WuhunSubBtnBack, uiNoNeighbor, uiNoNeighbor, wuhunRel(WuhunSubBtnAction), uiNoNeighbor, 126, 238, 90, 24, uiFlagButton, "返回武魂")
		widgetCount++
	} else {
		writeUILabel(body, WuhunSubBtnBack, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 75, 258, 90, 24, uiFlagButton, "返回武魂")
		widgetCount++
	}

	writeUILabel(body, WuhunSoftLeft, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++
	writeUILabel(body, WuhunSoftRight, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 195, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	writeUIFormHeader(out, WuhunFormBase, 1, SkillFormWidth, SkillFormHeight, focus, wuhunRel(WuhunSoftLeft), wuhunRel(WuhunSoftRight), SkillThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

func wuhunMainFlagsPacket() *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(WuhunFormID)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)

	flagCount := int8(3 + 2 + WuhunSlotCount)
	pkt.AddByte(flagCount)
	for _, id := range []int32{WuhunAvatarWidget, WuhunNameLabel, WuhunSetLabel} {
		pkt.AddInt(id)
		pkt.AddInt(skillPlainTextFlag)
		pkt.AddInt(1)
	}
	for _, id := range []int32{WuhunNameLabel, WuhunSetLabel} {
		pkt.AddInt(id)
		pkt.AddInt(skillCenterAlignFlag)
		pkt.AddInt(0)
	}
	for i := 0; i < WuhunSlotCount; i++ {
		pkt.AddInt(WuhunSlotTableBase + int32(i))
		pkt.AddInt(wuhunTableNoGridFlag)
		pkt.AddInt(1)
	}
	pkt.AddByte(0)
	pkt.AddByte(0)
	return pkt
}

func formatWuhunStatPairs(stats CombatStats) string {
	parts := make([]string, 0, 8)
	appendPart := func(label string, val int32) {
		if val > 0 {
			parts = append(parts, fmt.Sprintf("%s+%d", label, val))
		}
	}
	appendPart("生命", stats.MaxHP)
	appendPart("法力", stats.MaxMP)
	appendPart("物攻", stats.PhysAtk)
	appendPart("法攻", stats.MagAtk)
	appendPart("物防", stats.PhysDef)
	appendPart("法防", stats.MagDef)
	appendPart("速度", int32(stats.Speed))
	appendPart("命中", int32(stats.Hit))
	appendPart("闪避", int32(stats.Dodge))
	if stats.PhysCrit > 0 {
		parts = append(parts, fmt.Sprintf("暴击+%d.%02d%%", stats.PhysCrit/100, stats.PhysCrit%100))
	}
	if len(parts) == 0 {
		return "暂无"
	}
	return strings.Join(parts, " ")
}

func wuhunExplanationContent(subView int, p *Player) (title string, body string) {
	var ms *MartialSoul
	var equip *Inventory
	if p != nil {
		ms = p.EnsureMartialSoul()
		equip = p.Equipment
	}

	switch subView {
	case wuhunSubViewSetInfo:
		var curTier int16
		if ms != nil {
			curTier = WuhunSetTier(ms.SlotStars)
		}
		curPct := WuhunSetBonusPercent(curTier)
		lines := []string{
			fmt.Sprintf("*9武魂套装(%d)", curTier),
			fmt.Sprintf("*3攻击+%.1f%%_法攻+%.1f%%_生命+%.1f%%_防御+%.1f%%_法防+%.1f%%", curPct, curPct, curPct, curPct, curPct),
			"*0全身十三星宿武魂共同提升至一定境界后，可激活并逐步强化武魂套装效果，全方位增幅角色攻防与生命。",
		}
		return "套装说明", strings.Join(lines, "_")
	case wuhunSubViewStarInfo:
		lines := []string{
			"*9【武魂升级】",
			"*0消耗银两可对星宿武魂逐级淬炼，每次成功提升 1 级，对应部位穿戴的装备将获得更强的属性增幅。",
			"*0武魂境界越高，淬炼难度与消耗越高；高阶淬炼失败时存在等级回落风险，部分境界节点受星宿庇护，不会跌破当前节点。",
		}
		return "升星说明", strings.Join(lines, "_")
	case wuhunSubViewSoulInfo:
		var bonus CombatStats
		if ms != nil {
			bonus = ComputeWuhunEquipmentBonus(equip, ms.SlotStars)
		}
		lines := []string{
			"*9【十三星宿部位与品阶】",
			"*0武魂每提升 1 级，对应栏位已穿戴装备的属性将额外获得提升。",
			"*0随着等级提升，武魂将依次显现 *0凡品(白)_*3良品(绿)_*4上品(蓝)_*7精品(紫)_*5仙品(橙) *0五重品阶。",
			"*9当前穿戴装备武魂增幅：*3" + formatWuhunStatPairs(bonus),
		}
		return "武魂说明", strings.Join(lines, "_")
	default:
		lines := []string{
			"*9【武魂激活与培养指南】",
			"*0选中任意星宿槽位并点击【升级】，消耗银两即可开启该星宿武魂的淬炼与部位增幅。",
			"*0均衡提升全身十三星宿武魂，达成境界共鸣即可激活强力武魂套装。",
		}
		return "激活说明", strings.Join(lines, "_")
	}
}

func (s *GameSession) sendWuhunNotice(msg string) {
	s.SendSystemNotice(msg)
	s.SendFloatingNotice(msg)
}

func (s *GameSession) sendWuhunText(widgetID int32, text string) {
	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	pkt.AddInt(widgetID)
	pkt.AddShort(1)
	pkt.AddString(text)
	_ = s.SendPacket(pkt)
}

// OpenWuhunPanel 打开人物武魂（Form 365）主界面，对应客户端菜单点击 365099
func (s *GameSession) OpenWuhunPanel() bool {
	if s == nil || s.player == nil {
		return false
	}

	s.skillPageOpen = false
	s.skillDetailOpen = false
	s.forgePageOpen = false
	s.forgeDetailOpen = false
	s.mohunPageOpen = false
	s.mohunSubView = mohunSubViewMain
	s.advancedPageOpen = false
	s.wuhunPageOpen = true
	s.wuhunSubView = wuhunSubViewMain
	if s.wuhunSelectedSlot < 0 || s.wuhunSelectedSlot >= WuhunSlotCount {
		s.wuhunSelectedSlot = 0
	}

	s.player.EnsureMartialSoul()

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(WuhunFormID)
	_ = s.SendPacket(closeOld)

	uiBytes := BuildWuhunMainUI(s.wuhunSelectedSlot)
	zipBytes := ZipStoredBytes("365.ui", uiBytes)

	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(WuhunFormID)
	openPkt.AddByte(1)
	openPkt.AddString(wuhunSlotPopupMenuSpec)
	_ = s.SendPacket(openPkt)

	_ = s.SendPacket(wuhunMainFlagsPacket())
	s.refreshWuhunMainInPlace()
	return true
}

func (s *GameSession) refreshWuhunMainInPlace() {
	if s.player == nil {
		return
	}
	ms := s.player.EnsureMartialSoul()
	if s.wuhunSelectedSlot < 0 || s.wuhunSelectedSlot >= WuhunSlotCount {
		s.wuhunSelectedSlot = 0
	}

	s.sendWuhunText(WuhunFormBase, "人物武魂_@操作_@返回")
	s.sendWuhunText(WuhunAvatarWidget, "^0@0@0@1")

	for i := 0; i < WuhunSlotCount; i++ {
		s.sendWuhunText(WuhunSlotTableBase+int32(i), WuhunSlotCellSpec(i, ms.SlotStars[i]))
	}

	s.refreshWuhunSummaryLabels(ms)
}

func (s *GameSession) refreshWuhunSummaryLabels(ms *MartialSoul) {
	if ms == nil {
		return
	}
	selDef := WuhunSlotDefs[s.wuhunSelectedSlot]
	selLevel := ms.SlotStars[s.wuhunSelectedSlot]
	_, _, colorDigit := WuhunQualityTier(selLevel)
	nameLine := fmt.Sprintf("%c名称:%s%d星", colorDigit, selDef.StarName, selLevel)
	s.sendWuhunText(WuhunNameLabel, nameLine)

	setTier := WuhunSetTier(ms.SlotStars)
	setLine := "9当前套装:未激活"
	if setTier >= WuhunSetStep {
		setLine = fmt.Sprintf("9当前套装:%d星", setTier)
	}
	s.sendWuhunText(WuhunSetLabel, setLine)
}

func (s *GameSession) openWuhunExplanationSubPage(subView int) {
	if s.player == nil {
		return
	}
	s.wuhunSubView = subView
	title, bodyText := wuhunExplanationContent(subView, s.player)

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(WuhunFormID)
	_ = s.SendPacket(closeOld)

	zipBytes := ZipStoredBytes("365.ui", BuildWuhunSubPageUI(bodyText, false, ""))
	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(WuhunFormID)
	openPkt.AddByte(0)
	_ = s.SendPacket(openPkt)

	s.sendWuhunText(WuhunFormBase, title+"_@_@返回")
}

func (s *GameSession) openWuhunSlotDetailSubPage(slotIdx int) {
	if s.player == nil || slotIdx < 0 || slotIdx >= WuhunSlotCount {
		return
	}
	ms := s.player.EnsureMartialSoul()
	s.wuhunSelectedSlot = slotIdx
	s.wuhunSubView = wuhunSubViewSlotDetail

	def := WuhunSlotDefs[slotIdx]
	level := ms.SlotStars[slotIdx]
	_, _, colorDigit := WuhunQualityTier(level)
	curBonus := WuhunSlotEquipmentBonus(s.player.Equipment, slotIdx, level)
	equipped := s.player.Equipment.GetSlotItem(def.EquipSlot)

	equipDesc := "未穿戴对应部位装备"
	if equipped != nil {
		equipDesc = fmt.Sprintf("%s (+%d%%)", equipped.Name, level)
	}

	var statusLine string
	showAction := level < WuhunMaxLevel
	if showAction {
		cost := WuhunUpgradeCostSilver(level)
		statusLine = fmt.Sprintf("*9升级消耗：*6%d 银两", cost)
	} else {
		statusLine = "*9状态：*5已臻化境"
	}

	bodyText := strings.Join([]string{
		fmt.Sprintf("*9星宿武魂：*%c%s%d星（%s）", colorDigit, def.StarName, level, def.PartName),
		fmt.Sprintf("*9对应装备：*0%s", equipDesc),
		"*9当前装备增幅：*3" + formatWuhunStatPairs(curBonus),
		statusLine,
		fmt.Sprintf("*9当前银两：*0%d 两", s.player.GetSilver()),
	}, "_")

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(WuhunFormID)
	_ = s.SendPacket(closeOld)

	zipBytes := ZipStoredBytes("365.ui", BuildWuhunSubPageUI(bodyText, showAction, "武魂升级"))
	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(WuhunFormID)
	openPkt.AddByte(0)
	_ = s.SendPacket(openPkt)

	s.sendWuhunText(WuhunFormBase, fmt.Sprintf("%s武魂_@_@返回", def.StarName))
}

func (s *GameSession) closeWuhunPanel() {
	s.wuhunPageOpen = false
	s.wuhunSubView = wuhunSubViewMain
	closePkt := protocol.NewPacket(protocol.OpUIForm)
	closePkt.AddShort(5)
	closePkt.AddInt(WuhunFormID)
	_ = s.SendPacket(closePkt)
}

func (s *GameSession) performWuhunUpgrade(slotIdx int, reopenDetail bool) {
	res, err := s.player.UpgradeWuhunSlot(slotIdx)
	if err != nil {
		s.sendWuhunNotice(err.Error())
		if !reopenDetail {
			s.refreshWuhunMainInPlace()
		}
		return
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()

	var msg string
	switch {
	case res.Succeeded:
		msg = fmt.Sprintf("%s武魂(%s)升级成功！消耗 %d 两，当前 %d 星", res.Slot.StarName, res.Slot.PartName, res.CostSilver, res.NewLevel)
	case res.Dropped == 0:
		msg = fmt.Sprintf("%s武魂(%s)升级失败，消耗 %d 两，当前仍为 %d 星", res.Slot.StarName, res.Slot.PartName, res.CostSilver, res.NewLevel)
	default:
		msg = fmt.Sprintf("%s武魂(%s)升级失败，消耗 %d 两，武魂回落至 %d 星", res.Slot.StarName, res.Slot.PartName, res.CostSilver, res.NewLevel)
	}
	s.sendWuhunNotice(msg)

	if reopenDetail {
		s.openWuhunSlotDetailSubPage(slotIdx)
		return
	}
	s.refreshWuhunMainInPlace()
}

func (s *GameSession) handleWuhunUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil {
		return
	}

	if subCmd == 5 {
		s.wuhunPageOpen = false
		s.wuhunSubView = wuhunSubViewMain
		return
	}

	if resourceID == WuhunSoftRight || resourceID == WuhunSubBtnBack {
		if s.wuhunSubView != wuhunSubViewMain {
			s.OpenWuhunPanel()
			return
		}
		s.closeWuhunPanel()
		return
	}

	if resourceID >= WuhunSlotTableBase && resourceID < WuhunSlotTableBase+WuhunSlotCount {
		slotIdx := int(resourceID - WuhunSlotTableBase)
		if len(pkt.Elements) >= 4 {
			if slotExtra, ok := pkt.GetInteger(3); ok && slotExtra >= 0 && slotExtra < WuhunSlotCount {
				slotIdx = int(slotExtra)
			}
		}
		s.wuhunSelectedSlot = slotIdx

		menuAction := int32(0)
		if len(pkt.Elements) >= 7 {
			if actVal, ok := pkt.GetInteger(6); ok {
				menuAction = int32(actVal)
			}
		}

		switch menuAction {
		case 1:
			s.performWuhunUpgrade(slotIdx, false)
		case 2:
			s.openWuhunSlotDetailSubPage(slotIdx)
		default:
			ms := s.player.EnsureMartialSoul()
			s.refreshWuhunSummaryLabels(ms)
		}
		return
	}

	switch resourceID {
	case WuhunBtnSetInfo:
		s.openWuhunExplanationSubPage(wuhunSubViewSetInfo)
	case WuhunBtnStarInfo:
		s.openWuhunExplanationSubPage(wuhunSubViewStarInfo)
	case WuhunBtnSoulInfo:
		s.openWuhunExplanationSubPage(wuhunSubViewSoulInfo)
	case WuhunBtnActivateInfo:
		s.openWuhunExplanationSubPage(wuhunSubViewActInfo)
	case WuhunSubBtnAction:
		if s.wuhunSubView != wuhunSubViewSlotDetail {
			return
		}
		s.performWuhunUpgrade(s.wuhunSelectedSlot, true)
	}
}
