package test

import (
	"testing"
	"tw_wind/lib/app"
)

// TestStrengthBadgeTiersAndBoundaries 验证 14 阶实力徽章（对应 5961515.png 第 0 至 13 帧）的阈值区间与中文名称映射
func TestStrengthBadgeTiersAndBoundaries(t *testing.T) {
	cases := []struct {
		power    int
		wantCode int8
		wantName string
	}{
		{-10, 0, "民"},
		{0, 0, "民"},
		{99, 0, "民"},
		{100, 1, "武"},
		{199, 1, "武"},
		{200, 2, "勇"},
		{299, 2, "勇"},
		{300, 3, "侠"},
		{399, 3, "侠"},
		{400, 4, "尉"},
		{499, 4, "尉"},
		{500, 5, "督"},
		{599, 5, "督"},
		{600, 6, "将"},
		{699, 6, "将"},
		{700, 7, "王"},
		{799, 7, "王"},
		{800, 8, "仙"},
		{899, 8, "仙"},
		{900, 9, "神"},
		{999, 9, "神"},
		{1000, 10, "帝"},
		{1199, 10, "帝"},
		{1200, 11, "皇"},
		{1399, 11, "皇"},
		{1400, 12, "圣"},
		{1599, 12, "圣"},
		{1600, 13, "天"},
		{3200, 13, "天"},
	}

	for _, tc := range cases {
		gotCode := app.StrengthBadgeFromPower(tc.power)
		if gotCode != tc.wantCode {
			t.Errorf("StrengthBadgeFromPower(%d) = %d, want %d (%s)", tc.power, gotCode, tc.wantCode, tc.wantName)
		}
		gotName := app.StrengthBadgeName(gotCode)
		if gotName != tc.wantName {
			t.Errorf("StrengthBadgeName(%d) = %q, want %q", gotCode, gotName, tc.wantName)
		}
	}

	if got := app.StrengthBadgeName(-1); got != "" {
		t.Errorf("StrengthBadgeName(-1) = %q, want empty string", got)
	}
	if got := app.StrengthBadgeName(14); got != "" {
		t.Errorf("StrengthBadgeName(14) = %q, want empty string", got)
	}
}

// TestPlayerRealmBadgeTracksPowerBreakdown 验证角色新建与 RecalculateStats 后 RealmBadge 随总实力动态刷新，不再写死为 9
func TestPlayerRealmBadgeTracksPowerBreakdown(t *testing.T) {
	player := app.NewPlayer(nil, 9601, 0, 9601, "徽章测试", 4, 1, 1001)
	if player.RealmBadge != 0 {
		t.Fatalf("1 级新角色总实力为 1，RealmBadge 应为 0(民)，实际: %d", player.RealmBadge)
	}

	player.Level = 120
	player.Cultivations = app.CultivationLevel{
		AttackLevel:  80,
		DefenseLevel: 80,
		MagDefLevel:  80,
		SealResLevel: 80,
	}
	ws := player.EnsureMartialSoul()
	for i := range ws.SlotStars {
		ws.SlotStars[i] = 44
	}
	player.RecalculateStats()

	pb := app.ComputePlayerPowerBreakdown(player)
	wantBadge := app.StrengthBadgeFromPower(pb.GrandTotal)
	if pb.GrandTotal != 1012 || wantBadge != 10 {
		t.Fatalf("测试角色总实力计算异常: grandTotal=%d badge=%d", pb.GrandTotal, wantBadge)
	}
	if player.RealmBadge != wantBadge {
		t.Fatalf("RecalculateStats 后 RealmBadge 未同步更新: got=%d want=%d", player.RealmBadge, wantBadge)
	}
}
