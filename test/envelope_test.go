package test

import (
	"testing"
	"tw_wind/lib/protocol"
)

// TestHTTPEnvelopePackingAndParsing 验证 HTTP 传输信封的封装与拆包解析
func TestHTTPEnvelopePackingAndParsing(t *testing.T) {
	pkt1 := protocol.NewLoginSuccessPacket(1001, 888999, "127.0.0.1", 5912)
	pkt2 := protocol.NewServerListPacket()

	const testSession uint32 = 0x12345678
	const testCounter uint32 = 0x00000005

	envelopeBytes, err := protocol.PackHTTPEnvelope(testSession, testCounter, pkt1, pkt2)
	if err != nil {
		t.Fatalf("信封打包失败: %v", err)
	}

	env, err := protocol.ParseHTTPEnvelope(envelopeBytes)
	if err != nil {
		t.Fatalf("信封解析失败: %v", err)
	}

	if env.Session != testSession {
		t.Errorf("会话 ID 不一致: 期望 %x, 实际得到 %x", testSession, env.Session)
	}
	if env.Counter != testCounter {
		t.Errorf("计数器不一致: 期望 %d, 实际得到 %d", testCounter, env.Counter)
	}
	if len(env.Packets) != 2 {
		t.Fatalf("解析得到的封包数量不一致: 期望 2, 实际得到 %d", len(env.Packets))
	}

	if env.Packets[0].OpCode != protocol.OpLoginGateway {
		t.Errorf("第一个封包操作码不匹配: %d", env.Packets[0].OpCode)
	}
	accID, ok := env.Packets[0].GetInt(0)
	if !ok || accID != 1001 {
		t.Errorf("第一个封包账号数据不匹配: %d", accID)
	}

	if env.Packets[1].OpCode != protocol.OpServerList {
		t.Errorf("第二个封包操作码不匹配: %d", env.Packets[1].OpCode)
	}
}

// TestMalformedHTTPEnvelope 验证非法的信封字节数据能够被安全捕获而不发生恐慌
func TestMalformedHTTPEnvelope(t *testing.T) {
	shortData := []byte{0x00, 0x05, 0x01}
	_, err := protocol.ParseHTTPEnvelope(shortData)
	if err == nil {
		t.Errorf("过短的数据应该解析失败")
	}

	overflowData := []byte{
		0x00, 0xFF,
		0x00, 0x00, 0x00, 0x01,
		0x00, 0x00, 0x00, 0x02,
		0x01,
	}
	_, err = protocol.ParseHTTPEnvelope(overflowData)
	if err == nil {
		t.Errorf("声明长度超出实际数据的大包应该解析失败")
	}
}

