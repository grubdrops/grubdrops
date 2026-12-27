import type { Account, GameList, ListGame, Platform } from '$lib/api/types';
import type { Api } from '$lib/api/client';
import { addGame, hasGame, isLink, onList } from '$lib/account-games';
import { dupePriority, linkErrorKey } from '$lib/games';

/** The Shared list in the add picker; named lists go by their id. */
export const SHARED_ID = 'shared';

export interface ListOption {
	id: string;
	/** The list's name; null for Shared, which the view words itself. */
	name: string | null;
	accounts: number;
	/** The game is on the list already, so it can't be ticked. */
	already: boolean;
}

/** Shared, then each named list, with how many accounts mine it and whether g is on it. */
export function listOptions(lists: GameList[], accounts: Pick<Account, 'list_id'>[], g: ListGame, onShared: boolean): ListOption[] {
	return [
		{ id: SHARED_ID, name: null, accounts: onList(accounts, null), already: onShared },
		...lists.map((l) => ({ id: l.id, name: l.name, accounts: onList(accounts, l.id), already: hasGame(l.games, g) }))
	];
}

/**
 * The list to add a game to so that account mines it, or with an empty id any enabled account of the
 * platform: Shared when one of them mines it, else the first one's named list.
 */
export function homeList(accounts: Pick<Account, 'id' | 'platform' | 'enabled' | 'list_id'>[], platform: Platform, account: string): string {
	const fit = accounts.filter((a) => (account ? a.id === account : a.platform === platform && a.enabled));
	return fit.some((a) => a.list_id === null) ? SHARED_ID : (fit[0]?.list_id ?? SHARED_ID);
}

export interface AddResult {
	/** The game as the server knows it after the add. */
	game: ListGame;
	/** Shared took it. */
	shared: boolean;
	/** Named lists that took it, and those that refused. */
	done: string[];
	missed: string[];
	/** The existing priority when Shared already had it. */
	dupe: number | null;
	/** Message key for a bad category link. */
	linkErr: string | null;
	/** An add failed for another reason; named lists were left alone. */
	failed: boolean;
}

/** The names of the lists that took the game; shared is what the view calls Shared. */
export function tookIt(r: AddResult, shared: string): string[] {
	return r.shared ? [shared, ...r.done] : r.done;
}

/**
 * Adds g to Shared (through POST /api/games, which also reads links) and appends it to each named list
 * in ids. A Shared add that only found the game there already still goes on to the named lists; a
 * failed one or a bad link stops there.
 */
export async function addToLists(
	api: Pick<Api, 'addGame' | 'resolveLink' | 'updateList'>,
	lists: GameList[],
	g: ListGame,
	ids: string[]
): Promise<AddResult> {
	const r: AddResult = { game: g, shared: false, done: [], missed: [], dupe: null, linkErr: null, failed: false };
	const stop = (e: unknown) => {
		r.dupe = dupePriority(e);
		r.linkErr = linkErrorKey(e);
		r.failed = r.dupe === null && r.linkErr === null;
	};
	if (ids.includes(SHARED_ID)) {
		try {
			const added = await api.addGame(g.name);
			r.game = { id: added.id, name: added.name };
			r.shared = true;
		} catch (e) {
			stop(e);
		}
	} else if (isLink(g.name)) {
		try {
			r.game = await api.resolveLink(g.name);
		} catch (e) {
			stop(e);
		}
	}
	if (r.failed || r.linkErr !== null) return r;
	for (const l of lists.filter((x) => ids.includes(x.id))) {
		try {
			await api.updateList(l.id, l.name, addGame(l.games, r.game));
			r.done.push(l.name);
		} catch {
			r.missed.push(l.name);
		}
	}
	return r;
}
