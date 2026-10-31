package storage

// Account 账号持久化数据实体
type Account struct {
	AccountID        int64  // 账号全局流水号
	Username         string // 登录用户名
	PasswordHash     string // 密码加盐散列值
	Salt             string // 随机盐值
	VipLevel         int8   // VIP 等级
	Status           int8   // 状态：0正常，1禁言，2封禁
	SecurityPassword string // 二级安全锁密码（用于装备销毁、角色交易二次确认）
	CreatedAt        int64  // 注册时间戳（毫秒）
	LastLoginAt      int64  // 最近登入时间戳（毫秒）
}

// CharacterSummary 角色摘要简表，专供登录后选角界面（最多 3 个槽位）展示与快捷检索
type CharacterSummary struct {
	CharID        int32  // 角色流水号
	AccountID     int64  // 所属账号流水号
	SlotIndex     int8   // 槽位下标（取值范围 0, 1, 2）
	Name          string // 角色姓名
	SectID        int16  // 门派与种族复合编号
	SectCode      int8   // 门派编号（1至8）
	RaceCode      int8   // 种族编号（1至4）
	Gender        int8   // 性别：0女性，1男性
	Level         int8   // 角色当前等级
	SpriteID      int32  // 外观模型资源编号
	MapID         int32  // 所在场景编号
	Reincarnation int8   // 转生阶数
	Status        int8   // 状态：0正常，1冻结，2在售寄售中
	CreatedAt     int64  // 创建时间戳
	UpdatedAt     int64  // 最后更新时间戳
}

// CharacterRecord 角色全量持久化实体，包含核心关系索引字段与全量属性数据快照
type CharacterRecord struct {
	CharID           int32  // 角色全局唯一流水编号
	AccountID        int64  // 所属账号流水号
	SlotIndex        int8   // 角色所在账号槽位（0, 1, 2）
	Name             string // 角色姓名（全局唯一）
	SectID           int16  // 门派与种族复合编号
	SectCode         int8   // 门派编号
	RaceCode         int8   // 种族编号
	Gender           int8   // 性别：0女性，1男性
	Level            int8   // 当前等级
	SpriteID         int32  // 外观模型编号
	MapID            int32  // 所在地图场景编号
	X                int16  // 坐标 X
	Y                int16  // 坐标 Y
	HP               int32  // 当前气血
	MP               int32  // 当前法力
	SP               int16  // 当前怒气
	SilverCoins      int64  // 银两
	ReserveCoins     int64  // 储备金
	ImmortalCrystals int32  // 仙晶
	Reincarnation    int8   // 转生阶数
	Status           int8   // 角色状态：0正常，1冻结，2在售
	Revision         int64  // 存档数据版本号（用于乐观锁防并发脏写）
	Data             []byte // JSON 格式人物全量结构快照（背包、装备、宠物、生活技能等）
	CreatedAt        int64  // 角色创建时间戳
	UpdatedAt        int64  // 角色最后保存时间戳
}

// TransferRecord 角色所有权转移与交易审计日志实体
type TransferRecord struct {
	TransferID    int64  // 转移交易流水号
	CharID        int32  // 转移的角色编号
	FromAccountID int64  // 出让方账号流水号
	ToAccountID   int64  // 接收方账号流水号
	FromSlot      int8   // 出让方原槽位（0, 1, 2）
	ToSlot        int8   // 接收方新槽位（0, 1, 2）
	TransferredAt int64  // 转移完成时间戳
	Note          string // 转移备注说明（例如点对点赠送、平台寄售、元宝交易）
}

