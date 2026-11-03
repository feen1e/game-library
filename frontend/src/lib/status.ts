import type { LogStatus } from './types';

// Shared badge styles for log statuses
export const statusBadgeStyles: Record<LogStatus, string> = {
	backlog: 'border-slate-800 bg-slate-200 text-slate-900',
	playing: 'border-blue-800 bg-blue-200 text-blue-950',
	played: 'border-emerald-950 bg-emerald-200 text-emerald-950',
	completed: 'border-teal-900 bg-teal-200 text-teal-950',
	retired: 'border-purple-900 bg-purple-200 text-purple-950',
	shelved: 'border-amber-900 bg-amber-200 text-amber-950',
	dropped: 'border-red-800 bg-red-200 text-red-800',
	wishlist: 'border-sky-900 bg-sky-200 text-sky-950'
};
