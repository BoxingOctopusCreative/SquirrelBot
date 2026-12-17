<script lang="ts">
	import { Button, Card, P } from 'flowbite-svelte';
	import { refreshAll } from '$app/navigation';
	import { tick } from 'svelte';
	import { sendJSON } from '#lib/api';
	import Field from '#lib/Field.svelte';
	import LuaCode from '#lib/LuaCode.svelte';
	import LuaEditor from '#lib/LuaEditor.svelte';
	import IdMultiSelect from '#lib/IdMultiSelect.svelte';
	import Notice from '#lib/Notice.svelte';
	import PageIntro from '#lib/PageIntro.svelte';
	import ScriptAssistant from './ScriptAssistant.svelte';
	import TextInput from '#lib/TextInput.svelte';
	import type { AssistantInfo, Bundle, CustomCommand } from '#lib/types';

	let { data }: { data: { bundle: Bundle; commands: CustomCommand[]; assistant: AssistantInfo } } = $props();
	let name = $state('');
	let response = $state('');
	let roleIds = $state<string[]>([]);
	let editing = $state(false);
	let notice = $state('');
	let assistant = $state<ReturnType<typeof ScriptAssistant> | undefined>(undefined);
	// The assistant leads the page; the editor starts closed unless there is no assistant.
	// svelte-ignore state_referenced_locally
	let editorOpen = $state(!data.assistant.enabled);
	let editorEl = $state<HTMLDivElement | undefined>(undefined);
	// baseline is what the form held when it was last loaded or saved, to flag unsaved changes.
	let baseline = $state(JSON.stringify({ name: '', response: '', roleIds: [] }));

	const prefix = $derived(data.bundle.guild.prefix);
	const dirty = $derived(JSON.stringify({ name, response, roleIds }) !== baseline);
	const lineCount = $derived(response ? response.split('\n').length : 0);

	const example = `-- !join gives the Member role and says hello
if args[1] == "join" then
  addRole("Member")
  reply(liquid("Welcome, {{ author.name }}"))
  react("✅")
else
  reply("Try " .. prefix .. "join")
end`;

	function scriptSource(command: CustomCommand): string {
		if (command.kind === 'lua') return command.response;
		const body = command.response ?? '';
		let eq = '';
		while (body.includes(`]${eq}]`)) eq += '=';
		return `return [${eq}[${body}]${eq}]`;
	}

	function plural(n: number, word: string): string {
		return `${n} ${word}${n === 1 ? '' : 's'}`;
	}

	function markClean() {
		baseline = JSON.stringify({ name, response, roleIds });
	}

	function edit(command: CustomCommand) {
		editing = true;
		name = command.name;
		response = scriptSource(command);
		roleIds = [...(command.roleIds ?? [])];
		notice = '';
		editorOpen = true;
		markClean();
		// Load the saved script into the assistant for troubleshooting.
		if (data.assistant.enabled) assistant?.openCommand(command.name);
		else tick().then(() => editorEl?.scrollIntoView({ behavior: 'smooth', block: 'start' }));
	}

	function clearForm() {
		editing = false;
		name = '';
		response = '';
		roleIds = [];
		markClean();
		assistant?.closeCommand();
	}

	async function persist() {
		notice = '';
		try {
			await sendJSON(`/api/guilds/${data.bundle.guild.id}/commands`, 'POST', { name, response, roleIds });
			clearForm();
			notice = 'Saved. Command updated.';
			await refreshAll();
		} catch (err) {
			notice = err instanceof Error ? err.message : 'Could not save.';
		}
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		await persist();
	}

	/** A script from the assistant: load it into the editor, and save it when asked to. */
	async function useScript(source: string, andSave: boolean) {
		response = source;
		editorOpen = true;
		if (!andSave) return;
		if (!name.trim()) {
			// Scripts the assistant writes usually start with a comment naming the command.
			const marks = [...new Set([prefix, '!'])].map((m) => m.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|');
			const guess = source.match(new RegExp(`^\\s*--\\s*(?:${marks})([a-z0-9_-]{1,32})(?![a-z0-9_-])`))?.[1];
			if (guess) name = guess;
			notice = guess ? `Check the name ${prefix}${guess}, then save.` : 'Name the command, then save.';
			await tick();
			editorEl?.scrollIntoView({ behavior: 'smooth', block: 'start' });
			document.getElementById('command-name')?.focus();
			return;
		}
		await persist();
	}

	async function stopTimers(command: CustomCommand) {
		if (!confirm(`Stop ${plural(command.timers ?? 0, 'timer')} from ${prefix}${command.name}? Members stop getting those DMs.`)) return;
		notice = '';
		try {
			await sendJSON(`/api/guilds/${data.bundle.guild.id}/commands/${command.name}/timers`, 'DELETE');
			notice = 'Timers stopped.';
			await refreshAll();
		} catch (err) {
			notice = err instanceof Error ? err.message : 'Could not stop those timers.';
		}
	}

	async function remove(command: string) {
		if (!confirm(`Delete ${prefix}${command}? This can't be undone.`)) return;
		notice = '';
		try {
			await sendJSON(`/api/guilds/${data.bundle.guild.id}/commands/${command}`, 'DELETE');
			if (name === command) clearForm();
			await refreshAll();
		} catch (err) {
			notice = err instanceof Error ? err.message : 'Could not delete.';
		}
	}
</script>

<svelte:head><title>Commands · SquirrelBot</title></svelte:head>
<PageIntro kicker="Shortcuts" title="Commands">
	<P>
		Members type {prefix}name, then any arguments. A script can branch, build a reply, and change a role you select here. Mentions in a reply are not pinged.
	</P>
</PageIntro>

<ScriptAssistant
	bind:this={assistant}
	guildId={data.bundle.guild.id}
	info={data.assistant}
	{prefix}
	{roleIds}
	bind:script={response}
	onuse={useScript}
/>

{#if notice}<div class="mb-4"><Notice text={notice} /></div>{/if}

<div class="scroll-mt-4" bind:this={editorEl}>
	<Card size="xl" class="mb-6 flex-col p-0">
		<details class="editor" bind:open={editorOpen} data-editor>
			<summary class="flex flex-wrap items-center gap-3 px-5 py-4">
				<h2 class="font-display text-lg font-semibold">Script Editor</h2>
				{#if editing}<span class="pill">Editing {prefix}{name}</span>{/if}
				<span class="text-sm text-gray-500">
					{#if response.trim()}{plural(lineCount, 'line')} · {plural(roleIds.length, 'role')}{:else}Write or paste a script by hand{/if}{#if dirty}
						· unsaved changes{/if}
				</span>
			</summary>
			<form class="grid gap-4 px-5 pb-5" onsubmit={save}>
				<Field label="Name"><TextInput id="command-name" bind:value={name} required maxlength={32} pattern={'[a-z0-9_-]+'} /></Field>
				<Field label="Script" hint="Lua 5.1. Return a string, or call reply. Ctrl+Space suggests names. Press Esc, then Tab, to leave the editor.">
					<LuaEditor bind:value={response} maxlength={8000} required label="Script" />
				</Field>
				<details class="reference">
					<summary>
						<span class="font-medium">Script Reference &amp; Example</span>
						<span class="text-sm text-gray-500">reply, embeds, liquid, dm, mentions, react, roles</span>
					</summary>
					<div class="grid gap-2 px-4 pb-4 text-sm">
						<h3 class="font-display text-base font-semibold">What a Script Can Do</h3>
						<P><code class="font-mono">reply(text)</code> sends one message. Returning a string does the same when you do not call reply.</P>
						<P>
							Pass a table for an embed: <code class="font-mono">{'reply({ title = "Rules", description = "Be nice.", color = "#5865F2" })'}</code>. Use
							<code class="font-mono">{'{ content = text, embed = { ... } }'}</code> for text and an embed, or <code class="font-mono">embeds</code> for up to 10. Embeds take
							<code class="font-mono">title</code>, <code class="font-mono">description</code>, <code class="font-mono">url</code>, <code class="font-mono">color</code>,
							<code class="font-mono">footer</code>, <code class="font-mono">author</code>, <code class="font-mono">image</code>, <code class="font-mono">thumbnail</code>,
							<code class="font-mono">timestamp = true</code>, and up to 25 <code class="font-mono">{'fields = { { name = "", value = "", inline = true } }'}</code>. dm takes the same table.
						</P>
						<P>
							<code class="font-mono">liquid(template)</code> fills <code class="font-mono">{'{{ author.name }}'}</code>, <code class="font-mono">{'{{ author.id }}'}</code>,
							<code class="font-mono">{'{{ author.display_name }}'}</code>, <code class="font-mono">{'{{ args }}'}</code>, <code class="font-mono">{'{{ guild.name }}'}</code>, and
							<code class="font-mono">{'{{ prefix }}'}</code>.
						</P>
						<P>
							<code class="font-mono">dm(text)</code> DMs the member who ran the command. <code class="font-mono">dm(text, mentions[1].id)</code> DMs a member mentioned in the
							command instead. Each member gets one DM, up to 5 per run.
						</P>
						<P><code class="font-mono">mentions</code> lists the members the message mentioned, each with <code class="font-mono">id</code>, <code class="font-mono">name</code>, and <code class="font-mono">displayName</code>.</P>
						<P><code class="font-mono">react(emoji)</code> and <code class="font-mono">delete()</code> act on the message that ran the command.</P>
						<P>
							<code class="font-mono">{'remind("30m", text)'}</code> DMs the member who ran the command once, later. <code class="font-mono">{'every("1h", text)'}</code> DMs them on repeat.
							<code class="font-mono">stopTimers()</code> ends their timers for this command, and <code class="font-mono">timers</code> counts them. Waits are at least 1 minute for remind and 5 for every.
						</P>
						<P><code class="font-mono">addRole(name)</code> and <code class="font-mono">removeRole(name)</code> change a role selected below. A name or an id both work.</P>
						<h3 class="mt-2 font-display text-base font-semibold">Example</h3>
						<pre class="lua-sample" data-lua="example"><LuaCode source={example} /></pre>
					</div>
				</details>
				<Field label="Roles this command may change" hint="addRole and removeRole only accept these. Use the role name or its id.">
					<IdMultiSelect
						options={data.bundle.roles.map((role) => ({ value: role.id, name: role.name, disabled: role.managed }))}
						bind:value={roleIds}
					/>
				</Field>
				<div class="flex flex-wrap items-center gap-3">
					<Button type="submit">{editing ? 'Update Command' : 'Save Command'}</Button>
					{#if editing || dirty}<Button color="alternative" type="button" onclick={clearForm}>Cancel</Button>{/if}
				</div>
			</form>
		</details>
	</Card>
</div>

<section class="list" aria-labelledby="saved-commands">
	<header class="flex items-baseline justify-between gap-3 px-4 py-3">
		<h2 id="saved-commands" class="font-display text-lg font-semibold">Saved Commands</h2>
		<span class="text-sm text-gray-500">{plural(data.commands.length, 'command')}</span>
	</header>
	{#each data.commands as command (command.name)}
		<details class="item" class:active={editing && name === command.name} data-command={command.name}>
			<summary class="flex flex-wrap items-center gap-3 px-4 py-2.5">
				<strong class="font-mono">{prefix}{command.name}</strong>
				<span class="text-sm text-gray-500">{command.kind === 'lua' ? 'Script' : 'Text'}</span>
				{#if editing && name === command.name}<span class="pill">Editing</span>{/if}
				{#if command.timers}<span class="pill" title="Running reminders this command started">{plural(command.timers, 'timer')}</span>{/if}
				<span class="ms-auto flex gap-2">
					{#if command.timers}<Button color="alternative" size="xs" type="button" onclick={() => stopTimers(command)}>Stop Timers</Button>{/if}
					<Button color="alternative" size="xs" type="button" onclick={() => edit(command)}>Edit</Button>
					<Button color="red" outline size="xs" type="button" onclick={() => remove(command.name)}>Delete</Button>
				</span>
			</summary>
			<div class="px-4 pb-3"><pre class="lua-sample"><LuaCode source={scriptSource(command)} /></pre></div>
		</details>
	{:else}
		<P class="px-4 pb-4 text-sm">No custom commands yet.</P>
	{/each}
</section>

<style>
	summary {
		cursor: pointer;
		list-style: none;
	}
	summary::-webkit-details-marker {
		display: none;
	}
	summary::before {
		content: '▸';
		color: var(--color-copper);
		transition: transform 0.15s ease;
	}
	details[open] > summary::before {
		transform: rotate(90deg);
	}
	.reference {
		border: 1px solid var(--color-line);
		border-radius: 0.6rem;
	}
	.reference > summary {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 0.5rem;
		padding: 0.6rem 0.9rem;
	}
	.list {
		border: 1px solid var(--color-line);
		border-radius: 0.75rem;
		background: var(--color-canopy);
	}
	.item {
		border-top: 1px solid var(--color-line);
	}
	.item.active {
		background: color-mix(in srgb, var(--color-copper) 8%, transparent);
	}
	.pill {
		border-radius: 999px;
		padding: 0.1rem 0.6rem;
		font-size: 0.78rem;
		font-weight: 500;
		color: var(--color-copper);
		background: color-mix(in srgb, var(--color-copper) 18%, transparent);
	}
	.lua-sample {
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
