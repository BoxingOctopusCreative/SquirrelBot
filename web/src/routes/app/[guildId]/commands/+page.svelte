<script lang="ts">
	import { Button, Card, P } from 'flowbite-svelte';
	import { refreshAll } from '$app/navigation';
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

	function edit(command: CustomCommand) {
		editing = true;
		name = command.name;
		response = scriptSource(command);
		roleIds = [...(command.roleIds ?? [])];
		notice = '';
		// Load the saved script into the assistant for troubleshooting.
		if (data.assistant.enabled) assistant?.openCommand(command.name);
	}

	function clearForm() {
		editing = false;
		name = '';
		response = '';
		roleIds = [];
		assistant?.closeCommand();
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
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

	async function remove(command: string) {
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
		Members type {data.bundle.guild.prefix}name, then any arguments. A script can branch, build a reply, and change a role you select here. Mentions in a reply are not pinged.
	</P>
</PageIntro>
<Card size="xl" class="mb-6 flex-col p-5">
	<form class="grid gap-4" onsubmit={save}>
		<Field label="Name"><TextInput bind:value={name} required maxlength={32} pattern={'[a-z0-9_-]+'} /></Field>
		<Field label="Script" hint="Lua 5.1. Return a string, or call reply. Ctrl+Space suggests names. Press Esc, then Tab, to leave the editor.">
			<LuaEditor bind:value={response} maxlength={8000} required label="Script" />
		</Field>
		<Field label="Roles this command may change" hint="addRole and removeRole only accept these. Use the role name or its id.">
			<IdMultiSelect
				options={data.bundle.roles.map((role) => ({ value: role.id, name: role.name, disabled: role.managed }))}
				bind:value={roleIds}
			/>
		</Field>
		<div class="grid gap-2 text-sm">
			<h2 class="font-display text-lg font-semibold">What a Script Can Do</h2>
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
			<P><code class="font-mono">addRole(name)</code> and <code class="font-mono">removeRole(name)</code> change a role selected above. A name or an id both work.</P>
			<h2 class="mt-2 font-display text-lg font-semibold">Example</h2>
			<pre class="lua-sample" data-lua="example"><LuaCode source={example} /></pre>
		</div>
		<div class="flex flex-wrap items-center gap-3">
			<Button type="submit">{editing ? 'Update Command' : 'Save Command'}</Button>
			{#if editing}<Button color="alternative" type="button" onclick={clearForm}>Cancel</Button>{/if}
			<Notice text={notice} />
		</div>
	</form>
</Card>
<ScriptAssistant
	bind:this={assistant}
	guildId={data.bundle.guild.id}
	info={data.assistant}
	prefix={data.bundle.guild.prefix}
	{roleIds}
	bind:script={response}
/>
<section class="list grid gap-3">
	{#each data.commands as command (command.name)}
		<Card size="xl" class="flex-col gap-2 p-4">
			<header class="flex items-baseline justify-between gap-3">
				<strong>{data.bundle.guild.prefix}{command.name}</strong>
				<span class="font-mono text-sm text-gray-500">{command.kind === 'lua' ? 'Script' : 'Text'}</span>
			</header>
			<pre class="lua-sample"><LuaCode source={scriptSource(command)} /></pre>
			<div class="flex flex-wrap gap-2">
				<Button color="alternative" size="sm" type="button" onclick={() => edit(command)}>Edit</Button>
				<Button color="red" size="sm" type="button" onclick={() => remove(command.name)}>Delete</Button>
			</div>
		</Card>
	{:else}
		<P class="text-sm">No custom commands yet.</P>
	{/each}
</section>

<style>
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
