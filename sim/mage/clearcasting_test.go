package mage

import (
	"testing"
	"time"

	"github.com/wowsims/classic/sim/core"
	"github.com/wowsims/classic/sim/core/proto"
	"github.com/wowsims/classic/sim/core/simsignals"
)

// Arcane Concentration with 5/5 points in the Arcane tree.
var arcaneConcentrationTalents = "000005"

func newClearcastingTestSim(t *testing.T) (*core.Simulation, *Mage) {
	t.Helper()

	player := core.WithSpec(&proto.Player{
		Class:         proto.Class_ClassMage,
		Race:          proto.Race_RaceTroll,
		Equipment:     core.GetGearSet("../../ui/mage/gear_sets", "p0.bis").GearSet,
		TalentsString: arcaneConcentrationTalents,
	}, PlayerOptions)

	rsr := &proto.RaidSimRequest{
		Raid:       core.SinglePlayerRaidProto(player, &proto.PartyBuffs{}, &proto.RaidBuffs{}, &proto.Debuffs{}),
		Encounter:  core.MakeSingleTargetEncounter(0),
		SimOptions: &proto.SimOptions{Iterations: 1, IsTest: true, RandomSeed: 101},
	}

	sim := core.NewSim(rsr, simsignals.CreateSignals())
	sim.Reset()

	mage := sim.Raid.Parties[0].Players[0].(*Mage)
	if mage.ClearcastingAura == nil {
		t.Fatal("expected Clearcasting aura to be registered with Arcane Concentration talented")
	}
	return sim, mage
}

func TestClearcastingIsConsumedByNextSpell(t *testing.T) {
	sim, mage := newClearcastingTestSim(t)

	var frostbolt *core.Spell
	for _, spell := range mage.Frostbolt {
		if spell != nil {
			frostbolt = spell
		}
	}
	if frostbolt == nil {
		t.Fatal("no Frostbolt rank registered")
	}

	mage.ClearcastingAura.Activate(sim)
	if cost := frostbolt.Cost.GetCurrentCost(); cost != 0 {
		t.Fatalf("expected Frostbolt to be free while Clearcasting is active, got cost %v", cost)
	}

	// Move past the "just activated" guard and finish a Frostbolt cast.
	sim.CurrentTime += time.Second
	mage.ClearcastingAura.OnCastComplete(mage.ClearcastingAura, sim, frostbolt)

	if mage.ClearcastingAura.IsActive() {
		t.Fatal("expected Clearcasting to be consumed by the next mage spell")
	}
	if cost := frostbolt.Cost.GetCurrentCost(); cost == 0 {
		t.Fatal("expected Frostbolt to cost mana again after Clearcasting was consumed")
	}
}
