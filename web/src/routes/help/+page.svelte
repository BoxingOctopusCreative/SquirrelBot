<script lang="ts">
	import { afterNavigate, goto } from '$app/navigation';
	import GuideOverview from '#lib/GuideOverview.svelte';
	import { helpGuide, movedHelpHref } from '#lib/help';

	afterNavigate(() => {
		const href = movedHelpHref(window.location.hash.slice(1));
		if (href) void goto(href, { replace: true });
	});
</script>

<GuideOverview guide={helpGuide} topics />
