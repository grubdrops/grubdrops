import { describe, expect, it } from 'vitest';
import type { GameList, ListGame } from '$lib/api/types';
import { ApiError } from '$lib/api/client';
import { addToLists, homeList, listOptions, SHARED_ID } from './add-to-lists';

const list = (id: string, name: string, games: ListGame[] = []): GameList => ({ id, name, games }) as GameList;

describe('listOptions', () => {
	const lists = [list('a', 'Kick', [{ id: '1', name: 'Rust' }]), list('b', 'Night')];
	it('puts Shared first and marks the lists that hold the game', () => {
		const o = listOptions(lists, [{ list_id: 'a' }, { list_id: null }, { list_id: 'a' }], { id: '', name: ' rust ' }, false);
		expect(o.map((x) => [x.id, x.already, x.accounts])).toEqual([
			[SHARED_ID, false, 1],
			['a', true, 2],
			['b', false, 0]
		]);
	});
	it('dims Shared when the game is chosen', () => {
		expect(listOptions([], [], { id: '1', name: 'Rust' }, true)[0].already).toBe(true);
	});
});

describe('homeList', () => {
	const acc = (id: string, platform: 'twitch' | 'kick', list_id: string | null, enabled = true) => ({ id, platform, list_id, enabled });
	const all = [acc('t', 'twitch', null), acc('k1', 'kick', 'a'), acc('k2', 'kick', 'b'), acc('off', 'kick', null, false)];
	it('is the list the account mines', () => {
		expect(homeList(all, 'kick', 'k2')).toBe('b');
		expect(homeList(all, 'twitch', 't')).toBe(SHARED_ID);
	});
	it('for any account is one an enabled account mines', () => {
		expect(homeList(all, 'kick', '')).toBe('a');
		expect(homeList([...all, acc('k3', 'kick', null)], 'kick', '')).toBe(SHARED_ID);
		expect(homeList([], 'kick', '')).toBe(SHARED_ID);
	});
});

describe('addToLists', () => {
	const calls: string[] = [];
	const fake = (over: Record<string, unknown> = {}) =>
		({
			addGame: async (n: string) => (calls.push('shared'), { id: '9', name: n }),
			resolveLink: async () => ({ id: '7', name: 'Rust' }),
			updateList: async (id: string) => (calls.push(id), {}),
			...over
		}) as never;
	const lists = [list('a', 'Kick'), list('b', 'Night')];

	it('adds to Shared first, then to each ticked list with the server id', async () => {
		calls.length = 0;
		const seen: ListGame[][] = [];
		const r = await addToLists(fake({ updateList: async (_i: string, _n: string, g: ListGame[]) => (seen.push(g), {}) }), lists, { id: '', name: 'Rust' }, [SHARED_ID, 'b']);
		expect(r).toMatchObject({ shared: true, done: ['Night'], missed: [], failed: false });
		expect(seen).toEqual([[{ id: '9', name: 'Rust' }]]);
	});

	it('keeps going to named lists when Shared already has the game', async () => {
		const dupe = new ApiError(409, { error: 'exists', priority: 3 });
		const r = await addToLists(fake({ addGame: async () => { throw dupe; } }), lists, { id: '', name: 'Rust' }, [SHARED_ID, 'a']);
		expect(r).toMatchObject({ shared: false, dupe: 3, done: ['Kick'], failed: false });
	});

	it('stops on a failed Shared add and reports a list that refuses', async () => {
		const boom = async () => { throw new Error('x'); };
		const r = await addToLists(fake({ addGame: boom }), lists, { id: '', name: 'Rust' }, [SHARED_ID, 'a']);
		expect(r).toMatchObject({ failed: true, done: [] });
		const r2 = await addToLists(fake({ updateList: boom }), lists, { id: '1', name: 'Rust' }, ['a', 'b']);
		expect(r2).toMatchObject({ done: [], missed: ['Kick', 'Night'], failed: false });
	});
});
