<script lang="ts">
	let { version = '', class: className = '' }: { version?: string; class?: string } = $props();
</script>

<p class={['legal-links', className]}>
	<span class="legal-credit">A <a href="https://boxingoctop.us">Boxing Octopus Creative</a> Project</span>
	<span class="legal-sep" aria-hidden="true">|</span>
	<span class="legal-credit">Licensed under the <a href="https://www.mozilla.org/MPL/2.0/">Mozilla Public License 2.0</a></span>
	<span class="legal-sep" aria-hidden="true">|</span>
	<a href="/about">About</a>
	<span class="legal-sep" aria-hidden="true">|</span>
	<a href="/help">Help</a>
	<span class="legal-sep" aria-hidden="true">|</span>
	<a href="/developer-guide">Developer Guide</a>
	<span class="legal-sep" aria-hidden="true">|</span>
	<a href="/terms">Terms of Service</a>
	<span class="legal-sep" aria-hidden="true">|</span>
	<a href="/privacy">Privacy Policy</a>
	{#if version}
		<span class="legal-sep" aria-hidden="true">|</span>
		<span class="legal-credit">Version {version}</span>
	{/if}
</p>
