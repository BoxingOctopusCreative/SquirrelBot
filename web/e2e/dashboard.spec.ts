import { createHash } from 'node:crypto';
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { expect, test } from '@playwright/test';

const session = {
	name: 'sb_session',
	value: 'e2e-session',
	url: 'http://127.0.0.1:4173'
};

test.describe('signed out', () => {
	test('landing page offers Discord sign-in', async ({ page }) => {
		await page.goto('/');
		await expect(page.getByRole('link', { name: 'Continue with Discord' })).toHaveAttribute('href', '/auth/discord');
		await expect(page.getByRole('link', { name: 'Add SquirrelBot to a Server' })).toHaveAttribute('href', '/auth/discord/invite');
		await expect(page.getByRole('link', { name: 'About', exact: true })).toHaveAttribute('href', '/about');
		await expect(page.getByRole('link', { name: 'Help', exact: true })).toHaveAttribute('href', '/help');
		await expect(page.getByRole('link', { name: 'Terms of Service' })).toHaveAttribute('href', '/terms');
		await expect(page.getByRole('link', { name: 'Privacy Policy' })).toHaveAttribute('href', '/privacy');
		await expect(page.getByText('Sign in to open servers where SquirrelBot is already installed.')).toBeVisible();
		await expect(page.getByText('Moderation Without Enshittification.')).toBeVisible();
	});

	test('about, terms, and privacy are public', async ({ page }) => {
		await page.goto('/about');
		await expect(page.getByRole('heading', { name: 'About' })).toBeVisible();
		await expect(page.getByText('put the power back in your hands')).toBeVisible();
		await expect(page.getByRole('navigation', { name: 'Site pages' }).getByRole('link', { name: 'About' })).toHaveAttribute('href', '/about');
		await page.goto('/terms');
		await expect(page.getByRole('heading', { name: 'Terms of Service' })).toBeVisible();
		await expect(page.getByRole('link', { name: 'Privacy Policy' })).toBeVisible();
		await page.goto('/privacy');
		await expect(page.getByRole('heading', { name: 'Privacy Policy' })).toBeVisible();
		await expect(page.getByText('sb_session')).toBeVisible();
		await expect(page.getByText('Message Content')).toBeVisible();
	});

	test('link previews use the title of the page they open', async ({ page, request }) => {
		const previews: { path: string; title: string; description: string }[] = await (await request.get('/link-previews.json')).json();
		// The server answers 404 for a public page with no preview, so a new one must be listed.
		const routes = new URL('../src/routes/', import.meta.url);
		const publicPages = readdirSync(routes).filter((name) => name !== 'app' && existsSync(new URL(`${name}/+page.svelte`, routes)));
		expect(publicPages).toContain('about');
		expect(previews.map((preview) => preview.path)).toEqual(expect.arrayContaining(['/', ...publicPages.map((name) => `/${name}`)]));
		for (const { path, title, description } of previews) {
			await page.goto(path);
			await expect(page).toHaveTitle(path === '/' ? title : `${title} - SquirrelBot`);
			expect(description).not.toBe('');
		}
	});

	test('a refused sign-in shows the banner', async ({ page }) => {
		await page.goto('/?error=denied');
		await expect(page.getByText('Discord did not finish sign-in. Try again.')).toBeVisible();
	});

	test('help has an overview and a page per group', async ({ page }) => {
		const requests: string[] = [];
		page.on('request', (request) => requests.push(new URL(request.url()).pathname));
		await page.goto('/help');
		await expect(page).toHaveTitle('Help - SquirrelBot');
		await expect(page.getByRole('heading', { level: 1, name: 'Help' })).toBeVisible();
		await expect(page.getByText('What SquirrelBot can do on a server.')).toBeVisible();
		const help = page.getByRole('navigation', { name: 'Site pages' }).getByRole('link', { name: 'Help' });
		await expect(help).toHaveAttribute('aria-current', 'page');

		const groups = ['Server', 'Moderation', 'Members', 'Community', 'Commands', 'Run It Yourself'];
		await expect(page.locator('.help-sections h2')).toHaveText(groups);
		await expect(page.locator('.help-topics a')).toHaveCount(33);
		await page.locator('.help-topics').getByRole('link', { name: 'Levels', exact: true }).click();
		await expect(page).toHaveURL('/help/community#levels');
		await expect(page.locator('#levels')).toBeInViewport();
		await page.getByRole('navigation', { name: 'Table of contents' }).getByRole('link', { name: 'Overview' }).click();
		await expect(page).toHaveURL('/help');

		await page.locator('.help-sections h2').getByRole('link', { name: groups[0] }).click();
		for (const [index, group] of groups.entries()) {
			await expect(page.getByRole('heading', { level: 1, name: group })).toBeInViewport();
			await expect(page).toHaveTitle(`${group} - Help - SquirrelBot`);
			await expect(help).toHaveAttribute('aria-current', 'true');
			await expect(page.locator('.help-function :is(p, li)').filter({ hasText: '`' })).toHaveCount(0);
			expect(await page.locator('body').innerText()).not.toContain('1494984420438');
			const toc = page.getByRole('navigation', { name: 'Table of contents' });
			await expect(toc.getByRole('link', { name: group, exact: true })).toHaveAttribute('aria-current', 'page');
			const hrefs = await toc.locator('a[href^="#"]').evaluateAll((links) => links.map((link) => link.getAttribute('href')));
			expect(hrefs.length).toBeGreaterThan(1);
			for (const href of hrefs) {
				await toc.locator(`a[href="${href}"]`).click();
				await expect(page.locator(href ?? '')).toBeInViewport();
			}
			const next = page.getByRole('link', { name: /^Next: / });
			if (index < groups.length - 1) await next.click();
			else await expect(next).toHaveCount(0);
		}
		expect(requests.filter((path) => path.startsWith('/api') || path.startsWith('/auth'))).toEqual([]);
		await page.goto('/help/nope');
		await expect(page.getByText('That page is not in Help.')).toBeVisible();
	});

	test('help pages cover their features', async ({ page }) => {
		const section = (id: string) => page.locator('.help-function', { has: page.locator(`#${id}`) });
		await page.goto('/help/moderation');
		await expect(section('moderation')).toContainText('/warn');
		await expect(section('moderation')).toContainText('/purge');
		await expect(section('timed-channel-purge')).toContainText('separate from /purge');

		await page.goto('/help/community');
		await expect(page.getByText('more than one ticket channel')).toBeVisible();
		await expect(section('levels')).toContainText('/rank');

		await page.goto('/help/commands');
		await expect(section('commands-first').locator('pre .tok-comment').first()).toHaveText('-- !hello');
		await expect(section('commands-liquid').locator('pre', { hasText: 'liquid(' }).locator('.tok-key', { hasText: '{% if' })).toHaveCount(1);
		await expect(section('commands-arguments').locator('p code', { hasText: 'argsText' })).toHaveCSS('font-family', /IBM Plex Mono/);
		await expect(section('commands-assistant')).toContainText('Edit on a saved command opens it in the assistant for troubleshooting.');

		await page.goto('/help/run-it-yourself');
		const selfHost = section('self-hosting');
		await expect(selfHost).toContainText('github.com/BoxingOctopusCreative/SquirrelBot');
		await expect(selfHost).toContainText('docker compose up --build');
		await expect(selfHost.getByRole('heading', { level: 3 })).toHaveText(['Docker', 'Docker Compose', 'Kubernetes (via Helm)', 'Kubernetes (via Flux)']);
		await expect(selfHost.locator('pre')).toHaveCount(4);
		await expect(selfHost.locator('pre').nth(0)).toContainText('docker run');
		await expect(selfHost.locator('pre').nth(1)).toContainText('postgres:16-alpine');
		await expect(selfHost.locator('pre').nth(2)).toContainText('helm upgrade --install');
		await expect(selfHost.locator('pre').nth(3)).toContainText('kind: HelmRelease');
		await expect(selfHost.locator('pre').nth(0).locator('.tok-keyword').first()).toHaveText('docker');
		await expect(selfHost.locator('pre').nth(0).locator('.tok-string').first()).toBeVisible();
		await expect(selfHost.locator('pre').nth(1).locator('.tok-key').first()).toHaveText('services');
	});

	test('the developer guide has its own nav item and a page per chapter', async ({ page }) => {
		const requests: string[] = [];
		page.on('request', (request) => requests.push(new URL(request.url()).pathname));
		await page.goto('/');
		await page.getByRole('link', { name: 'Developer Guide' }).click();
		await expect(page).toHaveURL('/developer-guide');
		await expect(page).toHaveTitle('Developer Guide - SquirrelBot');
		await expect(page.getByRole('heading', { level: 1, name: 'Developer Guide' })).toBeVisible();
		const guide = page.getByRole('navigation', { name: 'Site pages' }).getByRole('link', { name: 'Developer Guide' });
		await expect(guide).toHaveAttribute('aria-current', 'page');

		const chapters = ['Getting Started', 'Architecture', 'How It Works', 'Database', 'Build a Feature', 'Test and Ship'];
		await expect(page.locator('.help-sections h2')).toHaveText(chapters);
		await page.locator('.help-sections').getByRole('link', { name: chapters[0] }).click();
		let diagrams = 0;
		for (const [index, chapter] of chapters.entries()) {
			await expect(page.getByRole('heading', { level: 1, name: chapter })).toBeInViewport();
			await expect(page).toHaveTitle(`${chapter} - Developer Guide - SquirrelBot`);
			await expect(guide).toHaveAttribute('aria-current', 'true');
			await expect(page.locator('.help-function p, .help-function li').filter({ hasText: '`' })).toHaveCount(0);
			await expect(page.locator('.help-table td').filter({ hasText: '`' })).toHaveCount(0);
			diagrams += await page.locator('.help-diagram svg').count();
			const toc = page.getByRole('navigation', { name: 'Table of contents' });
			await expect(toc.getByRole('link', { name: chapter, exact: true })).toHaveAttribute('aria-current', 'page');
			const hrefs = await toc.locator('a[href^="#"]').evaluateAll((links) => links.map((link) => link.getAttribute('href')));
			expect(hrefs.length).toBeGreaterThan(2);
			for (const href of hrefs) {
				await toc.locator(`a[href="${href}"]`).click();
				await expect(page.locator(href ?? '')).toBeInViewport();
			}
			const next = page.getByRole('link', { name: /^Next: / });
			if (index < chapters.length - 1) await next.click();
			else await expect(next).toHaveCount(0);
		}
		expect(diagrams).toBe(9);
		expect(requests.filter((path) => path.startsWith('/api') || path.startsWith('/auth'))).toEqual([]);
	});

	test('a linked heading stays put while fonts and images above it load', async ({ page }) => {
		for (const [path, id] of [['/developer-guide/how-it-works', 'scheduled-jobs'], ['/help/community', 'starboard']]) {
			await page.goto(`${path}#${id}`);
			await expect(page.locator(`#${id}`)).toBeVisible();
			await page.waitForLoadState('networkidle');
			const top = await page.locator(`#${id}`).evaluate((heading) => heading.getBoundingClientRect().top);
			expect(top).toBeGreaterThanOrEqual(0);
			expect(top).toBeLessThan(60);
		}
	});

	test('developer guide links open on their heading', async ({ page }) => {
		await page.goto('/help/run-it-yourself#work-on-the-bot');
		await page.locator('.help-function').getByRole('link', { name: 'Developer Guide' }).click();
		await expect(page).toHaveURL('/developer-guide');
		await page.goto('/developer-guide/how-it-works#scheduled-jobs');
		await expect(page.locator('#scheduled-jobs')).toBeInViewport();
		await page.goto('/developer-guide/build-a-feature#example-store');
		await expect(page.locator('#example-store')).toBeInViewport();
		const example = page.locator('.help-function', { has: page.locator('#example-setting') });
		await expect(example.locator('pre').first()).toContainText('ALTER TABLE guilds');
		await expect(example.locator('pre .tok-keyword').first()).toHaveText('ALTER');
		await page.goto('/developer-guide/how-it-works#database');
		await page.locator('.help-function').getByRole('link', { name: 'Database' }).click();
		await expect(page).toHaveURL('/developer-guide/database');
		await expect(page.getByRole('cell', { name: 'mod_cases', exact: true })).toBeVisible();
		await page.goto('/developer-guide/nope');
		await expect(page.getByText('That page is not in the Developer Guide.')).toBeVisible();
	});

	test('the developer guide fits a phone', async ({ page }) => {
		await page.setViewportSize({ width: 375, height: 800 });
		for (const slug of ['', '/getting-started', '/architecture', '/how-it-works', '/database', '/build-a-feature', '/test-and-ship']) {
			await page.goto(`/developer-guide${slug}`);
			await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
			expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375);
		}
	});

	test('links to the old one-page help open the right page', async ({ page }) => {
		const moved = {
			server: ['server-profile', 'dashboard-access'],
			moderation: ['moderation', 'automod', 'timed-channel-purge', 'thread-cleanup', 'channel-locks', 'mutes', 'logging', 'admin-firecall-access'],
			members: ['welcome', 'introductions', 'server-application'],
			community: ['announcements', 'release-notes', 'reaction-roles', 'starboard', 'levels', 'confessions', 'support-tickets'],
			commands: ['commands', 'commands-first', 'commands-liquid', 'commands-assistant'],
			'run-it-yourself': ['self-hosting', 'self-host-docker', 'self-host-compose', 'self-host-kubernetes', 'self-host-flux', 'work-on-the-bot']
		};
		for (const [slug, ids] of Object.entries(moved)) {
			for (const id of ids) {
				await page.goto('/about');
				await page.goto(`/help#${id}`);
				await expect(page).toHaveURL(`/help/${slug}#${id}`);
				await expect(page.locator(`#${id}`)).toBeInViewport();
			}
		}
		await page.goBack();
		await expect(page).toHaveURL('/about');
		await page.goto('/help#set-moderation');
		await expect(page).toHaveURL('/help/moderation');
		await page.goto('/help#set-run');
		await expect(page).toHaveURL('/help/run-it-yourself');
		await page.goto('/terms');
		await page.goto('/help#not-a-heading');
		await expect(page.getByRole('heading', { level: 1, name: 'Help' })).toBeInViewport();
	});

	test('terms still shows its date and links to help', async ({ page }) => {
		await page.goto('/terms');
		await expect(page.getByText('Effective December 13, 2026')).toBeVisible();
		await expect(page.getByText('A member chooses a ticket channel.')).toBeVisible();
		await expect(page.getByRole('navigation', { name: 'Site pages' }).getByRole('link', { name: 'Help' })).toHaveAttribute('href', '/help');
		await page.goto('/privacy');
		await expect(page.getByText('sb_session')).toBeVisible();
		await expect(page.getByText('purpose captured when it was opened')).toBeVisible();
		await expect(page.getByText('Effective December 25, 2026')).toBeVisible();
		await expect(page.getByText('These copies are deleted after 30 days')).toBeVisible();
		await expect(page.getByText('Birthdays members choose to register')).toBeVisible();
	});

	test('help stays usable on a narrow screen and a wide screen', async ({ page }) => {
		await page.setViewportSize({ width: 375, height: 800 });
		const toc = page.getByRole('navigation', { name: 'Table of contents' });
		for (const slug of ['', '/server', '/moderation', '/members', '/community', '/commands', '/run-it-yourself']) {
			await page.goto(`/help${slug}`);
			await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
			const tocBox = await toc.boundingBox();
			const firstBox = await page.locator('.help-sections h2').first().boundingBox();
			expect(tocBox && firstBox && tocBox.y < firstBox.y).toBeTruthy();
			expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375);
		}
		await page.goto('/help/community');
		const ticketsLink = toc.locator('a[href="#support-tickets"]');
		await expect(ticketsLink).toBeHidden();
		await toc.getByRole('button', { name: 'Contents' }).click();
		await ticketsLink.click();
		await expect(page.locator('#support-tickets')).toBeInViewport();
		await expect(ticketsLink).toBeHidden();

		await page.setViewportSize({ width: 1280, height: 800 });
		await page.goto('/help/community');
		await page.locator('#starboard').evaluate((heading) => heading.scrollIntoView({ block: 'start' }));
		await expect(toc).toBeInViewport();
		await expect(toc.locator('a[href="#starboard"]')).toHaveAttribute('aria-current', 'true');
	});

	test('public pages keep their links in a menu on a phone', async ({ page }) => {
		await page.setViewportSize({ width: 375, height: 800 });
		await page.goto('/help');
		await expect(page.getByRole('link', { name: 'About' })).toBeHidden();
		await page.getByRole('button', { name: 'Open Menu' }).click();
		const menu = page.getByRole('dialog', { name: 'Menu' });
		await expect(menu.getByRole('link', { name: 'Help' })).toHaveAttribute('aria-current', 'page');
		await menu.getByRole('link', { name: 'About' }).click();
		await expect(page).toHaveURL('/about');
		await expect(menu).toBeHidden();
	});

	test('the dashboard sends an anonymous visitor home', async ({ page }) => {
		await page.goto('/app');
		await expect(page).toHaveURL(/\/$/);
		await expect(page.getByRole('link', { name: 'Continue with Discord' })).toBeVisible();
	});
});

test.describe('dashboard', () => {
	test.describe.configure({ mode: 'serial' });

	test.beforeEach(async ({ context }) => {
		await context.addCookies([session]);
	});

	test('lists the server and opens every section', async ({ page }) => {
		await page.goto('/app');
		await expect(page.getByRole('link', { name: 'SquirrelBot' })).toHaveAttribute('href', /^\/app\/\d+$/);
		const picker = page.getByRole('button', { name: 'Server Picker' });
		await expect(page.getByRole('link', { name: 'Canopy' })).toBeVisible();
		await expect(page.getByText('Acorn')).toBeVisible();
		const username = await page.getByText('Acorn', { exact: true }).boundingBox();
		const pickerBox = await picker.boundingBox();
		const themeButton = page.getByRole('button', { name: /Use (Light|Dark) Mode/ });
		const theme = await themeButton.boundingBox();
		const signOut = await page.getByRole('button', { name: 'Sign Out' }).boundingBox();
		expect(username && pickerBox && theme && signOut).toBeTruthy();
		expect(username!.x).toBeLessThan(theme!.x);
		expect(theme!.x + theme!.width).toBeLessThanOrEqual(pickerBox!.x + 8);
		expect(pickerBox!.x + pickerBox!.width).toBeLessThanOrEqual(signOut!.x + 8);
		await picker.click();
		const menu = page.getByRole('menu', { name: 'Server Picker' });
		await expect(menu.getByRole('menuitem', { name: 'Canopy' })).toBeVisible();
		const addServer = menu.getByRole('menuitem', { name: 'Add a Server' });
		await expect(addServer).toHaveAttribute('href', '/auth/discord/invite');
		await expect(menu.getByRole('menuitem').last()).toHaveText('Add a Server');
		await page.keyboard.press('Escape');
		await expect(menu).toBeHidden();
		const before = await themeButton.evaluate((el) => ({
			bg: getComputedStyle(el).backgroundColor,
			sun: el.querySelector('circle') !== null
		}));
		await themeButton.click();
		const after = await themeButton.evaluate((el) => ({
			bg: getComputedStyle(el).backgroundColor,
			sun: el.querySelector('circle') !== null
		}));
		expect(after.bg).not.toBe(before.bg);
		expect(after.sun).toBe(!before.sun);
		await themeButton.click();
		await expect(page.getByText(/^Version \S+$/)).toBeVisible();
		await page.getByRole('link', { name: 'Canopy' }).click();
		await expect(page.getByRole('heading', { name: 'Overview' })).toBeVisible();

		const sections: [string, string][] = [
			['Dashboard Access', 'Dashboard Access'],
			['Profile', 'Profile'],
			['Announcements', 'Announcements'],
			['Admin Firecall Access', 'Admin Firecall Access'],
			['Server Application', 'Server Application'],
			['Moderation Log', 'Moderation Log'],
			['Automod', 'Automod'],
			['Timed Channel Purge', 'Timed Channel Purge'],
			['Thread Cleanup', 'Thread Cleanup'],
			['Channel Locks', 'Channel Locks'],
			['Mutes', 'Mutes'],
			['Logging', 'Logging'],
			['Welcome', 'Welcome'],
			['Introductions', 'Introductions'],
			['Release Notes', 'Release Notes'],
			['Reaction Roles', 'Reaction Roles'],
			['Starboard', 'Starboard'],
			['Levels', 'Levels'],
			['Confessions', 'Confessions'],
			['Support Tickets', 'Support Tickets'],
			['Commands', 'Commands']
		];
		const nav = page.getByRole('navigation', { name: 'Server sections' });
		const overview = await nav.getByRole('link', { name: 'Overview' }).boundingBox();
		const profile = await nav.getByRole('link', { name: 'Profile' }).boundingBox();
		expect(overview).toBeTruthy();
		expect(profile).toBeTruthy();
		expect(profile!.y - (overview!.y + overview!.height)).toBeLessThan(2);
		for (const [link, heading] of sections) {
			await nav.getByRole('link', { name: link }).click();
			await expect(page.getByRole('heading', { name: heading, exact: true })).toBeVisible();
		}
		await page.getByRole('link', { name: 'SquirrelBot' }).click();
		await expect(page.getByRole('heading', { name: 'Overview' })).toBeVisible();
	});

	test('fits a phone and moves the menus behind one button', async ({ page }) => {
		await page.setViewportSize({ width: 375, height: 800 });
		await openGuild(page);
		const menuButton = page.getByRole('button', { name: 'Open Menu' });
		const menu = page.getByRole('dialog', { name: 'Menu' });
		await expect(page.getByRole('button', { name: 'Sign Out' })).toBeHidden();
		await menuButton.click();
		await expect(menu.getByRole('button', { name: 'Sign Out' })).toBeVisible();
		await page.keyboard.press('Escape');
		await expect(menu).toBeHidden();

		await menuButton.click();
		const labels = await menu.getByRole('navigation', { name: 'Server sections' }).getByRole('link').allInnerTexts();
		await page.keyboard.press('Escape');
		expect(labels.length).toBe(23);
		for (const label of labels) {
			await menuButton.click();
			await menu.getByRole('link', { name: label, exact: true }).click();
			await expect(menu).toBeHidden();
			// The page itself, not a menu, is what a phone opens on.
			const heading = page.getByRole('heading', { level: 1, name: label, exact: true });
			await expect(heading).toBeVisible();
			expect((await heading.boundingBox())!.y).toBeLessThan(200);
			expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375);
		}

		await page.goto(page.url().replace(/commands$/, 'levels'));
		await page.getByRole('button', { name: 'Show More' }).click();
		await page.getByRole('button', { name: 'Show Less' }).click();
		await expect(page.getByRole('button', { name: 'Show More' })).toBeVisible();

		// Turning a tablet sideways brings the sidebar back, so the menu must not stay on top of it.
		await menuButton.click();
		await page.setViewportSize({ width: 1280, height: 800 });
		await expect(menu).toBeHidden();
		await expect(page.getByRole('navigation', { name: 'Server sections' })).toBeVisible();
	});

	test('connects an AI agent and disconnects it', async ({ page, request }) => {
		await page.goto('/app');
		await page.getByRole('link', { name: 'AI Agents' }).click();
		await expect(page.getByRole('heading', { name: 'AI Agents' })).toBeVisible();
		await expect(page.getByText('http://127.0.0.1:4173/mcp', { exact: true })).toBeVisible();
		await expect(page.getByText('No agents connected.')).toBeVisible();

		const callback = 'http://localhost:9/callback';
		const verifier = 'a-code-verifier-that-is-long-enough-for-the-spec-0123456789';
		const registered = await request.post('/oauth/register', { data: { client_name: 'Desk Agent', redirect_uris: [callback] } });
		const { client_id } = await registered.json();
		const query = new URLSearchParams({
			response_type: 'code',
			client_id,
			redirect_uri: callback,
			state: 'desk',
			code_challenge: createHash('sha256').update(verifier).digest('base64url'),
			code_challenge_method: 'S256'
		});
		// The button leads to Discord, which is outside this test, so stop there and answer for it.
		let discord = '';
		await page.route('**/oauth/authorize', async (route) => {
			const response = await route.fetch({ maxRedirects: 0 });
			discord = response.headers().location;
			await route.fulfill({ contentType: 'text/html', body: '<h1>Discord</h1>' });
		});
		await page.goto(`/oauth/authorize?${query}`);
		await expect(page.getByRole('heading', { name: 'Connect Desk Agent to SquirrelBot?' })).toBeVisible();
		await page.getByLabel('View settings only').check();
		await page.getByRole('button', { name: 'Continue with Discord' }).click();
		await expect(page.getByRole('heading', { name: 'Discord' })).toBeVisible();
		const state = new URL(discord).searchParams.get('state');
		const back = await page.request.get(`/auth/discord/callback?code=e2e&state=${state}`, { maxRedirects: 0 });
		const code = new URL(back.headers().location).searchParams.get('code') ?? '';
		const token = await request.post('/oauth/token', {
			form: { grant_type: 'authorization_code', code, client_id, redirect_uri: callback, code_verifier: verifier }
		});
		expect((await token.json()).scope).toBe('settings:read');

		await page.goto('/app/agents');
		await expect(page.getByText('Can only view settings')).toBeVisible();
		await page.getByRole('button', { name: 'Disconnect Desk Agent' }).click();
		await expect(page.getByText('Desk Agent is disconnected.')).toBeVisible();
		await expect(page.getByText('No agents connected.')).toBeVisible();
	});

	test('saves dashboard access roles', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('navigation', { name: 'Server sections' }).getByRole('link', { name: 'Dashboard Access' }).click();
		await page.getByRole('combobox', { name: 'Role', exact: true }).selectOption({ label: 'Mods' });
		await page.getByRole('button', { name: 'Add Role' }).click();
		await page.getByRole('button', { name: 'Save Access' }).click();
		await expect(page.getByText('Saved.')).toBeVisible();
		await expect(page.locator('.list').getByText('Mods')).toBeVisible();
		await page.reload();
		await expect(page.locator('.list').getByText('Mods')).toBeVisible();
		await expect(page.getByLabel('Role name', { exact: true })).toHaveValue('Moderator');
		await page.getByLabel('Role name', { exact: true }).fill('Night mods');
		await page.getByRole('button', { name: 'Create Role' }).click();
		await expect(page.getByText('Created Night mods.')).toBeVisible();
		await expect(page.locator('.list').getByText('Night mods')).toBeVisible();
		await page.reload();
		await expect(page.locator('.list').getByText('Night mods')).toBeVisible();
		await expect(page.getByLabel('Role name', { exact: true })).toHaveValue('Moderator');
	});

	test('saves the server profile', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('link', { name: 'Profile' }).click();
		await expect(page.getByText('squirrelbot', { exact: true })).toBeVisible();
		const form = page.locator('form');
		await expect(form).toHaveAttribute('method', 'post');
		await expect(form).toHaveAttribute('enctype', 'multipart/form-data');
		await page.getByLabel('Display name').fill('Canopy Guide');
		await page.getByRole('button', { name: 'Save Profile' }).click();
		await expect(page.getByText('Saved.')).toBeVisible();
		await expect(page.getByLabel('Display name')).toHaveValue('Canopy Guide');

		const png = Buffer.from(
			'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
			'base64'
		);
		const avatar = page.locator('input[name="avatar"]');
		await avatar.setInputFiles({
			name: 'avatar.png',
			mimeType: 'image/png',
			buffer: png
		});
		await expect(avatar).toHaveValue(/avatar\.png/);
		const posted = new Promise<{ type: string; body: string }>((resolve) => {
			page.route('**/api/guilds/*/profile', async (route) => {
				const req = route.request();
				if (req.method() !== 'POST') {
					await route.continue();
					return;
				}
				resolve({
					type: req.headers()['content-type'] ?? '',
					body: req.postDataBuffer()?.toString('latin1') ?? ''
				});
				await route.continue();
			});
		});
		await form.evaluate((node) => (node as HTMLFormElement).submit());
		const request = await posted;
		expect(request.type).toContain('multipart/form-data');
		expect(request.body).toContain('name="avatar"');
		expect(request.body).toContain('avatar.png');
	});

	test('saves welcome settings', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('link', { name: 'Welcome' }).click();
		await page.getByLabel('Mod role').selectOption({ label: 'Mods' });
		await page.getByLabel('Admin role').selectOption({ label: 'Admins' });
		await page.getByLabel('Welcome channel').selectOption({ label: '#general' });
		await page.getByLabel('Welcome message').fill('Hello {user}');
		await page.getByLabel('Leave channel').selectOption({ label: '#announcements' });
		await page.getByLabel('Leave message').fill('Goodbye {username}');
		await page.getByLabel('Custom command prefix').fill('?');
		await expect(page.getByLabel('Welcome on')).toBeChecked();
		const saveWelcome = page.getByRole('button', { name: 'Save Welcome' });
		await saveWelcome.click();
		await expect(page.getByText('Saved.')).toBeVisible();
		await page.reload();
		await expect(page.getByLabel('Custom command prefix')).toHaveValue('?');
		await expect(page.getByLabel('Welcome message')).toHaveValue('Hello {user}');
		await expect(page.getByLabel('Leave message')).toHaveValue('Goodbye {username}');
	});

	test('saves automod', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('link', { name: 'Automod' }).click();
		await expect(page.getByLabel('Check messages with AI')).toBeDisabled();
		await expect(page.getByText('This bot is not configured for AI-augmented auto-moderation.')).toBeVisible();
		await page.getByLabel('Automod is on').check();
		await page.getByLabel('Blocked words').fill('nope');
		await page.getByLabel('After deleting').selectOption({ label: 'Delete and warn' });
		await page.getByRole('button', { name: 'Save Automod' }).click();
		await expect(page.getByText('Automod saved.')).toBeVisible();
	});

	test('creates a log channel and saves logging', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('link', { name: 'Logging' }).click();
		await page.getByPlaceholder('Channel name').fill('mod-logs');
		await page.getByRole('button', { name: 'Create Channel' }).click();
		await expect(page.getByText(/Created #mod-logs/)).toBeVisible();
		await expect(page.getByLabel('Logging on')).toBeChecked();
		await page.getByRole('button', { name: 'Save Logging' }).click();
		await expect(page.getByText('Saved.')).toBeVisible();
		await page.getByLabel('Logging on').uncheck();
		await Promise.all([
			page.waitForResponse((res) => res.url().includes('/logging') && res.request().method() === 'PUT' && res.ok()),
			page.getByRole('button', { name: 'Save Logging' }).click()
		]);
		await page.reload();
		await expect(page.getByLabel('Logging on')).not.toBeChecked();
		await expect(page.getByText('Turn this on to record message and member events.')).toBeVisible();
		await page.getByLabel('Logging on').check();
		await Promise.all([
			page.waitForResponse((res) => res.url().includes('/logging') && res.request().method() === 'PUT' && res.ok()),
			page.getByRole('button', { name: 'Save Logging' }).click()
		]);
	});

	test('saves confession channels', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('link', { name: 'Confessions' }).click();
		await expect(page.getByLabel('Confessions on')).toBeChecked();
		await page.getByRole('button', { name: 'New Confession Room' }).click();
		await page.getByLabel('Room name').fill('General');
		const names = page.getByPlaceholder('Channel name');
		await names.nth(0).fill('confession-review');
		await page.getByRole('button', { name: 'Create Channel' }).nth(0).click();
		await expect(page.getByText(/Created #confession-review/)).toBeVisible();
		await names.nth(1).fill('confessions');
		await page.getByRole('button', { name: 'Create Channel' }).nth(1).click();
		await expect(page.getByText(/Created #confessions/)).toBeVisible();
		await page.getByRole('button', { name: 'Create Room' }).click();
		await expect(page.getByText('Saved.')).toBeVisible();
		await page.reload();
		await expect(page.getByText('General')).toBeVisible();
		await page.getByRole('button', { name: 'Edit' }).first().click();
		await expect(page.getByLabel('Review channel')).toHaveValue(/.+/);
		await expect(page.getByLabel('Confessions channel')).not.toHaveValue('');
	});

	test('saves support tickets and posts the panel', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('navigation', { name: 'Server sections' }).getByRole('link', { name: 'Support Tickets' }).click();
		const panel = page.getByRole('combobox', { name: /Panel channel/ });
		await panel.selectOption({ label: '#general' });
		await expect(panel.locator('option:checked')).toHaveText('#general');
		await page.getByLabel('Name', { exact: true }).fill('Help');
		await page.getByLabel('Purpose').fill('Tell us what you need.');
		await page.getByLabel('Category name').fill('tickets');
		await page.getByRole('button', { name: 'Create Category' }).click();
		await expect(page.getByText(/Created the tickets category/)).toBeVisible();
		await page.getByLabel('Transcript channel name').fill('ticket-logs');
		await page.getByRole('button', { name: 'Create Channel' }).nth(1).click();
		await expect(page.getByText(/Created #ticket-logs/)).toBeVisible();
		await expect(panel.locator('option:checked')).toHaveText('#general');
		await page.getByLabel('Support role').selectOption({ label: 'Mods' });
		await expect(page.getByLabel('Support tickets on')).toBeChecked();
		await page.getByRole('button', { name: 'Save and Post the Panel' }).click();
		await expect(page.getByText('Message posted.')).toBeVisible();
		await page.reload();
		await expect(page.getByRole('heading', { name: 'Support Tickets', exact: true })).toBeVisible();
		await expect(page.getByText(/deletes the ticket channel ten seconds later/)).toBeVisible();
		await expect(page.getByRole('combobox', { name: /Panel channel/ }).locator('option:checked')).toHaveText('#general');
		await expect(page.getByRole('combobox', { name: /Ticket category/ })).not.toHaveValue('');
		await expect(page.getByRole('combobox', { name: /Transcript channel/ })).not.toHaveValue('');
		await expect(page.getByRole('combobox', { name: /Support role/ })).toHaveValue(/.+/);
		await expect(page.getByRole('heading', { name: 'Open Tickets' })).toBeVisible();
		await expect(page.getByText('No open tickets.')).toBeVisible();
	});

	test('reorders ticket channels and refuses a blank name', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('navigation', { name: 'Server sections' }).getByRole('link', { name: 'Support Tickets' }).click();
		await page.getByLabel('Name', { exact: true }).fill('Billing');
		await page.getByLabel('Purpose').fill('Bills and refunds');
		await page.getByRole('button', { name: 'Add a Ticket Channel' }).click();
		await page.getByLabel('Name', { exact: true }).nth(1).fill('Account help');
		await page.getByLabel('Purpose').nth(1).fill('Login and access');
		await page.getByRole('button', { name: 'Move Up' }).nth(1).click();
		await page.getByRole('button', { name: 'Save Tickets' }).click();
		await expect(page.getByText('Saved. Support tickets updated.')).toBeVisible();
		await page.reload();
		await expect(page.getByLabel('Name', { exact: true }).nth(0)).toHaveValue('Account help');
		await expect(page.getByLabel('Name', { exact: true }).nth(1)).toHaveValue('Billing');
		await page.getByLabel('Name', { exact: true }).nth(0).fill('   ');
		await page.getByRole('button', { name: 'Save Tickets' }).click();
		await expect(page.getByText('Name the ticket channel.')).toBeVisible();
		await page.reload();
		await expect(page.getByLabel('Name', { exact: true }).nth(0)).toHaveValue('Account help');
	});

	test('shows a named open ticket and leaves an older ticket unlabeled', async ({ page }) => {
		await page.route('**/api/guilds/*/tickets', async (route) => {
			if (route.request().method() !== 'GET') {
				await route.continue();
				return;
			}
			await route.fulfill({
				json: {
					open: [
						{
							id: 11,
							number: 4,
							openerId: '1',
							openerName: 'Acorn',
							subject: 'Map pin',
							body: 'The pin is missing.',
							status: 'open',
							channelId: '',
							claimerId: '',
							claimerName: '',
							closedById: '',
							closedByName: '',
							closeReason: '',
							transcript: '',
							channelName: 'Billing',
							channelPurpose: 'Bills and refunds',
							createdAt: '2026-12-01T12:00:00Z'
						}
					],
					closed: [
						{
							id: 10,
							number: 3,
							openerId: '2',
							openerName: 'Fern',
							subject: 'Old request',
							body: 'This ticket predates ticket channels.',
							status: 'closed',
							channelId: '',
							claimerId: '',
							claimerName: '',
							closedById: '',
							closedByName: '',
							closeReason: '',
							transcript: '',
							channelName: '',
							channelPurpose: '',
							createdAt: '2026-11-01T12:00:00Z',
							closedAt: '2026-11-01T13:00:00Z'
						}
					]
				}
			});
		});
		await openGuild(page);
		await page.getByRole('navigation', { name: 'Server sections' }).getByRole('link', { name: 'Support Tickets' }).click();
		await expect(page.getByRole('heading', { name: 'Ticket 4: Map pin' })).toBeVisible();
		await expect(page.getByText('Billing: Bills and refunds')).toBeVisible();
		const closed = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Closed Tickets' }) });
		await expect(closed.getByRole('heading', { name: 'Ticket 3: Old request' })).toBeVisible();
		await expect(closed).not.toContainText('Billing');
	});

	test('saves the starboard', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('link', { name: 'Starboard' }).click();
		await page.getByLabel('Starboard channel').selectOption({ label: '#announcements' });
		await page.getByLabel('Stars required').fill('4');
		await page.getByRole('button', { name: 'Save Starboard' }).click();
		await expect(page.getByText('Saved.')).toBeVisible();
	});

	test('sets up channel locks', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('link', { name: 'Channel Locks' }).click();
		await expect(page.getByRole('heading', { name: 'Channel Locks', exact: true })).toBeVisible();
		const on = page.getByRole('checkbox', { name: 'Channel locks on' });
		await expect(on).not.toBeChecked();
		await on.check();
		await page.getByRole('button', { name: 'Save Channel Locks' }).click();
		await expect(page.getByText('Saved. Choose an archive category')).toBeVisible();
		await page.getByLabel('Allowed roles').selectOption({ label: 'Mods' });
		await page.getByLabel('Category name').fill('archive');
		await page.getByRole('button', { name: 'Create Category' }).click();
		await expect(page.getByLabel('Archive category').locator('option:checked')).toHaveText('archive');
		await page.getByRole('button', { name: 'Save Channel Locks' }).click();
		await expect(page.getByText('Saved. Channel locks updated.')).toBeVisible();
		await page.reload();
		await expect(on).toBeChecked();
		await expect(page.getByLabel('Archive category').locator('option:checked')).toHaveText('archive');
		await expect(page.getByLabel('Allowed roles').locator('option:checked')).toHaveText('Mods');
	});

	test('sets up mutes', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('link', { name: 'Mutes' }).click();
		await expect(page.getByRole('heading', { name: 'Mutes', exact: true })).toBeVisible();
		const on = page.getByRole('checkbox', { name: 'Mutes on' });
		await expect(on).not.toBeChecked();
		await on.check();
		await page.getByRole('button', { name: 'Save Mutes' }).click();
		await expect(page.getByText('Saved. Choose a Muted role')).toBeVisible();
		await page.getByRole('button', { name: 'Create Role' }).click();
		await expect(page.getByLabel('Muted role').locator('option:checked')).toHaveText('Muted');
		await page.getByRole('button', { name: 'Save Mutes' }).click();
		await expect(page.getByText('Saved. Mutes updated.')).toBeVisible();
		await page.reload();
		await expect(on).toBeChecked();
		await expect(page.getByLabel('Muted role').locator('option:checked')).toHaveText('Muted');
	});

	test('sets up release notes', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('link', { name: 'Release Notes' }).click();
		await expect(page.getByRole('heading', { name: 'Release Notes', exact: true })).toBeVisible();
		const on = page.getByRole('checkbox', { name: 'Release notes on' });
		await expect(on).not.toBeChecked();
		await on.check();
		await page.getByRole('button', { name: 'Save Release Notes' }).click();
		await expect(page.getByText('Saved. Choose a channel')).toBeVisible();
		await page.getByLabel('Release notes channel').selectOption({ label: '#announcements' });
		await page.getByLabel('Role to ping').selectOption({ label: 'Members' });
		await page.getByRole('button', { name: 'Save Release Notes' }).click();
		await expect(page.getByText('Saved. Release notes updated.')).toBeVisible();
		await page.reload();
		await expect(on).toBeChecked();
		await expect(page.getByLabel('Release notes channel').locator('option:checked')).toHaveText('#announcements');
		await expect(page.getByLabel('Role to ping').locator('option:checked')).toHaveText('Members');
		await on.uncheck();
		await page.getByRole('button', { name: 'Save Release Notes' }).click();
		await expect(page.getByText('Saved. Release notes updated.')).toBeVisible();
	});

	test('saves levels', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('link', { name: 'Levels' }).click();
		await expect(page.getByRole('heading', { name: 'Levels', exact: true })).toBeVisible();
		await page.getByRole('checkbox', { name: 'Levels on' }).check();
		await page.getByRole('button', { name: 'Save Levels' }).click();
		await expect(page.getByText('Saved.')).toBeVisible();
	});

	test('saves a command script', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('link', { name: 'Commands' }).click();
		// The assistant leads the page; the hand editor starts collapsed.
		await expect(page.getByLabel('Name', { exact: true })).toBeHidden();
		await page.getByRole('heading', { name: 'Script Editor' }).click();
		await page.getByLabel('Name', { exact: true }).fill('hello');
		await page.getByLabel('Script').fill('return "hello"');
		await page.getByLabel('Roles this command may change').selectOption({ label: 'Members' });
		await page.getByRole('button', { name: 'Save Command' }).click();
		await expect(page.getByText('Saved.')).toBeVisible();
		await expect(page.locator('[data-command="hello"]')).toContainText('?hello');
	});

	test('the script editor highlights and completes Lua', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('link', { name: 'Commands' }).click();
		await expect(page.locator('[data-lua="example"] .tok-keyword').first()).toHaveText('if');
		await expect(page.locator('[data-lua="example"] .tok-builtin').first()).toHaveText('args');
		await page.getByRole('heading', { name: 'Script Editor' }).click();
		const editor = page.getByRole('combobox', { name: 'Script' });
		await editor.click();
		await page.keyboard.type('rep');
		const list = page.getByRole('listbox', { name: 'Suggestions' });
		await expect(list.getByRole('option').first()).toContainText('reply');
		await page.keyboard.press('Enter');
		await expect(editor).toHaveValue('reply()');
		await page.keyboard.type('author.dis');
		await expect(list.getByRole('option')).toHaveCount(1);
		await expect(list.getByRole('option')).toContainText('displayName');
		await page.keyboard.press('Tab');
		await expect(editor).toHaveValue('reply(author.displayName)');
		await expect(list).toBeHidden();
		await page.keyboard.press('End');
		await page.keyboard.press('Enter');
		await page.keyboard.type('if x then');
		await page.keyboard.press('Escape');
		await page.keyboard.press('Enter');
		await expect(editor).toHaveValue('reply(author.displayName)\nif x then\n  ');
		await page.keyboard.type('"au');
		await expect(list).toBeHidden();
	});

	test('the script assistant writes, checks, and compacts', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('link', { name: 'Commands' }).click();
		const assistant = page.locator('[data-assistant]');
		await expect(assistant.getByRole('heading', { name: 'Script Assistant' })).toBeVisible();
		const model = assistant.getByLabel('Model');
		await expect(model.locator('option')).toHaveText(['Qwen3.5 397B (best quality)', 'DeepSeek V4.1 Flash (fast)', 'gpt-oss 120B']);
		await model.selectOption({ label: 'DeepSeek V4.1 Flash (fast)' });
		await expect(assistant.locator('[data-tokens]')).toContainText('~');

		const box = assistant.getByLabel('Message the assistant');
		await box.fill('Make !coinflip that says heads or tails');
		await box.press('Enter');
		const answer = assistant.locator('[data-role="assistant"]').last();
		// The fake model's first script uses table.unpack; the checker sends it back and the fix comes through.
		await expect(answer).toContainText('Checked: no problems found (fixed automatically)');
		await expect(answer.locator('pre')).not.toContainText('table.unpack');
		await expect(assistant.locator('[data-tokens]')).toContainText('3.3k / 131k tokens');
		await expect(assistant.locator('[data-tokens]')).toContainText('Used this chat: 6.5k tokens');

		await answer.getByRole('button', { name: 'Use this script' }).click();
		await expect(page.getByRole('combobox', { name: 'Script' })).toHaveValue(/math\.random\(1, 2\)/);

		await box.fill('Can it ban people?');
		await box.press('Enter');
		await expect(assistant.locator('[data-role="assistant"]')).toHaveCount(2);
		await assistant.getByLabel('Chat options').click();
		await assistant.getByRole('button', { name: 'Compact chat' }).click();
		await expect(assistant).toContainText('Compacted notes');
		await expect(assistant.locator('[data-role]')).toHaveCount(2);
		await expect(assistant.getByRole('status')).toContainText('Compacted about');
	});

	test('use & save puts a suggestion in a new command', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('link', { name: 'Commands' }).click();
		const assistant = page.locator('[data-assistant]');
		const box = assistant.getByLabel('Message the assistant');
		await box.fill('Make !coinflip that says heads or tails');
		await box.press('Enter');
		const answer = assistant.locator('[data-role="assistant"]').last();
		await expect(answer).toContainText('Checked: no problems found');

		// With no name yet, nothing saves: the editor opens and asks for one.
		await page.getByLabel('Name', { exact: true }).evaluate((el) => el.closest('details')?.removeAttribute('open'));
		await answer.getByRole('button', { name: 'Use & save' }).click();
		await expect(page.getByLabel('Name', { exact: true })).toBeVisible();
		await expect(page.getByRole('status').filter({ hasText: /then save/ })).toBeVisible();
		await expect(page.getByRole('combobox', { name: 'Script' })).toHaveValue(/math\.random\(1, 2\)/);

		await page.getByLabel('Name', { exact: true }).fill('flipsave');
		await answer.getByRole('button', { name: 'Use & save' }).click();
		await expect(page.getByText('Saved.')).toBeVisible();
		await expect(page.locator('[data-command="flipsave"]')).toContainText('?flipsave');
	});

	test('edit opens a broken command in the assistant to troubleshoot', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('link', { name: 'Commands' }).click();
		// A generated script that calls an API commands do not have saves, then fails at run time.
		await page.getByRole('heading', { name: 'Script Editor' }).click();
		await page.getByLabel('Name', { exact: true }).fill('broken');
		await page.getByLabel('Script').fill('sendMessage(channelId, "hi")');
		await page.getByRole('button', { name: 'Save Command' }).click();
		const row = page.locator('[data-command="broken"]');
		await expect(row).toContainText('?broken');

		await row.getByRole('button', { name: 'Edit' }).click();
		await expect(page.locator('[data-editor]')).toContainText('Editing ?broken');
		await expect(row).toContainText('Editing');
		const panel = page.locator('[data-troubleshoot]');
		await expect(panel).toContainText('Test ?broken with arguments');
		const diagnosis = panel.locator('[data-diagnosis]');
		await expect(diagnosis).toContainText('sendMessage does not exist');
		await expect(diagnosis).toContainText('Test run failed');

		await page.locator('[data-assistant]').getByRole('button', { name: 'Find and fix the problem' }).click();
		const answer = page.locator('[data-assistant] [data-role="assistant"]').last();
		await expect(answer).toContainText('Found it');
		await answer.getByRole('button', { name: 'Use this script' }).click();
		await expect(page.getByRole('combobox', { name: 'Script' })).toHaveValue(/reply\("hi"\)/);
		// The fix is tested again right away.
		await expect(diagnosis).toContainText('Checker: no problems found');
		await expect(diagnosis).toContainText('Replied: "hi"');

		await panel.getByLabel('Test ?broken with arguments').fill('one two');
		await panel.getByRole('button', { name: 'Run test' }).click();
		await expect(diagnosis).toContainText('Test run with "one two"');

		await page.getByRole('button', { name: 'Update Command' }).click();
		await expect(page.getByText('Saved.')).toBeVisible();
		await expect(panel).toBeHidden();
	});

	test('sends an announcement and fills a template', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('link', { name: 'Announcements' }).click();
		await expect(page.getByLabel('Announcements on')).toBeChecked();
		await page.getByLabel('Announcements on').uncheck();
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByText('Saved. Announcements updated.')).toBeVisible();
		await page.reload();
		await expect(page.getByLabel('Announcements on')).not.toBeChecked();
		await page.getByLabel('Announcements on').check();
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByText('Saved. Announcements updated.')).toBeVisible();
		const publish = page.locator('form').first();
		await publish.getByLabel('Title').fill('Canopy night');
		await publish.getByLabel('Body').fill('The canopy is open.');
		await publish.getByRole('button', { name: 'Send Now' }).click();
		await expect(page.getByText('Sent.')).toBeVisible();
		await expect(page.getByText('Canopy night')).toBeVisible();

		const template = page.locator('form').nth(1);
		await template.getByLabel('Name', { exact: true }).fill('Outage');
		await template.getByLabel('Title').fill('{{ server }} downtime');
		await template.getByLabel('Body').fill('{{ server }} pauses at {{ when }}. Posted by {{ author }}.');
		await template.getByRole('button', { name: 'Save Template' }).click();
		await expect(page.getByText('Template saved.')).toBeVisible();
		await page.getByLabel('Values for the next use').fill('when=Tonight');
		await page.getByRole('button', { name: 'Use', exact: true }).click();
		await expect(page.getByText('Filled from the template. Send it when it looks right.')).toBeVisible();
		await expect(publish.getByLabel('Title')).toHaveValue('Canopy downtime');
		await expect(publish.getByLabel('Body')).toHaveValue('Canopy pauses at Tonight. Posted by Acorn.');
	});

	test('grants and ends admin firecall access', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('navigation', { name: 'Server sections' }).getByRole('link', { name: 'Admin Firecall Access' }).click();
		const allow = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Allowlist' }) });
		await expect(allow.getByLabel('Admin firecall on')).toBeChecked();
		await allow.getByLabel('Role').selectOption({ label: 'Mods' });
		await allow.getByRole('button', { name: 'Add Role' }).click();
		await allow.getByRole('button', { name: 'Save Allowlist' }).click();
		await expect(page.getByText('Allowlist saved.')).toBeVisible();

		const grant = page.locator('form').filter({ has: page.getByRole('heading', { name: 'Grant' }) });
		await page.getByRole('combobox', { name: 'Find a member' }).click();
		await page.getByRole('option', { name: 'Fern' }).click();
		await grant.getByLabel('Role').selectOption({ label: 'Mods' });
		await grant.getByLabel('Reason').fill('Covering the night shift');
		await grant.getByRole('button', { name: 'Grant Role' }).click();
		await expect(page.getByText('Granted to Fern.')).toBeVisible();
		await page.getByRole('button', { name: 'End Now' }).click();
		await expect(page.getByRole('button', { name: 'End Now' })).toHaveCount(0);
		await expect(page.getByText('revoked')).toBeVisible();
	});

	test('saves the application and posts the message', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('link', { name: 'Server Application' }).click();
		await expect(page.getByLabel('Server application on')).toBeChecked();
		await expect(page.getByLabel('Minimum age')).toHaveValue('18');
		await page.getByLabel('Kick people who miss the deadline').check();
		await page.getByLabel('Minimum age').fill('21');
		await page.getByRole('button', { name: 'Add Question' }).click();
		await page.getByPlaceholder('Question').fill('Where did you find us?');
		await page.getByRole('button', { name: 'Save Application' }).click();
		await expect(page.getByText('Saved.')).toBeVisible();
		await page.reload();
		await expect(page.getByLabel('Minimum age')).toHaveValue('21');
		await page.getByRole('button', { name: 'Post Message' }).click();
		await expect(page.getByText('Message posted.')).toBeVisible();
	});

	test('reviews a waiting application from the queue', async ({ page }) => {
		const member = {
			userId: '444444444444444491',
			userName: 'Maple',
			joinedAt: '2026-12-01T00:00:00Z',
			deadlineAt: '2026-12-02T00:00:00Z',
			status: 'review'
		};
		let decided = '';
		await page.route('**/api/guilds/*/gate/members', (route) =>
			route.fulfill({ json: { pending: decided ? [] : [member], recent: [] } })
		);
		await page.route(`**/api/guilds/*/gate/members/${member.userId}`, (route) =>
			route.fulfill({
				json: {
					...member,
					postFound: true,
					answers: [
						{ question: 'What is your age?', answer: '30' },
						{ question: 'Where did you find us?', answer: 'A friend' }
					]
				}
			})
		);
		await page.route(`**/api/guilds/*/gate/members/${member.userId}/review`, (route) => {
			decided = route.request().postDataJSON().action;
			return route.fulfill({ json: { message: decided === 'reject' ? 'Rejected. They were removed.' : 'Approved.' } });
		});
		await openGuild(page);
		await page.getByRole('link', { name: 'Server Application' }).click();
		const open = page.getByRole('button', { name: /Maple/ });
		await expect(open).toHaveAttribute('aria-expanded', 'false');
		await open.click();
		await expect(open).toHaveAttribute('aria-expanded', 'true');
		await expect(page.getByText('Where did you find us?')).toBeVisible();
		await expect(page.getByText('A friend')).toBeVisible();
		await page.getByRole('button', { name: 'Reject', exact: true }).click();
		await expect(page.getByText('Rejecting removes them from the server.')).toBeVisible();
		await page.getByRole('button', { name: 'Cancel' }).click();
		await page.getByRole('button', { name: 'Reject and Remove' }).waitFor({ state: 'detached' });
		await page.getByRole('button', { name: 'Reject', exact: true }).click();
		await page.getByRole('button', { name: 'Reject and Remove' }).click();
		await expect(page.getByText('Maple: Rejected. They were removed.')).toBeVisible();
		expect(decided).toBe('reject');
		await expect(page.getByText('Nobody is waiting.')).toBeVisible();
	});

	test('adds a reaction role', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('link', { name: 'Reaction Roles' }).click();
		await expect(page.getByLabel('Reaction roles on')).toBeChecked();
		await page.getByLabel('Reaction roles on').uncheck();
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByText('Saved. Reaction roles updated.')).toBeVisible();
		await page.reload();
		await expect(page.getByLabel('Reaction roles on')).not.toBeChecked();
		await page.getByLabel('Reaction roles on').check();
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByText('Saved. Reaction roles updated.')).toBeVisible();
		await page.getByRole('button', { name: 'New Role Set' }).click();
		await page.getByPlaceholder('Channel name').fill('pick-roles');
		await page.getByRole('button', { name: 'Create Channel' }).click();
		await expect(page.getByText(/Created #pick-roles/)).toBeVisible();
		await page.getByLabel('Message', { exact: true }).fill('Pick your **DM** preference.');
		await page.getByLabel('Send as an embed').check();
		await page.getByLabel('Embed title', { exact: true }).fill('Communication');
		await page.getByLabel('Allowed roles').selectOption({ label: 'Members' });
		await page.getByRole('button', { name: 'Save and Post' }).click();
		await expect(page.getByText('Saved. SquirrelBot posted the roles message.')).toBeVisible();
		await expect(page.getByRole('heading', { name: 'Edit Role Set' })).toBeVisible();
		await expect(page.getByText('#pick-roles · 0 of 20 reactions')).toBeVisible();
		await page.getByPlaceholder('Role name').fill('Helpers');
		await page.getByRole('button', { name: 'Create Role' }).click();
		await expect(page.getByText('Created Helpers.')).toBeVisible();
		const emojiField = page.getByRole('combobox', { name: 'Emoji' });
		await page.locator('.emoji-field').getByRole('button', { name: 'Emoji Picker' }).click();
		const picker = page.getByRole('dialog', { name: 'Emoji Picker' });
		await picker.getByRole('textbox', { name: 'Search emojis' }).fill('rofl');
		await picker.getByRole('button', { name: 'rofl', exact: true }).click();
		await expect(picker).toBeHidden();
		await expect(emojiField).toHaveValue('🤣');
		await emojiField.fill(':flag_ca:');
		await expect(emojiField).toHaveValue('🇨🇦');
		await page.mouse.move(0, 0);
		await emojiField.fill(':joy');
		await expect(page.getByRole('option', { name: ':joy:' })).toBeVisible();
		await emojiField.press('Enter');
		await expect(emojiField).toHaveValue('😂');
		await emojiField.fill(':ac');
		await page.getByRole('option', { name: ':acorn:' }).click();
		await expect(emojiField).toHaveValue(/^acorn:\d{17,20}$/);
		await emojiField.fill('🔥');
		await page.getByRole('button', { name: 'Add Reaction Role' }).click();
		await expect(page.getByText('Saved. The bot posted the reaction.')).toBeVisible();
		await expect(page.getByText('#pick-roles · 1 of 20 reactions')).toBeVisible();
		await expect(page.getByText('🔥 · Helpers')).toBeVisible();
		await page.getByRole('button', { name: 'Close' }).click();
		await page.getByRole('button', { name: 'New Role Set' }).click();
		await expect(page.getByRole('heading', { name: 'New Role Set' })).toBeVisible();
		await page.getByRole('button', { name: 'Save and Post' }).click();
		await expect(page.getByText('Pick a channel for this role set.')).toBeVisible();
	});

	test('shows the firecall case', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('link', { name: 'Moderation Log' }).click();
		await expect(page.getByText('#1 escalate')).toBeVisible();
		await expect(page.getByText('#2 deescalate')).toBeVisible();
		await expect(page.getByText('Fern').first()).toBeVisible();
	});

	test('schedules a timed channel purge', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('navigation', { name: 'Server sections' }).getByRole('link', { name: 'Timed Channel Purge' }).click();
		await expect(page.getByRole('heading', { name: 'Timed Channel Purge', exact: true })).toBeVisible();
		await page.getByLabel('Timed purge on').check();
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByText('Saved. Timed purge updated.')).toBeVisible();
		const createForm = page.locator('form').first();
		await createForm.getByLabel('Channel').selectOption({ label: '#general' });
		await createForm.getByLabel('Interval').selectOption({ label: '1 hour' });
		await page.getByRole('button', { name: 'Save Schedule' }).click();
		await expect(page.getByText('Saved. Schedule updated.')).toBeVisible();
		const row = page.locator('li').filter({ hasText: '#general' });
		await expect(row.getByText('1 hour')).toBeVisible();
		await expect(page.getByText(/Deleted \d+ messages/)).toHaveCount(0);
		await row.getByRole('button', { name: 'Edit' }).click();
		await expect(createForm.getByLabel('Interval')).toHaveValue('1h');
		await expect(createForm.locator('option:checked').first()).toHaveText('#general');
		await row.getByLabel('Interval').selectOption({ label: '4 hours' });
		await expect(createForm.getByLabel('Interval')).toHaveValue('1h');
		await row.getByRole('button', { name: 'Update Schedule' }).click();
		await expect(row.getByText('Saved. Schedule updated.')).toBeVisible();
		await expect(row.getByText('4 hours')).toBeVisible();
		await expect(createForm.getByLabel('Interval')).toHaveValue('1h');
		await expect(createForm.locator('option:checked').first()).toHaveText('#general');
		await createForm.getByLabel('Channel').selectOption({ label: '#announcements' });
		await createForm.getByLabel('Interval').selectOption({ label: 'Custom' });
		await expect(createForm.getByText('The shortest schedule is once a minute')).toBeVisible();
		await createForm.getByLabel('Cron schedule').fill('0 0 1 1 *');
		await expect(createForm.getByText('a custom schedule has to run at least once every 30 days')).toBeVisible();
		await createForm.getByLabel('Cron schedule').fill('* * * * *');
		await expect(createForm.getByText('First wipes after you save, in your local time:')).toBeVisible();
		await createForm.getByRole('button', { name: 'Save Schedule' }).click();
		await expect(page.getByText('Saved. Schedule updated.')).toBeVisible();
		const custom = page.locator('li').filter({ hasText: '#announcements' });
		await expect(custom.getByText('* * * * *')).toBeVisible();
		await expect(custom.getByText('After that:')).toBeVisible();
		await expect(row.getByRole('button', { name: 'Remove' })).toBeVisible();
	});

	test('sets a thread cleanup rule', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('navigation', { name: 'Server sections' }).getByRole('link', { name: 'Thread Cleanup' }).click();
		await expect(page.getByRole('heading', { name: 'Thread Cleanup', exact: true })).toBeVisible();
		await expect(page.getByLabel('Thread cleanup on')).toBeChecked();
		const save = page.getByRole('button', { name: 'Save Rule' });
		await page.getByLabel('Channel or forum').selectOption({ label: '#general' });
		await page.getByLabel('Idle for').selectOption({ label: '14 days' });
		await page.getByLabel('Then').selectOption({ label: 'Close' });
		await expect(page.getByText('only moderators can reopen it')).toBeVisible();
		await save.click();
		await expect(page.getByText('Saved. Rule updated.')).toBeVisible();
		const row = page.locator('li').filter({ hasText: '#general' });
		await expect(row).toContainText('close after 14 days idle');

		await row.getByRole('button', { name: 'Edit' }).click();
		await expect(page.getByLabel('Idle for')).toHaveValue('14d');
		await page.getByLabel('Idle for').selectOption({ label: 'Custom' });
		await page.getByLabel('Custom idle time').fill('5m');
		await page.getByLabel('Then').selectOption({ label: 'Delete' });
		await expect(save).toBeDisabled();
		await page.getByLabel("I understand deleted threads can't be recovered").check();
		await save.click();
		await expect(page.getByText('Choose an idle time from 1 hour to 365 days.')).toBeVisible();
		await page.getByLabel('Custom idle time').fill('36h');
		await save.click();
		await expect(row).toContainText('delete after 36 hours idle');
		await expect(row).toContainText('Remove this rule before then to call it off.');

		await page.getByLabel('Thread cleanup on').uncheck();
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(row).toContainText('Paused');
		await page.getByLabel('Thread cleanup on').check();
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(row).toContainText('First check:');
		await row.getByRole('button', { name: 'Remove' }).click();
		await expect(page.getByText('Saved. Rule removed.')).toBeVisible();
		await expect(row).toHaveCount(0);
	});

	test('sets a message lifetime', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('navigation', { name: 'Server sections' }).getByRole('link', { name: 'Timed Channel Purge' }).click();
		await expect(page.getByRole('heading', { name: 'Message Lifetime' })).toBeVisible();
		const form = page.locator('form').filter({ has: page.getByRole('button', { name: 'Save Lifetime' }) });
		await form.getByLabel('Channel').selectOption({ label: '#general' });
		await form.getByLabel('Messages last').selectOption({ label: '15 minutes' });
		await form.getByRole('button', { name: 'Save Lifetime' }).click();
		await expect(page.getByText('Saved. Message lifetime updated.')).toBeVisible();
		const row = page.locator('li').filter({ hasText: 'messages last 15 minutes' });
		await expect(row).toContainText('#general');
		await row.getByRole('button', { name: 'Remove' }).click();
		await expect(page.getByText('Saved. Message lifetime removed.')).toBeVisible();
		await expect(page.locator('li').filter({ hasText: 'messages last' })).toHaveCount(0);
	});

	test('sets self-destructing posts', async ({ page }) => {
		await openGuild(page);
		await page.getByRole('navigation', { name: 'Server sections' }).getByRole('link', { name: 'Timed Channel Purge' }).click();
		await expect(page.getByRole('heading', { name: 'Self-Destructing Posts' })).toBeVisible();
		const form = page.locator('form').filter({ has: page.getByRole('button', { name: 'Save Timer' }) });
		await form.getByLabel('Channel').selectOption({ label: '#general' });
		await form.getByLabel('Self-destruct after').selectOption({ label: '4 hours' });
		await form.getByRole('button', { name: 'Save Timer' }).click();
		await expect(page.getByText('Saved. Self-destruct timer updated.')).toBeVisible();
		const row = page.locator('li').filter({ hasText: 'posts self-destruct after 4 hours' });
		await expect(row).toContainText('#general');
		await expect(row).toContainText('Waiting: 0.');
		await expect(row).toContainText('Posts from before you saved self-destruct at');
		await row.getByRole('button', { name: 'Remove' }).click();
		await expect(page.getByText('Saved. Self-destruct timer removed.')).toBeVisible();
		await expect(page.locator('li').filter({ hasText: 'posts self-destruct after' })).toHaveCount(0);
	});

	test('saves an introduction template', async ({ page }) => {
		const template = readFileSync(new URL('../../server-intro-example.md', import.meta.url), 'utf8');
		await openGuild(page);
		await page.getByRole('navigation', { name: 'Server sections' }).getByRole('link', { name: 'Introductions' }).click();
		await expect(page.getByRole('heading', { name: 'Introductions', exact: true })).toBeVisible();
		await expect(page).toHaveTitle('Introductions · SquirrelBot');
		await expect(page.getByText('Markdown sets the formatting. Liquid fills in the words.')).toBeVisible();
		await expect(page.getByText('posts the field name and asks the member for that name.')).toBeVisible();
		await expect(page.getByText('mentions the member and is not a question.')).toBeVisible();
		await expect(page.locator('[data-liquid="example"]')).toContainText('{{ "About Me" | ask: "about" | multiline }}');
		await expect(page.locator('[data-liquid="example"] .tok-string', { hasText: '"About Me"' })).toBeVisible();
		await expect(page.locator('[data-liquid="example"] .tok-filter', { hasText: 'multiline' }).first()).toBeVisible();
		await expect(page.locator('#main')).toHaveClass(/max-w-6xl/);
		const enabled = page.getByLabel('Introductions on');
		await enabled.check();
		await page.getByLabel('Channel name').fill('member-intros');
		await page.getByLabel('Template').fill(template);
		await expect(page.locator('.liquid-editor .tok-string', { hasText: '"About Me"' })).toBeVisible();
		await expect(page.locator('.liquid-editor .tok-variable', { hasText: 'username' })).toBeVisible();
		const metrics = await page.locator('.liquid-editor').evaluate((editor) => {
			const pre = editor.querySelector('pre');
			const area = editor.querySelector('textarea');
			if (!pre || !area) return null;
			const ps = getComputedStyle(pre);
			const as = getComputedStyle(area);
			return {
				prePad: ps.padding,
				areaPad: as.padding,
				preFont: ps.font,
				areaFont: as.font,
				preLine: ps.lineHeight,
				areaLine: as.lineHeight
			};
		});
		expect(metrics?.prePad).toBe(metrics?.areaPad);
		expect(metrics?.preFont).toBe(metrics?.areaFont);
		expect(metrics?.preLine).toBe(metrics?.areaLine);
		await page.getByRole('button', { name: 'Save Introductions' }).click();
		await expect(page.getByText('Saved. Introductions updated.')).toBeVisible();
		await expect(enabled).toBeChecked();

		await page.getByLabel('Template').fill('');
		await page.getByRole('button', { name: 'Save Introductions' }).click();
		await expect(page.getByText('Add a template.')).toBeVisible();
		await expect(enabled).toBeChecked();
	});

	test('help in the dashboard footer opens the public page', async ({ page }) => {
		await page.goto('/app');
		await page.getByRole('link', { name: 'Help', exact: true }).click();
		await expect(page).toHaveURL(/\/help$/);
		await expect(page.getByRole('heading', { level: 1, name: 'Help' })).toBeVisible();
		await expect(page.locator('.help-topics').getByRole('link', { name: 'Starboard' })).toBeVisible();
	});

	test('signs out', async ({ page }) => {
		await page.goto('/app');
		await page.getByRole('button', { name: 'Sign Out' }).click();
		await expect(page).toHaveURL(/\/$/);
		await expect(page.getByRole('link', { name: 'Continue with Discord' })).toBeVisible();
	});
});

async function openGuild(page: import('@playwright/test').Page) {
	await page.goto('/app');
	await page.getByRole('link', { name: 'Canopy' }).click();
	await expect(page.getByRole('heading', { name: 'Overview' })).toBeVisible();
}
