<script lang="ts">
	import Icon from '#lib/components/Icon.svelte';
	import { resolve } from '$app/paths';
	import { ApiError } from '#lib/api.ts';
	import UserReviewCard from '#lib/components/UserReviewCard.svelte';
	import { REVIEWS_PAGE_SIZE, type ProfileHref, type UserReviewResult } from '#lib/types.ts';

	let {
		username,
		initialReviews,
		isOwnProfile = false,
		loadPage,
		profileHref
	}: {
		username: string;
		initialReviews: UserReviewResult[];
		isOwnProfile?: boolean;
		loadPage: (page: number, limit: number) => Promise<UserReviewResult[]>;
		profileHref?: ProfileHref;
	} = $props();

	let reviews = $state<UserReviewResult[]>([]);
	let currentPage = $state(1);
	let hasMore = $state(false);
	let isLoadingMore = $state(false);
	let loadError = $state('');

	$effect(() => {
		reviews = initialReviews;
		currentPage = 1;
		hasMore = initialReviews.length >= REVIEWS_PAGE_SIZE;
		loadError = '';
	});

	async function loadMore() {
		isLoadingMore = true;
		loadError = '';

		try {
			const next = await loadPage(currentPage + 1, REVIEWS_PAGE_SIZE);
			reviews = [...reviews, ...next];
			currentPage += 1;
			hasMore = next.length >= REVIEWS_PAGE_SIZE;
		} catch (err) {
			loadError = err instanceof ApiError ? err.message : 'Failed to load more reviews.';
		} finally {
			isLoadingMore = false;
		}
	}
</script>

<svelte:head>
	<title>{isOwnProfile ? 'Your reviews' : `${username}’s reviews`} | Game Library</title>
</svelte:head>

<div class="mx-auto space-y-8">
	<div>
		<a
			href={profileHref ?? resolve('/profile/[username]', { username })}
			class="inline-flex items-center gap-1 text-sm text-gray-500 transition-colors hover:text-blue-500"
		>
			<Icon name="arrow-left" />
			Back to profile
		</a>
		<h1 class="mt-1 text-2xl font-bold text-black">
			{isOwnProfile ? 'Your reviews' : `${username}’s reviews`}
		</h1>
	</div>

	{#if reviews.length === 0}
		<div class="rounded-2xl border border-black bg-white p-12 text-center shadow-lg">
			<p class="font-medium text-black">No reviews yet.</p>
			<p class="mt-1 text-sm text-gray-500">
				{isOwnProfile
					? 'Reviews you write on game pages will show up here.'
					: `${username} hasn’t written any reviews yet.`}
			</p>
		</div>
	{:else}
		<div class="space-y-4">
			{#each reviews as review (review.game_id)}
				<UserReviewCard {review} />
			{/each}
		</div>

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
	{/if}
</div>
