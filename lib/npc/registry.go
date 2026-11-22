package npc

import (
	"sort"
	"sync"
)

// Registry 全局 NPC 实体配置与运行时检索注册表
type Registry struct {
	mu         sync.RWMutex
	npcs       map[int32]*Definition
	mapIndex   map[int32][]int32
	catIndex   map[Category][]int32
}

var globalRegistry = NewRegistry()

// NewRegistry 创建并初始化一个独立的 NPC 注册表实例
func NewRegistry() *Registry {
	return &Registry{
		npcs:     make(map[int32]*Definition),
		mapIndex: make(map[int32][]int32),
		catIndex: make(map[Category][]int32),
	}
}

// Register 将一个 NPC 定义注册进注册表
func (r *Registry) Register(d Definition) {
	r.mu.Lock()
	defer r.mu.Unlock()

	copyDef := d
	r.npcs[d.ID] = &copyDef

	// 维护地图场景索引
	mapList := r.mapIndex[d.MapID]
	exists := false
	for _, id := range mapList {
		if id == d.ID {
			exists = true
			break
		}
	}
	if !exists {
		r.mapIndex[d.MapID] = append(mapList, d.ID)
	}

	// 维护业务分类索引
	catList := r.catIndex[d.Category]
	catExists := false
	for _, id := range catList {
		if id == d.ID {
			catExists = true
			break
		}
	}
	if !catExists {
		r.catIndex[d.Category] = append(catList, d.ID)
	}
}

// Get 根据 NPC 唯一编号检索其定义
func (r *Registry) Get(id int32) (*Definition, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	def, ok := r.npcs[id]
	return def, ok
}

// GetByMap 获取指定地图场景下部署的全部 NPC 定义
func (r *Registry) GetByMap(mapID int32) []*Definition {
	r.mu.RLock()
	defer r.mu.RUnlock()

	ids, ok := r.mapIndex[mapID]
	if !ok {
		return nil
	}

	result := make([]*Definition, 0, len(ids))
	for _, id := range ids {
		if def, found := r.npcs[id]; found {
			result = append(result, def)
		}
	}
	return result
}

// GetByCategory 获取属于指定业务大类的全部 NPC 定义
func (r *Registry) GetByCategory(cat Category) []*Definition {
	r.mu.RLock()
	defer r.mu.RUnlock()

	ids, ok := r.catIndex[cat]
	if !ok {
		return nil
	}

	result := make([]*Definition, 0, len(ids))
	for _, id := range ids {
		if def, found := r.npcs[id]; found {
			result = append(result, def)
		}
	}
	return result
}

// GetMapSpecs 获取供地图底层下发与网络同步使用的扁平规格列表
func (r *Registry) GetMapSpecs(mapID int32) []MapNPCSpec {
	defs := r.GetByMap(mapID)
	if len(defs) == 0 {
		return nil
	}

	specs := make([]MapNPCSpec, 0, len(defs))
	for _, def := range defs {
		specs = append(specs, def.ToMapNPCSpec())
	}
	return specs
}

// All 返回当前注册表中的所有 NPC 定义快照
func (r *Registry) All() []*Definition {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]*Definition, 0, len(r.npcs))
	for _, def := range r.npcs {
		result = append(result, def)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].ID < result[j].ID
	})
	return result
}

func init() {
	for _, def := range ChanganNPCDefinitions {
		globalRegistry.Register(def)
	}
}

// Register 全局注册 NPC
func Register(d Definition) {
	globalRegistry.Register(d)
}

// GetNPC 从全局注册表检索指定 NPC
func GetNPC(id int32) (*Definition, bool) {
	return globalRegistry.Get(id)
}

// GetNPCsByMap 获取指定地图的全部 NPC 定义
func GetNPCsByMap(mapID int32) []*Definition {
	return globalRegistry.GetByMap(mapID)
}

// GetNPCsByCategory 获取指定业务分类的全部 NPC
func GetNPCsByCategory(cat Category) []*Definition {
	return globalRegistry.GetByCategory(cat)
}

// GetMapSpecs 获取指定地图场景渲染所需的 NPC 扁平列表
func GetMapSpecs(mapID int32) []MapNPCSpec {
	return globalRegistry.GetMapSpecs(mapID)
}

// GetAllNPCs 获取全局注册的所有 NPC 实体快照
func GetAllNPCs() []*Definition {
	return globalRegistry.All()
}
