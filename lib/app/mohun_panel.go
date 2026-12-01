package app

import (
	"bytes"
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/protocol"
)

// 魔魂窗体（Form 360）、猎魔入口（361000）及全部交互控件与消耗常量定义
const (
	MohunFormID       int32 = 360
	MohunFormBase     int32 = 360000
	MohunMenuResource int32 = 360000
	LiemoFormID       int32 = 361
	LiemoMenuResource int32 = 361000

	MohunTabPlayer    int32 = 360001
	MohunTabPet       int32 = 360002
	MohunAvatarWidget int32 = 360007
	MohunEquipTable   int32 = 360008
	MohunBagTable     int32 = 360009

	MohunBtnExpand   int32 = 360011
	MohunBtnSellAll  int32 = 360012
	MohunBtnExchange int32 = 360013
	MohunBtnHunt     int32 = 360014
	MohunBtnSort     int32 = 360015

	MohunSubBody    int32 = 360030
	MohunSubBtnA    int32 = 360031
	MohunSubBtnB    int32 = 360032
	MohunSubBtnBack int32 = 360033

	MohunHuntNpc1           int32 = 360041
	MohunHuntNpc2           int32 = 360042
	MohunHuntNpc3           int32 = 360043
	MohunHuntNpc4           int32 = 360044
	MohunHuntCost1          int32 = 360045
	MohunHuntCost2          int32 = 360046
	MohunHuntCost3          int32 = 360047
	MohunHuntCost4          int32 = 360048
	MohunHuntTable          int32 = 360050
	MohunHuntBtnOnce        int32 = 360051
	MohunHuntBtnTen         int32 = 360052
	MohunHuntBtnExtract     int32 = 360053
	MohunHuntBtnSellAll     int32 = 360054
	MohunHuntConfirmDialogID int32 = 360900

	MohunSoftLeft  int32 = 360097
	MohunSoftRight int32 = 360098

	MohunEquipSlotCount         = 6
	MohunBagCols                = 8
	MohunHuntBagRows            = 6
	MohunHuntBagCapacity        = MohunHuntBagRows * MohunBagCols
	MohunHuntBatchCount         = 10
	MohunHuntRollBase           = 1000
	MohunMaxExpandCount    int8 = 2
	MohunMaxLevel         int16 = 10
	MohunFragMaxStack     int32 = 99
	MohunKindExpPill      int32 = 100
	MohunExpPillValue     int32 = 500
	MohunImmortalLv1UpExp int32 = 2000
	MohunImmortalBaseSell int32 = 500
	MohunExCostExquisite  int32 = 200
	MohunExCostImmortal   int32 = 400

	mohunTabPlayerIdx = 0
	mohunTabPetIdx    = 1

	mohunSubViewMain     = 0
	mohunSubViewHunt     = 1
	mohunSubViewExchange = 2
	mohunSubViewDetail   = 3

	mohunPopupMenuSpec     = "装备/卸下@1_升级@2_查看属性@3_卖出@4"
	mohunHuntPopupMenuSpec = "提取到主背包@1_查看属性@3_卖出@4"
)

// MohunKindDef 描述一类魔魂的属性方向、十级仙品满值与客户端图标切片映射
type MohunKindDef struct {
	KindID         int32
	Name           string
	StatKey        string
	StatName       string
	ImmortalMaxVal int32
	IsPercent      bool
	AtlasXX        int
	FrameFF        int
}

// MohunOrb 表示单颗魔魂珠实例的品阶、等级、经验与类型定义
type MohunOrb struct {
	InstanceID int64  `json:"instance_id"`
	KindID     int32  `json:"kind_id"`
	Name       string `json:"name"`
	Quality    int8   `json:"quality"`
	Level      int16  `json:"level"`
	Exp        int32  `json:"exp"`
}

// MohunSystem 维护角色与宠物各自佩戴的 6 颗魔魂、魔魂主背包、猎魔临时背包、魔魂精粹及魔魂经验池
type MohunSystem struct {
	Equipped    [MohunEquipSlotCount]*MohunOrb `json:"equipped"`
	PetEquipped [MohunEquipSlotCount]*MohunOrb `json:"pet_equipped"`
	Bag         []*MohunOrb                    `json:"bag"`
	HuntBag     []*MohunOrb                    `json:"hunt_bag"`
	Fragments   int32                          `json:"fragments"`
	ExpPool     int32                          `json:"exp_pool"`
	ExpandCount int8                           `json:"expand_count"`
}

// MohunKinds 定义十一大魔魂类型及其十级仙品满值与客户端 5XX1616 图集切片坐标（百分比属性按万分比存储）
var MohunKinds = []MohunKindDef{
	{KindID: 1, Name: "蚩尤之魂", StatKey: "phys_atk", StatName: "物攻", ImmortalMaxVal: 2000, AtlasXX: 87, FrameFF: 0},
	{KindID: 2, Name: "轩辕之魂", StatKey: "mag_atk", StatName: "法攻", ImmortalMaxVal: 2000, AtlasXX: 87, FrameFF: 2},
	{KindID: 3, Name: "伏羲之魂", StatKey: "phys_def", StatName: "物防", ImmortalMaxVal: 2000, AtlasXX: 87, FrameFF: 5},
	{KindID: 4, Name: "女娲之魂", StatKey: "mag_def", StatName: "法防", ImmortalMaxVal: 2000, AtlasXX: 87, FrameFF: 7},
	{KindID: 5, Name: "神农之魂", StatKey: "max_hp", StatName: "生命", ImmortalMaxVal: 4000, AtlasXX: 87, FrameFF: 6},
	{KindID: 6, Name: "夸父之魂", StatKey: "phys_block", StatName: "格挡", ImmortalMaxVal: 2000, IsPercent: true, AtlasXX: 87, FrameFF: 20},
	{KindID: 7, Name: "刑天之魂", StatKey: "crit", StatName: "暴击", ImmortalMaxVal: 2000, IsPercent: true, AtlasXX: 87, FrameFF: 3},
	{KindID: 8, Name: "玄女之魂", StatKey: "crit_resist", StatName: "免暴", ImmortalMaxVal: 2000, IsPercent: true, AtlasXX: 87, FrameFF: 29},
	{KindID: 9, Name: "帝俊之魂", StatKey: "phys_flat_dmg", StatName: "物理致伤", ImmortalMaxVal: 500, AtlasXX: 87, FrameFF: 25},
	{KindID: 10, Name: "后土之魂", StatKey: "mag_flat_dmg", StatName: "法术致伤", ImmortalMaxVal: 500, AtlasXX: 87, FrameFF: 28},
	{KindID: 11, Name: "烛龙之魂", StatKey: "mag_block", StatName: "法术格挡", ImmortalMaxVal: 2000, IsPercent: true, AtlasXX: 87, FrameFF: 21},
}

// MohunFragmentProtoID 为魔魂碎片在背包中展示的图标原型编号（对应 5251616 图集第 8 帧无光效框）
var MohunFragmentProtoID = MohunClientProtoID(config.QualityCommon, 25, 8)

// MohunExpPillProtoID 为魔魂经验丹在背包中展示的图标原型编号（对应 5311616 图集第 1 帧上品流光框）
var MohunExpPillProtoID = MohunClientProtoID(config.QualityFine, 31, 1)

// MohunHuntTierCosts 定义四档猎魔入口每次消耗的仙晶数额
var MohunHuntTierCosts = [4]int32{5, 10, 20, 30}

// MohunHuntPortraitIDs 定义四档猎魔师对应的客户端头像资源编号
var MohunHuntPortraitIDs = [4]int32{7220000, 7240000, 7260000, 7280000}

// MohunExpandCrystalCosts 定义魔魂背包逐次扩容所需的仙晶消耗（8->16 需 100 仙晶，16->24 需 200 仙晶）
var MohunExpandCrystalCosts = [MohunMaxExpandCount]int32{100, 200}

func mohunRel(id int32) int8 {
	return int8(id - MohunFormBase)
}

func isMohunFormResource(resourceID int32) bool {
	return resourceID == MohunFormID || resourceID == LiemoFormID || (resourceID >= MohunFormBase && resourceID < MohunFormBase+1000)
}

// FindMohunKind 按类型编号查询魔魂基础配置
func FindMohunKind(kindID int32) (MohunKindDef, bool) {
	for _, k := range MohunKinds {
		if k.KindID == kindID {
			return k, true
		}
	}
	return MohunKindDef{}, false
}

// MohunClientProtoID 生成客户端 ba.java case 68 识别的魔魂图标编号，附带与装备一致的品质流光框
func MohunClientProtoID(quality int8, atlasXX, frameFF int) int32 {
	q := quality
	if q < config.QualityCommon {
		q = config.QualityCommon
	}
	if q > config.QualityImmortal {
		q = config.QualityImmortal
	}
	qDigit := uint32(4 + q)
	unsigned := uint32(2801000000) + qDigit*10000 + uint32(atlasXX)*100 + uint32(frameFF)
	return int32(unsigned)
}

// IsExpPill 判断当前槽位对象是否为魔魂经验丹
func (o *MohunOrb) IsExpPill() bool {
	return o != nil && o.KindID == MohunKindExpPill
}

// ProtoID 返回当前魔魂或魔魂经验丹对应的客户端渲染图标编号
func (o *MohunOrb) ProtoID() int32 {
	if o == nil {
		return MohunFragmentProtoID
	}
	if o.IsExpPill() {
		return MohunExpPillProtoID
	}
	kind, ok := FindMohunKind(o.KindID)
	if !ok {
		return MohunFragmentProtoID
	}
	return MohunClientProtoID(o.Quality, kind.AtlasXX, kind.FrameFF)
}

// MohunQualityMultiplier 返回指定魔魂品阶相对仙品满值的缩放倍率（逐阶减半）
func MohunQualityMultiplier(quality int8) float64 {
	switch quality {
	case config.QualityImmortal:
		return 1.0
	case config.QualityExquisite:
		return 0.5
	case config.QualityFine:
		return 0.25
	case config.QualityGood:
		return 0.125
	default:
		return 0.0625
	}
}

func clampMohunQuality(quality int8) int8 {
	if quality < config.QualityCommon {
		return config.QualityCommon
	}
	if quality > config.QualityImmortal {
		return config.QualityImmortal
	}
	return quality
}

// MohunExpRequiredForQuality 返回指定品阶魔魂从 level 升到下一级所需的魔魂经验（仙品 1->2 为 2000 且逐级翻倍，低阶逐阶减半）
func MohunExpRequiredForQuality(quality int8, level int16) int32 {
	if level < 1 {
		level = 1
	}
	if level >= MohunMaxLevel {
		return 0
	}
	q := clampMohunQuality(quality)
	shift := uint(config.QualityImmortal - q)
	return (MohunImmortalLv1UpExp << uint(level-1)) >> shift
}

// MohunExpRequired 返回仙品魔魂从当前等级升到下一级所需的魔魂经验
func MohunExpRequired(level int16) int32 {
	return MohunExpRequiredForQuality(config.QualityImmortal, level)
}

// MohunBaseSellExp 返回指定品阶 1 级魔魂卖出时的基础魔魂经验（仙品 500、精品 250、上品 125、良品 62、凡品 31）
func MohunBaseSellExp(quality int8) int32 {
	q := clampMohunQuality(quality)
	return MohunImmortalBaseSell >> uint(config.QualityImmortal-q)
}

// MohunSellExp 返回单颗魔魂直接卖出后可获得的魔魂经验（基础经验 + 已投入升级经验的一半；经验丹固定 500）
func (o *MohunOrb) MohunSellExp() int32 {
	if o == nil {
		return 0
	}
	if o.IsExpPill() {
		return MohunExpPillValue
	}
	var invested int32
	for lvl := int16(1); lvl < o.Level && lvl < MohunMaxLevel; lvl++ {
		invested += MohunExpRequiredForQuality(o.Quality, lvl)
	}
	if o.Exp > 0 {
		invested += o.Exp
	}
	return MohunBaseSellExp(o.Quality) + invested/2
}

// MohunSellFragments 返回指定品阶魔魂卖出后额外产出的魔魂精粹数量（仅仙品 20、精品 5，其余不产出）
func MohunSellFragments(quality int8) int32 {
	switch quality {
	case config.QualityImmortal:
		return 20
	case config.QualityExquisite:
		return 5
	default:
		return 0
	}
}

// MohunSellFragments 返回单颗魔魂直接卖出后额外产出的魔魂精粹数量
func (o *MohunOrb) MohunSellFragments() int32 {
	if o == nil || o.IsExpPill() {
		return 0
	}
	return MohunSellFragments(o.Quality)
}

// StatValue 计算单颗魔魂在当前品阶与等级下的属性主数值（百分比属性以万分比返回）
func (o *MohunOrb) StatValue() int32 {
	if o == nil {
		return 0
	}
	kind, ok := FindMohunKind(o.KindID)
	if !ok {
		return 0
	}
	lvl := o.Level
	if lvl < 1 {
		lvl = 1
	}
	if lvl > MohunMaxLevel {
		lvl = MohunMaxLevel
	}
	raw := float64(kind.ImmortalMaxVal) * MohunQualityMultiplier(o.Quality) * float64(lvl) / float64(MohunMaxLevel)
	return int32(math.Round(raw))
}

// ToCombatStats 计算单颗魔魂当前等级与品阶下提供的战斗属性加成
func (o *MohunOrb) ToCombatStats() CombatStats {
	if o == nil {
		return CombatStats{}
	}
	kind, ok := FindMohunKind(o.KindID)
	if !ok {
		return CombatStats{}
	}
	val := o.StatValue()
	switch kind.StatKey {
	case "phys_atk":
		return CombatStats{PhysAtk: val}
	case "mag_atk":
		return CombatStats{MagAtk: val}
	case "phys_def":
		return CombatStats{PhysDef: val}
	case "mag_def":
		return CombatStats{MagDef: val}
	case "max_hp":
		return CombatStats{MaxHP: val}
	case "phys_block":
		return CombatStats{PhysDamageReduce: int16(val)}
	case "crit":
		return CombatStats{PhysCrit: int16(val), MagCrit: int16(val)}
	case "crit_resist":
		return CombatStats{PhysCritResist: int16(val), MagCritResist: int16(val)}
	case "phys_flat_dmg":
		return CombatStats{PhysFlatDamage: val}
	case "mag_flat_dmg":
		return CombatStats{MagFlatDamage: val}
	case "mag_block":
		return CombatStats{MagDamageReduce: int16(val)}
	default:
		return CombatStats{}
	}
}

// ComputeMohunEquippedBonus 汇总人物已佩戴的六颗魔魂提供的总属性加成
func ComputeMohunEquippedBonus(ms *MohunSystem) CombatStats {
	if ms == nil {
		return CombatStats{}
	}
	var total CombatStats
	for _, orb := range ms.Equipped {
		if orb != nil {
			total.Add(orb.ToCombatStats())
		}
	}
	return total
}

// NewMohunExpPill 创建一颗可存放于魔魂背包的魔魂经验丹（卖出可得 500 魔魂经验）
func NewMohunExpPill() *MohunOrb {
	return &MohunOrb{
		InstanceID: NextItemInstanceID(),
		KindID:     MohunKindExpPill,
		Name:       "魔魂经验丹",
		Quality:    config.QualityFine,
		Level:      1,
	}
}

// NewMohunOrb 创建一颗指定类型与品阶的 1 级魔魂实例
func NewMohunOrb(kindID int32, quality int8) *MohunOrb {
	kind, ok := FindMohunKind(kindID)
	if !ok {
		kind = MohunKinds[0]
	}
	q := clampMohunQuality(quality)
	return &MohunOrb{
		InstanceID: NextItemInstanceID(),
		KindID:     kind.KindID,
		Name:       kind.Name,
		Quality:    q,
		Level:      1,
	}
}

// EnsureMohun 确保角色持有初始化完毕的魔魂系统容器，并同步旧存档的官方魔魂名称
func (p *Player) EnsureMohun() *MohunSystem {
	if p == nil {
		return nil
	}
	if p.Mohun == nil {
		p.Mohun = &MohunSystem{}
	}
	if p.Mohun.ExpandCount < 0 {
		p.Mohun.ExpandCount = 0
	} else if p.Mohun.ExpandCount > MohunMaxExpandCount {
		p.Mohun.ExpandCount = MohunMaxExpandCount
	}
	if p.Mohun.Fragments < 0 {
		p.Mohun.Fragments = 0
	}
	if p.Mohun.ExpPool < 0 {
		p.Mohun.ExpPool = 0
	}
	normalizeOrbName := func(orb *MohunOrb) {
		if orb == nil {
			return
		}
		if orb.Exp > 0 {
			p.Mohun.ExpPool += orb.Exp
			orb.Exp = 0
		}
		if orb.IsExpPill() {
			orb.Name = "魔魂经验丹"
			return
		}
		if kind, ok := FindMohunKind(orb.KindID); ok {
			orb.Name = kind.Name
		}
	}
	for _, orb := range p.Mohun.Equipped {
		normalizeOrbName(orb)
	}
	for _, orb := range p.Mohun.PetEquipped {
		normalizeOrbName(orb)
	}
	for _, orb := range p.Mohun.Bag {
		normalizeOrbName(orb)
	}
	for _, orb := range p.Mohun.HuntBag {
		normalizeOrbName(orb)
	}
	return p.Mohun
}

func mohunFragmentStackCount(fragments int32) int {
	if fragments <= 0 {
		return 0
	}
	return int((fragments + MohunFragMaxStack - 1) / MohunFragMaxStack)
}

// MohunBagCapacity 返回角色当前魔魂背包总格数（8 / 16 / 24）
func (p *Player) MohunBagCapacity() int {
	ms := p.EnsureMohun()
	if ms == nil {
		return MohunBagCols
	}
	return (1 + int(ms.ExpandCount)) * MohunBagCols
}

// MohunUsedBagSlots 返回当前魔魂碎片堆叠与魔魂珠共占用的格子数量
func (p *Player) MohunUsedBagSlots() int {
	ms := p.EnsureMohun()
	if ms == nil {
		return 0
	}
	count := mohunFragmentStackCount(ms.Fragments)
	for _, orb := range ms.Bag {
		if orb != nil {
			count++
		}
	}
	return count
}

// MohunHuntBagUsedSlots 返回当前猎魔临时背包中占用的格子数量
func (p *Player) MohunHuntBagUsedSlots() int {
	ms := p.EnsureMohun()
	if ms == nil {
		return 0
	}
	count := 0
	for _, orb := range ms.HuntBag {
		if orb != nil {
			count++
		}
	}
	return count
}

func (ms *MohunSystem) activeEquipArray(tab int) *[MohunEquipSlotCount]*MohunOrb {
	if tab == mohunTabPetIdx {
		return &ms.PetEquipped
	}
	return &ms.Equipped
}

func removeMohunFromSlice(list *[]*MohunOrb, instanceID int64) (*MohunOrb, int) {
	if list == nil {
		return nil, -1
	}
	for i, orb := range *list {
		if orb != nil && (orb.InstanceID == instanceID || int32(orb.InstanceID) == int32(instanceID)) {
			*list = append((*list)[:i], (*list)[i+1:]...)
			return orb, i
		}
	}
	return nil, -1
}

func (p *Player) removeMohunFromBag(instanceID int64) (*MohunOrb, int) {
	ms := p.EnsureMohun()
	if ms == nil {
		return nil, -1
	}
	return removeMohunFromSlice(&ms.Bag, instanceID)
}

func (p *Player) removeMohunFromHuntBag(instanceID int64) (*MohunOrb, int) {
	ms := p.EnsureMohun()
	if ms == nil {
		return nil, -1
	}
	return removeMohunFromSlice(&ms.HuntBag, instanceID)
}

// ExpandMohunBag 花费仙晶将魔魂背包从 8 格扩充至 16 格，或从 16 格扩充至 24 格
func (p *Player) ExpandMohunBag() (int, int32, error) {
	ms := p.EnsureMohun()
	if ms.ExpandCount >= MohunMaxExpandCount {
		return p.MohunBagCapacity(), 0, fmt.Errorf("魔魂背包已达 %d 格最大上限", p.MohunBagCapacity())
	}
	cost := MohunExpandCrystalCosts[ms.ExpandCount]
	if !p.DeductCrystals(cost) {
		return p.MohunBagCapacity(), 0, fmt.Errorf("仙晶不足，扩容魔魂背包需要 %d 仙晶（当前 %d 仙晶）", cost, p.GetCrystals())
	}
	ms.ExpandCount++
	return p.MohunBagCapacity(), cost, nil
}

// EquipMohunOrb 将背包中的魔魂佩戴到人物或宠物的空余魔魂槽位，禁止同一对象重复佩戴同类魔魂
func (p *Player) EquipMohunOrb(tab int, instanceID int64) (*MohunOrb, int, error) {
	ms := p.EnsureMohun()
	arr := ms.activeEquipArray(tab)

	var candidate *MohunOrb
	for _, orb := range ms.Bag {
		if orb != nil && (orb.InstanceID == instanceID || int32(orb.InstanceID) == int32(instanceID)) {
			candidate = orb
			break
		}
	}
	if candidate == nil {
		return nil, -1, fmt.Errorf("未在魔魂背包中找到该魔魂")
	}
	if candidate.IsExpPill() {
		return nil, -1, fmt.Errorf("魔魂经验丹无法佩戴，可直接卖出获得 %d 魔魂经验", MohunExpPillValue)
	}

	emptySlot := -1
	for i, eq := range arr {
		if eq == nil {
			if emptySlot == -1 {
				emptySlot = i
			}
			continue
		}
		if eq.KindID == candidate.KindID {
			return nil, -1, fmt.Errorf("已佩戴同类型【%s】，不能重复佩戴", candidate.Name)
		}
	}
	if emptySlot == -1 {
		return nil, -1, fmt.Errorf("魔魂佩戴栏已满，请先卸下已有魔魂")
	}

	removed, _ := p.removeMohunFromBag(instanceID)
	arr[emptySlot] = removed
	if tab == mohunTabPlayerIdx {
		p.RecalculateStats()
	}
	return removed, emptySlot, nil
}

// UnequipMohunSlot 将指定佩戴槽位的魔魂卸下放回魔魂背包
func (p *Player) UnequipMohunSlot(tab int, slot int) (*MohunOrb, error) {
	ms := p.EnsureMohun()
	if slot < 0 || slot >= MohunEquipSlotCount {
		return nil, fmt.Errorf("无效的魔魂槽位")
	}
	arr := ms.activeEquipArray(tab)
	orb := arr[slot]
	if orb == nil {
		return nil, fmt.Errorf("该魔魂槽位为空")
	}
	if p.MohunUsedBagSlots() >= p.MohunBagCapacity() {
		return nil, fmt.Errorf("魔魂背包已满，请先整理、卖出或扩容")
	}
	arr[slot] = nil
	ms.Bag = append(ms.Bag, orb)
	if tab == mohunTabPlayerIdx {
		p.RecalculateStats()
	}
	return orb, nil
}

// UpgradeMohun 直接扣除魔魂经验将目标魔魂升 1 级；魔魂经验不足时禁止升级且不作半级注入
func (p *Player) UpgradeMohun(tab int, equipped bool, slotOrID int64) (*MohunOrb, int32, error) {
	ms := p.EnsureMohun()
	var target *MohunOrb
	if equipped {
		slot := int(slotOrID)
		if slot < 0 || slot >= MohunEquipSlotCount {
			return nil, 0, fmt.Errorf("无效的魔魂佩戴槽位")
		}
		target = ms.activeEquipArray(tab)[slot]
	} else {
		for _, orb := range ms.Bag {
			if orb != nil && (orb.InstanceID == slotOrID || int32(orb.InstanceID) == int32(slotOrID)) {
				target = orb
				break
			}
		}
	}
	if target == nil {
		return nil, 0, fmt.Errorf("未找到目标魔魂")
	}
	if target.IsExpPill() {
		return target, 0, fmt.Errorf("魔魂经验丹无法升级，可直接卖出获得 %d 魔魂经验", MohunExpPillValue)
	}
	if target.Level >= MohunMaxLevel {
		return target, 0, fmt.Errorf("【%s】已达 %d 级满级", target.Name, MohunMaxLevel)
	}

	needExp := MohunExpRequiredForQuality(target.Quality, target.Level)
	if ms.ExpPool < needExp {
		return target, 0, fmt.Errorf("魔魂经验不足，升级到 %d 级需要 %d 魔魂经验（当前 %d）", target.Level+1, needExp, ms.ExpPool)
	}

	ms.ExpPool -= needExp
	target.Level++
	target.Exp = 0

	if equipped && tab == mohunTabPlayerIdx {
		p.RecalculateStats()
	}
	return target, needExp, nil
}

func settleSoldMohunOrb(ms *MohunSystem, orb *MohunOrb) (int32, int32) {
	exp := orb.MohunSellExp()
	frags := orb.MohunSellFragments()
	ms.ExpPool += exp
	ms.Fragments += frags
	return exp, frags
}

func sellAllLowQualityFromSlice(ms *MohunSystem, src []*MohunOrb) (kept []*MohunOrb, soldCount int, totalExp int32) {
	kept = make([]*MohunOrb, 0, len(src))
	for _, orb := range src {
		if orb == nil {
			continue
		}
		if orb.Quality <= config.QualityFine || orb.IsExpPill() {
			soldCount++
			totalExp += orb.MohunSellExp()
		} else {
			kept = append(kept, orb)
		}
	}
	ms.ExpPool += totalExp
	return kept, soldCount, totalExp
}

// SellMohunOrb 卖出背包中的指定魔魂珠，统一获得魔魂经验；仙品额外产出 20 魔魂精粹，精品额外产出 5 魔魂精粹，其余不产出精粹
func (p *Player) SellMohunOrb(instanceID int64) (*MohunOrb, int32, int32, error) {
	ms := p.EnsureMohun()
	orb, _ := p.removeMohunFromBag(instanceID)
	if orb == nil {
		return nil, 0, 0, fmt.Errorf("未在魔魂背包中找到该魔魂")
	}
	exp, frags := settleSoldMohunOrb(ms, orb)
	return orb, exp, frags, nil
}

// SellMohunFromHuntBag 卖出猎魔临时背包中的指定魔魂珠或经验丹，同步结算魔魂经验与精粹
func (p *Player) SellMohunFromHuntBag(instanceID int64) (*MohunOrb, int32, int32, error) {
	ms := p.EnsureMohun()
	orb, _ := p.removeMohunFromHuntBag(instanceID)
	if orb == nil {
		return nil, 0, 0, fmt.Errorf("未在猎魔临时背包中找到该魔魂")
	}
	exp, frags := settleSoldMohunOrb(ms, orb)
	return orb, exp, frags, nil
}

// SellAllLowQualityMohun 一键卖出主背包中所有凡品、良品、上品魔魂及魔魂经验丹，保留精品及以上魔魂
func (p *Player) SellAllLowQualityMohun() (int, int32) {
	ms := p.EnsureMohun()
	kept, soldCount, totalExp := sellAllLowQualityFromSlice(ms, ms.Bag)
	ms.Bag = kept
	return soldCount, totalExp
}

// SellAllLowQualityHuntBag 一键卖出猎魔临时背包中所有凡品、良品、上品魔魂及魔魂经验丹，保留精品及以上魔魂
func (p *Player) SellAllLowQualityHuntBag() (int, int32) {
	ms := p.EnsureMohun()
	kept, soldCount, totalExp := sellAllLowQualityFromSlice(ms, ms.HuntBag)
	ms.HuntBag = kept
	return soldCount, totalExp
}

// ExtractMohunFromHuntBag 将猎魔临时背包中的指定魔魂提取到魔魂主背包
func (p *Player) ExtractMohunFromHuntBag(instanceID int64) (*MohunOrb, error) {
	ms := p.EnsureMohun()
	if p.MohunUsedBagSlots() >= p.MohunBagCapacity() {
		return nil, fmt.Errorf("魔魂主背包空间不足（%d/%d），请先清理、卖出或扩容", p.MohunUsedBagSlots(), p.MohunBagCapacity())
	}
	orb, _ := p.removeMohunFromHuntBag(instanceID)
	if orb == nil {
		return nil, fmt.Errorf("未在猎魔临时背包中找到该魔魂")
	}
	ms.Bag = append(ms.Bag, orb)
	return orb, nil
}

// ExtractAllMohunFromHuntBag 按高品阶优先将猎魔临时背包中的魔魂尽可能多地提取到魔魂主背包
func (p *Player) ExtractAllMohunFromHuntBag() (extracted int, remaining int, err error) {
	ms := p.EnsureMohun()
	candidates := make([]int, 0, len(ms.HuntBag))
	for i, orb := range ms.HuntBag {
		if orb != nil {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 {
		return 0, 0, fmt.Errorf("猎魔临时背包为空，暂无可提取的魔魂")
	}
	free := p.MohunBagCapacity() - p.MohunUsedBagSlots()
	if free <= 0 {
		return 0, len(candidates), fmt.Errorf("魔魂主背包空间不足（%d/%d），请先清理、卖出或扩容", p.MohunUsedBagSlots(), p.MohunBagCapacity())
	}

	sort.Slice(candidates, func(i, j int) bool {
		a := ms.HuntBag[candidates[i]]
		b := ms.HuntBag[candidates[j]]
		if a.Quality != b.Quality {
			return a.Quality > b.Quality
		}
		if a.IsExpPill() != b.IsExpPill() {
			return !a.IsExpPill()
		}
		if a.Level != b.Level {
			return a.Level > b.Level
		}
		return candidates[i] < candidates[j]
	})

	limit := free
	if limit > len(candidates) {
		limit = len(candidates)
	}
	taken := make([]bool, len(ms.HuntBag))
	for i := 0; i < limit; i++ {
		origIdx := candidates[i]
		taken[origIdx] = true
		ms.Bag = append(ms.Bag, ms.HuntBag[origIdx])
	}

	remBag := make([]*MohunOrb, 0, len(ms.HuntBag)-limit)
	for i, orb := range ms.HuntBag {
		if orb != nil && !taken[i] {
			remBag = append(remBag, orb)
		}
	}
	ms.HuntBag = remBag
	return limit, len(ms.HuntBag), nil
}

// SortMohunBag 整理魔魂背包，按品质由高到低、等级由高到低排序
func (p *Player) SortMohunBag() {
	ms := p.EnsureMohun()
	compacted := make([]*MohunOrb, 0, len(ms.Bag))
	for _, orb := range ms.Bag {
		if orb != nil {
			compacted = append(compacted, orb)
		}
	}
	sort.Slice(compacted, func(i, j int) bool {
		if compacted[i].Quality != compacted[j].Quality {
			return compacted[i].Quality > compacted[j].Quality
		}
		if compacted[i].Level != compacted[j].Level {
			return compacted[i].Level > compacted[j].Level
		}
		if compacted[i].KindID != compacted[j].KindID {
			return compacted[i].KindID < compacted[j].KindID
		}
		return compacted[i].InstanceID < compacted[j].InstanceID
	})
	ms.Bag = compacted
}

// MohunRollFragmentCount 按递减概率返回单次猎魔获得的魔魂碎片数量（1 至 5 个）
func MohunRollFragmentCount(roll int) int32 {
	v := ((roll % 100) + 100) % 100
	switch {
	case v < 40:
		return 1
	case v < 68:
		return 2
	case v < 85:
		return 3
	case v < 95:
		return 4
	default:
		return 5
	}
}

// HuntMohunTierWithPayment 按指定档位（0..3 对应 5/10/20/30 通宝）执行单次猎魔；allowCrystal 为 true 时允许在通宝不足时用仙晶抵扣
func (p *Player) HuntMohunTierWithPayment(tier int, roll int, fragRoll int, allowCrystal bool) (orb *MohunOrb, frags int32, tbCost int32, crystalCost int32, err error) {
	if p == nil || tier < 0 || tier >= len(MohunHuntTierCosts) {
		return nil, 0, 0, 0, fmt.Errorf("无效的猎魔档位")
	}
	ms := p.EnsureMohun()
	if p.MohunHuntBagUsedSlots() >= MohunHuntBagCapacity {
		return nil, 0, 0, 0, fmt.Errorf("猎魔临时背包已满（%d格），请先提取到主背包或全部卖出", MohunHuntBagCapacity)
	}
	cost := MohunHuntTierCosts[tier]
	tb := p.GetTongBao()
	if tb >= cost {
		p.DeductTongBao(cost)
		tbCost = cost
	} else if !allowCrystal {
		return nil, 0, 0, 0, fmt.Errorf("通宝不足，本次猎魔需要 %d 通宝（当前 %d）", cost, tb)
	} else {
		needCrystals := cost - tb
		if p.GetCrystals() < needCrystals {
			return nil, 0, 0, 0, fmt.Errorf("仙晶不足，本次猎魔需要 %d 仙晶（当前 %d）", needCrystals, p.GetCrystals())
		}
		if tb > 0 {
			p.DeductTongBao(tb)
			tbCost = tb
		}
		p.DeductCrystals(needCrystals)
		crystalCost = needCrystals
	}

	v := ((roll % MohunHuntRollBase) + MohunHuntRollBase) % MohunHuntRollBase
	var dropType string
	var orbQuality int8

	switch tier {
	case 0:
		switch {
		case v < 450:
			dropType, orbQuality = "orb", config.QualityCommon
		case v < 720:
			dropType, orbQuality = "orb", config.QualityGood
		case v < 880:
			dropType, orbQuality = "orb", config.QualityFine
		case v < 940:
			dropType = "pill"
		default:
			dropType = "frag"
		}
	case 1:
		switch {
		case v < 80:
			dropType, orbQuality = "orb", config.QualityCommon
		case v < 500:
			dropType, orbQuality = "orb", config.QualityGood
		case v < 790:
			dropType, orbQuality = "orb", config.QualityFine
		case v < 870:
			dropType = "pill"
		case v < 950:
			dropType = "frag"
		default:
			dropType, orbQuality = "orb", config.QualityExquisite
		}
	case 2:
		switch {
		case v < 200:
			dropType, orbQuality = "orb", config.QualityGood
		case v < 725:
			dropType, orbQuality = "orb", config.QualityFine
		case v < 825:
			dropType = "pill"
		case v < 925:
			dropType = "frag"
		case v < 995:
			dropType, orbQuality = "orb", config.QualityExquisite
		default:
			dropType, orbQuality = "orb", config.QualityImmortal
		}
	default:
		switch {
		case v < 100:
			dropType, orbQuality = "orb", config.QualityGood
		case v < 690:
			dropType, orbQuality = "orb", config.QualityFine
		case v < 790:
			dropType = "pill"
		case v < 890:
			dropType = "frag"
		case v < 990:
			dropType, orbQuality = "orb", config.QualityExquisite
		default:
			dropType, orbQuality = "orb", config.QualityImmortal
		}
	}

	switch dropType {
	case "pill":
		pill := NewMohunExpPill()
		ms.HuntBag = append(ms.HuntBag, pill)
		return pill, 0, tbCost, crystalCost, nil
	case "frag":
		addFrags := MohunRollFragmentCount(fragRoll)
		ms.Fragments += addFrags
		return nil, addFrags, tbCost, crystalCost, nil
	default:
		kind := MohunKinds[(v+int(ms.ExpPool)+len(ms.HuntBag)+len(ms.Bag))%len(MohunKinds)]
		newOrb := NewMohunOrb(kind.KindID, orbQuality)
		ms.HuntBag = append(ms.HuntBag, newOrb)
		return newOrb, 0, tbCost, crystalCost, nil
	}
}

// HuntMohunTierWithRoll 按指定档位与确定性骰子执行单次猎魔（默认允许通宝不足时用仙晶抵扣）
func (p *Player) HuntMohunTierWithRoll(tier int, roll int, fragRoll int) (*MohunOrb, int32, int32, error) {
	orb, frags, tbCost, crystalCost, err := p.HuntMohunTierWithPayment(tier, roll, fragRoll, true)
	return orb, frags, tbCost + crystalCost, err
}

// HuntMohunTier 按指定猎魔档位执行随机单次猎魔
func (p *Player) HuntMohunTier(tier int) (*MohunOrb, int32, int32, error) {
	return p.HuntMohunTierWithRoll(tier, rand.Intn(MohunHuntRollBase), rand.Intn(100))
}

// MohunHuntBatchResult 记录连续多次猎魔的汇总产出、通宝/仙晶分项消耗与提前中断原因
type MohunHuntBatchResult struct {
	RollsDone   int
	TongBaoCost int32
	CrystalCost int32
	TotalCost   int32
	Orbs        []*MohunOrb
	PillCount   int
	TotalFrags  int32
	StoppedNote string
}

// HuntMohunTierBatchWithPayment 按指定档位与确定性骰子序列执行多次猎魔，支持控制是否允许仙晶抵扣
func (p *Player) HuntMohunTierBatchWithPayment(tier int, rolls [][2]int, allowCrystal bool) (*MohunHuntBatchResult, error) {
	if len(rolls) == 0 {
		return nil, fmt.Errorf("无效的猎魔次数")
	}
	res := &MohunHuntBatchResult{}
	for i, pair := range rolls {
		orb, frags, tbCost, crystalCost, err := p.HuntMohunTierWithPayment(tier, pair[0], pair[1], allowCrystal)
		if err != nil {
			if i == 0 {
				return nil, err
			}
			res.StoppedNote = err.Error()
			break
		}
		res.RollsDone++
		res.TongBaoCost += tbCost
		res.CrystalCost += crystalCost
		res.TotalCost += tbCost + crystalCost
		res.TotalFrags += frags
		if orb != nil {
			if orb.IsExpPill() {
				res.PillCount++
			} else {
				res.Orbs = append(res.Orbs, orb)
			}
		}
	}
	return res, nil
}

// HuntMohunTierBatchWithRolls 按指定档位与确定性骰子序列顺序执行多次猎魔（允许仙晶抵扣）
func (p *Player) HuntMohunTierBatchWithRolls(tier int, rolls [][2]int) (*MohunHuntBatchResult, error) {
	return p.HuntMohunTierBatchWithPayment(tier, rolls, true)
}

// HuntMohunTierBatchPayment 按指定档位连续执行 count 次随机猎魔，并控制是否允许仙晶抵扣
func (p *Player) HuntMohunTierBatchPayment(tier int, count int, allowCrystal bool) (*MohunHuntBatchResult, error) {
	if count <= 0 {
		return nil, fmt.Errorf("无效的猎魔次数")
	}
	rolls := make([][2]int, count)
	for i := range rolls {
		rolls[i] = [2]int{rand.Intn(MohunHuntRollBase), rand.Intn(100)}
	}
	return p.HuntMohunTierBatchWithPayment(tier, rolls, allowCrystal)
}

// HuntMohunTierBatch 按指定档位连续执行 count 次随机猎魔（允许仙晶抵扣）
func (p *Player) HuntMohunTierBatch(tier int, count int) (*MohunHuntBatchResult, error) {
	return p.HuntMohunTierBatchPayment(tier, count, true)
}

// ExchangeMohunFromFragments 消耗魔魂精粹买入精品（200）或仙品（400）魔魂，其他品质不支持买入
func (p *Player) ExchangeMohunFromFragments(quality int8, kindIdx int) (*MohunOrb, int32, error) {
	ms := p.EnsureMohun()
	var cost int32
	switch quality {
	case config.QualityImmortal:
		cost = MohunExCostImmortal
	case config.QualityExquisite:
		cost = MohunExCostExquisite
	default:
		return nil, 0, fmt.Errorf("仅支持使用魔魂精粹买入精品或仙品魔魂")
	}
	if ms.Fragments < cost {
		return nil, 0, fmt.Errorf("魔魂精粹不足，买入【%s魔魂】需要 %d 魔魂精粹（当前 %d）", config.QualityTierName(quality), cost, ms.Fragments)
	}
	newStacks := mohunFragmentStackCount(ms.Fragments - cost)
	afterUsed := newStacks + len(ms.Bag) + 1
	if afterUsed > p.MohunBagCapacity() {
		return nil, 0, fmt.Errorf("魔魂背包空间不足，请先清理空位")
	}
	ms.Fragments -= cost
	idx := kindIdx % len(MohunKinds)
	if idx < 0 {
		idx = -idx
	}
	orb := NewMohunOrb(MohunKinds[idx].KindID, quality)
	ms.Bag = append(ms.Bag, orb)
	return orb, cost, nil
}

// BuildMohunMainUI 构建【魔魂】主界面（Form 360）二进制布局，严格对齐截图中的双页签、左角色右6格、下方背包格子与五枚操作按钮
func BuildMohunMainUI(bagRows int, activeTab int) []byte {
	if bagRows < 1 {
		bagRows = 1
	}
	if bagRows > 3 {
		bagRows = 3
	}

	body := new(bytes.Buffer)
	var widgetCount byte

	writeUILabel(body, MohunTabPlayer, uiNoNeighbor, mohunRel(MohunTabPet), uiNoNeighbor, mohunRel(MohunEquipTable), 26, 26, 78, 22, uiFlagButton, "人物")
	widgetCount++
	writeUILabel(body, MohunTabPet, mohunRel(MohunTabPlayer), uiNoNeighbor, uiNoNeighbor, mohunRel(MohunEquipTable), 136, 26, 78, 22, uiFlagButton, "宠物")
	widgetCount++

	writeUILabel(body, MohunAvatarWidget, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 28, 52, 64, 58, uiFlagVisible, "")
	widgetCount++

	equipCols := []int16{22, 22, 22}
	equipRows := []int8{22, 22}
	writeUITable(body, MohunEquipTable, mohunRel(MohunTabPlayer), mohunRel(MohunBagTable), mohunRel(MohunTabPet), mohunRel(MohunBagTable), 140, 58, 66, 44, equipCols, equipRows, uiFlagButton)
	widgetCount++

	bagCols := make([]int16, MohunBagCols)
	for i := range bagCols {
		bagCols[i] = 24
	}
	bagRowHeights := make([]int8, bagRows)
	for i := range bagRowHeights {
		bagRowHeights[i] = 22
	}
	bagHeight := int16(bagRows * 22)
	btnStartY := int16(128) + bagHeight

	writeUITable(body, MohunBagTable, mohunRel(MohunEquipTable), mohunRel(MohunBtnExpand), mohunRel(MohunEquipTable), mohunRel(MohunBtnExpand), 24, 118, 192, bagHeight, bagCols, bagRowHeights, uiFlagButton)
	widgetCount++

	writeUILabel(body, MohunBtnExpand, uiNoNeighbor, mohunRel(MohunBtnSellAll), mohunRel(MohunBagTable), mohunRel(MohunBtnExchange), 26, btnStartY, 84, 24, uiFlagButton, "背包扩容")
	widgetCount++
	writeUILabel(body, MohunBtnSellAll, mohunRel(MohunBtnExpand), uiNoNeighbor, mohunRel(MohunBagTable), mohunRel(MohunBtnHunt), 130, btnStartY, 84, 24, uiFlagButton, "全部卖出")
	widgetCount++
	writeUILabel(body, MohunBtnExchange, uiNoNeighbor, mohunRel(MohunBtnHunt), mohunRel(MohunBtnExpand), mohunRel(MohunBtnSort), 26, btnStartY+28, 84, 24, uiFlagButton, "碎片兑换")
	widgetCount++
	writeUILabel(body, MohunBtnHunt, mohunRel(MohunBtnExchange), uiNoNeighbor, mohunRel(MohunBtnSellAll), mohunRel(MohunBtnSort), 130, btnStartY+28, 84, 24, uiFlagButton, "猎魔")
	widgetCount++
	writeUILabel(body, MohunBtnSort, uiNoNeighbor, mohunRel(MohunBtnHunt), mohunRel(MohunBtnExchange), uiNoNeighbor, 26, btnStartY+56, 84, 24, uiFlagButton, "整理")
	widgetCount++

	writeUILabel(body, MohunSoftLeft, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++
	writeUILabel(body, MohunSoftRight, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 195, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	focus := mohunRel(MohunTabPlayer)
	if activeTab == mohunTabPetIdx {
		focus = mohunRel(MohunTabPet)
	}
	writeUIFormHeader(out, MohunFormBase, 1, SkillFormWidth, SkillFormHeight, focus, mohunRel(MohunSoftLeft), mohunRel(MohunSoftRight), SkillThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// BuildMohunSubPageUI 构建【猎魔】、【碎片兑换】或【魔魂详情】子页面（Form 360）二进制布局
func BuildMohunSubPageUI(bodyText string, btnAText, btnBText string) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	bodyH := int16(188)
	hasA := btnAText != ""
	hasB := btnBText != ""
	if !hasA && !hasB {
		bodyH = 218
	}

	writeUIRichText(body, MohunSubBody, 16, 28, 208, bodyH, uiFlagVisible, bodyText)
	widgetCount++

	focus := mohunRel(MohunSubBtnBack)
	if hasA && hasB {
		writeUILabel(body, MohunSubBtnA, uiNoNeighbor, mohunRel(MohunSubBtnB), uiNoNeighbor, mohunRel(MohunSubBtnBack), 24, 224, 90, 24, uiFlagButton, btnAText)
		widgetCount++
		writeUILabel(body, MohunSubBtnB, mohunRel(MohunSubBtnA), uiNoNeighbor, uiNoNeighbor, mohunRel(MohunSubBtnBack), 126, 224, 90, 24, uiFlagButton, btnBText)
		widgetCount++
		writeUILabel(body, MohunSubBtnBack, uiNoNeighbor, uiNoNeighbor, mohunRel(MohunSubBtnA), uiNoNeighbor, 75, 254, 90, 24, uiFlagButton, "返回魔魂")
		widgetCount++
		focus = mohunRel(MohunSubBtnA)
	} else if hasA {
		writeUILabel(body, MohunSubBtnA, uiNoNeighbor, mohunRel(MohunSubBtnBack), uiNoNeighbor, uiNoNeighbor, 24, 242, 90, 24, uiFlagButton, btnAText)
		widgetCount++
		writeUILabel(body, MohunSubBtnBack, mohunRel(MohunSubBtnA), uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 126, 242, 90, 24, uiFlagButton, "返回魔魂")
		widgetCount++
		focus = mohunRel(MohunSubBtnA)
	} else {
		writeUILabel(body, MohunSubBtnBack, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 75, 254, 90, 24, uiFlagButton, "返回魔魂")
		widgetCount++
	}

	writeUILabel(body, MohunSoftLeft, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++
	writeUILabel(body, MohunSoftRight, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 195, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	writeUIFormHeader(out, MohunFormBase, 1, SkillFormWidth, SkillFormHeight, focus, mohunRel(MohunSoftLeft), mohunRel(MohunSoftRight), SkillThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

func writeUIIconButton(buf *bytes.Buffer, id int32, left, right, up, down int8, x, y, w, h int16, flags byte, resID int32, frame byte) {
	writeI32(buf, id)
	_ = buf.WriteByte(uiWidgetLabel)
	writeUIGeometry(buf, left, right, up, down, x, y, w, h, 0, -1, -1, flags)
	writeJavaUTF(buf, "")
	writeI32(buf, resID)
	_ = buf.WriteByte(frame)
	_ = buf.WriteByte(0)
	_ = buf.WriteByte(0)
}

// BuildMohunHuntUI 构建新版【猎魔】界面（Form 360）：顶部四档通宝猎手、6x8 48格临时背包与底部猎魔/提取操作按钮
func BuildMohunHuntUI() []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	npcIDs := [4]int32{MohunHuntNpc1, MohunHuntNpc2, MohunHuntNpc3, MohunHuntNpc4}
	npcXs := [4]int16{23, 75, 127, 179}
	for i := 0; i < 4; i++ {
		leftNB := uiNoNeighbor
		if i > 0 {
			leftNB = mohunRel(npcIDs[i-1])
		}
		rightNB := uiNoNeighbor
		if i < 3 {
			rightNB = mohunRel(npcIDs[i+1])
		}
		writeUIIconButton(body, npcIDs[i], leftNB, rightNB, uiNoNeighbor, mohunRel(MohunHuntTable), npcXs[i], 22, 34, 34, uiFlagButton, MohunHuntPortraitIDs[i], 0)
		widgetCount++
	}

	costIDs := [4]int32{MohunHuntCost1, MohunHuntCost2, MohunHuntCost3, MohunHuntCost4}
	costXs := [4]int16{15, 67, 119, 171}
	for i := 0; i < 4; i++ {
		writeUILabel(body, costIDs[i], uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, costXs[i], 58, 50, 15, uiFlagVisible, fmt.Sprintf("%d通宝", MohunHuntTierCosts[i]))
		widgetCount++
	}

	bagCols := make([]int16, MohunBagCols)
	for i := range bagCols {
		bagCols[i] = 24
	}
	bagRowHeights := make([]int8, MohunHuntBagRows)
	for i := range bagRowHeights {
		bagRowHeights[i] = 22
	}
	bagHeight := int16(MohunHuntBagRows * 22)

	writeUITable(body, MohunHuntTable, uiNoNeighbor, uiNoNeighbor, mohunRel(MohunHuntNpc1), mohunRel(MohunHuntBtnOnce), 24, 76, 192, bagHeight, bagCols, bagRowHeights, uiFlagButton)
	widgetCount++

	writeUILabel(body, MohunHuntBtnOnce, uiNoNeighbor, mohunRel(MohunHuntBtnTen), mohunRel(MohunHuntTable), mohunRel(MohunHuntBtnExtract), 18, 222, 96, 24, uiFlagButton, "猎魔一次")
	widgetCount++
	writeUILabel(body, MohunHuntBtnTen, mohunRel(MohunHuntBtnOnce), uiNoNeighbor, mohunRel(MohunHuntTable), mohunRel(MohunHuntBtnSellAll), 126, 222, 96, 24, uiFlagButton, "猎魔10次")
	widgetCount++
	writeUILabel(body, MohunHuntBtnExtract, uiNoNeighbor, mohunRel(MohunHuntBtnSellAll), mohunRel(MohunHuntBtnOnce), uiNoNeighbor, 18, 254, 96, 24, uiFlagButton, "提取到主背包")
	widgetCount++
	writeUILabel(body, MohunHuntBtnSellAll, mohunRel(MohunHuntBtnExtract), uiNoNeighbor, mohunRel(MohunHuntBtnTen), uiNoNeighbor, 126, 254, 96, 24, uiFlagButton, "全部卖出")
	widgetCount++

	writeUILabel(body, MohunSoftLeft, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++
	writeUILabel(body, MohunSoftRight, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 195, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	writeUIFormHeader(out, MohunFormBase, 1, SkillFormWidth, SkillFormHeight, mohunRel(MohunHuntNpc1), mohunRel(MohunSoftLeft), mohunRel(MohunSoftRight), SkillThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

func mohunHuntFlagsPacket() *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(MohunFormID)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)

	// 仅移除四档仙晶价格标签外框，保留居中与四位猎魔师头像可聚焦边框
	pkt.AddByte(4)
	for _, cid := range []int32{MohunHuntCost1, MohunHuntCost2, MohunHuntCost3, MohunHuntCost4} {
		pkt.AddInt(cid)
		pkt.AddInt(skillPlainTextFlag)
		pkt.AddInt(1)
	}

	pkt.AddByte(0)
	pkt.AddByte(0)
	return pkt
}

func mohunMainFlagsPacket(activeTab int) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(MohunFormID)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)

	// 人物头像控件取消外框，同时保留“人物”与“宠物”页签按钮默认的居中对齐标记
	pkt.AddByte(1)
	pkt.AddInt(MohunAvatarWidget)
	pkt.AddInt(skillPlainTextFlag)
	pkt.AddInt(1)

	pkt.AddByte(0)
	pkt.AddByte(0)
	return pkt
}

func (s *GameSession) sendMohunNotice(msg string) {
	s.SendSystemNotice(msg)
	s.SendFloatingNotice(msg)
}

func (s *GameSession) sendMohunText(widgetID int32, text string) {
	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	pkt.AddInt(widgetID)
	pkt.AddShort(1)
	pkt.AddString(text)
	_ = s.SendPacket(pkt)
}

func formatMohunCellSpec(protoID int32, badge int32, tag int, token int64) string {
	return fmt.Sprintf("#%d@%d@%d@%d", uint32(protoID), badge, tag, token)
}

func formatMohunOrbBagCell(orb *MohunOrb) string {
	badge := int32(orb.Level)
	if orb.IsExpPill() {
		badge = 0
	}
	return formatMohunCellSpec(orb.ProtoID(), badge, 0, orb.InstanceID)
}

// buildMohunBagCells 按碎片（每格最高 99 叠堆）在前、魔魂珠在后、空位填 "&" 的顺序构建魔魂背包网格内容
func (s *GameSession) buildMohunBagCells() (cells []string, orbs []*MohunOrb, fragCellCount int) {
	ms := s.player.EnsureMohun()
	totalCap := s.player.MohunBagCapacity()
	cells = make([]string, totalCap)
	orbs = make([]*MohunOrb, totalCap)

	idx := 0
	rem := ms.Fragments
	for rem > 0 && idx < totalCap {
		stk := rem
		if stk > MohunFragMaxStack {
			stk = MohunFragMaxStack
		}
		rem -= stk
		cells[idx] = formatMohunCellSpec(MohunFragmentProtoID, stk, 0, int64(-(idx + 1)))
		idx++
		fragCellCount++
	}

	for _, orb := range ms.Bag {
		if orb == nil || idx >= totalCap {
			continue
		}
		orbs[idx] = orb
		cells[idx] = formatMohunOrbBagCell(orb)
		idx++
	}

	for idx < totalCap {
		cells[idx] = "&"
		idx++
	}
	return cells, orbs, fragCellCount
}

// buildMohunHuntBagCells 构建猎魔临时背包 40 格内容列表与对应的实例映射
func (s *GameSession) buildMohunHuntBagCells() (cells []string, orbs []*MohunOrb) {
	ms := s.player.EnsureMohun()
	cells = make([]string, MohunHuntBagCapacity)
	orbs = make([]*MohunOrb, MohunHuntBagCapacity)

	idx := 0
	for _, orb := range ms.HuntBag {
		if orb == nil || idx >= MohunHuntBagCapacity {
			continue
		}
		orbs[idx] = orb
		cells[idx] = formatMohunOrbBagCell(orb)
		idx++
	}
	for idx < MohunHuntBagCapacity {
		cells[idx] = "&"
		idx++
	}
	return cells, orbs
}

// OpenMohunPanel 打开【魔魂】主界面（Form 360），默认进入人物页签
func (s *GameSession) OpenMohunPanel() bool {
	return s.OpenMohunPanelOnTab(mohunTabPlayerIdx)
}

// OpenMohunPanelOnTab 按指定页签（0人物、1宠物）打开【魔魂】主界面（Form 360）
func (s *GameSession) OpenMohunPanelOnTab(tab int) bool {
	if s == nil || s.player == nil {
		return false
	}
	if tab != mohunTabPetIdx {
		tab = mohunTabPlayerIdx
	}

	s.skillPageOpen = false
	s.skillDetailOpen = false
	s.forgePageOpen = false
	s.forgeDetailOpen = false
	s.wuhunPageOpen = false
	s.wuhunSubView = wuhunSubViewMain
	s.advancedPageOpen = false
	s.mohunPageOpen = true
	s.mohunTab = tab
	s.mohunSubView = mohunSubViewMain
	s.mohunPendingHuntConfirm = false

	ms := s.player.EnsureMohun()
	bagRows := 1 + int(ms.ExpandCount)

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(MohunFormID)
	_ = s.SendPacket(closeOld)

	uiBytes := BuildMohunMainUI(bagRows, s.mohunTab)
	zipBytes := ZipStoredBytes("360.ui", uiBytes)

	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(MohunFormID)
	openPkt.AddByte(1)
	openPkt.AddString(mohunPopupMenuSpec)
	_ = s.SendPacket(openPkt)

	_ = s.SendPacket(mohunMainFlagsPacket(s.mohunTab))
	s.refreshMohunMainInPlace()
	return true
}

func (s *GameSession) refreshMohunMainInPlace() {
	if s.player == nil {
		return
	}
	ms := s.player.EnsureMohun()
	s.sendMohunText(MohunFormBase, "魔魂_@操作_@返回")

	if s.mohunTab == mohunTabPetIdx {
		s.sendMohunText(MohunTabPlayer, "0人物")
		s.sendMohunText(MohunTabPet, "6宠物")
		s.sendMohunText(MohunAvatarWidget, "9宠物魔魂")
	} else {
		s.sendMohunText(MohunTabPlayer, "6人物")
		s.sendMohunText(MohunTabPet, "0宠物")
		s.sendMohunText(MohunAvatarWidget, "^0@0@0@1")
	}

	equipArr := ms.activeEquipArray(s.mohunTab)
	equipCells := make([]string, MohunEquipSlotCount)
	for i := 0; i < MohunEquipSlotCount; i++ {
		orb := equipArr[i]
		if orb == nil {
			equipCells[i] = "&"
			continue
		}
		equipCells[i] = formatMohunCellSpec(orb.ProtoID(), int32(orb.Level), 0, orb.InstanceID)
	}
	s.sendMohunText(MohunEquipTable, strings.Join(equipCells, "_@"))

	bagCells, _, _ := s.buildMohunBagCells()
	s.sendMohunText(MohunBagTable, strings.Join(bagCells, "_@"))
}

func (s *GameSession) refreshMohunHuntInPlace() {
	if s.player == nil {
		return
	}
	tier := s.mohunHuntTier
	if tier < 0 || tier >= len(MohunHuntTierCosts) {
		tier = 0
		s.mohunHuntTier = 0
	}
	s.sendMohunText(MohunFormBase, "猎魔_@操作_@返回")

	costIDs := [4]int32{MohunHuntCost1, MohunHuntCost2, MohunHuntCost3, MohunHuntCost4}
	for i, cid := range costIDs {
		if i == tier {
			s.sendMohunText(cid, fmt.Sprintf("5[%d通宝]", MohunHuntTierCosts[i]))
		} else {
			s.sendMohunText(cid, fmt.Sprintf("0%d通宝", MohunHuntTierCosts[i]))
		}
	}

	huntCells, _ := s.buildMohunHuntBagCells()
	s.sendMohunText(MohunHuntTable, strings.Join(huntCells, "_@"))
}

func (s *GameSession) refreshActiveMohunView() {
	if s.mohunSubView == mohunSubViewHunt {
		s.refreshMohunHuntInPlace()
		return
	}
	s.refreshMohunMainInPlace()
}

// OpenMohunHuntPage 打开【猎魔】子界面（Form 360），对应菜单点击 361000 或【猎魔】按钮
func (s *GameSession) OpenMohunHuntPage() bool {
	if s == nil || s.player == nil {
		return false
	}
	s.skillPageOpen = false
	s.skillDetailOpen = false
	s.forgePageOpen = false
	s.forgeDetailOpen = false
	s.wuhunPageOpen = false
	s.advancedPageOpen = false
	s.mohunPageOpen = true
	s.mohunSubView = mohunSubViewHunt
	s.mohunSelectedInHunt = false
	s.mohunPendingHuntConfirm = false
	if s.mohunHuntTier < 0 || s.mohunHuntTier >= len(MohunHuntTierCosts) {
		s.mohunHuntTier = 0
	}

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(MohunFormID)
	_ = s.SendPacket(closeOld)

	zipBytes := ZipStoredBytes("360.ui", BuildMohunHuntUI())
	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(MohunFormID)
	openPkt.AddByte(1)
	openPkt.AddString(mohunHuntPopupMenuSpec)
	_ = s.SendPacket(openPkt)

	_ = s.SendPacket(mohunHuntFlagsPacket())
	s.refreshMohunHuntInPlace()
	return true
}

func (s *GameSession) openMohunExchangePage() {
	if s.player == nil {
		return
	}
	s.mohunPageOpen = true
	s.mohunSubView = mohunSubViewExchange
	ms := s.player.EnsureMohun()

	bodyText := strings.Join([]string{
		"*9【魔魂精粹兑换】",
		fmt.Sprintf("*0持有魔魂精粹：*6%d", ms.Fragments),
		fmt.Sprintf("*0魔魂背包空间：*3%d/%d 格", s.player.MohunUsedBagSlots(), s.player.MohunBagCapacity()),
		fmt.Sprintf("*7【精品魔魂】*0消耗 %d 魔魂精粹买入", MohunExCostExquisite),
		fmt.Sprintf("*5【仙品魔魂】*0消耗 %d 魔魂精粹买入", MohunExCostImmortal),
		"*0仅精品与仙品魔魂支持买入",
	}, "_")

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(MohunFormID)
	_ = s.SendPacket(closeOld)

	zipBytes := ZipStoredBytes("360.ui", BuildMohunSubPageUI(bodyText, "买入精品", "买入仙品"))
	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(MohunFormID)
	openPkt.AddByte(0)
	_ = s.SendPacket(openPkt)

	s.sendMohunText(MohunFormBase, "碎片兑换_@_@返回")
}

// FormatMohunStatDesc 格式化输出单颗魔魂在当前品阶与等级下的属性描述文本
func FormatMohunStatDesc(orb *MohunOrb) string {
	if orb == nil {
		return "无"
	}
	kind, ok := FindMohunKind(orb.KindID)
	if !ok {
		return "无"
	}
	val := orb.StatValue()
	if kind.IsPercent {
		if val%100 == 0 {
			return fmt.Sprintf("%s +%d%%", kind.StatName, val/100)
		}
		if val%10 == 0 {
			return fmt.Sprintf("%s +%.1f%%", kind.StatName, float64(val)/100.0)
		}
		return fmt.Sprintf("%s +%.2f%%", kind.StatName, float64(val)/100.0)
	}
	return fmt.Sprintf("%s +%d", kind.StatName, val)
}

func (s *GameSession) openMohunDetailPage(orb *MohunOrb, equipped bool, slotIdx int) {
	s.openMohunDetailPageFrom(orb, equipped, slotIdx, false)
}

func (s *GameSession) openMohunDetailPageFrom(orb *MohunOrb, equipped bool, slotIdx int, fromHunt bool) {
	if s.player == nil || orb == nil {
		return
	}
	s.mohunPageOpen = true
	s.mohunSubView = mohunSubViewDetail
	s.mohunSelectedID = orb.InstanceID
	s.mohunSelectedEquipped = equipped
	s.mohunSelectedInHunt = fromHunt
	s.mohunSelectedSlot = slotIdx

	qTag := config.QualityColorTag(orb.Quality)
	qName := config.QualityTierName(orb.Quality)
	ms := s.player.EnsureMohun()

	if orb.IsExpPill() {
		lines := []string{
			fmt.Sprintf("*9名称：%s%s（%s）", qTag, orb.Name, qName),
			fmt.Sprintf("*9用途：*3卖出可获得 %d 魔魂经验", MohunExpPillValue),
			fmt.Sprintf("*9持有魔魂经验：*3%d", ms.ExpPool),
			fmt.Sprintf("*9卖出可得：*6%d 魔魂经验", orb.MohunSellExp()),
		}
		btnA, btnB := "", ""
		if fromHunt {
			lines = append(lines, "*9当前状态：*0临时背包存放中")
			btnA = "提取到主背包"
			btnB = "卖出经验丹"
		}
		bodyText := strings.Join(lines, "_")
		closeOld := protocol.NewPacket(protocol.OpUIForm)
		closeOld.AddShort(5)
		closeOld.AddInt(MohunFormID)
		_ = s.SendPacket(closeOld)

		zipBytes := ZipStoredBytes("360.ui", BuildMohunSubPageUI(bodyText, btnA, btnB))
		assetPkt := protocol.NewPacket(protocol.OpMapAssets)
		assetPkt.AddByte(44)
		assetPkt.AddByte(0)
		assetPkt.AddBytes(zipBytes)
		_ = s.SendPacket(assetPkt)

		openPkt := protocol.NewPacket(protocol.OpUIForm)
		openPkt.AddShort(1)
		openPkt.AddInt(MohunFormID)
		openPkt.AddByte(0)
		_ = s.SendPacket(openPkt)

		s.sendMohunText(MohunFormBase, "魔魂属性_@_@返回")
		return
	}

	needExp := MohunExpRequiredForQuality(orb.Quality, orb.Level)
	expLine := fmt.Sprintf("*9升级所需：*6%d 魔魂经验", needExp)
	if orb.Level >= MohunMaxLevel {
		expLine = "*9升级所需：*5已满级"
	}
	statusText := "背包存放中"
	btnA := "装备魔魂"
	btnB := "升级魔魂"
	if fromHunt {
		statusText = "临时背包存放中"
		btnA = "提取到主背包"
		btnB = "卖出魔魂"
	} else if equipped {
		statusText = fmt.Sprintf("已佩戴（槽位 %d）", slotIdx+1)
		btnA = "卸下魔魂"
	}

	sellFrag := orb.MohunSellFragments()
	sellRewardLine := fmt.Sprintf("*9卖出可得：*6%d 魔魂经验", orb.MohunSellExp())
	if sellFrag > 0 {
		sellRewardLine = fmt.Sprintf("*9卖出可得：*6%d 魔魂经验、%d 魔魂精粹", orb.MohunSellExp(), sellFrag)
	}
	bodyText := strings.Join([]string{
		fmt.Sprintf("*9魔魂名称：%s%s（%s）", qTag, orb.Name, qName),
		fmt.Sprintf("*9当前等级：*6%d/%d 级", orb.Level, MohunMaxLevel),
		fmt.Sprintf("*9属性加成：*3%s", FormatMohunStatDesc(orb)),
		expLine,
		fmt.Sprintf("*9持有魔魂经验：*3%d", ms.ExpPool),
		sellRewardLine,
		fmt.Sprintf("*9当前状态：*0%s", statusText),
	}, "_")

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(MohunFormID)
	_ = s.SendPacket(closeOld)

	zipBytes := ZipStoredBytes("360.ui", BuildMohunSubPageUI(bodyText, btnA, btnB))
	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(MohunFormID)
	openPkt.AddByte(0)
	_ = s.SendPacket(openPkt)

	s.sendMohunText(MohunFormBase, "魔魂属性_@_@返回")
}

func (s *GameSession) closeMohunPanel() {
	s.mohunPageOpen = false
	s.mohunSubView = mohunSubViewMain
	s.mohunSelectedInHunt = false
	s.mohunPendingHuntConfirm = false
	closePkt := protocol.NewPacket(protocol.OpUIForm)
	closePkt.AddShort(5)
	closePkt.AddInt(MohunFormID)
	_ = s.SendPacket(closePkt)
}

func (s *GameSession) resolveClickedMohunCell(pkt *protocol.Packet, tableID int32, extra int32) (cellIdx int, actionCode int32) {
	cellIdx = -1
	if len(pkt.Elements) >= 9 {
		if cVal, ok := pkt.GetInteger(8); ok {
			cellIdx = int(cVal)
		}
	}
	if len(pkt.Elements) >= 7 {
		if aVal, ok := pkt.GetInteger(6); ok {
			actionCode = int32(aVal)
		}
	}
	if cellIdx < 0 && len(pkt.Elements) >= 4 {
		if tokVal, ok := pkt.GetInteger(3); ok {
			if tableID == MohunBagTable {
				_, orbs, fragCount := s.buildMohunBagCells()
				if tokVal < 0 {
					idx := int(-tokVal) - 1
					if idx >= 0 && idx < fragCount {
						cellIdx = idx
					}
				} else if tokVal > 0 {
					for i, o := range orbs {
						if o != nil && (o.InstanceID == tokVal || int32(o.InstanceID) == int32(tokVal)) {
							cellIdx = i
							break
						}
					}
				}
			} else if tableID == MohunHuntTable && tokVal > 0 {
				_, orbs := s.buildMohunHuntBagCells()
				for i, o := range orbs {
					if o != nil && (o.InstanceID == tokVal || int32(o.InstanceID) == int32(tokVal)) {
						cellIdx = i
						break
					}
				}
			} else if tableID == MohunEquipTable && tokVal > 0 {
				arr := s.player.EnsureMohun().activeEquipArray(s.mohunTab)
				for i, o := range arr {
					if o != nil && (o.InstanceID == tokVal || int32(o.InstanceID) == int32(tokVal)) {
						cellIdx = i
						break
					}
				}
			}
		}
	}
	if cellIdx < 0 && extra >= 0 {
		cellIdx = int(extra)
	}
	return cellIdx, actionCode
}

func formatMohunSellNotice(sold *MohunOrb, expGain, fragGain int32, ms *MohunSystem) string {
	if fragGain > 0 {
		return fmt.Sprintf("已卖出【%s】，获得魔魂经验 +%d、魔魂精粹 +%d（当前经验 %d / 精粹 %d）", sold.Name, expGain, fragGain, ms.ExpPool, ms.Fragments)
	}
	return fmt.Sprintf("已卖出【%s】，获得魔魂经验 +%d（当前魔魂经验 %d）", sold.Name, expGain, ms.ExpPool)
}

func formatMohunHuntCost(tbCost, crystalCost int32) string {
	switch {
	case tbCost > 0 && crystalCost > 0:
		return fmt.Sprintf("%d 通宝 + %d 仙晶", tbCost, crystalCost)
	case tbCost > 0:
		return fmt.Sprintf("%d 通宝", tbCost)
	default:
		return fmt.Sprintf("%d 仙晶", crystalCost)
	}
}

func (s *GameSession) sendMohunHuntCrystalConfirmDialog(prompt string) {
	pkt := protocol.NewPacket(protocol.OpNPCDialog)
	pkt.AddByte(4)
	pkt.AddInt(MohunHuntConfirmDialogID)
	pkt.AddString(prompt)
	_ = s.SendPacket(pkt)
}

func (s *GameSession) handleMohunHuntRequest(tier int, count int) {
	if tier < 0 || tier >= len(MohunHuntTierCosts) {
		tier = 0
	}
	if count <= 0 {
		count = 1
	}
	s.mohunPendingHuntConfirm = false
	if s.player.MohunHuntBagUsedSlots() >= MohunHuntBagCapacity {
		s.sendMohunNotice(fmt.Sprintf("猎魔临时背包已满（%d格），请先提取到主背包或全部卖出", MohunHuntBagCapacity))
		return
	}

	unitCost := MohunHuntTierCosts[tier]
	totalCost := unitCost * int32(count)
	tb := s.player.GetTongBao()
	crystals := s.player.GetCrystals()
	if tb >= totalCost {
		s.executeMohunHunt(tier, count, false)
		return
	}
	if tb+crystals < unitCost {
		s.sendMohunNotice(fmt.Sprintf("通宝与仙晶均不足，本次猎魔需要 %d 通宝或仙晶", unitCost))
		return
	}

	availRolls := int((tb + crystals) / unitCost)
	if availRolls > count {
		availRolls = count
	}
	estTotal := int32(availRolls) * unitCost
	useTB := tb
	if useTB > estTotal {
		useTB = estTotal
	}
	needCrystals := estTotal - useTB

	var prompt string
	if count == 1 {
		if useTB > 0 {
			prompt = fmt.Sprintf("通宝不足（当前 %d），是否优先扣除 %d 通宝并用 %d 仙晶抵扣本次猎魔？", tb, useTB, needCrystals)
		} else {
			prompt = fmt.Sprintf("通宝不足，是否使用 %d 仙晶抵扣本次猎魔？", needCrystals)
		}
	} else if availRolls < count {
		if useTB > 0 {
			prompt = fmt.Sprintf("通宝不足（当前 %d），当前余额最多可猎魔 %d 次，是否扣除 %d 通宝并用 %d 仙晶抵扣？", tb, availRolls, useTB, needCrystals)
		} else {
			prompt = fmt.Sprintf("通宝不足，当前余额最多可猎魔 %d 次，是否使用 %d 仙晶抵扣？", availRolls, needCrystals)
		}
	} else if useTB > 0 {
		prompt = fmt.Sprintf("通宝不足（当前 %d），是否扣除 %d 通宝并用 %d 仙晶抵扣本次 %d 次猎魔？", tb, useTB, needCrystals, count)
	} else {
		prompt = fmt.Sprintf("通宝不足，是否使用 %d 仙晶抵扣本次 %d 次猎魔？", needCrystals, count)
	}

	s.mohunPendingHuntConfirm = true
	s.mohunPendingHuntTier = tier
	s.mohunPendingHuntCount = count
	s.sendMohunHuntCrystalConfirmDialog(prompt)
}

func (s *GameSession) handleMohunHuntCrystalConfirm() {
	if !s.mohunPendingHuntConfirm || s.player == nil {
		return
	}
	tier, count := s.mohunPendingHuntTier, s.mohunPendingHuntCount
	s.mohunPendingHuntConfirm = false
	s.executeMohunHunt(tier, count, true)
}

func (s *GameSession) executeMohunHunt(tier int, count int, allowCrystal bool) {
	if count <= 1 {
		orb, frags, tbCost, crystalCost, err := s.player.HuntMohunTierWithPayment(tier, rand.Intn(MohunHuntRollBase), rand.Intn(100), allowCrystal)
		if err != nil {
			s.sendMohunNotice(err.Error())
			return
		}
		var gainDesc string
		if frags > 0 {
			gainDesc = fmt.Sprintf("魔魂碎片 x%d", frags)
		} else if orb != nil {
			if orb.IsExpPill() {
				gainDesc = fmt.Sprintf("%s（卖出可得 %d 经验）", orb.Name, orb.MohunSellExp())
			} else {
				gainDesc = fmt.Sprintf("%s（%s）", orb.Name, config.QualityTierName(orb.Quality))
			}
		}
		s.SyncWealth()
		_ = s.SavePlayer()
		s.sendMohunNotice(fmt.Sprintf("猎魔成功！消耗 %s，获得：%s", formatMohunHuntCost(tbCost, crystalCost), gainDesc))
		s.refreshMohunHuntInPlace()
		return
	}

	res, err := s.player.HuntMohunTierBatchPayment(tier, count, allowCrystal)
	if err != nil {
		s.sendMohunNotice(err.Error())
		return
	}
	var immCnt, exqCnt, otherCnt int
	for _, orb := range res.Orbs {
		switch orb.Quality {
		case config.QualityImmortal:
			immCnt++
		case config.QualityExquisite:
			exqCnt++
		default:
			otherCnt++
		}
	}
	parts := make([]string, 0, 5)
	if immCnt > 0 {
		parts = append(parts, fmt.Sprintf("仙品x%d", immCnt))
	}
	if exqCnt > 0 {
		parts = append(parts, fmt.Sprintf("精品x%d", exqCnt))
	}
	if otherCnt > 0 {
		parts = append(parts, fmt.Sprintf("魔魂x%d", otherCnt))
	}
	if res.PillCount > 0 {
		parts = append(parts, fmt.Sprintf("经验丹x%d", res.PillCount))
	}
	if res.TotalFrags > 0 {
		parts = append(parts, fmt.Sprintf("碎片x%d", res.TotalFrags))
	}
	gainDesc := strings.Join(parts, " ")
	if gainDesc == "" {
		gainDesc = "暂无掉落"
	}
	costDesc := formatMohunHuntCost(res.TongBaoCost, res.CrystalCost)
	s.SyncWealth()
	_ = s.SavePlayer()
	if res.StoppedNote != "" {
		s.sendMohunNotice(fmt.Sprintf("连续猎魔 %d 次（消耗 %s），获得：%s（%s）", res.RollsDone, costDesc, gainDesc, res.StoppedNote))
	} else {
		s.sendMohunNotice(fmt.Sprintf("连续猎魔 %d 次成功！消耗 %s，获得：%s", res.RollsDone, costDesc, gainDesc))
	}
	s.refreshMohunHuntInPlace()
}

func formatMohunUpgradeNotice(upgraded *MohunOrb, spentExp int32, expPool int32) string {
	return fmt.Sprintf("升级成功！消耗 %d 魔魂经验，【%s】升至 %d 级（剩余魔魂经验 %d）", spentExp, upgraded.Name, upgraded.Level, expPool)
}

func (s *GameSession) handleMohunUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil {
		return
	}

	if subCmd == 5 {
		s.mohunPageOpen = false
		s.mohunSubView = mohunSubViewMain
		s.mohunSelectedInHunt = false
		s.mohunPendingHuntConfirm = false
		return
	}

	if resourceID == MohunSoftRight || resourceID == MohunSubBtnBack {
		s.mohunPendingHuntConfirm = false
		if s.mohunSubView == mohunSubViewDetail && s.mohunSelectedInHunt {
			s.OpenMohunHuntPage()
			return
		}
		if s.mohunSubView != mohunSubViewMain {
			s.OpenMohunPanelOnTab(s.mohunTab)
			return
		}
		s.closeMohunPanel()
		return
	}

	switch resourceID {
	case MohunTabPlayer:
		s.mohunTab = mohunTabPlayerIdx
		s.refreshMohunMainInPlace()
		return
	case MohunTabPet:
		s.mohunTab = mohunTabPetIdx
		s.refreshMohunMainInPlace()
		return
	case MohunBtnExpand:
		newCap, cost, err := s.player.ExpandMohunBag()
		if err != nil {
			s.sendMohunNotice(err.Error())
			return
		}
		s.SyncWealth()
		_ = s.SavePlayer()
		s.sendMohunNotice(fmt.Sprintf("魔魂背包扩容成功！消耗 %d 仙晶，当前容量 %d 格", cost, newCap))
		s.OpenMohunPanelOnTab(s.mohunTab)
		return
	case MohunBtnSellAll:
		count, earned := s.player.SellAllLowQualityMohun()
		if count == 0 {
			s.sendMohunNotice("魔魂主背包中没有可卖出的凡品、良品、上品魔魂或魔魂经验丹")
			return
		}
		_ = s.SavePlayer()
		s.sendMohunNotice(fmt.Sprintf("已全部卖出 %d 份低阶魔魂/经验丹，获得魔魂经验 +%d（当前魔魂经验 %d）", count, earned, s.player.EnsureMohun().ExpPool))
		s.refreshActiveMohunView()
		return
	case MohunHuntBtnSellAll:
		count, earned := s.player.SellAllLowQualityHuntBag()
		if count == 0 {
			s.sendMohunNotice("猎魔临时背包中没有可卖出的凡品、良品、上品魔魂或魔魂经验丹")
			return
		}
		_ = s.SavePlayer()
		s.sendMohunNotice(fmt.Sprintf("已将临时背包 %d 份低阶魔魂/经验丹全部卖出，获得魔魂经验 +%d（当前魔魂经验 %d）", count, earned, s.player.EnsureMohun().ExpPool))
		s.refreshMohunHuntInPlace()
		return
	case MohunHuntBtnExtract:
		extracted, remaining, err := s.player.ExtractAllMohunFromHuntBag()
		if err != nil {
			s.sendMohunNotice(err.Error())
			return
		}
		_ = s.SavePlayer()
		if remaining > 0 {
			s.sendMohunNotice(fmt.Sprintf("已优先提取 %d 颗高品阶魔魂到主背包，主背包已满，临时背包还剩 %d 颗", extracted, remaining))
		} else {
			s.sendMohunNotice(fmt.Sprintf("已将临时背包全部 %d 颗魔魂/经验丹提取到魔魂主背包", extracted))
		}
		s.refreshMohunHuntInPlace()
		return
	case MohunBtnExchange:
		s.openMohunExchangePage()
		return
	case MohunBtnHunt, LiemoMenuResource:
		s.OpenMohunHuntPage()
		return
	case MohunHuntNpc1, MohunHuntNpc2, MohunHuntNpc3, MohunHuntNpc4:
		s.mohunPendingHuntConfirm = false
		s.mohunHuntTier = int(resourceID - MohunHuntNpc1)
		s.refreshMohunHuntInPlace()
		return
	case MohunHuntBtnOnce:
		s.handleMohunHuntRequest(s.mohunHuntTier, 1)
		return
	case MohunHuntBtnTen:
		s.handleMohunHuntRequest(s.mohunHuntTier, MohunHuntBatchCount)
		return
	case MohunBtnSort:
		s.player.SortMohunBag()
		_ = s.SavePlayer()
		s.sendMohunNotice("魔魂背包整理完毕")
		s.refreshMohunMainInPlace()
		return
	case MohunEquipTable:
		cellIdx, actionCode := s.resolveClickedMohunCell(pkt, MohunEquipTable, extra)
		arr := s.player.EnsureMohun().activeEquipArray(s.mohunTab)
		if cellIdx < 0 || cellIdx >= MohunEquipSlotCount || arr[cellIdx] == nil {
			s.sendMohunNotice("该魔魂佩戴槽位为空")
			return
		}
		orb := arr[cellIdx]
		switch actionCode {
		case 1:
			unequipped, err := s.player.UnequipMohunSlot(s.mohunTab, cellIdx)
			if err != nil {
				s.sendMohunNotice(err.Error())
				return
			}
			s.SyncVitals()
			s.sendCharacterAttributesPanel()
			_ = s.SavePlayer()
			s.sendMohunNotice(fmt.Sprintf("已卸下【%s】至魔魂背包", unequipped.Name))
			s.refreshMohunMainInPlace()
		case 2:
			upgraded, spentExp, err := s.player.UpgradeMohun(s.mohunTab, true, int64(cellIdx))
			if err != nil {
				s.sendMohunNotice(err.Error())
				return
			}
			s.SyncVitals()
			s.sendCharacterAttributesPanel()
			_ = s.SavePlayer()
			s.sendMohunNotice(formatMohunUpgradeNotice(upgraded, spentExp, s.player.EnsureMohun().ExpPool))
			s.refreshMohunMainInPlace()
		case 3:
			s.openMohunDetailPage(orb, true, cellIdx)
		case 4:
			s.sendMohunNotice("已佩戴中的魔魂无法直接卖出，请先卸下")
		default:
			s.openMohunDetailPage(orb, true, cellIdx)
		}
		return
	case MohunBagTable:
		cellIdx, actionCode := s.resolveClickedMohunCell(pkt, MohunBagTable, extra)
		_, orbs, fragCount := s.buildMohunBagCells()
		capSlots := s.player.MohunBagCapacity()
		if cellIdx < 0 || cellIdx >= capSlots {
			s.sendMohunNotice("该魔魂背包格为空")
			return
		}
		if cellIdx < fragCount {
			ms := s.player.EnsureMohun()
			s.sendMohunNotice(fmt.Sprintf("魔魂精粹 x%d：可用于【碎片兑换】买入精品（%d）或仙品（%d）魔魂", ms.Fragments, MohunExCostExquisite, MohunExCostImmortal))
			return
		}
		orb := orbs[cellIdx]
		if orb == nil {
			s.sendMohunNotice("该魔魂背包格为空")
			return
		}
		switch actionCode {
		case 1:
			eq, slotPos, err := s.player.EquipMohunOrb(s.mohunTab, orb.InstanceID)
			if err != nil {
				s.sendMohunNotice(err.Error())
				return
			}
			s.SyncVitals()
			s.sendCharacterAttributesPanel()
			_ = s.SavePlayer()
			s.sendMohunNotice(fmt.Sprintf("已将【%s】佩戴至槽位 %d", eq.Name, slotPos+1))
			s.refreshActiveMohunView()
		case 2:
			upgraded, spentExp, err := s.player.UpgradeMohun(s.mohunTab, false, orb.InstanceID)
			if err != nil {
				s.sendMohunNotice(err.Error())
				return
			}
			_ = s.SavePlayer()
			s.sendMohunNotice(formatMohunUpgradeNotice(upgraded, spentExp, s.player.EnsureMohun().ExpPool))
			s.refreshActiveMohunView()
		case 3:
			s.openMohunDetailPage(orb, false, -1)
		case 4:
			sold, expGain, fragGain, err := s.player.SellMohunOrb(orb.InstanceID)
			if err != nil {
				s.sendMohunNotice(err.Error())
				return
			}
			_ = s.SavePlayer()
			s.sendMohunNotice(formatMohunSellNotice(sold, expGain, fragGain, s.player.EnsureMohun()))
			s.refreshActiveMohunView()
		default:
			s.openMohunDetailPage(orb, false, -1)
		}
		return
	case MohunHuntTable:
		cellIdx, actionCode := s.resolveClickedMohunCell(pkt, MohunHuntTable, extra)
		_, orbs := s.buildMohunHuntBagCells()
		if cellIdx < 0 || cellIdx >= MohunHuntBagCapacity || orbs[cellIdx] == nil {
			s.sendMohunNotice("该临时背包格为空")
			return
		}
		orb := orbs[cellIdx]
		switch actionCode {
		case 1:
			extracted, err := s.player.ExtractMohunFromHuntBag(orb.InstanceID)
			if err != nil {
				s.sendMohunNotice(err.Error())
				return
			}
			_ = s.SavePlayer()
			s.sendMohunNotice(fmt.Sprintf("已将【%s】提取到魔魂主背包", extracted.Name))
			s.refreshMohunHuntInPlace()
		case 4:
			sold, expGain, fragGain, err := s.player.SellMohunFromHuntBag(orb.InstanceID)
			if err != nil {
				s.sendMohunNotice(err.Error())
				return
			}
			_ = s.SavePlayer()
			s.sendMohunNotice(formatMohunSellNotice(sold, expGain, fragGain, s.player.EnsureMohun()))
			s.refreshMohunHuntInPlace()
		default:
			s.openMohunDetailPageFrom(orb, false, -1, true)
		}
		return
	case MohunSubBtnA:
		switch s.mohunSubView {
		case mohunSubViewExchange:
			orb, cost, err := s.player.ExchangeMohunFromFragments(config.QualityExquisite, rand.Intn(len(MohunKinds)))
			if err != nil {
				s.sendMohunNotice(err.Error())
				return
			}
			_ = s.SavePlayer()
			s.sendMohunNotice(fmt.Sprintf("消耗 %d 魔魂精粹买入成功！获得精品【%s】", cost, orb.Name))
			s.openMohunExchangePage()
		case mohunSubViewDetail:
			if s.mohunSelectedInHunt {
				extracted, err := s.player.ExtractMohunFromHuntBag(s.mohunSelectedID)
				if err != nil {
					s.sendMohunNotice(err.Error())
					return
				}
				_ = s.SavePlayer()
				s.sendMohunNotice(fmt.Sprintf("已将【%s】提取到魔魂主背包", extracted.Name))
				s.OpenMohunHuntPage()
			} else if s.mohunSelectedEquipped {
				unequipped, err := s.player.UnequipMohunSlot(s.mohunTab, s.mohunSelectedSlot)
				if err != nil {
					s.sendMohunNotice(err.Error())
					return
				}
				s.SyncVitals()
				s.sendCharacterAttributesPanel()
				_ = s.SavePlayer()
				s.sendMohunNotice(fmt.Sprintf("已卸下【%s】至魔魂背包", unequipped.Name))
				s.openMohunDetailPage(unequipped, false, -1)
			} else {
				eq, slotPos, err := s.player.EquipMohunOrb(s.mohunTab, s.mohunSelectedID)
				if err != nil {
					s.sendMohunNotice(err.Error())
					return
				}
				s.SyncVitals()
				s.sendCharacterAttributesPanel()
				_ = s.SavePlayer()
				s.sendMohunNotice(fmt.Sprintf("已将【%s】佩戴至槽位 %d", eq.Name, slotPos+1))
				s.openMohunDetailPage(eq, true, slotPos)
			}
		}
		return
	case MohunSubBtnB:
		switch s.mohunSubView {
		case mohunSubViewExchange:
			orb, cost, err := s.player.ExchangeMohunFromFragments(config.QualityImmortal, rand.Intn(len(MohunKinds)))
			if err != nil {
				s.sendMohunNotice(err.Error())
				return
			}
			_ = s.SavePlayer()
			s.sendMohunNotice(fmt.Sprintf("消耗 %d 魔魂精粹买入成功！获得仙品【%s】", cost, orb.Name))
			s.openMohunExchangePage()
		case mohunSubViewDetail:
			if s.mohunSelectedInHunt {
				sold, expGain, fragGain, err := s.player.SellMohunFromHuntBag(s.mohunSelectedID)
				if err != nil {
					s.sendMohunNotice(err.Error())
					return
				}
				_ = s.SavePlayer()
				s.sendMohunNotice(formatMohunSellNotice(sold, expGain, fragGain, s.player.EnsureMohun()))
				s.OpenMohunHuntPage()
				return
			}
			slotOrID := s.mohunSelectedID
			if s.mohunSelectedEquipped {
				slotOrID = int64(s.mohunSelectedSlot)
			}
			upgraded, spentExp, err := s.player.UpgradeMohun(s.mohunTab, s.mohunSelectedEquipped, slotOrID)
			if err != nil {
				s.sendMohunNotice(err.Error())
				return
			}
			s.SyncVitals()
			s.sendCharacterAttributesPanel()
			_ = s.SavePlayer()
			s.sendMohunNotice(formatMohunUpgradeNotice(upgraded, spentExp, s.player.EnsureMohun().ExpPool))
			s.openMohunDetailPage(upgraded, s.mohunSelectedEquipped, s.mohunSelectedSlot)
		}
		return
	}
}
