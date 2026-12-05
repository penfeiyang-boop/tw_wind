package protocol

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
)

// TLV 数据标签类型常量定义
const (
	TagShort1 = 1 // 16位有符号大端整数
	TagByte   = 2 // 8位有符号整数
	TagShort2 = 3 // 16位有符号大端整数
	TagInt1   = 4 // 32位有符号大端整数
	TagInt2   = 5 // 32位有符号大端整数
	TagString = 6 // 变长字符串，前2字节表示大端长度
	TagRaw    = 7 // 原始字节数组，前2字节表示大端长度
)

// 通用协议操作码定义
const (
	OpLoginGateway    = 1052 // 登录响应及向游戏长连接服务器转跳
	OpServerList      = 1073 // 服务器分区列表推送
	OpClientLogin     = 1090 // 客户端标准账号密码登录请求
	OpQueryLogin      = 1067 // 客户端次级登录或凭据校验请求
	OpCreateCharacter = 1001 // 客户端请求创建新角色
	OpChat            = 1004 // 角色多频道聊天消息收发协议
	OpMovement              = 1005 // 角色大地图行走与坐标同步
	OpPlayerBaseData        = 1006 // 角色基础核心数据与生命能量下发
	OpCameraAnchor          = 1010 // 相机锚点、视角聚焦及黑屏解除协议
	OpOtherPlayerAppearance = 1014 // 场景内其他角色外观信息同步与按需查询协议
	OpSelectCharacter       = 1081 // 选定角色并请求踏入游戏世界
	OpCharacterList     = 1080 // 推送账号名下已有角色列表
	OpOpenCreationUI    = 1082 // 引导客户端打开创角初始界面
	OpMapInfo           = 1110 // 下发所在地图场景编号与地界名称
	OpSkillPacket       = 1103 // 技能系统及招式配置协议
	OpMapPortals        = 1126 // 场景传送阵下发协议
	OpPetData           = 1127 // 宠物与坐骑列表及属性面板协议
	OpAllocatePoints    = 1128 // 角色分配自由潜能点
	OpManualLevelUp     = 1129 // 角色手动突破升级协议
	OpPetControl        = 1130 // 宠物与坐骑成长系数及跟随控制协议
	OpMailPoll          = 1303 // 客户端邮件状态轮询协议
	OpMapAssets         = 1407 // 地图图元矩阵与网格资产下发协议
	OpMallPacket        = 1508 // 仙晶商城与贵宾商店交互协议
	OpAnnouncementResp  = 1527 // 系统公告与传音回应协议
	OpAnnouncementQuery = 1528 // 客户端公告与信道查询请求协议
	OpActivityPoll      = 1529 // 客户端场景活动公告轮询协议
	OpHeartbeat         = 1074 // 网络心跳对时保活
	OpSystemNotice      = 1044 // 顶部或浮屏系统公告通知
	OpUIForm            = 1608 // 动态 UI 窗体交互与组件状态协议
	OpSectDescription   = 1602 // 门派说明与加点方向介绍查询
	OpAppearance        = 1603 // 角色装备外观、武器及羽翼图层下发
	OpSceneResource     = 1617 // 场景通行边界与过场跳点查询协议
	OpNPCData           = 2030 // 场景常驻 NPC 部署与外显装配
	OpTaskDialog        = 2032 // 原生任务与批量输入弹窗交互协议（Form 6）
	OpNPCInteract       = 2405 // NPC 交互点击与事件触发协议
	OpNPCDialog         = 1176 // NPC 对话弹窗与确认提示协议
	OpShopPacket        = 1033 // NPC 商店货单展示与购买协议
	OpInventorySync     = 1008 // 背包物品与消耗品同步协议
	OpInventoryAction   = 1009 // 物品穿戴、卸下、使用与背包操作协议
	OpItemDetail        = 1032 // 装备与物品详细属性鉴赏展示协议
	OpPlayerWealth      = 1017 // 角色财富与数值属性实时同步协议
	OpBattleControl     = 1040 // 战斗回合状态流转与动画播放控制协议
	OpBattleCommand     = 1041 // 客户端提交战斗回合操作指令协议
	OpBattleAction      = 1042 // 战斗单位出手动作与受击光效协议
	OpBattleUnit        = 1048 // 战场参战单位部署与模型属性下发协议
	OpBattleEffect      = 1059 // 战斗伤害、治疗、资源变动与状态飘字协议
	OpBattleInstant     = 1060 // 战斗开场常驻状态与技能冷却即时同步协议
	OpSparPacket        = 1157 // 玩家面对面切磋请求与应答协议
	OpTeamControl       = 1023 // 队伍创建、邀请、申请、离队、移交与跟随控制协议
	OpTeamRoster        = 1026 // 队伍成员名单全量与增量同步协议
	OpTeamFollowMove    = 1038 // 队长移动带动跟随队员连锁位移协议
	OpUITextInjector    = 2500 // UI 界面文本与排版动态注入协议
)

// Element 单个 TLV 数据单元，封装标签类型与真实数值
type Element struct {
	Tag   byte // 标签类型（TagByte, TagShort2, TagInt1, TagString 等）
	Value any  // 具体数值（int8, int16, int32, string, []byte）
}

// Packet 天问标准二进制网络封包实体，包含操作码与顺序 TLV 属性流
type Packet struct {
	OpCode   uint16    // 协议操作码
	Elements []Element // 属性元素列表
}

// NewPacket 构建指定操作码的初始空封包
func NewPacket(opCode uint16) *Packet {
	return &Packet{
		OpCode:   opCode,
		Elements: make([]Element, 0),
	}
}

// AddByte 向封包追加 8 位有符号单字节数值
func (p *Packet) AddByte(v int8) *Packet {
	p.Elements = append(p.Elements, Element{Tag: TagByte, Value: v})
	return p
}

// AddShort 向封包追加 16 位有符号大端整数
func (p *Packet) AddShort(v int16) *Packet {
	p.Elements = append(p.Elements, Element{Tag: TagShort2, Value: v})
	return p
}

// AddInt 向封包追加 32 位有符号大端整数
func (p *Packet) AddInt(v int32) *Packet {
	p.Elements = append(p.Elements, Element{Tag: TagInt1, Value: v})
	return p
}

// AddString 向封包追加 UTF-8 编码的变长字符串
func (p *Packet) AddString(v string) *Packet {
	p.Elements = append(p.Elements, Element{Tag: TagString, Value: v})
	return p
}

// AddBytes 向封包追加变长二进制字节切片
func (p *Packet) AddBytes(v []byte) *Packet {
	p.Elements = append(p.Elements, Element{Tag: TagRaw, Value: v})
	return p
}

// GetByte 获取指定索引处的单字节数值
func (p *Packet) GetByte(index int) (int8, bool) {
	if index < 0 || index >= len(p.Elements) {
		return 0, false
	}
	v, ok := p.Elements[index].Value.(int8)
	return v, ok
}

// GetShort 获取指定索引处的 16 位整数值
func (p *Packet) GetShort(index int) (int16, bool) {
	if index < 0 || index >= len(p.Elements) {
		return 0, false
	}
	v, ok := p.Elements[index].Value.(int16)
	return v, ok
}

// GetInt 获取指定索引处的 32 位整数值
func (p *Packet) GetInt(index int) (int32, bool) {
	if index < 0 || index >= len(p.Elements) {
		return 0, false
	}
	v, ok := p.Elements[index].Value.(int32)
	return v, ok
}

// GetInteger 获取指定下标的数值并统一转换为 64 位整数，自适应兼容 Byte、Short 与 Int 等整型标签
func (p *Packet) GetInteger(index int) (int64, bool) {
	if index < 0 || index >= len(p.Elements) {
		return 0, false
	}
	switch v := p.Elements[index].Value.(type) {
	case int8:
		return int64(v), true
	case int16:
		return int64(v), true
	case int32:
		return int64(v), true
	case int64:
		return v, true
	default:
		return 0, false
	}
}

// GetString 获取指定索引处的字符串值
func (p *Packet) GetString(index int) (string, bool) {
	if index < 0 || index >= len(p.Elements) {
		return "", false
	}
	v, ok := p.Elements[index].Value.(string)
	return v, ok
}

// GetBytes 获取指定索引处的二进制切片值
func (p *Packet) GetBytes(index int) ([]byte, bool) {
	if index < 0 || index >= len(p.Elements) {
		return nil, false
	}
	v, ok := p.Elements[index].Value.([]byte)
	return v, ok
}

// Encode 将整个封包转化为符合天问官方规范的二进制字节流
func (p *Packet) Encode() ([]byte, error) {
	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.BigEndian, p.OpCode); err != nil {
		return nil, err
	}
	for _, el := range p.Elements {
		if err := binary.Write(buf, binary.BigEndian, el.Tag); err != nil {
			return nil, err
		}
		switch v := el.Value.(type) {
		case int8:
			if err := binary.Write(buf, binary.BigEndian, v); err != nil {
				return nil, err
			}
		case int16:
			if err := binary.Write(buf, binary.BigEndian, v); err != nil {
				return nil, err
			}
		case int32:
			if err := binary.Write(buf, binary.BigEndian, v); err != nil {
				return nil, err
			}
		case string:
			b := []byte(v)
			if len(b) > math.MaxUint16 {
				return nil, fmt.Errorf("string element too long: %d", len(b))
			}
			if err := binary.Write(buf, binary.BigEndian, uint16(len(b))); err != nil {
				return nil, err
			}
			if _, err := buf.Write(b); err != nil {
				return nil, err
			}
		case []byte:
			if len(v) > math.MaxUint16 {
				return nil, fmt.Errorf("bytes element too long: %d", len(v))
			}
			if err := binary.Write(buf, binary.BigEndian, uint16(len(v))); err != nil {
				return nil, err
			}
			if _, err := buf.Write(v); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("unsupported element type: %T", el.Value)
		}
	}
	return buf.Bytes(), nil
}

// ReadPacket 从数据流中按顺序读取并解析出单个完整的天问 TLV 封包
func ReadPacket(reader io.Reader) (*Packet, error) {
	var opCode uint16
	if err := binary.Read(reader, binary.BigEndian, &opCode); err != nil {
		return nil, err
	}
	p := NewPacket(opCode)
	for {
		var tag byte
		err := binary.Read(reader, binary.BigEndian, &tag)
		if err == io.EOF {
			break
		}
		if err != nil {
			return p, err
		}
		switch tag {
		case TagShort1, TagShort2:
			var val int16
			if err := binary.Read(reader, binary.BigEndian, &val); err != nil {
				return p, err
			}
			p.Elements = append(p.Elements, Element{Tag: tag, Value: val})
		case TagByte:
			var val int8
			if err := binary.Read(reader, binary.BigEndian, &val); err != nil {
				return p, err
			}
			p.Elements = append(p.Elements, Element{Tag: tag, Value: val})
		case TagInt1, TagInt2:
			var val int32
			if err := binary.Read(reader, binary.BigEndian, &val); err != nil {
				return p, err
			}
			p.Elements = append(p.Elements, Element{Tag: tag, Value: val})
		case TagString:
			var length uint16
			if err := binary.Read(reader, binary.BigEndian, &length); err != nil {
				return p, err
			}
			buf := make([]byte, length)
			if _, err := io.ReadFull(reader, buf); err != nil {
				return p, err
			}
			p.Elements = append(p.Elements, Element{Tag: tag, Value: string(buf)})
		case TagRaw:
			var length uint16
			if err := binary.Read(reader, binary.BigEndian, &length); err != nil {
				return p, err
			}
			buf := make([]byte, length)
			if _, err := io.ReadFull(reader, buf); err != nil {
				return p, err
			}
			p.Elements = append(p.Elements, Element{Tag: tag, Value: buf})
		default:
			return p, errors.New("unknown tag type encountered")
		}
	}
	return p, nil
}

// WritePacket 将封包序列化后直接写入指定输出流
func WritePacket(writer io.Writer, pkt *Packet) error {
	data, err := pkt.Encode()
	if err != nil {
		return err
	}
	_, err = writer.Write(data)
	return err
}

// ReadFrame 从连接流中按天问 2 字节长度前缀规范读取并解析出单个完整封包
func ReadFrame(reader io.Reader) (*Packet, error) {
	var frameLen uint16
	if err := binary.Read(reader, binary.BigEndian, &frameLen); err != nil {
		return nil, err
	}
	if frameLen < 2 {
		return nil, errors.New("frame length too short")
	}
	packetLen := frameLen - 2
	data := make([]byte, packetLen)
	if _, err := io.ReadFull(reader, data); err != nil {
		return nil, err
	}
	return ReadPacket(bytes.NewReader(data))
}

// WriteFrame 将封包追加 2 字节大端总长度前缀后写入输出流，供 TCP 流式传输与子帧封包使用
func WriteFrame(writer io.Writer, pkt *Packet) error {
	data, err := pkt.Encode()
	if err != nil {
		return err
	}
	if 2+len(data) > math.MaxUint16 {
		return fmt.Errorf("frame length exceeds uint16 limit: %d", 2+len(data))
	}
	frameLen := uint16(2 + len(data))
	if err := binary.Write(writer, binary.BigEndian, frameLen); err != nil {
		return err
	}
	_, err = writer.Write(data)
	return err
}
