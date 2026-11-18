<script lang="ts">
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import { goto, invalidate } from '$app/navigation';
	import { api, ApiError } from '#lib/api.ts';
	import type { PageProps } from './$types';
	import type { AuthProvider, ImportStatusResponse } from '#lib/types.ts';
	import { canUnlinkProvider } from '#lib/accounts.ts';
	import {
		describeImport,
		isImportActive,
		STEAM_PRIVACY_URL,
		type ImportSource,
		type ImportTone
	} from '#lib/importStatus.ts';
	import { untrack } from 'svelte';

	let { data }: PageProps = $props();

	const MIN_PASSWORD_LENGTH = 16;

	const inputClass =
		'w-full rounded-lg border-black bg-gray-100 text-sm text-black placeholder-gray-500 focus:border-blue-500 focus:bg-white focus:ring-blue-500';
	const labelClass = 'mb-1 block text-sm font-medium text-gray-500';
	const primaryButtonClass =
		'cursor-pointer rounded-lg bg-black px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-blue-500 disabled:cursor-not-allowed disabled:opacity-50';

	const providers: { id: AuthProvider; label: string }[] = [
		{ id: 'steam', label: 'Steam' },
		{ id: 'google', label: 'Google' }
	];

	let isSteamConnected = $derived(data.authInfo.linked_providers.includes('steam'));
	let hasPassword = $derived(data.authInfo.has_password);
	let canUnlink = $derived(canUnlinkProvider(data.authInfo));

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

	type FormState = { saving: boolean; success: string; error: string };

	function newFormState(): FormState {
		return { saving: false, success: '', error: '' };
	}

	async function submitForm(
		form: FormState,
		action: () => Promise<string>,
		fallbackError: string
	): Promise<boolean> {
		form.saving = true;
		form.success = '';
		form.error = '';

		try {
			form.success = await action();
			return true;
		} catch (err) {
			form.error = err instanceof ApiError ? err.message : fallbackError;
			return false;
		} finally {
			form.saving = false;
		}
	}

	// Unlinking providers
	let unlinkForm = $state(newFormState());

	async function disconnectProvider(provider: AuthProvider) {
		const ok = await submitForm(
			unlinkForm,
			async () => (await api.auth.unlinkProvider(provider)).message,
			'Failed to disconnect the account. Please try again.'
		);
		if (ok) {
			await invalidate('app:settings');
		}
	}

	// Steam import state
	const IMPORT_POLL_INTERVAL_MS = 3000;

	const importSources: { source: ImportSource; label: string; button: string }[] = [
		{ source: 'library', label: 'Library', button: 'Import library' },
		{ source: 'wishlist', label: 'Wishlist', button: 'Import wishlist' }
	];

	let importStatus = $state<ImportStatusResponse>({ library: null, wishlist: null });
	let importStarting = $state<ImportSource | null>(null);
	let importError = $state('');

	let anyImportActive = $derived(
		isImportActive(importStatus.library) || isImportActive(importStatus.wishlist)
	);

	async function refreshImportStatus() {
		try {
			importStatus = await api.imports.steamStatus();
		} catch {
			// keep the last known status; the next poll will try again
		}
	}

	// load the status of the last import when the page opens
	$effect(() => {
		if (!isSteamConnected) return;
		untrack(() => refreshImportStatus());
	});

	// poll while any import is queued or running
	$effect(() => {
		if (!anyImportActive) return;
		const interval = setInterval(refreshImportStatus, IMPORT_POLL_INTERVAL_MS);
		return () => clearInterval(interval);
	});

	async function startImport(source: ImportSource) {
		importStarting = source;
		importError = '';

		try {
			if (source === 'wishlist') {
				await api.imports.steamWishlist();
			} else {
				await api.imports.steam();
			}
			await refreshImportStatus();
		} catch (err) {
			importError =
				err instanceof ApiError ? err.message : 'Failed to start Steam import. Please try again.';
		} finally {
			importStarting = null;
		}
	}

	const toneClass: Record<ImportTone, string> = {
		info: 'border-blue-900 bg-blue-100 text-blue-900',
		success: 'border-emerald-950 bg-emerald-200 text-emerald-950',
		error: 'border-red-800 bg-red-200 text-red-800'
	};

	// Profile (bio)
	const MAX_BIO_LENGTH = 500;
	let bio = $state(untrack(() => data.user.bio ?? ''));
	let bioForm = $state(newFormState());
	let bioUnchanged = $derived(bio.trim() === (data.user.bio ?? ''));

	async function handleUpdateBio(e: SubmitEvent) {
		e.preventDefault();

		const ok = await submitForm(
			bioForm,
			async () => (await api.profile.updateProfile({ bio: bio.trim() })).message,
			'Failed to update profile. Please try again.'
		);

		if (ok) {
			await invalidate('app:auth');
		}
	}

	// Delete account
	let deleteConfirmUsername = $state('');
	let deletePassword = $state('');
	let deleteForm = $state(newFormState());
	let deleteConfirmed = $derived(
		deleteConfirmUsername.trim().toLowerCase() === data.user.username.toLowerCase()
	);

	async function handleDeleteAccount(e: SubmitEvent) {
		e.preventDefault();
		if (!deleteConfirmed) return;

		const ok = await submitForm(
			deleteForm,
			async () =>
				(
					await api.auth.deleteAccount({
						confirm_username: deleteConfirmUsername.trim(),
						password: hasPassword ? deletePassword : undefined
					})
				).message,
			'Failed to delete account. Please try again.'
		);

		if (ok) {
			await goto(resolve('/'), { invalidateAll: true });
		}
	}

	// Username
	let newUsername = $state(untrack(() => data.user.username));
	let usernameForm = $state(newFormState());
	let usernameUnchanged = $derived(newUsername.trim() === data.user.username);

	async function handleChangeUsername(e: SubmitEvent) {
		e.preventDefault();
		const username = newUsername.trim();

		const ok = await submitForm(
			usernameForm,
			async () => (await api.auth.changeUsername({ username })).message,
			'Failed to update username. Please try again.'
		);

		if (ok) {
			await invalidate('app:auth');
			await invalidate('app:settings');
		}
	}

	// Set credentials (only for accounts without a password)
	let setEmail = $state(untrack(() => data.authInfo.email ?? ''));
	let setPassword = $state('');
	let setConfirmPassword = $state('');
	let setCredentialsForm = $state(newFormState());

	async function handleSetCredentials(e: SubmitEvent) {
		e.preventDefault();

		if (setPassword.length < MIN_PASSWORD_LENGTH) {
			setCredentialsForm.success = '';
			setCredentialsForm.error = `Password must be at least ${MIN_PASSWORD_LENGTH} characters long.`;
			return;
		}
		if (setPassword !== setConfirmPassword) {
			setCredentialsForm.success = '';
			setCredentialsForm.error = 'Passwords do not match.';
			return;
		}

		const ok = await submitForm(
			setCredentialsForm,
			async () =>
				(await api.auth.setCredentials({ email: setEmail.trim(), password: setPassword })).message,
			'Failed to set credentials. Please try again.'
		);

		if (ok) {
			setPassword = '';
			setConfirmPassword = '';
			await invalidate('app:settings');
		}
	}

	// Change email (accounts with a password)
	let newEmail = $state('');
	let emailCurrentPassword = $state('');
	let emailForm = $state(newFormState());

	async function handleChangeEmail(e: SubmitEvent) {
		e.preventDefault();

		const ok = await submitForm(
			emailForm,
			async () =>
				(
					await api.auth.changeEmail({
						email: newEmail.trim(),
						current_password: emailCurrentPassword
					})
				).message,
			'Failed to update email. Please try again.'
		);

		if (ok) {
			newEmail = '';
			emailCurrentPassword = '';
			await invalidate('app:settings');
		}
	}

	// Change password (accounts with a password)
	let currentPassword = $state('');
	let newPassword = $state('');
	let confirmNewPassword = $state('');
	let passwordForm = $state(newFormState());

	async function handleChangePassword(e: SubmitEvent) {
		e.preventDefault();

		if (newPassword.length < MIN_PASSWORD_LENGTH) {
			passwordForm.success = '';
			passwordForm.error = `Password must be at least ${MIN_PASSWORD_LENGTH} characters long.`;
			return;
		}
		if (newPassword !== confirmNewPassword) {
			passwordForm.success = '';
			passwordForm.error = 'Passwords do not match.';
			return;
		}

		const ok = await submitForm(
			passwordForm,
			async () =>
				(
					await api.auth.changePassword({
						current_password: currentPassword,
						new_password: newPassword
					})
				).message,
			'Failed to update password. Please try again.'
		);

		if (ok) {
			currentPassword = '';
			newPassword = '';
			confirmNewPassword = '';
		}
	}
</script>

{#snippet feedback(form: FormState)}
	{#if form.success}
		<div
			role="status"
			class="mb-5 rounded-lg border border-emerald-950 bg-emerald-200 px-4 py-3 text-sm text-emerald-950"
		>
			{form.success}
		</div>
	{/if}

	{#if form.error}
		<div
			role="alert"
			class="mb-5 rounded-lg border border-red-800 bg-red-200 px-4 py-3 text-sm text-red-800"
		>
			{form.error}
		</div>
	{/if}
{/snippet}

<svelte:head>
	<title>Account Settings | Game Library</title>
</svelte:head>

<div class="mx-auto max-w-3xl space-y-8">
	<div>
		<h1 class="text-2xl font-bold text-black">Account settings</h1>
		<p class="mt-1 text-sm text-gray-500">
			Manage connected accounts, import your games, and update the account details for
			<span class="font-medium text-black">{data.user.username}</span>.
		</p>
	</div>

	<!-- OAuth callback feedback banners -->
	{#if urlSuccess}
		<div
			role="status"
			class="rounded-lg border border-emerald-950 bg-emerald-200 px-4 py-3 text-sm text-emerald-950"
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
		<p class="mt-1 mb-5 text-sm text-gray-500">
			Connect or disconnect your Steam and Google accounts
		</p>

		{@render feedback(unlinkForm)}

		<div class="grid gap-4 sm:grid-cols-2">
			{#each providers as provider (provider.id)}
				{@const connected = data.authInfo.linked_providers.includes(provider.id)}
				<div
					class="flex items-center justify-between rounded-xl border border-black bg-gray-100 p-4"
				>
					<div class="flex items-center gap-3">
						<span class="font-medium text-black">{provider.label}</span>
						{#if connected}
							<span
								class="rounded-full border border-emerald-950 bg-emerald-200 px-2.5 py-0.5 text-xs font-medium text-emerald-950"
							>
								Connected
							</span>
						{/if}
					</div>

					{#if connected}
						<button
							type="button"
							onclick={() => disconnectProvider(provider.id)}
							disabled={unlinkForm.saving || !canUnlink}
							title={canUnlink
								? undefined
								: 'Set a password or connect another account before disconnecting this one'}
							class="cursor-pointer rounded-lg border border-black bg-white px-3 py-1.5 text-xs font-medium text-black transition-colors hover:border-red-800 hover:text-red-800 disabled:cursor-not-allowed disabled:opacity-50"
						>
							Disconnect
						</button>
					{:else}
						<button
							type="button"
							onclick={() => connectProvider(provider.id)}
							class="cursor-pointer rounded-lg border bg-black px-3 py-1.5 text-xs font-medium text-white transition-colors hover:bg-blue-500"
						>
							Connect
						</button>
					{/if}
				</div>
			{/each}
		</div>
		{#if !canUnlink}
			<p class="mt-3 text-xs text-gray-500">
				This is your only sign-in method. Set a password below or connect another account to be able
				to disconnect it.
			</p>
		{/if}
	</section>

	<!-- Section 2: steam import -->
	<section class="rounded-2xl border border-black bg-white p-6 shadow-lg">
		<h2 class="text-lg font-semibold text-black">Steam sync</h2>
		<p class="mt-1 mb-5 text-sm text-gray-500">
			Import your owned games with playtime, or your wishlist, from Steam. Imports run in the
			background. Your Steam account must be connected, and your game details and wishlist must be
			visible to the public.
		</p>

		{#if importError}
			<div
				role="alert"
				class="mb-4 rounded-lg border border-red-800 bg-red-200 px-4 py-3 text-sm text-red-800"
			>
				{importError}
			</div>
		{/if}

		<div class="space-y-4">
			{#each importSources as item (item.source)}
				{@const status = importStatus[item.source]}
				<div class="rounded-lg border border-gray-300 p-4">
					<div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
						<span class="font-medium text-black">{item.label}</span>
						<button
							type="button"
							onclick={() => startImport(item.source)}
							disabled={!isSteamConnected || importStarting !== null || isImportActive(status)}
							class="shrink-0 cursor-pointer rounded-lg bg-black px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-blue-500 disabled:cursor-not-allowed disabled:opacity-50"
						>
							{#if importStarting === item.source}
								Queueing...
							{:else if isImportActive(status)}
								Importing...
							{:else}
								{item.button}
							{/if}
						</button>
					</div>

					{#if status}
						{@const info = describeImport(item.source, status)}
						<div
							role={info.tone === 'error' ? 'alert' : 'status'}
							aria-live="polite"
							class="mt-3 rounded-lg border px-4 py-3 text-sm {toneClass[info.tone]}"
						>
							<p>{info.text}</p>
							<div class="mt-2 flex flex-wrap gap-4">
								{#if info.showPrivacyLink}
									<a
										href={STEAM_PRIVACY_URL}
										target="_blank"
										rel="external noopener noreferrer"
										class="font-medium underline hover:text-black"
									>
										Open Steam privacy settings
									</a>
								{/if}
								{#if status.state === 'completed' && status.imported > 0}
									<a
										href={resolve('/profile/[username]/library', { username: data.user.username })}
										class="font-medium underline hover:text-black"
									>
										View library
									</a>
								{/if}
							</div>
						</div>
					{/if}
				</div>
			{/each}
		</div>

		{#if !isSteamConnected}
			<p class="mt-4 text-sm text-gray-500">Connect your Steam account above to enable imports.</p>
		{/if}
	</section>

	<!-- Section 3: profile -->
	<section class="rounded-2xl border border-black bg-white p-6 shadow-lg">
		<h2 class="text-lg font-semibold text-black">Profile</h2>
		<p class="mt-1 mb-5 text-sm text-gray-500">A short description shown on your profile page.</p>

		{@render feedback(bioForm)}

		<form onsubmit={handleUpdateBio} class="space-y-4">
			<div>
				<label for="settings-bio" class={labelClass}>Bio</label>
				<textarea
					id="settings-bio"
					rows="4"
					maxlength={MAX_BIO_LENGTH}
					bind:value={bio}
					placeholder="Tell others what you like to play"
					class={inputClass}></textarea>
				<p class="mt-1 text-right text-xs text-gray-500">{bio.length}/{MAX_BIO_LENGTH}</p>
			</div>

			<button type="submit" disabled={bioForm.saving || bioUnchanged} class={primaryButtonClass}>
				{bioForm.saving ? 'Saving...' : 'Save profile'}
			</button>
		</form>
	</section>

	<!-- Section 4: username -->
	<section class="rounded-2xl border border-black bg-white p-6 shadow-lg">
		<h2 class="text-lg font-semibold text-black">Username</h2>
		<p class="mt-1 mb-5 text-sm text-gray-500">
			This is how you appear to other users, and it's part of your profile link.
		</p>

		{@render feedback(usernameForm)}

		<form onsubmit={handleChangeUsername} class="max-w-md space-y-4">
			<div>
				<label for="settings-username" class={labelClass}>Username</label>
				<input
					id="settings-username"
					type="text"
					required
					autocomplete="username"
					bind:value={newUsername}
					class={inputClass}
				/>
			</div>

			<button
				type="submit"
				disabled={usernameForm.saving || usernameUnchanged}
				class={primaryButtonClass}
			>
				{usernameForm.saving ? 'Saving...' : 'Change username'}
			</button>
		</form>
	</section>

	<!-- Section 5: email & password -->
	<section class="rounded-2xl border border-black bg-white p-6 shadow-lg">
		<h2 class="text-lg font-semibold text-black">Email & password</h2>

		<!-- Stays visible after setting credentials, when the form below is swapped out -->
		<div class="mt-5">
			{@render feedback(setCredentialsForm)}
		</div>

		{#if !hasPassword}
			<p class="-mt-2 mb-5 text-sm text-gray-500">
				Signed up with Steam or Google? Add an email address and password here so you can also log
				in directly.
			</p>

			<form onsubmit={handleSetCredentials} class="max-w-md space-y-4">
				<div>
					<label for="set-email" class={labelClass}>Email address</label>
					<input
						id="set-email"
						type="email"
						required
						autocomplete="email"
						bind:value={setEmail}
						placeholder="user@email.com"
						class={inputClass}
					/>
				</div>

				<div>
					<label for="set-password" class={labelClass}>Password</label>
					<input
						id="set-password"
						type="password"
						required
						minlength={MIN_PASSWORD_LENGTH}
						autocomplete="new-password"
						bind:value={setPassword}
						placeholder="At least {MIN_PASSWORD_LENGTH} characters"
						class={inputClass}
					/>
				</div>

				<div>
					<label for="set-confirm-password" class={labelClass}>Confirm password</label>
					<input
						id="set-confirm-password"
						type="password"
						required
						minlength={MIN_PASSWORD_LENGTH}
						autocomplete="new-password"
						bind:value={setConfirmPassword}
						placeholder="Repeat your password"
						class={inputClass}
					/>
				</div>

				<button type="submit" disabled={setCredentialsForm.saving} class={primaryButtonClass}>
					{setCredentialsForm.saving ? 'Saving...' : 'Set credentials'}
				</button>
			</form>
		{:else}
			<p class="-mt-2 mb-6 text-sm text-gray-500">
				Your current password is required to change your email or password.
			</p>

			<div class="space-y-8">
				<!-- Change email -->
				<div>
					<h3 class="text-base font-semibold text-black">Change email</h3>
					<p class="mt-1 mb-4 text-sm text-gray-500">
						Current email:
						<span class="font-medium text-black">{data.authInfo.email || 'none set'}</span>
					</p>

					{@render feedback(emailForm)}

					<form onsubmit={handleChangeEmail} class="max-w-md space-y-4">
						<div>
							<label for="change-email" class={labelClass}>New email address</label>
							<input
								id="change-email"
								type="email"
								required
								autocomplete="email"
								bind:value={newEmail}
								placeholder="new@email.com"
								class={inputClass}
							/>
						</div>

						<div>
							<label for="change-email-password" class={labelClass}>Current password</label>
							<input
								id="change-email-password"
								type="password"
								required
								autocomplete="current-password"
								bind:value={emailCurrentPassword}
								class={inputClass}
							/>
						</div>

						<button type="submit" disabled={emailForm.saving} class={primaryButtonClass}>
							{emailForm.saving ? 'Saving...' : 'Change email'}
						</button>
					</form>
				</div>

				<!-- Change password -->
				<div class="border-t border-black pt-8">
					<h3 class="mb-4 text-base font-semibold text-black">Change password</h3>

					{@render feedback(passwordForm)}

					<form onsubmit={handleChangePassword} class="max-w-md space-y-4">
						<div>
							<label for="current-password" class={labelClass}>Current password</label>
							<input
								id="current-password"
								type="password"
								required
								autocomplete="current-password"
								bind:value={currentPassword}
								class={inputClass}
							/>
						</div>

						<div>
							<label for="new-password" class={labelClass}>New password</label>
							<input
								id="new-password"
								type="password"
								required
								minlength={MIN_PASSWORD_LENGTH}
								autocomplete="new-password"
								bind:value={newPassword}
								placeholder="At least {MIN_PASSWORD_LENGTH} characters"
								class={inputClass}
							/>
						</div>

						<div>
							<label for="confirm-new-password" class={labelClass}>Confirm new password</label>
							<input
								id="confirm-new-password"
								type="password"
								required
								minlength={MIN_PASSWORD_LENGTH}
								autocomplete="new-password"
								bind:value={confirmNewPassword}
								placeholder="Repeat your new password"
								class={inputClass}
							/>
						</div>

						<button type="submit" disabled={passwordForm.saving} class={primaryButtonClass}>
							{passwordForm.saving ? 'Saving...' : 'Change password'}
						</button>
					</form>
				</div>
			</div>
		{/if}
	</section>
	<!-- Section 6: delete account -->
	<section class="rounded-2xl border border-red-800 bg-white p-6 shadow-lg">
		<h2 class="text-lg font-semibold text-red-800">Delete account</h2>
		<p class="mt-1 mb-5 text-sm text-gray-500">
			This permanently deletes your account together with your library, ratings, reviews, lists,
			favorites and follows. This cannot be undone.
		</p>

		{@render feedback(deleteForm)}

		<form onsubmit={handleDeleteAccount} class="max-w-md space-y-4">
			<div>
				<label for="delete-confirm-username" class={labelClass}>
					Type your username <span class="font-medium text-black">{data.user.username}</span> to confirm
				</label>
				<input
					id="delete-confirm-username"
					type="text"
					required
					autocomplete="off"
					bind:value={deleteConfirmUsername}
					class={inputClass}
				/>
			</div>

			{#if hasPassword}
				<div>
					<label for="delete-password" class={labelClass}>Current password</label>
					<input
						id="delete-password"
						type="password"
						required
						autocomplete="current-password"
						bind:value={deletePassword}
						class={inputClass}
					/>
				</div>
			{/if}

			<button
				type="submit"
				disabled={deleteForm.saving || !deleteConfirmed}
				class="cursor-pointer rounded-lg bg-red-800 px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-red-600 disabled:cursor-not-allowed disabled:opacity-50"
			>
				{deleteForm.saving ? 'Deleting...' : 'Delete my account'}
			</button>
		</form>
	</section>
</div>
