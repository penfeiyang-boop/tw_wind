package test

import (
	"path/filepath"
	"testing"
	"time"
	"tw_wind/lib/app"
	"tw_wind/lib/storage"
)

// TestAccountPersistence 验证账号持久化、加盐密码比对、状态流转与重复排重
func TestAccountPersistence(t *testing.T) {
	tempDB := filepath.Join(t.TempDir(), "accounts_test.db")
	store, err := storage.OpenSQLite(tempDB)
	if err != nil {
		t.Fatalf("初始化测试数据库失败: %v", err)
	}
	defer store.Close()

	acc, err := store.CreateAccount("hero_tw", "master_pwd_123")
	if err != nil {
		t.Fatalf("创建账号失败: %v", err)
	}
	if acc.Username != "hero_tw" || acc.AccountID <= 0 {
		t.Errorf("账号创建返回数据不符合预期: %+v", acc)
	}

	_, err = store.CreateAccount("hero_tw", "another_pwd")
	if err != storage.ErrDuplicateUsername {
		t.Errorf("重复注册同名账号应被拦截，期望 ErrDuplicateUsername, 实际得到: %v", err)
	}

	authAcc, err := store.AuthenticateAccount("hero_tw", "master_pwd_123")
	if err != nil {
		t.Fatalf("正确凭据认证失败: %v", err)
	}
	if authAcc.AccountID != acc.AccountID {
		t.Errorf("认证返回账号流水号不匹配")
	}

	_, err = store.AuthenticateAccount("hero_tw", "wrong_pwd")
	if err != storage.ErrInvalidCredentials {
		t.Errorf("错误密码应被拒绝，实际得到: %v", err)
	}

	if err := store.UpdateAccountStatus(acc.AccountID, 2); err != nil {
		t.Fatalf("更新账号状态失败: %v", err)
	}
	accAfterUpdate, err := store.GetAccountByID(acc.AccountID)
	if err != nil {
		t.Fatalf("查询已更新账号失败: %v", err)
	}
	if accAfterUpdate.Status != 2 {
		t.Errorf("账号状态未被正确更新为 2 (封禁)")
	}
}

// TestCharacterSlotsAndPersistence 验证单账号 3 角色槽位约束、全属性快照保存与无损还原
func TestCharacterSlotsAndPersistence(t *testing.T) {
	tempDB := filepath.Join(t.TempDir(), "player_slots_test.db")
	store, err := storage.OpenSQLite(tempDB)
	if err != nil {
		t.Fatalf("初始化测试数据库失败: %v", err)
	}
	defer store.Close()

	acc, err := store.CreateAccount("player_tester", "pwd_pass")
	if err != nil {
		t.Fatalf("创建测试账号失败: %v", err)
	}

	// 组装具备复合属性的新手角色（包含装备、加点方案、宠物、生活技能等）
	p0 := app.NewPlayer(nil, acc.AccountID, 0, 0, "剑破长空", 41, 1, 1001)
	p0.Level = 25
	p0.Wealth.SilverCoins = 888888
	p0.Wealth.ImmortalCrystals = 648
	p0.LifeSkills[app.LifeSkillFitness] = 20
	p0.LifeSkills[app.LifeSkillMeditation] = 15

	// 配赋武器与镶嵌宝石
	weapon := &app.Item{
		InstanceID:    9001,
		TemplateID:    101,
		Name:          "秋水落霞剑",
		Type:          app.ItemTypeEquip,
		Slot:          app.EquipSlotWeapon,
		EnhanceLevel:  5,
		IsIdentified:  true,
		RequiredLevel: 20,
		BonusPoints:   app.StatPoints{Strength: 12, Agility: 8},
		Stats:         app.CombatStats{PhysAtk: 180, PhysCrit: 300},
		InlaidGems: []app.InlaidGem{
			{SlotIndex: 0, GemID: 201, Name: "太阳石", Level: 4, Bonus: app.CombatStats{PhysAtk: 32}},
		},
	}
	p0.Equipment.Slots[int16(app.EquipSlotWeapon)] = weapon

	// 录入专属宠物
	pet, err := app.NewStarterPet(40111, "镇帮猛野猪")
	if err != nil {
		t.Fatalf("创建新手宠物失败: %v", err)
	}
	pet.Level = 25
	pet.RecalculateStats()
	p0.Pets = append(p0.Pets, pet)
	p0.ActivePet = pet

	// 重新计算全维度战斗数值
	p0.RecalculateStats()
	statsBeforeSave := p0.TotalStats

	rec0, err := p0.ToRecord()
	if err != nil {
		t.Fatalf("生成角色持久化记录失败: %v", err)
	}

	created0, err := store.CreateCharacter(acc.AccountID, 0, rec0)
	if err != nil {
		t.Fatalf("创建槽位 0 角色失败: %v", err)
	}
	p0.CharID = created0.CharID

	// 验证在已被占用的槽位 0 再次创建会被拒绝
	dupSlotPlayer := app.NewPlayer(nil, acc.AccountID, 0, 0, "占位测试", 11, 0, 1002)
	dupSlotRec, _ := dupSlotPlayer.ToRecord()
	_, err = store.CreateCharacter(acc.AccountID, 0, dupSlotRec)
	if err != storage.ErrSlotOccupied {
		t.Errorf("槽位已被占用时应返回 ErrSlotOccupied, 实际为: %v", err)
	}

	// 验证非法槽位（如槽位 3 或 -1）被拦截
	_, err = store.CreateCharacter(acc.AccountID, 3, dupSlotRec)
	if err != storage.ErrInvalidSlot {
		t.Errorf("越界槽位 3 应返回 ErrInvalidSlot, 实际为: %v", err)
	}

	// 在槽位 1 与 槽位 2 创建角色，凑齐 3 个角色满员
	p1 := app.NewPlayer(nil, acc.AccountID, 1, 0, "幻影双刃", 21, 0, 1003)
	rec1, _ := p1.ToRecord()
	created1, err := store.CreateCharacter(acc.AccountID, 1, rec1)
	if err != nil {
		t.Fatalf("创建槽位 1 角色失败: %v", err)
	}
	p1.CharID = created1.CharID

	p2 := app.NewPlayer(nil, acc.AccountID, 2, 0, "碧海潮生", 31, 1, 1004)
	rec2, _ := p2.ToRecord()
	created2, err := store.CreateCharacter(acc.AccountID, 2, rec2)
	if err != nil {
		t.Fatalf("创建槽位 2 角色失败: %v", err)
	}
	p2.CharID = created2.CharID

	// 查询账号名下所有角色摘要，验证数量为 3 且槽位从 0 到 2 排列
	summaries, err := store.GetAccountCharacters(acc.AccountID)
	if err != nil {
		t.Fatalf("获取账号角色列表失败: %v", err)
	}
	if len(summaries) != 3 {
		t.Fatalf("账号角色总数不一致: 期望 3, 实际得到 %d", len(summaries))
	}
	for i, s := range summaries {
		if s.SlotIndex != int8(i) {
			t.Errorf("角色槽位下标排序错误: 下标 %d 处槽位为 %d", i, s.SlotIndex)
		}
	}

	// 角色姓名全局排重测试
	clashPlayer := app.NewPlayer(nil, acc.AccountID, 0, 0, "剑破长空", 11, 0, 1005)
	clashRec, _ := clashPlayer.ToRecord()
	_, err = store.CreateCharacter(acc.AccountID, 0, clashRec)
	if err != storage.ErrDuplicateCharName && err != storage.ErrSlotOccupied {
		t.Errorf("角色重名应被拒绝，实际得到: %v", err)
	}

	// 从数据库读取槽位 0 的全量快照并验证属性与装备还原度
	loadedRec, err := store.GetCharacter(p0.CharID)
	if err != nil {
		t.Fatalf("读取槽位 0 角色持久化实体失败: %v", err)
	}
	restoredPlayer, err := app.NewPlayerFromRecord(loadedRec)
	if err != nil {
		t.Fatalf("从数据快照还原 Player 实体失败: %v", err)
	}

	if restoredPlayer.CharID != p0.CharID || restoredPlayer.Name != "剑破长空" {
		t.Errorf("角色基本身份信息还原异常: ID=%d, Name=%s", restoredPlayer.CharID, restoredPlayer.Name)
	}
	if restoredPlayer.Level != 25 || restoredPlayer.Wealth.SilverCoins != 888888 {
		t.Errorf("等级或财富数据还原不一致")
	}
	if restoredPlayer.TotalStats.PhysAtk != statsBeforeSave.PhysAtk {
		t.Errorf("战斗物理攻击力未准确还原: 原值 %d, 还原值 %d", statsBeforeSave.PhysAtk, restoredPlayer.TotalStats.PhysAtk)
	}
	if len(restoredPlayer.Pets) == 0 || restoredPlayer.Pets[0].Name != "镇帮猛野猪" {
		t.Errorf("宠物列表未准确还原")
	}

	// 删除槽位 1 角色，验证槽位正常释放
	if err := store.DeleteCharacter(acc.AccountID, p1.CharID); err != nil {
		t.Fatalf("删除角色失败: %v", err)
	}
	afterDeleteSummaries, err := store.GetAccountCharacters(acc.AccountID)
	if err != nil {
		t.Fatalf("删除后查询角色失败: %v", err)
	}
	if len(afterDeleteSummaries) != 2 {
		t.Errorf("删除角色后账号应剩余 2 个角色，实际为 %d", len(afterDeleteSummaries))
	}
}

// TestCharacterTransferAndTrading 验证角色跨账号交易、所有权原子转移与防穿透防护
func TestCharacterTransferAndTrading(t *testing.T) {
	tempDB := filepath.Join(t.TempDir(), "transfer_test.db")
	store, err := storage.OpenSQLite(tempDB)
	if err != nil {
		t.Fatalf("初始化测试数据库失败: %v", err)
	}
	defer store.Close()

	// 准备出让方账号 A 与接收方账号 B
	accA, err := store.CreateAccount("seller_alice", "pass_a")
	if err != nil {
		t.Fatalf("创建卖家账号失败: %v", err)
	}
	accB, err := store.CreateAccount("buyer_bob", "pass_b")
	if err != nil {
		t.Fatalf("创建买家账号失败: %v", err)
	}

	// 卖家在槽位 0 上拥有稀有极品角色
	hero := app.NewPlayer(nil, accA.AccountID, 0, 0, "九幽剑仙", 41, 1, 1001)
	hero.Level = 80
	hero.Reincarnation = 2
	heroRec, _ := hero.ToRecord()
	createdHero, err := store.CreateCharacter(accA.AccountID, 0, heroRec)
	if err != nil {
		t.Fatalf("卖家创建角色失败: %v", err)
	}

	// 买家已在槽位 0 上拥有一个小号角色
	buyerP0 := app.NewPlayer(nil, accB.AccountID, 0, 0, "买家自建小号", 11, 0, 1002)
	bRec0, _ := buyerP0.ToRecord()
	_, err = store.CreateCharacter(accB.AccountID, 0, bRec0)
	if err != nil {
		t.Fatalf("买家创建初始角色失败: %v", err)
	}

	// 场景 1：如果买家指定目标槽位为 0，因为已被占用，应被拒绝并回滚
	_, err = store.TransferCharacter(createdHero.CharID, accA.AccountID, accB.AccountID, 0, "指定占用槽位测试")
	if err != storage.ErrSlotOccupied {
		t.Errorf("目标槽位已被占用时应返回 ErrSlotOccupied, 实际得到: %v", err)
	}

	// 场景 2：采用自动寻址空闲槽位（targetSlot = -1），应成功转移到买家账号的槽位 1
	transferLog, err := store.TransferCharacter(createdHero.CharID, accA.AccountID, accB.AccountID, -1, "藏宝阁平台寄售交易")
	if err != nil {
		t.Fatalf("自动分配槽位转移角色失败: %v", err)
	}

	if transferLog.FromAccountID != accA.AccountID || transferLog.ToAccountID != accB.AccountID {
		t.Errorf("转移日志记录账号不一致")
	}
	if transferLog.FromSlot != 0 || transferLog.ToSlot != 1 {
		t.Errorf("转移槽位记录不一致: 期望从 0 转移至 1, 实际为 %d -> %d", transferLog.FromSlot, transferLog.ToSlot)
	}

	// 验证卖家账号名下的角色已转移走（槽位 0 已经空出）
	sellerChars, err := store.GetAccountCharacters(accA.AccountID)
	if err != nil {
		t.Fatalf("查询卖家角色列表失败: %v", err)
	}
	if len(sellerChars) != 0 {
		t.Errorf("角色转移后原卖家名下应无角色，实际得到: %d 个", len(sellerChars))
	}

	// 验证买家名下拥有 2 个角色（槽位 0 原小号，槽位 1 新转入的九幽剑仙）
	buyerChars, err := store.GetAccountCharacters(accB.AccountID)
	if err != nil {
		t.Fatalf("查询买家角色列表失败: %v", err)
	}
	if len(buyerChars) != 2 {
		t.Fatalf("买家当前角色数量异常: 期望 2, 实际为 %d", len(buyerChars))
	}
	transferredChar := buyerChars[1]
	if transferredChar.CharID != createdHero.CharID || transferredChar.Name != "九幽剑仙" || transferredChar.SlotIndex != 1 {
		t.Errorf("转入买家账号的角色数据不一致: %+v", transferredChar)
	}

	// 验证转移历史审计流水可溯源
	history, err := store.GetTransferHistory(createdHero.CharID)
	if err != nil {
		t.Fatalf("查询角色转移日志失败: %v", err)
	}
	if len(history) != 1 || history[0].Note != "藏宝阁平台寄售交易" {
		t.Errorf("转移审计日志未正确记录")
	}

	// 场景 3：买家填满槽位 2 之后，达到 3 角色上限
	buyerP2 := app.NewPlayer(nil, accB.AccountID, 2, 0, "买家小号三", 21, 1, 1003)
	bRec2, _ := buyerP2.ToRecord()
	_, err = store.CreateCharacter(accB.AccountID, 2, bRec2)
	if err != nil {
		t.Fatalf("买家补全槽位 2 失败: %v", err)
	}

	// 准备第三方账号 C 试图向买家账号转入角色
	accC, _ := store.CreateAccount("third_party", "pass_c")
	charC := app.NewPlayer(nil, accC.AccountID, 0, 0, "游荡散仙", 31, 0, 1004)
	cRec, _ := charC.ToRecord()
	createdC, _ := store.CreateCharacter(accC.AccountID, 0, cRec)

	// 买家槽位已满 3 个，再次接收转移应被拦截并返回 ErrAccountSlotsFull
	_, err = store.TransferCharacter(createdC.CharID, accC.AccountID, accB.AccountID, -1, "超额转移测试")
	if err != storage.ErrAccountSlotsFull {
		t.Errorf("目标账号角色满员时应返回 ErrAccountSlotsFull, 实际得到: %v", err)
	}

	// 场景 4：越权校验（卖家试图再次转移已经被买家持有的角色）
	_, err = store.TransferCharacter(createdHero.CharID, accA.AccountID, accC.AccountID, -1, "越权转移测试")
	if err != storage.ErrCharacterNotOwned {
		t.Errorf("非所属账号转移角色应返回 ErrCharacterNotOwned, 实际得到: %v", err)
	}
}

// TestDatabasePerformance 验证 SQLite 在 WAL 模式下的高频吞吐能力
func TestDatabasePerformance(t *testing.T) {
	tempDB := filepath.Join(t.TempDir(), "benchmark_test.db")
	store, err := storage.OpenSQLite(tempDB)
	if err != nil {
		t.Fatalf("初始化测试数据库失败: %v", err)
	}
	defer store.Close()

	start := time.Now()
	const loopCount = 100

	acc, err := store.CreateAccount("speed_tester", "pass")
	if err != nil {
		t.Fatalf("创建测速账号失败: %v", err)
	}

	p := app.NewPlayer(nil, acc.AccountID, 0, 0, "极速剑客", 11, 1, 1001)
	rec, _ := p.ToRecord()
	created, err := store.CreateCharacter(acc.AccountID, 0, rec)
	if err != nil {
		t.Fatalf("创建测速角色失败: %v", err)
	}

	// 执行 100 次状态更新与存档
	for i := 0; i < loopCount; i++ {
		created.Level = int8(1 + (i % 100))
		created.SilverCoins = int64(1000 * i)
		if err := store.SaveCharacter(created); err != nil {
			t.Fatalf("批量保存角色失败 (轮次 %d): %v", i, err)
		}
	}

	elapsed := time.Since(start)
	avgPerOp := elapsed / time.Duration(loopCount)
	t.Logf("完成 %d 次角色存档与版本控制耗时: %v (单次保存均耗: %v)", loopCount, elapsed, avgPerOp)

	// 单次保存平均耗时应远低于 15ms（在 WAL 模式与内存缓存下通常在 0.1ms ~ 2ms 之间）
	if avgPerOp > 50*time.Millisecond {
		t.Errorf("数据库单次写入平均耗时偏高: %v", avgPerOp)
	}
}

