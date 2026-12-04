export type VariantId = 'a' | 'b' | 'c' | 'd' | 'e' | 'f';
export type Variant = { id: VariantId; name: string; note: string };

export const variants: Variant[] = [
	{
		id: 'a',
		name: 'A Editor tools',
		note: 'Same two modes as today (Shared or own list). The editor gets Copy Shared list, Copy from an account, Clear all, a "Pre-filled, Save to apply" line and a count on Save. An own list stays separate, so it flags Shared games added since its last save, with one Add.'
	},
	{
		id: 'b',
		name: 'B Shared, skip some',
		note: 'A third mode per account: the Shared list minus a few skipped games. New Shared games reach it on their own. The rail switch becomes a mode line; the editor opens on three tabs. Own list keeps the tools from A.'
	},
	{
		id: 'c',
		name: 'C Named lists',
		note: 'Lists are their own thing: Shared plus any number of named lists, each assignable to many accounts from a picker in the rail. Editing a list changes it for every account on it. Same editor tools as A. A list copied from Shared does not get new Shared games.'
	},
	{
		id: 'd',
		name: 'D Named lists + skips',
		note: 'C plus a per-account skip. Each account picks a list in the rail, then Skip… unticks a few of its games. New games on that list reach every account on it except where skipped. A new list is only needed when the games really differ.'
	},
	{
		id: 'e',
		name: 'E Lists built on lists',
		note: 'Named lists, where a list can be based on another: "No Tarkov" is the Shared list minus two games, plus its own extras. New Shared games flow into it. Accounts only pick a list; the skipping lives on the list, so several accounts share it.'
	},
	{
		id: 'f',
		name: 'F Grid',
		note: 'The D model as one table: games down the side, accounts across, a list picker on each column. Click a cell to skip or mine that game on that account. Shows 5 accounts by 30 games at a glance.'
	}
];

export type Platform = 'twitch' | 'kick';
export type Mode = 'shared' | 'skip' | 'own' | 'list';
export type Acct = {
	id: string;
	name: string;
	platform: Platform;
	mode: Mode;
	own: string[];
	skip: string[];
	list: string;
	/** Shared games known at the last save, so A can flag ones added since. */
	seen?: string[];
};
/** A list either holds its games, or (E) is based on another list minus some games plus extras. */
export type NamedList = { id: string; name: string; games: string[]; base?: string; minus?: string[]; extra?: string[] };

export const shared = [
	'Rust',
	'Marvel Rivals',
	'Apex Legends',
	'Delta Force',
	'Escape from Tarkov',
	'World of Tanks',
	'War Thunder',
	'Overwatch 2',
	'Arena Breakout',
	'The Finals'
];

const noTarkov = ['Escape from Tarkov', 'War Thunder'];
const kick = ['Apex Legends', 'Rust', 'Delta Force'];

const acct = (id: string, name: string, platform: Platform, rest: Partial<Acct>): Acct => ({
	id,
	name,
	platform,
	mode: 'shared',
	own: [],
	skip: [],
	list: 'shared',
	...rest
});

export function seedAccounts(v: VariantId): Acct[] {
	switch (v) {
		case 'a':
			return [
				acct('a1', 'hJune', 'twitch', {}),
				acct('a2', 'kick_main', 'kick', { mode: 'own', own: [...kick] }),
				acct('a3', 'alt_farm', 'twitch', { mode: 'own', own: shared.filter((g) => !noTarkov.includes(g)) }),
				acct('a4', 'sidekick', 'kick', {}),
				acct('a5', 'TwentyWen', 'twitch', {})
			];
		case 'b':
			return [
				acct('a1', 'hJune', 'twitch', {}),
				acct('a2', 'kick_main', 'kick', { mode: 'own', own: [...kick] }),
				acct('a3', 'alt_farm', 'twitch', { mode: 'skip', skip: [...noTarkov] }),
				acct('a4', 'sidekick', 'kick', {}),
				acct('a5', 'TwentyWen', 'twitch', {})
			];
		case 'c':
		case 'e':
			return [
				acct('a1', 'hJune', 'twitch', { mode: 'list' }),
				acct('a2', 'kick_main', 'kick', { mode: 'list', list: 'l1' }),
				acct('a3', 'alt_farm', 'twitch', { mode: 'list', list: 'l2' }),
				acct('a4', 'sidekick', 'kick', { mode: 'list', list: 'l1' }),
				acct('a5', 'TwentyWen', 'twitch', { mode: 'list', list: v === 'e' ? 'l2' : 'shared' })
			];
		case 'd':
		case 'f':
			return [
				acct('a1', 'hJune', 'twitch', { mode: 'list' }),
				acct('a2', 'kick_main', 'kick', { mode: 'list', list: 'l1' }),
				acct('a3', 'alt_farm', 'twitch', { mode: 'list', skip: [...noTarkov] }),
				acct('a4', 'sidekick', 'kick', { mode: 'list', list: 'l1', skip: ['Delta Force'] }),
				acct('a5', 'TwentyWen', 'twitch', { mode: 'list' })
			];
	}
}

export function seedLists(v: VariantId): NamedList[] {
	const base: NamedList[] = [
		{ id: 'shared', name: 'Shared list', games: [...shared] },
		{ id: 'l1', name: 'Kick', games: [...kick] }
	];
	if (v === 'c') base.push({ id: 'l2', name: 'No Tarkov', games: shared.filter((g) => !noTarkov.includes(g)) });
	if (v === 'e') base.push({ id: 'l2', name: 'No Tarkov', games: [], base: 'shared', minus: [...noTarkov], extra: ['Hunt: Showdown'] });
	return base;
}

/** Search results beyond the games already on a list. */
export const catalog = ['Valorant', 'Counter-Strike 2', 'Fortnite', 'Rocket League', 'Rainbow Six Siege', 'Hunt: Showdown'];
