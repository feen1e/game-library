<script lang="ts">
	import { resolve } from '$app/paths';
	import { api } from '#lib/api.ts';
	import type { PopularReviewResult } from '#lib/types.ts';
	import { untrack } from 'svelte';

	let {
		review,
		canGiveKudos = false
	}: {
		review: PopularReviewResult;
		canGiveKudos?: boolean;
	} = $props();

	let hasKudos = $state(untrack(() => review.has_kudos));
	let kudosCount = $state(untrack(() => review.kudos_count));
	let isPending = $state(false);
	let revealed = $state(false);
	let isBlurred = $derived(review.contains_spoiler && !revealed);

	function formatDate(iso: string) {
		return new Date(iso).toLocaleDateString(undefined, {
			year: 'numeric',
			month: 'short',
			day: 'numeric'
		});
	}

	async function toggleKudos() {
		if (!canGiveKudos || isPending) return;
		isPending = true;

		const wasGiven = hasKudos;
		const previousCount = kudosCount;

		// Optimistic update
		hasKudos = !wasGiven;
		kudosCount += wasGiven ? -1 : 1;

		try {
			if (wasGiven) {
				await api.reviews.removeKudos(review.game_id, review.user_id);
			} else {
				await api.reviews.giveKudos(review.game_id, review.user_id);
			}
		} catch (err) {
			// Roll back on failure
			hasKudos = wasGiven;
			kudosCount = previousCount;
			console.error('Failed to toggle kudos:', err);
		} finally {
			isPending = false;
		}
	}
</script>

<article class="flex h-full gap-4 rounded-2xl border border-black bg-white p-4 shadow-lg sm:p-5">
	<!-- Game cover -->
	<a
		href={resolve('/games/[id]', { id: String(review.game_id) })}
		class="aspect-3/4 w-16 shrink-0 self-start overflow-hidden rounded-lg border border-black bg-gray-100 transition-colors hover:border-blue-500 sm:w-20"
	>
		{#if review.cover_url}
			<img
				src={review.cover_url}
				alt={review.game_title}
				loading="lazy"
				class="h-full w-full object-cover"
			/>
		{:else}
			<div
				class="flex h-full w-full items-center justify-center p-1 text-center text-[10px] text-gray-500"
			>
				{review.game_title}
			</div>
		{/if}
	</a>

	<div class="flex min-w-0 flex-1 flex-col gap-3">
		<!-- Game title + rating -->
		<div class="flex flex-wrap items-center justify-between gap-2">
			<a
				href={resolve('/games/[id]', { id: String(review.game_id) })}
				class="font-semibold text-black transition-colors hover:text-blue-500"
			>
				{review.game_title}
			</a>
			{#if review.rating != null}
				<span
					class="rounded-md border border-black bg-white px-2 py-0.5 text-xs font-bold text-black"
				>
					★ {review.rating}/10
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
				{review.review}
			</p>

			<!-- Spoiler overlay -->
			{#if isBlurred}
				<div
					class="z-10 col-start-1 row-start-1 flex flex-col items-center justify-center py-2 text-center"
				>
					<p class="mb-0.5 text-sm font-semibold text-black">Spoiler warning</p>
					<p class="mb-2.5 text-xs text-gray-600">
						This review contains spoilers for {review.game_title}.
					</p>
					<button
						type="button"
						onclick={() => (revealed = true)}
						class="cursor-pointer rounded-lg bg-black px-3.5 py-1.5 text-xs font-medium text-white transition-colors hover:bg-blue-500"
					>
						Reveal review
					</button>
				</div>
			{/if}
		</div>

		<!-- Footer: author + kudos -->
		<div class="mt-auto flex items-center justify-between gap-3 border-t border-black pt-3">
			<a
				href={resolve('/profile/[username]', { username: review.username })}
				class="group flex min-w-0 items-center gap-2"
			>
				{#if review.avatar_url}
					<img
						src={review.avatar_url}
						alt=""
						class="h-7 w-7 shrink-0 rounded-full object-cover ring-1 ring-blue-500"
					/>
				{:else}
					<div
						class="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-blue-500 text-[10px] font-bold text-white uppercase"
					>
						{review.username.slice(0, 2)}
					</div>
				{/if}
				<span class="min-w-0">
					<span
						class="block truncate text-xs font-semibold text-black transition-colors group-hover:text-blue-500"
					>
						{review.username}
					</span>
					<span class="block text-[11px] text-gray-500">{formatDate(review.updated_at)}</span>
				</span>
			</a>

			{#if canGiveKudos}
				<button
					type="button"
					onclick={toggleKudos}
					disabled={isPending}
					aria-pressed={hasKudos}
					title={hasKudos ? 'Remove your kudos' : 'Give kudos to this review'}
					class="inline-flex shrink-0 cursor-pointer items-center gap-2 rounded-lg border px-3 py-1.5 text-xs font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-50 {hasKudos
						? 'border-blue-500 bg-blue-500 text-white'
						: 'border-black bg-white text-black hover:border-blue-500 hover:text-blue-500'}"
				>
					<span>▲ Kudos</span>
					<span class="tabular-nums">{kudosCount}</span>
				</button>
			{:else}
				<div
					title="Log in to give kudos"
					class="inline-flex shrink-0 items-center gap-2 rounded-lg border border-gray-300 bg-gray-100 px-3 py-1.5 text-xs font-medium text-gray-500"
				>
					<span>▲ Kudos</span>
					<span class="tabular-nums">{kudosCount}</span>
				</div>
			{/if}
		</div>
	</div>
</article>
