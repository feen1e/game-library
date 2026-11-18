import type { ImportStatus } from './types';

export type ImportSource = 'library' | 'wishlist';
export type ImportTone = 'info' | 'success' | 'error';

export interface ImportMessage {
	tone: ImportTone;
	text: string;
	// whether to show a link to the Steam privacy settings
	showPrivacyLink: boolean;
}

export const STEAM_PRIVACY_URL = 'https://steamcommunity.com/my/edit/settings';

// An import is active while it's queued or running
export function isImportActive(status: ImportStatus | null): boolean {
	return status?.state === 'queued' || status?.state === 'running';
}

// Turns the import status returned by the API into a message shown on the settings page
export function describeImport(source: ImportSource, status: ImportStatus): ImportMessage {
	const what = source === 'wishlist' ? 'wishlist' : 'library';

	switch (status.state) {
		case 'queued':
			return {
				tone: 'info',
				text: `Your ${what} import is waiting in the queue...`,
				showPrivacyLink: false
			};
		case 'running':
			return {
				tone: 'info',
				text: `Importing your ${what} from Steam...`,
				showPrivacyLink: false
			};
		case 'completed': {
			if (status.reason === 'empty_or_private') {
				return {
					tone: 'info',
					text: 'No games were found on your Steam wishlist. If it is not empty, make sure your wishlist is visible to the public in your Steam privacy settings.',
					showPrivacyLink: true
				};
			}
			const skipped =
				status.skipped > 0
					? ` ${status.skipped} item(s) could not be matched with our game database and were skipped.`
					: '';
			return {
				tone: 'success',
				text: `Import finished: ${status.imported} game(s) added or updated.${skipped}`,
				showPrivacyLink: false
			};
		}
		case 'failed':
			if (status.reason === 'private_profile') {
				return {
					tone: 'error',
					text: 'Your Steam game details are private, so we could not read your library. Set "Game details" to Public in your Steam privacy settings and try again.',
					showPrivacyLink: true
				};
			}
			if (status.reason === 'steam_unavailable') {
				return {
					tone: 'error',
					text: 'Steam or the game database is not responding right now. Please try again later.',
					showPrivacyLink: false
				};
			}
			return {
				tone: 'error',
				text: 'The import failed because of a server error. Please try again.',
				showPrivacyLink: false
			};
	}
}
