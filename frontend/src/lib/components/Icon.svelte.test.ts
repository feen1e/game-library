import { describe, expect, it } from 'vitest';
import { render } from 'vitest-browser-svelte';
import Icon from './Icon.svelte';

describe('Icon.svelte', () => {
	it('renders a decorative SVG with the default size', () => {
		const { container } = render(Icon, { name: 'arrow-left' });
		const svg = container.querySelector('svg');

		expect(svg).not.toBeNull();
		expect(svg?.getAttribute('aria-hidden')).toBe('true');
		expect(svg?.getAttribute('class')).toContain('size-4');
		expect(svg?.querySelector('path')?.getAttribute('d')).toBeTruthy();
	});

	it('accepts a custom size class and draws different shapes per icon', () => {
		const left = render(Icon, { name: 'chevron-left', class: 'size-6' }).container;
		const right = render(Icon, { name: 'chevron-right' }).container;

		expect(left.querySelector('svg')?.getAttribute('class')).toContain('size-6');
		expect(left.querySelector('path')?.getAttribute('d')).not.toBe(
			right.querySelector('path')?.getAttribute('d')
		);
	});
});
