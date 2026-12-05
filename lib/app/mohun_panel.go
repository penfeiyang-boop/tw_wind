package app

import (
	"bytes"
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
	"sync"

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

	MohunBtnExpand          int32 = 360011
	MohunBtnSellAll         int32 = 360012
	MohunBtnExchange        int32 = 360013
	MohunBtnHunt            int32 = 360014
	MohunBtnSort            int32 = 360015
	MohunInspectTabMohun    int32 = 360016
	MohunInspectTabTalisman int32 = 360017

	MohunSubBody int32 = 360030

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

	MohunExColName  int32 = 360060
	MohunExTable    int32 = 360061
	MohunExColAttr  int32 = 360062
	MohunExColCost  int32 = 360063
	MohunExPagePrev int32 = 360003
	MohunExPageNext int32 = 360004

	MohunEquipSlotCount         = 6
	MohunBagCols                = 8
	MohunHuntBagRows            = 6
	MohunHuntBagCapacity        = MohunHuntBagRows * MohunBagCols
	MohunExTableCols            = 4
	MohunExPageSize             = 8
	MohunExRowStartY      int16 = 48
	MohunExRowHeight      int16 = 24
	MohunExTableX         int16 = 8
	MohunExTableW         int16 = 224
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
	MohunExCostImmortal   int32 = 500
	MohunExCostExpPill    int32 = 50

	mohunExTableRowSelectFlag     = 256 | 4
	mohunExTableCellHighlightMask = 8 | 1

	mohunTabPlayerIdx = 0
	mohunTabPetIdx    = 1

	mohunSubViewMain     = 0
	mohunSubViewHunt     = 1
	mohunSubViewExchange = 2
	mohunSubViewDetail   = 3
	mohunSubViewInspect  = 4

	mohunInspectTabMohunIdx    = 0
	mohunInspectTabTalismanIdx = 1

	mohunBagPopupMenuSpec      = "查看@3_装备@1_升级@2_卖出@4"
	mohunEquipPopupMenuSpec    = "查看@3_卸下@1_升级@2_卖出@4"
	mohunHuntPopupMenuSpec     = "查看@3_提取@1_卖出@4"
	mohunExchangePopupMenuSpec = "查看@1_买入@2"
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

// MohunSystem 维护角色与宠物各自佩戴的 6 颗魔魂、魔魂主背包、猎魔临时背包、两处魔魂精粹及魔魂经验池
type MohunSystem struct {
	Equipped      [MohunEquipSlotCount]*MohunOrb `json:"equipped"`
	PetEquipped   [MohunEquipSlotCount]*MohunOrb `json:"pet_equipped"`
	Bag           []*MohunOrb                    `json:"bag"`
	HuntBag       []*MohunOrb                    `json:"hunt_bag"`
	Fragments     int32                          `json:"fragments"`
	HuntFragments int32                          `json:"hunt_fragments"`
	ExpPool       int32                          `json:"exp_pool"`
	ExpandCount   int8                           `json:"expand_count"`
}

// MohunKinds 定义十一大魔魂类型及其十级仙品满值与客户端 5XX1616 图集切片坐标（百分比属性按万分比存储）
var MohunKinds = []MohunKindDef{
	{KindID: 1, Name: "蚩尤之魂", StatKey: "phys_atk", StatName: "物攻", ImmortalMaxVal: 2000, AtlasXX: 87, FrameFF: 1},
	{KindID: 2, Name: "轩辕之魂", StatKey: "mag_atk", StatName: "法攻", ImmortalMaxVal: 2000, AtlasXX: 87, FrameFF: 2},
	{KindID: 3, Name: "伏羲之魂", StatKey: "phys_def", StatName: "物防", ImmortalMaxVal: 2000, AtlasXX: 87, FrameFF: 0},
	{KindID: 4, Name: "女娲之魂", StatKey: "mag_def", StatName: "法防", ImmortalMaxVal: 2000, AtlasXX: 87, FrameFF: 3},
	{KindID: 5, Name: "神农之魂", StatKey: "max_hp", StatName: "生命", ImmortalMaxVal: 4000, AtlasXX: 87, FrameFF: 4},
	{KindID: 6, Name: "夸父之魂", StatKey: "phys_block", StatName: "格挡", ImmortalMaxVal: 2000, IsPercent: true, AtlasXX: 87, FrameFF: 5},
	{KindID: 7, Name: "刑天之魂", StatKey: "crit", StatName: "暴击", ImmortalMaxVal: 2000, IsPercent: true, AtlasXX: 87, FrameFF: 6},
	{KindID: 8, Name: "玄女之魂", StatKey: "crit_resist", StatName: "免暴", ImmortalMaxVal: 2000, IsPercent: true, AtlasXX: 87, FrameFF: 29},
	{KindID: 9, Name: "帝俊之魂", StatKey: "phys_flat_dmg", StatName: "物理致伤", ImmortalMaxVal: 500, AtlasXX: 87, FrameFF: 8},
	{KindID: 10, Name: "后土之魂", StatKey: "mag_flat_dmg", StatName: "法术致伤", ImmortalMaxVal: 500, AtlasXX: 87, FrameFF: 9},
	{KindID: 11, Name: "烛龙之魂", StatKey: "mag_block", StatName: "法术格挡", ImmortalMaxVal: 2000, IsPercent: true, AtlasXX: 87, FrameFF: 7},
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
	if p.Mohun.HuntFragments < 0 {
		p.Mohun.HuntFragments = 0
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

// MohunHuntBagUsedSlots 返回当前猎魔临时背包中碎片堆叠与魔魂珠共占用的格子数量
func (p *Player) MohunHuntBagUsedSlots() int {
	ms := p.EnsureMohun()
	if ms == nil {
		return 0
	}
	count := mohunFragmentStackCount(ms.HuntFragments)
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

func settleSoldHuntMohunOrb(ms *MohunSystem, orb *MohunOrb) (int32, int32) {
	exp := orb.MohunSellExp()
	frags := orb.MohunSellFragments()
	ms.ExpPool += exp
	ms.HuntFragments += frags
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

// SellMohunFromHuntBag 卖出猎魔临时背包中的指定魔魂珠或经验丹，魔魂经验进经验池，产出的碎片暂存于猎魔背包中
func (p *Player) SellMohunFromHuntBag(instanceID int64) (*MohunOrb, int32, int32, error) {
	ms := p.EnsureMohun()
	orb, _ := p.removeMohunFromHuntBag(instanceID)
	if orb == nil {
		return nil, 0, 0, fmt.Errorf("未在猎魔临时背包中找到该魔魂")
	}
	exp, frags := settleSoldHuntMohunOrb(ms, orb)
	return orb, exp, frags, nil
}

// SellAllLowQualityMohun 一键卖出主背包中所有凡品、良品、上品魔魂及魔魂经验丹，保留精品及以上魔魂
func (p *Player) SellAllLowQualityMohun() (int, int32) {
	ms := p.EnsureMohun()
	kept, soldCount, totalExp := sellAllLowQualityFromSlice(ms, ms.Bag)
	ms.Bag = kept
	return soldCount, totalExp
}

// SellAllHuntBag 执行猎魔临时背包两段式全部卖出：存在上品及以下或经验丹时优先全部卖出；若均无低阶物品则卖出全部精品，始终保留仙品
func (p *Player) SellAllHuntBag() (soldCount int, totalExp int32, totalFrags int32, soldExquisite bool) {
	ms := p.EnsureMohun()
	kept, count, exp := sellAllLowQualityFromSlice(ms, ms.HuntBag)
	if count > 0 {
		ms.HuntBag = kept
		return count, exp, 0, false
	}

	nextKept := make([]*MohunOrb, 0, len(ms.HuntBag))
	for _, orb := range ms.HuntBag {
		if orb == nil {
			continue
		}
		if orb.Quality == config.QualityExquisite {
			soldCount++
			totalExp += orb.MohunSellExp()
			totalFrags += orb.MohunSellFragments()
			continue
		}
		nextKept = append(nextKept, orb)
	}
	if soldCount > 0 {
		ms.HuntBag = nextKept
		ms.ExpPool += totalExp
		ms.HuntFragments += totalFrags
		return soldCount, totalExp, totalFrags, true
	}
	return 0, 0, 0, false
}

// SellAllLowQualityHuntBag 一键卖出猎魔临时背包中的待清理魔魂，返回卖出数量与获得的魔魂经验
func (p *Player) SellAllLowQualityHuntBag() (int, int32) {
	soldCount, totalExp, _, _ := p.SellAllHuntBag()
	return soldCount, totalExp
}

func (p *Player) maxExtractableHuntFragments() int32 {
	if p == nil {
		return 0
	}
	ms := p.EnsureMohun()
	freeSlots := p.MohunBagCapacity() - p.MohunUsedBagSlots()
	if freeSlots < 0 {
		freeSlots = 0
	}
	var partialRoom int32
	if rem := ms.Fragments % MohunFragMaxStack; rem > 0 {
		partialRoom = MohunFragMaxStack - rem
	}
	return partialRoom + int32(freeSlots)*MohunFragMaxStack
}

// ExtractHuntFragments 将猎魔临时背包中暂存的魔魂碎片在主背包可容纳上限内手动提取到魔魂主背包
func (p *Player) ExtractHuntFragments(amount int32) (int32, error) {
	ms := p.EnsureMohun()
	if ms.HuntFragments <= 0 {
		return 0, fmt.Errorf("猎魔临时背包中暂无可提取的魔魂碎片")
	}
	maxAdd := p.maxExtractableHuntFragments()
	if maxAdd <= 0 {
		return 0, fmt.Errorf("魔魂主背包空间不足（%d/%d），请先清理、卖出或扩容", p.MohunUsedBagSlots(), p.MohunBagCapacity())
	}
	take := amount
	if take <= 0 || take > ms.HuntFragments {
		take = ms.HuntFragments
	}
	if take > maxAdd {
		take = maxAdd
	}
	ms.HuntFragments -= take
	ms.Fragments += take
	return take, nil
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

// ExtractAllFromHuntBag 将猎魔临时背包中按高品阶优先的魔魂以及全部暂存魔魂碎片提取到魔魂主背包
func (p *Player) ExtractAllFromHuntBag() (extractedOrbs int, extractedFrags int32, remainingOrbs int, err error) {
	ms := p.EnsureMohun()
	candidates := make([]int, 0, len(ms.HuntBag))
	for i, orb := range ms.HuntBag {
		if orb != nil {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 && ms.HuntFragments <= 0 {
		return 0, 0, 0, fmt.Errorf("猎魔临时背包为空，暂无可提取的魔魂或碎片")
	}

	if len(candidates) > 0 {
		free := p.MohunBagCapacity() - p.MohunUsedBagSlots()
		if free > 0 {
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
			extractedOrbs = limit
		}
	}

	if ms.HuntFragments > 0 {
		if maxAdd := p.maxExtractableHuntFragments(); maxAdd > 0 {
			take := ms.HuntFragments
			if take > maxAdd {
				take = maxAdd
			}
			extractedFrags = take
			ms.Fragments += take
			ms.HuntFragments -= take
		}
	}

	remainingOrbs = mohunSliceOrbCount(ms.HuntBag)
	if extractedOrbs == 0 && extractedFrags == 0 {
		return 0, 0, remainingOrbs, fmt.Errorf("魔魂主背包空间不足（%d/%d），请先清理、卖出或扩容", p.MohunUsedBagSlots(), p.MohunBagCapacity())
	}
	return extractedOrbs, extractedFrags, remainingOrbs, nil
}

// ExtractAllMohunFromHuntBag 按高品阶优先将猎魔临时背包中的魔魂与暂存碎片提取到魔魂主背包
func (p *Player) ExtractAllMohunFromHuntBag() (extracted int, remaining int, err error) {
	extractedOrbs, _, remainingOrbs, err := p.ExtractAllFromHuntBag()
	return extractedOrbs, remainingOrbs, err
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
		ms.HuntFragments += addFrags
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

// MohunExchangeEntry 描述碎片兑换页中单个可兑换魔魂或魔魂经验丹的展示信息、图标切片与消耗规则
type MohunExchangeEntry struct {
	KindID    int32
	Quality   int8
	Cost      int32
	Name      string
	StatDesc  string
	ProtoID   int32
	AtlasXX   int
	FrameFF   int
	IsExpPill bool
}

// MohunExchangeCatalog 返回完整碎片兑换商品列表，依次排列全部 11 种仙品魔魂、全部 11 种精品魔魂与魔魂经验丹
func MohunExchangeCatalog() []MohunExchangeEntry {
	entries := make([]MohunExchangeEntry, 0, len(MohunKinds)*2+1)
	appendTier := func(quality int8, cost int32) {
		for _, kind := range MohunKinds {
			lv1 := (&MohunOrb{KindID: kind.KindID, Quality: quality, Level: 1})
			entries = append(entries, MohunExchangeEntry{
				KindID:   kind.KindID,
				Quality:  quality,
				Cost:     cost,
				Name:     kind.Name,
				StatDesc: FormatMohunStatDesc(lv1),
				ProtoID:  MohunClientProtoID(quality, kind.AtlasXX, kind.FrameFF),
				AtlasXX:  kind.AtlasXX,
				FrameFF:  kind.FrameFF,
			})
		}
	}

	appendTier(config.QualityImmortal, MohunExCostImmortal)
	appendTier(config.QualityExquisite, MohunExCostExquisite)
	entries = append(entries, MohunExchangeEntry{
		KindID:    MohunKindExpPill,
		Quality:   config.QualityFine,
		Cost:      MohunExCostExpPill,
		Name:      "魔魂经验丹",
		StatDesc:  fmt.Sprintf("卖出可得 %d 魔魂经验", MohunExpPillValue),
		ProtoID:   MohunExpPillProtoID,
		AtlasXX:   31,
		FrameFF:   1,
		IsExpPill: true,
	})
	return entries
}

// MohunExchangeTotalPages 返回碎片兑换商店的总页数
func MohunExchangeTotalPages() int {
	total := len(MohunExchangeCatalog())
	if total <= 0 {
		return 1
	}
	return (total + MohunExPageSize - 1) / MohunExPageSize
}

func mohunSliceOrbCount(list []*MohunOrb) int {
	count := 0
	for _, orb := range list {
		if orb != nil {
			count++
		}
	}
	return count
}

func mohunBagOrbCount(ms *MohunSystem) int {
	if ms == nil {
		return 0
	}
	return mohunSliceOrbCount(ms.Bag)
}

// ExchangeMohunFromFragments 消耗魔魂精粹买入指定种类的精品（200）或仙品（500）魔魂
func (p *Player) ExchangeMohunFromFragments(quality int8, kindIdx int) (*MohunOrb, int32, error) {
	ms := p.EnsureMohun()
	var cost int32
	switch quality {
	case config.QualityImmortal:
		cost = MohunExCostImmortal
	case config.QualityExquisite:
		cost = MohunExCostExquisite
	default:
		return nil, 0, fmt.Errorf("仅支持使用魔魂碎片兑换精品或仙品魔魂")
	}
	if ms.Fragments < cost {
		return nil, 0, fmt.Errorf("魔魂碎片不足，兑换【%s魔魂】需要 %d 魔魂碎片（当前 %d）", config.QualityTierName(quality), cost, ms.Fragments)
	}
	if mohunBagOrbCount(ms)+1 > p.MohunBagCapacity() {
		return nil, 0, fmt.Errorf("魔魂背包已放满魔魂，请先佩戴、卖出或扩容")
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

// ExchangeMohunExpPillFromFragments 消耗 50 魔魂碎片兑换一颗魔魂经验丹并放入魔魂主背包
func (p *Player) ExchangeMohunExpPillFromFragments() (*MohunOrb, int32, error) {
	ms := p.EnsureMohun()
	if ms.Fragments < MohunExCostExpPill {
		return nil, 0, fmt.Errorf("魔魂碎片不足，兑换【魔魂经验丹】需要 %d 魔魂碎片（当前 %d）", MohunExCostExpPill, ms.Fragments)
	}
	if mohunBagOrbCount(ms)+1 > p.MohunBagCapacity() {
		return nil, 0, fmt.Errorf("魔魂背包已放满魔魂，请先佩戴、卖出或扩容")
	}
	ms.Fragments -= MohunExCostExpPill
	pill := NewMohunExpPill()
	ms.Bag = append(ms.Bag, pill)
	return pill, MohunExCostExpPill, nil
}

// ExchangeMohunByCatalogIndex 根据碎片兑换商店列表索引兑换指定仙品/精品魔魂或魔魂经验丹
func (p *Player) ExchangeMohunByCatalogIndex(catalogIdx int) (*MohunOrb, int32, error) {
	catalog := MohunExchangeCatalog()
	if catalogIdx < 0 || catalogIdx >= len(catalog) {
		return nil, 0, fmt.Errorf("未选中有效的兑换物品")
	}
	entry := catalog[catalogIdx]
	if entry.IsExpPill {
		return p.ExchangeMohunExpPillFromFragments()
	}
	for kindIdx, kind := range MohunKinds {
		if kind.KindID == entry.KindID {
			return p.ExchangeMohunFromFragments(entry.Quality, kindIdx)
		}
	}
	return nil, 0, fmt.Errorf("未找到对应的魔魂配置")
}

func writeMohunAvatarAndEquipSection(body *bytes.Buffer, widgetCount *byte, avatarY, equipY int16, equipLeftNB, equipRightNB, equipUpNB, equipDownNB int8) {
	writeUILabel(body, MohunAvatarWidget, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 28, avatarY, 64, 58, uiFlagVisible, "")
	*widgetCount++

	equipCols := []int16{22, 22, 22}
	equipRows := []int8{22, 22}
	writeUITable(body, MohunEquipTable, equipLeftNB, equipRightNB, equipUpNB, equipDownNB, 140, equipY, 66, 44, equipCols, equipRows, uiFlagButton)
	*widgetCount++
}

func writeMohunUpperSection(body *bytes.Buffer, widgetCount *byte, tabY int16, upNB int8, equipDownNB int8) {
	writeUILabel(body, MohunTabPlayer, uiNoNeighbor, mohunRel(MohunTabPet), upNB, mohunRel(MohunEquipTable), 26, tabY, 78, 22, uiFlagButton, "人物")
	*widgetCount++
	writeUILabel(body, MohunTabPet, mohunRel(MohunTabPlayer), uiNoNeighbor, upNB, mohunRel(MohunEquipTable), 136, tabY, 78, 22, uiFlagButton, "宠物")
	*widgetCount++

	writeMohunAvatarAndEquipSection(body, widgetCount, tabY+26, tabY+32, mohunRel(MohunTabPlayer), equipDownNB, mohunRel(MohunTabPet), equipDownNB)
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

	writeMohunUpperSection(body, &widgetCount, 26, uiNoNeighbor, mohunRel(MohunBagTable))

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

// BuildMohunInspectUI 构建查看他人【法宝魔魂】的只读复用界面（Form 360），顶部仅保留「魔魂/法宝」两页签，魔魂页紧接展示人物形象与 6 格装配魔魂
func BuildMohunInspectUI(inspectSubTab int) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	tabDown := mohunRel(MohunEquipTable)
	if inspectSubTab == mohunInspectTabTalismanIdx {
		tabDown = mohunRel(MohunSubBody)
	}
	writeUILabel(body, MohunInspectTabMohun, uiNoNeighbor, mohunRel(MohunInspectTabTalisman), uiNoNeighbor, tabDown, 26, 26, 78, 22, uiFlagButton, "魔魂")
	widgetCount++
	writeUILabel(body, MohunInspectTabTalisman, mohunRel(MohunInspectTabMohun), uiNoNeighbor, uiNoNeighbor, tabDown, 136, 26, 78, 22, uiFlagButton, "法宝")
	widgetCount++

	var focus int8
	if inspectSubTab == mohunInspectTabTalismanIdx {
		writeUIRichText(body, MohunSubBody, 16, 56, 208, 228, uiFlagVisible, "")
		widgetCount++
		focus = mohunRel(MohunInspectTabTalisman)
	} else {
		writeMohunAvatarAndEquipSection(body, &widgetCount, 52, 58, uiNoNeighbor, uiNoNeighbor, mohunRel(MohunInspectTabMohun), uiNoNeighbor)
		focus = mohunRel(MohunEquipTable)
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

// BuildMohunSubPageUI 构建精简无底部按钮的【魔魂属性】详情子页面（Form 360），仅保留属性文本与右下角返回软键
func BuildMohunSubPageUI(bodyText string) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	writeUIRichText(body, MohunSubBody, 16, 28, 208, 232, uiFlagVisible, bodyText)
	widgetCount++

	writeUILabel(body, MohunSoftLeft, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++
	writeUILabel(body, MohunSoftRight, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 195, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	writeUIFormHeader(out, MohunFormBase, 1, SkillFormWidth, SkillFormHeight, mohunRel(MohunSubBody), mohunRel(MohunSoftLeft), mohunRel(MohunSoftRight), SkillThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// FormatMohunExchangeShortAttr 生成兑换列表行中的紧凑属性文本
func FormatMohunExchangeShortAttr(entry MohunExchangeEntry) string {
	if entry.IsExpPill {
		return fmt.Sprintf("经验+%d", MohunExpPillValue)
	}
	orb := &MohunOrb{KindID: entry.KindID, Quality: entry.Quality, Level: 1}
	desc := strings.ReplaceAll(FormatMohunStatDesc(orb), " ", "")
	desc = strings.ReplaceAll(desc, "物理致伤", "物伤")
	desc = strings.ReplaceAll(desc, "法术致伤", "法伤")
	desc = strings.ReplaceAll(desc, "法术格挡", "法挡")
	return desc
}

// MohunExchangeTableFillText 按四列表格单元格格式组装碎片兑换页数据，使首列原生展示品质旋转流光框并整行绑定弹出菜单编号 0
func MohunExchangeTableFillText(entries []MohunExchangeEntry, startIdx int) string {
	cells := make([]string, 0, len(entries)*MohunExTableCols)
	for i, entry := range entries {
		colorDigit := strings.TrimPrefix(config.QualityColorTag(entry.Quality), "*")
		if colorDigit == "" {
			colorDigit = "9"
		}
		tok := int64(startIdx + i + 1)
		cells = append(cells,
			formatMohunCellSpec(entry.ProtoID, 0, 0, tok),
			fmt.Sprintf("%s%s@0@%d", colorDigit, entry.Name, tok),
			fmt.Sprintf("%s%s@0@%d", colorDigit, FormatMohunExchangeShortAttr(entry), tok),
			fmt.Sprintf("%s%d@0@%d", colorDigit, entry.Cost, tok),
		)
	}
	return strings.Join(cells, "_@")
}

// BuildMohunExchangeUI 构建原生四列整行选中的【碎片兑换】列表界面（Form 360），依次呈现图标流光、名称、属性与碎片消耗
func BuildMohunExchangeUI(rows []MohunExchangeEntry) []byte {
	n := len(rows)
	body := new(bytes.Buffer)
	var widgetCount byte

	writeUILabel(body, MohunExColName, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 28, 26, 68, 18, uiFlagVisible, "名称")
	widgetCount++
	writeUILabel(body, MohunExColAttr, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 96, 26, 68, 18, uiFlagVisible, "属性")
	widgetCount++
	writeUILabel(body, MohunExColCost, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 170, 26, 44, 18, uiFlagVisible, "碎片")
	widgetCount++

	focus := int8(0)
	if n > 0 {
		rowHeights := make([]int8, n)
		for i := range rowHeights {
			rowHeights[i] = int8(MohunExRowHeight)
		}
		writeUITable(body, MohunExTable, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, MohunExTableX, MohunExRowStartY, MohunExTableW, int16(n)*MohunExRowHeight, []int16{26, 72, 76, 50}, rowHeights, uiFlagButton)
		widgetCount++
		focus = mohunRel(MohunExTable)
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

func mohunExchangeFlagsPacket(hasTable bool) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(MohunFormID)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)

	headerIDs := []int32{MohunExColName, MohunExColAttr, MohunExColCost}
	flagCount := len(headerIDs)
	if hasTable {
		flagCount += 2
	}
	pkt.AddByte(int8(flagCount))
	for _, hid := range headerIDs {
		pkt.AddInt(hid)
		pkt.AddInt(skillPlainTextFlag)
		pkt.AddInt(1)
	}
	if hasTable {
		pkt.AddInt(MohunExTable)
		pkt.AddInt(mohunExTableRowSelectFlag)
		pkt.AddInt(1)
		pkt.AddInt(MohunExTable)
		pkt.AddInt(mohunExTableCellHighlightMask)
		pkt.AddInt(0)
	}

	pkt.AddByte(0)
	pkt.AddByte(0)
	return pkt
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

func mohunInspectFlagsPacket(inspectSubTab int) *protocol.Packet {
	if inspectSubTab != mohunInspectTabTalismanIdx {
		return mohunMainFlagsPacket(mohunTabPlayerIdx)
	}
	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(MohunFormID)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)
	return pkt
}

type mohunInspectSessionState struct {
	active     bool
	targetID   int32
	targetName string
	subTab     int
}

var (
	mohunInspectStateMu sync.Mutex
	mohunInspectStates  = make(map[*GameSession]mohunInspectSessionState)
)

func (s *GameSession) setMohunInspectState(state mohunInspectSessionState) {
	if s == nil {
		return
	}
	mohunInspectStateMu.Lock()
	mohunInspectStates[s] = state
	mohunInspectStateMu.Unlock()
}

func (s *GameSession) getMohunInspectState() (mohunInspectSessionState, bool) {
	if s == nil {
		return mohunInspectSessionState{}, false
	}
	mohunInspectStateMu.Lock()
	state, ok := mohunInspectStates[s]
	mohunInspectStateMu.Unlock()
	if !ok || !state.active {
		return mohunInspectSessionState{}, false
	}
	return state, true
}

func (s *GameSession) clearMohunInspectState() {
	if s == nil {
		return
	}
	mohunInspectStateMu.Lock()
	delete(mohunInspectStates, s)
	mohunInspectStateMu.Unlock()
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
	return formatMohunCellSpec(orb.ProtoID(), 0, 0, orb.InstanceID)
}

func appendMohunFragmentCells(cells []string, fragments int32, maxSlots int) (int, []int32) {
	if fragments <= 0 || maxSlots <= 0 || len(cells) == 0 {
		return 0, nil
	}
	if maxSlots > len(cells) {
		maxSlots = len(cells)
	}
	fragAmounts := make([]int32, 0, maxSlots)
	idx := 0
	rem := fragments
	for rem > 0 && idx < maxSlots {
		stk := rem
		if stk > MohunFragMaxStack {
			stk = MohunFragMaxStack
		}
		rem -= stk
		cells[idx] = formatMohunCellSpec(MohunFragmentProtoID, stk, 0, int64(-(idx + 1)))
		take := stk
		if idx == maxSlots-1 && rem > 0 {
			take += rem
		}
		fragAmounts = append(fragAmounts, take)
		idx++
	}
	return idx, fragAmounts
}

// buildMohunBagCells 按碎片（每格最高 99 叠堆）在前、魔魂珠在后、空位填 "&" 的顺序构建魔魂背包网格内容
// 当碎片堆叠数与魔魂数量之和超过背包上限时，优先完整展示所有魔魂实体格，避免新兑换或已持有的魔魂被挤出视线
func (s *GameSession) buildMohunBagCells() (cells []string, orbs []*MohunOrb, fragCellCount int) {
	ms := s.player.EnsureMohun()
	totalCap := s.player.MohunBagCapacity()
	cells = make([]string, totalCap)
	orbs = make([]*MohunOrb, totalCap)

	orbCount := mohunBagOrbCount(ms)
	if orbCount > totalCap {
		orbCount = totalCap
	}
	idx, _ := appendMohunFragmentCells(cells, ms.Fragments, totalCap-orbCount)
	fragCellCount = idx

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

// buildMohunHuntBagCells 构建猎魔临时背包 48 格内容列表（暂存碎片格在前、魔魂珠在后）及实例映射
func (s *GameSession) buildMohunHuntBagCells() (cells []string, orbs []*MohunOrb, fragCellCount int, fragAmounts []int32) {
	ms := s.player.EnsureMohun()
	cells = make([]string, MohunHuntBagCapacity)
	orbs = make([]*MohunOrb, MohunHuntBagCapacity)

	orbCount := mohunSliceOrbCount(ms.HuntBag)
	if orbCount > MohunHuntBagCapacity {
		orbCount = MohunHuntBagCapacity
	}
	idx, fragAmounts := appendMohunFragmentCells(cells, ms.HuntFragments, MohunHuntBagCapacity-orbCount)
	fragCellCount = idx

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
	return cells, orbs, fragCellCount, fragAmounts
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
	s.seePlayerPageOpen = false
	s.clearMohunInspectState()
	s.clearPetMountOwnState()
	s.mohunPageOpen = true
	s.mohunTab = tab
	s.mohunSubView = mohunSubViewMain
	s.mohunSelectedInHunt = false
	s.mohunSelectedInExchange = false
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
	openPkt.AddByte(2)
	openPkt.AddString(mohunBagPopupMenuSpec)
	openPkt.AddString(mohunEquipPopupMenuSpec)
	_ = s.SendPacket(openPkt)

	_ = s.SendPacket(mohunMainFlagsPacket(s.mohunTab))
	s.refreshMohunMainInPlace()
	return true
}

func (s *GameSession) refreshMohunAvatarAndEquip(target *Player, tab int, readOnly bool) {
	if target == nil {
		return
	}
	ms := target.EnsureMohun()
	if tab == mohunTabPetIdx {
		s.sendMohunText(MohunAvatarWidget, "9宠物魔魂")
	} else if readOnly {
		spriteID := target.SpriteID
		if spriteID <= 0 {
			spriteID = 100411
		}
		// 末位传 0 让客户端按目标造型创建独立纸娃娃基底，再叠加 1603 SubCmd 3 装备外观
		s.sendMohunText(MohunAvatarWidget, fmt.Sprintf("^%d@0@0@0", spriteID))
	} else {
		s.sendMohunText(MohunAvatarWidget, "^0@0@0@1")
	}

	equipArr := ms.activeEquipArray(tab)
	equipCells := make([]string, MohunEquipSlotCount)
	cellTag := 1
	if readOnly {
		// 触发客户端弹出“查看”菜单（upID = 0）
		cellTag = 0
	}
	for i := 0; i < MohunEquipSlotCount; i++ {
		orb := equipArr[i]
		if orb == nil {
			equipCells[i] = "&"
			continue
		}
		equipCells[i] = formatMohunCellSpec(orb.ProtoID(), 0, cellTag, orb.InstanceID)
	}
	s.sendMohunText(MohunEquipTable, strings.Join(equipCells, "_@"))

	if readOnly && tab != mohunTabPetIdx {
		if appearPkt := newSeePlayerEquipPhotoPacket(target); appearPkt != nil {
			_ = s.SendPacket(appearPkt)
		}
	}
}

func (s *GameSession) refreshMohunMainInPlace() {
	if s.player == nil {
		return
	}
	s.sendMohunText(MohunFormBase, "魔魂_@操作_@返回")
	if s.mohunTab == mohunTabPetIdx {
		s.sendMohunText(MohunTabPlayer, "0人物")
		s.sendMohunText(MohunTabPet, "6宠物")
	} else {
		s.sendMohunText(MohunTabPlayer, "6人物")
		s.sendMohunText(MohunTabPet, "0宠物")
	}
	s.refreshMohunAvatarAndEquip(s.player, s.mohunTab, false)

	bagCells, _, _ := s.buildMohunBagCells()
	s.sendMohunText(MohunBagTable, strings.Join(bagCells, "_@"))
}

func formatSeePlayerTalismanNoticeText(target *Player) string {
	if target == nil {
		return ""
	}
	lines := []string{
		fmt.Sprintf("*9【%s】法宝系统", target.Name),
	}
	var talisman *Item
	if target.Equipment != nil {
		target.Equipment.mu.RLock()
		talisman = target.Equipment.Slots[int16(EquipSlotTalisman)]
		target.Equipment.mu.RUnlock()
	}
	if talisman != nil {
		lines = append(lines, fmt.Sprintf("*9当前佩戴：*5%s（%d品 %d级 %d孔）", talisman.Name, talisman.Quality, talisman.RequiredLevel, talisman.SocketCount))
	} else {
		lines = append(lines, "*9当前佩戴：*0暂未佩戴法宝")
	}
	lines = append(lines, "*9系统说明：*0法宝养成与详细法宝系统暂未实现，敬请期待。")
	return strings.Join(lines, "_")
}

func (s *GameSession) refreshMohunInspectInPlace(target *Player, inspectSubTab int) {
	if target == nil {
		return
	}
	s.sendMohunText(MohunFormBase, "法宝魔魂_@_@返回")
	if inspectSubTab == mohunInspectTabTalismanIdx {
		s.sendMohunText(MohunInspectTabMohun, "0魔魂")
		s.sendMohunText(MohunInspectTabTalisman, "6法宝")
		s.sendMohunText(MohunSubBody, formatSeePlayerTalismanNoticeText(target))
		return
	}
	s.sendMohunText(MohunInspectTabMohun, "6魔魂")
	s.sendMohunText(MohunInspectTabTalisman, "0法宝")
	s.refreshMohunAvatarAndEquip(target, mohunTabPlayerIdx, true)
}

func (s *GameSession) openMohunInspectView(target *Player, inspectSubTab int) bool {
	if s == nil || s.player == nil || target == nil {
		return false
	}
	if inspectSubTab != mohunInspectTabTalismanIdx {
		inspectSubTab = mohunInspectTabMohunIdx
	}

	s.mohunPageOpen = true
	s.mohunTab = mohunTabPlayerIdx
	s.mohunSubView = mohunSubViewInspect
	s.mohunSelectedInHunt = false
	s.mohunSelectedInExchange = false
	s.mohunPendingHuntConfirm = false
	s.setMohunInspectState(mohunInspectSessionState{
		active:     true,
		targetID:   target.CharID,
		targetName: target.Name,
		subTab:     inspectSubTab,
	})

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(MohunFormID)
	_ = s.SendPacket(closeOld)

	zipBytes := ZipStoredBytes("360.ui", BuildMohunInspectUI(inspectSubTab))
	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(MohunFormID)
	if inspectSubTab == mohunInspectTabMohunIdx {
		openPkt.AddByte(1)
		openPkt.AddString("查看@1")
	} else {
		openPkt.AddByte(0)
	}
	_ = s.SendPacket(openPkt)

	_ = s.SendPacket(mohunInspectFlagsPacket(inspectSubTab))
	s.refreshMohunInspectInPlace(target, inspectSubTab)
	return true
}

// OpenSeePlayerMohunPanel 以只读复用模式弹出 Form 360 展示目标玩家的【法宝魔魂】，并保留 Form 18 在栈底以便 1603 外观叠加与顺畅返回
func (s *GameSession) OpenSeePlayerMohunPanel(target *Player) bool {
	return s.openMohunInspectView(target, mohunInspectTabMohunIdx)
}

func (s *GameSession) closeMohunInspectPanel() {
	s.mohunPageOpen = false
	s.mohunSubView = mohunSubViewMain
	s.mohunSelectedInHunt = false
	s.mohunSelectedInExchange = false
	s.mohunPendingHuntConfirm = false
	s.clearMohunInspectState()
	closePkt := protocol.NewPacket(protocol.OpUIForm)
	closePkt.AddShort(5)
	closePkt.AddInt(MohunFormID)
	_ = s.SendPacket(closePkt)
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

	huntCells, _, _, _ := s.buildMohunHuntBagCells()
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
	s.seePlayerPageOpen = false
	s.clearMohunInspectState()
	s.clearPetMountOwnState()
	s.mohunPageOpen = true
	s.mohunSubView = mohunSubViewHunt
	s.mohunSelectedInHunt = false
	s.mohunSelectedInExchange = false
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
	s.openMohunExchangePageOn(0)
}

func (s *GameSession) openMohunExchangePageOn(page int) {
	if s.player == nil {
		return
	}
	catalog := MohunExchangeCatalog()
	totalPages := MohunExchangeTotalPages()
	if totalPages <= 0 {
		totalPages = 1
	}
	if page < 0 {
		page = 0
	} else if page >= totalPages {
		page = totalPages - 1
	}

	start := page * MohunExPageSize
	end := start + MohunExPageSize
	if end > len(catalog) {
		end = len(catalog)
	}
	var rows []MohunExchangeEntry
	if start >= 0 && start < end {
		rows = catalog[start:end]
	}

	s.mohunPageOpen = true
	s.mohunSubView = mohunSubViewExchange
	s.mohunSelectedInHunt = false
	s.mohunSelectedInExchange = false
	s.mohunExchangePage = page
	if len(rows) > 0 {
		s.mohunExchangeSelectedIdx = start
	} else {
		s.mohunExchangeSelectedIdx = 0
	}

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(MohunFormID)
	_ = s.SendPacket(closeOld)

	zipBytes := ZipStoredBytes("360.ui", BuildMohunExchangeUI(rows))
	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(MohunFormID)
	openPkt.AddByte(1)
	openPkt.AddString(mohunExchangePopupMenuSpec)
	_ = s.SendPacket(openPkt)

	s.sendMohunText(MohunFormBase, fmt.Sprintf("碎片兑换_@操作_@返回_@%d/%d", page+1, totalPages))
	if len(rows) > 0 {
		s.sendMohunText(MohunExTable, MohunExchangeTableFillText(rows, start))
	}
	_ = s.SendPacket(mohunExchangeFlagsPacket(len(rows) > 0))
}

func (s *GameSession) openMohunExchangeDetailPage(catalogIdx int) {
	if s.player == nil {
		return
	}
	catalog := MohunExchangeCatalog()
	if catalogIdx < 0 || catalogIdx >= len(catalog) {
		return
	}
	entry := catalog[catalogIdx]
	s.mohunPageOpen = true
	s.mohunSubView = mohunSubViewDetail
	s.mohunSelectedInHunt = false
	s.mohunSelectedInExchange = true
	s.mohunExchangeSelectedIdx = catalogIdx

	qTag := config.QualityColorTag(entry.Quality)
	var bodyLines []string
	if entry.IsExpPill {
		bodyLines = []string{
			fmt.Sprintf("*9魔魂名称：%s%s", qTag, entry.Name),
			fmt.Sprintf("*9用途效果：*3%s", entry.StatDesc),
			fmt.Sprintf("*9兑换消耗：*6%d 碎片", entry.Cost),
		}
	} else {
		needExp := MohunExpRequiredForQuality(entry.Quality, 1)
		bodyLines = []string{
			fmt.Sprintf("*9魔魂名称：%s%s", qTag, entry.Name),
			fmt.Sprintf("*9属性加成：*3%s", entry.StatDesc),
			fmt.Sprintf("*9升级所需经验：*6%d", needExp),
			fmt.Sprintf("*9当前等级：*61/%d 级", MohunMaxLevel),
			fmt.Sprintf("*9兑换消耗：*6%d 碎片", entry.Cost),
		}
	}

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(MohunFormID)
	_ = s.SendPacket(closeOld)

	zipBytes := ZipStoredBytes("360.ui", BuildMohunSubPageUI(strings.Join(bodyLines, "_")))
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

func (s *GameSession) performMohunCatalogExchange(catalogIdx int) bool {
	orb, cost, err := s.player.ExchangeMohunByCatalogIndex(catalogIdx)
	if err != nil {
		s.sendMohunNotice(err.Error())
		return false
	}
	ms := s.player.EnsureMohun()
	_ = s.SavePlayer()
	if orb.IsExpPill() {
		s.sendMohunNotice(fmt.Sprintf("消耗 %d 魔魂碎片买入【%s】成功（剩余碎片 %d）", cost, orb.Name, ms.Fragments))
	} else {
		s.sendMohunNotice(fmt.Sprintf("消耗 %d 魔魂碎片买入%s【%s】成功（剩余碎片 %d）", cost, config.QualityTierName(orb.Quality), orb.Name, ms.Fragments))
	}
	return true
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
	s.mohunSelectedInExchange = false
	s.mohunSelectedSlot = slotIdx

	qTag := config.QualityColorTag(orb.Quality)

	if orb.IsExpPill() {
		lines := []string{
			fmt.Sprintf("*9名称：%s%s", qTag, orb.Name),
			fmt.Sprintf("*9用途：*3卖出可获得 %d 魔魂经验", MohunExpPillValue),
		}
		bodyText := strings.Join(lines, "_")
		closeOld := protocol.NewPacket(protocol.OpUIForm)
		closeOld.AddShort(5)
		closeOld.AddInt(MohunFormID)
		_ = s.SendPacket(closeOld)

		zipBytes := ZipStoredBytes("360.ui", BuildMohunSubPageUI(bodyText))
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
	expLine := fmt.Sprintf("*9升级所需经验：*6%d", needExp)
	if orb.Level >= MohunMaxLevel {
		expLine = "*9升级所需经验：*5已满级"
	}

	bodyText := strings.Join([]string{
		fmt.Sprintf("*9魔魂名称：%s%s", qTag, orb.Name),
		fmt.Sprintf("*9属性加成：*3%s", FormatMohunStatDesc(orb)),
		expLine,
		fmt.Sprintf("*9当前等级：*6%d/%d 级", orb.Level, MohunMaxLevel),
	}, "_")

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(MohunFormID)
	_ = s.SendPacket(closeOld)

	zipBytes := ZipStoredBytes("360.ui", BuildMohunSubPageUI(bodyText))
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
	s.mohunSelectedInExchange = false
	s.mohunPendingHuntConfirm = false
	s.clearMohunInspectState()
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
	if tableID == MohunExTable {
		if len(pkt.Elements) >= 4 {
			if tokVal, ok := pkt.GetInteger(3); ok && tokVal > 0 {
				idx := int(tokVal) - 1 - s.mohunExchangePage*MohunExPageSize
				if idx >= 0 && idx < MohunExPageSize {
					return idx, actionCode
				}
			}
		}
		if cellIdx >= 0 {
			return cellIdx / MohunExTableCols, actionCode
		}
		if extra >= 0 {
			return int(extra) / MohunExTableCols, actionCode
		}
		return -1, actionCode
	}
	if cellIdx < 0 && len(pkt.Elements) >= 4 {
		if tokVal, ok := pkt.GetInteger(3); ok {
			switch tableID {
			case MohunBagTable:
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
			case MohunHuntTable:
				_, orbs, fragCount, _ := s.buildMohunHuntBagCells()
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
			case MohunEquipTable:
				if tokVal > 0 {
					owner := s.player
					if inspectState, ok := s.getMohunInspectState(); ok {
						if t := s.resolveInspectTargetPlayer(inspectState.targetID, inspectState.targetName); t != nil {
							owner = t
						}
					}
					if owner != nil {
						arr := owner.EnsureMohun().activeEquipArray(s.mohunTab)
						for i, o := range arr {
							if o != nil && (o.InstanceID == tokVal || int32(o.InstanceID) == int32(tokVal)) {
								cellIdx = i
								break
							}
						}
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

func formatMohunHuntSellNotice(sold *MohunOrb, expGain, fragGain int32, ms *MohunSystem) string {
	if fragGain > 0 {
		return fmt.Sprintf("已卖出【%s】，获得魔魂经验 +%d、魔魂碎片 +%d（暂存猎魔背包 %d）", sold.Name, expGain, fragGain, ms.HuntFragments)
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

func (s *GameSession) handleMohunInspectUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32, state mohunInspectSessionState) {
	if subCmd == 5 {
		s.mohunPageOpen = false
		s.mohunSubView = mohunSubViewMain
		s.clearMohunInspectState()
		return
	}

	target := s.resolveInspectTargetPlayer(state.targetID, state.targetName)
	if resourceID == MohunSoftRight {
		if s.mohunSubView == mohunSubViewDetail {
			if target == nil {
				s.SendFloatingNotice("目标玩家已下线或不存在")
				s.closeMohunInspectPanel()
				return
			}
			s.openMohunInspectView(target, state.subTab)
			return
		}
		s.closeMohunInspectPanel()
		return
	}

	if target == nil {
		s.SendFloatingNotice("目标玩家已下线或不存在")
		s.closeMohunInspectPanel()
		return
	}

	switch resourceID {
	case MohunInspectTabMohun:
		s.openMohunInspectView(target, mohunInspectTabMohunIdx)
	case MohunInspectTabTalisman:
		s.openMohunInspectView(target, mohunInspectTabTalismanIdx)
	case MohunEquipTable:
		cellIdx, actionCode := s.resolveClickedMohunCell(pkt, MohunEquipTable, extra)
		arr := target.EnsureMohun().activeEquipArray(mohunTabPlayerIdx)
		if cellIdx < 0 || cellIdx >= MohunEquipSlotCount || arr[cellIdx] == nil {
			s.SendFloatingNotice("该魔魂佩戴槽位为空")
			return
		}
		if actionCode == 1 {
			s.openMohunDetailPage(arr[cellIdx], true, cellIdx)
		}
	}
}

func (s *GameSession) handleMohunUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil {
		return
	}

	if inspectState, ok := s.getMohunInspectState(); ok {
		s.handleMohunInspectUIForm(pkt, subCmd, resourceID, extra, inspectState)
		return
	}

	if subCmd == 5 {
		s.mohunPageOpen = false
		s.mohunSubView = mohunSubViewMain
		s.mohunSelectedInHunt = false
		s.mohunSelectedInExchange = false
		s.mohunPendingHuntConfirm = false
		s.clearMohunInspectState()
		return
	}

	if resourceID == MohunSoftRight {
		s.mohunPendingHuntConfirm = false
		if s.mohunSubView == mohunSubViewDetail {
			if s.mohunSelectedInHunt {
				s.OpenMohunHuntPage()
				return
			}
			if s.mohunSelectedInExchange {
				s.openMohunExchangePageOn(s.mohunExchangePage)
				return
			}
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
		count, earned, frags, soldExq := s.player.SellAllHuntBag()
		if count == 0 {
			s.sendMohunNotice("猎魔临时背包中没有可卖出的低阶或精品魔魂（仙品魔魂需手动单独卖出）")
			return
		}
		_ = s.SavePlayer()
		ms := s.player.EnsureMohun()
		if soldExq {
			s.sendMohunNotice(fmt.Sprintf("已将临时背包 %d 颗精品魔魂全部卖出，获得魔魂经验 +%d、魔魂碎片 +%d（暂存猎魔背包 %d）", count, earned, frags, ms.HuntFragments))
		} else {
			s.sendMohunNotice(fmt.Sprintf("已将临时背包 %d 份低阶魔魂/经验丹全部卖出，获得魔魂经验 +%d（当前魔魂经验 %d）", count, earned, ms.ExpPool))
		}
		s.refreshMohunHuntInPlace()
		return
	case MohunHuntBtnExtract:
		extractedOrbs, extractedFrags, remainingOrbs, err := s.player.ExtractAllFromHuntBag()
		if err != nil {
			s.sendMohunNotice(err.Error())
			return
		}
		_ = s.SavePlayer()
		var msgParts []string
		if extractedOrbs > 0 {
			msgParts = append(msgParts, fmt.Sprintf("%d 颗魔魂/经验丹", extractedOrbs))
		}
		if extractedFrags > 0 {
			msgParts = append(msgParts, fmt.Sprintf("%d 魔魂碎片", extractedFrags))
		}
		ms := s.player.EnsureMohun()
		if remainingOrbs > 0 || ms.HuntFragments > 0 {
			s.sendMohunNotice(fmt.Sprintf("已提取%s到主背包，主背包已满，临时背包还剩 %d 颗魔魂、%d 碎片", strings.Join(msgParts, "和"), remainingOrbs, ms.HuntFragments))
		} else {
			s.sendMohunNotice(fmt.Sprintf("已将%s全部提取到魔魂主背包", strings.Join(msgParts, "和")))
		}
		s.refreshMohunHuntInPlace()
		return
	case MohunBtnExchange:
		s.openMohunExchangePage()
		return
	case MohunExTable:
		cellIdx, actionCode := s.resolveClickedMohunCell(pkt, MohunExTable, extra)
		catalog := MohunExchangeCatalog()
		catalogIdx := s.mohunExchangePage*MohunExPageSize + cellIdx
		if cellIdx < 0 || cellIdx >= MohunExPageSize || catalogIdx < 0 || catalogIdx >= len(catalog) {
			s.sendMohunNotice("该位置暂无可兑换魔魂")
			return
		}
		s.mohunExchangeSelectedIdx = catalogIdx
		if actionCode == 2 {
			s.performMohunCatalogExchange(catalogIdx)
			return
		}
		s.openMohunExchangeDetailPage(catalogIdx)
		return
	case MohunExPagePrev:
		if s.mohunSubView != mohunSubViewExchange {
			return
		}
		totalPages := MohunExchangeTotalPages()
		if totalPages <= 1 {
			return
		}
		prev := s.mohunExchangePage - 1
		if prev < 0 {
			prev = totalPages - 1
		}
		s.openMohunExchangePageOn(prev)
		return
	case MohunExPageNext:
		if s.mohunSubView != mohunSubViewExchange {
			return
		}
		totalPages := MohunExchangeTotalPages()
		if totalPages <= 1 {
			return
		}
		next := (s.mohunExchangePage + 1) % totalPages
		s.openMohunExchangePageOn(next)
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
		_, orbs, fragCount, fragAmounts := s.buildMohunHuntBagCells()
		if cellIdx < 0 || cellIdx >= MohunHuntBagCapacity {
			s.sendMohunNotice("该临时背包格为空")
			return
		}
		if cellIdx < fragCount {
			ms := s.player.EnsureMohun()
			switch actionCode {
			case 1:
				taken, err := s.player.ExtractHuntFragments(fragAmounts[cellIdx])
				if err != nil {
					s.sendMohunNotice(err.Error())
					return
				}
				_ = s.SavePlayer()
				s.sendMohunNotice(fmt.Sprintf("已提取 %d 魔魂碎片到魔魂主背包（主背包精粹 %d）", taken, ms.Fragments))
				s.refreshMohunHuntInPlace()
			case 4:
				s.sendMohunNotice("魔魂碎片无法卖出，请提取到主背包用于碎片兑换")
			default:
				s.sendMohunNotice(fmt.Sprintf("猎魔暂存魔魂碎片 x%d：提取到主背包后可用于碎片兑换", ms.HuntFragments))
			}
			return
		}
		orb := orbs[cellIdx]
		if orb == nil {
			s.sendMohunNotice("该临时背包格为空")
			return
		}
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
			s.sendMohunNotice(formatMohunHuntSellNotice(sold, expGain, fragGain, s.player.EnsureMohun()))
			s.refreshMohunHuntInPlace()
		default:
			s.openMohunDetailPageFrom(orb, false, -1, true)
		}
		return
	}
}
