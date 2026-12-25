package core

import "time"

// Per-target time to kill (proto.Target.time_to_kill): targets can die at
// their own time, e.g. a plague ghoul pack or Noth's skeletons dying long
// before the boss. A dead target takes no more damage, can't be cast at,
// and anyone attacking it switches to the next living target.

// IsTargetDead reports whether an enemy target has reached its time to kill.
// Players, pets and targets without a time to kill are never dead.
func (sim *Simulation) IsTargetDead(unit *Unit) bool {
	if unit == nil || unit.Type != EnemyUnit || int(unit.Index) >= len(sim.Encounter.Targets) {
		return false
	}
	ttk := sim.Encounter.Targets[unit.Index].TimeToKill
	return ttk > 0 && sim.CurrentTime >= ttk
}

// IsTargetInExecute reports whether a target is below threshold percent
// health (20, 25 or 35). A target with a time to kill is in execute for the
// last threshold% of its own time to kill; any other target follows the
// fight-wide execute phase.
func (sim *Simulation) IsTargetInExecute(unit *Unit, threshold int32) bool {
	if unit != nil && unit.Type == EnemyUnit && int(unit.Index) < len(sim.Encounter.Targets) {
		if ttk := sim.Encounter.Targets[unit.Index].TimeToKill; ttk > 0 {
			start := time.Duration(float64(ttk) * (1 - float64(threshold)/100))
			return sim.CurrentTime >= start
		}
	}
	return sim.executePhase <= threshold
}

// nextLivingTarget returns the first living target after the given one
// (wrapping around), or nil if every target is dead.
func (sim *Simulation) nextLivingTarget(after *Unit) *Unit {
	n := len(sim.Encounter.TargetUnits)
	for i := 1; i <= n; i++ {
		u := sim.Encounter.TargetUnits[(int(after.Index)+i)%n]
		if !sim.IsTargetDead(u) {
			return u
		}
	}
	return nil
}

// onTargetDeath moves every player and pet that was attacking the dead
// target onto the next living one.
func (target *Target) onTargetDeath(sim *Simulation) {
	if sim.Log != nil {
		target.Log(sim, "Died (time to kill reached).")
	}
	next := sim.nextLivingTarget(&target.Unit)
	if next == nil {
		return
	}
	for _, unit := range sim.Raid.AllUnits {
		if unit.CurrentTarget == &target.Unit {
			unit.CurrentTarget = next
		}
	}
}

// scheduleDeath queues the target's death for this iteration.
func (target *Target) scheduleDeath(sim *Simulation) {
	if target.TimeToKill <= 0 {
		return
	}
	StartDelayedAction(sim, DelayedActionOptions{
		DoAt:     target.TimeToKill,
		OnAction: target.onTargetDeath,
	})
}

// applyTimesToKill sets each target's time to kill and, when every target
// has one, makes the fight last until the last of them dies.
func (encounter *Encounter) applyTimesToKill(seconds []float64) {
	longest := time.Duration(0)
	allHaveTimes := len(seconds) > 0
	for i, s := range seconds {
		if i >= len(encounter.Targets) {
			break
		}
		ttk := DurationFromSeconds(max(s, 0))
		encounter.Targets[i].TimeToKill = ttk
		if ttk <= 0 {
			allHaveTimes = false
		}
		longest = max(longest, ttk)
	}
	if allHaveTimes && encounter.EndFightAtHealth == 0 {
		encounter.Duration = longest
		encounter.DurationVariation = 0
	}
}
