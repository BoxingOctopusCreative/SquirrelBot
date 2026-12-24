import { error } from '@sveltejs/kit';
import type { HelpFunction } from '#lib/help';

/** One page of a guide, at root/slug. */
export type GuidePage = {
	slug: string;
	title: string;
	intro: string;
	functions: HelpFunction[];
};

/** A set of pages with an overview at root: Help and the Developer Guide. */
export type Guide = {
	title: string;
	root: string;
	intro: string;
	pages: GuidePage[];
};

export function guideHref(guide: Guide, slug = ''): string {
	return slug === '' ? guide.root : `${guide.root}/${slug}`;
}

/** Finds the page for a route, with the ones before and after it. An unknown slug is a 404 that says missing. */
export function openGuidePage(guide: Guide, slug: string, missing: string): { current: GuidePage; previous?: GuidePage; next?: GuidePage } {
	const index = guide.pages.findIndex((page) => page.slug === slug);
	if (index < 0) error(404, missing);
	return { current: guide.pages[index], previous: guide.pages[index - 1], next: guide.pages[index + 1] };
}
