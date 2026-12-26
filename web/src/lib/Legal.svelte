<script lang="ts">
	import type { Snippet } from 'svelte';
	import { page } from '$app/state';
	import MobileMenu from '#lib/MobileMenu.svelte';
	import ThemeToggle from '#lib/ThemeToggle.svelte';

	let {
		title,
		intro,
		section,
		children
	}: { title: string; intro?: string | null; section?: string; children: Snippet } = $props();
	let path = $derived(page.url.pathname);

	/** A guide's link is the current page on its first page, and marked on the pages inside it. */
	function inGuide(root: string): 'page' | 'true' | undefined {
		if (path === root) return 'page';
		return path.startsWith(`${root}/`) ? 'true' : undefined;
	}
</script>

<svelte:head><title>{section ? `${title} - ${section}` : title} - SquirrelBot</title></svelte:head>

{#snippet sitePages()}
	<a href="/about" aria-current={path === '/about' ? 'page' : undefined}>About</a>
	<a href="/help" aria-current={inGuide('/help')}>Help</a>
	<a href="/developer-guide" aria-current={inGuide('/developer-guide')}>Developer Guide</a>
	<a href="/terms" aria-current={path === '/terms' ? 'page' : undefined}>Terms</a>
	<a href="/privacy" aria-current={path === '/privacy' ? 'page' : undefined}>Privacy</a>
{/snippet}

<div class="legal">
	<header class="topbar">
		<a class="brand" href="/"><img src="/squirrelbot_brandkit_wide.svg" alt="SquirrelBot" width="240" /></a>
		<nav class="legal-nav max-md:hidden" aria-label="Site pages">
			{@render sitePages()}
		</nav>
		<div class="max-md:hidden"><ThemeToggle /></div>
		<MobileMenu class="md:hidden">
			<nav class="menu-links" aria-label="Site pages">
				{@render sitePages()}
			</nav>
			<div class="menu-row">
				<span>Theme</span>
				<ThemeToggle />
			</div>
		</MobileMenu>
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
