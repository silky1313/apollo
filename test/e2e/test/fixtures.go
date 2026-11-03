//go:build dev

package devtest

type fixtureVideo struct {
	VideoCollection string
	Path            string
	PositionSec     float64
	DurationSec     float64
	Ended           bool
}

type mediaFixtures struct {
	GameOfThrones fixtureVideo
	Shameless     fixtureVideo
	BreakingBad   fixtureVideo
	TrueDetective fixtureVideo
	All           []fixtureVideo
}

func newMediaFixtures() mediaFixtures {
	fixtures := []fixtureVideo{
		{VideoCollection: "科幻电影", Path: "星际穿越.2014.mp4", PositionSec: 4800, DurationSec: 10140},
		{VideoCollection: "科幻电影", Path: "经典/未来/银翼杀手2049.2017.mp4"},
		{VideoCollection: "科幻电影", Path: "经典/未来/太空/沙丘.2021.mp4", PositionSec: 20, DurationSec: 9360},
		{VideoCollection: "科幻电影", Path: "经典/未来/太空/外星文明/降临.2016.mp4"},
		{VideoCollection: "科幻电影", Path: "经典/黑客帝国.1999.mp4", PositionSec: 8160, DurationSec: 8160, Ended: true},
		{VideoCollection: "历史影视", Path: "历史/奥本海默.2023.mp4", PositionSec: 10800, DurationSec: 10800, Ended: true},
		{VideoCollection: "历史影视", Path: "1917.2019.mp4"},
		{VideoCollection: "历史影视", Path: "历史/近现代/战争/敦刻尔克.2017.mp4"},
		{VideoCollection: "历史影视", Path: "历史/近现代/战争/二战/兄弟连.S01E01.mp4", PositionSec: 3600, DurationSec: 3600, Ended: true},
		{VideoCollection: "历史影视", Path: "历史/近现代/王冠.S01E01.mp4", PositionSec: 1200, DurationSec: 3600},
		{VideoCollection: "美剧", Path: "海外/美国/长篇剧集/热门/第01季/权力的游戏.S01E01.mp4", PositionSec: 1500, DurationSec: 3600},
		{VideoCollection: "美剧", Path: "海外/无耻之徒.S01E01.mp4", PositionSec: 3600, DurationSec: 3600, Ended: true},
		{VideoCollection: "美剧", Path: "海外/美国/绝命毒师.S01E01.mp4", PositionSec: 10, DurationSec: 3600},
		{VideoCollection: "美剧", Path: "真探.S01E01.mp4", DurationSec: 3600},
		{VideoCollection: "美剧", Path: "海外/美国/长篇剧集/苍穹浩瀚.S01E01.mp4", PositionSec: 1800, DurationSec: 3600},
		{VideoCollection: "美剧", Path: "海外/美国/长篇剧集/热门/西部世界.S01E01.mp4"},
		{VideoCollection: "诺兰精选", Path: "作品/科幻/盗梦空间.2010.mp4", PositionSec: 8880, DurationSec: 8880, Ended: true},
		{VideoCollection: "诺兰精选", Path: "信条.2020.mp4"},
		{VideoCollection: "诺兰精选", Path: "作品/科幻/蝙蝠侠/蝙蝠侠黑暗骑士.2008.mp4", PositionSec: 4200, DurationSec: 9120},
		{VideoCollection: "诺兰精选", Path: "作品/致命魔术.2006.mp4"},
		{VideoCollection: "宫崎骏动画", Path: "吉卜力/宫崎骏/千与千寻.2001.mp4", PositionSec: 7500, DurationSec: 7500, Ended: true},
		{VideoCollection: "宫崎骏动画", Path: "吉卜力/幽灵公主.1997.mp4"},
		{VideoCollection: "宫崎骏动画", Path: "吉卜力/宫崎骏/奇幻/哈尔的移动城堡.2004.mp4", PositionSec: 3000, DurationSec: 7140},
		{VideoCollection: "宫崎骏动画", Path: "吉卜力/宫崎骏/奇幻/经典/风之谷.1984.mp4", PositionSec: 15, DurationSec: 7020},
		{VideoCollection: "宫崎骏动画", Path: "天空之城.1986.mp4"},
	}
	return mediaFixtures{
		GameOfThrones: fixtures[10],
		Shameless:     fixtures[11],
		BreakingBad:   fixtures[12],
		TrueDetective: fixtures[13],
		All:           fixtures,
	}
}
