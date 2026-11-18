<script lang="ts">
	import Icon from '#lib/components/Icon.svelte';
	import { resolve } from '$app/paths';
	import FeedList from '#lib/components/FeedList.svelte';
	import GameCoverCard from '#lib/components/GameCoverCard.svelte';
	import PopularReviewCard from '#lib/components/PopularReviewCard.svelte';
	import type { PageProps } from './$types';
	import { FEED_PREVIEW_COUNT } from '#lib/types.ts';

	let { data }: PageProps = $props();

	let feedPreview = $derived(data.feed.slice(0, FEED_PREVIEW_COUNT));

	function formatReleaseDate(date?: string | null) {
		if (!date) return undefined;
		return new Date(`${date}T00:00:00Z`).toLocaleDateString(undefined, {
			year: 'numeric',
			month: 'short',
			day: 'numeric',
			timeZone: 'UTC'
		});
	}

	function playersLabel(count: number) {
		return `${count} recent ${count === 1 ? 'player' : 'players'}`;
	}
</script>

<svelte:head>
	<title>Game Library</title>
</svelte:head>

{#snippet sectionHeader(title: string)}
	<div class="border-b border-black pb-3">
		<h2 class="text-xl font-bold text-black">{title}</h2>
	</div>
{/snippet}

<div class="space-y-12">
	<!-- Welcome banner for guests -->
	{#if !data.user}
		<section class="space-y-4 py-4 text-center sm:py-8 sm:text-left">
			<h1 class="text-3xl font-bold text-black sm:text-5xl">Track what you play.</h1>
			<p class="mx-auto max-w-2xl text-base text-gray-500 sm:mx-0">
				Log your games, rate and review them, build lists, and follow other players to see what
				they’re into.
			</p>
			<div class="flex flex-wrap justify-center gap-3 sm:justify-start">
				<a
					href={resolve('/register')}
					class="rounded-lg bg-black px-5 py-2.5 text-sm font-medium text-white transition-colors hover:bg-blue-500"
				>
					Sign up
				</a>
				<a
					href={resolve('/login')}
					class="rounded-lg border border-black bg-white px-5 py-2.5 text-sm font-medium text-black transition-colors hover:border-blue-500 hover:text-blue-500"
				>
					Log in
				</a>
			</div>
		</section>
	{/if}
	<div class="space-y-12">
		{#if data.popularGames.length > 0}
			<section class="space-y-4">
				{@render sectionHeader('Popular right now')}
				<div class="grid grid-cols-3 gap-4 sm:grid-cols-4 xl:grid-cols-6">
					{#each data.popularGames as game (game.game_id)}
						<GameCoverCard
							id={game.game_id}
							title={game.title}
							coverUrl={game.cover_url}
							subtitle={playersLabel(game.recent_players)}
							badge={game.average_rating != null
								? `★ ${game.average_rating.toFixed(1)}`
								: undefined}
						/>
					{/each}
				</div>
			</section>
		{/if}

		{#if data.user}
			<section class="space-y-4">
				<aside class="mb-12 space-y-4 lg:order-last lg:col-span-1 lg:mb-0">
					<div class="flex items-center justify-between border-b border-black pb-3">
						<h2 class="text-xl font-bold text-black">From people you follow</h2>
						<a
							href={resolve('/feed')}
							class="inline-flex items-center gap-1 text-sm font-medium text-black underline transition-colors hover:text-blue-500"
						>
							Full feed
							<Icon name="arrow-right" />
						</a>
					</div>

					<FeedList
						items={feedPreview}
						emptyMessage="Nothing here yet. Follow other users from their profile pages to see their activity."
					/>
				</aside>
			</section>
		{/if}

		{#if data.popularReviews.length > 0}
			<section class="space-y-4">
				{@render sectionHeader('Popular reviews')}
				<div class="grid gap-4 {data.user ? '' : 'lg:grid-cols-2'}">
					{#each data.popularReviews as review (`${review.user_id}-${review.game_id}`)}
						<PopularReviewCard {review} canGiveKudos={!!data.user} />
					{/each}
				</div>
			</section>
		{/if}

		{#if data.recentReleases.length > 0}
			<section class="space-y-4">
				{@render sectionHeader('Recently released')}
				<div class="grid grid-cols-3 gap-4 sm:grid-cols-4 xl:grid-cols-6">
					{#each data.recentReleases as game (game.id)}
						<GameCoverCard
							id={game.id}
							title={game.name}
							coverUrl={game.cover_url}
							subtitle={formatReleaseDate(game.release_date)}
						/>
					{/each}
				</div>
			</section>
		{/if}

		{#if data.upcomingReleases.length > 0}
			<section class="space-y-4">
				{@render sectionHeader('Coming soon')}
				<div class="grid grid-cols-3 gap-4 sm:grid-cols-4 xl:grid-cols-6">
					{#each data.upcomingReleases as game (game.id)}
						<GameCoverCard
							id={game.id}
							title={game.name}
							coverUrl={game.cover_url}
							subtitle={formatReleaseDate(game.release_date)}
						/>
					{/each}
				</div>
			</section>
		{/if}

		{#if data.recentReleases.length === 0 && data.upcomingReleases.length === 0 && data.popularGames.length === 0 && data.popularReviews.length === 0}
			<div class="rounded-2xl border border-black bg-white p-12 text-center shadow-lg">
				<p class="font-medium text-black">Nothing to show yet.</p>
				<p class="mt-1 text-sm text-gray-500">Try searching for a game to get started.</p>
				<a
					href={resolve('/games')}
					class="mt-5 inline-block rounded-lg bg-black px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-blue-500"
				>
					Browse games
				</a>
			</div>
		{/if}
	</div>
</div>
