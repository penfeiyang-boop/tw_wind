package test

import (
	"encoding/binary"
	"net"
	"strings"
	"testing"
	"time"

	"tw_wind/config"
	"tw_wind/lib/app"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/protocol"
)

// TestMohunIconsStatsAndRules 验证11种官方魔魂客户端图标编码、全品质逐级减半属性缩放、战斗属性汇总、防重复佩戴、精粹买入与卖出回收规则
func TestMohunIconsStatsAndRules(t *testing.T) {
	if len(app.MohunKinds) != 11 {
		t.Fatalf("魔魂类型数量应为 11，实际: %d", len(app.MohunKinds))
	}
	expectedNames := []string{
		"蚩尤之魂", "轩辕之魂", "伏羲之魂", "女娲之魂", "神农之魂",
		"夸父之魂", "刑天之魂", "玄女之魂", "帝俊之魂", "后土之魂", "烛龙之魂",
	}
	expectedFrames := []int{1, 2, 0, 3, 4, 5, 6, 29, 8, 9, 7}
	seenFrames := make(map[int]string)
	for i, kind := range app.MohunKinds {
		if kind.Name != expectedNames[i] {
			t.Fatalf("第 %d 个魔魂名称不匹配: got=%q want=%q", i+1, kind.Name, expectedNames[i])
		}
		if kind.AtlasXX != 87 || kind.FrameFF != expectedFrames[i] {
			t.Fatalf("第 %d 个魔魂(%s) 图标切片不匹配: got=(5%02d1616#%d) want=(5871616#%d)",
				i+1, kind.Name, kind.AtlasXX, kind.FrameFF, expectedFrames[i])
		}
		frameKey := kind.AtlasXX*100 + kind.FrameFF
		if prev, dup := seenFrames[frameKey]; dup {
			t.Fatalf("魔魂图标切片冲突: %s 与 %s 共用 %d", prev, kind.Name, frameKey)
		}
		seenFrames[frameKey] = kind.Name
		for q := config.QualityCommon; q <= config.QualityImmortal; q++ {
			proto := app.MohunClientProtoID(q, kind.AtlasXX, kind.FrameFF)
			if proto < -1493967296 || proto > -1482967296 {
				t.Fatalf("魔魂图标编号 %d 超出客户端 ba.java case 68 范围: kind=%s q=%d", proto, kind.Name, q)
			}
			u := uint32(proto)
			qDigit := int8((u / 10000) % 10)
			atlasXX := int((u % 10000) / 100)
			frameFF := int(u % 100)
			if qDigit != 4+q || atlasXX != kind.AtlasXX || frameFF != kind.FrameFF {
				t.Fatalf("魔魂图标编码解析异常: proto=%d qDigit=%d(%d) atlas=%d(%d) frame=%d(%d)",
					u, qDigit, 4+q, atlasXX, kind.AtlasXX, frameFF, kind.FrameFF)
			}
		}
	}

	// 验证十级仙品满值、1级数值与逐品质1/2减半缩放
	checkOrb := func(kindID int32, quality int8, level int16, wantVal int32, wantDesc string) {
		t.Helper()
		orb := app.NewMohunOrb(kindID, quality)
		orb.Level = level
		if got := orb.StatValue(); got != wantVal {
			t.Fatalf("kind=%d q=%d lvl=%d StatValue=%d want=%d", kindID, quality, level, got, wantVal)
		}
		if wantDesc != "" {
			if gotDesc := app.FormatMohunStatDesc(orb); gotDesc != wantDesc {
				t.Fatalf("kind=%d q=%d lvl=%d desc=%q want=%q", kindID, quality, level, gotDesc, wantDesc)
			}
		}
	}
	checkOrb(1, config.QualityImmortal, 10, 2000, "物攻 +2000")
	checkOrb(1, config.QualityImmortal, 1, 200, "物攻 +200")
	checkOrb(1, config.QualityExquisite, 10, 1000, "物攻 +1000")
	checkOrb(1, config.QualityExquisite, 1, 100, "物攻 +100")
	checkOrb(1, config.QualityFine, 10, 500, "物攻 +500")
	checkOrb(1, config.QualityFine, 1, 50, "物攻 +50")
	checkOrb(1, config.QualityGood, 10, 250, "物攻 +250")
	checkOrb(1, config.QualityGood, 1, 25, "物攻 +25")
	checkOrb(1, config.QualityCommon, 10, 125, "物攻 +125")

	checkOrb(5, config.QualityImmortal, 10, 4000, "生命 +4000")
	checkOrb(5, config.QualityImmortal, 1, 400, "生命 +400")
	checkOrb(5, config.QualityExquisite, 10, 2000, "生命 +2000")
	checkOrb(5, config.QualityExquisite, 1, 200, "生命 +200")
	checkOrb(5, config.QualityCommon, 1, 25, "生命 +25")
	checkOrb(5, config.QualityCommon, 10, 250, "生命 +250")

	for _, pctKind := range []struct {
		id   int32
		name string
	}{
		{6, "格挡"}, {7, "暴击"}, {8, "免暴"}, {11, "法术格挡"},
	} {
		checkOrb(pctKind.id, config.QualityImmortal, 10, 2000, pctKind.name+" +20%")
		checkOrb(pctKind.id, config.QualityImmortal, 1, 200, pctKind.name+" +2%")
		checkOrb(pctKind.id, config.QualityExquisite, 10, 1000, pctKind.name+" +10%")
		checkOrb(pctKind.id, config.QualityExquisite, 1, 100, pctKind.name+" +1%")
		checkOrb(pctKind.id, config.QualityFine, 10, 500, pctKind.name+" +5%")
		checkOrb(pctKind.id, config.QualityGood, 10, 250, pctKind.name+" +2.5%")
		checkOrb(pctKind.id, config.QualityCommon, 10, 125, pctKind.name+" +1.25%")
	}

	checkOrb(9, config.QualityImmortal, 10, 500, "物理致伤 +500")
	checkOrb(9, config.QualityImmortal, 1, 50, "物理致伤 +50")
	checkOrb(9, config.QualityExquisite, 10, 250, "物理致伤 +250")
	checkOrb(9, config.QualityExquisite, 1, 25, "物理致伤 +25")
	checkOrb(10, config.QualityFine, 10, 125, "法术致伤 +125")

	// 校验魔魂精粹图标精确对应 5251616 第 8 帧（atlas=25, frame=8, 凡品白）
	if app.MohunFragmentProtoID != app.MohunClientProtoID(config.QualityCommon, 25, 8) {
		t.Fatalf("魔魂精粹图标编号错误: got=%d want=%d", app.MohunFragmentProtoID, app.MohunClientProtoID(config.QualityCommon, 25, 8))
	}

	p := app.NewPlayer(nil, 8301, 0, 8301, "魔魂测试员", 41, 1, 100411)
	p.Level = 120
	p.Wealth.SilverCoins = 10000000
	p.Wealth.ImmortalCrystals = 1000
	p.RecalculateStats()
	baseStats := p.TotalStats

	ms := p.EnsureMohun()
	ms.Fragments = 130
	if p.MohunBagCapacity() != 8 {
		t.Fatalf("魔魂背包初始容量应为 8，实际: %d", p.MohunBagCapacity())
	}
	if p.MohunUsedBagSlots() != 2 {
		t.Fatalf("130 个魔魂精粹应占用 2 格（99+31），实际: %d", p.MohunUsedBagSlots())
	}

	// 验证全部新增魔魂战斗属性（格挡、暴击、免暴、致伤、法术格挡、生命、物攻）均能准确叠加至角色总属性
	orbChiyou := app.NewMohunOrb(1, config.QualityImmortal)
	orbChiyou.Level = 10
	orbShennong := app.NewMohunOrb(5, config.QualityExquisite)
	orbShennong.Level = 10
	orbKuafu := app.NewMohunOrb(6, config.QualityImmortal)
	orbKuafu.Level = 10
	orbXingtian := app.NewMohunOrb(7, config.QualityImmortal)
	orbXingtian.Level = 10
	orbXuannv := app.NewMohunOrb(8, config.QualityImmortal)
	orbXuannv.Level = 10
	orbDijun := app.NewMohunOrb(9, config.QualityImmortal)
	orbDijun.Level = 10
	ms.Equipped[0] = orbChiyou
	ms.Equipped[1] = orbShennong
	ms.Equipped[2] = orbKuafu
	ms.Equipped[3] = orbXingtian
	ms.Equipped[4] = orbXuannv
	ms.Equipped[5] = orbDijun
	p.RecalculateStats()
	if p.TotalStats.PhysAtk != baseStats.PhysAtk+2000 ||
		p.TotalStats.MaxHP != baseStats.MaxHP+2000 ||
		p.TotalStats.PhysDamageReduce != baseStats.PhysDamageReduce+2000 ||
		p.TotalStats.PhysCrit != baseStats.PhysCrit+2000 ||
		p.TotalStats.MagCrit != baseStats.MagCrit+2000 ||
		p.TotalStats.PhysCritResist != baseStats.PhysCritResist+2000 ||
		p.TotalStats.MagCritResist != baseStats.MagCritResist+2000 ||
		p.TotalStats.PhysFlatDamage != baseStats.PhysFlatDamage+500 {
		t.Fatalf("6颗高阶魔魂战力属性叠加异常: base=%+v got=%+v", baseStats, p.TotalStats)
	}
	ms.Equipped = [app.MohunEquipSlotCount]*app.MohunOrb{}
	p.RecalculateStats()

	// 验证后土之魂（法术致伤）与烛龙之魂（法术格挡）属性汇总
	orbHoutu := app.NewMohunOrb(10, config.QualityImmortal)
	orbHoutu.Level = 10
	orbZhulong := app.NewMohunOrb(11, config.QualityImmortal)
	orbZhulong.Level = 10
	ms.Equipped[0] = orbHoutu
	ms.Equipped[1] = orbZhulong
	p.RecalculateStats()
	if p.TotalStats.MagFlatDamage != baseStats.MagFlatDamage+500 || p.TotalStats.MagDamageReduce != baseStats.MagDamageReduce+2000 {
		t.Fatalf("法术致伤/法术格挡叠加异常: got=%+v", p.TotalStats)
	}
	ms.Equipped = [app.MohunEquipSlotCount]*app.MohunOrb{}
	p.RecalculateStats()

	// 佩戴两颗同类型蚩尤之魂应拒绝第二颗，佩戴不同类型神农之魂应正常叠加角色属性
	orbAtk1 := app.NewMohunOrb(1, config.QualityImmortal)
	orbAtk2 := app.NewMohunOrb(1, config.QualityFine)
	orbHP := app.NewMohunOrb(5, config.QualityExquisite)
	matCommon := app.NewMohunOrb(3, config.QualityCommon)
	matGood := app.NewMohunOrb(4, config.QualityGood)
	ms.Bag = append(ms.Bag, orbAtk1, orbAtk2, orbHP, matCommon, matGood)

	if _, slot, err := p.EquipMohunOrb(0, orbAtk1.InstanceID); err != nil || slot != 0 {
		t.Fatalf("佩戴首颗蚩尤之魂失败: slot=%d err=%v", slot, err)
	}
	if _, _, err := p.EquipMohunOrb(0, orbAtk2.InstanceID); err == nil {
		t.Fatalf("人物重复佩戴同类型蚩尤之魂应当被拦截")
	}
	// 宠物栏位与人物栏位相互独立，允许佩戴同类型魔魂
	if _, slot, err := p.EquipMohunOrb(1, orbAtk2.InstanceID); err != nil || slot != 0 {
		t.Fatalf("宠物独立栏位佩戴蚩尤之魂失败: slot=%d err=%v", slot, err)
	}
	if _, slot, err := p.EquipMohunOrb(0, orbHP.InstanceID); err != nil || slot != 1 {
		t.Fatalf("佩戴神农之魂失败: slot=%d err=%v", slot, err)
	}

	wantAtkGain := orbAtk1.ToCombatStats().PhysAtk
	wantHPGain := orbHP.ToCombatStats().MaxHP
	if p.TotalStats.PhysAtk != baseStats.PhysAtk+wantAtkGain || p.TotalStats.MaxHP != baseStats.MaxHP+wantHPGain {
		t.Fatalf("佩戴魔魂后角色总属性未准确累加: PhysAtk=%d(want %d) MaxHP=%d(want %d)",
			p.TotalStats.PhysAtk, baseStats.PhysAtk+wantAtkGain, p.TotalStats.MaxHP, baseStats.MaxHP+wantHPGain)
	}

	// 验证魔魂经验丹不可佩戴/升级，且升级仅直接扣除魔魂经验：经验不足不允许升级或注入半级，经验充足整级扣除
	pillEquip := app.NewMohunExpPill()
	if !pillEquip.IsExpPill() || pillEquip.ProtoID() != app.MohunExpPillProtoID {
		t.Fatalf("魔魂经验丹属性或图标编码异常: kind=%d proto=%d want=%d", pillEquip.KindID, pillEquip.ProtoID(), app.MohunExpPillProtoID)
	}
	ms.Bag = append(ms.Bag, pillEquip)
	if _, _, err := p.EquipMohunOrb(0, pillEquip.InstanceID); err == nil {
		t.Fatalf("魔魂经验丹不应允许佩戴")
	}
	if _, _, err := p.UpgradeMohun(0, false, pillEquip.InstanceID); err == nil {
		t.Fatalf("魔魂经验丹不应允许作为升级主体")
	}

	bagCountPreUp := len(ms.Bag)
	ms.ExpPool = 1999
	if _, _, err := p.UpgradeMohun(0, true, 0); err == nil || ms.ExpPool != 1999 || orbAtk1.Level != 1 || orbAtk1.Exp != 0 || len(ms.Bag) != bagCountPreUp {
		t.Fatalf("魔魂经验不足 2000 时应禁止升级且不扣经验或吞噬背包魔魂: expPool=%d lvl=%d exp=%d bag=%d err=%v",
			ms.ExpPool, orbAtk1.Level, orbAtk1.Exp, len(ms.Bag), err)
	}
	ms.ExpPool = 2500
	upgraded, spentExp, err := p.UpgradeMohun(0, true, 0)
	if err != nil || spentExp != 2000 || upgraded.Level != 2 || upgraded.Exp != 0 || ms.ExpPool != 500 || len(ms.Bag) != bagCountPreUp {
		t.Fatalf("魔魂直接扣经验升级异常: spent=%d lvl=%d exp=%d pool=%d bag=%d err=%v", spentExp, upgraded.Level, upgraded.Exp, ms.ExpPool, len(ms.Bag), err)
	}
	if p.TotalStats.PhysAtk <= baseStats.PhysAtk+wantAtkGain {
		t.Fatalf("蚩尤之魂升级后角色物攻未提升: before=%d after=%d", baseStats.PhysAtk+wantAtkGain, p.TotalStats.PhysAtk)
	}

	// 验证五阶升级经验公式与卖出经验公式（base + invested/2）及碎片规则
	if got := app.MohunExpRequiredForQuality(config.QualityImmortal, 1); got != 2000 {
		t.Fatalf("仙品 1 级升级经验异常: got=%d want=2000", got)
	}
	if got := app.MohunExpRequiredForQuality(config.QualityImmortal, 2); got != 4000 {
		t.Fatalf("仙品 2 级升级经验异常: got=%d want=4000", got)
	}
	if got := app.MohunExpRequiredForQuality(config.QualityExquisite, 1); got != 1000 {
		t.Fatalf("精品 1 级升级经验异常: got=%d want=1000", got)
	}
	if got := app.MohunExpRequiredForQuality(config.QualityFine, 1); got != 500 {
		t.Fatalf("上品 1 级升级经验异常: got=%d want=500", got)
	}
	if got := app.MohunExpRequiredForQuality(config.QualityGood, 1); got != 250 {
		t.Fatalf("良品 1 级升级经验异常: got=%d want=250", got)
	}
	if got := app.MohunExpRequiredForQuality(config.QualityCommon, 1); got != 125 {
		t.Fatalf("凡品 1 级升级经验异常: got=%d want=125", got)
	}

	silverBeforeSell := p.Wealth.SilverCoins
	ms.Bag = nil
	ms.Fragments = 77
	ms.ExpPool = 0
	keepExq := app.NewMohunOrb(2, config.QualityExquisite)
	sellCommon := app.NewMohunOrb(3, config.QualityCommon)
	sellGood := app.NewMohunOrb(4, config.QualityGood)
	sellFine := app.NewMohunOrb(5, config.QualityFine)
	sellPill := app.NewMohunExpPill()
	ms.Bag = append(ms.Bag, keepExq, sellCommon, sellGood, sellFine, sellPill)
	soldCnt, gainedLowExp := p.SellAllLowQualityMohun()
	if soldCnt != 4 || gainedLowExp != 718 || ms.ExpPool != 718 || ms.Fragments != 77 || len(ms.Bag) != 1 || ms.Bag[0].InstanceID != keepExq.InstanceID {
		t.Fatalf("全部卖出凡品/良品/上品与经验丹异常: sold=%d exp=%d expPool=%d frags=%d bag=%+v", soldCnt, gainedLowExp, ms.ExpPool, ms.Fragments, ms.Bag)
	}
	singleFine := app.NewMohunOrb(2, config.QualityFine)
	ms.Bag = []*app.MohunOrb{singleFine}
	if _, fineExp, fineFrags, err := p.SellMohunOrb(singleFine.InstanceID); err != nil || fineExp != 125 || fineFrags != 0 {
		t.Fatalf("单独卖出上品魔魂应获得 125 经验且 0 碎片: exp=%d frags=%d err=%v", fineExp, fineFrags, err)
	}
	exqOrb := app.NewMohunOrb(6, config.QualityExquisite)
	exqOrbLv2 := app.NewMohunOrb(6, config.QualityExquisite)
	exqOrbLv2.Level = 2
	immOrb := app.NewMohunOrb(7, config.QualityImmortal)
	immOrbLv2 := app.NewMohunOrb(7, config.QualityImmortal)
	immOrbLv2.Level = 2
	ms.Bag = append(ms.Bag, exqOrb, exqOrbLv2, immOrb, immOrbLv2)
	if _, exqExp, exqFrags, err := p.SellMohunOrb(exqOrb.InstanceID); err != nil || exqExp != 250 || exqFrags != 5 {
		t.Fatalf("单独卖出1级精品魔魂应获得 250 经验与 5 碎片: exp=%d frags=%d err=%v", exqExp, exqFrags, err)
	}
	if _, exqLv2Exp, exqLv2Frags, err := p.SellMohunOrb(exqOrbLv2.InstanceID); err != nil || exqLv2Exp != 750 || exqLv2Frags != 5 {
		t.Fatalf("单独卖出2级精品魔魂应获得 750 经验与 5 碎片: exp=%d frags=%d err=%v", exqLv2Exp, exqLv2Frags, err)
	}
	if _, immExp, immFrags, err := p.SellMohunOrb(immOrb.InstanceID); err != nil || immExp != 500 || immFrags != 20 {
		t.Fatalf("单独卖出1级仙品魔魂应获得 500 经验与 20 碎片: exp=%d frags=%d err=%v", immExp, immFrags, err)
	}
	if _, immLv2Exp, immLv2Frags, err := p.SellMohunOrb(immOrbLv2.InstanceID); err != nil || immLv2Exp != 1500 || immLv2Frags != 20 {
		t.Fatalf("单独卖出2级仙品魔魂应获得 1500 经验与 20 碎片: exp=%d frags=%d err=%v", immLv2Exp, immLv2Frags, err)
	}
	if ms.ExpPool != 3843 || ms.Fragments != 127 || p.Wealth.SilverCoins != silverBeforeSell {
		t.Fatalf("卖出结算经验/碎片或银两状态异常: expPool=%d(want 3843) frags=%d(want 127) silver=%d(want %d)", ms.ExpPool, ms.Fragments, p.Wealth.SilverCoins, silverBeforeSell)
	}

	// 验证逐级直接扣除魔魂经验升级至 10 级满级，不消耗魔魂精粹，满级后禁止继续升级
	ms.ExpPool = 1020000
	expectedNeed := []int32{4000, 8000, 16000, 32000, 64000, 128000, 256000, 512000}
	for _, wantCost := range expectedNeed {
		cur, costExp, upErr := p.UpgradeMohun(0, true, 0)
		if upErr != nil || costExp != wantCost || cur.Exp != 0 {
			t.Fatalf("逐级扣除魔魂经验升级失败: cost=%d(want %d) lvl=%d exp=%d err=%v", costExp, wantCost, cur.Level, cur.Exp, upErr)
		}
	}
	if orbAtk1.Level != app.MohunMaxLevel || ms.ExpPool != 0 || ms.Fragments != 127 {
		t.Fatalf("魔魂逐级升至满级后状态异常: lvl=%d expPool=%d frags=%d", orbAtk1.Level, ms.ExpPool, ms.Fragments)
	}
	ms.ExpPool = 999999
	if _, _, err := p.UpgradeMohun(0, true, 0); err == nil || ms.ExpPool != 999999 {
		t.Fatalf("满级魔魂不应继续消耗经验升级: expPool=%d err=%v", ms.ExpPool, err)
	}

	// 魔魂精粹仅可买入精品（200）与仙品（400），禁止买入凡品/良品/上品
	ms.Fragments = 650
	for _, disQ := range []int8{config.QualityCommon, config.QualityGood, config.QualityFine} {
		if _, _, err := p.ExchangeMohunFromFragments(disQ, 0); err == nil {
			t.Fatalf("品质 %d 不应允许使用魔魂精粹买入", disQ)
		}
	}
	exExq, cost200, err := p.ExchangeMohunFromFragments(config.QualityExquisite, 1)
	if err != nil || cost200 != app.MohunExCostExquisite || app.MohunExCostExquisite != 200 || exExq.Quality != config.QualityExquisite || ms.Fragments != 450 {
		t.Fatalf("魔魂精粹买入精品失败: orb=%+v cost=%d frags=%d err=%v", exExq, cost200, ms.Fragments, err)
	}
	exImm, cost400, err := p.ExchangeMohunFromFragments(config.QualityImmortal, 2)
	if err != nil || cost400 != app.MohunExCostImmortal || app.MohunExCostImmortal != 400 || exImm.Quality != config.QualityImmortal || ms.Fragments != 50 {
		t.Fatalf("魔魂精粹买入仙品失败: orb=%+v cost=%d frags=%d err=%v", exImm, cost400, ms.Fragments, err)
	}

	// 背包扩容 8 -> 16 -> 24：消耗仙晶 100 / 200，不扣银两，仙晶不足时拦截
	silverPreExpand := p.Wealth.SilverCoins
	p.Wealth.ImmortalCrystals = 50
	if _, _, err := p.ExpandMohunBag(); err == nil {
		t.Fatalf("仙晶不足 100 时扩容魔魂背包应当被拒绝")
	}
	p.Wealth.ImmortalCrystals = 1000
	if newCap, costCrystals, err := p.ExpandMohunBag(); err != nil || newCap != 16 || costCrystals != 100 {
		t.Fatalf("首次扩容失败: cap=%d cost=%d err=%v", newCap, costCrystals, err)
	}
	if newCap, costCrystals, err := p.ExpandMohunBag(); err != nil || newCap != 24 || costCrystals != 200 {
		t.Fatalf("二次扩容失败: cap=%d cost=%d err=%v", newCap, costCrystals, err)
	}
	if p.Wealth.ImmortalCrystals != 700 || p.Wealth.SilverCoins != silverPreExpand {
		t.Fatalf("魔魂背包扩容货币结算异常: crystals=%d(want 700) silver=%d(want %d)", p.Wealth.ImmortalCrystals, p.Wealth.SilverCoins, silverPreExpand)
	}
	if _, _, err := p.ExpandMohunBag(); err == nil {
		t.Fatalf("超过 24 格上限继续扩容应当被拒绝")
	}

	// 验证四档猎魔消耗仙晶（5/10/20/30）、魔魂经验丹、1-5碎片梯度、临时背包存放、10连抽、优先提取与存盘隔离
	if app.MohunRollFragmentCount(0) != 1 || app.MohunRollFragmentCount(40) != 2 || app.MohunRollFragmentCount(70) != 3 || app.MohunRollFragmentCount(88) != 4 || app.MohunRollFragmentCount(99) != 5 {
		t.Fatalf("碎片数量递减概率区间异常")
	}
	ms.Bag = nil
	ms.HuntBag = nil
	p.Wealth.ImmortalCrystals = 300
	crystalsBefore := p.Wealth.ImmortalCrystals
	fragsBefore := ms.Fragments

	// 档位 0（5 仙晶）：最高只出上品，覆盖经验丹、碎片(1-5)、上品，魔魂/丹入 HuntBag 而非主背包 Bag
	pillOrb, pillFrags, cost0Pill, err := p.HuntMohunTierWithRoll(0, 900, 0)
	if err != nil || cost0Pill != 5 || pillOrb == nil || !pillOrb.IsExpPill() || pillFrags != 0 {
		t.Fatalf("猎魔档位0抽中经验丹异常: orb=%+v frags=%d cost=%d err=%v", pillOrb, pillFrags, cost0Pill, err)
	}
	fragOrb, gotFrags, cost0Frag, err := p.HuntMohunTierWithRoll(0, 950, 96)
	if err != nil || cost0Frag != 5 || fragOrb != nil || gotFrags != 5 {
		t.Fatalf("猎魔档位0抽中5个碎片异常: orb=%+v frags=%d cost=%d err=%v", fragOrb, gotFrags, cost0Frag, err)
	}
	tier0MaxOrb, _, _, err := p.HuntMohunTierWithRoll(0, 800, 0)
	if err != nil || tier0MaxOrb == nil || tier0MaxOrb.Quality != config.QualityFine {
		t.Fatalf("猎魔档位0最高只应出现上品: orb=%+v err=%v", tier0MaxOrb, err)
	}

	// 档位 1（10 仙晶）：最高精品
	tier1Exq, _, cost1, err := p.HuntMohunTierWithRoll(1, 960, 0)
	if err != nil || cost1 != 10 || tier1Exq == nil || tier1Exq.Quality != config.QualityExquisite {
		t.Fatalf("猎魔档位1抽中精品异常: orb=%+v cost=%d err=%v", tier1Exq, cost1, err)
	}

	// 档位 2（20 仙晶）：994 落入精品（0.5% 仙品），995 落入仙品
	tier2Exq, _, _, err := p.HuntMohunTierWithRoll(2, 994, 0)
	if err != nil || tier2Exq == nil || tier2Exq.Quality != config.QualityExquisite {
		t.Fatalf("猎魔档位2 994 应为精品: orb=%+v err=%v", tier2Exq, err)
	}
	tier2Imm, _, cost2, err := p.HuntMohunTierWithRoll(2, 995, 0)
	if err != nil || cost2 != 20 || tier2Imm == nil || tier2Imm.Quality != config.QualityImmortal {
		t.Fatalf("猎魔档位2抽中仙品异常: orb=%+v cost=%d err=%v", tier2Imm, cost2, err)
	}

	// 档位 3（30 仙晶）：989 落入精品（1.0% 仙品），990 落入仙品
	tier3Exq, _, _, err := p.HuntMohunTierWithRoll(3, 989, 0)
	if err != nil || tier3Exq == nil || tier3Exq.Quality != config.QualityExquisite {
		t.Fatalf("猎魔档位3 989 应为精品: orb=%+v err=%v", tier3Exq, err)
	}
	tier3Imm, _, cost3, err := p.HuntMohunTierWithRoll(3, 990, 0)
	if err != nil || cost3 != 30 || tier3Imm == nil || tier3Imm.Quality != config.QualityImmortal {
		t.Fatalf("猎魔档位3抽中仙品异常: orb=%+v cost=%d err=%v", tier3Imm, cost3, err)
	}
	if p.Wealth.ImmortalCrystals != crystalsBefore-125 || ms.Fragments != fragsBefore+5 || len(ms.Bag) != 0 || len(ms.HuntBag) != 7 {
		t.Fatalf("猎魔入临时背包与扣费异常: crystals=%d(want %d) frags=%d(want %d) bag=%d huntBag=%d",
			p.Wealth.ImmortalCrystals, crystalsBefore-125, ms.Fragments, fragsBefore+5, len(ms.Bag), len(ms.HuntBag))
	}

	// 验证单个提取、单个卖出与临时背包全部卖出低阶
	if _, err := p.ExtractMohunFromHuntBag(tier0MaxOrb.InstanceID); err != nil || len(ms.Bag) != 1 || len(ms.HuntBag) != 6 {
		t.Fatalf("单个提取到主背包失败: bag=%d huntBag=%d err=%v", len(ms.Bag), len(ms.HuntBag), err)
	}
	expPreHuntSell := ms.ExpPool
	if _, gotExp, gotFrags, err := p.SellMohunFromHuntBag(tier2Imm.InstanceID); err != nil || gotExp != 500 || gotFrags != 20 || ms.ExpPool != expPreHuntSell+500 {
		t.Fatalf("临时背包单卖仙品结算异常: exp=%d frags=%d pool=%d err=%v", gotExp, gotFrags, ms.ExpPool, err)
	}
	ms.HuntBag = append(ms.HuntBag, app.NewMohunOrb(2, config.QualityFine))
	if soldLow, lowExp := p.SellAllLowQualityHuntBag(); soldLow != 2 || lowExp != 625 || len(ms.HuntBag) != 4 {
		t.Fatalf("临时背包全部卖出仅应卖出经验丹与上品及以下魔魂（保留精品与仙品）: sold=%d exp=%d remain=%d", soldLow, lowExp, len(ms.HuntBag))
	}

	// 验证 10 连抽、仙晶不足截断及高品阶优先批量提取
	p.Wealth.ImmortalCrystals = 500
	batchRolls := [][2]int{
		{50, 0}, {150, 0}, {300, 0}, {500, 0}, {600, 0},
		{720, 0}, {800, 10}, {950, 0}, {990, 0}, {999, 0},
	}
	batchRes, err := p.HuntMohunTierBatchWithRolls(3, batchRolls)
	if err != nil || batchRes.RollsDone != 10 || batchRes.TotalCost != 300 || batchRes.PillCount != 1 || batchRes.TotalFrags != 1 || len(batchRes.Orbs) != 8 {
		t.Fatalf("10连猎魔结算异常: res=%+v err=%v", batchRes, err)
	}
	// 当前主背包容量 24，碎片(fragsBefore+5+1)占 ~2 格 + 已有 1 颗，腾出极限空位验证高品阶优先提取
	ms.Bag = nil
	ms.Fragments = 0
	for i := 0; i < 22; i++ {
		ms.Bag = append(ms.Bag, app.NewMohunOrb(1, config.QualityCommon))
	}
	// 主背包剩余 2 空位，临时背包中有多颗含仙品的魔魂，提取后仙品优先进入主背包
	extractedCnt, remCnt, err := p.ExtractAllMohunFromHuntBag()
	if err != nil || extractedCnt != 2 || remCnt == 0 || p.MohunUsedBagSlots() != p.MohunBagCapacity() {
		t.Fatalf("高品阶优先批量提取异常: extracted=%d rem=%d used=%d/%d err=%v", extractedCnt, remCnt, p.MohunUsedBagSlots(), p.MohunBagCapacity(), err)
	}
	if ms.Bag[len(ms.Bag)-2].Quality != config.QualityImmortal || ms.Bag[len(ms.Bag)-1].Quality != config.QualityImmortal {
		t.Fatalf("批量提取未优先提取仙品魔魂: tail=%+v %+v", ms.Bag[len(ms.Bag)-2], ms.Bag[len(ms.Bag)-1])
	}

	// 验证连抽中途仙晶不足安全截断，及临时背包 40 格上限截断
	p.Wealth.ImmortalCrystals = 45 // 30 仙晶档只能抽 1 次，第 2 次停止
	partRes, err := p.HuntMohunTierBatchWithRolls(3, batchRolls[:3])
	if err != nil || partRes.RollsDone != 1 || partRes.TotalCost != 30 || partRes.StoppedNote == "" || p.Wealth.ImmortalCrystals != 15 {
		t.Fatalf("连抽中途仙晶不足应安全截断: res=%+v crystals=%d err=%v", partRes, p.Wealth.ImmortalCrystals, err)
	}
	p.Wealth.ImmortalCrystals = 2000
	ms.HuntBag = make([]*app.MohunOrb, app.MohunHuntBagCapacity)
	for i := range ms.HuntBag {
		ms.HuntBag[i] = app.NewMohunOrb(1, config.QualityCommon)
	}
	if app.MohunHuntBagCapacity != 48 {
		t.Fatalf("猎魔临时背包容量应为 48 格: got=%d", app.MohunHuntBagCapacity)
	}
	if _, _, _, err := p.HuntMohunTierWithRoll(0, 10, 0); err == nil {
		t.Fatalf("猎魔临时背包满 48 格时应禁止继续猎魔")
	}

	// 验证通宝优先扣费、通宝不足且未确认抵扣时拦截、允许抵扣时先用通宝再用仙晶补齐
	ms.HuntBag = nil
	p.Wealth.TongBao = 0
	p.AddTongBao(50)
	p.Wealth.ImmortalCrystals = 100
	if _, _, tbUsed, cryUsed, err := p.HuntMohunTierWithPayment(3, 500, 0, false); err != nil || tbUsed != 30 || cryUsed != 0 || p.GetTongBao() != 20 || p.GetCrystals() != 100 {
		t.Fatalf("通宝充足时应优先扣除通宝且不扣仙晶: tbUsed=%d cryUsed=%d tb=%d cry=%d err=%v", tbUsed, cryUsed, p.GetTongBao(), p.GetCrystals(), err)
	}
	if _, _, _, _, err := p.HuntMohunTierWithPayment(3, 500, 0, false); err == nil || p.GetTongBao() != 20 || p.GetCrystals() != 100 {
		t.Fatalf("通宝不足且未允许仙晶抵扣时不应扣费或成功: tb=%d cry=%d err=%v", p.GetTongBao(), p.GetCrystals(), err)
	}
	if _, _, tbUsed, cryUsed, err := p.HuntMohunTierWithPayment(3, 500, 0, true); err != nil || tbUsed != 20 || cryUsed != 10 || p.GetTongBao() != 0 || p.GetCrystals() != 90 {
		t.Fatalf("允许仙晶抵扣时应先扣全部通宝再用仙晶补足差额: tbUsed=%d cryUsed=%d tb=%d cry=%d err=%v", tbUsed, cryUsed, p.GetTongBao(), p.GetCrystals(), err)
	}
}

// TestMohunPanelLifecycleHuntAndPersistence 验证【魔魂】Form 360 打开、人物/宠物切换、碎片格99+31显示、猎魔/兑换/扩容/佩戴/吞噬/整理/存盘闭环
func TestMohunPanelLifecycleHuntAndPersistence(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	player := app.NewPlayer(c1, 8302, 0, 8302, "魔魂宗师", 41, 1, 100411)
	player.MapID = tw_map.ChanganMapID
	player.Level = 120
	player.Wealth.SilverCoins = 100000000
	player.Wealth.ImmortalCrystals = 1000
	ms := player.EnsureMohun()
	ms.Fragments = 130 // 与截图一致：第1格显示99，第2格显示31
	player.RecalculateStats()

	session := app.NewGameSession(c1)
	session.SetPlayerForTest(player)
	session.SetStageForTest(app.StageInWorld)

	// 点击菜单【魔魂】（360000）打开 Form 360
	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddByte(2).AddInt(app.MohunMenuResource).AddInt(0))
	openReplies := drainPackets(c2, 250*time.Millisecond)

	var (
		hasUIArchive bool
		hasFormOpen  bool
		hasPopupSpec bool
		hasFlags     bool
		chromeText   string
		avatarText   string
		equipText    string
		bagText      string
	)
	for _, p := range openReplies {
		switch p.OpCode {
		case protocol.OpMapAssets:
			sc, _ := p.GetInteger(0)
			zipRaw, ok := p.GetBytes(2)
			if sc == 44 && ok {
				uiData := app.UnzipStoredBytes(zipRaw)
				if len(uiData) >= 32 {
					formBase := int32(binary.BigEndian.Uint32(uiData[0:4]))
					cmd := int16(binary.BigEndian.Uint16(uiData[25:27]))
					wCount := uiData[31]
					if formBase == app.MohunFormBase && cmd == app.SkillThemedCmd && wCount == 12 {
						hasUIArchive = true
					}
				}
			}
		case protocol.OpUIForm:
			sc, _ := p.GetInteger(0)
			fid, _ := p.GetInteger(1)
			if sc == 1 && int32(fid) == app.MohunFormID {
				hasFormOpen = true
				spec, _ := p.GetString(3)
				if spec == "装备/卸下@1_升级@2_查看属性@3_卖出@4" {
					hasPopupSpec = true
				}
			}
			if sc == 2 && int32(fid) == app.MohunFormID {
				hasFlags = true
				// 不应覆盖页签按钮的居中标志位（0x4000000），避免点击后文字左偏
				flagCount, _ := p.GetInteger(5)
				for idx := 0; idx < int(flagCount); idx++ {
					w, _ := p.GetInteger(6 + idx*3)
					fBit, _ := p.GetInteger(7 + idx*3)
					if (int32(w) == app.MohunTabPlayer || int32(w) == app.MohunTabPet) && fBit == 0x4000000 {
						t.Fatalf("魔魂页签不应下发居中覆盖标志导致文本偏移: widget=%d", w)
					}
				}
			}
		case protocol.OpUITextInjector:
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			switch int32(wid) {
			case app.MohunFormBase:
				chromeText = txt
			case app.MohunAvatarWidget:
				avatarText = txt
			case app.MohunEquipTable:
				equipText = txt
			case app.MohunBagTable:
				bagText = txt
			}
		}
	}

	if !hasUIArchive || !hasFormOpen || !hasPopupSpec || !hasFlags {
		t.Fatalf("打开魔魂界面缺少核心协议包: ui=%v open=%v popup=%v flags=%v", hasUIArchive, hasFormOpen, hasPopupSpec, hasFlags)
	}
	if chromeText != "魔魂_@操作_@返回" || avatarText != "^0@0@0@1" {
		t.Fatalf("魔魂标题或人物模型注入异常: chrome=%q avatar=%q", chromeText, avatarText)
	}
	if len(strings.Split(equipText, "_@")) != 6 {
		t.Fatalf("魔魂已佩戴格子应为 6 格，实际: %q", equipText)
	}
	// 验证魔魂背包格子仍保留精粹叠堆数量角标
	bagCells := strings.Split(bagText, "_@")
	if len(bagCells) != 8 || !strings.Contains(bagCells[0], "@99@") || !strings.Contains(bagCells[1], "@31@") {
		t.Fatalf("魔魂背包格子应为 8 格且前两格为碎片 99 与 31: %v", bagCells)
	}

	// 切换宠物页签应保持按钮居中不发居中清零标志，并只用颜色区分激活状态
	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.MohunTabPet).AddInt(0))
	petReplies := drainPackets(c2, 180*time.Millisecond)
	var petAvatar, petTabPlayer, petTabPet string
	for _, p := range petReplies {
		if p.OpCode == protocol.OpUIForm {
			if sc, _ := p.GetInteger(0); sc == 2 {
				t.Fatalf("切换宠物页签不应重发 flags 清掉居中对齐")
			}
		}
		if p.OpCode == protocol.OpUITextInjector {
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			switch int32(wid) {
			case app.MohunAvatarWidget:
				petAvatar = txt
			case app.MohunTabPlayer:
				petTabPlayer = txt
			case app.MohunTabPet:
				petTabPet = txt
			}
		}
	}
	if petAvatar != "9宠物魔魂" || petTabPlayer != "0人物" || petTabPet != "6宠物" {
		t.Fatalf("切换宠物页签显示异常: avatar=%q tabP=%q tabPet=%q", petAvatar, petTabPlayer, petTabPet)
	}
	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.MohunTabPlayer).AddInt(0))
	_ = drainPackets(c2, 180*time.Millisecond)

	// 补充精粹至 250 后点击“碎片兑换” -> 点击“买入精品”（200精粹），余 50 精粹占第0格、新魔魂占第1格，随后佩戴
	ms.Fragments = 250
	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.MohunBtnExchange).AddInt(0))
	exPageReplies := drainPackets(c2, 180*time.Millisecond)
	var exOpened bool
	for _, p := range exPageReplies {
		if p.OpCode == protocol.OpUITextInjector {
			if wid, _ := p.GetInteger(1); int32(wid) == app.MohunFormBase {
				if txt, _ := p.GetString(3); strings.Contains(txt, "碎片兑换") {
					exOpened = true
				}
			}
		}
	}
	if !exOpened {
		t.Fatalf("点击碎片兑换未打开兑换子页")
	}

	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.MohunSubBtnA).AddInt(0))
	_ = drainPackets(c2, 180*time.Millisecond)
	if len(ms.Bag) != 1 || ms.Fragments != 50 || ms.Bag[0].Quality != config.QualityExquisite {
		t.Fatalf("魔魂精粹买入精品失败: bag=%+v frags=%d", ms.Bag, ms.Fragments)
	}
	exOrb := ms.Bag[0]

	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.MohunSubBtnBack).AddInt(0))
	_ = drainPackets(c2, 180*time.Millisecond)

	// 在魔魂背包第 1 格（index=1，第0格为 50 精粹）触发弹出菜单 action=1 佩戴魔魂
	dispatchTableAction := func(tableID int32, cellIdx int, token int64, action int32) []*protocol.Packet {
		pkt := protocol.NewPacket(protocol.OpUIForm).
			AddShort(2).
			AddInt(tableID).
			AddInt(0).
			AddInt(int32(token)).
			AddInt(0).
			AddInt(0).
			AddInt(action).
			AddString("").
			AddInt(int32(cellIdx))
		go session.Dispatch(pkt)
		return drainPackets(c2, 200*time.Millisecond)
	}

	_ = dispatchTableAction(app.MohunBagTable, 1, exOrb.InstanceID, 1)
	if ms.Equipped[0] == nil || ms.Equipped[0].InstanceID != exOrb.InstanceID || len(ms.Bag) != 0 {
		t.Fatalf("背包菜单佩戴魔魂失败: eq=%+v bag=%+v", ms.Equipped[0], ms.Bag)
	}

	// 验证已佩戴与背包魔魂图标角标均已隐藏（badge=0），以及卖出上品魔魂正常转化为魔魂经验且不增加精粹
	sellOrb := app.NewMohunOrb(4, config.QualityFine)
	ms.Bag = append(ms.Bag, sellOrb)
	go session.OpenMohunPanelOnTab(0)
	panelReplies := drainPackets(c2, 150*time.Millisecond)
	var refreshedEquipText, refreshedBagText string
	for _, p := range panelReplies {
		if p.OpCode == protocol.OpUITextInjector {
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			switch int32(wid) {
			case app.MohunEquipTable:
				refreshedEquipText = txt
			case app.MohunBagTable:
				refreshedBagText = txt
			}
		}
	}
	if !strings.Contains(refreshedEquipText, "@0@0@") {
		t.Fatalf("已佩戴魔魂图标不应显示等级角标: %q", refreshedEquipText)
	}
	if !strings.Contains(refreshedBagText, "@0@0@") {
		t.Fatalf("背包魔魂图标不应显示等级角标: %q", refreshedBagText)
	}
	fragsPreMenuSell := ms.Fragments
	expPreMenuSell := ms.ExpPool
	_ = dispatchTableAction(app.MohunBagTable, 1, sellOrb.InstanceID, 4)
	if ms.ExpPool != expPreMenuSell+125 || ms.Fragments != fragsPreMenuSell || len(ms.Bag) != 0 {
		t.Fatalf("背包菜单卖出上品魔魂应增加 125 魔魂经验且精粹不变: exp=%d->%d frags=%d->%d bag=%+v",
			expPreMenuSell, ms.ExpPool, fragsPreMenuSell, ms.Fragments, ms.Bag)
	}

	// 查看已佩戴槽位 0 属性子页并在详情内点击卸下、再重新佩戴
	detailReplies := dispatchTableAction(app.MohunEquipTable, 0, exOrb.InstanceID, 3)
	var detailTitle, detailUI string
	for _, p := range detailReplies {
		if p.OpCode == protocol.OpUITextInjector {
			if wid, _ := p.GetInteger(1); int32(wid) == app.MohunFormBase {
				detailTitle, _ = p.GetString(3)
			}
		}
		if p.OpCode == protocol.OpMapAssets && len(p.Elements) >= 3 {
			if subCmd, _ := p.GetByte(0); subCmd == 44 {
				if uiBytes, ok := p.GetBytes(2); ok {
					detailUI = string(uiBytes)
				}
			}
		}
	}
	if !strings.Contains(detailTitle, "魔魂属性") {
		t.Fatalf("查看魔魂属性详情页未正常打开: %q", detailTitle)
	}
	for _, wantField := range []string{"魔魂名称：", "属性加成：", "升级所需经验：", "当前等级："} {
		if !strings.Contains(detailUI, wantField) {
			t.Fatalf("魔魂属性详情页缺少预期字段 %q", wantField)
		}
	}
	for _, bannedField := range []string{"持有魔魂经验", "卖出可得", "当前状态", "（", "）"} {
		if strings.Contains(detailUI, bannedField) {
			t.Fatalf("魔魂属性详情页不应包含字段 %q", bannedField)
		}
	}

	// 点击详情页“卸下魔魂”（BtnA）再点击“返回魔魂”
	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.MohunSubBtnA).AddInt(0))
	_ = drainPackets(c2, 180*time.Millisecond)
	if ms.Equipped[0] != nil || len(ms.Bag) != 1 {
		t.Fatalf("详情页卸下魔魂失败: eq=%+v bag=%+v", ms.Equipped[0], ms.Bag)
	}
	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.MohunSubBtnBack).AddInt(0))
	_ = drainPackets(c2, 180*time.Millisecond)

	// 重新佩戴（当前精粹保持 50 仅占第 0 格，故该魔魂位于背包 index=1）
	_ = dispatchTableAction(app.MohunBagTable, 1, exOrb.InstanceID, 1)
	if ms.Equipped[0] == nil {
		t.Fatalf("重新佩戴魔魂失败")
	}

	// 验证菜单 361000 打开【猎魔】显示 48 格临时背包、选档高亮通宝且不扣费、通宝直扣与仙晶抵扣确认弹窗
	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.LiemoMenuResource).AddInt(0))
	huntPageReplies := drainPackets(c2, 180*time.Millisecond)
	var huntTitle, huntTableText string
	var hasHuntForm bool
	for _, p := range huntPageReplies {
		if p.OpCode == protocol.OpUITextInjector {
			wid, _ := p.GetInteger(1)
			txt, _ := p.GetString(3)
			switch int32(wid) {
			case app.MohunFormBase:
				huntTitle = txt
			case app.MohunHuntTable:
				huntTableText = txt
			case 360049:
				t.Fatalf("猎魔界面不应再下发冗余信息框文案: %q", txt)
			}
		}
		if p.OpCode == protocol.OpMapAssets {
			hasHuntForm = true
		}
	}
	if !hasHuntForm || !strings.Contains(huntTitle, "猎魔") || len(strings.Split(huntTableText, "_@")) != app.MohunHuntBagCapacity {
		t.Fatalf("菜单 361000 打开猎魔界面异常: hasForm=%v title=%q huntCells=%d", hasHuntForm, huntTitle, len(strings.Split(huntTableText, "_@")))
	}

	// 点击首档猎手头像仅切换选中档位，高亮 [5通宝] 且不扣通宝与仙晶
	crystalsBeforeHunt := player.Wealth.ImmortalCrystals
	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.MohunHuntNpc1).AddInt(0))
	npc1Replies := drainPackets(c2, 180*time.Millisecond)
	var reopenedHuntForm bool
	var cost1Text string
	for _, p := range npc1Replies {
		if p.OpCode == protocol.OpMapAssets {
			reopenedHuntForm = true
		}
		if p.OpCode == protocol.OpUITextInjector {
			if wid, _ := p.GetInteger(1); int32(wid) == app.MohunHuntCost1 {
				cost1Text, _ = p.GetString(3)
			}
		}
	}
	if reopenedHuntForm || player.Wealth.ImmortalCrystals != crystalsBeforeHunt || cost1Text != "5[5通宝]" {
		t.Fatalf("点击首档猎手应当高亮[5通宝]且不扣费、不重发Form: reopened=%v crystals=%d->%d cost1=%q",
			reopenedHuntForm, crystalsBeforeHunt, player.Wealth.ImmortalCrystals, cost1Text)
	}

	// 持有 5 通宝时点击【猎魔一次】直接扣 5 通宝且不弹仙晶确认框
	player.AddTongBao(5)
	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.MohunHuntBtnOnce).AddInt(0))
	onceReplies := drainPackets(c2, 180*time.Millisecond)
	for _, p := range onceReplies {
		if p.OpCode == protocol.OpMapAssets {
			t.Fatalf("点击猎魔一次应当原地刷新，不应重发 Form 360")
		}
		if p.OpCode == protocol.OpNPCDialog {
			t.Fatalf("通宝充足时不应弹出仙晶抵扣确认框")
		}
	}
	if player.GetTongBao() != 0 || player.Wealth.ImmortalCrystals != crystalsBeforeHunt {
		t.Fatalf("通宝充足猎魔一次应仅扣 5 通宝: tb=%d crystals=%d(want %d)", player.GetTongBao(), player.Wealth.ImmortalCrystals, crystalsBeforeHunt)
	}

	// 切换至第 4 档（30 通宝），无通宝时点击【猎魔10次】应先弹出仙晶抵扣确认框（暂不扣仙晶）
	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.MohunHuntNpc4).AddInt(0))
	npc4Replies := drainPackets(c2, 180*time.Millisecond)
	var cost4Text string
	for _, p := range npc4Replies {
		if p.OpCode == protocol.OpUITextInjector {
			if wid, _ := p.GetInteger(1); int32(wid) == app.MohunHuntCost4 {
				cost4Text, _ = p.GetString(3)
			}
		}
	}
	if player.Wealth.ImmortalCrystals != crystalsBeforeHunt || cost4Text != "5[30通宝]" {
		t.Fatalf("切换四档猎手不应扣费且应高亮[30通宝]: crystals=%d cost4=%q", player.Wealth.ImmortalCrystals, cost4Text)
	}

	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.MohunHuntBtnTen).AddInt(0))
	confirmPromptReplies := drainPackets(c2, 180*time.Millisecond)
	var gotConfirmDlg bool
	var confirmPrompt string
	for _, p := range confirmPromptReplies {
		if p.OpCode == protocol.OpNPCDialog {
			sc, _ := p.GetInteger(0)
			dlgID, _ := p.GetInteger(1)
			msg, _ := p.GetString(2)
			if sc == 4 && int32(dlgID) == app.MohunHuntConfirmDialogID {
				gotConfirmDlg = true
				confirmPrompt = msg
			}
		}
	}
	if !gotConfirmDlg || !strings.Contains(confirmPrompt, "仙晶抵扣") || player.Wealth.ImmortalCrystals != crystalsBeforeHunt {
		t.Fatalf("通宝不足点击猎魔10次应弹确认框且暂不扣仙晶: dlg=%v prompt=%q crystals=%d", gotConfirmDlg, confirmPrompt, player.Wealth.ImmortalCrystals)
	}

	// 确认使用仙晶抵扣后立即扣除 300 仙晶并原地刷新临时背包
	go session.Dispatch(protocol.NewPacket(protocol.OpNPCDialog).AddByte(4).AddInt(app.MohunHuntConfirmDialogID))
	tenReplies := drainPackets(c2, 180*time.Millisecond)
	var refreshedTable bool
	for _, p := range tenReplies {
		if p.OpCode == protocol.OpMapAssets {
			t.Fatalf("确认仙晶抵扣后应当原地刷新，不应重发 Form 360")
		}
		if p.OpCode == protocol.OpUITextInjector {
			if wid, _ := p.GetInteger(1); int32(wid) == app.MohunHuntTable {
				refreshedTable = true
			}
		}
	}
	if !refreshedTable || player.Wealth.ImmortalCrystals != crystalsBeforeHunt-300 {
		t.Fatalf("确认仙晶抵扣后应扣 300 仙晶并刷新表格: refreshed=%v crystals=%d(want %d)", refreshedTable, player.Wealth.ImmortalCrystals, crystalsBeforeHunt-300)
	}

	// 注入确定性经验丹与仙品魔魂，验证界面点击【全部卖出】与【提取到主背包】
	ms.HuntBag = append(ms.HuntBag, app.NewMohunExpPill(), app.NewMohunOrb(1, config.QualityImmortal))
	expPreHuntSellAll := ms.ExpPool
	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.MohunHuntBtnSellAll).AddInt(0))
	_ = drainPackets(c2, 180*time.Millisecond)
	if ms.ExpPool < expPreHuntSellAll+500 {
		t.Fatalf("猎魔界面点击全部卖出未结算经验丹与低阶魔魂: before=%d after=%d", expPreHuntSellAll, ms.ExpPool)
	}

	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.MohunHuntBtnExtract).AddInt(0))
	_ = drainPackets(c2, 180*time.Millisecond)
	if len(ms.Bag) == 0 {
		t.Fatalf("点击提取到主背包未将魔魂转入主背包")
	}
	// 清空主背包占用后预留 1 颗临时背包魔魂用于后续存档还原校验
	ms.Bag = nil
	savedHuntOrb := app.NewMohunOrb(5, config.QualityImmortal)
	ms.HuntBag = []*app.MohunOrb{savedHuntOrb}
	player.AddTongBao(77)

	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.MohunSoftRight).AddInt(0))
	_ = drainPackets(c2, 180*time.Millisecond)

	// 背包扩容：8 格扩至 16 格，消耗 100 仙晶（不扣银两）
	crystalsPreExpand := player.Wealth.ImmortalCrystals
	silverPreExpand2 := player.Wealth.SilverCoins
	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.MohunBtnExpand).AddInt(0))
	expandReplies := drainPackets(c2, 200*time.Millisecond)
	var bag16Text string
	for _, p := range expandReplies {
		if p.OpCode == protocol.OpUITextInjector {
			if wid, _ := p.GetInteger(1); int32(wid) == app.MohunBagTable {
				bag16Text, _ = p.GetString(3)
			}
		}
	}
	if player.MohunBagCapacity() != 16 || len(strings.Split(bag16Text, "_@")) != 16 {
		t.Fatalf("魔魂背包扩容后格数异常: cap=%d cells=%d", player.MohunBagCapacity(), len(strings.Split(bag16Text, "_@")))
	}
	if player.Wealth.ImmortalCrystals != crystalsPreExpand-100 || player.Wealth.SilverCoins != silverPreExpand2 {
		t.Fatalf("界面扩容应扣除 100 仙晶: crystals=%d(want %d) silver=%d(want %d)", player.Wealth.ImmortalCrystals, crystalsPreExpand-100, player.Wealth.SilverCoins, silverPreExpand2)
	}

	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.MohunBtnSort).AddInt(0))
	_ = drainPackets(c2, 150*time.Millisecond)

	go session.Dispatch(protocol.NewPacket(protocol.OpUIForm).AddShort(2).AddInt(app.MohunSoftRight).AddInt(0))
	closeReplies := drainPackets(c2, 150*time.Millisecond)
	var closedForm bool
	for _, p := range closeReplies {
		if p.OpCode == protocol.OpUIForm {
			sc, _ := p.GetInteger(0)
			fid, _ := p.GetInteger(1)
			if sc == 5 && int32(fid) == app.MohunFormID {
				closedForm = true
			}
		}
	}
	if !closedForm {
		t.Fatalf("魔魂主界面按返回未发送关闭 Form 360 指令")
	}

	// 持久化存档与读档一致性验证
	wantStats := player.TotalStats
	rec, err := player.ToRecord()
	if err != nil {
		t.Fatalf("魔魂存档序列化失败: %v", err)
	}
	restored, err := app.NewPlayerFromRecord(rec)
	if err != nil {
		t.Fatalf("魔魂读档还原失败: %v", err)
	}
	if restored.Mohun == nil || restored.Mohun.Equipped[0] == nil || restored.Mohun.Equipped[0].InstanceID != exOrb.InstanceID {
		t.Fatalf("读档后已佩戴魔魂数据丢失: %+v", restored.Mohun)
	}
	if restored.Mohun.ExpandCount != 1 || restored.Mohun.ExpPool != ms.ExpPool || restored.TotalStats != wantStats {
		t.Fatalf("读档后扩容次数、魔魂经验或战斗属性不一致: expand=%d expPool=%d(%d) wantStats=%+v gotStats=%+v",
			restored.Mohun.ExpandCount, restored.Mohun.ExpPool, ms.ExpPool, wantStats, restored.TotalStats)
	}
	if len(restored.Mohun.HuntBag) != 1 || restored.Mohun.HuntBag[0].InstanceID != savedHuntOrb.InstanceID {
		t.Fatalf("读档后猎魔临时背包数据丢失: huntBag=%+v", restored.Mohun.HuntBag)
	}
	if restored.Wealth.TongBao != 77 {
		t.Fatalf("读档后通宝余额丢失: got=%d want=77", restored.Wealth.TongBao)
	}
}
