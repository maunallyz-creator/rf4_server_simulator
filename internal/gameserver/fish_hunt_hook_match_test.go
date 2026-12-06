package gameserver

import (
	"context"
	"testing"
)

// hookMatched 是「这一尾鱼在发鱼端真的经过了钩型软匹配筛选」的唯一凭据，
// 抬竿端的几何惩罚全靠它放行。此前只有档位比例早退分支被断言为 false，
// 生产端置真的那两条分支（strength>0 且未保底 / 保底跳过）没有任何用例；
// 把 hookMatched 提到 if 之外、或让保底也置真，测试依旧全绿，而后者正是
// 「小钩遇超容量鱼被判嘬饵、黑漂不上鱼」的缺陷本身。这里直接驱动生产端
// sampleHuntWeight：路亚族不需要窝料即可把阶段抬离日常档，用水域状态而非
// 手工构造 HookSpawnMatched 来覆盖两条分支。
func TestSampleHuntWeightHookMatchedByGate(t *testing.T) {
	cases := []struct {
		name     string
		strength string
		grade    string
		pity     int64
		want     bool
	}{
		{name: "软匹配生效_置真", strength: "2", grade: "0", want: true},
		{name: "奖杯硬保底跳过筛选_置假", strength: "2", grade: "0", pity: 60, want: false},
		{name: "强度为零_不筛选_置假", strength: "0", grade: "0", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := newRigTestServer(t)
			setWeatherTestTunable(t, srv, "grade_ratio_enabled", tc.grade)
			setWeatherTestTunable(t, srv, "fish_hunt_enabled", "1")
			setWeatherTestTunable(t, srv, tunableHookSpawnMatchStrength, tc.strength)

			c := fishRollContext{
				rigType: 5, // 路亚族：阶段只吃搜索时长，不依赖窝料账本
				loc:     "hook-match-test",
				cache:   newFishingRollCache(),
			}
			// Mode 必须与本次判鱼一致：钓法切换会清空搜索时长与保底计数，
			// 否则 Pity 在进入阶段判定前就被重置，保底分支永远驱动不到。
			h := &fishHuntState{Mode: fishHuntModeLure, ActiveSeconds: 1e5, ValidBites: 1e4, Pity: tc.pity}
			_, _, readiness, hookMatched := srv.sampleHuntWeight(context.Background(), "perch", 1, 1, 0, c, h)
			if readiness.Stage == fishHuntDaily {
				t.Fatalf("路亚族在长搜索时长下应抬离日常档，实得 stage=%d（保底分支没有被驱动）", readiness.Stage)
			}
			if hookMatched != tc.want {
				t.Fatalf("hookMatched=%v，期望 %v（stage=%d force 由 Pity=%d 决定）",
					hookMatched, tc.want, readiness.Stage, tc.pity)
			}
		})
	}
}
