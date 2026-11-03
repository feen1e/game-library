<script lang="ts">
	import { resolve } from '$app/paths';
	import type { UserReviewResult } from '#lib/types.ts';

	let { review }: { review: UserReviewResult } = $props();

	let revealed = $state(false);
	let isBlurred = $derived(review.contains_spoiler && !revealed);

	function formatDate(iso: string) {
		return new Date(iso).toLocaleDateString(undefined, {
			year: 'numeric',
			month: 'short',
			day: 'numeric'
		});
	}
</script>

<article class="flex gap-4 rounded-2xl border border-black bg-white p-4 shadow-lg sm:gap-5 sm:p-6">
	<!-- Cover -->
	<a
		href={resolve('/games/[id]', { id: String(review.game_id) })}
		class="aspect-3/4 w-16 shrink-0 self-start overflow-hidden rounded-lg border border-black bg-gray-100 transition-colors hover:border-blue-500 sm:w-24"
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

	<div class="min-w-0 flex-1 space-y-3">
		<div class="flex flex-wrap items-start justify-between gap-2">
			<div>
				<a
					href={resolve('/games/[id]', { id: String(review.game_id) })}
					class="font-semibold text-black transition-colors hover:text-blue-500"
				>
					{review.game_title}
				</a>
				<div class="text-xs text-gray-500">{formatDate(review.updated_at)}</div>
			</div>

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
	</div>
</article>
