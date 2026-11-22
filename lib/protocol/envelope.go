package protocol

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"net/http"
)

// HTTPEnvelope 天问客户端与服务端在 HTTP/HTTPS 信道传输的完整数据信封
type HTTPEnvelope struct {
	Session uint32    // 会话编号
	Counter uint32    // 通信包时序计数器
	Packets []*Packet // 信封内封装的业务封包列表
}

// ParseHTTPEnvelope 从二进制字节流中解析天问标准网络信封及其携带的所有业务子包
func ParseHTTPEnvelope(body []byte) (HTTPEnvelope, error) {
	var env HTTPEnvelope
	if len(body) < 11 {
		return env, errors.New("信封长度小于协议头部最小长度")
	}

	declared := int(binary.BigEndian.Uint16(body[:2]))
	if declared+2 > len(body) {
		return env, errors.New("声明的数据负载长度超过实际接收字节数")
	}

	env.Session = binary.BigEndian.Uint32(body[2:6])
	env.Counter = binary.BigEndian.Uint32(body[6:10])
	count := int(body[10])
	pos := 11

	for i := 0; i < count; i++ {
		if pos+2 > len(body) {
			break
		}
		frameLen := int(binary.BigEndian.Uint16(body[pos : pos+2]))
		pos += 2
		packetLen := frameLen - 2
		if packetLen < 2 || pos+packetLen > len(body) {
			break
		}

		pkt, err := ReadPacket(bytes.NewReader(body[pos : pos+packetLen]))
		if err == nil {
			env.Packets = append(env.Packets, pkt)
		}
		pos += packetLen
	}

	return env, nil
}

// PackHTTPEnvelope 将一个或多个业务封包封装为符合天问官方规范的二进制 HTTP 信封
func PackHTTPEnvelope(session, counter uint32, packets ...*Packet) ([]byte, error) {
	payloadBuf := new(bytes.Buffer)
	pktCount := 0
	for _, pkt := range packets {
		if pkt == nil {
			continue
		}
		data, err := pkt.Encode()
		if err != nil {
			return nil, err
		}
		if 2+len(data) > math.MaxUint16 {
			return nil, fmt.Errorf("envelope sub-packet too long: %d", 2+len(data))
		}
		frameLen := uint16(2 + len(data))
		if err := binary.Write(payloadBuf, binary.BigEndian, frameLen); err != nil {
			return nil, err
		}
		if _, err := payloadBuf.Write(data); err != nil {
			return nil, err
		}
		pktCount++
	}

	if pktCount > 255 {
		return nil, fmt.Errorf("envelope packet count exceeds byte limit: %d", pktCount)
	}
	payloadBytes := payloadBuf.Bytes()
	if 9+len(payloadBytes) > math.MaxUint16 {
		return nil, fmt.Errorf("envelope payload exceeds uint16 limit: %d", 9+len(payloadBytes))
	}
	declared := uint16(9 + len(payloadBytes))

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.BigEndian, declared); err != nil {
		return nil, err
	}
	if err := binary.Write(buf, binary.BigEndian, session); err != nil {
		return nil, err
	}
	if err := binary.Write(buf, binary.BigEndian, counter); err != nil {
		return nil, err
	}
	if err := buf.WriteByte(byte(pktCount)); err != nil {
		return nil, err
	}
	if _, err := buf.Write(payloadBytes); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// WriteHTTPResponse 将业务封包打包装入 HTTP 信封并直接回写至客户端响应流
func WriteHTTPResponse(w http.ResponseWriter, session, counter uint32, packets ...*Packet) error {
	respBytes, err := PackHTTPEnvelope(session, counter, packets...)
	if err != nil {
		http.Error(w, "packet encode failed", http.StatusInternalServerError)
		return err
	}

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(respBytes)))
	w.WriteHeader(http.StatusOK)
	_, err = w.Write(respBytes)
	return err
}

// NewLoginSuccessPacket 验证通过，下发账号流水号、一次性门票以及引导连接的 TCP 网关信息
func NewLoginSuccessPacket(accountID int64, ticket int32, host string, port int32) *Packet {
	p := NewPacket(OpLoginGateway)
	p.AddInt(int32(accountID))
	p.AddInt(ticket)
	p.AddInt(port)
	p.AddString(host)
	p.AddByte(1)
	p.AddByte(0)
	return p
}

// NewLoginFailurePacket 验证失败，下发标准的 IDFAIL 指令通知封包
func NewLoginFailurePacket() *Packet {
	p := NewPacket(OpLoginGateway)
	p.AddInt(1)
	p.AddInt(0)
	p.AddInt(0)
	p.AddString("IDFAIL")
	p.AddByte(0)
	p.AddByte(0)
	return p
}

// NewServerListPacket 构造服务器分区列表数据封包
func NewServerListPacket() *Packet {
	p := NewPacket(OpServerList)
	p.AddByte(1)               // 区服总数
	p.AddString("1区 梦回大唐") // 区服对外展示名称
	p.AddString("tw_server_1") // 区服内部唯一标识
	p.AddByte(1)               // 官方推荐度
	p.AddByte(0)
	return p
}

