<script lang="ts">
	import Icon from '#lib/components/Icon.svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { api, ApiError } from '#lib/api.ts';
	import ListCard from '#lib/components/ListCard.svelte';
	import type { ListSummary, ProfileHref } from '#lib/types.ts';

	let {
		username,
		lists,
		isOwnProfile = false,
		profileHref
	}: {
		username: string;
		lists: ListSummary[];
		isOwnProfile?: boolean;
		profileHref?: ProfileHref;
	} = $props();

	const inputClass =
		'w-full rounded-lg border-black bg-gray-100 text-sm text-black placeholder-gray-500 focus:border-blue-500 focus:bg-white focus:ring-blue-500';

	let showForm = $state(false);
	let title = $state('');
	let description = $state('');
	let isCreating = $state(false);
	let createError = $state('');

	async function handleCreate(e: SubmitEvent) {
		e.preventDefault();
		isCreating = true;
		createError = '';

		try {
			const created = await api.lists.create({
				title: title.trim(),
				description: description.trim()
			});
			await goto(resolve('/lists/[list_id]', { list_id: created.id }));
		} catch (err) {
			createError = err instanceof ApiError ? err.message : 'Failed to create list.';
			isCreating = false;
		}
	}
</script>

<svelte:head>
	<title>{isOwnProfile ? 'Your lists' : `${username}’s lists`} | Game Library</title>
</svelte:head>

<div class="space-y-8">
	<!-- Header -->
	<div class="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
		<div>
			<a
				href={profileHref ?? resolve('/profile/[username]', { username })}
				class="inline-flex items-center gap-1 text-sm text-gray-500 transition-colors hover:text-blue-500"
			>
				<Icon name="arrow-left" />
				Back to profile
			</a>
			<h1 class="mt-1 text-2xl font-bold text-black">
				{isOwnProfile ? 'Your lists' : `${username}’s lists`}
			</h1>
			<p class="mt-1 text-sm text-gray-500">
				{lists.length}
				{lists.length === 1 ? 'list' : 'lists'}
			</p>
		</div>

		{#if isOwnProfile}
			<button
				type="button"
				onclick={() => (showForm = !showForm)}
				aria-expanded={showForm}
				class="cursor-pointer self-start rounded-lg bg-black px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-blue-500 sm:self-auto"
			>
				{showForm ? 'Cancel' : 'New list'}
			</button>
		{/if}
	</div>

	<!-- Create list form -->
	{#if isOwnProfile && showForm}
		<section class="rounded-2xl border border-black bg-white p-6 shadow-lg">
			<h2 class="text-lg font-semibold text-black">Create a list</h2>
			<p class="mt-1 mb-5 text-sm text-gray-500">
				Collect games around a theme, like “Best co-op games”.
			</p>

			{#if createError}
				<div
					role="alert"
					class="mb-5 rounded-lg border border-red-800 bg-red-200 px-4 py-3 text-sm text-red-800"
				>
					{createError}
				</div>
			{/if}

			<form onsubmit={handleCreate} class="max-w-xl space-y-4">
				<div>
					<label for="list-title" class="mb-1 block text-sm font-medium text-gray-500">Title</label>
					<input
						id="list-title"
						type="text"
						required
						maxlength="120"
						bind:value={title}
						placeholder="My favorite RPGs"
						class={inputClass}
					/>
				</div>

				<div>
					<label for="list-description" class="mb-1 block text-sm font-medium text-gray-500">
						Description (optional)
					</label>
					<textarea
						id="list-description"
						rows="3"
						maxlength="2000"
						bind:value={description}
						class={inputClass}></textarea>
				</div>

				<button
					type="submit"
					disabled={isCreating || !title.trim()}
					class="cursor-pointer rounded-lg bg-black px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-blue-500 disabled:cursor-not-allowed disabled:opacity-50"
				>
					{isCreating ? 'Creating...' : 'Create list'}
				</button>
			</form>
		</section>
	{/if}

	<!-- Lists grid -->
	{#if lists.length === 0}
		<div class="rounded-2xl border border-black bg-white p-12 text-center shadow-lg">
			<p class="font-medium text-black">No lists yet.</p>
			<p class="mt-1 text-sm text-gray-500">
				{isOwnProfile
					? 'Create your first list to start collecting games.'
					: `${username} hasn’t created any lists yet.`}
			</p>
		</div>
	{:else}
		<div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
			{#each lists as list (list.id)}
				<ListCard {list} />
			{/each}
		</div>
	{/if}
</div>
