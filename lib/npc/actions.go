package npc

import (
	"fmt"
	"math"
	"tw_wind/lib/protocol"
)

// SessionBridge 隔离网络长连接细节，使交互动作逻辑可独立复用与单测
type SessionBridge interface {
	SendPacket(pkt *protocol.Packet) error
	SendNotice(msg string)
	SendSysMsg(msg string)
	GetPlayer() PlayerBridge
	SwitchScene(targetMapID int32, targetX, targetY int16) bool
	SyncWealth()
	SyncExperience()
	SavePlayer() error
	StartTrialBattle(npc *Definition) bool
	OpenForgeWorkshop(npc *Definition) bool
}

// PlayerBridge 隔离玩家实体细节，提供交互所需的核心数据读写接口
type PlayerBridge interface {
	GetID() int32
	GetName() string
	GetLevel() int8
	GetSilver() int64
	AddSilver(amount int64)
	DeductSilver(amount int64) bool
	GetCrystals() int32
	AddCrystals(amount int32)
	DeductCrystals(amount int32) bool
	GetExp() int64
	AddExp(amount int64)
	GetPosition() (mapID int32, x, y int16)
	EquipGear(info EquippedItemInfo) error
	AddBagGear(info EquippedItemInfo) error
	AddBagConsumable(prototypeID int32, name string, count int32, description string) error
	CanClaimDailyReward(npcID int32, maxDaily int) bool
	RecordDailyRewardClaim(npcID int32)
	GetFirstGear() (*EquippedItemInfo, bool)
	EnhanceGear() (*EquippedItemInfo, error)
	GetCombatPower() int32
}

// ActionContext 封装单次交互的上下文数据
type ActionContext struct {
	Session SessionBridge
	Player  PlayerBridge
	NPC     *Definition
	SubCmd  int8
}

// ActionHandler 模块化 NPC 点击与确认交互处理器
type ActionHandler interface {
	Category() Category
	OnClick(ctx *ActionContext) error
	OnConfirm(ctx *ActionContext) error
	OnPurchase(ctx *ActionContext, prototypeID int32, quantity int32) error
}

// BaseHandler 提供默认空实现，子类只需重载所需行为
type BaseHandler struct {
	cat Category
}

// Category 返回处理器所属的业务分类
func (h *BaseHandler) Category() Category {
	return h.cat
}

// OnClick 默认点击行为
func (h *BaseHandler) OnClick(ctx *ActionContext) error {
	return nil
}

// OnConfirm 默认确认行为
func (h *BaseHandler) OnConfirm(ctx *ActionContext) error {
	return nil
}

// OnPurchase 默认购买行为
func (h *BaseHandler) OnPurchase(ctx *ActionContext, prototypeID int32, quantity int32) error {
	ctx.Session.SendNotice("该角色暂不支持商品选购。")
	return nil
}

// sendInteractionReceipt 统一发送客户端交互确认回执（OpCode 2405 SubCmd 3）
func sendInteractionReceipt(session SessionBridge) error {
	pkt := protocol.NewPacket(protocol.OpNPCInteract)
	pkt.AddByte(3)
	return session.SendPacket(pkt)
}

// sendConfirmationDialog 统一发送客户端弹窗确认提示（OpCode 1176 SubCmd 4）
func sendConfirmationDialog(session SessionBridge, npcID int32, prompt string) error {
	pkt := protocol.NewPacket(protocol.OpNPCDialog)
	pkt.AddByte(4)
	pkt.AddInt(npcID)
	pkt.AddString(prompt)
	return session.SendPacket(pkt)
}

// ShopActionHandler 商店交易类 NPC 动作处理器
type ShopActionHandler struct {
	BaseHandler
}

// NewShopActionHandler 创建商店动作处理器
func NewShopActionHandler() *ShopActionHandler {
	return &ShopActionHandler{BaseHandler: BaseHandler{cat: CategoryShop}}
}

// OnClick 玩家点击商店 NPC 时，先发交互回执，再发相机窗口包与商品货单包
func (h *ShopActionHandler) OnClick(ctx *ActionContext) error {
	if err := sendInteractionReceipt(ctx.Session); err != nil {
		return err
	}

	if ctx.NPC.Shop == nil || len(ctx.NPC.Shop.Goods) == 0 {
		ctx.Session.SendNotice("掌柜盘点存货中，暂无货品上架。")
		return nil
	}

	// 下发打开商店窗体指令（OpCode 1010，使用标准 Form 7 商店参数 Action 0 与 SubCmd 250）
	openPkt := protocol.NewPacket(protocol.OpCameraAnchor)
	openPkt.AddInt(ctx.NPC.ID)
	openPkt.AddInt(ctx.Player.GetID())
	openPkt.AddShort(ctx.NPC.X)
	openPkt.AddShort(0)
	openPkt.AddShort(ctx.NPC.Y)
	openPkt.AddInt(7)
	openPkt.AddShort(250)
	if err := ctx.Session.SendPacket(openPkt); err != nil {
		return err
	}

	goods := ctx.NPC.Shop.Goods
	isCrystalShop := len(goods) > 0 && goods[0].PriceCrystal > 0 && goods[0].PriceSilver <= 0
	if isCrystalShop {
		// 仙晶专属商店使用 OpCode 1508 SubCmd 2 切换为仙晶结算模式（v.f = 4），
		// 并通过 OpCode 1508 SubCmd 1 下发商品清单，严禁发送 OpCode 1033 以免客户端 s.B(z2) 强行唤醒 7032/7034/7035 按键造成顶部重叠
		modePkt := protocol.NewPacket(protocol.OpMallPacket)
		modePkt.AddByte(2)
		if err := ctx.Session.SendPacket(modePkt); err != nil {
			return err
		}

		mallListPkt := protocol.NewPacket(protocol.OpMallPacket)
		mallListPkt.AddByte(1)
		mallListPkt.AddByte(int8(len(goods)))
		for idx, item := range goods {
			price := item.PriceCrystal
			if price <= 0 {
				price = item.PriceSilver
			}
			mallListPkt.AddInt(item.PrototypeID)
			mallListPkt.AddByte(1)
			mallListPkt.AddInt(price)
			mallListPkt.AddShort(int16(idx))
			mallListPkt.AddString(item.Name)
			mallListPkt.AddShort(1)
			mallListPkt.AddByte(3)
			mallListPkt.AddString("")
			mallListPkt.AddInt(0)
			mallListPkt.AddInt(item.PrototypeID)
			mallListPkt.AddInt(0)
			mallListPkt.AddString("")
			mallListPkt.AddByte(0)
		}
		return ctx.Session.SendPacket(mallListPkt)
	}

	// 普通银两商店下发标准在售物品清单（OpCode 1033）
	listPkt := protocol.NewPacket(protocol.OpShopPacket)
	listPkt.AddInt(ctx.NPC.ID)
	listPkt.AddInt(0)
	listPkt.AddInt(0)
	listPkt.AddInt(0)
	listPkt.AddShort(int16(len(goods)))
	for _, item := range goods {
		price := item.PriceSilver
		name := item.Name
		if price <= 0 && item.PriceCrystal > 0 {
			price = item.PriceCrystal
		}
		listPkt.AddInt(item.PrototypeID)
		listPkt.AddInt(price)
		listPkt.AddString(name)
		listPkt.AddShort(0)
		listPkt.AddShort(1)
		listPkt.AddInt(0)
		listPkt.AddInt(0)
	}
	for i := 0; i < 6; i++ {
		listPkt.AddInt(0)
	}
	return ctx.Session.SendPacket(listPkt)
}

// OnPurchase 购买商品扣除银两或仙晶并派发装备或道具
func (h *ShopActionHandler) OnPurchase(ctx *ActionContext, prototypeID int32, quantity int32) error {
	if quantity <= 0 {
		ctx.Session.SendNotice("购买数量必须大于零。")
		return nil
	}

	if ctx.NPC.Shop == nil {
		ctx.Session.SendNotice("该商家尚未营业。")
		return nil
	}

	var targetGoods *ShopGoods
	for i := range ctx.NPC.Shop.Goods {
		if ctx.NPC.Shop.Goods[i].PrototypeID == prototypeID {
			targetGoods = &ctx.NPC.Shop.Goods[i]
			break
		}
	}
	if targetGoods == nil {
		ctx.Session.SendNotice("该货品已下架或不存在。")
		return nil
	}
	if targetGoods.MaxBuyCount > 0 && quantity > targetGoods.MaxBuyCount {
		ctx.Session.SendNotice(fmt.Sprintf("单次购买数量超出限购上限（最多 %d 件）。", targetGoods.MaxBuyCount))
		return nil
	}

	// 仙晶专属商品结算
	if targetGoods.PriceCrystal > 0 {
		total64 := int64(targetGoods.PriceCrystal) * int64(quantity)
		if total64 <= 0 || total64 > math.MaxInt32 {
			ctx.Session.SendNotice("购买数量异常，请重新确认。")
			return nil
		}
		totalCrystal := int32(total64)
		if !ctx.Player.DeductCrystals(totalCrystal) {
			ctx.Session.SendNotice(fmt.Sprintf("仙晶不足！购买此神装需花费 %d 仙晶，当前所持不足。", totalCrystal))
			return nil
		}

		// 若为装备，放入玩家随身背包
		purchasedQty := quantity
		if targetGoods.Slot > 0 {
			info := EquippedItemInfo{
				InstanceID: 0,
				TemplateID: targetGoods.PrototypeID,
				Name:       targetGoods.Name,
				Slot:       targetGoods.Slot,
				Stats:      targetGoods.EquipStats,
			}
			addedCount := int32(0)
			for q := int32(0); q < quantity; q++ {
				if err := ctx.Player.AddBagGear(info); err != nil {
					ctx.Session.SendNotice("随身背包已满，未能容纳全部购买神装！")
					break
				}
				addedCount++
			}
			if addedCount < quantity {
				refund := (quantity - addedCount) * targetGoods.PriceCrystal
				ctx.Player.AddCrystals(refund)
				if addedCount == 0 {
					return nil
				}
				purchasedQty = addedCount
				totalCrystal = targetGoods.PriceCrystal * addedCount
			}
		} else {
			if err := ctx.Player.AddBagConsumable(targetGoods.PrototypeID, targetGoods.Name, quantity, targetGoods.Description); err != nil {
				ctx.Player.AddCrystals(totalCrystal)
				ctx.Session.SendNotice("随身背包已满，未能容纳购买的道具！")
				return nil
			}
		}

		ctx.Session.SyncWealth()
		_ = ctx.Session.SavePlayer()
		ctx.Session.SendNotice(fmt.Sprintf("购买成功：消耗 %d 仙晶购得【%s】x%d 并放入随身背包！", totalCrystal, targetGoods.Name, purchasedQty))
		ctx.Session.SendSysMsg(fmt.Sprintf("你在 %s 处消耗 %d 仙晶购得【%s】x%d，已放入随身背包。", ctx.NPC.Name, totalCrystal, targetGoods.Name, purchasedQty))
		return nil
	}

	// 银两商品结算
	totalCost := int64(targetGoods.PriceSilver) * int64(quantity)
	if targetGoods.PriceSilver > 0 && (totalCost <= 0 || totalCost/int64(quantity) != int64(targetGoods.PriceSilver)) {
		ctx.Session.SendNotice("购买数量异常，请重新确认。")
		return nil
	}
	if !ctx.Player.DeductSilver(totalCost) {
		ctx.Session.SendNotice(fmt.Sprintf("囊中羞涩！购买需花费 %d 银两，当前所持不足。", totalCost))
		return nil
	}

	// 若为普通银两装备，放入随身背包
	purchasedQty := quantity
	if targetGoods.Slot > 0 {
		info := EquippedItemInfo{
			InstanceID: 0,
			TemplateID: targetGoods.PrototypeID,
			Name:       targetGoods.Name,
			Slot:       targetGoods.Slot,
			Stats:      targetGoods.EquipStats,
		}
		addedCount := int32(0)
		for q := int32(0); q < quantity; q++ {
			if err := ctx.Player.AddBagGear(info); err != nil {
				ctx.Session.SendNotice("随身背包已满，未能容纳全部购买道具！")
				break
			}
			addedCount++
		}
		if addedCount < quantity {
			refund := int64(quantity-addedCount) * int64(targetGoods.PriceSilver)
			ctx.Player.AddSilver(refund)
			if addedCount == 0 {
				return nil
			}
			purchasedQty = addedCount
			totalCost = int64(targetGoods.PriceSilver) * int64(addedCount)
		}
	} else {
		if err := ctx.Player.AddBagConsumable(targetGoods.PrototypeID, targetGoods.Name, quantity, targetGoods.Description); err != nil {
			ctx.Player.AddSilver(totalCost)
			ctx.Session.SendNotice("随身背包已满，未能容纳购买的道具！")
			return nil
		}
	}

	ctx.Session.SyncWealth()
	_ = ctx.Session.SavePlayer()
	ctx.Session.SendNotice(fmt.Sprintf("购买成功：获得【%s】x%d，消耗银两 %d，已放入随身背包。", targetGoods.Name, purchasedQty, totalCost))
	ctx.Session.SendSysMsg(fmt.Sprintf("你在 %s 处购得【%s】x%d，已放入随身背包。", ctx.NPC.Name, targetGoods.Name, purchasedQty))
	return nil
}

// BattleActionHandler 战斗切磋与试炼类 NPC 动作处理器
type BattleActionHandler struct {
	BaseHandler
}

// NewBattleActionHandler 创建战斗动作处理器
func NewBattleActionHandler() *BattleActionHandler {
	return &BattleActionHandler{BaseHandler: BaseHandler{cat: CategoryBattle}}
}

// OnClick 弹出试炼开战确认窗
func (h *BattleActionHandler) OnClick(ctx *ActionContext) error {
	if err := sendInteractionReceipt(ctx.Session); err != nil {
		return err
	}

	prompt := "是否开始试炼战斗？"
	if ctx.NPC.Battle != nil && ctx.NPC.Battle.Prompt != "" {
		prompt = ctx.NPC.Battle.Prompt
	}
	return sendConfirmationDialog(ctx.Session, ctx.NPC.ID, prompt)
}

// OnConfirm 确认开战后启动回合制试炼战斗或进行试炼战果判定
func (h *BattleActionHandler) OnConfirm(ctx *ActionContext) error {
	battle := ctx.NPC.Battle
	if battle == nil {
		ctx.Session.SendNotice("该对手当前不在试炼状态。")
		return nil
	}

	if battle.IntroMessage != "" {
		ctx.Session.SendSysMsg(battle.IntroMessage)
	}

	if ctx.Session.StartTrialBattle(ctx.NPC) {
		return nil
	}

	// 兜底处理：未启用回合战斗引擎的桩会话直接派发试炼经验与银两
	ctx.Player.AddExp(battle.WinExp)
	ctx.Player.AddSilver(battle.WinSilver)
	ctx.Session.SyncExperience()
	ctx.Session.SyncWealth()

	victoryMsg := fmt.Sprintf("试炼大捷！战胜【%s】，获得修为经验 %d 点，银两 %d 两！", ctx.NPC.Name, battle.WinExp, battle.WinSilver)
	ctx.Session.SendNotice(victoryMsg)
	if battle.DefeatMessage != "" {
		ctx.Session.SendSysMsg(battle.DefeatMessage)
	}
	return nil
}

// RewardActionHandler 修行福利与奖励类 NPC 动作处理器
type RewardActionHandler struct {
	BaseHandler
}

// NewRewardActionHandler 创建奖励动作处理器
func NewRewardActionHandler() *RewardActionHandler {
	return &RewardActionHandler{BaseHandler: BaseHandler{cat: CategoryReward}}
}

// OnClick 弹出领取福利确认窗
func (h *RewardActionHandler) OnClick(ctx *ActionContext) error {
	if err := sendInteractionReceipt(ctx.Session); err != nil {
		return err
	}

	reward := ctx.NPC.Reward
	if reward == nil {
		ctx.Session.SendNotice("暂无可领取的修行补给。")
		return nil
	}

	if int16(ctx.Player.GetLevel()) < reward.MinLevel {
		ctx.Session.SendNotice(fmt.Sprintf("少侠修为尚浅，需达到 %d 级方可领取。", reward.MinLevel))
		return nil
	}
	if reward.MaxDailyClaims > 0 && !ctx.Player.CanClaimDailyReward(ctx.NPC.ID, reward.MaxDailyClaims) {
		ctx.Session.SendNotice("今日已领取过该奖励，请明日再来。")
		return nil
	}

	prompt := "是否领取修行奖励？"
	if reward.Prompt != "" {
		prompt = reward.Prompt
	}
	return sendConfirmationDialog(ctx.Session, ctx.NPC.ID, prompt)
}

// OnConfirm 派发修行经验与流通银两
func (h *RewardActionHandler) OnConfirm(ctx *ActionContext) error {
	reward := ctx.NPC.Reward
	if reward == nil {
		ctx.Session.SendNotice("暂无可领取的修行补给。")
		return nil
	}

	if int16(ctx.Player.GetLevel()) < reward.MinLevel {
		ctx.Session.SendNotice(fmt.Sprintf("少侠修为尚浅，需达到 %d 级方可领取。", reward.MinLevel))
		return nil
	}
	if reward.MaxDailyClaims > 0 && !ctx.Player.CanClaimDailyReward(ctx.NPC.ID, reward.MaxDailyClaims) {
		ctx.Session.SendNotice("今日已领取过该奖励，请明日再来。")
		return nil
	}

	ctx.Player.AddExp(reward.ExpReward)
	ctx.Player.AddSilver(reward.SilverReward)
	if reward.CrystalReward > 0 {
		ctx.Player.AddCrystals(reward.CrystalReward)
	}
	if reward.MaxDailyClaims > 0 {
		ctx.Player.RecordDailyRewardClaim(ctx.NPC.ID)
	}
	ctx.Session.SyncExperience()
	ctx.Session.SyncWealth()

	claimMsg := reward.ClaimMessage
	if claimMsg == "" {
		if reward.CrystalReward > 0 {
			claimMsg = fmt.Sprintf("领取成功！获得仙晶 %d 颗，经验 %d 点，银两 %d 两。", reward.CrystalReward, reward.ExpReward, reward.SilverReward)
		} else {
			claimMsg = fmt.Sprintf("领取成功！获得经验 %d 点，银两 %d 两。", reward.ExpReward, reward.SilverReward)
		}
	}
	ctx.Session.SendNotice(claimMsg)
	ctx.Session.SendSysMsg(fmt.Sprintf("你自【%s】处领得修行补给。", ctx.NPC.Name))
	return nil
}

// RealmActionHandler 秘境引渡与传送类 NPC 动作处理器
type RealmActionHandler struct {
	BaseHandler
}

// NewRealmActionHandler 创建秘境动作处理器
func NewRealmActionHandler() *RealmActionHandler {
	return &RealmActionHandler{BaseHandler: BaseHandler{cat: CategoryRealm}}
}

// OnClick 弹出秘境传送确认窗
func (h *RealmActionHandler) OnClick(ctx *ActionContext) error {
	if err := sendInteractionReceipt(ctx.Session); err != nil {
		return err
	}

	realm := ctx.NPC.Realm
	if realm == nil {
		ctx.Session.SendNotice("秘境法阵处于沉寂之中，暂未开启。")
		return nil
	}

	if int16(ctx.Player.GetLevel()) < realm.MinLevel {
		ctx.Session.SendNotice(fmt.Sprintf("秘境凶险异常，需达到 %d 级方准踏入！", realm.MinLevel))
		return nil
	}

	prompt := fmt.Sprintf("是否传送至【%s】？", realm.TargetMapName)
	if realm.Prompt != "" {
		prompt = realm.Prompt
	}
	return sendConfirmationDialog(ctx.Session, ctx.NPC.ID, prompt)
}

// OnConfirm 执行跨图切场景传送
func (h *RealmActionHandler) OnConfirm(ctx *ActionContext) error {
	realm := ctx.NPC.Realm
	if realm == nil {
		ctx.Session.SendNotice("传送法阵失灵。")
		return nil
	}

	if int16(ctx.Player.GetLevel()) < realm.MinLevel {
		ctx.Session.SendNotice(fmt.Sprintf("秘境凶险异常，需达到 %d 级方准踏入！", realm.MinLevel))
		return nil
	}

	if !ctx.Session.SwitchScene(realm.TargetMapID, realm.TargetX, realm.TargetY) {
		return nil
	}
	ctx.Session.SendNotice(fmt.Sprintf("法阵运转，你已降临【%s】！", realm.TargetMapName))
	ctx.Session.SendSysMsg(fmt.Sprintf("你穿过传送法阵，顺利进入场景：%s。", realm.TargetMapName))
	return nil
}

// DialogueActionHandler 剧情对话与普通居民类 NPC 动作处理器
type DialogueActionHandler struct {
	BaseHandler
}

// NewDialogueActionHandler 创建对话动作处理器
func NewDialogueActionHandler() *DialogueActionHandler {
	return &DialogueActionHandler{BaseHandler: BaseHandler{cat: CategoryDialogue}}
}

// OnClick 弹出 NPC 对白或问候窗
func (h *DialogueActionHandler) OnClick(ctx *ActionContext) error {
	if err := sendInteractionReceipt(ctx.Session); err != nil {
		return err
	}

	prompt := ctx.NPC.Greeting
	if ctx.NPC.Dialogue != nil && ctx.NPC.Dialogue.Prompt != "" {
		prompt = ctx.NPC.Dialogue.Prompt
	}
	if prompt == "" {
		prompt = fmt.Sprintf("%s：少侠一路行来辛苦，长安天朗气清，多加珍重。", ctx.NPC.Name)
	}
	return sendConfirmationDialog(ctx.Session, ctx.NPC.ID, prompt)
}

// OnConfirm 确认对白后反馈
func (h *DialogueActionHandler) OnConfirm(ctx *ActionContext) error {
	return nil
}

// ForgeActionHandler 装备神铸与强化升级类 NPC 动作处理器（连成大师专属）
type ForgeActionHandler struct {
	BaseHandler
}

// NewForgeActionHandler 创建装备神铸升级动作处理器
func NewForgeActionHandler() *ForgeActionHandler {
	return &ForgeActionHandler{BaseHandler: BaseHandler{cat: CategoryFunction}}
}

// OnClick 检索玩家已穿戴装备并弹出强化确认窗
func (h *ForgeActionHandler) OnClick(ctx *ActionContext) error {
	if err := sendInteractionReceipt(ctx.Session); err != nil {
		return err
	}

	gear, ok := ctx.Player.GetFirstGear()
	if !ok || gear == nil {
		prompt := "连成大师：少侠身上尚未穿戴任何兵刃防具，快去城东装备铺挑选一件吧！"
		return sendConfirmationDialog(ctx.Session, ctx.NPC.ID, prompt)
	}

	prompt := fmt.Sprintf("连成大师：老夫可为你神铸升级身上穿戴的【%s】(当前 +%d)！是否消耗 50 仙晶进行强化升级？", gear.Name, gear.EnhanceLevel)
	return sendConfirmationDialog(ctx.Session, ctx.NPC.ID, prompt)
}

// CraftMasterActionHandler 长安天工铸造师交互处理器（装备品质提升与升级工坊）
type CraftMasterActionHandler struct {
	BaseHandler
}

// NewCraftMasterActionHandler 创建天工铸造师交互处理器
func NewCraftMasterActionHandler() *CraftMasterActionHandler {
	return &CraftMasterActionHandler{BaseHandler: BaseHandler{cat: CategoryFunction}}
}

// OnClick 响应点击天工铸造师，优先打开 Form 187 锻造工坊界面，无客户端界面时回退确认框
func (h *CraftMasterActionHandler) OnClick(ctx *ActionContext) error {
	if err := sendInteractionReceipt(ctx.Session); err != nil {
		return err
	}

	if ctx.Session.OpenForgeWorkshop(ctx.NPC) {
		return nil
	}

	gear, ok := ctx.Player.GetFirstGear()
	if !ok || gear == nil {
		prompt := "天工铸造师：少侠尚未穿戴装备。请先购买凡品装备穿戴，或前往城中锻造工坊开启打造！"
		return sendConfirmationDialog(ctx.Session, ctx.NPC.ID, prompt)
	}

	prompt := fmt.Sprintf("天工铸造师：可为【%s】(+%d) 提升品质或强化升阶，请在锻造界面中选择操作。", gear.Name, gear.EnhanceLevel)
	return sendConfirmationDialog(ctx.Session, ctx.NPC.ID, prompt)
}

// OnConfirm 兼容测试或简易客户端确认，在回退流程下尝试打开锻造工坊或提示前往界面操作
func (h *CraftMasterActionHandler) OnConfirm(ctx *ActionContext) error {
	if ctx.Session.OpenForgeWorkshop(ctx.NPC) {
		return nil
	}
	ctx.Session.SendNotice("请在长安天工铸造师锻造界面中选择提升品质、强化升级或升阶等级！")
	return nil
}

// OnConfirm 扣除 50 仙晶并强化装备属性与战力
func (h *ForgeActionHandler) OnConfirm(ctx *ActionContext) error {
	gear, ok := ctx.Player.GetFirstGear()
	if !ok || gear == nil {
		ctx.Session.SendNotice("身上尚未穿戴任何装备，无法进行神铸强化。")
		return nil
	}

	// 强化升级每次消耗 50 仙晶
	const enhanceCost = int32(50)
	if !ctx.Player.DeductCrystals(enhanceCost) {
		ctx.Session.SendNotice(fmt.Sprintf("仙晶不足！神铸升级需花费 %d 仙晶，当前所持不足。", enhanceCost))
		return nil
	}

	upgraded, err := ctx.Player.EnhanceGear()
	if err != nil {
		ctx.Player.AddCrystals(enhanceCost) // 异常回退
		ctx.Session.SendNotice(err.Error())
		return err
	}

	ctx.Session.SyncWealth()
	combatPower := ctx.Player.GetCombatPower()
	ctx.Session.SendNotice(fmt.Sprintf("【神铸大捷】连成大师挥锤淬炼，【%s】升级至 +%d！角色战斗力飙升至 %d！", upgraded.Name, upgraded.EnhanceLevel, combatPower))
	ctx.Session.SendSysMsg(fmt.Sprintf("连成大师：神兵开锋！少侠的【%s +%d】神光璀璨，攻防属性全面暴涨！", upgraded.Name, upgraded.EnhanceLevel))
	return nil
}

