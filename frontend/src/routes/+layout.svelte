<script lang="ts">
	import './layout.css';
	import { api } from '#lib/api.ts';
	import { afterNavigate, goto, invalidate } from '$app/navigation';
	import { resolve } from '$app/paths';
	import type { LayoutProps } from './$types';

	let { data, children }: LayoutProps = $props();
	let isLoggingOut = $state(false);
	let menuOpen = $state(false);

	afterNavigate(() => {
		menuOpen = false;
	});

	function handleKeydown(e: KeyboardEvent) {
		if (e.key === 'Escape') menuOpen = false;
	}

	async function handleLogout() {
		isLoggingOut = true;
		try {
			await api.auth.logout();
			await invalidate('app:auth');
			menuOpen = false;
			await goto(resolve('/login'));
		} catch (err) {
			console.error('Logout failed:', err);
		} finally {
			isLoggingOut = false;
		}
	}
</script>

<svelte:window onkeydown={handleKeydown} />

<div class="flex min-h-screen flex-col">
	<header class="sticky top-0 z-50 border-b border-black bg-white">
		<nav class="mx-auto flex h-16 max-w-7xl items-center justify-between px-4 sm:px-6 lg:px-8">
			<!-- Left: logo + primary links -->
			<div class="flex items-center gap-8">
				<a href={resolve('/')} class="text-xl font-bold whitespace-nowrap">Game Library</a>

				<div class="hidden items-center gap-6 text-sm font-medium md:flex">
					<a href={resolve('/games')} class="transition-colors hover:text-blue-500">Browse games</a>
					{#if data.user}
						<a href={resolve('/me/library')} class="transition-colors hover:text-blue-500">
							My library
						</a>
						<a href={resolve('/feed')} class="transition-colors hover:text-blue-500">Feed</a>
					{/if}
				</div>
			</div>

			<!-- Right (on desktop): auth controls -->
			<div class="hidden items-center gap-4 md:flex">
				{#if data.user}
					<a
						href={resolve('/me')}
						class="flex items-center gap-2.5 text-sm font-medium hover:text-blue-500"
					>
						{#if data.user.avatar_url}
							<img
								src={data.user.avatar_url}
								alt=""
								class="h-8 w-8 rounded-full object-cover ring-1 ring-blue-500"
							/>
						{:else}
							<div
								class="flex h-8 w-8 items-center justify-center rounded-full bg-blue-500 text-xs font-bold text-white uppercase"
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
						class="cursor-pointer rounded-lg bg-black px-3 py-1.5 text-sm font-medium text-white transition-colors hover:bg-blue-500 disabled:opacity-50"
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

			<!-- Right (on mobile): menu toggle -->
			<button
				type="button"
				onclick={() => (menuOpen = !menuOpen)}
				aria-expanded={menuOpen}
				aria-controls="mobile-menu"
				aria-label={menuOpen ? 'Close menu' : 'Open menu'}
				class="-mr-2 cursor-pointer rounded-lg p-2 transition-colors hover:bg-gray-100 md:hidden"
			>
				<svg
					class="h-6 w-6"
					fill="none"
					viewBox="0 0 24 24"
					stroke="currentColor"
					stroke-width="2"
					stroke-linecap="round"
					aria-hidden="true"
				>
					{#if menuOpen}
						<path d="M6 6l12 12M18 6L6 18" /> <!-- 'x' closing icon -->
					{:else}
						<path d="M4 7h16M4 12h16M4 17h16" /> <!-- hamburger menu icon -->
					{/if}
				</svg>
			</button>
		</nav>

		<!-- Mobile menu -->
		{#if menuOpen}
			<!-- Close by clicking anywhere below the bar -->
			<button
				type="button"
				onclick={() => (menuOpen = false)}
				aria-label="Close menu"
				class="fixed inset-x-0 top-16 bottom-0 -z-10 cursor-default bg-black/30 md:hidden"
			></button>

			<div
				id="mobile-menu"
				class="absolute inset-x-0 top-full border-b border-black bg-white shadow-lg md:hidden"
			>
				<div class="mx-auto max-w-7xl divide-y divide-gray-200 px-4 sm:px-6">
					<div class="flex flex-col py-2 text-base font-medium">
						<a
							href={resolve('/games')}
							class="rounded-lg px-2 py-3 transition-colors hover:bg-gray-100 hover:text-blue-500"
						>
							Browse games
						</a>
						{#if data.user}
							<a
								href={resolve('/me/library')}
								class="rounded-lg px-2 py-3 transition-colors hover:bg-gray-100 hover:text-blue-500"
							>
								My library
							</a>
						{/if}
					</div>

					{#if data.user}
						<div class="flex flex-col py-2 text-base font-medium">
							<a
								href={resolve('/me')}
								class="flex items-center gap-3 rounded-lg px-2 py-3 transition-colors hover:bg-gray-100 hover:text-blue-500"
							>
								{#if data.user.avatar_url}
									<img
										src={data.user.avatar_url}
										alt=""
										class="h-8 w-8 rounded-full object-cover ring-1 ring-blue-500"
									/>
								{:else}
									<div
										class="flex h-8 w-8 items-center justify-center rounded-full bg-blue-500 text-xs font-bold text-white uppercase"
									>
										{data.user.username.slice(0, 2)}
									</div>
								{/if}
								<span>{data.user.username}</span>
							</a>
							<a
								href={resolve('/settings')}
								class="rounded-lg px-2 py-3 transition-colors hover:bg-gray-100 hover:text-blue-500"
							>
								Settings
							</a>
						</div>

						<div class="py-4">
							<button
								onclick={handleLogout}
								disabled={isLoggingOut}
								class="w-full cursor-pointer rounded-lg bg-black px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-blue-500 disabled:opacity-50"
							>
								{isLoggingOut ? 'Logging out...' : 'Log out'}
							</button>
						</div>
					{:else}
						<div class="grid grid-cols-2 gap-3 py-4">
							<a
								href={resolve('/login')}
								class="rounded-lg border border-black px-4 py-2.5 text-center text-sm font-medium transition-colors hover:border-blue-500 hover:text-blue-500"
							>
								Log in
							</a>
							<a
								href={resolve('/register')}
								class="rounded-lg bg-black px-4 py-2.5 text-center text-sm font-medium text-white transition-colors hover:bg-blue-500"
							>
								Sign up
							</a>
						</div>
					{/if}
				</div>
			</div>
		{/if}
	</header>

	<main class="mx-auto w-full max-w-7xl flex-1 px-4 py-8 sm:px-6 lg:px-8">
		{@render children()}
	</main>

	<!-- Attribution required by the terms of the data providers -->
	<footer class="border-t border-black bg-white">
		<div
			class="mx-auto flex max-w-7xl flex-col gap-2 px-4 py-6 text-xs text-gray-500 sm:flex-row sm:items-center sm:justify-between sm:px-6 lg:px-8"
		>
			<p>
				Game data provided by
				<a
					href="https://www.igdb.com"
					target="_blank"
					rel="noopener noreferrer"
					class="font-medium text-black underline transition-colors hover:text-blue-500">IGDB</a
				>. Steam data provided by
				<a
					href="https://steamcommunity.com"
					target="_blank"
					rel="noopener noreferrer"
					class="font-medium text-black underline transition-colors hover:text-blue-500">Steam</a
				>.
			</p>
			<p>
				Not affiliated with Valve Corporation or IGDB. Steam is a trademark of Valve Corporation.
			</p>
		</div>
	</footer>
</div>
