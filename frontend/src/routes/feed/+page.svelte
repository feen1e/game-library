<script lang="ts">
	import { api, ApiError } from '#lib/api.ts';
	import FeedList from '#lib/components/FeedList.svelte';
	import type { PageProps } from './$types';
	import { untrack } from 'svelte';
	import { FEED_PAGE_SIZE } from '#lib/types.ts';

	let { data }: PageProps = $props();

	let items = $state(untrack(() => data.feed));
	let currentPage = $state(1);
	let hasMore = $state(untrack(() => data.feed.length >= FEED_PAGE_SIZE));
	let isLoadingMore = $state(false);
	let loadError = $state('');

	async function loadMore() {
		isLoadingMore = true;
		loadError = '';

		try {
			const next = await api.feed.get(currentPage + 1, FEED_PAGE_SIZE);
			items = [...items, ...next];
			currentPage += 1;
			hasMore = next.length >= FEED_PAGE_SIZE;
		} catch (err) {
			loadError = err instanceof ApiError ? err.message : 'Failed to load more activity.';
		} finally {
			isLoadingMore = false;
		}
	}
</script>

<svelte:head>
	<title>Your feed | Game Library</title>
</svelte:head>

<div class="space-y-8">
	<div>
		<h1 class="text-2xl font-bold text-black">Your feed</h1>
		<p class="mt-1 text-sm text-gray-500">Recent games and reviews from the people you follow.</p>
	</div>

	<FeedList
		{items}
		emptyMessage="Nothing here yet. Follow other users from their profile pages to see their activity."
	/>

	{#if loadError}
		<div
			role="alert"
			class="rounded-lg border border-red-800 bg-red-200 px-4 py-3 text-sm text-red-800"
		>
			{loadError}
		</div>
	{/if}

	{#if hasMore}
		<div class="flex justify-center">
			<button
				type="button"
				onclick={loadMore}
				disabled={isLoadingMore}
				class="cursor-pointer rounded-lg border border-black bg-white px-5 py-2.5 text-sm font-medium text-black transition-colors hover:border-blue-500 hover:text-blue-500 disabled:cursor-not-allowed disabled:opacity-50"
			>
				{isLoadingMore ? 'Loading...' : 'Load more'}
			</button>
		</div>
	{/if}
</div>
