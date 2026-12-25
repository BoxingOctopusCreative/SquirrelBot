<script lang="ts">
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import type { GuildSummary } from '#lib/types';

	let { guilds, guildId = '' }: { guilds: GuildSummary[]; guildId?: string } = $props();

	let open = $state(false);
	let root = $state<HTMLDivElement | undefined>(undefined);

	function trackRoot(node: HTMLDivElement) {
		root = node;
		return () => {
			root = undefined;
		};
	}

	let current = $derived(guilds.find((guild) => guild.id === guildId));
	let label = $derived(current ? `Server Picker, ${current.name}` : 'Server Picker');

	function close() {
		open = false;
	}

	function toggle() {
		open = !open;
	}

	function onWindowClick(event: MouseEvent) {
		if (!open) return;
		const target = event.target;
		if (target instanceof Node && root?.contains(target)) return;
		open = false;
	}

	function onWindowKeydown(event: KeyboardEvent) {
		if (event.key === 'Escape' && open) {
			open = false;
		}
	}
</script>

<svelte:window onclick={onWindowClick} onkeydown={onWindowKeydown} />

<div class="picker" {@attach trackRoot}>
	<button
		type="button"
		class="trigger"
		aria-haspopup="menu"
		aria-expanded={open}
		aria-controls={open ? 'server-picker-menu' : undefined}
		aria-label={label}
		onclick={toggle}
	>
		{#if current}
			{#if current.iconUrl}
				<img src={current.iconUrl} alt="" />
			{:else}
				<span class="mark" aria-hidden="true"></span>
			{/if}
		{/if}
		<span class="name">{current?.name ?? 'Servers'}</span>
		<ChevronDown size={16} aria-hidden="true" />
	</button>
	{#if open}
		<div id="server-picker-menu" class="menu" role="menu" aria-label="Server Picker">
			{#if guilds.length > 0}
				<div class="servers">
					{#each guilds as guild (guild.id)}
						<a
							class={['item', { current: guild.id === guildId }]}
							role="menuitem"
							href={`/app/${guild.id}`}
							aria-current={guild.id === guildId ? 'page' : undefined}
							onclick={close}
						>
							{#if guild.iconUrl}
								<img src={guild.iconUrl} alt="" />
							{:else}
								<span class="mark" aria-hidden="true"></span>
							{/if}
							<span class="name">{guild.name}</span>
						</a>
					{/each}
				</div>
			{/if}
			<a class="add" role="menuitem" href="/auth/discord/invite" onclick={close}>Add a Server</a>
		</div>
	{/if}
</div>

<style>
	.picker {
		position: relative;
		min-width: 0;
	}
	.trigger {
		display: inline-flex;
		align-items: center;
		gap: 0.45rem;
		max-width: min(16rem, 100%);
		min-height: 2.75rem;
		padding: 0.35rem 0.8rem 0.35rem 0.45rem;
		border: 1px solid var(--color-line);
		border-radius: 999px;
		background: var(--color-canopy);
		color: var(--color-lichen);
		font-weight: 600;
		cursor: pointer;
	}
	.trigger[aria-expanded='true'] {
		border-color: var(--color-copper);
	}
	img,
	.mark {
		width: 1.6rem;
		height: 1.6rem;
		flex: none;
		border-radius: 999px;
		object-fit: cover;
	}
	.mark {
		background: var(--color-panel);
	}
	.name {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.menu {
		position: absolute;
		z-index: 40;
		top: calc(100% + 0.35rem);
		right: 0;
		display: grid;
		width: max(100%, 16rem);
		max-width: 20rem;
		overflow: hidden;
		border: 1px solid var(--color-line);
		border-radius: 0.7rem;
		background: var(--color-canopy);
		color: var(--color-lichen);
		box-shadow: var(--shadow-menu);
	}
	.servers {
		display: grid;
		max-height: 16rem;
		overflow-y: auto;
		padding: 0.35rem;
	}
	.item,
	.add {
		display: flex;
		align-items: center;
		gap: 0.55rem;
		min-height: 2.5rem;
		padding: 0.35rem 0.55rem;
		border-radius: 0.45rem;
		color: inherit;
		font-weight: 600;
		text-decoration: none;
	}
	.item:hover,
	.add:hover,
	.item:focus-visible,
	.add:focus-visible {
		background: color-mix(in srgb, var(--color-copper) 16%, transparent);
	}
	.item.current {
		background: color-mix(in srgb, var(--color-copper) 22%, transparent);
	}
	.add {
		border-top: 1px solid var(--color-line);
		border-radius: 0;
		padding: 0.7rem 0.9rem;
	}
	.servers:empty + .add,
	.menu > .add:first-child {
		border-top: 0;
	}
</style>
