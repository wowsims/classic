package core

import (
	"math"

	goproto "google.golang.org/protobuf/proto"

	"github.com/wowsims/classic/sim/core/proto"
)

// Multi-scenario bulk sims: every combo is simmed once per scenario (an
// encounter such as "undead boss, 60s" or "cleave, 20-30s") and ranked by
// the weighted average DPS across them.

// normalizedScenarioWeights returns the scenario weights scaled to add up
// to 1. Weights <= 0 count as 1.
func normalizedScenarioWeights(scenarios []*proto.BulkScenario) []float64 {
	weights := make([]float64, len(scenarios))
	total := 0.0
	for i, s := range scenarios {
		w := s.GetWeight()
		if w <= 0 || math.IsNaN(w) || math.IsInf(w, 0) {
			w = 1
		}
		weights[i] = w
		total += w
	}
	for i := range weights {
		weights[i] /= total
	}
	return weights
}

// requestForScenario returns a copy of the request using the scenario's
// encounter. A scenario without its own targets keeps the base targets, so
// "same boss, 60 seconds" only has to set the duration.
func requestForScenario(base *proto.RaidSimRequest, scenario *proto.BulkScenario) *proto.RaidSimRequest {
	req := goproto.Clone(base).(*proto.RaidSimRequest)
	enc := scenario.GetEncounter()
	if enc == nil {
		return req
	}
	newEnc := goproto.Clone(enc).(*proto.Encounter)
	if len(newEnc.Targets) == 0 && req.Encounter != nil {
		newEnc.Targets = req.Encounter.Targets
	}
	req.Encounter = newEnc
	return req
}

// strippedPlayerMetrics returns the player's metrics without the bulky
// per-action/aura/resource/pet breakdowns that bulk results don't use.
func strippedPlayerMetrics(result *proto.RaidSimResult) *proto.UnitMetrics {
	um := result.GetRaidMetrics().GetParties()[0].GetPlayers()[0]
	um.Actions = nil
	um.Auras = nil
	um.Resources = nil
	um.Pets = nil
	return um
}

// combineScenarioDps blends per-scenario DPS distributions into one: the
// weighted mean, the standard deviation of a weighted sum of independent
// results, and the overall min/max.
func combineScenarioDps(dists []*proto.DistributionMetrics, weights []float64) *proto.DistributionMetrics {
	combined := &proto.DistributionMetrics{Min: math.MaxFloat64}
	variance := 0.0
	for i, d := range dists {
		w := weights[i]
		combined.Avg += w * d.GetAvg()
		variance += w * w * d.GetStdev() * d.GetStdev()
		if d.GetMax() > combined.Max {
			combined.Max = d.GetMax()
			combined.MaxSeed = d.GetMaxSeed()
		}
		if d.GetMin() < combined.Min {
			combined.Min = d.GetMin()
			combined.MinSeed = d.GetMinSeed()
		}
	}
	if len(dists) == 0 {
		combined.Min = 0
	}
	combined.Stdev = math.Sqrt(variance)
	return combined
}

// combineScenarioResults turns one result per scenario into a single
// RaidSimResult whose raid and player DPS are the weighted averages (used
// for ranking), plus the per-scenario breakdown.
func combineScenarioResults(scenarios []*proto.BulkScenario, weights []float64, results []*proto.RaidSimResult) (*proto.RaidSimResult, []*proto.BulkScenarioResult) {
	breakdown := make([]*proto.BulkScenarioResult, len(results))
	raidDps := make([]*proto.DistributionMetrics, len(results))
	playerDps := make([]*proto.DistributionMetrics, len(results))
	for i, r := range results {
		raidDps[i] = r.GetRaidMetrics().GetDps()
		playerDps[i] = r.GetRaidMetrics().GetParties()[0].GetPlayers()[0].GetDps()
	}

	// The first scenario's result carries everything else (names, etc.).
	combined := goproto.Clone(results[0]).(*proto.RaidSimResult)
	combined.RaidMetrics.Dps = combineScenarioDps(raidDps, weights)
	combined.RaidMetrics.Parties[0].Players[0].Dps = combineScenarioDps(playerDps, weights)

	for i, r := range results {
		breakdown[i] = &proto.BulkScenarioResult{
			Name:        scenarios[i].GetName(),
			Weight:      weights[i],
			UnitMetrics: strippedPlayerMetrics(r),
		}
	}
	return combined, breakdown
}
