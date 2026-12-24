<script lang="ts">
	import { boxHeight, diagramWidth, type Diagram, type SequenceDiagram, type Step } from '#lib/diagram';

	let { diagram }: { diagram: Diagram } = $props();

	const id = $props.id();
	const actorWidth = 132;
	const firstStep = boxHeight + 34;
	const stepGap = 36;

	let height = $derived(
		diagram.kind === 'boxes' ? diagram.height : firstStep + diagram.steps.length * stepGap
	);

	function actorX(sequence: SequenceDiagram, index: number): number {
		const inset = actorWidth / 2 + 2;
		return inset + (index * (diagramWidth - 2 * inset)) / (sequence.actors.length - 1);
	}

	function stepPath(sequence: SequenceDiagram, step: Step, y: number): string {
		const from = actorX(sequence, step.from);
		if (step.from === step.to) return `M${from},${y - 9}h16v14h-14`;
		const to = actorX(sequence, step.to);
		return `M${from},${y}H${to + (to > from ? -2 : 2)}`;
	}
</script>

{#snippet box(x: number, y: number, w: number, h: number, title: string, note?: string, tone: string = 'core')}
	<rect class="box {tone}" {x} {y} width={w} height={h} rx="7" />
	<text class="title" x={x + w / 2} y={y + h / 2 + (note ? -4 : 5)}>{title}</text>
	{#if note}<text class="note" x={x + w / 2} y={y + h / 2 + 14}>{note}</text>{/if}
{/snippet}

<figure class="help-diagram">
	<div class="scroll">
		<svg viewBox="0 0 {diagramWidth} {height}" role="img" aria-label={diagram.alt}>
			<defs>
				<marker id="{id}-tip" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="8" markerHeight="8" orient="auto-start-reverse">
					<path class="tip" d="M0,0.5L8,4L0,7.5z" />
				</marker>
			</defs>
			{#if diagram.kind === 'boxes'}
				{#each diagram.groups ?? [] as group (group.title)}
					<rect class="group" x={group.x} y={group.y} width={group.w} height={group.h} rx="10" />
					<text class="group-title" x={group.x + 12} y={group.y + 18}>{group.title}</text>
				{/each}
				{#each diagram.arrows as arrow, index (index)}
					<polyline
						class={['line', arrow.dashed && 'dashed']}
						points={arrow.points.map((point) => point.join(',')).join(' ')}
						marker-start={arrow.both ? `url(#${id}-tip)` : undefined}
						marker-end="url(#{id}-tip)"
					/>
					{#if arrow.label && arrow.at}
						<text class="label" x={arrow.at[0]} y={arrow.at[1]}>{arrow.label}</text>
					{/if}
				{/each}
				{#each diagram.boxes as item (item.title)}
					{@render box(item.x, item.y, item.w, item.h ?? boxHeight, item.title, item.note, item.tone)}
				{/each}
			{:else}
				{#each diagram.actors as actor, index (actor.title)}
					{@const x = actorX(diagram, index)}
					<line class="life" x1={x} x2={x} y1={boxHeight} y2={height} />
					{@render box(x - actorWidth / 2, 1, actorWidth, boxHeight - 2, actor.title, actor.note)}
				{/each}
				{#each diagram.steps as step, index (index)}
					{@const y = firstStep + index * stepGap}
					{@const from = actorX(diagram, step.from)}
					<path class={['line', step.reply && 'dashed']} d={stepPath(diagram, step, y)} marker-end="url(#{id}-tip)" />
					{#if step.from === step.to}
						<text class="label alone" x={from + 24} y={y + 2}>{step.text}</text>
					{:else}
						<text class="label" x={(from + actorX(diagram, step.to)) / 2} y={y - 7}>{step.text}</text>
					{/if}
				{/each}
			{/if}
		</svg>
	</div>
	<figcaption>{diagram.caption}</figcaption>
</figure>

<style>
	.help-diagram { margin: 0.85rem 0; }
	.scroll {
		overflow-x: auto;
		padding: 0.9rem;
		background: var(--color-night);
		border: 1px solid var(--color-line);
		border-radius: 0.45rem;
	}
	/* Below this the labels are too small to read, so the diagram scrolls instead. */
	svg { display: block; width: 100%; min-width: 34rem; height: auto; }
	figcaption { margin-top: 0.45rem; font-size: 0.875rem; color: var(--color-mist); }
	text { font-family: var(--font-sans); text-anchor: middle; fill: var(--color-lichen); }
	.title { font-size: 14px; font-weight: 600; }
	.note { font-size: 11.5px; fill: var(--color-mist); }
	.label { font-size: 12px; fill: var(--color-mist); stroke: var(--color-night); stroke-width: 5px; paint-order: stroke; }
	.alone { text-anchor: start; }
	.group-title { font-size: 12px; font-weight: 600; text-anchor: start; fill: var(--color-copper); }
	.box { fill: var(--color-panel); stroke: var(--color-copper); stroke-width: 1.25; }
	.box.outside { fill: var(--color-canopy); stroke: var(--color-mist); stroke-dasharray: 4 3; }
	.box.store { stroke: var(--color-foxfire); }
	.group { fill: none; stroke: var(--color-line); stroke-width: 1.25; }
	.line { fill: none; stroke: var(--color-mist); stroke-width: 1.4; }
	.dashed { stroke-dasharray: 5 4; }
	.life { stroke: var(--color-line); stroke-width: 1.25; }
	.tip { fill: var(--color-mist); }
</style>
