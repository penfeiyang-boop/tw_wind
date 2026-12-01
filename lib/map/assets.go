package tw_map

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
)

// createStoredZip 构建符合 J2ME 客户端解压规格的 STORE 模式二进制 ZIP 数据块
func createStoredZip(filename string, payload []byte) []byte {
	fnLen := len(filename)
	totalLen := 30 + fnLen + len(payload)
	buf := make([]byte, totalLen)

	// PK 文件头标志：PK\x03\x04
	buf[0] = 0x50
	buf[1] = 0x4B
	buf[2] = 0x03
	buf[3] = 0x04

	// 解压版本号（Version 20）
	buf[4] = 20
	buf[5] = 0

	// STORE 模式写入 CRC32 与未压缩长度
	binary.LittleEndian.PutUint32(buf[14:18], crc32.ChecksumIEEE(payload))
	pLen := uint32(len(payload))
	binary.LittleEndian.PutUint32(buf[18:22], pLen)
	binary.LittleEndian.PutUint32(buf[22:26], pLen)

	// 记录文件名长度
	binary.LittleEndian.PutUint16(buf[26:28], uint16(fnLen))

	// 写入文件名与原始载荷
	copy(buf[30:], []byte(filename))
	copy(buf[30+fnLen:], payload)

	return buf
}

// GenerateSyntheticMapAssets 读取 MapScene 场景定义，序列化生成 map.c（切片组件字典）与 map.g（网格碰撞与地表阵列）
func GenerateSyntheticMapAssets(scene *MapScene) ([]byte, []byte) {
	if scene == nil {
		scene = NewChanganCityMap()
	}

	paletteCount := int16(len(scene.Palette))
	if paletteCount == 0 {
		scene.Palette = []TilePaletteItem{{PaletteIndex: 0, ImageID: 110, LayerType: 0, GridWidth: 1, GridHeight: 1}}
		paletteCount = 1
	}

	// 构建 map.c：图元切片组件结构与空间图层字典
	bufC := new(bytes.Buffer)
	_ = binary.Write(bufC, binary.BigEndian, uint16(paletteCount))
	_ = binary.Write(bufC, binary.BigEndian, uint16(610))

	for _, item := range scene.Palette {
		bufC.WriteByte(0)

		layer := byte(item.LayerType)
		if layer == 0 {
			layer = 2
		}
		bufC.WriteByte(layer)

		gridW := uint8(item.GridWidth)
		if gridW == 0 {
			gridW = 1
		}
		gridH := uint8(item.GridHeight)
		if gridH == 0 {
			gridH = 1
		}
		bufC.WriteByte(gridW)
		bufC.WriteByte(gridH)

		if len(item.Pieces) == 0 {
			bufC.WriteByte(1)
			_ = binary.Write(bufC, binary.BigEndian, uint16(item.ImageID))
			bufC.WriteByte(0xF6) // 横向居中偏移（-10 像素对应 20 像素宽菱形瓦片）
			bufC.WriteByte(0xF6) // 纵向底角对齐偏移（-10 像素抵消客户端 aa.java 传入的 +d 底角基准）
			bufC.WriteByte(0)
		} else {
			bufC.WriteByte(byte(len(item.Pieces)))
			for _, p := range item.Pieces {
				_ = binary.Write(bufC, binary.BigEndian, uint16(p.ImageID))
				bufC.WriteByte(byte(p.OffsetX))
				bufC.WriteByte(byte(p.OffsetY))
				bufC.WriteByte(byte(p.Transform))
			}
		}
	}
	zipC := createStoredZip("map.c", bufC.Bytes())

	// 构建 map.g：网格填充索引序列与通行阻碍掩码
	gridW := int(scene.GridWidth)
	gridH := int(scene.GridHeight)
	gridCells := gridW * gridH
	bitmaskBytes := (gridCells + 7) / 8

	bufG := new(bytes.Buffer)
	bufG.WriteByte(byte(paletteCount))

	for _, item := range scene.Palette {
		_ = binary.Write(bufG, binary.BigEndian, uint16(item.PaletteIndex))
	}

	bufG.WriteByte(0)
	bufG.WriteByte(byte(gridW))
	bufG.WriteByte(byte(gridH))
	bufG.WriteByte(byte(scene.TileWidth))
	bufG.WriteByte(byte(scene.TileHeight))

	for y := 0; y < gridH; y++ {
		for x := 0; x < gridW; x++ {
			var val int16 = 0
			if y < len(scene.TerrainMatrix) && x < len(scene.TerrainMatrix[y]) {
				val = scene.TerrainMatrix[y][x]
			}
			bufG.WriteByte(byte(val))
		}
	}

	obsArray := make([]byte, bitmaskBytes)
	for y := 0; y < gridH; y++ {
		for x := 0; x < gridW; x++ {
			if scene.IsObstacle(int16(x), int16(y)) {
				idx := y*gridW + x
				obsArray[idx/8] |= (1 << uint(idx%8))
			}
		}
	}
	bufG.Write(obsArray)

	shadowArray := make([]byte, bitmaskBytes)
	bufG.Write(shadowArray)

	zipG := createStoredZip("map.g", bufG.Bytes())
	return zipC, zipG
}
