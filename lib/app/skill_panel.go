package app

import (
	"fmt"

	"tw_wind/config"
	"tw_wind/lib/protocol"
)

func isSkillPageResource(resourceID int32) bool {
	if resourceID == SkillListFormID || resourceID == SkillMenuResource {
		return true
	}
	return resourceID >= 187000 && resourceID <= 187075
}

func skillTableRowIndex(resourceID, extra int32) (int, bool) {
	if resourceID != SkillListTable {
		return -1, false
	}
	row := int(extra - int32(SkillTableRowToken))
	if row < 0 || row > 4 {
		return -1, false
	}
	return row, true
}

func skillRowIndex(resourceID int32) (int, bool) {
	if resourceID >= SkillRowHitBase && resourceID < SkillRowHitBase+5 {
		return int(resourceID - SkillRowHitBase), true
	}
	if resourceID < SkillRowWidgetBase || resourceID >= SkillRowHitBase {
		return -1, false
	}
	row := int((resourceID - SkillRowWidgetBase) / 4)
	if row < 0 || row > 4 {
		return -1, false
	}
	return row, true
}

// ensureCharacterSkills 确保当前玩家身上已加载门派初始技能
func (s *GameSession) ensureCharacterSkills() bool {
	if s.player == nil {
		return false
	}
	p := s.player
	if p.Skills.Skills == nil {
		p.Skills.Skills = make(map[int32]*LearnedSkill)
	}

	sect := int(p.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}
	defaults := DefaultLearnedSkillsForSect(sect)
	changed := false
	for _, sk := range defaults {
		if _, exists := p.Skills.Skills[sk.SkillID]; !exists {
			foundByName := false
			for _, existing := range p.Skills.Skills {
				if existing != nil && existing.Name == sk.Name {
					foundByName = true
					break
				}
			}
			if !foundByName {
				p.Skills.Skills[sk.SkillID] = sk
				changed = true
			}
		}
	}

	if changed && GlobalStore != nil {
		if rec, err := p.ToRecord(); err == nil {
			if err := GlobalStore.SaveCharacter(rec); err == nil {
				p.Revision = rec.Revision
			}
		}
	}
	return changed
}

// characterSkillDisplayRows 获取指定门派、标签与分页下的完整视图数据
func (s *GameSession) characterSkillDisplayRows(sectCode, tab, page int) []SkillDisplayRow {
	catalogRows := SkillListRows(sectCode, tab, page)
	if len(catalogRows) == 0 {
		return nil
	}
	rows := make([]SkillDisplayRow, len(catalogRows))
	for i, cat := range catalogRows {
		level := int16(1)
		canToggle := cat.CanToggle
		isToggled := false

		if s.player != nil && s.player.Skills.Skills != nil {
			for _, sk := range s.player.Skills.Skills {
				if sk.Name == cat.Name || sk.Name == cat.ShownName() {
					level = sk.Level
					if sk.AutoCast {
						isToggled = true
					}
					break
				}
			}
		}

		if s.activeToggleSkill != "" && cat.Name == s.activeToggleSkill {
			isToggled = true
		}

		rows[i] = SkillDisplayRow{
			Name:        cat.Name,
			Level:       level,
			MaxLevel:    cat.MaxLevel,
			IconID:      cat.IconID,
			DisplayName: cat.ShownName(),
			CanToggle:   canToggle,
			IsToggled:   isToggled,
		}
	}
	return rows
}

// sendCharacterSkillList 下发角色已掌握招式列表（OpCode 1103 SubCmd 16/14/0）
func (s *GameSession) sendCharacterSkillList() {
	if s.player == nil {
		return
	}
	s.ensureCharacterSkills()

	sect := int(s.player.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}

	type fullSkillRecord struct {
		name         string
		clientID     int32
		level        int16
		iconID       int32
		resourceType int8
		cost         int32
		category     int8
		kind         int8
		autoCast     bool
		group        int8
	}

	records := make([]fullSkillRecord, 0)
	pageCount := SkillListPageCount(sect, SkillListTabMenJi)
	for page := 0; page < pageCount; page++ {
		catalogRows := SkillListRows(sect, SkillListTabMenJi, page)
		for idx, cat := range catalogRows {
			clientID := ResolveSkillClientID(sect, SkillListTabMenJi, page, idx, cat.Name)
			lvl := int16(1)
			autoCast := false
			if sk, ok := s.player.Skills.Skills[clientID]; ok {
				lvl = sk.Level
				autoCast = sk.AutoCast
			} else {
				for _, skVal := range s.player.Skills.Skills {
					if skVal.Name == cat.Name {
						lvl = skVal.Level
						autoCast = skVal.AutoCast
						break
					}
				}
			}

			kind := int8(21)
			group := int8(0)
			cost := int32(1202)
			if cat.CanToggle {
				group = 1
				kind = 11
			}
			if logic := config.GetSkillLogic(cat.Name); logic != nil {
				if logic.Scope == config.SkillScopeAlly || logic.Scope == config.SkillScopeSelf || (logic.Buff != nil && logic.Formula.EffectType == 0) {
					group = 1
				}
				kind = config.DetermineSkillKind(logic)
				if logic.CostMP > 0 {
					cost = logic.CostMP*10 + 2
				}
			}

			records = append(records, fullSkillRecord{
				name:         cat.ShownName(),
				clientID:     clientID,
				level:        lvl,
				iconID:       cat.IconID,
				resourceType: 0,
				cost:         cost,
				category:     6,
				kind:         kind,
				autoCast:     autoCast,
				group:        group,
			})
		}
	}

	appendSkill := func(pkt *protocol.Packet, rec fullSkillRecord) {
		autoVal := int8(0)
		if rec.autoCast {
			autoVal = 1
		}
		pkt.AddString(rec.name)
		pkt.AddInt(rec.clientID)
		pkt.AddByte(int8(rec.level))
		pkt.AddInt(0)
		pkt.AddInt(rec.iconID)
		pkt.AddByte(rec.resourceType)
		pkt.AddInt(rec.cost)
		pkt.AddByte(rec.category)
		pkt.AddByte(rec.kind)
		pkt.AddByte(0)
		pkt.AddByte(autoVal)
		pkt.AddByte(0)
		pkt.AddByte(rec.group)
	}

	// 1103 SubCmd 16 角色全套已习得技能列表
	pkt16 := protocol.NewPacket(protocol.OpSkillPacket)
	pkt16.AddByte(16)
	pkt16.AddByte(int8(len(records)))
	for _, rec := range records {
		appendSkill(pkt16, rec)
	}
	_ = s.SendPacket(pkt16)

	if len(records) > 0 {
		// 1103 SubCmd 14 角色战斗招式快捷栏
		pkt14 := protocol.NewPacket(protocol.OpSkillPacket)
		pkt14.AddByte(14)
		pkt14.AddByte(int8(len(records)))
		for _, rec := range records {
			appendSkill(pkt14, rec)
		}
		_ = s.SendPacket(pkt14)
	}
}

// sendSkillListUI 下发 Form 187 技能面板二进制界面（OpCode 1407 SubCmd 44）
func (s *GameSession) sendSkillListUI() {
	sect := int(s.player.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}
	pageCount := SkillListPageCount(sect, s.skillListTab)
	rows := s.characterSkillDisplayRows(sect, s.skillListTab, s.skillListPage)
	uiBytes := BuildSkillListUI(rows, s.skillListPage, s.skillListTab, pageCount)
	zipBytes := ZipStoredBytes("187.ui", uiBytes)

	pkt := protocol.NewPacket(protocol.OpMapAssets)
	pkt.AddByte(44)
	pkt.AddByte(0)
	pkt.AddBytes(zipBytes)
	_ = s.SendPacket(pkt)
}

// sendSkillListChrome 下发技能面板文字动态排版（OpCode 2500 与 1608/2）
func (s *GameSession) sendSkillListChrome() {
	sect := int(s.player.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}
	pageCount := SkillListPageCount(sect, s.skillListTab)
	rows := s.characterSkillDisplayRows(sect, s.skillListTab, s.skillListPage)

	_ = s.SendPacket(SkillChromePacket(SkillListChromeText(s.skillListPage, pageCount)))

	if len(rows) > 0 {
		_ = s.SendPacket(SkillTableFillPacket(rows))
	}

	_ = s.SendPacket(SkillNamePlainPacket(len(rows)))

	if len(rows) > 0 {
		_ = s.SendPacket(SkillIconShowPacket(len(rows)))
	}
}

// openSkillPage 打开 Form 187 技能面板
func (s *GameSession) openSkillPage() {
	s.ensureCharacterSkills()
	s.forgePageOpen = false
	s.forgeDetailOpen = false
	s.skillListTab = 0
	s.skillListPage = 0
	s.skillPageOpen = true
	s.skillDetailOpen = false
	s.skillDetailRow = 0

	s.sendCharacterSkillList()
	s.sendSkillListUI()

	openForm := protocol.NewPacket(protocol.OpUIForm)
	openForm.AddShort(1)
	openForm.AddInt(SkillListFormID)
	openForm.AddByte(0)
	_ = s.SendPacket(openForm)

	s.sendSkillListChrome()
}

// rebuildSkillPage 切换标签页或翻页时重绘 Form 187 技能面板
func (s *GameSession) rebuildSkillPage() {
	s.skillPageOpen = true
	s.skillDetailOpen = false

	s.sendCharacterSkillList()

	refreshPkt := protocol.NewPacket(protocol.OpUIForm)
	refreshPkt.AddShort(5)
	refreshPkt.AddInt(SkillListFormID)
	_ = s.SendPacket(refreshPkt)

	s.sendSkillListUI()

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(SkillListFormID)
	openPkt.AddByte(0)
	_ = s.SendPacket(openPkt)

	s.sendSkillListChrome()
}

// closeSkillPage 关闭 Form 187 技能面板
func (s *GameSession) closeSkillPage() {
	s.skillPageOpen = false
	s.skillDetailOpen = false

	closePkt := protocol.NewPacket(protocol.OpUIForm)
	closePkt.AddShort(5)
	closePkt.AddInt(SkillListFormID)
	_ = s.SendPacket(closePkt)
}

// openSkillDetail 打开指定行技能的详情说明弹窗
func (s *GameSession) openSkillDetail(row int) {
	sect := int(s.player.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}
	rows := s.characterSkillDisplayRows(sect, s.skillListTab, s.skillListPage)
	if row < 0 || row >= len(rows) {
		return
	}

	s.skillPageOpen = true
	s.skillDetailOpen = true
	s.skillDetailRow = row

	curRow := rows[row]
	effect := "【道法神通】威力无穷，施放后产生强大威力"
	if curRow.CanToggle {
		statusStr := "已关闭"
		if curRow.IsToggled {
			statusStr = "已开启（战斗自动生效）"
		}
		effect = "【常驻技能】状态：" + statusStr
	}

	nextEffect := "提升招式命中与法术威力"
	if curRow.MaxLevel > 0 && curRow.Level >= curRow.MaxLevel {
		nextEffect = "已达到最高等级"
	}

	view := SkillDetailView{
		Name:       curRow.ShownName(),
		IconID:     curRow.IconID,
		Level:      curRow.Level,
		Effect:     effect,
		ReqLevel:   fmt.Sprintf("%d 级", curRow.Level+1),
		ReqSect:    s.player.SectName(),
		ReqSilver:  fmt.Sprintf("%d 两", int32(curRow.Level)*500+200),
		ReqCult:    fmt.Sprintf("%d 点", int32(curRow.Level)*100+50),
		NextEffect: nextEffect,
		CanToggle:  curRow.CanToggle,
		IsToggled:  curRow.IsToggled,
	}

	refreshPkt := protocol.NewPacket(protocol.OpUIForm)
	refreshPkt.AddShort(5)
	refreshPkt.AddInt(SkillListFormID)
	_ = s.SendPacket(refreshPkt)

	uiBytes := BuildSkillDetailUI(view)
	zipBytes := ZipStoredBytes("187.ui", uiBytes)

	pkt := protocol.NewPacket(protocol.OpMapAssets)
	pkt.AddByte(44)
	pkt.AddByte(0)
	pkt.AddBytes(zipBytes)
	_ = s.SendPacket(pkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(SkillListFormID)
	openPkt.AddByte(0)
	_ = s.SendPacket(openPkt)

	_ = s.SendPacket(SkillChromePacket(SkillDetailChromeText()))
}

// closeSkillDetail 关闭技能详情弹窗并返回技能列表
func (s *GameSession) closeSkillDetail() {
	s.skillDetailOpen = false
	s.rebuildSkillPage()
}

// handleSkillDetailClick 处理详情界面按钮点击（升一级、升满级、设为开启/关闭）
func (s *GameSession) handleSkillDetailClick(resourceID int32) {
	sect := int(s.player.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}
	rows := s.characterSkillDisplayRows(sect, s.skillListTab, s.skillListPage)
	if s.skillDetailRow < 0 || s.skillDetailRow >= len(rows) {
		return
	}
	row := rows[s.skillDetailRow]

	switch resourceID {
	case SkillDetailToggle:
		if row.CanToggle {
			s.toggleSkillSwitch(row.Name)
			s.openSkillDetail(s.skillDetailRow)
		}
	case SkillDetailUpgrade:
		s.upgradeSkill(row.Name, 1, row.MaxLevel)
		s.openSkillDetail(s.skillDetailRow)
	case SkillDetailUpgradeMax:
		s.upgradeSkillToMax(row.Name, row.MaxLevel)
		s.openSkillDetail(s.skillDetailRow)
	}
}

// toggleSkillSwitch 切换常驻技能的启闭状态
func (s *GameSession) toggleSkillSwitch(skillName string) {
	if s.activeToggleSkill == skillName {
		s.activeToggleSkill = ""
		s.SendSystemNotice(fmt.Sprintf("已关闭【%s】", skillName))
	} else {
		s.activeToggleSkill = skillName
		s.SendSystemNotice(fmt.Sprintf("已开启【%s】（进入战斗自动生效，不占回合）", skillName))
	}

	if s.player != nil && s.player.Skills.Skills != nil {
		for _, sk := range s.player.Skills.Skills {
			if IsSkillToggleable(sk.Name) {
				sk.AutoCast = (sk.Name == s.activeToggleSkill)
			}
		}
		_ = s.SavePlayer()
	}
	s.sendCharacterSkillList()
	if s.battle != nil && s.battle.active && s.activeToggleSkill != "" {
		if s.battle.spar != nil {
			if logic := config.GetSkillLogic(s.activeToggleSkill); logic != nil {
				lvl, _ := s.LookupLearnedSkillLevel(s.activeToggleSkill, logic.ClientID)
				if lvl <= 0 {
					lvl = 1
				}
				s.battle.spar.ApplyToggleSkill(s, s.activeToggleSkill, logic, lvl)
			}
		} else {
			s.applyStartOfBattleToggleSkill()
		}
	}
}

// upgradeSkill 为指定技能提升等级
func (s *GameSession) upgradeSkill(skillName string, addLevel, maxLevel int16) {
	if maxLevel <= 0 {
		maxLevel = 10
	}
	var target *LearnedSkill
	for _, sk := range s.player.Skills.Skills {
		if sk.Name == skillName {
			target = sk
			break
		}
	}

	if target == nil {
		target = &LearnedSkill{
			SkillID:   int32(110000 + len(s.player.Skills.Skills) + 1),
			Name:      skillName,
			Level:     1,
			CostType:  0,
			CostValue: 15,
		}
		s.player.Skills.Skills[target.SkillID] = target
	}

	if target.Level >= maxLevel {
		s.SendSystemNotice(fmt.Sprintf("【%s】已达到最高等级（%d级），无法继续升级", skillName, maxLevel))
		return
	}

	target.Level += addLevel
	if target.Level > maxLevel {
		target.Level = maxLevel
	}

	_ = s.SavePlayer()

	s.sendCharacterSkillList()
	s.SendSystemNotice(fmt.Sprintf("招式【%s】研习精进，已提升至 %d 级！", skillName, target.Level))
}

// upgradeSkillToMax 为指定技能直接升至满级
func (s *GameSession) upgradeSkillToMax(skillName string, maxLevel int16) {
	if maxLevel <= 0 {
		maxLevel = 10
	}
	var target *LearnedSkill
	for _, sk := range s.player.Skills.Skills {
		if sk.Name == skillName {
			target = sk
			break
		}
	}

	if target == nil {
		target = &LearnedSkill{
			SkillID:   int32(110000 + len(s.player.Skills.Skills) + 1),
			Name:      skillName,
			Level:     1,
			CostType:  0,
			CostValue: 15,
		}
		s.player.Skills.Skills[target.SkillID] = target
	}

	if target.Level >= maxLevel {
		s.SendSystemNotice(fmt.Sprintf("【%s】已达到最高等级（%d级），无法继续升级", skillName, maxLevel))
		return
	}

	target.Level = maxLevel

	_ = s.SavePlayer()

	s.sendCharacterSkillList()
	s.SendSystemNotice(fmt.Sprintf("招式【%s】已领悟至大圆满（%d级）！", skillName, maxLevel))
}

// applySkillPageClick 处理翻页与标签页切换
func (s *GameSession) applySkillPageClick(resourceID int32) bool {
	sect := int(s.player.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}
	nextTab := s.skillListTab
	nextPage := s.skillListPage
	pageCount := SkillListPageCount(sect, s.skillListTab)

	switch resourceID {
	case SkillTabMenJi:
		nextTab, nextPage = SkillListTabMenJi, 0
	case SkillTabMenXiu:
		nextTab, nextPage = SkillListTabMenXiu, 0
	case SkillTabTongXiu:
		nextTab, nextPage = SkillListTabTongXiu, 0
	case SkillTabLife:
		nextTab, nextPage = SkillListTabLife, 0
	case SkillPagePrev:
		if nextPage > 0 {
			nextPage--
		}
	case SkillPageNext:
		if nextPage < pageCount-1 {
			nextPage++
		}
	default:
		return false
	}

	if nextTab != s.skillListTab {
		newPageCount := SkillListPageCount(sect, nextTab)
		if nextPage >= newPageCount {
			nextPage = 0
		}
	}

	if nextTab == s.skillListTab && nextPage == s.skillListPage {
		return false
	}

	s.skillListTab = nextTab
	s.skillListPage = nextPage
	return true
}

// handleSkillStatusClick 处理技能行常驻开关点击
func (s *GameSession) handleSkillStatusClick(row int) {
	sect := int(s.player.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}
	rows := s.characterSkillDisplayRows(sect, s.skillListTab, s.skillListPage)
	if row < 0 || row >= len(rows) {
		return
	}
	clicked := rows[row]
	if clicked.CanToggle {
		s.toggleSkillSwitch(clicked.Name)
		s.rebuildSkillPage()
		return
	}
	s.openSkillDetail(row)
}

// handleSkillActionLeftClick 处理左功能键（操作）触发
func (s *GameSession) handleSkillActionLeftClick() {
	sect := int(s.player.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}
	rows := s.characterSkillDisplayRows(sect, s.skillListTab, s.skillListPage)
	for _, r := range rows {
		if r.CanToggle {
			s.toggleSkillSwitch(r.Name)
			s.rebuildSkillPage()
			return
		}
	}
	if len(rows) > 0 {
		s.openSkillDetail(0)
	}
}

// handleSkillAutoToggle 响应客户端招式自动施放勾选（OpCode 1103 SubCmd 12/13）
func (s *GameSession) handleSkillAutoToggle(pkt *protocol.Packet) {
	if len(pkt.Elements) < 3 {
		return
	}
	subCmd, _ := pkt.GetInteger(0)
	var clientID int64
	var enabledVal int64
	var ok1, ok2 bool
	if subCmd == 13 && len(pkt.Elements) >= 4 {
		clientID, ok1 = pkt.GetInteger(2)
		enabledVal, ok2 = pkt.GetInteger(3)
	} else {
		clientID, ok1 = pkt.GetInteger(1)
		enabledVal, ok2 = pkt.GetInteger(2)
	}
	if !ok1 || !ok2 {
		return
	}

	s.ensureCharacterSkills()
	enabled := enabledVal == 1
	cid := int32(clientID)

	var target *LearnedSkill
	if s.player != nil && s.player.Skills.Skills != nil {
		if sk, ok := s.player.Skills.Skills[cid]; ok {
			target = sk
		} else if logic := config.GetSkillLogicByID(cid); logic != nil {
			for _, sk := range s.player.Skills.Skills {
				if sk != nil && sk.Name == logic.Name {
					target = sk
					break
				}
			}
		}

		if target != nil {
			if IsSkillToggleable(target.Name) {
				if enabled {
					s.activeToggleSkill = target.Name
				} else if s.activeToggleSkill == target.Name {
					s.activeToggleSkill = ""
				}
				for _, sk := range s.player.Skills.Skills {
					if sk != nil && IsSkillToggleable(sk.Name) {
						sk.AutoCast = (sk.Name == s.activeToggleSkill)
					}
				}
			} else {
				if enabled {
					for _, sk := range s.player.Skills.Skills {
						if sk != nil && !IsSkillToggleable(sk.Name) {
							sk.AutoCast = false
						}
					}
				}
				target.AutoCast = enabled
			}
			_ = s.SavePlayer()
		}
	}

	resp := protocol.NewPacket(protocol.OpSkillPacket)
	resp.AddByte(12)
	resp.AddInt(cid)
	resp.AddByte(int8(enabledVal))
	_ = s.SendPacket(resp)

	if s.battle != nil && s.battle.active {
		s.onBattleAutoSkillUpdated(cid, enabled)
	}
}

// handleSkillPacket 分发技能相关网络封包（OpCode 1103）
func (s *GameSession) handleSkillPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil || pkt == nil || len(pkt.Elements) == 0 {
		return
	}

	subCmd, ok := pkt.GetInteger(0)
	if !ok {
		return
	}

	switch subCmd {
	case 12, 13:
		s.handleSkillAutoToggle(pkt)
	case 15:
		s.openSkillPage()
	}
}

// handleUIForm 分发动态 UI 交互请求（OpCode 1608）
func (s *GameSession) handleUIForm(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil || pkt == nil || len(pkt.Elements) < 2 {
		return
	}

	subCmdVal, ok1 := pkt.GetInteger(0)
	resIDVal, ok2 := pkt.GetInteger(1)
	if !ok1 || !ok2 {
		return
	}
	subCmd := int32(subCmdVal)
	resourceID := int32(resIDVal)

	extra := int32(0)
	if len(pkt.Elements) >= 3 {
		if ex, ok := pkt.GetInteger(2); ok {
			extra = int32(ex)
		}
	}

	if subCmd == 5 {
		if resourceID == ForgeFormID || resourceID == ForgeFormBase {
			s.forgePageOpen = false
			s.forgeDetailOpen = false
			s.forgeTargetID = 0
			return
		}
		s.skillPageOpen = false
		s.skillDetailOpen = false
		return
	}

	if resourceID == SkillMenuResource {
		s.openSkillPage()
		return
	}

	if isForgeFormResource(resourceID) || (s.forgePageOpen && !isSkillPageResource(resourceID)) {
		s.handleForgeUIForm(pkt, subCmd, resourceID, extra)
		return
	}

	if resourceID == SkillSoftRight {
		if s.skillDetailOpen {
			s.closeSkillDetail()
			return
		}
		s.closeSkillPage()
		return
	}

	if s.skillPageOpen {
		if s.skillDetailOpen {
			s.handleSkillDetailClick(resourceID)
			return
		}
		if row, ok := skillTableRowIndex(resourceID, extra); ok {
			s.openSkillDetail(row)
			return
		}
		if row, ok := skillRowIndex(resourceID); ok {
			s.handleSkillStatusClick(row)
			return
		}
		if resourceID == SkillSoftLeft {
			s.handleSkillActionLeftClick()
			return
		}
		if s.applySkillPageClick(resourceID) {
			s.rebuildSkillPage()
			return
		}
		s.sendCharacterSkillList()
		return
	}

	if isSkillPageResource(resourceID) {
		s.openSkillPage()
	}
}

