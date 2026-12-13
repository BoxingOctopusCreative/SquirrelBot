export type CodeLang = 'shell' | 'yaml';

export type CodeKind = 'text' | 'comment' | 'string' | 'keyword' | 'flag' | 'key' | 'punct';

export type CodeToken = { text: string; kind: CodeKind };

const shellCommands = new Set(['docker', 'helm', 'run', 'upgrade']);

export function highlightCode(source: string, lang: CodeLang): CodeToken[] {
	return lang === 'yaml' ? highlightYaml(source) : highlightShell(source);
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
