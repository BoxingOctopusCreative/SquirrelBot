<script lang="ts">
	import Menu from '@lucide/svelte/icons/menu';
	import X from '@lucide/svelte/icons/x';
	import type { Snippet } from 'svelte';
	import { beforeNavigate } from '$app/navigation';

	/** class says when the button shows, such as lg:hidden. The menu closes when the button goes away. */
	let { class: className = '', children }: { class?: string; children: Snippet } = $props();

	let open = $state(false);
	let trigger: HTMLButtonElement;
	let dialog: HTMLDialogElement;

	function show() {
		open = true;
		dialog.showModal();
	}

	function closeOnLink(event: MouseEvent) {
		if (event.target instanceof Element && event.target.closest('a')) dialog.close();
	}

	function closeWhenWide() {
		if (open && trigger.getClientRects().length === 0) dialog.close();
	}

	beforeNavigate(() => dialog.close());
</script>

<svelte:window onresize={closeWhenWide} />

<div class={className}>
	<button bind:this={trigger} type="button" class="icon" aria-label="Open Menu" aria-haspopup="dialog" onclick={show}>
		<Menu size={24} aria-hidden="true" />
	</button>
	<!-- Escape already closes a dialog, and every link inside is reachable by keyboard. -->
	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
	<dialog bind:this={dialog} aria-label="Menu" onclose={() => (open = false)} onclick={closeOnLink}>
		{#if open}
			<div class="head">
				<button type="button" class="icon" aria-label="Close Menu" onclick={() => dialog.close()}>
					<X size={24} aria-hidden="true" />
				</button>
			</div>
			<div class="body">
				{@render children()}
			</div>
		{/if}
	</dialog>
</div>

<style>
	.icon {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		width: 2.75rem;
		height: 2.75rem;
		padding: 0;
		border: 0;
		border-radius: 0.5rem;
		background: transparent;
		color: var(--color-lichen);
	}
	dialog {
		width: 100%;
		max-width: none;
		height: 100dvh;
		max-height: none;
		margin: 0;
		padding: 0 1rem 1.5rem;
		overflow-y: auto;
		overscroll-behavior: contain;
		border: 0;
		background: var(--color-night);
		color: var(--color-lichen);
	}
	.head {
		position: sticky;
		top: 0;
		z-index: 1;
		display: flex;
		justify-content: flex-end;
		padding: 0.5rem 0;
		background: var(--color-night);
	}
	.body {
		display: grid;
		gap: 1.25rem;
	}
	.body :global(.menu-title) {
		margin-bottom: 0.25rem;
		color: var(--color-mist);
		font-size: 0.8rem;
		font-weight: 600;
	}
	.body :global(.menu-links) {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(9rem, 1fr));
		gap: 0 0.5rem;
		margin-inline: -0.6rem;
	}
	.body :global(.menu-links a) {
		display: flex;
		align-items: center;
		min-height: 2.75rem;
		padding: 0.35rem 0.6rem;
		border-radius: 0.5rem;
		line-height: 1.2;
		text-decoration: none;
	}
	.body :global(.menu-links a[aria-current]) {
		background: var(--color-panel);
		font-weight: 600;
	}
	.body :global(.menu-row) {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem;
		padding-top: 1.25rem;
		border-top: 1px solid var(--color-line);
	}
</style>
