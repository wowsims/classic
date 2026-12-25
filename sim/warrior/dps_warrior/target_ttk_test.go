package dpswarrior

import (
	"testing"

	goproto "google.golang.org/protobuf/proto"

	"github.com/wowsims/classic/sim/core"
	"github.com/wowsims/classic/sim/core/proto"
	"github.com/wowsims/classic/sim/core/stats"
)

const executeSpellID = 20662

func furyRaid(rotation *proto.APLRotation) *proto.Raid {
	player := core.WithSpec(&proto.Player{
		Name:               "Warrior",
		Class:              proto.Class_ClassWarrior,
		Race:               proto.Race_RaceOrc,
		Equipment:          core.GetGearSet("../../../ui/warrior/gear_sets", "phase_1").GearSet,
		Consumes:           P1Consumes.Consumes,
		Buffs:              core.FullBuffs.Player,
		TalentsString:      P1Talents,
		Rotation:           rotation,
		DistanceFromTarget: 5,
		ReactionTimeMs:     150,
	}, PlayerOptionsFury)
	return core.SinglePlayerRaidProto(player, core.FullBuffs.Party, core.FullBuffs.Raid, core.FullBuffs.Debuffs)
}

func mob(name string, mobType proto.MobType, armor float64, ttk float64, tanked bool) *proto.Target {
	t := &proto.Target{Name: name, Level: 63, MobType: mobType, TimeToKill: ttk,
		Stats: stats.Stats{stats.Armor: armor}.ToFloatArray()}
	if !tanked {
		t.TankIndex = -1
	}
	return t
}

// Damage the player did to each target index, from the action metrics.
func damageByTarget(result *proto.RaidSimResult) map[int32]float64 {
	out := map[int32]float64{}
	for _, a := range result.GetRaidMetrics().GetParties()[0].GetPlayers()[0].GetActions() {
		for _, t := range a.GetTargets() {
			out[t.GetUnitIndex()] += t.GetDamage()
		}
	}
	return out
}

// Execute damage on one target (casts are recorded on another metrics
// entry, so damage is the reliable signal).
func executeDamageOn(result *proto.RaidSimResult, targetIndex int32) float64 {
	dmg := 0.0
	for _, a := range result.GetRaidMetrics().GetParties()[0].GetPlayers()[0].GetActions() {
		if a.GetId().GetSpellId() != executeSpellID {
			continue
		}
		for _, t := range a.GetTargets() {
			if t.GetUnitIndex() == targetIndex {
				dmg += t.GetDamage()
			}
		}
	}
	return dmg
}

func runFury(t *testing.T, rotation *proto.APLRotation, targets []*proto.Target, duration float64) *proto.RaidSimResult {
	t.Helper()
	result := core.RunRaidSim(&proto.RaidSimRequest{
		Raid:       furyRaid(rotation),
		Encounter:  &proto.Encounter{Duration: duration, ExecuteProportion_20: 0.2, Targets: targets},
		SimOptions: &proto.SimOptions{Iterations: 1000, RandomSeed: 7},
	})
	if result.Error != nil {
		t.Fatalf("sim error: %s", result.Error.Message)
	}
	return result
}

// Plague ghoul pack: 4 ghouls dying at 10/15/20/25s. The fight ends with the
// last ghoul, and a ghoul stops taking damage once it dies.
func TestPlagueGhoulPack(t *testing.T) {
	rotation := core.GetAplRotation("../../../ui/warrior/apls", "dps_reck").Rotation
	ghouls := []*proto.Target{
		mob("Ghoul 1", proto.MobType_MobTypeUndead, 3000, 10, true),
		mob("Ghoul 2", proto.MobType_MobTypeUndead, 3000, 15, false),
		mob("Ghoul 3", proto.MobType_MobTypeUndead, 3000, 20, false),
		mob("Ghoul 4", proto.MobType_MobTypeUndead, 3000, 25, false),
	}
	result := runFury(t, rotation, ghouls, 120)
	dmg := damageByTarget(result)
	t.Logf("damage per ghoul (summed over iterations): %.0f / %.0f / %.0f / %.0f", dmg[0], dmg[1], dmg[2], dmg[3])
	for i := int32(0); i < 4; i++ {
		if dmg[i] <= 0 {
			t.Errorf("ghoul %d took no damage", i+1)
		}
	}
	// Same pack, nobody dies early (all live the full 25s): ghoul 1 takes far
	// more damage than when it dies at 10s.
	immortal := []*proto.Target{
		mob("Ghoul 1", proto.MobType_MobTypeUndead, 3000, 0, true),
		mob("Ghoul 2", proto.MobType_MobTypeUndead, 3000, 0, false),
		mob("Ghoul 3", proto.MobType_MobTypeUndead, 3000, 0, false),
		mob("Ghoul 4", proto.MobType_MobTypeUndead, 3000, 0, false),
	}
	alive := damageByTarget(runFury(t, rotation, immortal, 25))
	t.Logf("ghoul 1 damage: dies at 10s %.0f vs lives 25s %.0f", dmg[0], alive[0])
	if !(dmg[0] < 0.7*alive[0]) {
		t.Errorf("ghoul 1 should take much less damage when it dies at 10s: %.0f vs %.0f", dmg[0], alive[0])
	}
	// The fight should have ended at 25s, not 120s: total damage / dps ≈ 25s per iteration.
	total := 0.0
	for _, d := range dmg {
		total += d
	}
	seconds := total / 1000 / result.GetRaidMetrics().GetParties()[0].GetPlayers()[0].GetDps().GetAvg()
	if seconds < 24 || seconds > 26 {
		t.Errorf("fight length ≈ %.1fs, want 25s (last ghoul's time to kill)", seconds)
	}
}

// Noth with two skeletons that die quickly from cleave (12s and 18s).
// Compares the normal rotation with one that also uses Execute on a
// skeleton as soon as it is in its own execute range ("mouseover execute").
// Reports Noth DPS (kill speed) and total DPS for both.
func TestNothMouseoverExecute(t *testing.T) {
	base := core.GetAplRotation("../../../ui/warrior/apls", "dps_reck").Rotation
	mouseover := goproto.Clone(base).(*proto.APLRotation)
	var extra []*proto.APLListItem
	for _, idx := range []int32{1, 2} {
		target := &proto.UnitReference{Type: proto.UnitReference_Target, Index: idx}
		extra = append(extra, &proto.APLListItem{Action: &proto.APLAction{
			Condition: &proto.APLValue{Value: &proto.APLValue_IsExecutePhase{IsExecutePhase: &proto.APLValueIsExecutePhase{
				Threshold: proto.APLValueIsExecutePhase_E20, Target: target}}},
			Action: &proto.APLAction_CastSpell{CastSpell: &proto.APLActionCastSpell{
				SpellId: &proto.ActionID{RawId: &proto.ActionID_SpellId{SpellId: executeSpellID}, Rank: 5}, Target: target}},
		}})
	}
	mouseover.PriorityList = append(extra, mouseover.PriorityList...)

	targets := func() []*proto.Target {
		return []*proto.Target{
			mob("Noth", proto.MobType_MobTypeUndead, 3731, 0, true),
			// Skeletons: no Sunder Armor stacks, lower armor.
			mob("Skeleton 1", proto.MobType_MobTypeUndead, 1500, 12, false),
			mob("Skeleton 2", proto.MobType_MobTypeUndead, 1500, 18, false),
		}
	}
	const fight = 120.0
	type summary struct{ noth, total float64 }
	run := func(rot *proto.APLRotation) (summary, *proto.RaidSimResult) {
		r := runFury(t, rot, targets(), fight)
		dmg := damageByTarget(r)
		total := dmg[0] + dmg[1] + dmg[2]
		dps := r.GetRaidMetrics().GetParties()[0].GetPlayers()[0].GetDps().GetAvg()
		return summary{noth: dps * dmg[0] / total, total: dps}, r
	}
	normal, rNormal := run(base)
	withMouseover, r := run(mouseover)
	t.Logf("normal rotation:        Noth DPS %.1f, total DPS %.1f", normal.noth, normal.total)
	t.Logf("with mouseover Execute: Noth DPS %.1f, total DPS %.1f", withMouseover.noth, withMouseover.total)
	skeletons := func(res *proto.RaidSimResult) float64 {
		return (executeDamageOn(res, 1) + executeDamageOn(res, 2)) / 1000 / fight
	}
	t.Logf("Execute DPS on the skeletons: normal %.1f, with mouseover %.1f", skeletons(rNormal), skeletons(r))

	if !(skeletons(r) > skeletons(rNormal)) {
		t.Fatalf("mouseover Execute should add Execute damage on the skeletons")
	}
	if normal.noth <= 0 || withMouseover.noth <= 0 {
		t.Fatalf("no damage on Noth")
	}
}
