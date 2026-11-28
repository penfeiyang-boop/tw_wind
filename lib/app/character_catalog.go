package app

// AppearanceDefinition 定义角色模型编码与原生客户端资源及性别的映射关系
type AppearanceDefinition struct {
	Race      int8  // 种族编码：1 人族，2 妖族，3 海族，4 羽族
	Gender    int8  // 性别编码：0 女性，1 男性
	ModelCode int   // 创角协议传参模型代号（1 至 8）
	SpriteID  int32 // 游戏引擎全套动作与骨骼切片资源编号
	AvatarID  int32 // 选角界面头像与发饰对应编号
}

// ResolvePlayerAvatarID 根据角色外观资源编号、种族和性别计算主界面左上角头像编号
func ResolvePlayerAvatarID(spriteID int32, raceCode, gender int8) int16 {
	for _, app := range Appearances {
		if app.SpriteID == spriteID {
			return int16(app.AvatarID)
		}
	}

	var raceDigit int16
	switch raceCode {
	case RaceHuman:
		raceDigit = 1
	case RaceFeather:
		raceDigit = 2
	case RaceSea:
		raceDigit = 3
	case RaceDemon:
		raceDigit = 4
	default:
		raceDigit = 1
	}

	if gender == 0 {
		return 20 + raceDigit
	}
	return 10 + raceDigit
}

// Appearances 客户端模型选择器与服务端权威外观投影映射表
var Appearances = [...]AppearanceDefinition{
	{Race: 1, Gender: 1, ModelCode: 1, SpriteID: 100411, AvatarID: 11}, // 人族男性
	{Race: 2, Gender: 1, ModelCode: 2, SpriteID: 100414, AvatarID: 14}, // 妖族男性
	{Race: 3, Gender: 1, ModelCode: 3, SpriteID: 100413, AvatarID: 13}, // 海族男性
	{Race: 4, Gender: 1, ModelCode: 4, SpriteID: 100412, AvatarID: 12}, // 羽族男性
	{Race: 1, Gender: 0, ModelCode: 5, SpriteID: 200421, AvatarID: 21}, // 人族女性
	{Race: 2, Gender: 0, ModelCode: 6, SpriteID: 200424, AvatarID: 24}, // 妖族女性
	{Race: 3, Gender: 0, ModelCode: 7, SpriteID: 200423, AvatarID: 23}, // 海族女性
	{Race: 4, Gender: 0, ModelCode: 8, SpriteID: 200422, AvatarID: 22}, // 羽族女性
}

// ResolveAvatarID 根据模型资源编号及性别推导选角界面的头像与发型编号
func ResolveAvatarID(spriteID int32, gender int8) int32 {
	switch spriteID {
	case 100411:
		return 11
	case 100414:
		return 14
	case 100413:
		return 13
	case 100412:
		return 12
	case 200421:
		return 21
	case 200424:
		return 24
	case 200423:
		return 23
	case 200422:
		return 22
	default:
		if gender == 0 {
			return 21
		}
		return 11
	}
}

// StarterWeaponWorldImage 返回各门派新手入门武器在世界地图中的贴图外显编号
func StarterWeaponWorldImage(sectCode int) int32 {
	switch sectCode {
	case 1:
		return 103000000 // 无双新手枪
	case 2:
		return 104000000 // 影舞新手刃
	case 3:
		return 101000000 // 碧云新手弓
	case 4:
		return 102000000 // 蜀山新手剑
	case 5:
		return 105000000 // 昆仑新手杖
	case 6:
		return 106000000 // 蓬莱新手环
	case 7:
		return 107000000 // 星魂新手幡
	case 8:
		return 108000000 // 天玄新手短杖
	default:
		return 102000000
	}
}
