<script lang="ts">
	import Icon from '#lib/components/Icon.svelte';
	import { invalidate } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { api, ApiError } from '#lib/api.ts';
	import { MAX_FAVORITE_GAMES } from '#lib/types.ts';
	import type { LogStatus, ReviewSortMode, SingleReview } from '#lib/types.ts';
	import type { PageProps } from './$types';
	import { untrack } from 'svelte';
	import AddToListButton from '#lib/components/AddToListButton.svelte';

	let { data }: PageProps = $props();

	const statusOptions: { value: LogStatus; label: string }[] = [
		{ value: 'backlog', label: 'Backlog' },
		{ value: 'playing', label: 'Playing' },
		{ value: 'played', label: 'Played' },
		{ value: 'completed', label: 'Completed' },
		{ value: 'retired', label: 'Retired' },
		{ value: 'shelved', label: 'Shelved' },
		{ value: 'dropped', label: 'Dropped' },
		{ value: 'wishlist', label: 'Wishlist' }
	];

	// User log and review form state
	let status = $state<LogStatus>(untrack(() => data.myLog?.status ?? 'played'));
	let rating = $state<number | null>(untrack(() => data.myLog?.rating ?? null));
	let playtime = $state<number>(untrack(() => data.myLog?.playtime ?? 0));
	let reviewText = $state<string>(untrack(() => data.myLog?.review ?? ''));
	let containsSpoiler = $state<boolean>(untrack(() => data.myLog?.contains_spoiler ?? false));

	let isSavingLog = $state(false);
	let isDeletingLog = $state(false);
	let logFeedback = $state('');
	let logError = $state('');

	$effect(() => {
		status = data.myLog?.status ?? 'played';
		rating = data.myLog?.rating ?? null;
		playtime = data.myLog?.playtime ?? 0;
		reviewText = data.myLog?.review ?? '';
		containsSpoiler = data.myLog?.contains_spoiler ?? false;
	});

	let reviews = $derived(data.initialReviews);
	let sortMode = $state<ReviewSortMode>('kudos');
	let ratingFilter = $state<number | undefined>(undefined);
	let currentPage = $state(1);
	const pageSize = 20;
	let isLoadingReviews = $state(false);
	let reviewsError = $state('');

	let revealedSpoilers = $state<Record<string, boolean>>({});
	let pendingKudos = $state<Record<string, boolean>>({});

	const scoreBrackets = [10, 9, 8, 7, 6, 5, 4, 3, 2, 1] as const;

	let maxBracketCount = $derived.by(() => {
		let max = 1;
		for (const score of scoreBrackets) {
			const c = data.ratings.rating_counts[String(score)] ?? 0;
			if (c > max) max = c;
		}
		return max;
	});

	// Screenshot lightbox
	let activeScreenshot = $state<number | null>(null);
	let screenshots = $derived(data.game.screenshots ?? []);

	function closeLightbox() {
		activeScreenshot = null;
	}

	function stepLightbox(delta: number) {
		if (activeScreenshot === null || screenshots.length === 0) return;
		activeScreenshot = (activeScreenshot + delta + screenshots.length) % screenshots.length;
	}

	function handleKeydown(e: KeyboardEvent) {
		if (activeScreenshot === null) return;
		if (e.key === 'Escape') closeLightbox();
		if (e.key === 'ArrowRight') stepLightbox(1);
		if (e.key === 'ArrowLeft') stepLightbox(-1);
	}

	async function fetchFilteredReviews(
		newSort: ReviewSortMode = sortMode,
		newPage: number = currentPage,
		newRating: number | undefined
	) {
		isLoadingReviews = true;
		reviewsError = '';
		sortMode = newSort;
		currentPage = newPage;
		ratingFilter = newRating;

		try {
			reviews = await api.reviews.getForGame(data.gameId, {
				sort: newSort,
				page: newPage,
				limit: pageSize,
				rating: newRating
			});
		} catch (err) {
			reviewsError = err instanceof ApiError ? err.message : 'Failed to load reviews.';
		} finally {
			isLoadingReviews = false;
		}
	}

	function toggleRatingFilter(score: number) {
		const nextRating = ratingFilter === score ? undefined : score;
		fetchFilteredReviews(sortMode, 1, nextRating);
	}

	async function handleSaveLog(e: SubmitEvent) {
		e.preventDefault();
		isSavingLog = true;
		logFeedback = '';
		logError = '';

		try {
			await api.logs.upsert({
				game_id: data.gameId,
				status,
				rating: rating ?? null,
				playtime: String(playtime) || '0',
				review: reviewText.trim() || null,
				contains_spoiler: containsSpoiler
			});
			logFeedback = 'Saved to your library!';
			await invalidate(`app:game:${data.gameId}`);
			await fetchFilteredReviews(sortMode, 1, ratingFilter);
		} catch (err) {
			logError = err instanceof ApiError ? err.message : 'Failed to save your game log.';
		} finally {
			isSavingLog = false;
		}
	}

	async function handleDeleteLog() {
		if (!data.myLog) return;
		isDeletingLog = true;
		logFeedback = '';
		logError = '';

		try {
			await api.logs.delete(data.gameId);
			logFeedback = 'Removed from your library.';
			await invalidate(`app:game:${data.gameId}`);
			await fetchFilteredReviews(sortMode, 1, ratingFilter);
		} catch (err) {
			logError = err instanceof ApiError ? err.message : 'Failed to remove log.';
		} finally {
			isDeletingLog = false;
		}
	}

	async function handleToggleKudos(reviewItem: SingleReview) {
		if (!data.user || pendingKudos[reviewItem.user_id]) return;

		const previousHasKudos = reviewItem.has_kudos;
		const previousCount = reviewItem.kudos_count;

		reviewItem.has_kudos = !previousHasKudos;
		reviewItem.kudos_count += previousHasKudos ? -1 : 1;
		pendingKudos[reviewItem.user_id] = true;

		try {
			if (previousHasKudos) {
				await api.reviews.removeKudos(data.gameId, reviewItem.user_id);
			} else {
				await api.reviews.giveKudos(data.gameId, reviewItem.user_id);
			}
		} catch (err) {
			// Roll back on failure
			reviewItem.has_kudos = previousHasKudos;
			reviewItem.kudos_count = previousCount;
			console.error('Failed to toggle kudos:', err);
		} finally {
			pendingKudos[reviewItem.user_id] = false;
		}
	}

	// Favorite games (only games from the library can be favorites, they always exist in the catalog)
	let favoriteIds = $state<number[]>(untrack(() => data.myFavorites.map((game) => game.game_id)));
	let isSavingFavorite = $state(false);
	let favoriteError = $state('');
	let isFavorite = $derived(favoriteIds.includes(data.gameId));

	$effect(() => {
		favoriteIds = data.myFavorites.map((game) => game.game_id);
		favoriteError = '';
	});

	async function toggleFavorite() {
		if (isSavingFavorite) return;
		const previous = favoriteIds;
		const next = isFavorite
			? favoriteIds.filter((id) => id !== data.gameId)
			: [...favoriteIds, data.gameId];

		isSavingFavorite = true;
		favoriteError = '';
		favoriteIds = next;
		try {
			await api.profile.setMyFavorites(next);
		} catch (err) {
			favoriteIds = previous;
			favoriteError = err instanceof ApiError ? err.message : 'Failed to update favorite games.';
		} finally {
			isSavingFavorite = false;
		}
	}

	// publishers that are not also developers, so self-published games do not repeat the name
	let publisherOnly = $derived(
		(data.game.publishers ?? []).filter((name) => !(data.game.developers ?? []).includes(name))
	);
</script>

<svelte:head>
	<title>{data.game.title} | Game Library</title>
</svelte:head>

<svelte:window onkeydown={handleKeydown} />

<div class="space-y-10">
	<!-- Game overview -->
	<section class="flex flex-col gap-8 md:flex-row">
		<!-- Cover -->
		<div class="mx-auto w-44 shrink-0 sm:w-56 md:mx-0">
			<div class="aspect-3/4 overflow-hidden rounded-xl border border-black bg-gray-100 shadow-lg">
				{#if data.game.cover_url}
					<img src={data.game.cover_url} alt={data.game.title} class="h-full w-full object-cover" />
				{:else}
					<div
						class="flex h-full w-full items-center justify-center p-4 text-center text-sm text-gray-500"
					>
						No cover art
					</div>
				{/if}
			</div>
		</div>

		<!-- Metadata and description -->
		<div class="flex flex-1 flex-col justify-between gap-6">
			<div class="space-y-5">
				<div>
					<div class="flex flex-wrap items-center gap-3">
						<h1 class="text-3xl font-bold text-black sm:text-4xl">{data.game.title}</h1>
						{#if data.game.release_date}
							<span class="text-lg font-medium text-gray-500">
								{data.game.release_date.slice(0, 4)}
							</span>
						{/if}
					</div>

					{#if data.game.developers?.length}
						<p class="mt-1 text-sm font-medium text-gray-500">
							{data.game.developers.join(', ')}
						</p>
					{/if}
					{#if publisherOnly.length}
						<p class="mt-0.5 text-xs text-gray-500">
							Published by {publisherOnly.join(', ')}
						</p>
					{/if}
				</div>

				{#if data.game.genres?.length || data.game.platforms?.length}
					<dl class="space-y-3">
						{#if data.game.genres?.length}
							<div class="flex flex-wrap items-center gap-2">
								<dt class="w-20 shrink-0 text-xs font-medium text-gray-500">Genres</dt>
								{#each data.game.genres as genre (genre)}
									<dd
										class="rounded-full border border-black bg-gray-100 px-2.5 py-0.5 text-xs font-medium text-black"
									>
										{genre}
									</dd>
								{/each}
							</div>
						{/if}

						{#if data.game.platforms?.length}
							<div class="flex flex-wrap items-center gap-2">
								<dt class="w-20 shrink-0 text-xs font-medium text-gray-500">Platforms</dt>
								{#each data.game.platforms as platform (platform)}
									<dd
										class="rounded-full border border-black bg-white px-2.5 py-0.5 text-xs font-medium text-black"
									>
										{platform}
									</dd>
								{/each}
							</div>
						{/if}
					</dl>
				{/if}

				{#if data.game.summary}
					<p class="max-w-3xl text-sm leading-relaxed text-gray-700 sm:text-base">
						{data.game.summary}
					</p>
				{:else}
					<p class="text-sm text-gray-500 italic">No description available for this game.</p>
				{/if}
			</div>

			<!-- Community score -->
			<div class="flex flex-wrap items-center justify-between gap-4 border-t border-black pt-4">
				<div class="flex items-center gap-3">
					<span class="text-3xl font-bold text-black">
						{data.ratings.total_ratings > 0 ? data.ratings.average_rating.toFixed(1) : '–'}
					</span>
					<div>
						<div class="text-sm font-semibold text-black">Community rating</div>
						<div class="text-xs text-gray-500">
							Based on {data.ratings.total_ratings}
							{data.ratings.total_ratings === 1 ? 'rating' : 'ratings'}
						</div>
					</div>
				</div>
				{#if data.user}
					<div class="grid gap-2 sm:inline-grid {data.myLog ? 'grid-cols-2' : 'grid-cols-1'}">
						<AddToListButton gameId={data.gameId} class="h-full w-full" />
						{#if data.myLog}
							<button
								type="button"
								onclick={toggleFavorite}
								disabled={isSavingFavorite ||
									(!isFavorite && favoriteIds.length >= MAX_FAVORITE_GAMES)}
								title={!isFavorite && favoriteIds.length >= MAX_FAVORITE_GAMES
									? `You already have ${MAX_FAVORITE_GAMES} favorite games. Remove one on your profile first.`
									: undefined}
								aria-pressed={isFavorite}
								class="w-full cursor-pointer rounded-lg border border-black px-4 py-2.5 text-sm font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-50 {isFavorite
									? 'bg-white text-black hover:border-red-800 hover:text-red-800'
									: 'bg-black text-white hover:border-blue-500 hover:bg-blue-500'}"
							>
								{isFavorite ? '★ Favorite' : '☆ Add to favorites'}
							</button>
						{/if}
					</div>
					{#if favoriteError}
						<p role="alert" class="text-sm text-red-800">{favoriteError}</p>
					{/if}
				{/if}
			</div>
		</div>
	</section>

	<!-- Screenshots -->
	{#if screenshots.length > 0}
		<section class="space-y-4">
			<h2 class="text-xl font-bold text-black">Screenshots</h2>
			<div class="flex snap-x gap-4 overflow-x-auto pb-3">
				{#each screenshots as url, i (url)}
					<button
						type="button"
						onclick={() => (activeScreenshot = i)}
						aria-label="View screenshot {i + 1} of {screenshots.length}"
						class="group aspect-video h-44 shrink-0 cursor-pointer snap-start overflow-hidden rounded-xl border border-black bg-gray-100 shadow-lg transition-colors hover:border-blue-500 sm:h-52"
					>
						<img
							src={url}
							alt="{data.game.title} screenshot {i + 1}"
							loading="lazy"
							class="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105"
						/>
					</button>
				{/each}
			</div>
		</section>
	{/if}

	<!-- Log/review editor and rating distribution -->
	<div class="grid gap-8 lg:grid-cols-12">
		<!-- Log and review form -->
		<section class="rounded-2xl border border-black bg-white p-6 shadow-lg lg:col-span-7">
			<div class="mb-5 flex items-start justify-between gap-4">
				<div>
					<h2 class="text-lg font-semibold text-black">
						{data.myLog ? 'Update your log & review' : 'Log or review this game'}
					</h2>
					<p class="mt-1 text-sm text-gray-500">
						Track your status, playtime and score, and share your thoughts with the community.
					</p>
				</div>
				{#if data.myLog}
					<span
						class="shrink-0 rounded-full border border-emerald-950 bg-emerald-200 px-2.5 py-0.5 text-xs font-medium text-emerald-950"
					>
						In your library
					</span>
				{/if}
			</div>

			{#if !data.user}
				<div class="rounded-xl border border-black bg-gray-100 p-6 text-center">
					<p class="mb-4 text-sm text-black">
						Sign in to add <strong>{data.game.title}</strong> to your library or write a review.
					</p>
					<a
						href={resolve('/login')}
						class="inline-block rounded-lg bg-black px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-blue-500"
					>
						Sign in to log game
					</a>
				</div>
			{:else}
				{#if logFeedback}
					<div
						role="status"
						class="mb-4 rounded-lg border border-emerald-950 bg-emerald-200 px-4 py-3 text-sm text-emerald-950"
					>
						{logFeedback}
					</div>
				{/if}

				{#if logError}
					<div
						role="alert"
						class="mb-4 rounded-lg border border-red-800 bg-red-200 px-4 py-3 text-sm text-red-800"
					>
						{logError}
					</div>
				{/if}

				<form onsubmit={handleSaveLog} class="space-y-4">
					<div class="grid gap-4 sm:grid-cols-3">
						<div>
							<label for="log-status" class="mb-1 block text-sm font-medium text-gray-500">
								Status
							</label>
							<select
								id="log-status"
								bind:value={status}
								class="w-full rounded-lg border-black bg-gray-100 text-sm text-black focus:border-blue-500 focus:bg-white focus:ring-blue-500"
							>
								{#each statusOptions as opt (opt.value)}
									<option value={opt.value}>{opt.label}</option>
								{/each}
							</select>
						</div>

						<div>
							<label for="log-rating" class="mb-1 block text-sm font-medium text-gray-500">
								Rating (1–10)
							</label>
							<select
								id="log-rating"
								bind:value={rating}
								class="w-full rounded-lg border-black bg-gray-100 text-sm text-black focus:border-blue-500 focus:bg-white focus:ring-blue-500"
							>
								<option value={null}>No rating</option>
								{#each scoreBrackets as score (score)}
									<option value={score}>{score} / 10</option>
								{/each}
							</select>
						</div>

						<div>
							<label for="log-playtime" class="mb-1 block text-sm font-medium text-gray-500">
								Playtime (hours)
							</label>
							<input
								id="log-playtime"
								type="number"
								min="0"
								step="0.1"
								bind:value={playtime}
								class="w-full rounded-lg border-black bg-gray-100 text-sm text-black focus:border-blue-500 focus:bg-white focus:ring-blue-500"
							/>
						</div>
					</div>

					<div>
						<label for="log-review" class="mb-1 block text-sm font-medium text-gray-500">
							Review (optional)
						</label>
						<textarea
							id="log-review"
							rows="4"
							bind:value={reviewText}
							placeholder="What did you think of the gameplay, story, or boss design?"
							class="w-full rounded-lg border-black bg-gray-100 text-sm text-black placeholder-gray-500 focus:border-blue-500 focus:bg-white focus:ring-blue-500"
						></textarea>
					</div>

					<div class="flex flex-col justify-between gap-4 pt-1 sm:flex-row sm:items-center">
						<label class="inline-flex cursor-pointer items-center gap-2 text-sm text-gray-500">
							<input
								type="checkbox"
								bind:checked={containsSpoiler}
								class="rounded border-black text-black focus:ring-blue-500"
							/>
							<span>Review contains spoilers</span>
						</label>

						<div class="flex items-center gap-3">
							{#if data.myLog}
								<button
									type="button"
									onclick={handleDeleteLog}
									disabled={isDeletingLog || isSavingLog}
									class="cursor-pointer rounded-lg border border-red-800 bg-red-200 px-3.5 py-2.5 text-sm font-medium text-red-800 transition-colors hover:bg-red-300 disabled:opacity-50"
								>
									{isDeletingLog ? 'Removing...' : 'Remove log'}
								</button>
							{/if}

							<button
								type="submit"
								disabled={isSavingLog}
								class="cursor-pointer rounded-lg bg-black px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-blue-500 disabled:opacity-50"
							>
								{isSavingLog ? 'Saving...' : 'Save log'}
							</button>
						</div>
					</div>
				</form>
			{/if}
		</section>

		<!-- Rating breakdown -->
		<section class="rounded-2xl border border-black bg-white p-6 shadow-lg lg:col-span-5">
			<div class="mb-4 flex items-start justify-between gap-4">
				<div>
					<h2 class="text-lg font-semibold text-black">Rating breakdown</h2>
					<p class="mt-1 text-sm text-gray-500">Select a score to filter reviews</p>
				</div>

				{#if ratingFilter !== undefined}
					<button
						type="button"
						onclick={() => fetchFilteredReviews(sortMode, 1, undefined)}
						class="cursor-pointer text-xs font-medium text-black underline hover:text-blue-500"
					>
						Clear filter ({ratingFilter}★)
					</button>
				{/if}
			</div>

			<div class="space-y-1.5">
				{#each scoreBrackets as score (score)}
					{@const count = data.ratings.rating_counts[String(score)] ?? 0}
					{@const widthPercent =
						data.ratings.total_ratings > 0 ? Math.round((count / maxBracketCount) * 100) : 0}
					{@const isSelected = ratingFilter === score}

					<button
						type="button"
						onclick={() => toggleRatingFilter(score)}
						class="group flex w-full cursor-pointer items-center gap-3 rounded-lg px-2 py-1 transition-colors {isSelected
							? 'bg-gray-100 ring-1 ring-blue-500'
							: 'hover:bg-gray-100'}"
					>
						<span
							class="w-8 text-right text-xs font-semibold {isSelected
								? 'text-blue-500'
								: 'text-black'}"
						>
							{score} ★
						</span>

						<div class="h-2.5 flex-1 overflow-hidden rounded-full border border-black bg-white">
							<div
								class="h-full rounded-full transition-all duration-300 {isSelected
									? 'bg-blue-500'
									: 'bg-black group-hover:bg-blue-500'}"
								style="width: {widthPercent}%"
							></div>
						</div>

						<span class="w-10 text-left text-xs text-gray-500 tabular-nums">{count}</span>
					</button>
				{/each}
			</div>
		</section>
	</div>

	<!-- Community reviews -->
	<section class="space-y-6">
		<div
			class="flex flex-col justify-between gap-4 border-b border-black pb-4 sm:flex-row sm:items-center"
		>
			<div class="flex items-center gap-3">
				<h2 class="text-xl font-bold text-black">Community reviews</h2>
				{#if ratingFilter !== undefined}
					<span
						class="rounded-full border border-blue-800 bg-blue-200 px-2.5 py-0.5 text-xs font-medium text-blue-950"
					>
						Filtered by {ratingFilter}/10
					</span>
				{/if}
			</div>

			<!-- Sort toggle -->
			<div class="flex items-center gap-1.5">
				<button
					type="button"
					onclick={() => fetchFilteredReviews('kudos', 1, ratingFilter)}
					class="cursor-pointer rounded-lg px-3.5 py-2 text-sm font-medium transition-colors {sortMode ===
					'kudos'
						? 'bg-black text-white'
						: 'text-gray-500 hover:bg-gray-100 hover:text-black'}"
				>
					Top kudos
				</button>
				<button
					type="button"
					onclick={() => fetchFilteredReviews('time', 1, ratingFilter)}
					class="cursor-pointer rounded-lg px-3.5 py-2 text-sm font-medium transition-colors {sortMode ===
					'time'
						? 'bg-black text-white'
						: 'text-gray-500 hover:bg-gray-100 hover:text-black'}"
				>
					Most recent
				</button>
			</div>
		</div>

		{#if reviewsError}
			<div
				role="alert"
				class="rounded-lg border border-red-800 bg-red-200 px-4 py-3 text-sm text-red-800"
			>
				{reviewsError}
			</div>
		{/if}

		{#if isLoadingReviews}
			<div class="py-12 text-center text-sm text-gray-500">Loading reviews...</div>
		{:else if reviews.length === 0}
			<div class="rounded-2xl border border-black bg-white p-12 text-center shadow-lg">
				<p class="font-medium text-black">No reviews found.</p>
				<p class="mt-1 text-sm text-gray-500">
					{#if ratingFilter !== undefined}
						No one has written a review with a {ratingFilter}/10 rating yet.
					{:else}
						Be the first to share your thoughts on {data.game.title}!
					{/if}
				</p>
			</div>
		{:else}
			<div class="space-y-4">
				{#each reviews as item (item.user_id)}
					{@const isBlurred = item.contains_spoiler && !revealedSpoilers[item.user_id]}

					<article class="space-y-4 rounded-2xl border border-black bg-white p-6 shadow-lg">
						<!-- Reviewer header -->
						<div class="flex items-center justify-between gap-4">
							<a
								href={resolve('/profile/[username]', { username: item.username })}
								class="group flex items-center gap-3"
							>
								{#if item.avatar_url}
									<img
										src={item.avatar_url}
										alt={item.username}
										class="h-10 w-10 rounded-full object-cover ring-1 ring-blue-500"
									/>
								{:else}
									<div
										class="flex h-10 w-10 items-center justify-center rounded-full bg-blue-500 text-xs font-bold text-white uppercase"
									>
										{item.username.slice(0, 2)}
									</div>
								{/if}
								<div>
									<div
										class="text-sm font-semibold text-black transition-colors group-hover:text-blue-500"
									>
										{item.username}
									</div>
									<div class="text-xs text-gray-500">{item.updated_at}</div>
								</div>
							</a>

							{#if item.rating != null}
								<span
									class="rounded-md border border-black bg-white px-2 py-0.5 text-xs font-bold text-black"
								>
									★ {item.rating}/10
								</span>
							{/if}
						</div>

						<!-- Review body with spoiler protection -->
						<div class="grid items-center">
							<!-- Review Text -->
							<p
								class="col-start-1 row-start-1 text-sm leading-relaxed whitespace-pre-line text-gray-800 transition-all {isBlurred
									? 'pointer-events-none py-4 text-center blur-md select-none'
									: ''}"
							>
								{item.review}
							</p>

							<!-- Spoiler overlay -->
							{#if isBlurred}
								<div
									class="z-10 col-start-1 row-start-1 flex flex-col items-center justify-center py-2 text-center"
								>
									<p class="mb-0.5 text-sm font-semibold text-black">Spoiler warning</p>
									<p class="mb-2.5 text-xs text-gray-600">
										This review contains spoilers for {data.game.title}.
									</p>
									<button
										type="button"
										onclick={() => (revealedSpoilers[item.user_id] = true)}
										class="cursor-pointer rounded-lg bg-black px-3.5 py-1.5 text-xs font-medium text-white transition-colors hover:bg-blue-500"
									>
										Reveal review
									</button>
								</div>
							{/if}
						</div>

						<!-- Kudos -->
						<div class="flex items-center justify-between border-t border-black pt-3">
							<button
								type="button"
								onclick={() => handleToggleKudos(item)}
								disabled={!data.user || pendingKudos[item.user_id]}
								title={data.user
									? item.has_kudos
										? 'Remove kudos from this review'
										: 'Give kudos to this review'
									: 'Log in to give kudos'}
								class="inline-flex cursor-pointer items-center gap-2 rounded-lg border px-3 py-1.5 text-xs font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-50 {item.has_kudos
									? 'border-blue-500 bg-blue-500 text-white'
									: 'border-black bg-white text-black hover:border-blue-500 hover:text-blue-500'}"
							>
								<span>▲ Kudos</span>
								<span class="tabular-nums">{item.kudos_count}</span>
							</button>
						</div>
					</article>
				{/each}
			</div>

			<!-- Review pagination -->
			<div class="flex items-center justify-between pt-4">
				<button
					type="button"
					disabled={currentPage <= 1 || isLoadingReviews}
					onclick={() => fetchFilteredReviews(sortMode, currentPage - 1, ratingFilter)}
					class="inline-flex cursor-pointer items-center gap-1 rounded-lg border border-black bg-white px-4 py-2 text-sm font-medium text-black transition-colors hover:border-blue-500 hover:text-blue-500 disabled:cursor-not-allowed disabled:opacity-40"
				>
					<Icon name="arrow-left" />
					Previous
				</button>

				<span class="text-sm text-gray-500">Page {currentPage}</span>

				<button
					type="button"
					disabled={reviews.length < pageSize || isLoadingReviews}
					onclick={() => fetchFilteredReviews(sortMode, currentPage + 1, ratingFilter)}
					class="inline-flex cursor-pointer items-center gap-1 rounded-lg border border-black bg-white px-4 py-2 text-sm font-medium text-black transition-colors hover:border-blue-500 hover:text-blue-500 disabled:cursor-not-allowed disabled:opacity-40"
				>
					Next
					<Icon name="arrow-right" />
				</button>
			</div>
		{/if}
	</section>
</div>

<!-- Screenshot lightbox -->
{#if activeScreenshot !== null}
	<div
		role="dialog"
		aria-modal="true"
		aria-label="Screenshot viewer"
		class="fixed inset-0 z-100 flex items-center justify-center bg-black/80 p-4"
	>
		<!-- Backdrop -->
		<button
			type="button"
			onclick={closeLightbox}
			aria-label="Close screenshot viewer"
			class="absolute inset-0 cursor-default"
		></button>

		<img
			src={screenshots[activeScreenshot]}
			alt="{data.game.title} screenshot {activeScreenshot + 1}"
			class="relative max-h-full max-w-full rounded-xl border border-black object-contain shadow-lg"
		/>

		<button
			type="button"
			onclick={closeLightbox}
			class="absolute top-4 right-4 cursor-pointer rounded-lg bg-white px-3 py-1.5 text-sm font-medium text-black transition-colors hover:bg-blue-500 hover:text-white"
		>
			Close
		</button>

		{#if screenshots.length > 1}
			<button
				type="button"
				onclick={() => stepLightbox(-1)}
				aria-label="Previous screenshot"
				class="absolute left-4 inline-flex cursor-pointer items-center gap-1 rounded-lg bg-white px-3 py-2 text-sm font-medium text-black transition-colors hover:bg-blue-500 hover:text-white"
			>
				<Icon name="chevron-left" class="size-5" />
			</button>
			<button
				type="button"
				onclick={() => stepLightbox(1)}
				aria-label="Next screenshot"
				class="absolute right-4 inline-flex cursor-pointer items-center gap-1 rounded-lg bg-white px-3 py-2 text-sm font-medium text-black transition-colors hover:bg-blue-500 hover:text-white"
			>
				<Icon name="chevron-right" class="size-5" />
			</button>
		{/if}
	</div>
{/if}
