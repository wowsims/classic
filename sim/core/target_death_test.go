package core

import (
	"testing"
	"time"

	"github.com/wowsims/classic/sim/core/proto"
)

func ttkEncounter(duration float64, ttks ...float64) Encounter {
	targets := make([]*proto.Target, len(ttks))
	for i, s := range ttks {
		targets[i] = &proto.Target{Name: "T", TimeToKill: s}
	}
	return NewEncounter(&proto.Encounter{Duration: duration, DurationVariation: 10, Targets: targets})
}

func TestTimesToKillSetFightLength(t *testing.T) {
	// Plague ghoul pack: every target has a time to kill -> fight ends with the last.
	pack := ttkEncounter(120, 10, 15, 20, 25)
	if pack.Duration != 25*time.Second || pack.DurationVariation != 0 {
		t.Fatalf("pack fight = %v ±%v, want 25s ±0", pack.Duration, pack.DurationVariation)
	}
	// Noth + skeletons: the boss lives the whole fight -> duration unchanged.
	noth := ttkEncounter(120, 0, 12, 18)
	if noth.Duration != 120*time.Second || noth.DurationVariation != 10*time.Second {
		t.Fatalf("boss fight = %v ±%v, want 120s ±10s", noth.Duration, noth.DurationVariation)
	}
	if noth.Targets[1].TimeToKill != 12*time.Second || noth.Targets[0].TimeToKill != 0 {
		t.Fatalf("times to kill not set: %v / %v", noth.Targets[0].TimeToKill, noth.Targets[1].TimeToKill)
	}
	// No times to kill: nothing changes.
	plain := ttkEncounter(90, 0)
	if plain.Duration != 90*time.Second {
		t.Fatalf("plain fight = %v, want 90s", plain.Duration)
	}
}

func TestTargetDeathAndExecute(t *testing.T) {
	enc := ttkEncounter(120, 0, 10)
	sim := &Simulation{Environment: &Environment{Encounter: enc}}
	boss, add := enc.TargetUnits[0], enc.TargetUnits[1]
	sim.executePhase = 100 // boss not in execute

	for _, tc := range []struct {
		at                     time.Duration
		addDead, addExecute20  bool
		addExecute35, bossDead bool
	}{
		{at: 5 * time.Second},
		{at: 7 * time.Second, addExecute35: true},                     // last 35% of 10s starts at 6.5s
		{at: 8 * time.Second, addExecute20: true, addExecute35: true}, // last 20% starts at 8s
		{at: 10 * time.Second, addDead: true, addExecute20: true, addExecute35: true},
	} {
		sim.CurrentTime = tc.at
		if got := sim.IsTargetDead(add); got != tc.addDead {
			t.Errorf("%v: add dead = %v, want %v", tc.at, got, tc.addDead)
		}
		if got := sim.IsTargetInExecute(add, 20); got != tc.addExecute20 {
			t.Errorf("%v: add in execute 20 = %v, want %v", tc.at, got, tc.addExecute20)
		}
		if got := sim.IsTargetInExecute(add, 35); got != tc.addExecute35 {
			t.Errorf("%v: add in execute 35 = %v, want %v", tc.at, got, tc.addExecute35)
		}
		if sim.IsTargetDead(boss) || sim.IsTargetInExecute(boss, 20) {
			t.Errorf("%v: boss without a time to kill should follow the fight (alive, not in execute)", tc.at)
		}
	}
	// The boss follows the fight-wide execute phase.
	sim.executePhase = 20
	if !sim.IsTargetInExecute(boss, 20) {
		t.Errorf("boss should be in execute when the fight is")
	}
	// Players are never "dead targets".
	if sim.IsTargetDead(&Unit{Type: PlayerUnit}) || sim.IsTargetDead(nil) {
		t.Errorf("players/nil must not count as dead targets")
	}
	// After the add dies the next living target is the boss.
	sim.CurrentTime = 11 * time.Second
	if next := sim.nextLivingTarget(add); next != boss {
		t.Errorf("next living target after the add = %v, want the boss", next)
	}
}
