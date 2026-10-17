<script lang="ts">
	import './layout.css';
	import { api } from '#lib/api.ts';
	import { goto, invalidate } from '$app/navigation';
	import { resolve } from '$app/paths';
	import type { LayoutProps } from './$types';

	let { data, children }: LayoutProps = $props();
	let isLoggingOut = $state(false);

	async function handleLogout() {
		isLoggingOut = true;
		try {
			await api.auth.logout();
			await invalidate('app:auth');
			await goto(resolve('/login'));
		} catch (err) {
			console.error('Logout failed:', err);
		} finally {
			isLoggingOut = false;
		}
	}
</script>

<!-- TODO: style -->
<div class="flex min-h-screen flex-col">
	<header class="sticky top-0 z-50 border bg-white">
		<nav class="mx-auto flex h-16 max-w-7xl items-center justify-between px-4 sm:px-6 lg:px-8">
			<!-- basic navigation -->
			<div class="flex items-center gap-8">
				<a href={resolve('/')} class="text-xl font-bold"> Game Library </a>
				<div class="hidden items-center gap-6 text-sm font-medium sm:flex">
					<a href={resolve('/games')} class="transition-colors hover:text-blue-500">Browse Games</a>
					{#if data.user}
						<a href={resolve('/me/library')} class="transition-colors hover:text-blue-500"
							>My Library</a
						>
					{/if}
				</div>
				<!-- TODO add other tabs and search -->
			</div>

			<!-- auth controls -->
			<div class="flex items-center gap-4">
				{#if data.user}
					<a
						href={resolve('/me')}
						class="flex items-center gap-2.5 text-sm font-medium hover:text-blue-500"
					>
						<!-- href={resolve('/profile/[username]', { username: data.user.username })} -->
						{#if data.user.avatar_url}
							<img
								src={data.user.avatar_url}
								alt={data.user.username}
								class="h-8 w-8 rounded-full object-cover ring-1 ring-blue-500"
							/>
						{:else}
							<div
								class="flex h-8 w-8 items-center justify-center rounded-full bg-blue-500 text-xs font-bold uppercase"
							>
								{data.user.username.slice(0, 2)}
							</div>
						{/if}
						<span>{data.user.username}</span>
					</a>

					<a
						href={resolve('/settings')}
						class="px-2 py-1 text-sm transition-colors hover:text-blue-500"
					>
						Settings
					</a>

					<button
						onclick={handleLogout}
						disabled={isLoggingOut}
						class="rounded-lg bg-blue-500 px-3 py-1.5 text-sm font-medium text-white transition-colors hover:bg-black disabled:opacity-50"
					>
						{isLoggingOut ? 'Logging out...' : 'Log out'}
					</button>
				{:else}
					<a
						href={resolve('/login')}
						class="px-3 py-1.5 text-sm font-medium transition-colors hover:text-blue-500"
					>
						Log in
					</a>
					<a
						href={resolve('/register')}
						class="rounded-lg bg-black px-4 py-1.5 text-sm font-medium text-white transition-colors hover:bg-blue-500"
					>
						Sign up
					</a>
				{/if}
			</div>
		</nav>
	</header>

	<main class="mx-auto w-full max-w-7xl flex-1 px-4 py-8 sm:px-6 lg:px-8">
		{@render children()}
	</main>
</div>

<!-- <script lang="ts">
	import './layout.css';
	import DemoLinks from './demo/DemoLinks.svelte';
	import favicon from '#lib/assets/favicon.svg';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

{@render children()}
<DemoLinks /> -->
