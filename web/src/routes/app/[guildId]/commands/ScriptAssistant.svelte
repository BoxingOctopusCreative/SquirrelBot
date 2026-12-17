<script lang="ts">
	import { Button, Card, P, Textarea } from 'flowbite-svelte';
	import { sendJSON } from '#lib/api';
	import ChoiceSelect from '#lib/ChoiceSelect.svelte';
	import LuaCode from '#lib/LuaCode.svelte';
	import Notice from '#lib/Notice.svelte';
	import { tick } from 'svelte';
	import type { AssistantInfo, AssistantMessage, AssistantReply, AssistantUsage, ScriptDiagnosis } from '#lib/types';

	let {
		guildId,
		info,
		roleIds,
		prefix = '!',
		script = $bindable('')
	}: { guildId: string; info: AssistantInfo; roleIds: string[]; prefix?: string; script?: string } = $props();

	const storageKey = $derived(`sb-assistant:${guildId}`);
	const warnAt = 0.7;

	let model = $state('');
	let messages = $state<AssistantMessage[]>([]);
	let draft = $state('');
	let busy = $state<'' | 'chat' | 'compact'>('');
	let notice = $state('');
	let noticeOk = $state(false);
	// contextTokens is what the last answer reported; null until the first answer.
	let contextTokens = $state<number | null>(null);
	let spentTokens = $state(0);
	let logEl = $state<HTMLDivElement | undefined>(undefined);
	let cardEl = $state<HTMLDivElement | undefined>(undefined);
	// command is the saved command being edited; the assistant troubleshoots it.
	let command = $state('');
	let testArgs = $state('');
	let diagnosis = $state<ScriptDiagnosis | null>(null);
	let testing = $state(false);

	$effect(() => {
		if (!model && info.models.length) model = info.models[0].id;
	});

	// Keep the chat across page changes in this tab, per server.
	let loadedKey = '';
	$effect(() => {
		if (loadedKey === storageKey) return;
		loadedKey = storageKey;
		try {
			const saved = JSON.parse(sessionStorage.getItem(storageKey) ?? 'null');
			if (saved && Array.isArray(saved.messages)) {
				messages = saved.messages;
				contextTokens = saved.contextTokens ?? null;
				spentTokens = saved.spentTokens ?? 0;
				command = typeof saved.command === 'string' ? saved.command : '';
				testArgs = typeof saved.testArgs === 'string' ? saved.testArgs : '';
				if (info.models.some((m) => m.id === saved.model)) model = saved.model;
			}
		} catch {
			/* a bad saved chat starts fresh */
		}
	});
	$effect(() => {
		const snapshot = JSON.stringify({ messages, contextTokens, spentTokens, model, command, testArgs });
		try {
			sessionStorage.setItem(storageKey, snapshot);
		} catch {
			/* storage full or blocked */
		}
	});

	const current = $derived(info.models.find((m) => m.id === model));
	const windowTokens = $derived(current?.contextTokens ?? 0);
	const estimate = (text: string) => Math.ceil(text.length / 4);
	// Until the model reports real numbers, guess from the text.
	const usedTokens = $derived(
		(contextTokens ?? info.systemTokens + estimate(script) + messages.reduce((sum, m) => sum + estimate(m.content) + 4, 0)) +
			estimate(draft)
	);
	const share = $derived(windowTokens ? Math.min(usedTokens / windowTokens, 1) : 0);
	const measured = $derived(contextTokens !== null);

	function fmt(n: number): string {
		if (n >= 1000) return `${(n / 1000).toFixed(n >= 100000 ? 0 : 1)}k`;
		return String(n);
	}

	function body(history: AssistantMessage[]) {
		return {
			model,
			messages: history.map(({ role, content }) => ({ role, content })),
			script,
			roleIds,
			command,
			testArgs
		};
	}

	/** Called by the page when an admin clicks Edit on a saved command. */
	export async function openCommand(name: string) {
		if (command !== name) {
			clearChat();
			testArgs = '';
		}
		command = name;
		await tick();
		cardEl?.scrollIntoView({ behavior: 'smooth', block: 'start' });
		await runTest();
	}

	/** Called by the page when the form is cleared or saved. */
	export function closeCommand() {
		command = '';
		testArgs = '';
		diagnosis = null;
	}

	async function runTest(event?: SubmitEvent) {
		event?.preventDefault();
		if (!script.trim() || testing) return;
		testing = true;
		try {
			diagnosis = await sendJSON<ScriptDiagnosis>(`/api/guilds/${guildId}/commands/assistant/diagnose`, 'POST', {
				script,
				roleIds,
				command,
				testArgs
			});
		} catch (err) {
			noticeOk = false;
			notice = err instanceof Error ? err.message : 'Could not test the script.';
		} finally {
			testing = false;
		}
	}

	const fixPrompt = 'This command is not working the way I expect. Using the checker report and the test run, find what is wrong and send the fixed script.';
	const explainPrompt = 'Explain what this command does, step by step, and point out anything that could fail.';

	function track(usage: AssistantUsage) {
		contextTokens = usage.contextTokens;
		spentTokens += usage.spentTokens;
	}

	async function scrollDown() {
		await Promise.resolve();
		logEl?.scrollTo({ top: logEl.scrollHeight, behavior: 'smooth' });
	}

	async function send(event?: SubmitEvent, preset?: string) {
		event?.preventDefault();
		const text = (preset ?? draft).trim();
		if (!text || busy) return;
		noticeOk = false;
		notice = '';
		const history: AssistantMessage[] = [...messages, { role: 'user', content: text }];
		messages = history;
		if (!preset) draft = '';
		busy = 'chat';
		scrollDown();
		try {
			const reply = await sendJSON<AssistantReply>(`/api/guilds/${guildId}/commands/assistant/chat`, 'POST', body(history));
			messages = [
				...history,
				{ role: 'assistant', content: reply.content, script: reply.script, check: reply.check, repaired: reply.repaired }
			];
			track(reply.usage);
			scrollDown();
		} catch (err) {
			// Put the message back so nothing typed is lost.
			messages = history.slice(0, -1);
			if (!preset) draft = text;
			notice = err instanceof Error ? err.message : 'The assistant could not answer.';
		} finally {
			busy = '';
		}
	}

	async function compact() {
		if (busy || messages.length < 3) return;
		noticeOk = false;
		notice = '';
		busy = 'compact';
		const before = usedTokens;
		try {
			const out = await sendJSON<{ messages: AssistantMessage[]; usage: AssistantUsage }>(
				`/api/guilds/${guildId}/commands/assistant/compact`,
				'POST',
				body(messages)
			);
			messages = out.messages.map((m, i) => ({ ...m, compacted: i === 0 }));
			track(out.usage);
			noticeOk = true;
			notice = `Compacted about ${fmt(before)} tokens down to about ${fmt(out.usage.contextTokens)}.`;
		} catch (err) {
			notice = err instanceof Error ? err.message : 'Could not compact the chat.';
		} finally {
			busy = '';
		}
	}

	function clearChat() {
		messages = [];
		contextTokens = null;
		spentTokens = 0;
		noticeOk = false;
		notice = '';
	}

	async function useScript(source: string) {
		script = source;
		noticeOk = true;
		notice = 'The script is in the editor. Review it, then save the command.';
		// While troubleshooting, test the new script right away so the fix shows.
		if (command) {
			await tick();
			await runTest();
		}
	}

	function onKey(event: KeyboardEvent) {
		if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) {
			event.preventDefault();
			send();
		}
	}

	type Part = { kind: 'text' | 'lua' | 'code'; value: string };
	function parts(content: string): Part[] {
		const out: Part[] = [];
		const fence = /```([\w-]*)[^\n]*\n([\s\S]*?)```/g;
		let last = 0;
		for (const match of content.matchAll(fence)) {
			const at = match.index ?? 0;
			if (at > last) out.push({ kind: 'text', value: content.slice(last, at) });
			out.push({ kind: match[1].toLowerCase() === 'lua' ? 'lua' : 'code', value: match[2].replace(/\n$/, '') });
			last = at + match[0].length;
		}
		if (last < content.length) out.push({ kind: 'text', value: content.slice(last) });
		return out.filter((p) => p.kind !== 'text' || p.value.trim());
	}
</script>

<div class="scroll-mt-4" bind:this={cardEl}>
	<Card size="xl" class="mb-6 flex-col gap-4 p-5" data-assistant>
		<header class="grid gap-1">
			<h2 class="font-display text-lg font-semibold">Script assistant</h2>
			<P class="text-sm">
				Describe the command and the assistant writes the Lua and Liquid for it. SquirrelBot checks every script before you see it, and asks the model to fix
				anything that would fail. It sees the script in the editor and the roles you selected above.
			</P>
		</header>

		{#if !info.enabled}
			<P class="text-sm">The assistant is off. The bot's operator turns it on by setting <code class="font-mono">COMMAND_AI_API_KEY</code>.</P>
		{:else}
			<div class="flex flex-wrap items-end gap-3">
				<label class="grid min-w-64 flex-1 gap-1 text-sm font-medium">
					Model
					<ChoiceSelect options={info.models.map((m) => ({ value: m.id, name: m.label }))} bind:value={model} />
				</label>
				<Button color="alternative" type="button" disabled={!!busy || messages.length < 3} onclick={compact}>
					{busy === 'compact' ? 'Compacting…' : 'Compact chat'}
				</Button>
				<Button color="alternative" type="button" disabled={!!busy || messages.length === 0} onclick={clearChat}>New chat</Button>
			</div>

			<div class="grid gap-1 text-sm" data-tokens>
				<div class="flex flex-wrap justify-between gap-2">
					<span>
						Context: {measured ? '' : '~'}{fmt(usedTokens)} / {fmt(windowTokens)} tokens ({Math.round(share * 100)}%)
					</span>
					<span class="text-gray-500">Used this chat: {fmt(spentTokens)} tokens</span>
				</div>
				<div
					class="meter"
					role="meter"
					aria-label="Context window used"
					aria-valuemin={0}
					aria-valuemax={windowTokens}
					aria-valuenow={usedTokens}
				>
					<div class="meter-fill" class:warn={share >= warnAt} style:width="{Math.max(share * 100, 0.5)}%"></div>
				</div>
				{#if share >= warnAt}
					<P class="text-sm text-amber-600 dark:text-amber-400">The chat is getting long. Compact it to keep answers fast and cheap.</P>
				{/if}
			</div>

			{#if command}
				<section class="troubleshoot grid gap-3" data-troubleshoot aria-label="Troubleshooting {prefix}{command}">
					<div class="flex flex-wrap items-center justify-between gap-2">
						<strong>Editing {prefix}{command}</strong>
						<Button size="xs" color="alternative" type="button" onclick={closeCommand}>Stop troubleshooting</Button>
					</div>
					<P class="text-sm">
						The assistant sees this command's script from the editor, the checker's report, and a test run in the real sandbox. Nothing in a test run is sent to
						Discord.
					</P>
					<form class="flex flex-wrap items-end gap-2" onsubmit={runTest}>
						<label class="grid min-w-56 flex-1 gap-1 text-sm font-medium">
							Test with arguments
							<input
								class="rounded-lg border border-gray-300 bg-gray-50 px-2.5 py-2 text-sm dark:border-gray-600 dark:bg-gray-700"
								bind:value={testArgs}
								maxlength={300}
								placeholder="What a member types after {prefix}{command}, like 20 or <@123>"
							/>
						</label>
						<Button size="sm" color="alternative" type="submit" disabled={testing || !script.trim()}>{testing ? 'Testing…' : 'Run test'}</Button>
					</form>
					{#if diagnosis}
						<div class="grid gap-1 text-sm" data-diagnosis>
							{#if diagnosis.check.ok}
								<span class="badge ok justify-self-start">Checker: no problems found</span>
							{:else}
								<span class="badge bad justify-self-start">Checker found problems</span>
								<ul class="problems">
									{#each diagnosis.check.problems as problem (problem)}<li>{problem}</li>{/each}
								</ul>
							{/if}
							{#if diagnosis.run.ok}
								<span class="font-medium">Test run{diagnosis.args ? ` with "${diagnosis.args}"` : ''}:</span>
								<ul class="problems">
									{#each diagnosis.run.effects as effect, i (i)}<li>{effect}</li>{/each}
								</ul>
							{:else}
								<span class="badge bad justify-self-start">Test run failed: {diagnosis.run.error}</span>
							{/if}
						</div>
					{/if}
					<div class="flex flex-wrap gap-2">
						<Button size="sm" type="button" disabled={!!busy || !script.trim()} onclick={() => send(undefined, fixPrompt)}>Find and fix the problem</Button>
						<Button size="sm" color="alternative" type="button" disabled={!!busy || !script.trim()} onclick={() => send(undefined, explainPrompt)}>
							Explain this script
						</Button>
					</div>
				</section>
			{/if}

			<div class="log" bind:this={logEl} aria-live="polite">
				{#each messages as message, i (i)}
					<article class="msg {message.role}" data-role={message.role}>
						<span class="who">{message.compacted ? 'Compacted notes' : message.role === 'user' ? 'You' : 'Assistant'}</span>
						{#each parts(message.content) as part, j (j)}
							{#if part.kind === 'lua'}
								<pre class="lua-sample"><LuaCode source={part.value} /></pre>
							{:else if part.kind === 'code'}
								<pre class="lua-sample">{part.value}</pre>
							{:else}
								<p class="text">{part.value.trim()}</p>
							{/if}
						{/each}
						{#if message.role === 'assistant' && message.script}
							<div class="flex flex-wrap items-center gap-2 text-sm">
								{#if message.check?.ok}
									<span class="badge ok">Checked: no problems found{message.repaired ? ' (fixed automatically)' : ''}</span>
								{:else if message.check}
									<span class="badge bad">The checker still sees problems</span>
								{/if}
								<Button size="xs" type="button" onclick={() => useScript(message.script ?? '')}>Use this script</Button>
							</div>
							{#if message.check && !message.check.ok}
								<ul class="problems">
									{#each message.check.problems as problem (problem)}<li>{problem}</li>{/each}
								</ul>
							{/if}
						{/if}
					</article>
				{:else}
					<P class="text-sm text-gray-500">
						Try: "Make !coinflip that replies heads or tails", or "Give the Member role when someone types {'!'}agree, then delete their message".
					</P>
				{/each}
				{#if busy === 'chat'}
					<article class="msg assistant"><span class="who">Assistant</span><p class="text thinking">Thinking…</p></article>
				{/if}
			</div>

			<form class="grid gap-2" onsubmit={send}>
				<Textarea
					bind:value={draft}
					class="w-full"
					rows={3}
					maxlength={24000}
					placeholder="Describe the command, or ask for a change"
					aria-label="Message the assistant"
					onkeydown={onKey}
					disabled={busy === 'compact'}
				/>
				<div class="flex flex-wrap items-center gap-3">
					<Button type="submit" disabled={!!busy || !draft.trim()}>{busy === 'chat' ? 'Waiting…' : 'Send'}</Button>
					<span class="text-xs text-gray-500">Enter sends. Shift+Enter adds a line.</span>
				</div>
			</form>
		{/if}
		<Notice text={notice} ok={noticeOk} />
	</Card>
</div>

<style>
	.meter {
		height: 0.5rem;
		border-radius: 999px;
		background: var(--color-line);
		overflow: hidden;
	}
	.meter-fill {
		height: 100%;
		background: var(--color-primary-500, #3b82f6);
		transition: width 0.3s ease;
	}
	.meter-fill.warn {
		background: #d97706;
	}
	.log {
		display: grid;
		gap: 0.75rem;
		max-height: 32rem;
		overflow-y: auto;
		padding: 0.25rem;
	}
	.msg {
		display: grid;
		gap: 0.5rem;
		border: 1px solid var(--color-line);
		border-radius: 0.75rem;
		padding: 0.75rem 0.9rem;
		max-width: 100%;
	}
	.msg.user {
		justify-self: end;
		max-width: 85%;
		background: color-mix(in srgb, var(--color-primary-500, #3b82f6) 10%, transparent);
	}
	.who {
		font-size: 0.75rem;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.04em;
		opacity: 0.7;
	}
	.text {
		margin: 0;
		white-space: pre-wrap;
		overflow-wrap: anywhere;
		font-size: 0.925rem;
	}
	.thinking {
		opacity: 0.7;
		font-style: italic;
	}
	.badge {
		border-radius: 999px;
		padding: 0.1rem 0.6rem;
		font-weight: 500;
	}
	.badge.ok {
		background: color-mix(in srgb, #16a34a 18%, transparent);
	}
	.badge.bad {
		background: color-mix(in srgb, #dc2626 18%, transparent);
	}
	.troubleshoot {
		border: 1px dashed var(--color-line);
		border-radius: 0.75rem;
		padding: 0.75rem 0.9rem;
	}
	.problems {
		margin: 0;
		padding-left: 1.25rem;
		list-style: disc;
		font-size: 0.875rem;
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
