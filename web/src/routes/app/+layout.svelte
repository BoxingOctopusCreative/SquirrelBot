<script lang="ts">
	import { page } from '$app/state';
	import { Button, Footer, Navbar, NavBrand, Avatar } from 'flowbite-svelte';
	import type { Snippet } from 'svelte';
	import MobileMenu from '#lib/MobileMenu.svelte';
	import { serverSections } from '#lib/sections';
	import ServerPicker from '#lib/ServerPicker.svelte';
	import SiteCredits from '#lib/SiteCredits.svelte';
	import ThemeToggle from '#lib/ThemeToggle.svelte';
	import type { GuildSummary, Me } from '#lib/types';

	let { data, children }: { data: { me: Me; guilds: GuildSummary[] }; children: Snippet } = $props();

	let overviewHref = $derived.by(() => {
		const id = page.params.guildId || data.guilds[0]?.id;
		return id ? `/app/${id}` : '/app';
	});

	let path = $derived(page.url.pathname.replace(/\/$/, ''));

	async function logout() {
		await fetch('/auth/logout', { method: 'POST', credentials: 'same-origin' });
		location.href = '/';
	}
</script>

<div class="flex min-h-dvh flex-col lg:h-dvh lg:overflow-hidden">
	<div class="sticky top-0 z-30 shrink-0 lg:static">
		<Navbar fluid class="dark border-b border-gray-200 bg-white max-lg:py-1.5 dark:border-gray-700 dark:bg-gray-800">
			<NavBrand href={overviewHref} class="shrink-0">
				<picture>
					<source media="(max-width: 639px)" srcset="/favicon.svg" />
					<img src="/squirrelbot_brandkit_wide.svg" alt="SquirrelBot" class="h-11 w-auto lg:-my-2.5 lg:h-[calc(3.75rem+2px)]" />
				</picture>
			</NavBrand>
			<div class="flex min-w-0 items-center gap-2">
				<Button href="/app/agents" color="alternative" class="max-lg:hidden" aria-current={path === '/app/agents' ? 'page' : undefined}>AI Agents</Button>
				{#if data.me.avatarUrl}<Avatar src={data.me.avatarUrl} alt="" size="sm" class="max-lg:hidden" />{/if}
				<span class="text-sm text-gray-600 max-lg:hidden dark:text-gray-300">{data.me.username}</span>
				<div class="max-lg:hidden"><ThemeToggle /></div>
				<ServerPicker guilds={data.guilds} guildId={page.params.guildId ?? ''} />
				<Button color="alternative" type="button" class="max-lg:hidden" onclick={logout}>Sign Out</Button>
				<MobileMenu class="lg:hidden">
					{#if page.params.guildId}
						<nav class="grid gap-4" aria-label="Server sections">
							{#each serverSections as group (group.title)}
								<div>
									<p class="menu-title">{group.title}</p>
									<div class="menu-links">
										{#each group.items as [suffix, label] (suffix)}
											{@const href = `/app/${page.params.guildId}${suffix}`}
											<a {href} aria-current={path === href ? 'page' : undefined}>{label}</a>
										{/each}
									</div>
								</div>
							{/each}
						</nav>
					{/if}
					<div>
						<p class="menu-title">Account</p>
						<div class="menu-links">
							<a href="/app/agents" aria-current={path === '/app/agents' ? 'page' : undefined}>AI Agents</a>
						</div>
					</div>
					<div class="menu-row">
						<span class="flex min-w-0 items-center gap-2">
							{#if data.me.avatarUrl}<Avatar src={data.me.avatarUrl} alt="" size="sm" />{/if}
							<span class="truncate">{data.me.username}</span>
						</span>
						<span class="flex shrink-0 gap-2">
							<ThemeToggle />
							<Button color="alternative" type="button" onclick={logout}>Sign Out</Button>
						</span>
					</div>
					<SiteCredits version={data.me.version} />
				</MobileMenu>
			</div>
		</Navbar>
	</div>
	<div class="flex-1 lg:min-h-0 lg:overflow-y-auto">
		{@render children()}
	</div>
	<Footer class="dark shrink-0 max-lg:hidden! items-center rounded-none border-t border-gray-200 bg-transparent px-4 py-2.5 shadow-none md:px-4 md:py-2.5 dark:border-gray-700">
		<SiteCredits version={data.me.version} class="app-bar w-full" />
	</Footer>
</div>
