<script lang="ts">
	let { text }: { text: string } = $props();
	// Odd pieces sat between backticks.
	let pieces = $derived(text.split('`'));
</script>

{#each pieces as piece, index (index)}{#if index % 2 === 1}<code>{piece}</code>{:else}{piece}{/if}{/each}
