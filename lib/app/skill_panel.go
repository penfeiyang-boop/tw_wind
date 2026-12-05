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

	store := GlobalStore
	if changed && store != nil {
		if rec, err := p.ToRecord(); err == nil {
			if err := store.SaveCharacter(rec); err == nil {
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

// sendCharacterSkillList 下发角色已掌握招式列表（OpCode 1103 SubCmd 16/0/14）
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

	// 1103 SubCmd 16 角色特技与法宝分组列表（写入客户端 s.a.g 与 s.a.h）
	pkt16 := protocol.NewPacket(protocol.OpSkillPacket)
	pkt16.AddByte(16)
	pkt16.AddByte(int8(len(records)))
	for _, rec := range records {
		appendSkill(pkt16, rec)
	}
	_ = s.SendPacket(pkt16)

	if len(records) > 0 {
		// 1103 SubCmd 0 逐条刷新角色战斗主动技能列表（客户端 count==1 时按 SkillID 原地覆盖 ax.p，避免重复追加）
		for _, rec := range records {
			pkt0 := protocol.NewPacket(protocol.OpSkillPacket)
			pkt0.AddByte(0)
			pkt0.AddByte(1)
			appendSkill(pkt0, rec)
			_ = s.SendPacket(pkt0)
		}

		// 1103 SubCmd 14 辅助招式选择列表（写入客户端 ax.t）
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
	s.wuhunPageOpen = false
	s.wuhunSubView = wuhunSubViewMain
	s.mohunPageOpen = false
	s.mohunSubView = mohunSubViewMain
	s.advancedPageOpen = false
	s.seePlayerPageOpen = false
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

var skillDescriptionTable = map[string]string{
	"御剑诀":  "御使飞剑直击敌方单个目标，造成凌厉物理剑伤。",
	"万剑归宗": "召唤万千飞剑齐落，对敌方至多5个目标造成群体剑气伤害。",
	"剑气纵横": "催动护身剑气激荡而出，重创近身之敌。",
	"仙剑护体": "开战后自动运转护体剑罡，为己方全员提供减伤与灵力守护。",
	"人剑合一": "凝剑气于一瞬间爆发，追求极致穿透杀伤。",
	"无双突":  "疾驰突刺敌方单体目标，造成高额物理穿刺伤害。",
	"横扫千军": "挥舞长兵横扫千军之势，猛烈打击敌方目标。",
	"威震四方": "震荡真气横扫敌方至多5个目标，威慑四方。",
	"丧魂斩":  "隐匿身形暴起一斩，对敌方单体造成凌厉物理重击。",
	"百步穿杨": "百步之外张弓连射敌方单体，箭矢精准致命。",
	"乘风破浪": "借风势催动箭雨破浪而出，攻击敌方多个目标。",
	"漫天星雨": "万箭化作星雨倾泻而下，同时打击敌方至多5个目标。",
	"三昧真火": "凝聚三昧真火灼烧敌方单体，造成炽烈法术伤害。",
	"天火燎原": "唤动天火焚烧敌阵全体，造成范围法术灼伤。",
	"九天神雷": "引九霄神雷劈落，对敌方至多5个目标造成雷系法伤。",
	"雷霆万钧": "汇聚雷霆万钧之力轰击敌方单体，爆发极高雷系法伤。",
	"飞仙护体": "开启后全队获得仙灵护体，兼顾减伤与每回合气血恢复。",
	"雷神护体": "开启后全队受雷神庇佑，显著提升法术攻击与法术暴击。",
	"海纳百川": "运转柔和水元灵气，大幅恢复己方单个目标的气血。",
	"烈风舞":  "卷起狂风袭扰敌方至多5个目标，造成范围风系法伤。",
	"如沐春风": "指定驱散己方1个目标所有不良状态，一定几率额外驱散己方其他目标所有不良状态。",
	"三花聚顶": "汇聚三花灵韵润泽己方至多5个目标，群体恢复大量气血。",
	"甘露咒":  "引天地甘露垂降，瞬间为己方单个目标回复丰沛生命。",
	"裂地咒":  "裂地催动土石重压敌方单体，造成强力土系法术伤害。",
	"飞沙走石": "卷动飞沙走石席卷敌阵多个目标，造成群体法术伤害。",
	"冥王暴杀": "引冥府杀意轰击敌方至多5个目标，造成毁灭法伤。",
	"气冲霄汉": "催动浩然灵气直贯敌方单体，造成凌厉法术打击。",
	"风卷残云": "卷起霜风横扫敌方3个目标，造成范围法术伤害。",
	"莹雪追风": "凝聚寒雪追风而出，打击敌方4个目标。",
	"灵动九天": "开启后全队身染灵韵，稳定提升法术输出与抗性。",
	"强身术":  "夯实周身筋骨底蕴，永久提升气血上限。",
	"冥想法":  "静心凝神吐纳灵气，永久拓展法力上限。",
	"遁地术":  "施展土行遁法，瞬间传回门派或安全区域。",
	"炼药术":  "研习草木丹方与火候，提升炼制各类丹药的品质。",
	"烹饪术":  "精通佳肴烹调之法，产出恢复生命与法力的美食。",
	"锻造术":  "锤炼神兵宝甲的根基技艺，助力打造高阶神装。",
}

func resolveSkillDescription(name string, tab int, logic *config.SkillLogic, canToggle bool) string {
	if desc, ok := skillDescriptionTable[name]; ok {
		return desc
	}
	if logic != nil {
		targetText := "单体目标"
		switch logic.TargetMode {
		case config.SkillTargetMulti:
			if logic.TargetCount > 1 {
				targetText = fmt.Sprintf("%d个目标", logic.TargetCount)
			} else {
				targetText = "多个目标"
			}
		case config.SkillTargetAll:
			targetText = "全体目标"
		case config.SkillTargetRandom:
			targetText = "随机目标"
		}
		if logic.Buff != nil && logic.Formula.EffectType == 0 {
			if canToggle || logic.Buff.IsPermanent {
				return fmt.Sprintf("开启后于战斗中自动生效，持续强化己方%s作战能力。", targetText)
			}
			return fmt.Sprintf("施加持续增益状态，强化己方%s战斗属性。", targetText)
		}
		switch logic.Formula.EffectType {
		case config.EffectTypePhysicalDamage:
			return fmt.Sprintf("消耗%d法力攻击敌方%s，造成物理伤害。", logic.CostMP, targetText)
		case config.EffectTypeMagicalDamage:
			return fmt.Sprintf("消耗%d法力施法攻击敌方%s，造成法术伤害。", logic.CostMP, targetText)
		case config.EffectTypeHealHP:
			return fmt.Sprintf("消耗%d法力滋养己方%s，恢复生命值。", logic.CostMP, targetText)
		case config.EffectTypeHealMP:
			return fmt.Sprintf("消耗%d法力调和灵脉，为己方%s恢复法力值。", logic.CostMP, targetText)
		}
	}
	switch tab {
	case SkillListTabMenXiu:
		return "门派心法修行，研习等级越高则基础战力提升越显著。"
	case SkillListTabTongXiu:
		return "修真界通用秘术，提升人物基础底蕴与生存能力。"
	case SkillListTabLife:
		return "日常采集与制作技艺，提升生活产出与专精等级。"
	default:
		return "本门传承秘技，随技能等级提升逐步增强实战威力。"
	}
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
	logic := config.GetSkillLogic(curRow.Name)
	reqSect := SectName(int8(sect))
	if s.skillListTab == SkillListTabTongXiu || s.skillListTab == SkillListTabLife {
		reqSect = "通用"
	}
	reqLevel := int(curRow.Level)*3 + 1
	silverCost := int32(curRow.Level)*1200 + 800
	cultCost := int32(curRow.Level)*300 + 200

	view := SkillDetailView{
		Name:        curRow.ShownName(),
		IconID:      curRow.IconID,
		Level:       curRow.Level,
		MaxLevel:    curRow.MaxLevel,
		ReqLevel:    fmt.Sprintf("%d", reqLevel),
		ReqSect:     reqSect,
		ReqSilver:   fmt.Sprintf("%d", silverCost),
		ReqCult:     fmt.Sprintf("%d", cultCost),
		Description: resolveSkillDescription(curRow.Name, s.skillListTab, logic, curRow.CanToggle),
		CanToggle:   curRow.CanToggle,
		IsToggled:   curRow.IsToggled,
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
	_ = s.SendPacket(SkillDetailStylePacket())
	_ = s.SendPacket(SkillDetailNamePacket(view.Name, view.Level > 0))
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
		if resourceID == WuhunFormID || resourceID == WuhunFormBase {
			s.wuhunPageOpen = false
			s.wuhunSubView = wuhunSubViewMain
			return
		}
		if resourceID == MohunFormID || resourceID == MohunFormBase || resourceID == LiemoFormID {
			s.mohunPageOpen = false
			s.mohunSubView = mohunSubViewMain
			s.clearMohunInspectState()
			return
		}
		if resourceID == AdvancedFormID || resourceID == AdvancedFormBase {
			s.advancedPageOpen = false
			return
		}
		if resourceID == PetMountFormID || resourceID == PetMountFormBase {
			s.clearPetMountOwnState()
			return
		}
		if resourceID == SeePlayerFormID || resourceID == SeePlayerFormBase {
			s.seePlayerPageOpen = false
			s.seePlayerSubView = seePlayerSubViewMain
			s.clearMohunInspectState()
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

	if resourceID == WuhunMenuResource {
		s.OpenWuhunPanel()
		return
	}

	if resourceID == MohunMenuResource {
		tab := mohunTabPlayerIdx
		if extra == 1 {
			tab = mohunTabPetIdx
		}
		s.OpenMohunPanelOnTab(tab)
		return
	}

	if resourceID == LiemoMenuResource {
		s.OpenMohunHuntPage()
		return
	}

	if resourceID == AdvancedMenuResource {
		s.OpenAdvancedPanel()
		return
	}

	if resourceID == PetMountMenuResource {
		tab := petMountTabPetIdx
		if extra == 2 {
			tab = petMountTabMountIdx
		}
		s.OpenPetMountPanel(tab)
		return
	}

	if resourceID == SeePlayerFormBase {
		targetName := ""
		if extra == 0 {
			if len(pkt.Elements) >= 8 {
				if sName, ok := pkt.GetString(7); ok {
					targetName = sName
				}
			}
			if targetName == "" {
				for i := len(pkt.Elements) - 1; i >= 2; i-- {
					if sName, ok := pkt.GetString(i); ok && sName != "" {
						targetName = sName
						break
					}
				}
			}
		}
		s.OpenSeePlayerPanel(extra, targetName)
		return
	}

	if isSeePlayerFormResource(resourceID) || (s.seePlayerPageOpen && !s.mohunPageOpen && !s.isPetMountOwnOpen() && !isSkillPageResource(resourceID) && !isForgeFormResource(resourceID) && !isWuhunFormResource(resourceID) && !isMohunFormResource(resourceID) && !isAdvancedFormResource(resourceID) && !isPetMountFormResource(resourceID)) {
		s.handleSeePlayerUIForm(pkt, subCmd, resourceID, extra)
		return
	}

	if isPetMountFormResource(resourceID) || (s.isPetMountOwnOpen() && !isSkillPageResource(resourceID) && !isForgeFormResource(resourceID) && !isWuhunFormResource(resourceID) && !isMohunFormResource(resourceID) && !isAdvancedFormResource(resourceID) && !isSeePlayerFormResource(resourceID)) {
		s.handlePetMountUIForm(pkt, subCmd, resourceID, extra)
		return
	}

	if isAdvancedFormResource(resourceID) || (s.advancedPageOpen && !isSkillPageResource(resourceID) && !isForgeFormResource(resourceID) && !isWuhunFormResource(resourceID) && !isMohunFormResource(resourceID) && !isSeePlayerFormResource(resourceID) && !isPetMountFormResource(resourceID)) {
		s.handleAdvancedUIForm(subCmd, resourceID)
		return
	}

	if isMohunFormResource(resourceID) || (s.mohunPageOpen && !isSkillPageResource(resourceID) && !isForgeFormResource(resourceID) && !isWuhunFormResource(resourceID) && !isAdvancedFormResource(resourceID) && !isSeePlayerFormResource(resourceID) && !isPetMountFormResource(resourceID)) {
		s.handleMohunUIForm(pkt, subCmd, resourceID, extra)
		return
	}

	if isWuhunFormResource(resourceID) || (s.wuhunPageOpen && !isSkillPageResource(resourceID) && !isForgeFormResource(resourceID) && !isAdvancedFormResource(resourceID) && !isSeePlayerFormResource(resourceID)) {
		s.handleWuhunUIForm(pkt, subCmd, resourceID, extra)
		return
	}

	if isForgeFormResource(resourceID) || (s.forgePageOpen && !isSkillPageResource(resourceID) && !isAdvancedFormResource(resourceID) && !isSeePlayerFormResource(resourceID)) {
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

