package dpswarrior

import (
	"math"
	"testing"

	"github.com/wowsims/classic/sim/core"
	"github.com/wowsims/classic/sim/core/proto"
	"github.com/wowsims/classic/sim/core/simsignals"
	"github.com/wowsims/classic/sim/core/stats"
)

// Runs a real Fury Warrior through a multi-scenario batch sim (undead boss
// 60s, 3-target cleave 25s, skull dies in 10s) on the actual engine.
func TestBulkScenariosRealSim(t *testing.T) {
	player := core.WithSpec(&proto.Player{
		Name:               "Warrior",
		Class:              proto.Class_ClassWarrior,
		Race:               proto.Race_RaceOrc,
		Equipment:          core.GetGearSet("../../../ui/warrior/gear_sets", "phase_1").GearSet,
		Consumes:           P1Consumes.Consumes,
		Buffs:              core.FullBuffs.Player,
		TalentsString:      P1Talents,
		Rotation:           core.GetAplRotation("../../../ui/warrior/apls", "dps_reck").Rotation,
		DistanceFromTarget: 5,
		ReactionTimeMs:     150,
	}, PlayerOptionsFury)
	raid := core.SinglePlayerRaidProto(player, core.FullBuffs.Party, core.FullBuffs.Raid, core.FullBuffs.Debuffs)

	boss := &proto.Target{
		Name:    "Boss",
		Level:   63,
		MobType: proto.MobType_MobTypeDemon,
		Stats:   stats.Stats{stats.Armor: 3731}.ToFloatArray(),
	}
	add := func(mobType proto.MobType) *proto.Target {
		t := &proto.Target{Name: "Add", Level: 63, MobType: mobType, TankIndex: -1, Stats: boss.Stats}
		return t
	}
	undead := &proto.Target{Name: "Undead boss", Level: 63, MobType: proto.MobType_MobTypeUndead, Stats: boss.Stats}

	req := &proto.BulkSimRequest{
		BaseSettings: &proto.RaidSimRequest{
			Raid:       raid,
			Encounter:  &proto.Encounter{Duration: 180, ExecuteProportion_20: 0.2, Targets: []*proto.Target{boss}},
			SimOptions: &proto.SimOptions{Iterations: 200, RandomSeed: 101},
		},
		BulkSettings: &proto.BulkSettings{
			IterationsPerCombo: 200,
			Scenarios: []*proto.BulkScenario{
				{Name: "Undead boss, 60s", Weight: 2, Encounter: &proto.Encounter{Duration: 60, ExecuteProportion_20: 0.2, Targets: []*proto.Target{undead}}},
				{Name: "Cleave, 25s", Weight: 1, Encounter: &proto.Encounter{Duration: 25, DurationVariation: 5, Targets: []*proto.Target{boss, add(proto.MobType_MobTypeDemon), add(proto.MobType_MobTypeDemon)}}},
				{Name: "Skull dies in 10s", Weight: 1, Encounter: &proto.Encounter{Duration: 10}},
			},
		},
	}

	result := core.BulkSim(simsignals.CreateSignals(), req, nil)
	if result.Error != nil {
		t.Fatalf("bulk sim error: %s", result.Error.Message)
	}
	base := result.GetEquippedGearResult()
	if len(base.GetScenarioResults()) != 3 {
		t.Fatalf("want 3 scenario results, got %d", len(base.GetScenarioResults()))
	}
	weighted := 0.0
	for _, sr := range base.GetScenarioResults() {
		dps := sr.GetUnitMetrics().GetDps().GetAvg()
		t.Logf("%-18s weight %.2f  dps %.1f", sr.GetName(), sr.GetWeight(), dps)
		if dps <= 0 {
			t.Errorf("%s: dps %v, want > 0", sr.GetName(), dps)
		}
		weighted += sr.GetWeight() * dps
	}
	got := base.GetUnitMetrics().GetDps().GetAvg()
	t.Logf("weighted average     dps %.1f", got)
	if math.Abs(got-weighted) > 1e-6 {
		t.Fatalf("combined dps %v, want weighted average %v", got, weighted)
	}
	// Three targets in range should out-damage the same warrior on one target.
	cleave := base.GetScenarioResults()[1].GetUnitMetrics().GetDps().GetAvg()
	skull := base.GetScenarioResults()[2].GetUnitMetrics().GetDps().GetAvg()
	if cleave <= skull {
		t.Errorf("3-target cleave dps %.1f should beat single-target 10s dps %.1f", cleave, skull)
	}
}
