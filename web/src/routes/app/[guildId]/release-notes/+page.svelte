<script lang="ts">
	import { Button, Card, Checkbox, P } from 'flowbite-svelte';
	import { untrack } from 'svelte';
	import { sendJSON } from '#lib/api';
	import ChannelSelect from '#lib/ChannelSelect.svelte';
	import CreateChannel from '#lib/CreateChannel.svelte';
	import CreateRole from '#lib/CreateRole.svelte';
	import Field from '#lib/Field.svelte';
	import Notice from '#lib/Notice.svelte';
	import PageIntro from '#lib/PageIntro.svelte';
	import RoleSelect from '#lib/RoleSelect.svelte';
	import type { Bundle, ReleaseNoteConfig } from '#lib/types';

	let { data }: { data: { bundle: Bundle } } = $props();

	let cfg = $state<ReleaseNoteConfig>(untrack(() => ({ ...data.bundle.releaseNotes })));
	let notice = $state('');
	let busy = $state(false);

	async function save() {
		busy = true;
		notice = '';
		try {
			cfg = await sendJSON<ReleaseNoteConfig>(
				`/api/guilds/${data.bundle.guild.id}/release-notes`,
				'PUT',
				$state.snapshot(cfg)
			);
			notice =
				cfg.enabled && !cfg.channelId
					? 'Saved. Choose a channel to start getting release notes.'
					: 'Saved. Release notes updated.';
		} catch (err) {
			notice = err instanceof Error ? err.message : 'Could not save.';
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Release Notes · SquirrelBot</title></svelte:head>
<PageIntro kicker="Community" title="Release Notes">
	<P>When a new version of SquirrelBot comes out, the bot posts what changed in the channel you choose and pings a role. Notes usually arrive within a few minutes of the release.</P>
</PageIntro>
<Card size="xl" class="flex-col p-5">
	<form class="grid gap-4" onsubmit={(event) => { event.preventDefault(); save(); }}>
		<Checkbox bind:checked={cfg.enabled}>Release notes on</Checkbox>
		{#if !cfg.enabled}<P>Turn this on to post release notes, starting with the next release.</P>{/if}
		<Field label="Release notes channel" hint="Where SquirrelBot posts the notes for each release.">
			<ChannelSelect channels={data.bundle.channels} bind:value={cfg.channelId} />
		</Field>
		<CreateChannel
			guildId={data.bundle.guild.id}
			purpose="release-notes"
			after="Save the channel to use it."
			oncreated={(channel) => { cfg.channelId = channel.id; }}
		/>
		<Field label="Role to ping" hint="Pinged once for each release. Choose None to post without a ping.">
			<RoleSelect roles={data.bundle.roles} bind:value={cfg.roleId} />
		</Field>
		<CreateRole guildId={data.bundle.guild.id} defaultName="Release Notes" oncreated={(role) => { cfg.roleId = role.id; }} />
		<div class="flex flex-wrap items-center gap-3">
			<Button type="submit" disabled={busy}>Save Release Notes</Button>
			<Notice text={notice} />
		</div>
	</form>
</Card>
