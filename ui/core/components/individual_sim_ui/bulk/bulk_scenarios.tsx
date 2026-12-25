import { BulkScenario } from '../../../proto/api';
import { Encounter as EncounterProto, MobType, Target as TargetProto } from '../../../proto/common';

// A scenario as the user edits it. It is turned into a full BulkScenario
// (with real targets) only when the batch sim starts, so it always uses the
// encounter's current target as the template.
export interface ScenarioSpec {
	name: string;
	// Fight length in seconds.
	duration: number;
	// +/- seconds.
	variation: number;
	// Number of targets (1 = single target).
	targets: number;
	// MobTypeUnknown keeps the current target's type.
	mobType: MobType;
	// Relative weight, e.g. how often this fight happens.
	weight: number;
	// Optional seconds until each target dies, by target number (0 or
	// missing = lives the whole fight), e.g. [10, 15, 20, 25] for a pack.
	timesToKill?: number[];
}

export const SCENARIO_PRESETS: Array<{ label: string; spec: ScenarioSpec }> = [
	{
		label: 'Undead boss, 60s',
		spec: { name: 'Undead boss, 60s', duration: 60, variation: 5, targets: 1, mobType: MobType.MobTypeUndead, weight: 1 },
	},
	{
		label: 'Cleave, 20-30s',
		spec: { name: 'Cleave, 20-30s (3 targets)', duration: 25, variation: 5, targets: 3, mobType: MobType.MobTypeUnknown, weight: 1 },
	},
	{
		label: 'Skull dies in 10s',
		spec: { name: 'Skull dies in 10s', duration: 10, variation: 2, targets: 1, mobType: MobType.MobTypeUnknown, weight: 1 },
	},
	{
		label: 'Long boss, 3 min',
		spec: { name: 'Long boss, 3 min', duration: 180, variation: 15, targets: 1, mobType: MobType.MobTypeUnknown, weight: 1 },
	},
	{
		label: 'Reck fight, 90s',
		spec: { name: 'Reck fight, 90s', duration: 90, variation: 5, targets: 1, mobType: MobType.MobTypeUnknown, weight: 1 },
	},
	{
		label: 'Plague ghoul pack (4)',
		spec: {
			name: 'Plague ghoul pack (dies 10/15/20/25s)',
			duration: 25,
			variation: 0,
			targets: 4,
			mobType: MobType.MobTypeUndead,
			weight: 1,
			timesToKill: [10, 15, 20, 25],
		},
	},
	{
		label: 'Noth + skeletons',
		spec: {
			name: 'Noth + 2 skeletons (die 12/18s)',
			duration: 120,
			variation: 10,
			targets: 3,
			mobType: MobType.MobTypeUndead,
			weight: 1,
			timesToKill: [0, 12, 18],
		},
	},
];

// "10, 15, 20" -> [10, 15, 20]; blank -> undefined.
export function parseTimesToKill(text: string): number[] | undefined {
	const values = text
		.split(/[\s,;\/]+/)
		.filter(Boolean)
		.map(Number)
		.filter(n => Number.isFinite(n) && n >= 0);
	return values.length ? values : undefined;
}

const MOB_TYPE_WORDS: Record<string, MobType> = {
	beast: MobType.MobTypeBeast,
	demon: MobType.MobTypeDemon,
	dragonkin: MobType.MobTypeDragonkin,
	dragon: MobType.MobTypeDragonkin,
	elemental: MobType.MobTypeElemental,
	giant: MobType.MobTypeGiant,
	humanoid: MobType.MobTypeHumanoid,
	mechanical: MobType.MobTypeMechanical,
	undead: MobType.MobTypeUndead,
};

export const MOB_TYPE_OPTIONS: Array<{ value: MobType; label: string }> = [
	{ value: MobType.MobTypeUnknown, label: 'Current target' },
	{ value: MobType.MobTypeBeast, label: 'Beast' },
	{ value: MobType.MobTypeDemon, label: 'Demon' },
	{ value: MobType.MobTypeDragonkin, label: 'Dragonkin' },
	{ value: MobType.MobTypeElemental, label: 'Elemental' },
	{ value: MobType.MobTypeGiant, label: 'Giant' },
	{ value: MobType.MobTypeHumanoid, label: 'Humanoid' },
	{ value: MobType.MobTypeMechanical, label: 'Mechanical' },
	{ value: MobType.MobTypeUndead, label: 'Undead' },
];

export interface KillTimeImport {
	scenarios: ScenarioSpec[];
	// Lines that had no recognizable time.
	skipped: string[];
}

// Parses one time: "2:45", "1:02:03", "165s", "165" -> seconds.
function parseTime(line: string): { seconds: number; index: number; length: number } | null {
	const clock = /(\d+):(\d{1,2})(?::(\d{1,2}))?/.exec(line);
	if (clock) {
		const parts = clock
			.slice(1)
			.filter(p => p !== undefined)
			.map(Number);
		const seconds = parts.length === 3 ? parts[0] * 3600 + parts[1] * 60 + parts[2] : parts[0] * 60 + parts[1];
		return { seconds, index: clock.index, length: clock[0].length };
	}
	const secs = /(\d+(?:\.\d+)?)\s*(?:s|sec|secs|seconds)\b/i.exec(line) || /(?:^|[\s,;])(\d+(?:\.\d+)?)\s*$/.exec(line);
	if (secs) {
		const start = secs.index + secs[0].indexOf(secs[1]);
		return { seconds: Number(secs[1]), index: start, length: secs[0].length - (start - secs.index) };
	}
	return null;
}

// Turns pasted kill times into scenarios, one per fight name. Accepts lines
// like "Ragnaros 2:45", "Ragnaros, 165s", "Trash pack 0:25 x3", or CSV
// exported from a log site ("Fight,Duration" headers are ignored).
// Repeated names are merged: the average time becomes the duration, half
// the spread becomes the variation, and the number of kills the weight.
export function parseKillTimes(text: string): KillTimeImport {
	const groups = new Map<string, { name: string; times: number[]; targets: number; mobType: MobType }>();
	const skipped: string[] = [];
	let unnamed = 0;

	for (const raw of text.split(/\r?\n/)) {
		const line = raw.trim();
		if (!line || line.startsWith('#')) continue;
		const time = parseTime(line);
		if (!time || time.seconds <= 0) {
			skipped.push(line);
			continue;
		}
		const before = line.slice(0, time.index);
		const after = line.slice(time.index + time.length);
		let name = before
			.replace(/["']/g, '')
			.replace(/[\s,;:\-|]+$/, '')
			.trim();
		if (!name) name = `Fight ${++unnamed}`;

		const countMatch = /\bx\s*(\d+)\b|\b(\d+)\s*targets?\b/i.exec(after) || /\bx\s*(\d+)\b|\b(\d+)\s*targets?\b/i.exec(before);
		const targets = countMatch ? Math.max(1, Math.min(10, Number(countMatch[1] ?? countMatch[2]))) : 1;
		const mobWord = Object.keys(MOB_TYPE_WORDS).find(w => new RegExp(`\\b${w}\\b`, 'i').test(line));
		const mobType = mobWord ? MOB_TYPE_WORDS[mobWord] : MobType.MobTypeUnknown;
		if (mobWord) name = name.replace(new RegExp(`\\b${mobWord}\\b`, 'i'), '').trim() || name;

		const key = name.toLowerCase();
		const group = groups.get(key) ?? { name, times: [], targets, mobType };
		group.times.push(time.seconds);
		group.targets = Math.max(group.targets, targets);
		if (mobType !== MobType.MobTypeUnknown) group.mobType = mobType;
		groups.set(key, group);
	}

	const scenarios: ScenarioSpec[] = [];
	for (const g of groups.values()) {
		const avg = g.times.reduce((a, b) => a + b, 0) / g.times.length;
		const spread = (Math.max(...g.times) - Math.min(...g.times)) / 2;
		scenarios.push({
			name: g.name,
			duration: Math.round(avg),
			variation: Math.round(spread),
			targets: g.targets,
			mobType: g.mobType,
			weight: g.times.length,
		});
	}
	return { scenarios, skipped };
}

// Builds the BulkScenarios sent to the sim. The encounter's first target is
// the template for every target; execute ranges come from the encounter.
export function buildBulkScenarios(specs: ScenarioSpec[], base: EncounterProto): BulkScenario[] {
	const template = base.targets[0] ?? TargetProto.create();
	return specs
		.filter(s => s.duration > 0)
		.map(s => {
			const targets: TargetProto[] = [];
			for (let i = 0; i < Math.max(1, Math.round(s.targets)); i++) {
				const t = TargetProto.clone(template);
				if (s.mobType !== MobType.MobTypeUnknown) t.mobType = s.mobType;
				t.timeToKill = s.timesToKill?.[i] ?? 0;
				if (i > 0) {
					t.name = `${template.name || 'Target'} ${i + 1}`;
					// Only the first target is tanked by the player's tank setup.
					t.tankIndex = -1;
				}
				targets.push(t);
			}
			return BulkScenario.create({
				name: s.name,
				weight: s.weight > 0 ? s.weight : 1,
				encounter: EncounterProto.create({
					duration: s.duration,
					durationVariation: Math.max(0, s.variation),
					executeProportion20: base.executeProportion20,
					executeProportion25: base.executeProportion25,
					executeProportion35: base.executeProportion35,
					useHealth: false,
					targets,
				}),
			});
		});
}

export function isValidSpec(s: unknown): s is ScenarioSpec {
	const v = s as ScenarioSpec;
	return !!v && typeof v.name === 'string' && typeof v.duration === 'number' && typeof v.weight === 'number';
}
