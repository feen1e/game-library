<script lang="ts">
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import { invalidate } from '$app/navigation';
	import { api, ApiError } from '#lib/api.ts';
	import type { PageProps } from './$types';
	import type { AuthProvider } from '#lib/types.ts';
	import { untrack } from 'svelte';

	let { data }: PageProps = $props();

	const MIN_PASSWORD_LENGTH = 16;

	const inputClass =
		'w-full rounded-lg border-black bg-gray-100 text-sm text-black placeholder-gray-500 focus:border-blue-500 focus:bg-white focus:ring-blue-500';
	const labelClass = 'mb-1 block text-sm font-medium text-gray-500';
	const primaryButtonClass =
		'cursor-pointer rounded-lg bg-black px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-blue-500 disabled:cursor-not-allowed disabled:opacity-50';

	let isSteamConnected = $derived(data.authInfo.linked_providers.includes('steam'));
	let isGoogleConnected = $derived(data.authInfo.linked_providers.includes('google'));
	let hasPassword = $derived(data.authInfo.has_password);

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

	// Steam import state
	let isImporting = $state(false);
	let importSuccess = $state('');
	let importError = $state('');

	async function handleSteamImport() {
		isImporting = true;
		importSuccess = '';
		importError = '';

		try {
			const res = await api.imports.steam();
			importSuccess = res.message;
		} catch (err) {
			importError =
				err instanceof ApiError ? err.message : 'Failed to start Steam import. Please try again.';
		} finally {
			isImporting = false;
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
				{isImporting ? 'Queueing import...' : 'Import from Steam'}
			</button>
		</div>

		{#if importSuccess}
			<div
				role="status"
				class="mt-4 flex items-center justify-between rounded-lg border border-emerald-950 bg-emerald-200 px-4 py-3 text-sm text-emerald-950"
			>
				<span>{importSuccess}</span>
				<a
					href={resolve('/profile/[username]/library', { username: data.user.username })}
					class="ml-4 font-medium text-emerald-950 underline hover:text-black"
				>
					View library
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

	<!-- Section 3: username -->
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

	<!-- Section 4: email & password -->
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
</div>
