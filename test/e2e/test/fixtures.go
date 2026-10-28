//go:build dev

package devtest

type fixtureVideo struct {
	Category    string
	Name        string
	Path        string
	PositionSec float64
	DurationSec float64
	Ended       bool
}

type mediaFixtures struct {
	GameOfThrones fixtureVideo
	Shameless     fixtureVideo
	BreakingBad   fixtureVideo
	TrueDetective fixtureVideo
	All           []fixtureVideo
}

func newMediaFixtures(cfg testConfig) mediaFixtures {
	fixtures := []fixtureVideo{
		{Category: "科幻", Name: "星际穿越.2014.mp4", PositionSec: 4800, DurationSec: 10140},
		{Category: "科幻", Name: "银翼杀手2049.2017.mp4"},
		{Category: "科幻", Name: "沙丘.2021.mp4", PositionSec: 20, DurationSec: 9360},
		{Category: "科幻", Name: "降临.2016.mp4"},
		{Category: "科幻", Name: "黑客帝国.1999.mp4", PositionSec: 8160, DurationSec: 8160, Ended: true},
		{Category: "历史", Name: "奥本海默.2023.mp4", PositionSec: 10800, DurationSec: 10800, Ended: true},
		{Category: "历史", Name: "1917.2019.mp4"},
		{Category: "历史", Name: "敦刻尔克.2017.mp4"},
		{Category: "历史", Name: "兄弟连.S01E01.mp4", PositionSec: 3600, DurationSec: 3600, Ended: true},
		{Category: "历史", Name: "王冠.S01E01.mp4", PositionSec: 1200, DurationSec: 3600},
		{Category: "美剧", Name: "权力的游戏.S01E01.mp4", PositionSec: 1500, DurationSec: 3600},
		{Category: "美剧", Name: "无耻之徒.S01E01.mp4", PositionSec: 3600, DurationSec: 3600, Ended: true},
		{Category: "美剧", Name: "绝命毒师.S01E01.mp4", PositionSec: 10, DurationSec: 3600},
		{Category: "美剧", Name: "真探.S01E01.mp4", DurationSec: 3600},
		{Category: "美剧", Name: "苍穹浩瀚.S01E01.mp4", PositionSec: 1800, DurationSec: 3600},
		{Category: "美剧", Name: "西部世界.S01E01.mp4"},
		{Category: "诺兰", Name: "盗梦空间.2010.mp4", PositionSec: 8880, DurationSec: 8880, Ended: true},
		{Category: "诺兰", Name: "信条.2020.mp4"},
		{Category: "诺兰", Name: "蝙蝠侠黑暗骑士.2008.mp4", PositionSec: 4200, DurationSec: 9120},
		{Category: "诺兰", Name: "致命魔术.2006.mp4"},
		{Category: "宫崎骏", Name: "千与千寻.2001.mp4", PositionSec: 7500, DurationSec: 7500, Ended: true},
		{Category: "宫崎骏", Name: "幽灵公主.1997.mp4"},
		{Category: "宫崎骏", Name: "哈尔的移动城堡.2004.mp4", PositionSec: 3000, DurationSec: 7140},
		{Category: "宫崎骏", Name: "风之谷.1984.mp4", PositionSec: 15, DurationSec: 7020},
		{Category: "宫崎骏", Name: "天空之城.1986.mp4"},
	}
	for i := range fixtures {
		fixtures[i].Path = cfg.folderName + "/" + fixtures[i].Category + "/" + fixtures[i].Name
	}
	return mediaFixtures{
		GameOfThrones: fixtures[10],
		Shameless:     fixtures[11],
		BreakingBad:   fixtures[12],
		TrueDetective: fixtures[13],
		All:           fixtures,
	}
}
