<script lang="ts">
	import { Button, Card, Checkbox, P } from 'flowbite-svelte';
	import { untrack } from 'svelte';
	import { sendJSON } from '#lib/api';
	import ChannelSelect from '#lib/ChannelSelect.svelte';
	import CreateChannel from '#lib/CreateChannel.svelte';
	import Field from '#lib/Field.svelte';
	import IdMultiSelect from '#lib/IdMultiSelect.svelte';
	import Notice from '#lib/Notice.svelte';
	import PageIntro from '#lib/PageIntro.svelte';
	import type { Bundle, ChannelLockConfig } from '#lib/types';

	let { data }: { data: { bundle: Bundle } } = $props();

	let cfg = $state<ChannelLockConfig>(untrack(() => ({ ...data.bundle.channelLocks })));
	let notice = $state('');
	let busy = $state(false);

	const roleOptions = $derived(data.bundle.roles.map((role) => ({ value: role.id, name: role.name })));

	async function save() {
		busy = true;
		notice = '';
		try {
			cfg = await sendJSON<ChannelLockConfig>(
				`/api/guilds/${data.bundle.guild.id}/channel-locks`,
				'PUT',
				$state.snapshot(cfg)
			);
			notice =
				cfg.enabled && !cfg.archiveCategoryId
					? 'Saved. Choose an archive category to use /archive.'
					: 'Saved. Channel locks updated.';
		} catch (err) {
			notice = err instanceof Error ? err.message : 'Could not save.';
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Channel Locks · SquirrelBot</title></svelte:head>
<PageIntro kicker="Moderation" title="Channel Locks">
	<P>Moderators close a channel with <code>/lock</code>, or hide it away with <code>/archive</code>. <code>/unlock</code> and <code>/unarchive</code> put everything back the way it was.</P>
</PageIntro>
<Card size="xl" class="flex-col p-5">
	<form class="grid gap-4" onsubmit={(event) => { event.preventDefault(); save(); }}>
		<Checkbox bind:checked={cfg.enabled}>Channel locks on</Checkbox>
		{#if !cfg.enabled}<P>Turn this on to use /lock and /archive. Channels that are already closed can still be opened.</P>{/if}
		<Field label="Allowed roles" hint="These roles can still post, use threads, and react in a locked channel, and can see archived ones. Pick up to 25. Add the mod role so moderators can bring archived channels back.">
			<IdMultiSelect options={roleOptions} bind:value={cfg.allowedRoleIds} />
		</Field>
		{#if cfg.allowedRoleIds.length === 0}<P>With no roles picked, only administrators can talk in a locked channel or see an archived one.</P>{/if}
		<Field label="Archive category" hint="/archive moves channels here. A category holds 50 channels.">
			<ChannelSelect channels={data.bundle.categories} prefix="" bind:value={cfg.archiveCategoryId} />
		</Field>
		<CreateChannel
			guildId={data.bundle.guild.id}
			purpose="archive-category"
			kind="category"
			after="Save channel locks to use it."
			oncreated={(channel) => { cfg.archiveCategoryId = channel.id; }}
		/>
		<P>Administrators can always see and post in every channel. Changes here reach a closed channel the next time someone runs /lock or /archive in it.</P>
		<div class="flex flex-wrap items-center gap-3">
			<Button type="submit" disabled={busy}>Save Channel Locks</Button>
			<Notice text={notice} />
		</div>
	</form>
</Card>
