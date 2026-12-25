package core

import (
	"math"
	"strings"
	"testing"

	"github.com/wowsims/classic/sim/core/proto"
	"github.com/wowsims/classic/sim/core/simsignals"
)

// fakeScenarioRunSim returns a DPS that depends on the fight length and the
// equipped main hand, so the tests can check how scenarios change rankings:
//   - Starshard Edge is strong on short fights (+300 at <= 30s, +50 otherwise)
//   - Pillar of Fortitude is strong on long fights (+250 at >= 60s)
//   - every undead target adds 20
func fakeScenarioRunSim(rsr *proto.RaidSimRequest, _ chan *proto.ProgressMetrics, _ bool, _ simsignals.Signals) *proto.RaidSimResult {
	dps := 1000.0
	duration := rsr.GetEncounter().GetDuration()
	switch rsr.GetRaid().GetParties()[0].GetPlayers()[0].GetEquipment().GetItems()[proto.ItemSlot_ItemSlotMainHand].GetId() {
	case itemStarshardEdge:
		if duration <= 30 {
			dps += 300
		} else {
			dps += 50
		}
	case itemPillarOfFortitude:
		if duration >= 60 {
			dps += 250
		}
	}
	for _, t := range rsr.GetEncounter().GetTargets() {
		if t.GetMobType() == proto.MobType_MobTypeUndead {
			dps += 20
		}
	}
	dist := func() *proto.DistributionMetrics {
		return &proto.DistributionMetrics{Avg: dps, Stdev: 10, Min: dps - 30, Max: dps + 30}
	}
	return &proto.RaidSimResult{
		RaidMetrics: &proto.RaidMetrics{
			Dps: dist(),
			Parties: []*proto.PartyMetrics{{
				Players: []*proto.UnitMetrics{{Name: "player", Dps: dist()}},
			}},
		},
	}
}

func scenarioBulkRequest(items []*proto.ItemSpec, scenarios []*proto.BulkScenario) *proto.BulkSimRequest {
	return &proto.BulkSimRequest{
		BaseSettings: &proto.RaidSimRequest{
			Raid: &proto.Raid{
				Parties: []*proto.Party{{
					Players: []*proto.Player{{
						Name:      "player",
						Equipment: createEquipmentFromItems(),
					}},
				}},
			},
			Encounter: &proto.Encounter{
				Duration: 180,
				Targets:  []*proto.Target{{Name: "Base target", MobType: proto.MobType_MobTypeDemon}},
			},
			SimOptions: &proto.SimOptions{Iterations: 100},
		},
		BulkSettings: &proto.BulkSettings{
			Items:              items,
			Combinations:       false,
			IterationsPerCombo: 100,
			Scenarios:          scenarios,
		},
	}
}

func runScenarioBulk(t *testing.T, req *proto.BulkSimRequest) *proto.BulkSimResult {
	t.Helper()
	addToDatabase(tinyItemDatabase)
	bulk := &bulkSimRunner{SingleRaidSimRunner: fakeScenarioRunSim, Request: req}
	got := bulk.Run(simsignals.CreateSignals(), nil)
	if got.Error != nil {
		t.Fatalf("bulk sim returned error: %s", got.Error.Message)
	}
	return got
}

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestBulkScenariosEquippedGearOnly(t *testing.T) {
	// No items: "sim my current gear in every scenario".
	scenarios := []*proto.BulkScenario{
		{Name: "Undead boss, 60s", Weight: 1, Encounter: &proto.Encounter{Duration: 60,
			Targets: []*proto.Target{{Name: "Undead", MobType: proto.MobType_MobTypeUndead}}}},
		{Name: "Cleave, 25s", Weight: 2, Encounter: &proto.Encounter{Duration: 25, DurationVariation: 5,
			Targets: []*proto.Target{{MobType: proto.MobType_MobTypeUndead}, {MobType: proto.MobType_MobTypeUndead}, {}}}},
		{Name: "Same boss, 10s", Weight: 0, Encounter: &proto.Encounter{Duration: 10}},
	}
	got := runScenarioBulk(t, scenarioBulkRequest(nil, scenarios))

	base := got.GetEquippedGearResult()
	if len(base.GetScenarioResults()) != 3 {
		t.Fatalf("want 3 scenario results, got %d", len(base.GetScenarioResults()))
	}
	wantDps := []float64{1020, 1040, 1000}    // 1 undead, 2 undead, base demon target
	wantWeights := []float64{0.25, 0.5, 0.25} // weight 0 counts as 1
	combined := 0.0
	for i, sr := range base.GetScenarioResults() {
		if sr.GetName() != scenarios[i].GetName() {
			t.Errorf("scenario %d name = %q, want %q", i, sr.GetName(), scenarios[i].GetName())
		}
		if !approx(sr.GetWeight(), wantWeights[i]) {
			t.Errorf("scenario %d weight = %v, want %v", i, sr.GetWeight(), wantWeights[i])
		}
		if !approx(sr.GetUnitMetrics().GetDps().GetAvg(), wantDps[i]) {
			t.Errorf("scenario %d dps = %v, want %v", i, sr.GetUnitMetrics().GetDps().GetAvg(), wantDps[i])
		}
		combined += wantWeights[i] * wantDps[i]
	}
	if !approx(base.GetUnitMetrics().GetDps().GetAvg(), combined) {
		t.Errorf("combined dps = %v, want weighted average %v", base.GetUnitMetrics().GetDps().GetAvg(), combined)
	}
	if base.GetUnitMetrics().GetDps().GetMax() != 1070 || base.GetUnitMetrics().GetDps().GetMin() != 970 {
		t.Errorf("combined min/max = %v/%v, want 970/1070", base.GetUnitMetrics().GetDps().GetMin(), base.GetUnitMetrics().GetDps().GetMax())
	}
}

func TestBulkScenariosWeightsDecideBestItem(t *testing.T) {
	items := []*proto.ItemSpec{{Id: itemStarshardEdge}, {Id: itemPillarOfFortitude}}
	short := &proto.Encounter{Duration: 25}
	long := &proto.Encounter{Duration: 120}

	for _, tc := range []struct {
		name               string
		shortW, longW      float64
		wantBest           int32
		wantBestCombinedDp float64
	}{
		// mostly short fights: 1000 + (3*300 + 1*50)/4
		{"mostly short fights", 3, 1, itemStarshardEdge, 1237.5},
		// mostly long fights: 1000 + (1*0 + 3*250)/4
		{"mostly long fights", 1, 3, itemPillarOfFortitude, 1187.5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := runScenarioBulk(t, scenarioBulkRequest(items, []*proto.BulkScenario{
				{Name: "Short", Weight: tc.shortW, Encounter: short},
				{Name: "Long", Weight: tc.longW, Encounter: long},
			}))
			if len(got.GetResults()) == 0 {
				t.Fatalf("no results")
			}
			best := got.GetResults()[0]
			if id := best.GetItemsAdded()[0].GetItem().GetId(); id != tc.wantBest {
				t.Fatalf("best item = %d, want %d", id, tc.wantBest)
			}
			if !approx(best.GetUnitMetrics().GetDps().GetAvg(), tc.wantBestCombinedDp) {
				t.Errorf("best combined dps = %v, want %v", best.GetUnitMetrics().GetDps().GetAvg(), tc.wantBestCombinedDp)
			}
			if len(best.GetScenarioResults()) != 2 {
				t.Errorf("best result has %d scenario results, want 2", len(best.GetScenarioResults()))
			}
		})
	}
}

func TestBulkWithoutScenariosUnchanged(t *testing.T) {
	got := runScenarioBulk(t, scenarioBulkRequest([]*proto.ItemSpec{{Id: itemPillarOfFortitude}}, nil))
	if n := len(got.GetEquippedGearResult().GetScenarioResults()); n != 0 {
		t.Fatalf("want no scenario results without scenarios, got %d", n)
	}
	// Base encounter is 180s against a demon: Pillar of Fortitude gives +250.
	if dps := got.GetResults()[0].GetUnitMetrics().GetDps().GetAvg(); !approx(dps, 1250) {
		t.Fatalf("dps = %v, want 1250", dps)
	}
}

func TestRequestForScenarioKeepsBaseTargets(t *testing.T) {
	base := scenarioBulkRequest(nil, nil).BaseSettings
	onlyDuration := requestForScenario(base, &proto.BulkScenario{Encounter: &proto.Encounter{Duration: 60}})
	if onlyDuration.Encounter.Duration != 60 || len(onlyDuration.Encounter.Targets) != 1 ||
		onlyDuration.Encounter.Targets[0].Name != "Base target" {
		t.Fatalf("scenario without targets should keep the base targets: %v", onlyDuration.Encounter)
	}
	own := requestForScenario(base, &proto.BulkScenario{Encounter: &proto.Encounter{Duration: 20,
		Targets: []*proto.Target{{Name: "A"}, {Name: "B"}}}})
	if len(own.Encounter.Targets) != 2 {
		t.Fatalf("scenario targets should replace the base ones: %v", own.Encounter)
	}
	if base.Encounter.Duration != 180 || len(base.Encounter.Targets) != 1 {
		t.Fatalf("base request was modified: %v", base.Encounter)
	}
	none := requestForScenario(base, &proto.BulkScenario{Name: "no encounter"})
	if none.Encounter.Duration != 180 {
		t.Fatalf("scenario without an encounter should keep the base encounter")
	}
}

func TestNormalizedScenarioWeights(t *testing.T) {
	got := normalizedScenarioWeights([]*proto.BulkScenario{{Weight: 2}, {Weight: -1}, {Weight: math.NaN()}, {Weight: 0}})
	want := []float64{0.4, 0.2, 0.2, 0.2}
	for i := range want {
		if !approx(got[i], want[i]) {
			t.Fatalf("weights = %v, want %v", got, want)
		}
	}
}

func TestBulkScenariosTooMany(t *testing.T) {
	scenarios := make([]*proto.BulkScenario, maxBulkScenarios+1)
	for i := range scenarios {
		scenarios[i] = &proto.BulkScenario{Encounter: &proto.Encounter{Duration: 60}}
	}
	addToDatabase(tinyItemDatabase)
	bulk := &bulkSimRunner{SingleRaidSimRunner: fakeScenarioRunSim, Request: scenarioBulkRequest(nil, scenarios)}
	got := bulk.Run(simsignals.CreateSignals(), nil)
	if got.Error == nil || !strings.Contains(got.Error.Message, "too many scenarios") {
		t.Fatalf("want a 'too many scenarios' error, got %v", got.Error)
	}
}
