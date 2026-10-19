<script lang="ts">
	import { resolve } from '$app/paths';
	import type { LibraryGameResult, LogStatus, UserStatsResult } from '#lib/types.ts';

	let {
		stats,
		library,
		isOwnProfile = false
	}: {
		stats: UserStatsResult;
		library: LibraryGameResult[];
		isOwnProfile?: boolean;
	} = $props();

	type FilterTab = 'all' | LogStatus;
	type SortOption = 'updated' | 'playtime' | 'rating' | 'title';

	let activeTab = $state<FilterTab>('all');
	let searchQuery = $state('');
	let sortBy = $state<SortOption>('updated');

	// const tabs: { id: FilterTab; label: string }[] = [
	// 	{ id: 'all', label: 'All games' },
	// 	{ id: 'playing', label: 'Playing' },
	// 	{ id: 'played', label: 'Played' },
	// 	{ id: 'completed', label: 'Completed' },
	// 	{ id: 'backlog', label: 'Backlog' },
	// 	{ id: 'wishlist', label: 'Wishlist' },
	// 	{ id: 'shelved', label: 'Shelved' },
	// 	{ id: 'retired', label: 'Retired' },
	// 	{ id: 'dropped', label: 'Dropped' }
	// ];

	const tabRows: { id: FilterTab; label: string }[][] = [
		[
			{ id: 'all', label: 'All games' },
			{ id: 'playing', label: 'Playing' },
			{ id: 'played', label: 'Played' },
			{ id: 'completed', label: 'Completed' }
		],
		[
			{ id: 'backlog', label: 'Backlog' },
			{ id: 'wishlist', label: 'Wishlist' },
			{ id: 'shelved', label: 'Shelved' },
			{ id: 'retired', label: 'Retired' },
			{ id: 'dropped', label: 'Dropped' }
		]
	];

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

	// Counts per status based on library response
	let tabCounts = $derived.by(() => {
		const counts: Record<FilterTab, number> = {
			all: library.length,
			playing: 0,
			played: 0,
			completed: 0,
			backlog: 0,
			wishlist: 0,
			shelved: 0,
			retired: 0,
			dropped: 0
		};
		for (const game of library) {
			if (counts[game.status] !== undefined) {
				counts[game.status]++;
			}
		}
		return counts;
	});

	// TODO: replace once api returns it
	const PLACEHOLDER = '–';

	let statItems = $derived([
		{ label: 'Total games', value: String(stats.total_games) },
		{ label: 'Playing', value: String(stats.playing_games) },
		{ label: 'Played', value: String(stats.played_games) },
		{ label: 'Completed', value: PLACEHOLDER },
		{ label: 'Backlog', value: String(stats.backlog_games) },
		{ label: 'Wishlist', value: String(tabCounts.wishlist) },
		{ label: 'Shelved', value: PLACEHOLDER },
		{ label: 'Retired', value: PLACEHOLDER },
		{ label: 'Dropped', value: String(tabCounts.dropped) },
		{ label: 'Hours logged', value: `${stats.total_playtime_hours.toFixed(1)}h` }
	]);

	// Filter and sort the library
	let filteredLibrary = $derived.by(() => {
		const q = searchQuery.trim().toLowerCase();

		return library
			.filter((game) => {
				const matchesTab = activeTab === 'all' || game.status === activeTab;
				const matchesSearch = !q || game.title.toLowerCase().includes(q);
				return matchesTab && matchesSearch;
			})
			.toSorted((a, b) => {
				switch (sortBy) {
					case 'playtime':
						return b.playtime - a.playtime;
					case 'rating':
						return (b.rating ?? -1) - (a.rating ?? -1);
					case 'title':
						return a.title.localeCompare(b.title);
					case 'updated':
					default:
						return new Date(b.updated_at).getTime() - new Date(a.updated_at).getTime();
				}
			});
	});
</script>

<div class="space-y-8">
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

			<div>
				<div class="flex flex-wrap items-center justify-center gap-3 sm:justify-start">
					<h1 class="text-3xl font-bold text-black sm:text-4xl">{stats.username}</h1>
					{#if isOwnProfile}
						<a
							href={resolve('/settings')}
							class="rounded-lg border border-black bg-white px-2.5 py-1 text-xs font-medium text-black transition-colors hover:border-blue-500 hover:text-blue-500"
						>
							Edit profile / sync Steam data
						</a>
					{/if}
				</div>
				{#if stats.bio}
					<p class="mx-auto mt-2 max-w-xl text-sm text-gray-500 sm:mx-0">{stats.bio}</p>
				{:else}
					<p class="mt-2 text-sm text-gray-500 italic">No bio provided yet.</p>
				{/if}
			</div>
		</div>

		<!-- Stats -->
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

	<!-- Filter tabs and search/sort toolbar -->
	<div
		class="flex flex-col justify-between gap-4 border-b border-black pb-4 lg:flex-row lg:items-center"
	>
		<!-- Status tabs -->
		<div class="grid grid-cols-3 gap-1.5 sm:flex sm:flex-col">
			{#each tabRows as row, i (i)}
				<div class="contents sm:flex sm:flex-wrap sm:items-center sm:gap-1.5">
					{#each row as tab (tab.id)}
						<button
							type="button"
							onclick={() => (activeTab = tab.id)}
							class="flex cursor-pointer flex-col items-center justify-center gap-0.5 rounded-lg px-2 py-2 text-xs font-medium transition-colors sm:flex-row sm:gap-2 sm:px-3.5 sm:text-sm sm:whitespace-nowrap {activeTab ===
							tab.id
								? 'bg-black text-white'
								: 'bg-gray-100 text-gray-500 hover:text-black sm:bg-transparent sm:hover:bg-gray-100'}"
						>
							<span>{tab.label}</span>
							<span
								class="rounded-full px-1.5 py-0.5 text-xs {activeTab === tab.id
									? 'bg-blue-500 text-white'
									: 'bg-gray-200 text-gray-500'}"
							>
								{tabCounts[tab.id]}
							</span>
						</button>
					{/each}
				</div>
			{/each}
		</div>

		<!-- Search and sort -->
		<div
			class="flex flex-col justify-between gap-4 border-t border-black pt-6 lg:flex-row lg:items-end"
		>
			<input
				type="search"
				bind:value={searchQuery}
				placeholder="Filter by title..."
				class="rounded-lg border-black bg-gray-100 text-sm text-black placeholder-gray-500 focus:border-blue-500 focus:bg-white focus:ring-blue-500"
			/>

			<select
				bind:value={sortBy}
				aria-label="Sort games by"
				class="rounded-lg border-black bg-gray-100 text-sm text-black focus:border-blue-500 focus:bg-white focus:ring-blue-500"
			>
				<option value="updated">Sort: Recently updated</option>
				<option value="playtime">Sort: Most playtime</option>
				<option value="rating">Sort: Highest rating</option>
				<option value="title">Sort: Title (A–Z)</option>
			</select>
		</div>
	</div>

	<!-- Game grid -->
	{#if filteredLibrary.length === 0}
		<div class="rounded-2xl border border-black bg-white p-12 text-center shadow-lg">
			<p class="font-medium text-black">No games match the current filter.</p>
			{#if isOwnProfile && library.length === 0}
				<p class="mt-1 mb-5 text-sm text-gray-500">
					Import your Steam library or browse games to start building your collection.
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
		<div class="grid grid-cols-2 gap-5 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6">
			{#each filteredLibrary as game (game.game_id)}
				<a
					href={resolve('/games/[id]', { id: String(game.game_id) })}
					class="group flex flex-col overflow-hidden rounded-xl border border-black bg-white shadow-lg transition-colors hover:border-blue-500"
				>
					<!-- cover art -->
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

						<!-- Status pill -->
						<span
							class="absolute top-2.5 left-2.5 rounded-md border px-2 py-0.5 text-[11px] font-medium capitalize {statusBadgeStyles[
								game.status
							]}"
						>
							{game.status}
						</span>

						<!-- Rating badge -->
						{#if game.rating != null}
							<span
								class="absolute top-2.5 right-2.5 rounded-md border border-black bg-white px-2 py-0.5 text-xs font-bold text-black"
							>
								★ {game.rating}/10
							</span>
						{/if}
					</div>

					<!-- Card footer -->
					<div class="flex flex-1 flex-col justify-between border-t border-black p-3">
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
</div>
