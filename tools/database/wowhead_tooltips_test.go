package database

import (
	"testing"

	"github.com/wowsims/classic/sim/core/proto"
)

func TestGetStatsSpellDamageAndHealingEquip(t *testing.T) {
	// Trimmed from the Wowhead tooltip for Atiesh, Greatstaff of the Guardian (priest, item 22631).
	item := WowheadItemResponse{
		ID:      22631,
		Tooltip: `<br><span class="q2">Equip: <a href="/classic/spell=28155/atiesh-priest-damage-healing" class="q2">Increases your spell damage by up to 120 and your healing by up to 300.</a></span><br>`,
	}

	stats := item.GetStats()
	if got := stats[proto.Stat_StatSpellPower]; got != 120 {
		t.Errorf("spell power = %v, want 120", got)
	}
	// Spell power already adds 120 to healing, so healing power holds the rest of the 300.
	if got := stats[proto.Stat_StatHealingPower]; got != 180 {
		t.Errorf("healing power = %v, want 180", got)
	}
}

func TestGetStatsSpellDamageAndHealingIgnoresUseEffects(t *testing.T) {
	// Trimmed from the Wowhead tooltip for Zandalarian Hero Charm (item 19950), an on-use trinket.
	item := WowheadItemResponse{
		ID:      19950,
		Tooltip: `<span class="q2">Use: <a href="/classic/spell=24658/unstable-power" class="q2">Increases your spell damage by up to 204 and your healing by up to 408.</a></span>`,
	}

	stats := item.GetStats()
	if got := stats[proto.Stat_StatSpellPower]; got != 0 {
		t.Errorf("spell power = %v, want 0", got)
	}
	if got := stats[proto.Stat_StatHealingPower]; got != 0 {
		t.Errorf("healing power = %v, want 0", got)
	}
}
