<script lang="ts">
	import Icon from '#lib/components/Icon.svelte';
	import { resolve } from '$app/paths';
	import { ApiError } from '#lib/api.ts';
	import {
		FOLLOWS_PAGE_SIZE,
		type FollowersHref,
		type FollowingHref,
		type FollowStatsResult,
		type FollowUserItem,
		type ProfileHref
	} from '#lib/types.ts';

	let {
		username,
		kind,
		users: initialUsers,
		followStats,
		isOwnProfile = false,
		loadPage,
		profileHref,
		followersHref,
		followingHref
	}: {
		username: string;
		kind: 'followers' | 'following';
		users: FollowUserItem[];
		followStats: FollowStatsResult;
		isOwnProfile?: boolean;
		loadPage: (page: number, limit: number) => Promise<FollowUserItem[]>;
		profileHref?: ProfileHref;
		followersHref?: FollowersHref;
		followingHref?: FollowingHref;
	} = $props();

	let users = $state<FollowUserItem[]>([]);
	let currentPage = $state(1);
	let hasMore = $state(false);
	let isLoadingMore = $state(false);
	let loadError = $state('');

	$effect(() => {
		users = initialUsers;
		currentPage = 1;
		hasMore = initialUsers.length >= FOLLOWS_PAGE_SIZE;
		loadError = '';
	});

	let tabs = $derived([
		{
			id: 'followers' as const,
			label: 'Followers',
			count: followStats.followers_count,
			href:
				followersHref ??
				resolve('/profile/[username]/[kind=follow]', { username, kind: 'followers' })
		},
		{
			id: 'following' as const,
			label: 'Following',
			count: followStats.following_count,
			href:
				followingHref ??
				resolve('/profile/[username]/[kind=follow]', { username, kind: 'following' })
		}
	]);

	async function loadMore() {
		isLoadingMore = true;
		loadError = '';

		try {
			const next = await loadPage(currentPage + 1, FOLLOWS_PAGE_SIZE);
			users = [...users, ...next];
			currentPage += 1;
			hasMore = next.length >= FOLLOWS_PAGE_SIZE;
		} catch (err) {
			loadError = err instanceof ApiError ? err.message : 'Failed to load more users.';
		} finally {
			isLoadingMore = false;
		}
	}

	function formatDate(iso: string) {
		return new Date(iso).toLocaleDateString(undefined, {
			year: 'numeric',
			month: 'short',
			day: 'numeric'
		});
	}

	let emptyMessage = $derived.by(() => {
		if (kind === 'followers') {
			return isOwnProfile ? 'Nobody is following you yet.' : `Nobody is following ${username} yet.`;
		}
		return isOwnProfile
			? 'You aren’t following anyone yet.'
			: `${username} isn’t following anyone yet.`;
	});
</script>

<svelte:head>
	<title>
		{kind === 'followers' ? 'Followers' : 'Following'} · {isOwnProfile ? 'You' : username} | Game Library
	</title>
</svelte:head>

<div class="mx-auto max-w-3xl space-y-8">
	<div>
		<a
			href={profileHref ?? resolve('/profile/[username]', { username })}
			class="inline-flex items-center gap-1 text-sm text-gray-500 transition-colors hover:text-blue-500"
		>
			<Icon name="arrow-left" />
			Back to profile
		</a>
		<h1 class="mt-1 text-2xl font-bold text-black">
			{isOwnProfile ? 'Your connections' : `${username}’s connections`}
		</h1>
	</div>

	<!-- Tabs -->
	<nav
		aria-label="Followers and following"
		class="flex items-center gap-1.5 border-b border-black pb-4"
	>
		{#each tabs as tab (tab.id)}
			<a
				href={tab.href}
				aria-current={kind === tab.id ? 'page' : undefined}
				class="flex items-center gap-2 rounded-lg px-3.5 py-2 text-sm font-medium transition-colors {kind ===
				tab.id
					? 'bg-black text-white'
					: 'text-gray-500 hover:bg-gray-100 hover:text-black'}"
			>
				<span>{tab.label}</span>
				<span
					class="rounded-full px-1.5 py-0.5 text-xs {kind === tab.id
						? 'bg-blue-500 text-white'
						: 'bg-gray-200 text-gray-500'}"
				>
					{tab.count}
				</span>
			</a>
		{/each}
	</nav>

	{#if users.length === 0}
		<div class="rounded-2xl border border-black bg-white p-12 text-center shadow-lg">
			<p class="font-medium text-black">{emptyMessage}</p>
		</div>
	{:else}
		<ul class="grid gap-4 sm:grid-cols-2">
			{#each users as person (person.username)}
				<li>
					<a
						href={resolve('/profile/[username]', { username: person.username })}
						class="group flex h-full items-start gap-4 rounded-xl border border-black bg-white p-4 shadow-lg transition-colors hover:border-blue-500"
					>
						{#if person.avatar_url}
							<img
								src={person.avatar_url}
								alt=""
								loading="lazy"
								class="h-12 w-12 shrink-0 rounded-full object-cover ring-1 ring-blue-500"
							/>
						{:else}
							<div
								class="flex h-12 w-12 shrink-0 items-center justify-center rounded-full bg-blue-500 text-sm font-bold text-white uppercase"
							>
								{person.username.slice(0, 2)}
							</div>
						{/if}

						<div class="min-w-0 flex-1">
							<div
								class="truncate font-semibold text-black transition-colors group-hover:text-blue-500"
							>
								{person.username}
							</div>
							{#if person.bio}
								<p class="mt-0.5 line-clamp-2 text-sm text-gray-500">{person.bio}</p>
							{/if}
							<div class="mt-1.5 text-xs text-gray-500">Since {formatDate(person.followed_at)}</div>
						</div>
					</a>
				</li>
			{/each}
		</ul>

		{#if loadError}
			<div
				role="alert"
				class="rounded-lg border border-red-800 bg-red-200 px-4 py-3 text-sm text-red-800"
			>
				{loadError}
			</div>
		{/if}

		{#if hasMore}
			<div class="flex justify-center">
				<button
					type="button"
					onclick={loadMore}
					disabled={isLoadingMore}
					class="cursor-pointer rounded-lg border border-black bg-white px-5 py-2.5 text-sm font-medium text-black transition-colors hover:border-blue-500 hover:text-blue-500 disabled:cursor-not-allowed disabled:opacity-50"
				>
					{isLoadingMore ? 'Loading...' : 'Load more'}
				</button>
			</div>
		{/if}
	{/if}
</div>
