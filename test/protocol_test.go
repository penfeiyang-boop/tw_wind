package test

import (
	"bytes"
	"reflect"
	"testing"
	"tw_wind/lib/protocol"
)

// TestPacketEncodeDecode 验证封包在添加各类数据属性后的二进制序列化与反序列化还原能力
func TestPacketEncodeDecode(t *testing.T) {
	pkt := protocol.NewPacket(protocol.OpClientLogin)
	pkt.AddByte(42)
	pkt.AddShort(1024)
	pkt.AddInt(999999)
	pkt.AddString("test_player")
	pkt.AddBytes([]byte{0x01, 0x02, 0x03, 0x04})

	encoded, err := pkt.Encode()
	if err != nil {
		t.Fatalf("封包编码失败: %v", err)
	}

	decoded, err := protocol.ReadPacket(bytes.NewReader(encoded))
	if err != nil {
		t.Fatalf("封包解析失败: %v", err)
	}

	if decoded.OpCode != protocol.OpClientLogin {
		t.Errorf("操作码不匹配: 期望 %d, 实际得到 %d", protocol.OpClientLogin, decoded.OpCode)
	}

	bVal, ok := decoded.GetByte(0)
	if !ok || bVal != 42 {
		t.Errorf("单字节数值获取失败: 期望 42, 实际得到 %d", bVal)
	}

	sVal, ok := decoded.GetShort(1)
	if !ok || sVal != 1024 {
		t.Errorf("短整型数值获取失败: 期望 1024, 实际得到 %d", sVal)
	}

	iVal, ok := decoded.GetInt(2)
	if !ok || iVal != 999999 {
		t.Errorf("整型数值获取失败: 期望 999999, 实际得到 %d", iVal)
	}

	strVal, ok := decoded.GetString(3)
	if !ok || strVal != "test_player" {
		t.Errorf("字符串数值获取失败: 期望 test_player, 实际得到 %s", strVal)
	}

	rawVal, ok := decoded.GetBytes(4)
	if !ok || !reflect.DeepEqual(rawVal, []byte{0x01, 0x02, 0x03, 0x04}) {
		t.Errorf("原始字节切片获取失败: 实际得到 %v", rawVal)
	}

	if _, ok := decoded.GetString(99); ok {
		t.Errorf("越界索引读取未返回预期的 false")
	}
}

// TestFrameReadWrite 验证 TCP 模式下的 2 字节总长度前缀流式分帧读写
func TestFrameReadWrite(t *testing.T) {
	pkt := protocol.NewPacket(protocol.OpServerList)
	pkt.AddString("跨服主城")

	buf := new(bytes.Buffer)
	if err := protocol.WriteFrame(buf, pkt); err != nil {
		t.Fatalf("分帧写入失败: %v", err)
	}

	decoded, err := protocol.ReadFrame(buf)
	if err != nil {
		t.Fatalf("分帧读取失败: %v", err)
	}

	if decoded.OpCode != protocol.OpServerList {
		t.Errorf("分帧操作码不匹配: 期望 %d, 实际得到 %d", protocol.OpServerList, decoded.OpCode)
	}

	name, ok := decoded.GetString(0)
	if !ok || name != "跨服主城" {
		t.Errorf("分帧数据解析不符合预期: %s", name)
	}
}

