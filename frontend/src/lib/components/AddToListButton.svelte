<script lang="ts">
	import { resolve } from '$app/paths';
	import { api, ApiError } from '#lib/api.ts';
	import type { ListSummary } from '#lib/types.ts';

	let { gameId, class: className = '' }: { gameId: number; class?: string } = $props();

	let root = $state<HTMLDivElement>();
	let isOpen = $state(false);
	let lists = $state<ListSummary[]>([]);
	let isLoading = $state(false);
	let hasLoaded = $state(false);
	let error = $state('');
	let pending = $state<Record<string, boolean>>({});

	// Inline "new list" form
	let newTitle = $state('');
	let isCreating = $state(false);

	async function loadLists() {
		isLoading = true;
		error = '';

		try {
			lists = await api.profile.getMyLists(gameId);
			hasLoaded = true;
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Failed to load your lists.';
		} finally {
			isLoading = false;
		}
	}

	function toggleOpen() {
		isOpen = !isOpen;
		// Reload on every open so membership is always current
		if (isOpen) loadLists();
	}

	async function toggleMembership(list: ListSummary) {
		if (pending[list.id]) return;
		pending[list.id] = true;
		error = '';

		try {
			if (list.contains_game) {
				await api.lists.removeGame(list.id, gameId);
				list.contains_game = false;
				list.game_count -= 1;
			} else {
				await api.lists.addGame(list.id, gameId);
				list.contains_game = true;
				list.game_count += 1;
			}
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Failed to update the list.';
		} finally {
			pending[list.id] = false;
		}
	}

	async function handleCreate(e: SubmitEvent) {
		e.preventDefault();
		const title = newTitle.trim();
		if (!title) return;

		isCreating = true;
		error = '';

		try {
			const created = await api.lists.create({ title, description: '' });
			newTitle = '';

			try {
				await api.lists.addGame(created.id, gameId);
				lists = [{ ...created, game_count: 1, contains_game: true }, ...lists];
			} catch (err) {
				// The list exists now, but the game couldn't be added
				lists = [{ ...created, contains_game: false }, ...lists];
				error = err instanceof ApiError ? err.message : 'List created, but adding the game failed.';
			}
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Failed to create list.';
		} finally {
			isCreating = false;
		}
	}

	function handleWindowClick(e: MouseEvent) {
		if (isOpen && root && !root.contains(e.target as Node)) isOpen = false;
	}

	function handleKeydown(e: KeyboardEvent) {
		if (e.key === 'Escape') isOpen = false;
	}
</script>

<svelte:window onclick={handleWindowClick} onkeydown={handleKeydown} />

<div class="relative" bind:this={root}>
	<button
		type="button"
		onclick={toggleOpen}
		aria-expanded={isOpen}
		aria-haspopup="true"
		class="cursor-pointer rounded-lg border border-black bg-white px-4 py-2.5 text-sm font-medium text-black transition-colors hover:border-blue-500 hover:text-blue-500 {className}"
	>
		Add to list
	</button>

	{#if isOpen}
		<div
			class="absolute top-full left-0 z-20 mt-2 w-80 max-w-[calc(100vw-2rem)] rounded-xl border border-black bg-white shadow-lg"
		>
			<div class="flex items-center justify-between border-b border-black px-4 py-3">
				<h3 class="text-sm font-semibold text-black">Your lists</h3>
				<a
					href={resolve('/me/lists')}
					class="text-xs font-medium text-gray-500 underline transition-colors hover:text-blue-500"
				>
					Manage
				</a>
			</div>

			{#if error}
				<div
					role="alert"
					class="m-3 rounded-lg border border-red-800 bg-red-200 px-3 py-2 text-xs text-red-800"
				>
					{error}
				</div>
			{/if}

			<div class="max-h-64 overflow-y-auto p-2">
				{#if isLoading && !hasLoaded}
					<p class="px-2 py-3 text-sm text-gray-500">Loading...</p>
				{:else if lists.length === 0 && hasLoaded}
					<p class="px-2 py-3 text-sm text-gray-500">
						You don’t have any lists yet. Create one below.
					</p>
				{:else}
					<ul class="space-y-1">
						{#each lists as list (list.id)}
							<li>
								<button
									type="button"
									onclick={() => toggleMembership(list)}
									disabled={pending[list.id]}
									aria-pressed={list.contains_game ?? false}
									class="flex w-full cursor-pointer items-center justify-between gap-3 rounded-lg px-2 py-2 text-left text-sm transition-colors hover:bg-gray-100 disabled:opacity-50"
								>
									<span class="min-w-0">
										<span class="line-clamp-1 font-medium text-black">{list.title}</span>
										<span class="text-xs text-gray-500">
											{list.game_count}
											{list.game_count === 1 ? 'game' : 'games'}
										</span>
									</span>
									<span
										class="flex h-6 w-6 shrink-0 items-center justify-center rounded-md border text-xs font-bold {list.contains_game
											? 'border-blue-500 bg-blue-500 text-white'
											: 'border-black bg-white text-black'}"
										aria-hidden="true"
									>
										{list.contains_game ? '✓' : '+'}
									</span>
								</button>
							</li>
						{/each}
					</ul>
				{/if}
			</div>

			<form onsubmit={handleCreate} class="flex items-center gap-2 border-t border-black p-3">
				<label class="min-w-0 flex-1">
					<span class="sr-only">New list title</span>
					<input
						type="text"
						maxlength="120"
						bind:value={newTitle}
						placeholder="New list title"
						class="w-full rounded-lg border-black bg-gray-100 text-sm text-black placeholder-gray-500 focus:border-blue-500 focus:bg-white focus:ring-blue-500"
					/>
				</label>
				<button
					type="submit"
					disabled={isCreating || !newTitle.trim()}
					class="shrink-0 cursor-pointer rounded-lg bg-black px-3 py-2 text-sm font-medium text-white transition-colors hover:bg-blue-500 disabled:cursor-not-allowed disabled:opacity-50"
				>
					{isCreating ? '...' : 'Create'}
				</button>
			</form>
		</div>
	{/if}
</div>
