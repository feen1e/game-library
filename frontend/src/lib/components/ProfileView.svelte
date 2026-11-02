<script lang="ts">
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import { api, ApiError } from '#lib/api.ts';
	import type {
		FollowStatsResult,
		LibraryGameResult,
		LibraryHref,
		LogStatus,
		UserReviewResult,
		UserStatsResult
	} from '#lib/types.ts';

	let {
		username,
		stats,
		followStats,
		recentLibrary,
		recentReviews,
		isOwnProfile = false,
		libraryHref
	}: {
		username: string;
		stats: UserStatsResult;
		followStats: FollowStatsResult;
		recentLibrary: LibraryGameResult[];
		recentReviews: UserReviewResult[];
		isOwnProfile?: boolean;
		libraryHref?: LibraryHref;
	} = $props();

	const statusBadgeStyles: Record<LogStatus, string> = {
		backlog: 'border-slate-800 bg-slate-200 text-slate-900',
		playing: 'border-blue-800 bg-blue-200 text-blue-950',
		played: 'border-emerald-950 bg-emerald-200 text-emerald-950',
		completed: 'border-teal-900 bg-teal-200 text-teal-950',
		retired: 'border-purple-900 bg-purple-200 text-purple-950',
		shelved: 'border-amber-900 bg-amber-200 text-amber-950',
		dropped: 'border-red-800 bg-red-200 text-red-800',
		wishlist: 'border-sky-900 bg-sky-200 text-sky-950'
	};

	let statItems = $derived([
		{ label: 'Total games', value: String(stats.total_games) },
		{ label: 'Backlog', value: String(stats.backlog_games) },
		{ label: 'Played', value: String(stats.played_games) },
		{ label: 'Playing', value: String(stats.playing_games) },
		{ label: 'Completed', value: String(stats.completed_games) },
		{ label: 'Retired', value: String(stats.retired_games) },
		{ label: 'Shelved', value: String(stats.shelved_games) },
		{ label: 'Dropped', value: String(stats.dropped_games) },
		{ label: 'Wishlist', value: String(stats.wishlist_games) },
		{ label: 'Hours logged', value: `${stats.total_playtime_hours.toFixed(1)}h` }
	]);

	// Follow state
	let isFollowing = $state(false);
	let followersCount = $state(0);
	let isTogglingFollow = $state(false);
	let followError = $state('');

	$effect(() => {
		isFollowing = followStats.is_following;
		followersCount = followStats.followers_count;
		followError = '';
	});

	async function toggleFollow() {
		if (isTogglingFollow) return;
		isTogglingFollow = true;
		followError = '';

		const wasFollowing = isFollowing;
		const previousCount = followersCount;

		// Optimistic update
		isFollowing = !wasFollowing;
		followersCount += wasFollowing ? -1 : 1;

		try {
			if (wasFollowing) {
				await api.profile.unfollow(username);
			} else {
				await api.profile.follow(username);
			}
		} catch (err) {
			// Roll back on failure
			isFollowing = wasFollowing;
			followersCount = previousCount;
			followError = err instanceof ApiError ? err.message : 'Failed to update follow status.';
		} finally {
			isTogglingFollow = false;
		}
	}

	// Share profile: copy the public profile link to the clipboard
	let shareUrl = $derived(
		`${page.url.origin}${resolve('/profile/[username]', { username: stats.username })}`
	);
	let copyState = $state<'idle' | 'copied' | 'failed'>('idle');
	let copyTimer: ReturnType<typeof setTimeout> | undefined;

	async function shareProfile() {
		clearTimeout(copyTimer);
		try {
			await navigator.clipboard.writeText(shareUrl);
			copyState = 'copied';
			copyTimer = setTimeout(() => (copyState = 'idle'), 2000);
		} catch {
			// Clipboard unavailable - show the link to copy manually
			copyState = 'failed';
		}
	}

	// Spoiler reviews the viewer chose to reveal
	let revealedSpoilers = $state<Record<number, boolean>>({});

	function formatDate(iso: string) {
		return new Date(iso).toLocaleDateString(undefined, {
			year: 'numeric',
			month: 'short',
			day: 'numeric'
		});
	}
</script>

<svelte:head>
	<title>{stats.username} | GameLibrary</title>
</svelte:head>

<div class="space-y-12">
	<!-- Profile header -->
	<section class="space-y-6">
		<div class="flex flex-col items-center gap-6 text-center sm:flex-row sm:text-left">
			{#if stats.avatar_url}
				<img
					src={stats.avatar_url}
					alt={stats.username}
					class="h-32 w-32 shrink-0 rounded-full object-cover ring-1 ring-blue-500 sm:h-40 sm:w-40"
				/>
			{:else}
				<div
					class="flex h-32 w-32 shrink-0 items-center justify-center rounded-full bg-blue-500 text-4xl font-bold text-white uppercase sm:h-40 sm:w-40 sm:text-5xl"
				>
					{stats.username.slice(0, 2)}
				</div>
			{/if}

			<div class="space-y-3">
				<div class="flex flex-wrap items-center justify-center gap-3 sm:justify-start">
					<h1 class="text-3xl font-bold text-black sm:text-4xl">{stats.username}</h1>

					{#if isOwnProfile}
						<a
							href={resolve('/settings')}
							class="rounded-lg border border-black bg-white px-2.5 py-1 text-xs font-medium text-black transition-colors hover:border-blue-500 hover:text-blue-500"
						>
							Edit profile / sync Steam data
						</a>
					{:else}
						<button
							type="button"
							onclick={toggleFollow}
							disabled={isTogglingFollow}
							aria-pressed={isFollowing}
							class="cursor-pointer rounded-lg border px-4 py-1.5 text-sm font-medium transition-colors disabled:opacity-50 {isFollowing
								? 'border-black bg-white text-black hover:border-red-800 hover:text-red-800'
								: 'border-black bg-black text-white hover:border-blue-500 hover:bg-blue-500'}"
						>
							{isFollowing ? 'Following' : 'Follow'}
						</button>
					{/if}

					<button
						type="button"
						onclick={shareProfile}
						class="cursor-pointer rounded-lg border border-black bg-white px-3 py-1.5 text-sm font-medium text-black transition-colors hover:border-blue-500 hover:text-blue-500"
					>
						{copyState === 'copied' ? 'Link copied!' : 'Share profile'}
					</button>
				</div>

				{#if copyState === 'failed'}
					<div class="mx-auto flex max-w-md items-center gap-2 sm:mx-0">
						<label for="share-link" class="sr-only">Profile link</label>
						<input
							id="share-link"
							type="text"
							readonly
							value={shareUrl}
							onfocus={(e) => e.currentTarget.select()}
							class="w-full rounded-lg border-black bg-gray-100 text-sm text-black focus:border-blue-500 focus:bg-white focus:ring-blue-500"
						/>
					</div>
					<p class="text-xs text-gray-500">Couldn’t copy automatically. Copy the link above.</p>
				{/if}

				{#if followError}
					<p role="alert" class="text-sm text-red-800">{followError}</p>
				{/if}

				{#if stats.bio}
					<p class="mx-auto max-w-xl text-sm text-gray-500 sm:mx-0">{stats.bio}</p>
				{:else}
					<p class="text-sm text-gray-500 italic">No bio provided yet.</p>
				{/if}

				<!-- Follow stats -->
				<div class="flex items-center justify-center gap-6 text-sm sm:justify-start">
					<span>
						<span class="font-bold text-black tabular-nums">{followersCount}</span>
						<span class="text-gray-500">{followersCount === 1 ? 'follower' : 'followers'}</span>
					</span>
					<span>
						<span class="font-bold text-black tabular-nums">{followStats.following_count}</span>
						<span class="text-gray-500">following</span>
					</span>
				</div>
			</div>
		</div>

		<!-- Library stats -->
		<dl
			class="grid grid-cols-3 gap-x-4 gap-y-5 text-center sm:max-w-2xl sm:grid-cols-5 sm:gap-x-6 sm:text-left"
		>
			{#each statItems as item, i (item.label)}
				<div class={i === statItems.length - 1 ? 'col-start-2 sm:col-start-auto' : ''}>
					<dt class="text-xs text-gray-500">{item.label}</dt>
					<dd class="text-xl font-bold text-black">{item.value}</dd>
				</div>
			{/each}
		</dl>
	</section>

	<!-- Recent library -->
	<section class="space-y-4">
		<div class="flex items-center justify-between border-b border-black pb-3">
			<h2 class="text-xl font-bold text-black">Recent activity</h2>
			<a
				href={libraryHref
					? resolve(libraryHref)
					: resolve('/profile/[username]/library', { username })}
				class="text-sm font-medium text-black underline transition-colors hover:text-blue-500"
			>
				View full library →
			</a>
		</div>

		{#if recentLibrary.length === 0}
			<div class="rounded-2xl border border-black bg-white p-10 text-center shadow-lg">
				<p class="font-medium text-black">No games in the library yet.</p>
				{#if isOwnProfile}
					<p class="mt-1 mb-5 text-sm text-gray-500">
						Import your Steam library or browse games to get started.
					</p>
					<a
						href={resolve('/settings')}
						class="inline-block rounded-lg bg-black px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-blue-500"
					>
						Import from Steam
					</a>
				{/if}
			</div>
		{:else}
			<div class="grid grid-cols-2 gap-5 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5">
				{#each recentLibrary as game (game.game_id)}
					<a
						href={resolve('/games/[id]', { id: String(game.game_id) })}
						class="group flex flex-col overflow-hidden rounded-xl border border-black bg-white shadow-lg transition-colors hover:border-blue-500"
					>
						<div class="relative aspect-3/4 overflow-hidden bg-gray-100">
							{#if game.cover_url}
								<img
									src={game.cover_url}
									alt={game.title}
									loading="lazy"
									class="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105"
								/>
							{:else}
								<div
									class="flex h-full w-full items-center justify-center p-4 text-center text-xs font-medium text-gray-500"
								>
									{game.title}
								</div>
							{/if}

							<span
								class="absolute top-2.5 left-2.5 rounded-md border px-2 py-0.5 text-[11px] font-medium capitalize {statusBadgeStyles[
									game.status
								]}"
							>
								{game.status}
							</span>

							{#if game.rating != null}
								<span
									class="absolute top-2.5 right-2.5 rounded-md border border-black bg-white px-2 py-0.5 text-xs font-bold text-black"
								>
									★ {game.rating}/10
								</span>
							{/if}
						</div>

						<div class="border-t border-black p-3">
							<h3
								class="line-clamp-1 text-sm font-semibold text-black transition-colors group-hover:text-blue-500"
								title={game.title}
							>
								{game.title}
							</h3>
							<div class="mt-1.5 text-xs text-gray-500">
								{game.playtime > 0 ? `${game.playtime.toFixed(1)}h played` : 'Unplayed'}
							</div>
						</div>
					</a>
				{/each}
			</div>
		{/if}
	</section>

	<!-- Recent reviews -->
	<section class="space-y-4">
		<div class="border-b border-black pb-3">
			<h2 class="text-xl font-bold text-black">Recent reviews</h2>
		</div>

		{#if recentReviews.length === 0}
			<div class="rounded-2xl border border-black bg-white p-10 text-center shadow-lg">
				<p class="font-medium text-black">No reviews yet.</p>
				<p class="mt-1 text-sm text-gray-500">
					{isOwnProfile
						? 'Reviews you write on game pages will show up here.'
						: `${stats.username} hasn’t written any reviews yet.`}
				</p>
			</div>
		{:else}
			<div class="space-y-4">
				{#each recentReviews as item (item.game_id)}
					{@const isBlurred = item.contains_spoiler && !revealedSpoilers[item.game_id]}

					<article
						class="flex gap-4 rounded-2xl border border-black bg-white p-4 shadow-lg sm:gap-5 sm:p-6"
					>
						<!-- Cover -->
						<a
							href={resolve('/games/[id]', { id: String(item.game_id) })}
							class="aspect-3/4 w-16 shrink-0 self-start overflow-hidden rounded-lg border border-black bg-gray-100 transition-colors hover:border-blue-500 sm:w-24"
						>
							{#if item.cover_url}
								<img
									src={item.cover_url}
									alt={item.game_title}
									loading="lazy"
									class="h-full w-full object-cover"
								/>
							{:else}
								<div
									class="flex h-full w-full items-center justify-center p-1 text-center text-[10px] text-gray-500"
								>
									{item.game_title}
								</div>
							{/if}
						</a>

						<div class="min-w-0 flex-1 space-y-3">
							<div class="flex flex-wrap items-start justify-between gap-2">
								<div>
									<a
										href={resolve('/games/[id]', { id: String(item.game_id) })}
										class="font-semibold text-black transition-colors hover:text-blue-500"
									>
										{item.game_title}
									</a>
									<div class="text-xs text-gray-500">{formatDate(item.updated_at)}</div>
								</div>

								{#if item.rating != null}
									<span
										class="rounded-md border border-black bg-white px-2 py-0.5 text-xs font-bold text-black"
									>
										★ {item.rating}/10
									</span>
								{/if}
							</div>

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
											This review contains spoilers for {item.game_title}.
										</p>
										<button
											type="button"
											onclick={() => (revealedSpoilers[item.game_id] = true)}
											class="cursor-pointer rounded-lg bg-black px-3.5 py-1.5 text-xs font-medium text-white transition-colors hover:bg-blue-500"
										>
											Reveal review
										</button>
									</div>
								{/if}
							</div>
						</div>
					</article>
				{/each}
			</div>
		{/if}
	</section>
</div>
