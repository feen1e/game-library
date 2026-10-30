<script lang="ts">
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import { api, ApiError } from '#lib/api.ts';
	import type { GameSummary } from '#lib/types.ts';
	import { onMount, untrack } from 'svelte';
	import { snapshot } from '$app/navigation';

	const MIN_QUERY_LENGTH = 2;
	const DEBOUNCE_MS = 500;

	let query = $state(untrack(() => page.url.searchParams.get('q') ?? ''));
	let results = $state<GameSummary[]>([]);
	let isLoading = $state(false);
	let error = $state('');
	let hasSearched = $state(false);
	let searchedQuery = $state('');

	let inputElement = $state<HTMLInputElement>();

	snapshot({
		capture: () => ({ query, results, searchedQuery }),
		restore: (value) => {
			query = value.query;
			results = value.results;
			searchedQuery = value.searchedQuery;
			hasSearched = value.searchedQuery.length > 0;
		}
	});

	// Used to ignore responses from outdated requests
	let latestRequest = 0;

	async function runSearch(q: string) {
		const requestId = ++latestRequest;
		isLoading = true;
		error = '';

		try {
			const res = await api.games.search(q);
			if (requestId !== latestRequest) return;
			results = res.sort((a, b) => {
				if (!a.release_date) return 1;
				if (!b.release_date) return -1;
				return b.release_date.localeCompare(a.release_date);
			});
			searchedQuery = q;
			hasSearched = true;
		} catch (err) {
			if (requestId !== latestRequest) return;
			error = err instanceof ApiError ? err.message : 'Failed to search games. Please try again.';
			results = [];
		} finally {
			if (requestId === latestRequest) isLoading = false;
		}
	}

	// Debounced search whenever the query changes
	$effect(() => {
		const q = query.trim();

		if (q.length < MIN_QUERY_LENGTH) {
			latestRequest++; // cancels any in-flight request
			results = [];
			error = '';
			hasSearched = false;
			searchedQuery = '';
			isLoading = false;
			return;
		}

		if (hasSearched && q === searchedQuery) return;

		const timer = setTimeout(() => runSearch(q), DEBOUNCE_MS);
		return () => clearTimeout(timer);
	});

	// Press Enter to search immediately, skipping the debounce
	function handleSubmit(e: SubmitEvent) {
		e.preventDefault();
		const q = query.trim();
		if (q.length >= MIN_QUERY_LENGTH) runSearch(q);
	}

	onMount(() => inputElement?.focus());
</script>

<svelte:head>
	<title>Browse Games | Game Library</title>
</svelte:head>

<div class="space-y-8">
	<div>
		<h1 class="text-2xl font-bold text-black">Browse games</h1>
		<p class="mt-1 text-sm text-gray-500">
			Search for a game to see its details, read reviews, or add it to your library.
		</p>
	</div>

	<!-- Search bar -->
	<form onsubmit={handleSubmit} role="search" class="max-w-2xl">
		<label for="game-search" class="sr-only">Search games</label>
		<input
			id="game-search"
			type="search"
			bind:this={inputElement}
			bind:value={query}
			autocomplete="off"
			placeholder="Search by title..."
			class="w-full rounded-lg border-black bg-gray-100 px-4 py-3 text-base text-black placeholder-gray-500 focus:border-blue-500 focus:bg-white focus:ring-blue-500"
		/>
		{#if query.trim().length > 0 && query.trim().length < MIN_QUERY_LENGTH}
			<p class="mt-2 text-xs text-gray-500">
				Type at least {MIN_QUERY_LENGTH} characters to search.
			</p>
		{/if}
	</form>

	{#if error}
		<div
			role="alert"
			class="rounded-lg border border-red-800 bg-red-200 px-4 py-3 text-sm text-red-800"
		>
			{error}
		</div>
	{/if}

	<!-- Results -->
	{#if !hasSearched && !isLoading && !error}
		<div class="rounded-2xl border border-black bg-white p-12 text-center shadow-lg">
			<p class="font-medium text-black">Start typing to find a game.</p>
			<p class="mt-1 text-sm text-gray-500">Results will appear here as you type.</p>
		</div>
	{:else if hasSearched && results.length === 0 && !isLoading}
		<div class="rounded-2xl border border-black bg-white p-12 text-center shadow-lg">
			<p class="font-medium text-black">No games found for "{searchedQuery}".</p>
			<p class="mt-1 text-sm text-gray-500">Try a different spelling or a shorter search.</p>
		</div>
	{:else if hasSearched || isLoading}
		<div class="space-y-4" aria-busy={isLoading}>
			<div class="flex items-center justify-between text-sm text-gray-500">
				<span>
					{#if hasSearched}
						{results.length}
						{results.length === 1 ? 'result' : 'results'} for "{searchedQuery}"
					{/if}
				</span>
				{#if isLoading}
					<span>Searching...</span>
				{/if}
			</div>

			<!-- Dims the previous results while a new search is running -->
			<div
				class="grid grid-cols-2 gap-5 transition-opacity sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6 {isLoading
					? 'opacity-50'
					: ''}"
			>
				{#each results as game (game.id)}
					<a
						href={resolve('/games/[id]', { id: String(game.id) })}
						class="group flex flex-col overflow-hidden rounded-xl border border-black bg-white shadow-lg transition-colors hover:border-blue-500"
					>
						<!-- 3:4 cover art -->
						<div class="aspect-3/4 overflow-hidden bg-gray-100">
							{#if game.cover_url}
								<img
									src={game.cover_url}
									alt={game.name}
									loading="lazy"
									class="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105"
								/>
							{:else}
								<div
									class="flex h-full w-full items-center justify-center p-4 text-center text-xs font-medium text-gray-500"
								>
									{game.name}
								</div>
							{/if}
						</div>

						<!-- Card footer -->
						<div class="flex flex-1 flex-col justify-between border-t border-black p-3">
							<h2
								class="line-clamp-1 text-sm font-semibold text-black transition-colors group-hover:text-blue-500"
								title={game.name}
							>
								{game.name}
							</h2>
							<div class="mt-1.5 text-xs text-gray-500">
								{game.year ?? 'Release date unknown'}
							</div>
						</div>
					</a>
				{/each}
			</div>
		</div>
	{/if}
</div>
