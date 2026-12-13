<script lang="ts">
	import { onMount } from 'svelte';
	import Legal from '#lib/Legal.svelte';
	import HelpCode from '#lib/HelpCode.svelte';
	import { helpHeadings, helpIds, helpIntro, helpSets } from '#lib/help';

	let current = $state(helpSets[0].id);

	function mark() {
		const headings = document.querySelectorAll<HTMLElement>('.help-layout h2, .help-layout h3, .help-layout h4');
		if (headings.length === 0) return;
		let next = headings[0].id;
		for (const heading of headings) {
			if (heading.getBoundingClientRect().top <= 32) next = heading.id;
		}
		current = next;
	}

	onMount(() => {
		const id = window.location.hash.replace(/^#/, '');
		if (id && helpIds.has(id)) {
			const heading = document.getElementById(id);
			if (heading instanceof HTMLElement) {
				heading.scrollIntoView();
				heading.focus();
			}
		}
		mark();
	});
</script>

<svelte:window onscroll={mark} />

<Legal title="Help" intro={helpIntro}>
	<div class="help-layout">
		<div class="help-toc-col">
			<nav class="help-toc" aria-label="Table of contents">
				<ol>
					{#each helpSets as set (set.id)}
						<li>
							<a href="#{set.id}" aria-current={current === set.id ? 'true' : undefined}>{set.title}</a>
							<ol>
								{#each set.functions as item (item.id)}
									<li>
										<a href="#{item.id}" aria-current={current === item.id ? 'true' : undefined}>{item.title}</a>
										{#if helpHeadings(item.body).length > 0}
											<ol>
												{#each helpHeadings(item.body) as heading (heading.id)}
													<li>
														<a href="#{heading.id}" aria-current={current === heading.id ? 'true' : undefined}>{heading.title}</a>
													</li>
												{/each}
											</ol>
										{/if}
									</li>
								{/each}
							</ol>
						</li>
					{/each}
				</ol>
			</nav>
		</div>
		<div class="help-sections">
			{#each helpSets as set (set.id)}
				<section>
					<h2 id={set.id} tabindex="-1">{set.title}</h2>
					{#each set.functions as item (item.id)}
						<section class="help-function">
							<h3 id={item.id} tabindex="-1">{item.title}</h3>
							{#each item.body as piece, index (index)}
								{#if typeof piece === 'string'}
									<p>{piece}</p>
								{:else if 'heading' in piece}
									<h4 id={piece.id} tabindex="-1">{piece.heading}</h4>
								{:else if 'code' in piece}
									<HelpCode source={piece.code} lang={piece.lang} />
								{:else if 'items' in piece}
									<ul>
										{#each piece.items as line, lineIndex (lineIndex)}
											<li>{line}</li>
										{/each}
									</ul>
								{:else}
									<figure class="help-shot">
										<img src={piece.src} alt={piece.alt} />
									</figure>
								{/if}
							{/each}
						</section>
					{/each}
				</section>
			{/each}
		</div>
	</div>
</Legal>
