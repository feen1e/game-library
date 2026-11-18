import { describe, expect, it } from 'vitest';
import { describeImport, isImportActive } from './importStatus';
import type { ImportStatus } from './types';

function status(overrides: Partial<ImportStatus>): ImportStatus {
	return {
		state: 'completed',
		imported: 0,
		skipped: 0,
		updated_at: '2026-11-07T12:00:00Z',
		...overrides
	};
}

describe('isImportActive', () => {
	it('is active only while the import is queued or running', () => {
		expect(isImportActive(status({ state: 'queued' }))).toBe(true);
		expect(isImportActive(status({ state: 'running' }))).toBe(true);
		expect(isImportActive(status({ state: 'completed' }))).toBe(false);
		expect(isImportActive(status({ state: 'failed' }))).toBe(false);
		expect(isImportActive(null)).toBe(false);
	});
});

describe('describeImport', () => {
	it('describes queued and running imports for the given source', () => {
		expect(describeImport('library', status({ state: 'queued' }))).toMatchObject({
			tone: 'info',
			text: expect.stringContaining('library import is waiting')
		});
		expect(describeImport('wishlist', status({ state: 'running' })).text).toContain(
			'Importing your wishlist'
		);
	});

	it('reports the number of imported and skipped games', () => {
		const message = describeImport('library', status({ imported: 42, skipped: 3 }));
		expect(message.tone).toBe('success');
		expect(message.text).toContain('42 game(s) added or updated');
		expect(message.text).toContain('3 item(s) could not be matched');
		expect(message.showPrivacyLink).toBe(false);
	});

	it('does not mention skipped games when there are none', () => {
		const message = describeImport('library', status({ imported: 5, skipped: 0 }));
		expect(message.text).not.toContain('skipped');
	});

	it('suggests the privacy settings for an empty or private wishlist', () => {
		const message = describeImport('wishlist', status({ reason: 'empty_or_private' }));
		expect(message.tone).toBe('info');
		expect(message.showPrivacyLink).toBe(true);
	});

	it('explains a private Steam profile and links to the privacy settings', () => {
		const message = describeImport(
			'library',
			status({ state: 'failed', reason: 'private_profile' })
		);
		expect(message.tone).toBe('error');
		expect(message.text).toContain('Game details');
		expect(message.showPrivacyLink).toBe(true);
	});

	it('distinguishes an unavailable Steam API from internal errors', () => {
		const unavailable = describeImport(
			'library',
			status({ state: 'failed', reason: 'steam_unavailable' })
		);
		const internal = describeImport(
			'library',
			status({ state: 'failed', reason: 'internal_error' })
		);

		expect(unavailable.text).toContain('not responding');
		expect(internal.text).toContain('server error');
		expect(unavailable.showPrivacyLink || internal.showPrivacyLink).toBe(false);
	});
});
