import type { Account, AccountGame, AccountGames, Game, GamesMode } from '$lib/api/types';

/** Case- and space-insensitive key, so a typed name matches a listed game. */
const nameKey = (name: string) => name.trim().toLowerCase().replace(/\s+/g, ' ');

/**
 * The list the editor starts from: the stored own list, or a copy of the
 * global list when the account has none yet.
 */
export function startList(own: AccountGames, global: Pick<Game, 'id' | 'name'>[]): AccountGame[] {
	if (own.games.length > 0) return own.games.map((g) => ({ ...g }));
	return global.map((g) => ({ id: g.id, name: g.name }));
}

/** Appends g unless the list has it, by id or by name. Blank names are dropped. */
export function addGame(list: AccountGame[], g: AccountGame): AccountGame[] {
	const name = g.name.trim();
	if (!name) return list;
	const k = nameKey(name);
	if (list.some((x) => (g.id !== '' && x.id === g.id) || nameKey(x.name) === k)) return list;
	return [...list, { id: g.id, name }];
}

/** Whether two lists hold the same games in the same order. */
export function sameList(a: AccountGame[], b: AccountGame[]): boolean {
	return a.length === b.length && a.every((g, i) => g.id === b[i].id && nameKey(g.name) === nameKey(b[i].name));
}

/** The account's games mode, read from own_games on servers that do not send it. */
export function gamesMode(a: Pick<Account, 'own_games' | 'games_mode'>): GamesMode {
	return a.games_mode ?? (a.own_games ? 'own' : 'shared');
}

/** The stored mode of an account's list, read from own on servers that do not send it. */
export function listMode(g: AccountGames): GamesMode {
	return g.mode ?? (g.own ? 'own' : 'shared');
}

/** The shared games in order, each marked when the excluded list holds it, by id or by name. */
export function exceptView(shared: Pick<Game, 'id' | 'name'>[], excluded: AccountGame[]): { game: AccountGame; out: boolean }[] {
	return shared.map((g) => ({
		game: { id: g.id, name: g.name },
		out: excluded.some((x) => (x.id !== '' && x.id === g.id) || nameKey(x.name) === nameKey(g.name))
	}));
}

/** Toggles g in the excluded list. */
export function toggleExcluded(excluded: AccountGame[], g: AccountGame): AccountGame[] {
	const has = (x: AccountGame) => (g.id !== '' && x.id === g.id) || nameKey(x.name) === nameKey(g.name);
	return excluded.some(has) ? excluded.filter((x) => !has(x)) : [...excluded, { ...g }];
}
