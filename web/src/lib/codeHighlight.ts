import { highlightLua, type LuaKind } from '#lib/luaHighlight';

export type CodeLang = 'shell' | 'yaml' | 'go' | 'ts' | 'svelte' | 'sql' | 'lua' | 'text';

export type CodeKind = 'text' | 'comment' | 'string' | 'keyword' | 'flag' | 'key' | 'punct';

export type CodeToken = { text: string; kind: CodeKind };

const shellCommands = new Set(['docker', 'helm', 'run', 'upgrade', 'git', 'go', 'make', 'npm', 'cp', 'cd']);

const tsKeywords = [
	'as', 'async', 'await', 'catch', 'const', 'else', 'export', 'extends', 'for', 'from', 'function', 'if',
	'import', 'instanceof', 'let', 'new', 'return', 'throw', 'try', 'type', 'typeof'
];

const keywords: Record<'go' | 'ts' | 'svelte' | 'sql', Set<string>> = {
	go: new Set([
		'break', 'case', 'chan', 'const', 'continue', 'default', 'defer', 'else', 'for', 'func', 'go', 'if', 'import',
		'interface', 'map', 'package', 'range', 'return', 'select', 'struct', 'switch', 'type', 'var'
	]),
	ts: new Set(tsKeywords),
	svelte: new Set(tsKeywords),
	sql: new Set([
		'ADD', 'ALL', 'ALTER', 'AND', 'AS', 'BOOLEAN', 'BY', 'COLUMN', 'CREATE', 'DEFAULT', 'DELETE', 'DESC', 'FOR',
		'FROM', 'GRANT', 'IN', 'INDEX', 'INSERT', 'INTO', 'JOIN', 'LIMIT', 'LOCKED', 'LOGIN', 'NOT', 'NULL', 'OF',
		'ON', 'ORDER', 'PASSWORD', 'RETURNING', 'ROLE', 'SCHEMA', 'SELECT', 'SET', 'SKIP', 'TABLE', 'TO', 'UNION',
		'UPDATE', 'USAGE', 'VALUES', 'WHERE'
	])
};

const luaKinds: Partial<Record<LuaKind, CodeKind>> = {
	comment: 'comment',
	string: 'string',
	liquid: 'key',
	number: 'flag',
	keyword: 'keyword',
	builtin: 'key',
	punct: 'punct'
};

export function highlightCode(source: string, lang: CodeLang): CodeToken[] {
	switch (lang) {
		case 'yaml':
			return highlightYaml(source);
		case 'shell':
			return highlightShell(source);
		case 'lua':
			return highlightLua(source).map((token) => ({ text: token.text, kind: luaKinds[token.kind] ?? 'text' }));
		case 'text':
			return [{ text: source, kind: 'text' }];
		default:
			return highlightProgram(source, lang);
	}
}

/** Colors Go, TypeScript, and SQL, which differ here only in keywords and comment marks. */
function highlightProgram(source: string, lang: 'go' | 'ts' | 'svelte' | 'sql'): CodeToken[] {
	const tokens: CodeToken[] = [];
	const lineComment = lang === 'sql' ? '--' : '//';
	let i = 0;
	while (i < source.length) {
		const ch = source[i];
		let end = i + 1;
		let kind: CodeKind = 'text';
		if (source.startsWith(lineComment, i)) {
			end = source.indexOf('\n', i);
			if (end < 0) end = source.length;
			kind = 'comment';
		} else if (ch === '`') {
			end = source.indexOf('`', i + 1) + 1 || source.length;
			kind = 'string';
		} else if (ch === '"' || ch === "'") {
			end = endString(source, i);
			kind = 'string';
		} else if (/[A-Za-z_$]/.test(ch)) {
			while (/[A-Za-z0-9_$]/.test(source[end] ?? '')) end++;
			if (keywords[lang].has(source.slice(i, end))) kind = 'keyword';
		} else if (/[0-9]/.test(ch)) {
			while (/[0-9.]/.test(source[end] ?? '')) end++;
			kind = 'flag';
		} else if (!/\s/.test(ch)) {
			kind = 'punct';
		}
		push(tokens, source.slice(i, end), kind);
		i = end;
	}
	return tokens;
}

function highlightShell(source: string): CodeToken[] {
	const tokens: CodeToken[] = [];
	let i = 0;
	let atWord = true;
	while (i < source.length) {
		const ch = source[i];
		if (ch === '\n') {
			push(tokens, '\n', 'text');
			i++;
			atWord = true;
			continue;
		}
		if (ch === ' ' || ch === '\t') {
			let j = i + 1;
			while (source[j] === ' ' || source[j] === '\t') j++;
			push(tokens, source.slice(i, j), 'text');
			i = j;
			atWord = true;
			continue;
		}
		if (atWord && ch === '#') {
			let j = i;
			while (j < source.length && source[j] !== '\n') j++;
			push(tokens, source.slice(i, j), 'comment');
			i = j;
			atWord = false;
			continue;
		}
		if (ch === '\\' && source[i + 1] === '\n') {
			push(tokens, '\\', 'punct');
			i++;
			atWord = false;
			continue;
		}
		if (ch === "'" || ch === '"') {
			const j = endString(source, i);
			push(tokens, source.slice(i, j), 'string');
			i = j;
			atWord = false;
			continue;
		}
		if (atWord && ch === '-' && /[A-Za-z-]/.test(source[i + 1] ?? '')) {
			let j = i + 1;
			while (/[A-Za-z0-9_-]/.test(source[j] ?? '')) j++;
			push(tokens, source.slice(i, j), 'flag');
			i = j;
			atWord = false;
			continue;
		}
		if (atWord && /[A-Za-z0-9_./:@-]/.test(ch)) {
			let j = i + 1;
			while (j < source.length && source[j] !== '=' && !/\s/.test(source[j])) j++;
			const word = source.slice(i, j);
			if (source[j] === '=') {
				push(tokens, word, 'key');
				push(tokens, '=', 'punct');
				i = j + 1;
				atWord = true;
				continue;
			}
			push(tokens, word, shellCommands.has(word) ? 'keyword' : 'text');
			i = j;
			atWord = false;
			continue;
		}
		push(tokens, ch, 'punct');
		i++;
		atWord = false;
	}
	return tokens;
}

function highlightYaml(source: string): CodeToken[] {
	const tokens: CodeToken[] = [];
	const lines = source.split('\n');
	for (let line = 0; line < lines.length; line++) {
		highlightYamlLine(tokens, lines[line]);
		if (line < lines.length - 1) push(tokens, '\n', 'text');
	}
	return tokens;
}

function highlightYamlLine(tokens: CodeToken[], line: string) {
	let i = 0;
	while (line[i] === ' ' || line[i] === '\t') i++;
	if (i > 0) push(tokens, line.slice(0, i), 'text');
	if (i >= line.length) return;
	if (line[i] === '#') {
		push(tokens, line.slice(i), 'comment');
		return;
	}
	if (line[i] === '-' && (line[i + 1] === ' ' || line[i + 1] === undefined)) {
		push(tokens, '-', 'punct');
		scanValue(tokens, line.slice(i + 1));
		return;
	}
	const colon = line.indexOf(':', i);
	const name = colon > i ? line.slice(i, colon) : '';
	if (colon > i && /^[A-Za-z_][A-Za-z0-9_-]*$/.test(name)) {
		push(tokens, name, 'key');
		push(tokens, ':', 'punct');
		scanValue(tokens, line.slice(colon + 1));
		return;
	}
	scanValue(tokens, line.slice(i));
}

function scanValue(tokens: CodeToken[], value: string) {
	let i = 0;
	while (i < value.length) {
		const ch = value[i];
		if (ch === '#' && (i === 0 || value[i - 1] === ' ')) {
			push(tokens, value.slice(i), 'comment');
			return;
		}
		if (ch === '"' || ch === "'") {
			const end = endString(value, i);
			push(tokens, value.slice(i, end), 'string');
			i = end;
			continue;
		}
		let j = i + 1;
		while (j < value.length && value[j] !== '"' && value[j] !== "'" && !(value[j] === '#' && value[j - 1] === ' ')) j++;
		push(tokens, value.slice(i, j), 'text');
		i = j;
	}
}

function endString(source: string, start: number): number {
	const quote = source[start];
	let i = start + 1;
	while (i < source.length) {
		if (quote === '"' && source[i] === '\\') {
			i += 2;
			continue;
		}
		if (source[i] === quote) return i + 1;
		if (source[i] === '\n') return i;
		i++;
	}
	return source.length;
}

function push(tokens: CodeToken[], text: string, kind: CodeKind) {
	if (text === '') return;
	const last = tokens[tokens.length - 1];
	if (last && last.kind === kind) last.text += text;
	else tokens.push({ text, kind });
}
