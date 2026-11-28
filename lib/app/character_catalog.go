package app

import "tw_wind/config"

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
	if spriteID >= 100000 && spriteID < 300000 {
		tail := spriteID % 100
		if (spriteID < 200000 && tail >= 11 && tail <= 14) || (spriteID >= 200000 && tail >= 21 && tail <= 24) {
			return int16(tail)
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
	if spriteID >= 100000 && spriteID < 300000 {
		tail := spriteID % 100
		if (spriteID < 200000 && tail >= 11 && tail <= 14) || (spriteID >= 200000 && tail >= 21 && tail <= 24) {
			return tail
		}
	}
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

// StarterWeaponWorldImage 返回各门派 0-39 级基础武器在世界地图中的贴图外显编号
func StarterWeaponWorldImage(sectCode int) int32 {
	_, img := ResolveWeaponAppearance(int8(sectCode), 1)
	return img
}

// ResolveWeaponAppearance 按门派编号（1无双至8天玄）与武器需求等级区间计算客户端武器大类及贴图编号
// 0-39 级对应基准贴图 +00000，40-59 级对应 +10000，60-79 级对应 +20000，80-120 级及以上对应 +30000
func ResolveWeaponAppearance(sectCode int8, requiredLevel int16) (weaponClass int8, imageID int32) {
	if sectCode < SectWushuang || sectCode > SectTianxuan {
		sectCode = SectShushan
	}
	var tier int32
	switch {
	case requiredLevel >= 80:
		tier = 3
	case requiredLevel >= 60:
		tier = 2
	case requiredLevel >= 40:
		tier = 1
	default:
		tier = 0
	}
	return sectCode, 100000000 + int32(sectCode)*1000000 + tier*10000
}

// ResolveWeaponEffectAppearance 按门派大类（1无双至8天玄）与品质返回客户端武器身侧光效图层编号（slot 16）
// 仅仙品及以上武器挂载光效贴图 126000000 至 133000000，非仙品返回 0
func ResolveWeaponEffectAppearance(sectCode int8, quality int8) int32 {
	if quality < config.QualityImmortal {
		return 0
	}
	if sectCode < SectWushuang || sectCode > SectTianxuan {
		sectCode = SectShushan
	}
	return 125000000 + int32(sectCode)*1000000
}

func defaultSpriteWeaponClass(spriteID int32) int8 {
	cls := int8((spriteID % 100000) / 100)
	if cls < SectWushuang || cls > SectTianxuan {
		return SectShushan
	}
	return cls
}

func weaponClassFromTemplateTail(templateID int32) int8 {
	tail := templateID % 100
	if tail < 0 || tail > 79 {
		return 0
	}
	return int8(tail/10) + 1
}

func resolveWeaponVisualByItem(item *Item, fallbackSect int8) (weaponClass int8, imageID int32, effectID int32) {
	if item == nil {
		return 0, 0, 0
	}
	reqLevel := item.RequiredLevel
	sectCode := item.RequiredSect
	if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil {
		if tpl.RequiredLevel > 0 {
			reqLevel = tpl.RequiredLevel
		}
		if parsed := config.ParseSectCode(tpl.RequiredSect); parsed > 0 {
			sectCode = parsed
		}
	}
	if sectCode < SectWushuang || sectCode > SectTianxuan {
		if inferred := weaponClassFromTemplateTail(item.TemplateID); inferred > 0 {
			sectCode = inferred
		} else if fallbackSect >= SectWushuang && fallbackSect <= SectTianxuan {
			sectCode = fallbackSect
		} else {
			sectCode = SectShushan
		}
	}
	weaponClass, imageID = ResolveWeaponAppearance(sectCode, reqLevel)
	effectID = ResolveWeaponEffectAppearance(weaponClass, item.Quality)
	return weaponClass, imageID, effectID
}

func resolvePlayerWeaponAppearance(p *Player) (weaponClass int8, imageID int32, effectID int32) {
	if p == nil || p.Equipment == nil {
		return 0, 0, 0
	}
	p.Equipment.mu.RLock()
	weapon := p.Equipment.Slots[int16(EquipSlotWeapon)]
	if weapon != nil {
		weaponClass, imageID, effectID = resolveWeaponVisualByItem(weapon, p.SectCode)
	}
	p.Equipment.mu.RUnlock()
	return weaponClass, imageID, effectID
}

// PlayerArmorAppearance 保存角色身体五个可换装防具部位的客户端贴图编号（衣服、腰带、护腿、披风、手套）
type PlayerArmorAppearance struct {
	ArmorID  int32
	BeltID   int32
	PantsID  int32
	CloakID  int32
	GlovesID int32
}

type armorTierEntry struct {
	minLevel int16
	spriteID int32
}

type armorSlotVisualSpec struct {
	unequippedMale   int32
	unequippedFemale int32
	maleTiers        []armorTierEntry
	femaleTiers      []armorTierEntry
}

var armorVisualSpecs = map[EquipSlot]armorSlotVisualSpec{
	EquipSlotArmor: {
		unequippedMale:   111000000,
		unequippedFemale: 112000000,
		maleTiers: []armorTierEntry{
			{0, 111000000},
			{40, 111010000},
			{60, 111020000},
			{80, 111030000},
			{100, 111040000},
			{110, 111050000},
		},
		femaleTiers: []armorTierEntry{
			{0, 112000000},
			{40, 112010000},
			{60, 112020000},
			{80, 112030000},
			{100, 112040000},
		},
	},
	EquipSlotBelt: {
		unequippedMale:   121000000,
		unequippedFemale: 121000000,
		maleTiers: []armorTierEntry{
			{0, 121020000},
			{40, 121030000},
			{60, 121040000},
			{80, 121050000},
		},
	},
	EquipSlotPants: {
		unequippedMale:   113000000,
		unequippedFemale: 114000000,
		maleTiers: []armorTierEntry{
			{0, 113000000},
			{40, 113010000},
			{60, 113020000},
			{80, 113030000},
			{100, 113050000},
			{110, 113060000},
		},
		femaleTiers: []armorTierEntry{
			{0, 114000000},
			{40, 114010000},
			{60, 114020000},
			{80, 114030000},
			{100, 114040000},
			{110, 114050000},
			{115, 114060000},
			{120, 114070000},
		},
	},
	EquipSlotCloak: {
		unequippedMale:   0,
		unequippedFemale: 0,
		maleTiers: []armorTierEntry{
			{0, 122000000},
			{40, 122010000},
			{60, 122020000},
			{80, 122030000},
		},
	},
	EquipSlotGloves: {
		unequippedMale:   120000000,
		unequippedFemale: 120010000,
		maleTiers: []armorTierEntry{
			{0, 120020000},
			{40, 120030000},
			{60, 120040000},
			{80, 120050000},
			{100, 120060000},
		},
	},
}

func isFemaleAppearance(spriteID int32, gender int8) bool {
	if spriteID >= 200000 && spriteID < 300000 {
		return true
	}
	if spriteID >= 100000 && spriteID < 200000 {
		return false
	}
	return gender == 0
}

func isVisualEquipSlot(slot EquipSlot) bool {
	if slot == EquipSlotWeapon || slot == EquipSlotWing {
		return true
	}
	_, ok := armorVisualSpecs[slot]
	return ok
}

func pickArmorTierSprite(tiers []armorTierEntry, requiredLevel int16) int32 {
	if len(tiers) == 0 {
		return 0
	}
	chosen := tiers[0].spriteID
	for _, entry := range tiers {
		if requiredLevel >= entry.minLevel {
			chosen = entry.spriteID
		}
	}
	return chosen
}

// ResolveArmorAppearance 按装备部位、角色模型性别、穿戴状态及需求等级返回客户端骨骼防具贴图编号
// 对衣服（111/112）、护腿（113/114）、手套（120）、腰带（121）与披风（122）按实存资源分档换装，保留原种族脸与护肩/护腕/鞋子原生外观
func ResolveArmorAppearance(slot EquipSlot, spriteID int32, gender int8, equipped bool, requiredLevel int16) int32 {
	spec, ok := armorVisualSpecs[slot]
	if !ok {
		return 0
	}
	female := isFemaleAppearance(spriteID, gender)
	if !equipped {
		if female {
			return spec.unequippedFemale
		}
		return spec.unequippedMale
	}
	tiers := spec.maleTiers
	if female && len(spec.femaleTiers) > 0 {
		tiers = spec.femaleTiers
	}
	return pickArmorTierSprite(tiers, requiredLevel)
}

func resolveEquipmentRequiredLevel(item *Item) int16 {
	if item == nil {
		return 0
	}
	reqLevel := item.RequiredLevel
	if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil && tpl.RequiredLevel > 0 {
		reqLevel = tpl.RequiredLevel
	}
	return reqLevel
}

func resolvePlayerArmorAppearance(p *Player) PlayerArmorAppearance {
	if p == nil || p.Equipment == nil {
		return PlayerArmorAppearance{}
	}
	resolveSlot := func(slot EquipSlot) int32 {
		it := p.Equipment.Slots[int16(slot)]
		if it == nil {
			return ResolveArmorAppearance(slot, p.SpriteID, p.Gender, false, 0)
		}
		return ResolveArmorAppearance(slot, p.SpriteID, p.Gender, true, resolveEquipmentRequiredLevel(it))
	}

	p.Equipment.mu.RLock()
	visual := PlayerArmorAppearance{
		ArmorID:  resolveSlot(EquipSlotArmor),
		BeltID:   resolveSlot(EquipSlotBelt),
		PantsID:  resolveSlot(EquipSlotPants),
		CloakID:  resolveSlot(EquipSlotCloak),
		GlovesID: resolveSlot(EquipSlotGloves),
	}
	p.Equipment.mu.RUnlock()
	return visual
}

// ResolveCharacterListSpriteID 剥离选角模型编号中默认的蜀山兵器类别位，保留性别与种族头像编码
func ResolveCharacterListSpriteID(spriteID int32) int32 {
	if spriteID >= 100000 && spriteID < 300000 {
		return (spriteID/100000)*100000 + spriteID%100
	}
	return spriteID
}

// CharacterListAppearance 描述角色选择界面单槽位所需的防具、武器与羽翼外观编号
type CharacterListAppearance struct {
	Armor          PlayerArmorAppearance
	WeaponImageID  int32
	WeaponEffectID int32
	WingMainID     int32
	WingMirrorID   int32
	WingAccentID   int32
}

func resolvePlayerCharacterListAppearance(p *Player) CharacterListAppearance {
	if p == nil {
		return CharacterListAppearance{}
	}
	_, weaponImageID, weaponEffectID := resolvePlayerWeaponAppearance(p)
	wingEquipped, wingMainID, wingMirrorID, wingAccentID := resolvePlayerWingAppearance(p)
	if !wingEquipped {
		wingMainID, wingMirrorID, wingAccentID = 0, 0, 0
	}
	return CharacterListAppearance{
		Armor:          resolvePlayerArmorAppearance(p),
		WeaponImageID:  weaponImageID,
		WeaponEffectID: weaponEffectID,
		WingMainID:     wingMainID,
		WingMirrorID:   wingMirrorID,
		WingAccentID:   wingAccentID,
	}
}

func defaultCharacterListAppearance(spriteID int32, gender int8) CharacterListAppearance {
	return CharacterListAppearance{
		Armor: PlayerArmorAppearance{
			ArmorID:  ResolveArmorAppearance(EquipSlotArmor, spriteID, gender, false, 0),
			BeltID:   ResolveArmorAppearance(EquipSlotBelt, spriteID, gender, false, 0),
			PantsID:  ResolveArmorAppearance(EquipSlotPants, spriteID, gender, false, 0),
			CloakID:  ResolveArmorAppearance(EquipSlotCloak, spriteID, gender, false, 0),
			GlovesID: ResolveArmorAppearance(EquipSlotGloves, spriteID, gender, false, 0),
		},
	}
}
