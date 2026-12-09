<script lang="ts">
	import { Button, Card, Checkbox, P } from 'flowbite-svelte';
	import { refreshAll } from '$app/navigation';
	import { untrack } from 'svelte';
	import { sendJSON } from '#lib/api';
	import Notice from '#lib/Notice.svelte';
	import PageIntro from '#lib/PageIntro.svelte';
	import type { Bundle, ReactionSet } from '#lib/types';
	import { storedEmojiFace } from '#lib/emoji/catalog';
	import ReactionSetEditor from './ReactionSetEditor.svelte';

	let { data }: { data: { bundle: Bundle; sets: ReactionSet[] } } = $props();
	let reactionsOn = $state(untrack(() => data.bundle.guild.reactionsEnabled));
	let toggleNotice = $state('');
	let editing = $state<number | 'new' | null>(null);
	let flash = $state('');

	const editingSet = $derived(typeof editing === 'number' ? (data.sets.find((set) => set.id === editing) ?? null) : null);

	function channelName(id: string): string {
		const name = data.bundle.channels.find((channel) => channel.id === id)?.name;
		return name ? `#${name}` : 'No channel';
	}

	function roleName(id: string): string {
		return data.bundle.roles.find((role) => role.id === id)?.name ?? id;
	}

	function open(target: number | 'new') {
		flash = '';
		editing = target;
	}

	async function saveToggle() {
		toggleNotice = '';
		try {
			await sendJSON(`/api/guilds/${data.bundle.guild.id}/reaction-roles/enabled`, 'PUT', {
				enabled: reactionsOn
			});
			toggleNotice = 'Saved. Reaction roles updated.';
			await refreshAll();
		} catch (err) {
			toggleNotice = err instanceof Error ? err.message : 'Could not save.';
		}
	}
</script>

<svelte:head><title>Reaction Roles · SquirrelBot</title></svelte:head>
<PageIntro kicker="Roles" title="Reaction Roles">
	<P>
		A role set is one message with up to 20 reactions. Click a reaction to get the role. Remove the reaction to drop it.
		Add as many role sets as you need, each in any channel.
	</P>
</PageIntro>
<Card size="xl" class="mb-6 flex-col gap-4 p-5">
	<Checkbox bind:checked={reactionsOn}>Reaction roles on</Checkbox>
	{#if !reactionsOn}<P>Turn this on before a reaction gives or removes a role. Starboard reactions keep working.</P>{/if}
	<div class="flex flex-wrap items-center gap-3">
		<Button type="button" onclick={saveToggle}>Save</Button>
		<Notice text={toggleNotice} />
	</div>
</Card>

{#if editing !== null && (editing === 'new' || editingSet)}
	{#key editing}
		<ReactionSetEditor
			bundle={data.bundle}
			set={editingSet}
			{flash}
			onsaved={(id, message) => {
				flash = message;
				editing = id;
			}}
			onclose={() => {
				editing = null;
			}}
		/>
	{/key}
{/if}

<div class="mb-4 flex flex-wrap items-center gap-3">
	<Button type="button" onclick={() => open('new')}>New Role Set</Button>
</div>
<section class="grid gap-3">
	{#each data.sets as set (set.id)}
		<Card size="xl" class="flex-row items-center justify-between gap-3 p-4">
			<div class="grid gap-1">
				<strong>{channelName(set.channelId)} · {set.roles.length} of 20 reactions</strong>
				<span class="text-sm text-gray-600 dark:text-gray-300">
					{set.roles.length
						? set.roles.map((item) => `${storedEmojiFace(item.emoji, data.bundle.emojis ?? []).label} ${roleName(item.roleId)}`).join(', ')
						: 'No reactions yet.'}
				</span>
				{#if !set.messageId}<span class="text-sm">Not posted yet. Edit and save it to post the message.</span>{/if}
			</div>
			<Button color="alternative" size="sm" type="button" onclick={() => open(set.id)}>Edit</Button>
		</Card>
	{:else}
		<P class="text-sm">No role sets yet.</P>
	{/each}
</section>
