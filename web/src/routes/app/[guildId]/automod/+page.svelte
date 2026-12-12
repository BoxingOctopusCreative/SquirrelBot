<script lang="ts">
	import { Button, Card, Checkbox, P } from 'flowbite-svelte';
	import { untrack } from 'svelte';
	import { sendJSON } from '#lib/api';
	import ChoiceSelect from '#lib/ChoiceSelect.svelte';
	import Field from '#lib/Field.svelte';
	import IdMultiSelect from '#lib/IdMultiSelect.svelte';
	import Notice from '#lib/Notice.svelte';
	import NumberInput from '#lib/NumberInput.svelte';
	import PageIntro from '#lib/PageIntro.svelte';
	import TextArea from '#lib/TextArea.svelte';
	import type { Automod, Bundle } from '#lib/types';

	let { data }: { data: { bundle: Bundle } } = $props();
	let automod = $state<Automod>(untrack(() => ({
		...data.bundle.automod,
		badWords: [...data.bundle.automod.badWords],
		ignoredChannelIds: [...data.bundle.automod.ignoredChannelIds],
		ignoredRoleIds: [...data.bundle.automod.ignoredRoleIds],
		ignoredAiCategories: [...(data.bundle.automod.ignoredAiCategories ?? [])]
	})));
	let words = $state(untrack(() => data.bundle.automod.badWords.join('\n')));
	let notice = $state('');
	let busy = $state(false);

	const aiCategories = [
		{ value: 'Violent', name: 'Violent' },
		{ value: 'Non-violent Illegal Acts', name: 'Non-violent Illegal Acts' },
		{ value: 'Sexual Content or Sexual Acts', name: 'Sexual Content or Sexual Acts' },
		{ value: 'PII', name: 'PII' },
		{ value: 'Suicide & Self-Harm', name: 'Suicide & Self-Harm' },
		{ value: 'Unethical Acts', name: 'Unethical Acts' },
		{ value: 'Politically Sensitive Topics', name: 'Politically Sensitive Topics' },
		{ value: 'Copyright Violation', name: 'Copyright Violation' },
		{ value: 'Jailbreak', name: 'Jailbreak' }
	];

	const actions = [
		{ value: 'delete', name: 'Delete only' },
		{ value: 'warn', name: 'Delete and warn' },
		{ value: 'timeout', name: 'Delete and timeout' },
		{ value: 'kick', name: 'Delete and kick' }
	];

	async function saveAutomod() {
		busy = true;
		notice = '';
		try {
			await sendJSON(`/api/guilds/${data.bundle.guild.id}/automod`, 'PUT', {
				...automod,
				badWords: words.split('\n')
			});
			notice = 'Automod saved.';
		} catch (err) {
			notice = err instanceof Error ? err.message : 'Could not save.';
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Automod · SquirrelBot</title></svelte:head>
<PageIntro kicker="Filters" title="Automod">
	<P>Deletes invites, repeated messages, mention piles, walls of caps, and words you block. It can also ask a moderation model about the message. Staff with Manage Messages, and the mod or admin role, are skipped.</P>
</PageIntro>
<Card size="xl" class="flex-col p-5">
	<form class="grid gap-4" onsubmit={(event) => { event.preventDefault(); saveAutomod(); }}>
		<Checkbox bind:checked={automod.enabled}>Automod is on</Checkbox>
		<Checkbox bind:checked={automod.aiEnabled} disabled={!data.bundle.automodAi && !automod.aiEnabled}>Check messages with AI</Checkbox>
		<P>
			{#if data.bundle.automodAi}
				Automod has to be on. The bot sends the message text to the configured moderation model. An unsafe verdict uses the same action as the other checks. A controversial verdict, or a slow or failed check, leaves the message up.
			{:else}
				This bot is not configured for AI-augmented auto-moderation.
			{/if}
		</P>
		{#if data.bundle.automodAi || automod.aiEnabled}
			<Field label="Ignored AI categories" hint="An unsafe verdict stays up only when every category on it is selected. A verdict with no category is still removed.">
				<IdMultiSelect options={aiCategories} bind:value={automod.ignoredAiCategories} />
			</Field>
		{/if}
		<Checkbox bind:checked={automod.blockInvites}>Block Discord invites</Checkbox>
		<Checkbox bind:checked={automod.blockSpam}>Block repeated messages</Checkbox>
		<div class="grid gap-4 md:grid-cols-2">
			<Field label="Mention limit" hint="0 turns this check off."><NumberInput min={0} max={50} bind:value={automod.mentionLimit} /></Field>
			<Field label="Caps percent" hint="0 turns this check off."><NumberInput min={0} max={100} bind:value={automod.capsPercent} /></Field>
		</div>
		<Field label="Minimum letters before the caps check"><NumberInput min={0} max={200} bind:value={automod.capsMinLength} /></Field>
		<Field label="Blocked words" hint="One word per line. Whole words only."><TextArea bind:value={words} rows={6} /></Field>
		<Field label="After deleting">
			<ChoiceSelect options={actions} bind:value={automod.action} />
		</Field>
		<Field label="Timeout length, in seconds"><NumberInput min={60} max={2419200} bind:value={automod.timeoutSeconds} /></Field>
		<Field label="Ignored channels">
			<IdMultiSelect
				options={data.bundle.channels.map((channel) => ({ value: channel.id, name: `#${channel.name}` }))}
				bind:value={automod.ignoredChannelIds}
			/>
		</Field>
		<Field label="Ignored roles">
			<IdMultiSelect
				options={data.bundle.roles.map((role) => ({ value: role.id, name: role.name }))}
				bind:value={automod.ignoredRoleIds}
			/>
		</Field>
		<div class="flex flex-wrap items-center gap-3">
			<Button type="submit" disabled={busy}>Save Automod</Button>
			<Notice text={notice} />
		</div>
	</form>
</Card>
