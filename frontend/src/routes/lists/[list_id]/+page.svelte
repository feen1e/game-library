<script lang="ts">
	import Icon from '#lib/components/Icon.svelte';
	import { goto, invalidate } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { api, ApiError } from '#lib/api.ts';
	import ShareButton from '#lib/components/ShareButton.svelte';
	import type { ListGameItem } from '#lib/types.ts';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();

	const inputClass =
		'w-full rounded-lg border-black bg-gray-100 text-sm text-black placeholder-gray-500 focus:border-blue-500 focus:bg-white focus:ring-blue-500';

	let list = $derived(data.list);
	let backHref = $derived(
		data.isOwner
			? resolve('/me/lists')
			: resolve('/profile/[username]/lists', { username: list.username })
	);

	function formatDate(iso: string) {
		return new Date(iso).toLocaleDateString(undefined, {
			year: 'numeric',
			month: 'short',
			day: 'numeric'
		});
	}

	// Edit state
	let isEditing = $state(false);
	let editTitle = $state('');
	let editDescription = $state('');
	let isSaving = $state(false);
	let editError = $state('');

	function startEditing() {
		editTitle = list.title;
		editDescription = list.description;
		editError = '';
		isEditing = true;
	}

	async function handleSave(e: SubmitEvent) {
		e.preventDefault();
		isSaving = true;
		editError = '';

		try {
			await api.lists.update(list.id, {
				title: editTitle.trim(),
				description: editDescription.trim()
			});
			await invalidate(`app:list:${list.id}`);
			isEditing = false;
		} catch (err) {
			editError = err instanceof ApiError ? err.message : 'Failed to update list.';
		} finally {
			isSaving = false;
		}
	}

	// Delete state with two-step confirm
	let confirmingDelete = $state(false);
	let isDeleting = $state(false);
	let deleteError = $state('');

	async function handleDelete() {
		isDeleting = true;
		deleteError = '';

		try {
			await api.lists.delete(list.id);
			await goto(resolve('/me/lists'));
		} catch (err) {
			deleteError = err instanceof ApiError ? err.message : 'Failed to delete list.';
			isDeleting = false;
		}
	}

	// Remove game
	let removingGameId = $state<number | null>(null);
	let removeError = $state('');

	async function handleRemoveGame(gameId: number) {
		removingGameId = gameId;
		removeError = '';

		try {
			await api.lists.removeGame(list.id, gameId);
			await invalidate(`app:list:${list.id}`);
		} catch (err) {
			removeError = err instanceof ApiError ? err.message : 'Failed to remove game.';
		} finally {
			removingGameId = null;
		}
	}
	// Reorder state
	let isReordering = $state(false);
	let orderedGames = $state<ListGameItem[]>([]);
	let isSavingOrder = $state(false);
	let orderError = $state('');
	let draggedIndex = $state<number | null>(null);
	let dragOverIndex = $state<number | null>(null);

	let orderChanged = $derived(orderedGames.some((g, i) => g.game_id !== list.games[i]?.game_id));

	function startReordering() {
		orderedGames = [...list.games];
		orderError = '';
		isReordering = true;
	}

	function cancelReordering() {
		isReordering = false;
		clearDrag();
	}

	function clearDrag() {
		draggedIndex = null;
		dragOverIndex = null;
	}

	function moveGame(from: number, to: number) {
		if (from === to || to < 0 || to >= orderedGames.length) return;
		const next = [...orderedGames];
		const [moved] = next.splice(from, 1);
		next.splice(to, 0, moved);
		orderedGames = next;
	}

	function handleDragStart(e: DragEvent, index: number) {
		draggedIndex = index;
		if (e.dataTransfer) {
			e.dataTransfer.effectAllowed = 'move';
			e.dataTransfer.setData('text/plain', String(index)); // required by Firefox
		}
	}

	function handleDrop(e: DragEvent, index: number) {
		e.preventDefault();
		if (draggedIndex !== null) moveGame(draggedIndex, index);
		clearDrag();
	}

	async function saveOrder() {
		isSavingOrder = true;
		orderError = '';

		try {
			await api.lists.reorder(
				list.id,
				orderedGames.map((g) => g.game_id)
			);
			await invalidate(`app:list:${list.id}`);
			isReordering = false;
		} catch (err) {
			orderError = err instanceof ApiError ? err.message : 'Failed to save the new order.';
		} finally {
			isSavingOrder = false;
		}
	}
</script>

<svelte:head>
	<title>{list.title} | Game Library</title>
</svelte:head>

<div class="space-y-8">
	<!-- Header -->
	<section class="space-y-4">
		<a
			href={backHref}
			class="inline-flex items-center gap-1 text-sm text-gray-500 transition-colors hover:text-blue-500"
		>
			<Icon name="arrow-left" />
			{data.isOwner ? 'Your lists' : `${list.username}’s lists`}
		</a>

		{#if isEditing}
			<form onsubmit={handleSave} class="max-w-xl space-y-4">
				{#if editError}
					<div
						role="alert"
						class="rounded-lg border border-red-800 bg-red-200 px-4 py-3 text-sm text-red-800"
					>
						{editError}
					</div>
				{/if}

				<div>
					<label for="edit-title" class="mb-1 block text-sm font-medium text-gray-500">Title</label>
					<input
						id="edit-title"
						type="text"
						required
						maxlength="120"
						bind:value={editTitle}
						class={inputClass}
					/>
				</div>

				<div>
					<label for="edit-description" class="mb-1 block text-sm font-medium text-gray-500">
						Description
					</label>
					<textarea
						id="edit-description"
						rows="3"
						maxlength="2000"
						bind:value={editDescription}
						class={inputClass}></textarea>
				</div>

				<div class="flex items-center gap-3">
					<button
						type="submit"
						disabled={isSaving || !editTitle.trim()}
						class="cursor-pointer rounded-lg bg-black px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-blue-500 disabled:cursor-not-allowed disabled:opacity-50"
					>
						{isSaving ? 'Saving...' : 'Save changes'}
					</button>
					<button
						type="button"
						onclick={() => (isEditing = false)}
						class="cursor-pointer rounded-lg border border-black bg-white px-4 py-2.5 text-sm font-medium text-black transition-colors hover:border-blue-500 hover:text-blue-500"
					>
						Cancel
					</button>
				</div>
			</form>
		{:else}
			<div class="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
				<div class="min-w-0">
					<h1 class="text-3xl font-bold text-black sm:text-4xl">{list.title}</h1>
					<p class="mt-1 text-sm text-gray-500">
						by
						<a
							href={resolve('/profile/[username]', { username: list.username })}
							class="font-medium text-black transition-colors hover:text-blue-500"
						>
							{list.username}
						</a>
						· {list.games.length}
						{list.games.length === 1 ? 'game' : 'games'} · Updated {formatDate(list.updated_at)}
					</p>

					{#if list.description}
						<p class="mt-4 max-w-2xl text-sm leading-relaxed whitespace-pre-line text-gray-700">
							{list.description}
						</p>
					{/if}
				</div>

				<div class="flex shrink-0 flex-wrap items-center gap-2">
					<ShareButton
						path={resolve('/lists/[list_id]', { list_id: list.id })}
						label="Share list"
					/>

					{#if data.isOwner}
						<button
							type="button"
							onclick={startEditing}
							class="cursor-pointer rounded-lg border border-black bg-white px-3 py-1.5 text-sm font-medium text-black transition-colors hover:border-blue-500 hover:text-blue-500"
						>
							Edit
						</button>

						{#if list.games.length > 1 && !isReordering}
							<button
								type="button"
								onclick={startReordering}
								class="cursor-pointer rounded-lg border border-black bg-white px-3 py-1.5 text-sm font-medium text-black transition-colors hover:border-blue-500 hover:text-blue-500"
							>
								Reorder
							</button>
						{/if}

						{#if confirmingDelete}
							<button
								type="button"
								onclick={handleDelete}
								disabled={isDeleting}
								class="cursor-pointer rounded-lg border border-red-800 bg-red-200 px-3 py-1.5 text-sm font-medium text-red-800 transition-colors hover:bg-red-300 disabled:opacity-50"
							>
								{isDeleting ? 'Deleting...' : 'Confirm delete'}
							</button>
							<button
								type="button"
								onclick={() => (confirmingDelete = false)}
								disabled={isDeleting}
								class="cursor-pointer rounded-lg px-3 py-1.5 text-sm font-medium text-gray-500 transition-colors hover:text-black"
							>
								Cancel
							</button>
						{:else}
							<button
								type="button"
								onclick={() => (confirmingDelete = true)}
								class="cursor-pointer rounded-lg border border-black bg-white px-3 py-1.5 text-sm font-medium text-black transition-colors hover:border-red-800 hover:text-red-800"
							>
								Delete
							</button>
						{/if}
					{/if}
				</div>
			</div>
		{/if}

		{#if deleteError}
			<div
				role="alert"
				class="rounded-lg border border-red-800 bg-red-200 px-4 py-3 text-sm text-red-800"
			>
				{deleteError}
			</div>
		{/if}
	</section>

	<!-- Games -->
	<section class="space-y-4">
		{#if removeError}
			<div
				role="alert"
				class="rounded-lg border border-red-800 bg-red-200 px-4 py-3 text-sm text-red-800"
			>
				{removeError}
			</div>
		{/if}

		{#if list.games.length === 0}
			<div class="rounded-2xl border border-black bg-white p-12 text-center shadow-lg">
				<p class="font-medium text-black">This list is empty.</p>
				<p class="mt-1 text-sm text-gray-500">
					{data.isOwner
						? 'Games you add to this list will show up here.'
						: 'No games have been added to this list yet.'}
				</p>
			</div>
		{:else if isReordering}
			<div class="space-y-4">
				<div
					class="flex flex-col gap-3 rounded-xl border border-black bg-gray-100 p-4 sm:flex-row sm:items-center sm:justify-between"
				>
					<p class="text-sm text-gray-500">
						Drag games into place, or use the arrows. Save when you’re done.
					</p>
					<div class="flex items-center gap-3">
						<button
							type="button"
							onclick={saveOrder}
							disabled={isSavingOrder || !orderChanged}
							class="cursor-pointer rounded-lg bg-black px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-blue-500 disabled:cursor-not-allowed disabled:opacity-50"
						>
							{isSavingOrder ? 'Saving...' : 'Save order'}
						</button>
						<button
							type="button"
							onclick={cancelReordering}
							disabled={isSavingOrder}
							class="cursor-pointer rounded-lg border border-black bg-white px-4 py-2 text-sm font-medium text-black transition-colors hover:border-blue-500 hover:text-blue-500 disabled:opacity-50"
						>
							Cancel
						</button>
					</div>
				</div>

				{#if orderError}
					<div
						role="alert"
						class="rounded-lg border border-red-800 bg-red-200 px-4 py-3 text-sm text-red-800"
					>
						{orderError}
					</div>
				{/if}

				<ol class="space-y-2">
					{#each orderedGames as game, i (game.game_id)}
						<li
							draggable="true"
							ondragstart={(e) => handleDragStart(e, i)}
							ondragover={(e) => {
								e.preventDefault();
								dragOverIndex = i;
							}}
							ondrop={(e) => handleDrop(e, i)}
							ondragend={clearDrag}
							class="flex items-center gap-3 rounded-xl border bg-white p-2 shadow-lg transition-colors sm:gap-4 sm:p-3 {dragOverIndex ===
								i && draggedIndex !== i
								? 'border-blue-500'
								: 'border-black'} {draggedIndex === i ? 'opacity-50' : ''}"
						>
							<span
								class="hidden cursor-grab text-gray-500 select-none sm:block"
								aria-hidden="true"
							>
								⠿
							</span>
							<span class="w-6 shrink-0 text-center text-sm font-bold text-black tabular-nums">
								{i + 1}
							</span>

							<div
								class="aspect-3/4 w-10 shrink-0 overflow-hidden rounded-md border border-black bg-gray-100"
							>
								{#if game.cover_url}
									<img
										src={game.cover_url}
										alt=""
										loading="lazy"
										draggable="false"
										class="h-full w-full object-cover"
									/>
								{/if}
							</div>

							<span class="min-w-0 flex-1 truncate text-sm font-semibold text-black">
								{game.title}
							</span>

							<div class="flex shrink-0 items-center gap-1">
								<button
									type="button"
									onclick={() => moveGame(i, i - 1)}
									disabled={i === 0}
									aria-label="Move {game.title} up"
									class="cursor-pointer rounded-md border border-black bg-white px-2 py-1 text-sm text-black transition-colors hover:border-blue-500 hover:text-blue-500 disabled:cursor-not-allowed disabled:opacity-30"
								>
									↑
								</button>
								<button
									type="button"
									onclick={() => moveGame(i, i + 1)}
									disabled={i === orderedGames.length - 1}
									aria-label="Move {game.title} down"
									class="cursor-pointer rounded-md border border-black bg-white px-2 py-1 text-sm text-black transition-colors hover:border-blue-500 hover:text-blue-500 disabled:cursor-not-allowed disabled:opacity-30"
								>
									↓
								</button>
							</div>
						</li>
					{/each}
				</ol>
			</div>
		{:else}
			<div
				class="grid grid-cols-2 gap-5 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6"
			>
				{#each list.games as game, i (game.game_id)}
					<div class="group relative">
						<a
							href={resolve('/games/[id]', { id: String(game.game_id) })}
							class="flex h-full flex-col overflow-hidden rounded-xl border border-black bg-white shadow-lg transition-colors hover:border-blue-500"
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
									class="absolute top-2.5 left-2.5 rounded-md border border-black bg-white px-2 py-0.5 text-xs font-bold text-black tabular-nums"
								>
									#{i + 1}
								</span>
							</div>

							<div class="border-t border-black p-3">
								<h3
									class="line-clamp-1 text-sm font-semibold text-black transition-colors group-hover:text-blue-500"
									title={game.title}
								>
									{game.title}
								</h3>
								<div class="mt-1.5 text-xs text-gray-500">Added {formatDate(game.added_at)}</div>
							</div>
						</a>

						{#if data.isOwner}
							<button
								type="button"
								onclick={() => handleRemoveGame(game.game_id)}
								disabled={removingGameId === game.game_id}
								aria-label="Remove {game.title} from list"
								title="Remove from list"
								class="absolute top-2.5 right-2.5 cursor-pointer rounded-md border border-black bg-white px-2 py-0.5 text-xs font-bold text-black transition-colors hover:border-red-800 hover:bg-red-200 hover:text-red-800 disabled:opacity-50"
							>
								{removingGameId === game.game_id ? '…' : '✕'}
							</button>
						{/if}
					</div>
				{/each}
			</div>
		{/if}
	</section>
</div>
