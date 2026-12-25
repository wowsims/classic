import { MobType } from '../../../proto/common';
import { TypedEvent } from '../../../typed_event';
import { MOB_TYPE_OPTIONS, parseKillTimes, parseTimesToKill, SCENARIO_PRESETS, ScenarioSpec } from './bulk_scenarios';

const MAX_SCENARIOS = 20;

// Edits the list of scenarios for a multi-scenario batch sim.
export default class BulkScenarioPicker {
	readonly changeEmitter = new TypedEvent<void>();
	private readonly listElem: HTMLElement;
	private readonly statusElem: HTMLElement;

	constructor(
		parent: HTMLElement,
		private readonly getSpecs: () => ScenarioSpec[],
		private readonly setSpecs: (specs: ScenarioSpec[]) => void,
	) {
		this.listElem = (<div className="bulk-scenario-list" />) as HTMLElement;
		this.statusElem = (<div className="bulk-scenario-status form-text" />) as HTMLElement;

		const presetButtons = SCENARIO_PRESETS.map(p => {
			const b = (<button className="btn btn-outline-primary btn-sm me-1 mb-1">+ {p.label}</button>) as HTMLButtonElement;
			b.addEventListener('click', () => this.add({ ...p.spec }));
			return b;
		});
		const customButton = (<button className="btn btn-outline-secondary btn-sm me-1 mb-1">+ Custom</button>) as HTMLButtonElement;
		customButton.addEventListener('click', () =>
			this.add({ name: 'Custom fight', duration: 120, variation: 10, targets: 1, mobType: MobType.MobTypeUnknown, weight: 1 }),
		);
		const clearButton = (<button className="btn btn-outline-danger btn-sm mb-1">Clear</button>) as HTMLButtonElement;
		clearButton.addEventListener('click', () => this.update([]));

		const importArea = (
			<textarea
				className="form-control bulk-scenario-import"
				rows={4}
				placeholder={'Paste kill times, one per line, e.g.\nRagnaros 2:45\nRagnaros 3:05\nTrash pack 0:25 x3\nLoatheb 1:50 undead'}
			/>
		) as HTMLTextAreaElement;
		const importButton = (<button className="btn btn-primary btn-sm mt-1">Add kill times</button>) as HTMLButtonElement;
		importButton.addEventListener('click', () => {
			const { scenarios, skipped } = parseKillTimes(importArea.value);
			if (scenarios.length) this.update([...this.getSpecs(), ...scenarios]);
			this.statusElem.textContent =
				`Added ${scenarios.length} fight${scenarios.length === 1 ? '' : 's'} (repeated names are merged and weighted by kill count).` +
				(skipped.length ? ` Skipped ${skipped.length} line${skipped.length === 1 ? '' : 's'} without a time.` : '');
			if (scenarios.length) importArea.value = '';
		});

		parent.appendChild(
			<div className="bulk-scenarios">
				<div className="bulk-items-text-line">
					<i>
						Sim your gear across several fights at once. Each scenario is simmed separately; results show the weighted average and the DPS in each
						fight. With no items added this just sims your current gear in every scenario.
					</i>
				</div>
				<div className="mb-2">
					{presetButtons}
					{customButton}
					{clearButton}
				</div>
				{this.listElem}
				<label className="form-label mt-2">Import kill times (for BiS by your raid's fights)</label>
				{importArea}
				{importButton}
				{this.statusElem}
			</div>,
		);
		this.render();
	}

	private add(spec: ScenarioSpec) {
		this.update([...this.getSpecs(), spec]);
	}

	private update(specs: ScenarioSpec[]) {
		if (specs.length > MAX_SCENARIOS) {
			this.statusElem.textContent = `Up to ${MAX_SCENARIOS} scenarios; kept the first ${MAX_SCENARIOS}.`;
			specs = specs.slice(0, MAX_SCENARIOS);
		}
		this.setSpecs(specs);
		this.render();
		this.changeEmitter.emit(TypedEvent.nextEventID());
	}

	private numberInput(value: number, min: number, step: number, title: string, onChange: (v: number) => void): HTMLInputElement {
		const input = (
			<input type="number" className="form-control form-control-sm" min={String(min)} step={String(step)} title={title} />
		) as HTMLInputElement;
		input.value = String(value);
		input.addEventListener('change', () => {
			const v = Number(input.value);
			if (Number.isFinite(v) && v >= min) onChange(v);
			else input.value = String(value);
		});
		return input;
	}

	render() {
		const specs = this.getSpecs();
		const total = specs.reduce((a, s) => a + (s.weight > 0 ? s.weight : 1), 0);
		if (!specs.length) {
			this.listElem.replaceChildren(<div className="form-text">No scenarios: the batch sim uses the Encounter settings as usual.</div>);
			return;
		}
		const rows = specs.map((spec, i) => {
			const set = (patch: Partial<ScenarioSpec>) => {
				const next = specs.slice();
				next[i] = { ...spec, ...patch };
				this.update(next);
			};
			const name = (<input type="text" className="form-control form-control-sm" title="Name" />) as HTMLInputElement;
			name.value = spec.name;
			name.addEventListener('change', () => set({ name: name.value || spec.name }));

			const mob = (<select className="form-select form-select-sm" title="Mob type" />) as HTMLSelectElement;
			for (const o of MOB_TYPE_OPTIONS) {
				const opt = (<option value={String(o.value)}>{o.label}</option>) as HTMLOptionElement;
				if (o.value === spec.mobType) opt.selected = true;
				mob.appendChild(opt);
			}
			mob.addEventListener('change', () => set({ mobType: Number(mob.value) as MobType }));

			const ttk = (
				<input
					type="text"
					className="form-control form-control-sm"
					placeholder="all live"
					title="Seconds until each target dies, e.g. 10,15,20,25 (blank: all live the whole fight)"
				/>
			) as HTMLInputElement;
			ttk.value = (spec.timesToKill ?? []).join(',');
			ttk.addEventListener('change', () => set({ timesToKill: parseTimesToKill(ttk.value) }));

			const remove = (
				<button className="btn btn-link link-danger btn-sm" title="Remove">
					x
				</button>
			) as HTMLButtonElement;
			remove.addEventListener('click', () => this.update(specs.filter((_, j) => j !== i)));

			const share = total > 0 ? Math.round(((spec.weight > 0 ? spec.weight : 1) / total) * 100) : 0;
			return (
				<tr>
					<td>{name}</td>
					<td>{this.numberInput(spec.duration, 1, 1, 'Fight length (seconds)', v => set({ duration: v }))}</td>
					<td>{this.numberInput(spec.variation, 0, 1, '+/- seconds', v => set({ variation: v }))}</td>
					<td>{this.numberInput(spec.targets, 1, 1, 'Number of targets', v => set({ targets: Math.round(v) }))}</td>
					<td>{mob}</td>
					<td>{ttk}</td>
					<td>{this.numberInput(spec.weight, 0, 1, 'Weight (e.g. kills per week)', v => set({ weight: v }))}</td>
					<td className="text-nowrap">{share}%</td>
					<td>{remove}</td>
				</tr>
			);
		});
		this.listElem.replaceChildren(
			<table className="table table-sm bulk-scenario-table">
				<thead>
					<tr>
						<th>Scenario</th>
						<th>Seconds</th>
						<th>+/-</th>
						<th>Targets</th>
						<th>Mob type</th>
						<th>Kill times</th>
						<th>Weight</th>
						<th>Share</th>
						<th />
					</tr>
				</thead>
				<tbody>{rows}</tbody>
			</table>,
		);
	}
}
