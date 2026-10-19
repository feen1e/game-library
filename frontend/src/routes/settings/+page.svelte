<script lang="ts">
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import { api, ApiError } from '#lib/api.ts';
	import type { PageProps } from './$types';
	import type { AuthProvider } from '#lib/types.ts';
	import { untrack } from 'svelte';

	let { data }: PageProps = $props();

	let isSteamConnected = $derived(data.authInfo.linked_providers.includes('steam'));
	let isGoogleConnected = $derived(data.authInfo.linked_providers.includes('google'));

	function connectProvider(provider: AuthProvider) {
		window.location.assign(`/api/v1/auth/${provider}`);
	}

	// OAuth banner state
	const oauthSuccessMap: Record<string, string> = {
		account_linked: 'Social account successfully linked to your profile!',
		already_linked: 'That social account is already linked to your profile.'
	};

	const oauthErrorMap: Record<string, string> = {
		account_linked_elsewhere: 'That social account is already linked to another user.',
		link_failed: 'Failed to link the social account. Please try again.'
	};

	let urlSuccess = $derived.by(() => {
		const code = page.url.searchParams.get('success');
		return code ? (oauthSuccessMap[code] ?? 'Action completed successfully.') : '';
	});

	let urlError = $derived.by(() => {
		const code = page.url.searchParams.get('error');
		return code ? (oauthErrorMap[code] ?? 'An error occurred.') : '';
	});

	// Steam import state
	let isImporting = $state(false);
	let importSuccess = $state('');
	let importError = $state('');

	async function handleSteamImport() {
		isImporting = true;
		importSuccess = '';
		importError = '';
		console.log('Clicked!');

		try {
			console.log('Importing!');
			const res = await api.imports.steam();
			importSuccess = res.message;
		} catch (err) {
			if (err instanceof ApiError) {
				importError = err.message;
			} else {
				importError = 'Failed to start Steam import. Please try again.';
			}
		} finally {
			isImporting = false;
		}
	}

	// Set credentials state
	let email = $state(untrack(() => data.authInfo.email ?? ''));
	let password = $state('');
	let confirmPassword = $state('');
	let isSavingCredentials = $state(false);
	let credentialsSuccess = $state('');
	let credentialsError = $state('');

	async function handleSaveCredentials(e: SubmitEvent) {
		e.preventDefault();
		credentialsSuccess = '';
		credentialsError = '';

		if (password.length < 16) {
			credentialsError = 'Password must be at least 16 characters long.';
			return;
		}

		if (password !== confirmPassword) {
			credentialsError = 'Passwords do not match.';
			return;
		}

		isSavingCredentials = true;

		try {
			const res = await api.auth.setCredentials({
				email: email.trim(),
				password
			});
			credentialsSuccess = res.message;
			password = '';
			confirmPassword = '';
		} catch (err) {
			if (err instanceof ApiError) {
				credentialsError = err.message;
			} else {
				credentialsError = 'Failed to update credentials. Please try again.';
			}
		} finally {
			isSavingCredentials = false;
		}
	}
</script>

<svelte:head>
	<title>Account Settings | GameLibrary</title>
</svelte:head>

<div class="mx-auto max-w-3xl space-y-8">
	<div>
		<h1 class="text-2xl font-bold text-black">Account Settings</h1>
		<p class="mt-1 text-sm text-gray-500">
			Manage connected accounts, import your games, and configure login credentials for
			<span class="font-medium text-black">{data.user.username}</span>.
		</p>
	</div>

	<!-- OAuth Callback Feedback Banners -->
	{#if urlSuccess}
		<div
			role="status"
			class="rounded-lg border border-emerald-800/80 bg-emerald-950/60 px-4 py-3 text-sm text-emerald-200"
		>
			{urlSuccess}
		</div>
	{/if}

	{#if urlError}
		<div
			role="alert"
			class="rounded-lg border border-red-800 bg-red-200 px-4 py-3 text-sm text-red-800"
		>
			{urlError}
		</div>
	{/if}

	<!-- Section 1: social accounts linking -->
	<section class="rounded-2xl border border-black bg-white p-6 shadow-lg">
		<h2 class="text-lg font-semibold text-black">Connected accounts</h2>
		<p class="mt-1 mb-5 text-sm text-gray-500">Connect your Steam or Google account</p>

		<div class="grid gap-4 sm:grid-cols-2">
			<!-- Steam card -->
			<div class="flex items-center justify-between rounded-xl border border-black bg-gray-100 p-4">
				<div class="flex items-center gap-3">
					<span class="font-medium text-black">Steam</span>
					{#if isSteamConnected}
						<span
							class="rounded-full border border-emerald-950 bg-emerald-200 px-2.5 py-0.5 text-xs font-medium text-emerald-950"
						>
							Connected
						</span>
					{/if}
				</div>

				{#if !isSteamConnected}
					<button
						type="button"
						onclick={() => connectProvider('steam')}
						class="cursor-pointer rounded-lg border bg-black px-3 py-1.5 text-xs font-medium text-white transition-colors hover:bg-blue-500"
					>
						Connect
					</button>
				{/if}
			</div>

			<!-- Google card -->
			<div class="flex items-center justify-between rounded-xl border border-black bg-gray-100 p-4">
				<div class="flex items-center gap-3">
					<span class="font-medium text-black">Google</span>
					{#if isGoogleConnected}
						<span
							class="rounded-full border border-emerald-950 bg-emerald-200 px-2.5 py-0.5 text-xs font-medium text-emerald-950"
						>
							Connected
						</span>
					{/if}
				</div>

				{#if !isGoogleConnected}
					<button
						type="button"
						onclick={() => connectProvider('google')}
						class="cursor-pointer rounded-lg border bg-black px-3 py-1.5 text-xs font-medium text-white transition-colors hover:bg-blue-500"
					>
						Connect
					</button>
				{/if}
			</div>
		</div>
	</section>

	<!-- Section 2: steam import -->
	<section class="rounded-2xl border border-black bg-white p-6 shadow-lg">
		<div class="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
			<div>
				<h2 class="text-lg font-semibold text-black">Steam library sync</h2>
				<p class="mt-1 text-sm text-gray-500">
					Import your owned games and playtime from Steam in the background. Make sure your Steam
					account is connected and your Game Details privacy is set to Public.
				</p>
			</div>

			<button
				type="button"
				onclick={handleSteamImport}
				disabled={isImporting}
				class="shrink-0 cursor-pointer rounded-lg bg-black px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-blue-500 disabled:opacity-50"
			>
				{isImporting ? 'Queueing Import...' : 'Import from Steam'}
			</button>
		</div>

		{#if importSuccess}
			<div
				role="status"
				class="mt-4 flex items-center justify-between rounded-lg border border-emerald-950 bg-emerald-200 px-4 py-3 text-sm text-emerald-950"
			>
				<span>{importSuccess}</span>
				<a
					href={resolve('/me/library')}
					class="ml-4 font-medium text-emerald-950 underline hover:text-black"
				>
					View Library
				</a>
			</div>
		{/if}

		{#if importError}
			<div
				role="alert"
				class="mt-4 rounded-lg border border-red-800 bg-red-200 px-4 py-3 text-sm text-red-800"
			>
				{importError}
			</div>
		{/if}
	</section>

	<!-- Section 3: email and password credentials -->
	<section class="rounded-2xl border border-black bg-white p-6 shadow-lg">
		<h2 class="text-lg font-semibold text-black">Email & password</h2>
		<p class="mt-1 mb-5 text-sm text-gray-500">
			Signed up with Steam or Google? Add an email address and password here so you can also log in
			directly.
		</p>

		{#if credentialsSuccess}
			<div
				role="status"
				class="mb-5 rounded-lg border border-emerald-950 bg-emerald-200 px-4 py-3 text-sm text-emerald-950"
			>
				{credentialsSuccess}
			</div>
		{/if}

		{#if credentialsError}
			<div
				role="alert"
				class="mb-5 rounded-lg border border-red-800 bg-red-200 px-4 py-3 text-sm text-red-800"
			>
				{credentialsError}
			</div>
		{/if}

		<form onsubmit={handleSaveCredentials} class="max-w-md space-y-4">
			<div>
				<label for="settings-email" class="mb-1 block text-sm font-medium text-gray-500">
					Email address
				</label>
				<input
					id="settings-email"
					type="email"
					required
					autocomplete="email"
					bind:value={email}
					placeholder="user@email.com"
					class="w-full rounded-lg border-black bg-gray-100 text-sm text-black placeholder-gray-500 focus:border-blue-500 focus:bg-white focus:ring-blue-500"
				/>
			</div>

			<div>
				<label for="settings-password" class="mb-1 block text-sm font-medium text-gray-500">
					New password
				</label>
				<input
					id="settings-password"
					type="password"
					required
					minlength="16"
					autocomplete="new-password"
					bind:value={password}
					placeholder="At least 16 characters"
					class="w-full rounded-lg border-black bg-gray-100 text-sm text-black placeholder-gray-500 focus:border-blue-500 focus:bg-white focus:ring-blue-500"
				/>
			</div>

			<div>
				<label for="settings-confirm-password" class="mb-1 block text-sm font-medium text-gray-500">
					Confirm new password
				</label>
				<input
					id="settings-confirm-password"
					type="password"
					required
					minlength="16"
					autocomplete="new-password"
					bind:value={confirmPassword}
					placeholder="Repeat your new password"
					class="w-full rounded-lg border-black bg-gray-100 text-sm text-black placeholder-gray-500 focus:border-blue-500 focus:bg-white focus:ring-blue-500"
				/>
			</div>

			<button
				type="submit"
				disabled={isSavingCredentials}
				class="cursor-pointer rounded-lg bg-black px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-blue-500 disabled:opacity-50"
			>
				{isSavingCredentials ? 'Saving...' : 'Save Credentials'}
			</button>
		</form>
	</section>
</div>
