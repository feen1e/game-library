<script lang="ts">
	import { page } from '$app/state';

	// `path` is an in-app path, like resolve('/profile/[username]', { username })
	let {
		path,
		label = 'Share',
		class: className = ''
	}: { path: string; label?: string; class?: string } = $props();

	let url = $derived(`${page.url.origin}${path}`);
	let copyState = $state<'idle' | 'copied' | 'failed'>('idle');
	let timer: ReturnType<typeof setTimeout> | undefined;

	async function copyLink() {
		clearTimeout(timer);
		try {
			await navigator.clipboard.writeText(url);
			copyState = 'copied';
			timer = setTimeout(() => (copyState = 'idle'), 2000);
		} catch {
			// Clipboard unavailable
			copyState = 'failed';
		}
	}
</script>

<div class="relative">
	<button
		type="button"
		onclick={copyLink}
		class="cursor-pointer rounded-lg border border-black bg-white px-3 py-1.5 text-sm font-medium text-black transition-colors hover:border-blue-500 hover:text-blue-500 {className}"
	>
		{copyState === 'copied' ? 'Link copied!' : label}
	</button>

	{#if copyState === 'failed'}
		<div
			class="absolute top-full left-1/2 z-10 mt-2 w-72 max-w-[calc(100vw-2rem)] -translate-x-1/2 rounded-lg border border-black bg-white p-3 text-left shadow-lg sm:left-0 sm:translate-x-0"
		>
			<label>
				<span class="sr-only">Link</span>
				<input
					type="text"
					readonly
					value={url}
					onfocus={(e) => e.currentTarget.select()}
					class="w-full rounded-lg border-black bg-gray-100 text-sm text-black focus:border-blue-500 focus:bg-white focus:ring-blue-500"
				/>
			</label>
			<p class="mt-2 text-xs text-gray-500">Couldn’t copy automatically. Copy the link above.</p>
		</div>
	{/if}
</div>
