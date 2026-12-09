<script lang="ts">
	import { refreshAll } from '$app/navigation';
	import { Button, Card, Checkbox, Heading, P } from 'flowbite-svelte';
	import { untrack } from 'svelte';
	import { sendJSON } from '#lib/api';
	import ChannelSelect from '#lib/ChannelSelect.svelte';
	import Field from '#lib/Field.svelte';
	import LiquidCode from '#lib/LiquidCode.svelte';
	import LiquidEditor from '#lib/LiquidEditor.svelte';
	import Notice from '#lib/Notice.svelte';
	import PageIntro from '#lib/PageIntro.svelte';
	import TextInput from '#lib/TextInput.svelte';
	import type { Bundle } from '#lib/types';

	type Introductions = {
		enabled: boolean;
		channelName: string;
		channelId: string;
		template: string;
		channelMissing: boolean;
	};

	let { data }: { data: { bundle: Bundle; introductions: Introductions } } = $props();
	const templateHint = 'Markdown formats the bio. Liquid fills in the field names and the answers.';
	const example = `### New User Intro: {{ username }}

**{{ "Name" | ask: "name" }}:** {{ name }}
**{{ "Age" | ask: "age" }}:** {{ age }}
**{{ "Gender" | ask: "gender" }}:** {{ gender }}
**{{ "Pronouns" | ask: "pronouns" }}:** {{ pronouns }}
**{{ "Sexuality" | ask: "sexuality" }}:** {{ sexuality }}
**{{ "Location" | ask: "location" }}:** {{ location }}
**{{ "Hobbies/Interests" | ask: "interests" | multiline }}:** {{ interests }}
**{{ "About Me" | ask: "about" | multiline }}:** {{ about }}
`;
	let settings = $state<Introductions>(untrack(() => ({
		...data.introductions,
		channelId: data.introductions.channelMissing ? '' : data.introductions.channelId
	})));
	let notice = $state('');
	let busy = $state(false);

	async function save() {
		busy = true;
		notice = '';
		try {
			settings = await sendJSON<Introductions>(`/api/guilds/${data.bundle.guild.id}/introductions`, 'PUT', {
				enabled: settings.enabled,
				channelName: settings.channelName,
				channelId: settings.channelId,
				template: settings.template
			});
			await refreshAll();
			notice = 'Saved. Introductions updated.';
		} catch (err) {
			notice = err instanceof Error ? err.message : 'Could not save.';
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Introductions · SquirrelBot</title></svelte:head>
<PageIntro kicker="Members" title="Introductions">
	<P>Members read this channel and use the button. The button stays the latest message.</P>
</PageIntro>
<Card size="xl" class="flex-col p-5">
	<form class="grid gap-4" onsubmit={(event) => { event.preventDefault(); save(); }}>
		<Checkbox bind:checked={settings.enabled}>Introductions on</Checkbox>
		{#if settings.channelMissing}<P>That channel is gone. Pick another channel or create a new one.</P>{/if}
		<Field
			label="Channel"
			hint="SquirrelBot posts the button in a channel you pick. It doesn't rename that channel or change its permissions."
		>
			<ChannelSelect channels={data.bundle.channels} bind:value={settings.channelId} emptyLabel="Create a new channel" />
		</Field>
		{#if !settings.channelId}
			<Field label="Channel name" hint="SquirrelBot creates this channel when you save, or renames the one it made before. Only the bot can post there. Leave this empty to use introductions.">
				<TextInput bind:value={settings.channelName} maxlength={100} placeholder="introductions" />
			</Field>
		{/if}
		<Field label="Template" hint={templateHint}>
			<LiquidEditor bind:value={settings.template} maxlength={4000} />
		</Field>
		<div class="flex flex-wrap items-center gap-3">
			<Button type="submit" disabled={busy}>Save Introductions</Button>
			<Notice text={notice} />
		</div>
	</form>
</Card>
<Card size="xl" class="mt-6 flex-col gap-3 p-5">
	<Heading tag="h2" class="font-display text-lg font-semibold">Example</Heading>
	<P>Markdown sets the formatting. Liquid fills in the words.</P>
	<ul class="list-disc space-y-1 ps-5 text-gray-600 dark:text-gray-300">
		<li><code class="font-mono"><LiquidCode source={'{{ "Name" | ask: "name" }}'} /></code> posts the field name and asks the member for that name.</li>
		<li><code class="font-mono"><LiquidCode source={'{{ name }}'} /></code> posts the member's answer.</li>
		<li>Add <code class="font-mono"><LiquidCode source="| multiline" /></code> to the ask when the answer can use more than one line.</li>
		<li><code class="font-mono"><LiquidCode source={'{{ username }}'} /></code> mentions the member and is not a question.</li>
	</ul>
	<pre class="liquid-sample" data-liquid="example"><LiquidCode source={example} /></pre>
</Card>

<style>
	.liquid-sample {
		margin: 0;
		overflow: auto;
		border: 1px solid var(--color-line);
		border-radius: 0.5rem;
		background: var(--color-night);
		color: var(--color-lichen);
		padding: 0.75rem 0.85rem;
		font-family: var(--font-mono);
		font-size: 0.875rem;
		line-height: 1.6;
		white-space: pre-wrap;
	}
</style>
