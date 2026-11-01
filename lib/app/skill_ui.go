package app

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"strings"

	"tw_wind/lib/protocol"
)

// Form 187 技能面板及组件代号定义
const (
	SkillListFormID    int32 = 187
	SkillListFormBase  int32 = 187000
	SkillTabMenJi      int32 = 187016
	SkillTabMenXiu     int32 = 187001
	SkillPagePrev      int32 = 187003
	SkillPageNext      int32 = 187004
	SkillListTable     int32 = 187005
	SkillTabTongXiu    int32 = 187006
	SkillTabLife       int32 = 187007
	SkillPageLabel     int32 = 187008
	SkillTitleWidget   int32 = 187010
	SkillColName       int32 = 187011
	SkillSoftLeft      int32 = 187012
	SkillSoftRight     int32 = 187013
	SkillColLevel      int32 = 187014
	SkillColStatus     int32 = 187015
	SkillChromeReturn  int32 = 187020
	SkillRowWidgetBase int32 = 187030
	SkillRowHitBase    int32 = 187050

	SkillDetailIcon       int32 = 187030
	SkillDetailName       int32 = 187031
	SkillDetailLevel      int32 = 187032
	SkillDetailEffectHead int32 = 187033
	SkillDetailEffect0    int32 = 187034
	SkillDetailEffect1    int32 = 187035
	SkillDetailEffect2    int32 = 187036
	SkillDetailSection    int32 = 187037
	SkillDetailReqLevel   int32 = 187038
	SkillDetailReqSect    int32 = 187039
	SkillDetailReqSilver  int32 = 187040
	SkillDetailReqCult    int32 = 187041
	SkillDetailNextHead   int32 = 187042
	SkillDetailNext0      int32 = 187043
	SkillDetailNext1      int32 = 187044
	SkillDetailNext2      int32 = 187045
	SkillDetailUpgrade    int32 = 187046
	SkillDetailUpgradeMax int32 = 187047
	SkillDetailToggle     int32 = 187048

	SkillMenuResource int32 = 187000

	SkillFormWidth         int16 = 240
	SkillFormHeight        int16 = 320
	SkillThemedCmd         int16 = -26858
	SkillWidgetCount       byte  = 12
	SkillRowWidgetCount    byte  = 4
	SkillDetailWidgetCount byte  = 18
	SkillTableRowToken           = 20
	SkillDetailLineWidth         = 14
	SkillDetailLineCount         = 3
	SkillRowStartY         int16 = 122
	SkillRowHeight         int16 = 24
	SkillSoftKeyY          int16 = 300
	SkillIconX             int16 = 16
	SkillTableX            int16 = 8
	SkillTableW            int16 = 224

	uiWidgetLabel byte = 2
	uiWidgetPanel byte = 4
	uiWidgetTable byte = 12
	uiFlagVisible byte = 8
	uiFlagButton  byte = 12
	uiNoNeighbor  int8 = -1

	skillPlainTextFlag   = 8
	skillTableSelectFlag = 256 | 1

	SkillStatusDash = "—"
)

// SkillDisplayRow 描述技能主面板表格中的单行渲染状态
type SkillDisplayRow struct {
	Name        string
	Level       int16
	MaxLevel    int16
	IconID      int32
	DisplayName string
	CanToggle   bool
	IsToggled   bool
}

// ShownName 返回该行技能对外展示名称
func (row SkillDisplayRow) ShownName() string {
	if row.DisplayName != "" {
		return row.DisplayName
	}
	return row.Name
}

// SkillDetailView 技能详情弹窗的完整排版数据
type SkillDetailView struct {
	Name       string
	IconID     int32
	Level      int16
	Effect     string
	ReqLevel   string
	ReqSect    string
	ReqSilver  string
	ReqCult    string
	NextEffect string
	CanToggle  bool
	IsToggled  bool
}

// ZipStoredBytes 将二进制数据以 STORE（无压缩）方式打包为 ZIP 封包
func ZipStoredBytes(name string, data []byte) []byte {
	nameBytes := []byte(name)
	buf := new(bytes.Buffer)
	buf.Write([]byte{0x50, 0x4b, 0x03, 0x04})
	writeU16LE(buf, 20)
	writeU16LE(buf, 0)
	writeU16LE(buf, 0)
	writeU16LE(buf, 0)
	writeU16LE(buf, 0)
	writeU32LE(buf, crc32.ChecksumIEEE(data))
	writeU32LE(buf, uint32(len(data)))
	writeU32LE(buf, uint32(len(data)))
	writeU16LE(buf, uint16(len(nameBytes)))
	writeU16LE(buf, 0)
	buf.Write(nameBytes)
	buf.Write(data)
	return buf.Bytes()
}

// UnzipStoredBytes 从 STORE 格式 ZIP 封包中解包出原始二进制数据
func UnzipStoredBytes(raw []byte) []byte {
	if len(raw) < 30 || raw[0] != 0x50 || raw[1] != 0x4b || raw[2] != 0x03 || raw[3] != 0x04 {
		return nil
	}
	method := uint16(raw[8]) | uint16(raw[9])<<8
	uncomp := int(uint32(raw[22]) | uint32(raw[23])<<8 | uint32(raw[24])<<16 | uint32(raw[25])<<24)
	nameLen := int(uint16(raw[26]) | uint16(raw[27])<<8)
	extraLen := int(uint16(raw[28]) | uint16(raw[29])<<8)
	start := 30 + nameLen + extraLen
	if method != 0 || start < 30 || start+uncomp > len(raw) {
		return nil
	}
	out := make([]byte, uncomp)
	copy(out, raw[start:start+uncomp])
	return out
}

func skillRel(id int32) int8 {
	return int8(id - SkillListFormBase)
}

func skillListFocus(tab int) int8 {
	switch tab {
	case 1:
		return skillRel(SkillTabMenXiu)
	case 2:
		return skillRel(SkillTabTongXiu)
	case 3:
		return skillRel(SkillTabLife)
	default:
		return skillRel(SkillTabMenJi)
	}
}

func skillListOpenFocus(tab, n int) int8 {
	if n > 0 {
		return skillRel(SkillListTable)
	}
	return skillListFocus(tab)
}

func skillListWidgetCount(n int) byte {
	if n <= 0 {
		return SkillWidgetCount
	}
	return SkillWidgetCount + 1 + byte(2*n)
}

// BuildSkillListUI 构建技能列表界面 Form 187 的二进制布局文件
func BuildSkillListUI(rows []SkillDisplayRow, page, tab, pageCount int) []byte {
	if pageCount <= 0 {
		pageCount = 1
	}
	n := len(rows)
	rowDown := uiNoNeighbor
	if n > 0 {
		rowDown = skillRel(SkillListTable)
	}
	focus := skillListOpenFocus(tab, n)
	goldLeft := skillRel(SkillPagePrev)
	buf := new(bytes.Buffer)

	writeUIFormHeader(buf, SkillListFormBase, 1, SkillFormWidth, SkillFormHeight, focus, 12, 13, SkillThemedCmd, skillListWidgetCount(n))
	writeUILabel(buf, SkillTabMenJi, uiNoNeighbor, skillRel(SkillPagePrev), uiNoNeighbor, skillRel(SkillTabMenXiu), 8, 32, 54, 26, uiFlagButton, "门技")
	writeUILabel(buf, SkillTabMenXiu, uiNoNeighbor, skillRel(SkillPagePrev), skillRel(SkillTabMenJi), skillRel(SkillTabTongXiu), 66, 32, 54, 26, uiFlagButton, "门修")
	writeUILabel(buf, SkillTabTongXiu, uiNoNeighbor, skillRel(SkillPageNext), skillRel(SkillTabMenXiu), skillRel(SkillTabLife), 124, 32, 54, 26, uiFlagButton, "通修")
	writeUILabel(buf, SkillTabLife, uiNoNeighbor, skillRel(SkillPageNext), skillRel(SkillTabTongXiu), uiNoNeighbor, 182, 32, 54, 26, uiFlagButton, "生活")
	writeUILabel(buf, SkillPagePrev, skillRel(SkillTabMenJi), rowDown, uiNoNeighbor, skillRel(SkillPageNext), 16, 66, 80, 26, uiFlagButton, "*上一页")
	writeUILabel(buf, SkillPageLabel, uiNoNeighbor, uiNoNeighbor, goldLeft, uiNoNeighbor, 104, 68, 32, 22, uiFlagVisible, fmt.Sprintf("%d/%d", page+1, pageCount))
	writeUILabel(buf, SkillPageNext, skillRel(SkillTabLife), rowDown, skillRel(SkillPagePrev), uiNoNeighbor, 144, 66, 80, 26, uiFlagButton, "#下一页")
	writeUILabel(buf, SkillColName, uiNoNeighbor, uiNoNeighbor, goldLeft, uiNoNeighbor, 16, 100, 36, 18, uiFlagVisible, "名称")
	writeUILabel(buf, SkillColLevel, uiNoNeighbor, uiNoNeighbor, goldLeft, uiNoNeighbor, 90, 100, 84, 18, uiFlagVisible, "等级/满级")
	writeUILabel(buf, SkillColStatus, uiNoNeighbor, uiNoNeighbor, goldLeft, uiNoNeighbor, 180, 100, 48, 18, uiFlagVisible, "状态")

	if n > 0 {
		rowHs := make([]int8, n)
		for i := range rowHs {
			rowHs[i] = int8(SkillRowHeight)
		}
		writeUITable(buf, SkillListTable, skillRel(SkillPagePrev), uiNoNeighbor, skillRel(SkillPagePrev), skillRel(SkillPageNext), SkillTableX, SkillRowStartY, SkillTableW, int16(n)*SkillRowHeight, []int16{SkillTableW}, rowHs, uiFlagButton)
	}

	for i, row := range rows {
		y := SkillRowStartY + int16(i)*SkillRowHeight
		iconID := SkillRowWidgetBase + int32(i)*int32(SkillRowWidgetCount)
		writeUIIcon(buf, iconID, SkillIconX, y+2, row.IconID)
	}

	for i, row := range rows {
		y := SkillRowStartY + int16(i)*SkillRowHeight
		hitboxID := SkillRowHitBase + int32(i)
		hitboxFlags := uiFlagVisible
		if row.CanToggle {
			hitboxFlags = uiFlagButton
		}
		writeUILabel(buf, hitboxID, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 176, y, 56, SkillRowHeight, hitboxFlags, "")
	}

	writeUILabel(buf, SkillSoftLeft, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	writeUILabel(buf, SkillSoftRight, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 195, SkillSoftKeyY, 45, 20, uiFlagVisible, "")

	return buf.Bytes()
}

// BuildSkillDetailUI 构建技能详细资料 Form 187 弹窗的二进制布局文件
func BuildSkillDetailUI(view SkillDetailView) []byte {
	buf := new(bytes.Buffer)
	widgetCount := SkillDetailWidgetCount
	focus := skillRel(SkillDetailUpgrade)
	if view.CanToggle {
		widgetCount++
		focus = skillRel(SkillDetailToggle)
	}

	writeUIFormHeader(buf, SkillListFormBase, 1, SkillFormWidth, SkillFormHeight, focus, 12, 13, SkillThemedCmd, widgetCount)
	writeUIIcon(buf, SkillDetailIcon, 16, 26, view.IconID)
	writeUILabel(buf, SkillDetailName, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 36, 26, 180, 18, uiFlagVisible, view.Name)
	writeUILabel(buf, SkillDetailLevel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 46, 208, 16, uiFlagVisible, fmt.Sprintf("当前等级：%d", view.Level))
	writeUILabel(buf, SkillDetailEffectHead, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 64, 208, 16, uiFlagVisible, "当前效果：")

	effect := wrapSkillDetailText(view.Effect, SkillDetailLineWidth, SkillDetailLineCount)
	writeUILabel(buf, SkillDetailEffect0, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 80, 208, 14, uiFlagVisible, effect[0])
	writeUILabel(buf, SkillDetailEffect1, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 94, 208, 14, uiFlagVisible, effect[1])
	writeUILabel(buf, SkillDetailEffect2, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 108, 208, 14, uiFlagVisible, effect[2])

	writeUILabel(buf, SkillDetailSection, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 126, 208, 16, uiFlagVisible, "升级条件")
	writeUILabel(buf, SkillDetailReqLevel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 144, 208, 16, uiFlagVisible, "角色等级："+view.ReqLevel)
	writeUILabel(buf, SkillDetailReqSect, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 160, 208, 16, uiFlagVisible, "所属门派："+view.ReqSect)
	writeUILabel(buf, SkillDetailReqSilver, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 176, 208, 16, uiFlagVisible, "银两消耗："+view.ReqSilver)
	writeUILabel(buf, SkillDetailReqCult, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 192, 208, 16, uiFlagVisible, "修为消耗："+view.ReqCult)

	writeUILabel(buf, SkillDetailNextHead, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 206, 208, 16, uiFlagVisible, "下级效果：")
	next := wrapSkillDetailText(view.NextEffect, SkillDetailLineWidth, SkillDetailLineCount)
	writeUILabel(buf, SkillDetailNext0, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 220, 208, 14, uiFlagVisible, next[0])
	writeUILabel(buf, SkillDetailNext1, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 234, 208, 14, uiFlagVisible, next[1])
	writeUILabel(buf, SkillDetailNext2, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 248, 208, 14, uiFlagVisible, next[2])

	if view.CanToggle {
		toggleText := "设为开启"
		if view.IsToggled {
			toggleText = "设为关闭"
		}
		writeUILabel(buf, SkillDetailToggle, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, skillRel(SkillDetailUpgrade), 10, 264, 68, 22, uiFlagButton, toggleText)
		writeUILabel(buf, SkillDetailUpgrade, uiNoNeighbor, uiNoNeighbor, skillRel(SkillDetailToggle), skillRel(SkillDetailUpgradeMax), 86, 264, 68, 22, uiFlagButton, "升一级")
		writeUILabel(buf, SkillDetailUpgradeMax, uiNoNeighbor, uiNoNeighbor, skillRel(SkillDetailUpgrade), uiNoNeighbor, 162, 264, 68, 22, uiFlagButton, "升满级")
	} else {
		writeUILabel(buf, SkillDetailUpgrade, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, skillRel(SkillDetailUpgradeMax), 28, 264, 80, 22, uiFlagButton, "升一级")
		writeUILabel(buf, SkillDetailUpgradeMax, uiNoNeighbor, uiNoNeighbor, skillRel(SkillDetailUpgrade), uiNoNeighbor, 132, 264, 80, 22, uiFlagButton, "升满级")
	}

	return buf.Bytes()
}

func wrapSkillDetailText(text string, maxRunes, maxLines int) []string {
	lines := make([]string, maxLines)
	if maxLines <= 0 {
		return lines
	}
	runes := []rune(text)
	for i := 0; i < maxLines && len(runes) > 0; i++ {
		n := maxRunes
		if n <= 0 || n > len(runes) {
			n = len(runes)
		}
		lines[i] = string(runes[:n])
		runes = runes[n:]
	}
	return lines
}

func padRunes(s string, n int, pad string) string {
	r := []rune(s)
	if len(r) >= n {
		return s
	}
	return s + strings.Repeat(pad, n-len(r))
}

// SkillTableRowText 将单行技能信息排版为表格纯文本单元
func SkillTableRowText(row SkillDisplayRow) string {
	name := padRunes(row.ShownName(), 4, "\u3000")
	level := padRunes(fmt.Sprintf("%d/%d", row.Level, row.MaxLevel), 4, " ")
	status := SkillStatusDash
	if row.CanToggle {
		if row.IsToggled {
			status = "开"
		} else {
			status = "关"
		}
	}
	return "　　" + name + "        " + level + "        " + status
}

// SkillTableFillText 拼接全部技能行注入到表格控件中的排版文本
func SkillTableFillText(rows []SkillDisplayRow) string {
	parts := make([]string, 0, len(rows))
	for i, row := range rows {
		parts = append(parts, fmt.Sprintf("9%s@%d", SkillTableRowText(row), SkillTableRowToken+i))
	}
	return strings.Join(parts, "_@")
}

// SkillChromeText 构造表单底部及标题栏文本
func SkillChromeText(title, left, right string, page, pages int) string {
	s := title + "_@" + left + "_@" + right
	if pages > 0 {
		s += fmt.Sprintf("_@%d/%d", page+1, pages)
	}
	return s
}

// SkillListChromeText 技能列表的标准 Chrome 格式化文本
func SkillListChromeText(page, pages int) string {
	if pages <= 0 {
		pages = 1
	}
	return SkillChromeText("技能列表", "操作", "返回", page, pages)
}

// SkillDetailChromeText 技能详情的标准 Chrome 格式化文本
func SkillDetailChromeText() string {
	return SkillChromeText("技能详情", "", "返回", 0, 0)
}

// SkillChromePacket 构建 OpCode 2500 UI 文本注入包
func SkillChromePacket(chrome string) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	pkt.AddInt(SkillListFormBase)
	pkt.AddShort(1)
	pkt.AddString(chrome)
	return pkt
}

// SkillTableFillPacket 构建向表格注入文字行的 OpCode 2500 包
func SkillTableFillPacket(rows []SkillDisplayRow) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	pkt.AddInt(SkillListTable)
	pkt.AddShort(1)
	pkt.AddString(SkillTableFillText(rows))
	return pkt
}

// SkillNamePlainPacket 控制控件纯文本渲染与表格选中阴影的 OpCode 1608 SubCmd 2 包
func SkillNamePlainPacket(n int) *protocol.Packet {
	ids := []int32{SkillPageLabel, SkillColName, SkillColLevel, SkillColStatus}
	for i := 0; i < n; i++ {
		ids = append(ids, SkillRowHitBase+int32(i))
	}
	flagCount := len(ids)
	if n > 0 {
		flagCount++
	}

	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(SkillListFormID)
	pkt.AddByte(0)
	pkt.AddByte(int8(n))
	for i := 0; i < n; i++ {
		iconID := SkillRowWidgetBase + int32(i)*int32(SkillRowWidgetCount)
		pkt.AddInt(iconID)
	}
	pkt.AddByte(0)
	pkt.AddByte(int8(flagCount))
	for _, id := range ids {
		pkt.AddInt(id)
		pkt.AddInt(skillPlainTextFlag)
		pkt.AddInt(1)
	}
	if n > 0 {
		pkt.AddInt(SkillListTable)
		pkt.AddInt(skillTableSelectFlag)
		pkt.AddInt(1)
	}
	pkt.AddByte(0)
	pkt.AddByte(0)
	return pkt
}

// SkillIconShowPacket 将隐藏的图标挂载到表单顶层的 OpCode 1608 SubCmd 2 包
func SkillIconShowPacket(n int) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(SkillListFormID)
	pkt.AddByte(int8(n))
	for i := 0; i < n; i++ {
		iconID := SkillRowWidgetBase + int32(i)*int32(SkillRowWidgetCount)
		pkt.AddInt(iconID)
	}
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)
	return pkt
}

func writeUIFormHeader(buf *bytes.Buffer, formID int32, formType byte, width, height int16, focus, leftSoft, rightSoft int8, cmd int16, widgetCount byte) {
	writeI32(buf, formID)
	_ = buf.WriteByte(formType)
	writeUIGeometry(buf, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, 0, width, height, 0, -1, cmd, uiFlagVisible)
	_ = buf.WriteByte(byte(focus))
	_ = buf.WriteByte(byte(leftSoft))
	_ = buf.WriteByte(byte(rightSoft))
	_ = buf.WriteByte(widgetCount)
}

func writeUIIcon(buf *bytes.Buffer, id int32, x, y int16, iconID int32) {
	res, frame := SkillIconResource(iconID)
	writeI32(buf, id)
	_ = buf.WriteByte(uiWidgetLabel)
	writeUIGeometry(buf, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, x, y, 16, 16, 0, -1, -1, uiFlagVisible)
	writeJavaUTF(buf, "")
	writeI32(buf, res)
	_ = buf.WriteByte(frame)
	_ = buf.WriteByte(0)
	_ = buf.WriteByte(0)
}

func writeUILabel(buf *bytes.Buffer, id int32, up, down, left, right int8, x, y, w, h int16, flags byte, text string) {
	writeI32(buf, id)
	_ = buf.WriteByte(uiWidgetLabel)
	writeUIGeometry(buf, up, down, left, right, x, y, w, h, 0, -1, -1, flags)
	writeJavaUTF(buf, text)
	writeI32(buf, 0)
	_ = buf.WriteByte(0)
	_ = buf.WriteByte(0)
	_ = buf.WriteByte(0)
}

func writeUITable(buf *bytes.Buffer, id int32, up, down, left, right int8, x, y, w, h int16, cols []int16, rows []int8, flags byte) {
	writeI32(buf, id)
	_ = buf.WriteByte(uiWidgetTable)
	writeUIGeometry(buf, up, down, left, right, x, y, w, h, 0, -1, -1, flags)
	_ = buf.WriteByte(byte(len(cols)))
	for _, col := range cols {
		writeI16(buf, col)
	}
	_ = buf.WriteByte(byte(len(rows)))
	for _, row := range rows {
		_ = buf.WriteByte(byte(row))
	}
	_ = buf.WriteByte(1)
	_ = buf.WriteByte(0)
}

func writeUIGeometry(buf *bytes.Buffer, up, down, left, right int8, x, y, w, h int16, color, extra int32, cmd int16, flags byte) {
	_ = buf.WriteByte(byte(up))
	_ = buf.WriteByte(byte(down))
	_ = buf.WriteByte(byte(left))
	_ = buf.WriteByte(byte(right))
	writeI16(buf, x)
	writeI16(buf, y)
	writeI16(buf, w)
	writeI16(buf, h)
	writeI32(buf, color)
	writeI32(buf, extra)
	writeI16(buf, cmd)
	_ = buf.WriteByte(flags)
}

func writeJavaUTF(buf *bytes.Buffer, text string) {
	payload := []byte(text)
	writeU16(buf, uint16(len(payload)))
	_, _ = buf.Write(payload)
}

func writeI16(buf *bytes.Buffer, value int16) {
	_ = binary.Write(buf, binary.BigEndian, value)
}

func writeU16(buf *bytes.Buffer, value uint16) {
	_ = binary.Write(buf, binary.BigEndian, value)
}

func writeI32(buf *bytes.Buffer, value int32) {
	_ = binary.Write(buf, binary.BigEndian, value)
}

func writeU16LE(buf *bytes.Buffer, value uint16) {
	_ = binary.Write(buf, binary.LittleEndian, value)
}

func writeU32LE(buf *bytes.Buffer, value uint32) {
	_ = binary.Write(buf, binary.LittleEndian, value)
}

