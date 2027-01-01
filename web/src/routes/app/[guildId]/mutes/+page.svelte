<script lang="ts">
	import { Button, Card, Checkbox, P } from 'flowbite-svelte';
	import { untrack } from 'svelte';
	import { sendJSON } from '#lib/api';
	import CreateRole from '#lib/CreateRole.svelte';
	import Field from '#lib/Field.svelte';
	import Notice from '#lib/Notice.svelte';
	import PageIntro from '#lib/PageIntro.svelte';
	import RoleSelect from '#lib/RoleSelect.svelte';
	import type { Bundle, MuteConfig } from '#lib/types';

	let { data }: { data: { bundle: Bundle } } = $props();

	let cfg = $state<MuteConfig>(untrack(() => ({ ...data.bundle.mutes })));
	let notice = $state('');
	let busy = $state(false);

	async function save() {
		busy = true;
		notice = '';
		try {
			cfg = await sendJSON<MuteConfig>(
				`/api/guilds/${data.bundle.guild.id}/mutes`,
				'PUT',
				$state.snapshot(cfg)
			);
			notice =
				cfg.enabled && !cfg.roleId
					? 'Saved. Choose a Muted role to mute someone across the server.'
					: 'Saved. Mutes updated.';
		} catch (err) {
			notice = err instanceof Error ? err.message : 'Could not save.';
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Mutes · SquirrelBot</title></svelte:head>
<PageIntro kicker="Moderation" title="Mutes">
	<P>Moderators use <code>/mute</code> to stop members from posting, using threads, or reacting, across the server or in one channel. Add a duration to end it on its own, or use <code>/unmute</code>.</P>
</PageIntro>
<Card size="xl" class="flex-col p-5">
	<form class="grid gap-4" onsubmit={(event) => { event.preventDefault(); save(); }}>
		<Checkbox bind:checked={cfg.enabled}>Mutes on</Checkbox>
		{#if !cfg.enabled}<P>Turn this on to use /mute. Members who are already muted stay muted until their time is up or someone runs /unmute.</P>{/if}
		<Field label="Muted role" hint="The bot gives this role to members muted across the server, and turns off talking for it in every channel. It has to be below the bot's role. Use a role made just for this.">
			<RoleSelect roles={data.bundle.roles} bind:value={cfg.roleId} />
		</Field>
		<CreateRole guildId={data.bundle.guild.id} defaultName="Muted" oncreated={(role) => { cfg.roleId = role.id; }} />
		<P>Muting someone in a single channel doesn't use the role. Administrators can't be muted, because Discord lets them talk everywhere.</P>
		<div class="flex flex-wrap items-center gap-3">
			<Button type="submit" disabled={busy}>Save Mutes</Button>
			<Notice text={notice} />
		</div>
	</form>
</Card>
