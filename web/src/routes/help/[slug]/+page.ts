import { openGuidePage } from '#lib/guide';
import { helpGuide } from '#lib/help';

export function load({ params }) {
	return openGuidePage(helpGuide, params.slug, 'That page is not in Help.');
}
