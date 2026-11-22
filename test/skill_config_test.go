package test

import (
	"os"
	"path/filepath"
	"testing"
	"tw_wind/config"
	"tw_wind/lib/app"
)

// TestLoadSkillsFromCSV 验证从 config/skills.csv 正确读取技能配置并装载入注册表
func TestLoadSkillsFromCSV(t *testing.T) {
	csvPath := filepath.Join("..", "config", "skills.csv")
	if _, err := os.Stat(csvPath); os.IsNotExist(err) {
		csvPath = filepath.Join("config", "skills.csv")
	}

	count, err := config.LoadSkillsFromCSV(csvPath)
	if err != nil {
		t.Fatalf("加载技能配置文件失败: %v", err)
	}
	if count < 35 {
		t.Fatalf("期望技能数量不少于 35，实际为 %d", count)
	}

	sanmei, found := config.GetSkill("三昧真火")
	if !found || sanmei == nil {
		t.Fatalf("未找到昆仑核心技能: 三昧真火")
	}
	if sanmei.Sect != "昆仑" || sanmei.CostMP != 20 || sanmei.BaseAmount != 260 {
		t.Fatalf("三昧真火属性不符合预期: %+v", sanmei)
	}

	logic := config.GetSkillLogic("三昧真火")
	if logic == nil {
		t.Fatalf("未能成功为三昧真火生成战斗逻辑")
	}
	if logic.Formula.BaseAmount != 260 || logic.Formula.AttackRate != 1.40 {
		t.Fatalf("三昧真火公式数值不符: %+v", logic.Formula)
	}
}

// TestSectSkillsDistribution 验证八大门派技能分类检索与数量完整性
func TestSectSkillsDistribution(t *testing.T) {
	sects := []string{"昆仑", "蜀山", "蓬莱", "无双", "碧云", "影舞", "星魂", "天玄"}
	for _, s := range sects {
		skills := config.GetSkillsBySect(s)
		if len(skills) == 0 {
			t.Fatalf("门派 [%s] 未检索到任何配置技能", s)
		}
	}

	shushanSkills := config.GetSkillsBySect("蜀山")
	hasYujian := false
	hasWanjian := false
	for _, sk := range shushanSkills {
		if sk.Name == "御剑诀" {
			hasYujian = true
		}
		if sk.Name == "万剑归宗" {
			hasWanjian = true
		}
	}
	if !hasYujian || !hasWanjian {
		t.Fatalf("蜀山派御剑诀或万剑归宗技能缺失")
	}
}

// TestCompositeBuffParsing 验证复合增益与动态成长公式解析
func TestCompositeBuffParsing(t *testing.T) {
	raw := "减伤:5%+0.2%*级-回血:50+5*级"
	effects := config.ParseCompositeBuffEffects(raw)
	if len(effects) != 2 {
		t.Fatalf("期望解析出 2 个子效果，实际解析出 %d 个", len(effects))
	}

	var defStat, healStat *config.BuffEffectStat
	for i := range effects {
		if effects[i].EffectKey == "减伤" {
			defStat = &effects[i]
		}
		if effects[i].EffectKey == "回血" {
			healStat = &effects[i]
		}
	}

	if defStat == nil || !defStat.IsPercent {
		t.Fatalf("减伤属性解析有误: %+v", defStat)
	}
	if defVal := defStat.Calc(10); defVal < 0.069 || defVal > 0.071 {
		t.Fatalf("10 级减伤预期为 7%%，实际为: %f", defVal)
	}

	if healStat == nil || healStat.IsPercent {
		t.Fatalf("回血属性解析有误: %+v", healStat)
	}
	if healVal := healStat.Calc(10); healVal != 100 {
		t.Fatalf("10 级回血预期为 100，实际为: %f", healVal)
	}
}

// TestSkillVisualsAndKind 验证客户端光效编号与免选秒发交互模式
func TestSkillVisualsAndKind(t *testing.T) {
	yujianLogic := config.GetSkillLogic("御剑诀")
	if yujianLogic == nil {
		t.Fatalf("未找到御剑诀战斗逻辑")
	}
	if yujianLogic.Visuals.ActionType != config.SkillMotionDash {
		t.Fatalf("御剑诀动作预期为冲刺，实际为: %d", yujianLogic.Visuals.ActionType)
	}
	if kind := config.DetermineSkillKind(yujianLogic); kind != 21 {
		t.Fatalf("敌方单体攻击预期 Kind 为 21 (光标手动选怪)，实际为: %d", kind)
	}

	hainaLogic := config.GetSkillLogic("海纳百川")
	if hainaLogic == nil {
		t.Fatalf("未找到海纳百川战斗逻辑")
	}
	if kind := config.DetermineSkillKind(hainaLogic); kind != 11 {
		t.Fatalf("友方单体治疗预期 Kind 为 11 (光标可选队友)，实际为: %d", kind)
	}

	wanjianLogic := config.GetSkillLogic("万剑归宗")
	if wanjianLogic.TargetCountFunc == nil {
		t.Fatalf("万剑归宗应支持动态目标人数计算钩子")
	}
	if count := wanjianLogic.TargetCountFunc(3); count != 3 {
		t.Fatalf("3 级万剑归宗预期打 3 人，实际为: %d", count)
	}
	if count := wanjianLogic.TargetCountFunc(7); count != 4 {
		t.Fatalf("7 级万剑归宗预期打 4 人，实际为: %d", count)
	}
	if count := wanjianLogic.TargetCountFunc(12); count != 5 {
		t.Fatalf("12 级万剑归宗预期打 5 人，实际为: %d", count)
	}
}

// TestSkillConfigSaveAndReload 验证 CSV 配置持久化与重新读取往返一致性
func TestSkillConfigSaveAndReload(t *testing.T) {
	tempDir := t.TempDir()
	tempFile := filepath.Join(tempDir, "temp_skills.csv")

	rows := config.GetAllSkills()
	if len(rows) == 0 {
		t.Fatalf("当前未装载任何技能")
	}

	if err := config.SaveSkillsToCSV(tempFile, config.DefaultSectSkillRows); err != nil {
		t.Fatalf("写入临时 CSV 失败: %v", err)
	}

	readRows, err := config.ReadSkillRowsFromCSV(tempFile)
	if err != nil {
		t.Fatalf("从临时 CSV 重新读取失败: %v", err)
	}
	if len(readRows) != len(config.DefaultSectSkillRows) {
		t.Fatalf("读取数量不符，写入 %d，读取 %d", len(config.DefaultSectSkillRows), len(readRows))
	}
}

// TestSkillTableDrivenCatalogSync 验证技能配置表格中的 UI 排版与图标字段正确驱动技能目录
func TestSkillTableDrivenCatalogSync(t *testing.T) {
	csvPath := filepath.Join("..", "config", "skills.csv")
	if _, err := os.Stat(csvPath); os.IsNotExist(err) {
		csvPath = filepath.Join("config", "skills.csv")
	}

	count, err := config.LoadSkillsFromCSV(csvPath)
	if err != nil {
		t.Fatalf("加载技能配置总表失败: %v", err)
	}
	if count < 100 {
		t.Fatalf("技能配置总表记录条数不足，期望不少于 100，实际: %d", count)
	}

	yujian, found := config.GetSkill("御剑诀")
	if !found || yujian == nil {
		t.Fatalf("未找到御剑诀技能")
	}
	if yujian.Tab != "门技" || yujian.Page != 0 || yujian.Slot != 0 || yujian.MaxLevel != 20 || yujian.IconID != 55112 {
		t.Fatalf("御剑诀表格 UI 配置解析有误: %+v", yujian)
	}

	feixian, found := config.GetSkill("飞仙护体")
	if !found || feixian == nil {
		t.Fatalf("未找到飞仙护体技能")
	}
	if !feixian.CanToggle {
		t.Fatalf("飞仙护体在表格中应标记为常驻开关技能")
	}

	app.SyncCatalogFromConfig()

	shushanRows := app.SkillListRows(int(app.SectShushan), app.SkillListTabMenJi, 0)
	if len(shushanRows) < 5 {
		t.Fatalf("蜀山门技第一页数量不足: %d", len(shushanRows))
	}
	if shushanRows[0].Name != "御剑诀" || shushanRows[0].MaxLevel != 20 || shushanRows[0].IconID != 55112 {
		t.Fatalf("动态装配的御剑诀目录行有误: %+v", shushanRows[0])
	}
}

