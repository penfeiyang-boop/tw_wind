package app

import (
	"encoding/json"
	"tw_wind/lib/storage"
)

// ToRecord 将运行时内存中的角色实体导出为持久化实体快照与索引元数据
func (p *Player) ToRecord() (*storage.CharacterRecord, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	data, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}

	rec := &storage.CharacterRecord{
		CharID:           p.CharID,
		AccountID:        p.AccountID,
		SlotIndex:        p.SlotIndex,
		Name:             p.Name,
		SectID:           p.SectID,
		SectCode:         p.SectCode,
		RaceCode:         p.RaceCode,
		Gender:           p.Gender,
		Level:            p.Level,
		SpriteID:         p.SpriteID,
		MapID:            p.MapID,
		X:                p.X,
		Y:                p.Y,
		HP:               p.HP,
		MP:               p.MP,
		SP:               p.SP,
		SilverCoins:      p.Wealth.SilverCoins,
		ReserveCoins:     p.Wealth.ReserveCoins,
		ImmortalCrystals: p.Wealth.ImmortalCrystals,
		Reincarnation:    p.Reincarnation,
		Status:           p.AccountStatus,
		Revision:         p.Revision,
		Data:             data,
		CreatedAt:        p.CreateTime,
		UpdatedAt:        p.LastSaveTime,
	}
	return rec, nil
}

// NewPlayerFromRecord 根据持久化记录还原出完整的运行时 Player 实体并重新初始化修饰器
func NewPlayerFromRecord(rec *storage.CharacterRecord) (*Player, error) {
	p := &Player{}
	if len(rec.Data) > 0 {
		if err := json.Unmarshal(rec.Data, p); err != nil {
			return nil, err
		}
	}

	p.CharID = rec.CharID
	p.AccountID = rec.AccountID
	p.SlotIndex = rec.SlotIndex
	p.Name = rec.Name
	p.SectID = rec.SectID
	p.SectCode = rec.SectCode
	p.RaceCode = rec.RaceCode
	p.Gender = rec.Gender
	p.Level = rec.Level
	p.SpriteID = rec.SpriteID
	p.MapID = rec.MapID
	p.X = rec.X
	p.Y = rec.Y
	p.HP = rec.HP
	p.MP = rec.MP
	p.SP = rec.SP
	p.Revision = rec.Revision

	if p.Bag == nil {
		p.Bag = NewInventory("随身背包", 40)
	}
	if p.Equipment == nil {
		p.Equipment = NewInventory("已穿装备", 16)
	}
	if p.Storage == nil {
		p.Storage = NewInventory("随身仓库", 60)
	}
	if p.EssenceSlot == nil {
		p.EssenceSlot = NewInventory("魔精镶嵌槽", 8)
	}
	if p.UnlockedTitles == nil {
		p.UnlockedTitles = make(map[int32]int64)
	}
	if p.Skills.Skills == nil {
		p.Skills.Skills = make(map[int32]*LearnedSkill)
	}
	if p.LifeSkills == nil {
		p.LifeSkills = make(map[int32]int16)
	}
	if p.Quests == nil {
		p.Quests = make(map[string]*PlayerQuest)
	}
	if p.Components == nil {
		p.Components = make(map[string]any)
	}
	if p.ExtData == nil {
		p.ExtData = make(map[string]any)
	}

	p.RegisterModifier(p.Equipment)
	p.RegisterModifier(p.EssenceSlot)
	p.RecalculateStats()

	return p, nil
}

