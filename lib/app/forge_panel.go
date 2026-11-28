package app

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

// Form 188 装备锻造交互面板与组件编号
const (
	ForgeFormID   int32 = 188
	ForgeFormBase int32 = 188000

	ForgeBagGridTable   int32 = 188005
	ForgeUpperSlotTable int32 = 188006
	ForgeSoftLeft       int32 = 188012
	ForgeSoftRight      int32 = 188013

	ForgeTitleLabel  int32 = 188031
	ForgeSilverLabel int32 = 188036

	ForgeBtnQuality  int32 = 188046
	ForgeBtnEnhance  int32 = 188047
	ForgeBtnAppraise int32 = 188048
	ForgeBtnInspect  int32 = 188049
	ForgeBtnUnload   int32 = 188050

	forgeBagGridCols        = 9
	forgeBagGridRows        = 4
	forgeBagCellsPerPage    = forgeBagGridCols * forgeBagGridRows
	forgeUpperPopupMenuSpec = "升级@1_提升品质@2_鉴定@3_查看@4_取下@5"
	forgeBagPopupMenuSpec   = "放入@1_查看@2"
)

func forgeRel(id int32) int8 {
	return int8(id - ForgeFormBase)
}

func isForgeFormResource(resourceID int32) bool {
	return resourceID == ForgeFormID || (resourceID >= ForgeFormBase && resourceID < ForgeFormBase+1000)
}

// OpenForgeWorkshop 打开装备锻造界面（Form 188），复用原生背包网格风格展示当前随身背包
func (s *GameSession) OpenForgeWorkshop(npcDef *npc.Definition) bool {
	if s == nil || s.player == nil {
		return false
	}

	s.skillPageOpen = false
	s.skillDetailOpen = false
	s.forgePageOpen = true
	s.forgeDetailOpen = false
	s.forgeTab = 0
	s.forgePage = 0
	s.forgeTargetID = 0
	if npcDef != nil && npcDef.ID > 0 {
		s.forgeNPCID = npcDef.ID
	} else {
		s.forgeNPCID = 70038
	}

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(ForgeFormID)
	_ = s.SendPacket(closeOld)

	uiBytes := BuildForgeWorkshopUI()
	zipBytes := ZipStoredBytes("188.ui", uiBytes)

	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(ForgeFormID)
	openPkt.AddByte(2)
	openPkt.AddString(forgeUpperPopupMenuSpec)
	openPkt.AddString(forgeBagPopupMenuSpec)
	_ = s.SendPacket(openPkt)

	_ = s.SendPacket(forgePlainFlagsPacket())
	s.refreshForgeStateInPlace()
	return true
}

// BuildForgeWorkshopUI 构建 Form 188 锻造界面布局，提供升级、提升品质、鉴定、查看属性与取下装备交互
func BuildForgeWorkshopUI() []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	writeUITable(body, ForgeUpperSlotTable, forgeRel(ForgeBtnInspect), forgeRel(ForgeBtnEnhance), forgeRel(ForgeBtnEnhance), forgeRel(ForgeBtnAppraise), 110, 48, 20, 20, []int16{20}, []int8{20}, uiFlagButton)
	widgetCount++

	writeUILabel(body, ForgeBtnEnhance, forgeRel(ForgeUpperSlotTable), forgeRel(ForgeBagGridTable), forgeRel(ForgeBtnAppraise), forgeRel(ForgeBtnQuality), 12, 82, 68, 24, uiFlagButton, "升级")
	widgetCount++
	writeUILabel(body, ForgeBtnQuality, forgeRel(ForgeUpperSlotTable), forgeRel(ForgeBagGridTable), forgeRel(ForgeBtnEnhance), forgeRel(ForgeBtnAppraise), 86, 82, 68, 24, uiFlagButton, "提升品质")
	widgetCount++
	writeUILabel(body, ForgeBtnAppraise, forgeRel(ForgeUpperSlotTable), forgeRel(ForgeBagGridTable), forgeRel(ForgeBtnQuality), forgeRel(ForgeBtnEnhance), 160, 82, 68, 24, uiFlagButton, "鉴定")
	widgetCount++

	writeUILabel(body, ForgeSilverLabel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 20, 122, 200, 18, uiFlagVisible, "银两：0")
	widgetCount++
	writeUILabel(body, ForgeTitleLabel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 20, 144, 200, 18, uiFlagVisible, "名称：")
	widgetCount++

	cols := make([]int16, forgeBagGridCols)
	for i := range cols {
		cols[i] = 18
	}
	rows := make([]int8, forgeBagGridRows)
	for i := range rows {
		rows[i] = 18
	}
	writeUITable(body, ForgeBagGridTable, forgeRel(ForgeBtnQuality), forgeRel(ForgeBtnInspect), uiNoNeighbor, uiNoNeighbor, 39, 174, 162, 72, cols, rows, uiFlagButton)
	widgetCount++

	writeUILabel(body, ForgeBtnInspect, forgeRel(ForgeBagGridTable), forgeRel(ForgeUpperSlotTable), forgeRel(ForgeBtnUnload), forgeRel(ForgeBtnUnload), 17, 254, 84, 24, uiFlagButton, "查看属性")
	widgetCount++
	writeUILabel(body, ForgeBtnUnload, forgeRel(ForgeBagGridTable), forgeRel(ForgeUpperSlotTable), forgeRel(ForgeBtnInspect), forgeRel(ForgeBtnInspect), 140, 254, 84, 24, uiFlagButton, "取下装备")
	widgetCount++

	writeUILabel(body, ForgeSoftLeft, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++
	writeUILabel(body, ForgeSoftRight, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 195, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	writeUIFormHeader(out, ForgeFormBase, 1, SkillFormWidth, SkillFormHeight, forgeRel(ForgeBagGridTable), 12, 13, SkillThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// forgePlainFlagsPacket 仅对纯展示文本开启无框标记，保留表格原生深青线框与白色选中框
func forgePlainFlagsPacket() *protocol.Packet {
	plainLabels := []int32{
		ForgeSilverLabel,
		ForgeTitleLabel,
	}

	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(ForgeFormID)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(int8(len(plainLabels)))
	for _, id := range plainLabels {
		pkt.AddInt(id)
		pkt.AddInt(skillPlainTextFlag)
		pkt.AddInt(1)
	}
	pkt.AddByte(0)
	pkt.AddByte(0)
	return pkt
}

// buildForgeBagGridCells 按背包实际格位排列 9x4 格子，超出一页格位的物品顺序补入空位
func (s *GameSession) buildForgeBagGridCells() [forgeBagCellsPerPage]*Item {
	var grid [forgeBagCellsPerPage]*Item
	if s.player == nil || s.player.Bag == nil {
		return grid
	}

	type overflowEntry struct {
		slot int16
		item *Item
	}
	var overflow []overflowEntry

	s.player.Bag.mu.RLock()
	for slotIdx, it := range s.player.Bag.Slots {
		if it == nil {
			continue
		}
		if slotIdx >= 1 && slotIdx <= forgeBagCellsPerPage {
			grid[slotIdx-1] = it
		} else {
			overflow = append(overflow, overflowEntry{slot: slotIdx, item: it})
		}
	}
	s.player.Bag.mu.RUnlock()

	if len(overflow) > 0 {
		sort.Slice(overflow, func(i, j int) bool {
			return overflow[i].slot < overflow[j].slot
		})
		idx := 0
		for _, entry := range overflow {
			for idx < forgeBagCellsPerPage && grid[idx] != nil {
				idx++
			}
			if idx >= forgeBagCellsPerPage {
				break
			}
			grid[idx] = entry.item
			idx++
		}
	}
	return grid
}

func forgeTitleColorDigit(qualityTier int8) int {
	switch qualityTier {
	case config.QualityGood:
		return 3
	case config.QualityFine:
		return 4
	case config.QualityExquisite:
		return 7
	case config.QualityImmortal:
		return 5
	default:
		return 0
	}
}

func (s *GameSession) refreshForgeStateInPlace() {
	if s.player == nil {
		return
	}

	var selected *Item
	if s.forgeTargetID > 0 {
		if it, _, ok := s.player.FindBagItem(s.forgeTargetID); ok && it != nil {
			selected = it
		} else {
			s.forgeTargetID = 0
		}
	}

	chromePkt := protocol.NewPacket(protocol.OpUITextInjector)
	chromePkt.AddByte(0)
	chromePkt.AddInt(ForgeFormBase)
	chromePkt.AddShort(1)
	chromePkt.AddString("装备锻造_@操作_@返回")
	_ = s.SendPacket(chromePkt)

	upperSpec := "&"
	titleText := "9名称："
	if selected != nil {
		selected.SyncMetaFromTemplate()
		qTier := selected.Quality
		if qTier < config.QualityCommon {
			qTier = config.QualityCommon
		}
		clientProto := config.ClientPrototypeID(selected.TemplateID, qTier)
		upperSpec = fmt.Sprintf("#%d@0@0@%d", clientProto, selected.InstanceID)

		if selected.CanAppraise() {
			idState := "未鉴定"
			if selected.IsIdentified {
				idState = "已鉴定"
			}
			titleText = fmt.Sprintf("%d名称：%s %s(%d级 %s)", forgeTitleColorDigit(qTier), config.QualityTierName(qTier), selected.Name, selected.RequiredLevel, idState)
		} else {
			titleText = fmt.Sprintf("%d名称：%s %s(%d级)", forgeTitleColorDigit(qTier), config.QualityTierName(qTier), selected.Name, selected.RequiredLevel)
		}
	}

	silverText := fmt.Sprintf("9银两：%d", s.player.GetSilver())

	upperPkt := protocol.NewPacket(protocol.OpUITextInjector)
	upperPkt.AddByte(0)
	upperPkt.AddInt(ForgeUpperSlotTable)
	upperPkt.AddShort(1)
	upperPkt.AddString(upperSpec)
	_ = s.SendPacket(upperPkt)

	s.sendForgeLabelText(ForgeSilverLabel, silverText)
	s.sendForgeLabelText(ForgeTitleLabel, titleText)

	grid := s.buildForgeBagGridCells()
	cells := make([]string, forgeBagCellsPerPage)
	for i := 0; i < forgeBagCellsPerPage; i++ {
		it := grid[i]
		if it == nil {
			cells[i] = "&"
			continue
		}
		cProto := it.TemplateID
		if it.Type == ItemTypeEquip || it.Slot != EquipSlotNone {
			it.SyncMetaFromTemplate()
			cProto = config.ClientPrototypeID(it.TemplateID, it.Quality)
		}
		badge := int32(0)
		if it.Count > 1 {
			badge = it.Count
		}
		cells[i] = fmt.Sprintf("#%d@%d@1@%d", cProto, badge, it.InstanceID)
	}

	bagGridPkt := protocol.NewPacket(protocol.OpUITextInjector)
	bagGridPkt.AddByte(0)
	bagGridPkt.AddInt(ForgeBagGridTable)
	bagGridPkt.AddShort(1)
	bagGridPkt.AddString(strings.Join(cells, "_@"))
	_ = s.SendPacket(bagGridPkt)
}

func (s *GameSession) sendForgeNotice(msg string) {
	s.SendSystemNotice(msg)
	s.SendFloatingNotice(msg)
}

func (s *GameSession) sendForgeLabelText(widgetID int32, text string) {
	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	pkt.AddInt(widgetID)
	pkt.AddShort(1)
	pkt.AddString(text)
	_ = s.SendPacket(pkt)
}

// sendForgeItemDetail 下发物品详细信息弹窗（Form 9），展示完整属性与鉴定资质
func (s *GameSession) sendForgeItemDetail(item *Item) {
	if s.player == nil || item == nil {
		return
	}

	var protoID int32
	var desc string
	if item.Type == ItemTypeEquip || item.Slot != EquipSlotNone {
		item.SyncMetaFromTemplate()
		protoID = config.ClientPrototypeID(item.TemplateID, item.Quality)
		if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil {
			desc = tpl.FormatDetailDescriptionFull(item.Quality, item.EnhanceLevel, item.Durability, item.IsIdentified, item.Qualifications)
		} else {
			desc = formatItemFallback(item)
		}
	} else {
		protoID = item.TemplateID
		cnt := item.Count
		if cnt <= 0 {
			cnt = 1
		}
		desc = fmt.Sprintf("%s_*9位置：*0随身_*9数量：*0%d_*9描述：*0随身携带的修行物资", item.Name, cnt)
	}

	resPkt := protocol.NewPacket(protocol.OpItemDetail)
	resPkt.AddByte(1)
	resPkt.AddInt(protoID)
	resPkt.AddString(desc)
	_ = s.SendPacket(resPkt)
}

func (s *GameSession) forgeInspectTarget() {
	if s.forgeTargetID <= 0 {
		s.sendForgeNotice("请先放入装备，或点击下方背包物品选择查看")
		s.refreshForgeStateInPlace()
		return
	}
	it, _, ok := s.player.FindBagItem(s.forgeTargetID)
	if !ok || it == nil {
		s.forgeTargetID = 0
		s.sendForgeNotice("未在背包中找到该装备，请重新放入")
		s.refreshForgeStateInPlace()
		return
	}
	s.sendForgeItemDetail(it)
}

func (s *GameSession) closeForgePage() {
	s.forgePageOpen = false
	s.forgeDetailOpen = false
	s.forgeTargetID = 0

	closePkt := protocol.NewPacket(protocol.OpUIForm)
	closePkt.AddShort(5)
	closePkt.AddInt(ForgeFormID)
	_ = s.SendPacket(closePkt)
}

func forgeQualityCost(item *Item) int64 {
	req := int64(item.RequiredLevel)
	if req <= 0 {
		req = 1
	}
	tier := int64(item.Quality)
	if tier < 1 {
		tier = 1
	}
	return (req*150 + 500) * tier
}

func forgeLevelTierCost(nextTpl *config.EquipmentTemplate) int64 {
	if nextTpl != nil && nextTpl.PriceSilver > 0 {
		return int64(nextTpl.PriceSilver)
	}
	if nextTpl != nil {
		return int64(nextTpl.RequiredLevel)*150 + 500
	}
	return 1000
}

func forgeAppraiseCost(item *Item) int64 {
	req := int64(item.RequiredLevel)
	if req <= 0 {
		req = 1
	}
	return req*50 + 100
}

func (s *GameSession) handleForgeUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil {
		return
	}
	if !s.forgePageOpen {
		s.forgePageOpen = true
	}

	if resourceID == ForgeSoftRight || resourceID == SkillSoftRight {
		s.closeForgePage()
		return
	}

	if resourceID == ForgeSoftLeft {
		if s.forgeTargetID <= 0 {
			s.sendForgeNotice("请先选择背包装备")
			s.refreshForgeStateInPlace()
		} else {
			s.forgeUpgradeLevelTier(s.forgeTargetID)
		}
		return
	}

	switch resourceID {
	case ForgeBagGridTable:
		s.handleForgeBagCellClick(pkt, extra)
	case ForgeUpperSlotTable:
		s.handleForgeUpperBoxClick(pkt, extra)
	case ForgeBtnEnhance:
		s.forgeUpgradeLevelTier(s.forgeTargetID)
	case ForgeBtnQuality:
		s.forgeUpgradeQuality(s.forgeTargetID)
	case ForgeBtnAppraise:
		s.forgeAppraiseItem(s.forgeTargetID)
	case ForgeBtnInspect:
		s.forgeInspectTarget()
	case ForgeBtnUnload:
		s.forgeTargetID = 0
		s.refreshForgeStateInPlace()
	default:
		s.refreshForgeStateInPlace()
	}
}

func (s *GameSession) handleForgeBagCellClick(pkt *protocol.Packet, extra int32) {
	grid := s.buildForgeBagGridCells()
	var selected *Item

	if len(pkt.Elements) >= 9 {
		if cellVal, ok := pkt.GetInteger(8); ok {
			idx := int(cellVal)
			if idx >= 0 && idx < forgeBagCellsPerPage {
				selected = grid[idx]
			}
		}
	}

	if selected == nil && len(pkt.Elements) >= 4 {
		if idVal, ok := pkt.GetInteger(3); ok && idVal > 0 {
			if it, _, found := s.player.FindBagItem(idVal); found {
				selected = it
			}
		}
	}

	if selected == nil && len(pkt.Elements) < 9 && extra >= 0 && int(extra) < forgeBagCellsPerPage {
		selected = grid[int(extra)]
	}

	if selected == nil {
		s.sendForgeNotice("该格子为空")
		s.refreshForgeStateInPlace()
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	if actionCode == 2 {
		s.sendForgeItemDetail(selected)
		return
	}

	if selected.Type != ItemTypeEquip && selected.Slot == EquipSlotNone {
		s.sendForgeNotice("只能放入装备")
		s.refreshForgeStateInPlace()
		return
	}

	s.forgeTargetID = selected.InstanceID
	s.refreshForgeStateInPlace()
}

func (s *GameSession) handleForgeUpperBoxClick(pkt *protocol.Packet, extra int32) {
	if s.forgeTargetID <= 0 {
		s.sendForgeNotice("请先选择背包装备")
		s.refreshForgeStateInPlace()
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	if extra != 0 && actionCode == 0 {
		s.refreshForgeStateInPlace()
		return
	}

	switch actionCode {
	case 1:
		s.forgeUpgradeLevelTier(s.forgeTargetID)
	case 2:
		s.forgeUpgradeQuality(s.forgeTargetID)
	case 3:
		s.forgeAppraiseItem(s.forgeTargetID)
	case 4:
		s.forgeInspectTarget()
	case 5:
		s.forgeTargetID = 0
		s.refreshForgeStateInPlace()
	default:
		s.refreshForgeStateInPlace()
	}
}

func (s *GameSession) forgeUpgradeQuality(instanceID int64) {
	if instanceID <= 0 {
		s.sendForgeNotice("请先选择背包装备")
		s.refreshForgeStateInPlace()
		return
	}
	if _, _, inEquip := s.player.FindEquippedItem(instanceID); inEquip {
		s.sendForgeNotice("仅限背包中的装备可提升品质，请先卸下")
		s.refreshForgeStateInPlace()
		return
	}
	item, _, ok := s.player.FindBagItem(instanceID)
	if !ok || item == nil {
		s.sendForgeNotice("未在背包中找到该装备，请重新放入")
		s.forgeTargetID = 0
		s.refreshForgeStateInPlace()
		return
	}

	item.SyncMetaFromTemplate()
	if item.Quality >= config.QualityImmortal {
		s.sendForgeNotice(fmt.Sprintf("%s 已达仙品最高品质", item.Name))
		s.refreshForgeStateInPlace()
		return
	}

	cost := forgeQualityCost(item)
	if !s.player.DeductSilver(cost) {
		s.sendForgeNotice(fmt.Sprintf("银两不足，提升 %s 品质需要 %d 两", item.Name, cost))
		s.refreshForgeStateInPlace()
		return
	}

	upgraded, _, newQ, err := s.player.UpgradeItemQuality(instanceID)
	if err != nil {
		s.player.AddSilver(cost)
		s.sendForgeNotice(err.Error())
		s.refreshForgeStateInPlace()
		return
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	s.sendForgeNotice(fmt.Sprintf("%s 品质提升为 %s", upgraded.Name, config.QualityTierName(newQ)))
	s.refreshForgeStateInPlace()
}

func (s *GameSession) forgeUpgradeLevelTier(instanceID int64) {
	if instanceID <= 0 {
		s.sendForgeNotice("请先选择背包装备")
		s.refreshForgeStateInPlace()
		return
	}
	if _, _, inEquip := s.player.FindEquippedItem(instanceID); inEquip {
		s.sendForgeNotice("仅限背包中的装备可升级，请先卸下")
		s.refreshForgeStateInPlace()
		return
	}
	item, _, ok := s.player.FindBagItem(instanceID)
	if !ok || item == nil {
		s.sendForgeNotice("未在背包中找到该装备，请重新放入")
		s.forgeTargetID = 0
		s.refreshForgeStateInPlace()
		return
	}

	item.SyncMetaFromTemplate()
	tpl, hasTpl := config.GetEquipmentTemplate(item.TemplateID)
	if !hasTpl || tpl == nil {
		s.sendForgeNotice(fmt.Sprintf("%s 暂不支持升级", item.Name))
		s.refreshForgeStateInPlace()
		return
	}

	nextTpl, hasNext := config.FindNextLevelTemplate(tpl, s.player.SectCode)
	if !hasNext || nextTpl == nil {
		s.sendForgeNotice(fmt.Sprintf("%s 已是最高等级装备", item.Name))
		s.refreshForgeStateInPlace()
		return
	}

	cost := forgeLevelTierCost(nextTpl)
	if !s.player.DeductSilver(cost) {
		s.sendForgeNotice(fmt.Sprintf("银两不足，升级至 %d级 %s 需要 %d 两", nextTpl.RequiredLevel, nextTpl.Name, cost))
		s.refreshForgeStateInPlace()
		return
	}

	upgraded, oldName, newReqLvl, err := s.player.UpgradeItemLevelTier(instanceID)
	if err != nil {
		s.player.AddSilver(cost)
		s.sendForgeNotice(err.Error())
		s.refreshForgeStateInPlace()
		return
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	s.sendForgeNotice(fmt.Sprintf("升级成功！%s 升至 %d级 %s", oldName, newReqLvl, upgraded.Name))
	s.refreshForgeStateInPlace()
}

func (s *GameSession) forgeAppraiseItem(instanceID int64) {
	if instanceID <= 0 {
		s.sendForgeNotice("请先选择背包装备")
		s.refreshForgeStateInPlace()
		return
	}
	if _, _, inEquip := s.player.FindEquippedItem(instanceID); inEquip {
		s.sendForgeNotice("仅限背包中的装备可鉴定，请先卸下")
		s.refreshForgeStateInPlace()
		return
	}
	item, _, ok := s.player.FindBagItem(instanceID)
	if !ok || item == nil {
		s.sendForgeNotice("未在背包中找到该装备，请重新放入")
		s.forgeTargetID = 0
		s.refreshForgeStateInPlace()
		return
	}

	item.SyncMetaFromTemplate()
	if !item.CanAppraise() {
		s.sendForgeNotice("羽翼类装备无法鉴定")
		s.refreshForgeStateInPlace()
		return
	}
	cost := forgeAppraiseCost(item)
	if !s.player.DeductSilver(cost) {
		s.sendForgeNotice(fmt.Sprintf("银两不足，鉴定 %s 需要 %d 两", item.Name, cost))
		s.refreshForgeStateInPlace()
		return
	}

	appraised, quals, err := s.player.AppraiseBagItem(instanceID)
	if err != nil {
		s.player.AddSilver(cost)
		s.sendForgeNotice(err.Error())
		s.refreshForgeStateInPlace()
		return
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()

	if len(quals) > 0 {
		parts := make([]string, 0, len(quals))
		for _, q := range quals {
			parts = append(parts, fmt.Sprintf("%s %s +%d%%", q.StatName, q.TierName, q.Percent))
		}
		s.sendForgeNotice(fmt.Sprintf("鉴定成功！%s 资质：%s", appraised.Name, strings.Join(parts, "，")))
	} else {
		s.sendForgeNotice(fmt.Sprintf("鉴定完成！%s 已激活属性资质", appraised.Name))
	}
	s.refreshForgeStateInPlace()
}
