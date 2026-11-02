<script lang="ts">
	import { resolve } from '$app/paths';
	import { statusBadgeStyles } from '#lib/status.ts';
	import type { FeedItemResult } from '#lib/types.ts';

	let {
		items,
		emptyMessage = 'Nothing here yet.'
	}: {
		items: FeedItemResult[];
		emptyMessage?: string;
	} = $props();

	let revealedSpoilers = $state<Record<number, boolean>>({});

	function timeAgo(iso: string) {
		const seconds = Math.max(0, Math.round((Date.now() - new Date(iso).getTime()) / 1000));
		const rtf = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });

		if (seconds < 60) return 'just now';
		if (seconds < 3600) return rtf.format(-Math.floor(seconds / 60), 'minute');
		if (seconds < 86400) return rtf.format(-Math.floor(seconds / 3600), 'hour');
		if (seconds < 7 * 86400) return rtf.format(-Math.floor(seconds / 86400), 'day');
		return new Date(iso).toLocaleDateString(undefined, {
			year: 'numeric',
			month: 'short',
			day: 'numeric'
		});
	}
</script>

{#if items.length === 0}
	<div class="rounded-2xl border border-black bg-white p-12 text-center shadow-lg">
		<p class="font-medium text-black">{emptyMessage}</p>
	</div>
{:else}
	<div class="space-y-4">
		{#each items as item, i (i)}
			<article class="flex gap-4 rounded-2xl border border-black bg-white p-4 shadow-lg sm:p-6">
				<!-- Avatar -->
				<a href={resolve('/profile/[username]', { username: item.username })} class="shrink-0">
					{#if item.avatar_url}
						<img
							src={item.avatar_url}
							alt=""
							class="h-10 w-10 rounded-full object-cover ring-1 ring-blue-500"
						/>
					{:else}
						<div
							class="flex h-10 w-10 items-center justify-center rounded-full bg-blue-500 text-xs font-bold text-white uppercase"
						>
							{item.username.slice(0, 2)}
						</div>
					{/if}
				</a>

				<div class="min-w-0 flex-1 space-y-3">
					<!-- Summary line -->
					<div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-1">
						<p class="flex flex-wrap items-center gap-x-1.5 gap-y-1 text-sm text-gray-500">
							<a
								href={resolve('/profile/[username]', { username: item.username })}
								class="font-semibold text-black transition-colors hover:text-blue-500"
							>
								{item.username}
							</a>
							{#if item.event_type === 'review'}
								<span>wrote a review</span>
							{:else}
								<span>
									{item.game_count === 1
										? 'logged a game as'
										: `logged ${item.game_count} games as`}
								</span>
								<span
									class="rounded-md border px-2 py-0.5 text-[11px] font-medium capitalize {statusBadgeStyles[
										item.status
									]}"
								>
									{item.status}
								</span>
							{/if}
						</p>
						<time datetime={item.updated_at} class="text-xs text-gray-500">
							{timeAgo(item.updated_at)}
						</time>
					</div>

					{#if item.event_type === 'review'}
						{@const game = item.games[0]}
						{#if game}
							<div class="flex gap-4">
								<a
									href={resolve('/games/[id]', { id: String(game.game_id) })}
									class="aspect-3/4 w-14 shrink-0 self-start overflow-hidden rounded-lg border border-black bg-gray-100 transition-colors hover:border-blue-500 sm:w-20"
								>
									{#if game.cover_url}
										<img
											src={game.cover_url}
											alt={game.title}
											loading="lazy"
											class="h-full w-full object-cover"
										/>
									{:else}
										<div
											class="flex h-full w-full items-center justify-center p-1 text-center text-[10px] text-gray-500"
										>
											{game.title}
										</div>
									{/if}
								</a>

								<div class="min-w-0 flex-1 space-y-2">
									<div class="flex flex-wrap items-center gap-2">
										<a
											href={resolve('/games/[id]', { id: String(game.game_id) })}
											class="font-semibold text-black transition-colors hover:text-blue-500"
										>
											{game.title}
										</a>
										{#if item.rating != null}
											<span
												class="rounded-md border border-black bg-white px-2 py-0.5 text-xs font-bold text-black"
											>
												★ {item.rating}/10
											</span>
										{/if}
									</div>

									<!-- Review block -->
									{#if item.review}
										{@const isBlurred = item.contains_spoiler && !revealedSpoilers[i]}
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
														This review contains spoilers for {game.title}.
													</p>
													<button
														type="button"
														onclick={() => (revealedSpoilers[i] = true)}
														class="cursor-pointer rounded-lg bg-black px-3.5 py-1.5 text-xs font-medium text-white transition-colors hover:bg-blue-500"
													>
														Reveal review
													</button>
												</div>
											{/if}
										</div>
									{/if}
								</div>
							</div>
						{/if}
					{:else}
						<!-- Library event -->
						<div class="flex flex-wrap gap-3">
							{#each item.games as game (game.game_id)}
								<a
									href={resolve('/games/[id]', { id: String(game.game_id) })}
									title={game.title}
									class="group relative aspect-3/4 w-16 overflow-hidden rounded-lg border border-black bg-gray-100 transition-colors hover:border-blue-500 sm:w-20"
								>
									{#if game.cover_url}
										<img
											src={game.cover_url}
											alt={game.title}
											loading="lazy"
											class="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105"
										/>
									{:else}
										<div
											class="flex h-full w-full items-center justify-center p-1 text-center text-[10px] text-gray-500"
										>
											{game.title}
										</div>
									{/if}

									{#if game.rating != null}
										<span
											class="absolute right-1 bottom-1 rounded border border-black bg-white px-1 text-[10px] font-bold text-black"
										>
											★ {game.rating}
										</span>
									{/if}
								</a>
							{/each}

							{#if item.game_count > item.games.length}
								<div
									class="flex aspect-3/4 w-16 items-center justify-center rounded-lg border border-black bg-gray-100 text-xs font-medium text-gray-500 sm:w-20"
								>
									+{item.game_count - item.games.length}
								</div>
							{/if}
						</div>
					{/if}
				</div>
			</article>
		{/each}
	</div>
{/if}
