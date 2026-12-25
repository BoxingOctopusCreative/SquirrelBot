import { developerGuide } from '#lib/developer';
import { guideHref, type Guide } from '#lib/guide';
import { helpGuide } from '#lib/help';

/** What a public page shows when its link is posted somewhere, such as Discord. */
export type LinkPreview = { path: string; title: string; description: string };

function guidePreviews(guide: Guide): LinkPreview[] {
	return [
		{ path: guide.root, title: guide.title, description: guide.intro },
		...guide.pages.map((page) => ({
			path: guideHref(guide, page.slug),
			title: `${page.title} - ${guide.title}`,
			description: page.intro
		}))
	];
}

/**
 * Every public page has to be listed. The server answers 404 for a page that is not here, and
 * builds the sitemap from this list. The first one is also used for every path that is not listed, such as the dashboard.
 */
export const linkPreviews: LinkPreview[] = [
	{
		path: '/',
		title: 'SquirrelBot',
		description:
			'Moderation Without Enshittification. An open-source, self-hostable Discord bot for moderation, automod, welcomes, levels, support tickets, and custom commands.'
	},
	{
		path: '/about',
		title: 'About',
		description: 'Why SquirrelBot exists: one open-source, self-hostable Discord bot in place of many, with no paywalls.'
	},
	...guidePreviews(helpGuide),
	...guidePreviews(developerGuide),
	{ path: '/terms', title: 'Terms of Service', description: 'The terms for using the SquirrelBot bot and dashboard.' },
	{
		path: '/privacy',
		title: 'Privacy Policy',
		description: 'What information SquirrelBot handles when you sign in to the dashboard or use the bot on a server.'
	}
];
