<script lang="ts">
	import { P } from 'flowbite-svelte';
	import { sendJSON, when } from '#lib/api';

	let { guildId, cron }: { guildId: string; cron: string } = $props();

	let upcoming = $state<string[]>([]);
	let problem = $state('');

	$effect(() => {
		const expr = cron.trim();
		upcoming = [];
		problem = '';
		if (!expr) return;
		let stale = false;
		const timer = setTimeout(async () => {
			try {
				const result = await sendJSON<{ upcoming: string[] }>(
					`/api/guilds/${guildId}/purges/preview?cron=${encodeURIComponent(expr)}`,
					'GET'
				);
				if (!stale) upcoming = result.upcoming;
			} catch (err) {
				if (!stale) problem = err instanceof Error ? err.message : 'That cron schedule is not valid.';
			}
		}, 300);
		return () => {
			stale = true;
			clearTimeout(timer);
		};
	});
</script>

{#if upcoming.length > 0}
	<P>First wipes after you save, in your local time: {upcoming.map((at) => when(at)).join(', ')}.</P>
{:else if problem}
	<P>{problem}</P>
{/if}
