package npc

// Category 定义 NPC 的业务与功能分类
type Category string

const (
	CategoryShop     Category = "shop"     // 商店交易类 NPC
	CategoryBattle   Category = "battle"   // 战斗试炼与擂台切磋类 NPC
	CategoryReward   Category = "reward"   // 修行奖励、每日福利与答题礼包类 NPC
	CategoryRealm    Category = "realm"    // 秘境副本引渡与跨图传送类 NPC
	CategoryDialogue Category = "dialogue" // 剧情对话与市井常驻居民类 NPC
	CategoryFunction Category = "function" // 装备锻造、改派门徒等功能服务类 NPC
)

// AppearancePart 描述 NPC 附加的外观图层与武器手持部件
type AppearancePart struct {
	Slot    int8  `json:"slot"`     // 部件图层槽位编号
	ImageID int32 `json:"image_id"` // 部件贴图资源编号
}

// CombatStats NPC 基础战斗数值属性
type CombatStats struct {
	Level   int16 `json:"level"`    // 等级
	HP      int32 `json:"hp"`       // 当前气血值
	MaxHP   int32 `json:"max_hp"`   // 气血上限
	MP      int32 `json:"mp"`       // 当前法力值
	MaxMP   int32 `json:"max_mp"`   // 法力上限
	PhysAtk int32 `json:"phys_atk"` // 物理攻击
	PhysDef int32 `json:"phys_def"` // 物理防御
	MagAtk  int32 `json:"mag_atk"`  // 法术攻击
	MagDef  int32 `json:"mag_def"`  // 法术防御
	Speed   int16 `json:"speed"`    // 先手出手速度
}

// ShopGoods 单个商店货架商品条目
type ShopGoods struct {
	PrototypeID  int32       `json:"prototype_id"`   // 物品原型唯一编号
	Name         string      `json:"name"`           // 商品展示名称
	PriceSilver  int32       `json:"price_silver"`   // 售价银两（若使用银两结算）
	PriceCrystal int32       `json:"price_crystal"`  // 售价仙晶（若大于0则优先使用仙晶结算）
	Slot         int8        `json:"slot,omitempty"` // 若为装备，对应的装备栏位编号
	EquipStats   CombatStats `json:"equip_stats"`    // 若为装备，附带的基础攻防血属性
	MaxBuyCount  int32       `json:"max_buy"`        // 单次或单日限购上限
	IconID       int32       `json:"icon_id"`        // 物品展示图标资源号
	Description  string      `json:"description"`    // 物品效用描述
}

// ShopConfig 商店类 NPC 专有货单配置
type ShopConfig struct {
	ShopType   string      `json:"shop_type"` // 商店类别描述（如药品铺、杂货行、兵刃铺）
	StoreTitle string      `json:"title"`     // 货架界面顶部题头
	Goods      []ShopGoods `json:"goods"`     // 货架售卖商品清单
}

// RewardItem 奖励附带的道具条目
type RewardItem struct {
	PrototypeID int32  `json:"prototype_id"` // 道具原型编号
	Name        string `json:"name"`         // 道具名称
	Count       int32  `json:"count"`        // 赠送数量
}

// RewardConfig 奖励与福利类 NPC 专有配置
type RewardConfig struct {
	RewardType     string       `json:"reward_type"`    // 奖励分类（如每日福利、成长补给、新手仙道问答）
	ExpReward      int64        `json:"exp_reward"`     // 奖励修行经验值
	SilverReward   int64        `json:"silver"`         // 奖励流通银两
	CrystalReward  int32        `json:"crystal_reward"` // 奖励仙晶数额
	Items          []RewardItem `json:"items"`          // 附带奖励道具清单
	Prompt         string       `json:"prompt"`         // 领取前确认弹窗文案
	MinLevel       int16        `json:"min_level"`      // 领取所需最低角色等级
	MaxDailyClaims int          `json:"daily_max"`      // 单日可领次数限制（0 表示不限）
	ClaimMessage   string       `json:"claim_msg"`      // 成功领取后的浮动提示
}

// EquippedItemInfo 描述玩家已穿戴或待操作装备的简要信息
type EquippedItemInfo struct {
	InstanceID   int64       `json:"instance_id"`   // 装备实例唯一流水号
	TemplateID   int32       `json:"template_id"`   // 策划模板配置编号
	Name         string      `json:"name"`          // 装备名称
	Slot         int8        `json:"slot"`          // 穿戴装备槽位
	EnhanceLevel int16       `json:"enhance_level"` // 当前强化升级等级
	Score        int32       `json:"score"`         // 装备战力评分
	Stats        CombatStats `json:"stats"`         // 装备当前攻防属性
}

// BattleConfig 战斗试炼与切磋类 NPC 专有配置
type BattleConfig struct {
	BattleType    string      `json:"battle_type"` // 战斗模式（如长安试炼、擂台争霸、首领挑战）
	EnemyStats    CombatStats `json:"enemy_stats"` // 对手战斗属性
	Prompt        string      `json:"prompt"`      // 开战前确认提示文案
	WinExp        int64       `json:"win_exp"`     // 战胜奖励经验
	WinSilver     int64       `json:"win_silver"`  // 战胜奖励银两
	IntroMessage  string      `json:"intro"`       // 开战登场台词
	DefeatMessage string      `json:"defeat"`      // 战败认输台词
}

// RealmConfig 秘境副本与传送引渡类 NPC 专有配置
type RealmConfig struct {
	RealmType     string `json:"realm_type"` // 秘境类别（如灵兽秘境、神话试炼、门派圣地）
	TargetMapID   int32  `json:"target_map"` // 目标地图场景编号
	TargetMapName string `json:"target_name"`// 目标场景名称
	TargetX       int16  `json:"target_x"`   // 降落网格横坐标 X
	TargetY       int16  `json:"target_y"`   // 降落网格纵坐标 Y
	MinLevel      int16  `json:"min_level"`  // 准入最低修为等级
	Prompt        string `json:"prompt"`     // 踏入秘境前确认弹窗文案
	Description   string `json:"description"`// 秘境来历与挑战说明
}

// DialogueConfig 市井居民与剧情对话类 NPC 专有配置
type DialogueConfig struct {
	DialogLines []string `json:"dialog_lines"` // 交互时依次或随机展示的对白
	Prompt      string   `json:"prompt"`       // 弹窗确认文案
}

// Definition 封装完整 NPC 角色实体属性，整合基础外显、场景坐标与特化业务配置
type Definition struct {
	ID              int32            `json:"id"`                         // NPC 全局唯一编号
	Name            string           `json:"name"`                       // NPC 显示名称
	Title           string           `json:"title,omitempty"`           // 身份头衔与称号
	ModelID         int32            `json:"model_id"`                   // 外观模型资源号
	MapID           int32            `json:"map_id"`                     // 常驻地图编号
	X               int16            `json:"x"`                          // 地图坐标 X
	Y               int16            `json:"y"`                          // 地图坐标 Y
	InteractionType int16            `json:"interaction_type"`          // 原生协议交互类型：1对话 2战斗 3商店 4功能 5秘境
	WeaponClass     int16            `json:"weapon_class,omitempty"`     // 武器类型分类
	Parts           []AppearancePart `json:"parts,omitempty"`            // 附加外显部件
	Stats           CombatStats      `json:"stats"`                      // 基础数值属性
	Category        Category         `json:"category"`                   // 业务主分类
	Greeting        string           `json:"greeting,omitempty"`         // 首次点击问候语

	Shop     *ShopConfig     `json:"shop,omitempty"`     // 商店货单配置
	Battle   *BattleConfig   `json:"battle,omitempty"`   // 战斗对手配置
	Reward   *RewardConfig   `json:"reward,omitempty"`   // 奖励福利配置
	Realm    *RealmConfig    `json:"realm,omitempty"`    // 秘境传送配置
	Dialogue *DialogueConfig `json:"dialogue,omitempty"` // 剧情对白配置
}

// MapNPCSpec 用于地图场景层部署与网络同步的扁平化结构
type MapNPCSpec struct {
	ID              int32
	Name            string
	ModelID         int32
	X               int16
	Y               int16
	InteractionType int16
	WeaponClass     int16
	Parts           []AppearancePart
}

// ToMapNPCSpec 将当前 NPC 完整定义转换为地图场景渲染所需的扁平规格
func (d *Definition) ToMapNPCSpec() MapNPCSpec {
	return MapNPCSpec{
		ID:              d.ID,
		Name:            d.Name,
		ModelID:         d.ModelID,
		X:               d.X,
		Y:               d.Y,
		InteractionType: d.InteractionType,
		WeaponClass:     d.WeaponClass,
		Parts:           d.Parts,
	}
}

