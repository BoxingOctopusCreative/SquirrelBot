<script lang="ts">
	import type { Snippet } from 'svelte';
	import { page } from '$app/state';
	import ThemeToggle from '#lib/ThemeToggle.svelte';

	let {
		title,
		intro,
		section,
		children
	}: { title: string; intro?: string | null; section?: string; children: Snippet } = $props();
	let path = $derived(page.url.pathname);
</script>

<svelte:head><title>{section ? `${title} - ${section}` : title} - SquirrelBot</title></svelte:head>

<div class="legal">
	<header class="topbar">
		<a class="brand" href="/"><img src="/squirrelbot_brandkit_wide.svg" alt="SquirrelBot" width="240" /></a>
		<nav class="legal-nav" aria-label="Site pages">
			<a href="/about" aria-current={path === '/about' ? 'page' : undefined}>About</a>
			<a href="/help" aria-current={path === '/help' ? 'page' : undefined}>Help</a>
			<a href="/developer-guide" aria-current={path === '/developer-guide' ? 'page' : path.startsWith('/developer-guide/') ? 'true' : undefined}>Developer Guide</a>
			<a href="/terms" aria-current={path === '/terms' ? 'page' : undefined}>Terms</a>
			<a href="/privacy" aria-current={path === '/privacy' ? 'page' : undefined}>Privacy</a>
		</nav>
		<ThemeToggle />
	</header>
	<main id="main" class="main legal-body" tabindex="-1">
		<p class="kicker">{section ?? 'SquirrelBot'}</p>
		<h1>{title}</h1>
		{#if intro}
			<p class="sub">{intro}</p>
		{:else if intro !== null}
			<p class="sub">Effective December 13, 2026. Boxing Octopus publishes SquirrelBot. These pages cover the dashboard and bot at this site.</p>
		{/if}
		{@render children()}
	</main>
	<footer class="legal-foot">
		<p>
			Questions: <a href="https://github.com/BoxingOctopusCreative/SquirrelBot">github.com/BoxingOctopusCreative/SquirrelBot</a>
		</p>
	</footer>
</div>
