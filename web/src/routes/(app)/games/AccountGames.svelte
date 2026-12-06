<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '$lib/app';
	import type { Account, ListGame } from '$lib/api/types';
	import { flip, gamesOn, sharedGames } from '$lib/account-games';
	import { t } from '$lib/i18n/index.svelte';
	import { getLive } from '$lib/live-context';

	/**
	 * One account's games, shown in a dialog: the list it mines and the games of
	 * that list it skips. draft is the count it would mine while unsaved, else null.
	 */
	let {
		account,
		onsaved,
		oncancel,
		draft = $bindable(null)
	}: { account: Account; onsaved: () => void; oncancel: () => void; draft?: number | null } = $props();

	const live = getLive();
	let loaded = $state(false);
	let loadFailed = $state(false);
	let fetched = $state<ListGame[]>([]);
	// The select value; '' is the Shared list.
	let listId = $state('');
	let skip = $state<string[]>([]);
	// What the server holds, for the unsaved check.
	let saved: { listId: string; skip: string[] } = { listId: '', skip: [] };
	let saving = $state(false);
	let saveFailed = $state(false);

	const shared = $derived(live.games ? sharedGames(live.games.games) : fetched);
	const games = $derived(gamesOn(listId || null, shared, live.lists));
	const count = $derived(games.filter((g) => !skip.includes(g.id)).length);
	const listName = $derived(listId ? (live.lists.find((l) => l.id === listId)?.name ?? '') : t('games.shared'));
	const dirty = $derived(
		loaded && (listId !== saved.listId || skip.length !== saved.skip.length || skip.some((x) => !saved.skip.includes(x)))
	);
	$effect(() => {
		draft = dirty ? count : null;
	});

	onMount(async () => {
		try {
			const [mine, global] = await Promise.all([api.accountGames(account.id), live.games ? null : api.games()]);
			if (global) fetched = sharedGames(global.games);
			saved = { listId: mine.list_id ?? '', skip: mine.skip };
			listId = saved.listId;
			skip = [...mine.skip];
			loaded = true;
		} catch {
			loadFailed = true;
		}
	});

	async function save(): Promise<void> {
		saving = true;
		saveFailed = false;
		try {
			await api.setAccountGames(
				account.id,
				listId || null,
				skip.filter((id) => games.some((g) => g.id === id))
			);
			onsaved();
		} catch {
			saveFailed = true;
		} finally {
			saving = false;
		}
	}
</script>

{#if loadFailed}
	<p class="bad" role="alert">{t('accounts.games_load_failed')}</p>
{:else if loaded}
	<label class="row"
		>{t('games.list_label')}
		<select class="sel" bind:value={listId} onchange={() => (skip = [])}>
			<option value="">{t('games.shared')}</option>
			{#each live.lists as l (l.id)}<option value={l.id}>{l.name}</option>{/each}
		</select>
	</label>
	<p class="sub">{t('games.mines_of', { n: count, total: games.length, list: listName })}</p>
	{#if games.length === 0}
		<p class="empty">{t('games.list_empty')}</p>
	{:else}
		<ul class="gl">
			{#each games as g, i (g.id)}
				{@const off = skip.includes(g.id)}
				<li class:off>
					<label class="chk">
						<input type="checkbox" checked={!off} onchange={() => (skip = flip(skip, g.id))} />
						<span class="n">{i + 1}</span>
						<span class="nm">{g.name}</span>
					</label>
					{#if off}<span class="tag">{t('games.skipped')}</span>{/if}
				</li>
			{/each}
		</ul>
	{/if}

	{#if saveFailed}<p class="bad" role="alert">{t('accounts.games_failed')}</p>{/if}
	<div class="foot">
		<button type="button" class="btn" onclick={oncancel}>{t('accounts.cancel')}</button>
		<button type="button" class="btn primary" disabled={!dirty || saving} onclick={save}>{t('games.save_n', { n: count })}</button>
	</div>
{/if}

<style>
	.row {
		display: flex;
		align-items: center;
		gap: 10px;
		margin-bottom: 10px;
		color: var(--t2);
		font-size: 13px;
	}
	.sel {
		flex: 1;
		min-width: 0;
		height: 32px;
		padding: 0 28px 0 8px;
		border: 1px solid var(--border);
		border-radius: 6px;
		background: var(--surface-2)
			url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24' fill='none' stroke='%23a3acb7' stroke-width='2' stroke-linecap='round'%3E%3Cpath d='m6 9 6 6 6-6'/%3E%3C/svg%3E")
			no-repeat right 8px center / 14px;
		appearance: none;
		text-overflow: ellipsis;
		color: var(--text);
		font: 13px var(--font);
	}
	.sub {
		margin: 0 0 12px;
		color: var(--t2);
		font-size: 13px;
	}
	.empty {
		margin: 14px 0 0;
		font-size: 13px;
		color: var(--t2);
	}
	.bad {
		margin: 12px 0 0;
		color: var(--red);
		font-size: 12.5px;
	}
	.gl {
		list-style: none;
		margin: 0;
		padding: 0;
		border: 1px solid var(--border-soft);
		border-radius: 8px;
		max-height: 300px;
		overflow: auto;
	}
	.gl li {
		display: flex;
		align-items: center;
		gap: 6px;
		padding: 6px 8px 6px 10px;
		font-size: 13px;
	}
	.gl li + li {
		border-top: 1px solid var(--border-soft);
	}
	.gl li.off .nm {
		color: var(--t3);
		text-decoration: line-through;
	}
	.chk {
		flex: 1;
		min-width: 0;
		display: flex;
		align-items: center;
		gap: 6px;
		cursor: pointer;
	}
	.n {
		width: 18px;
		font: 12px var(--mono);
		color: var(--t3);
		text-align: right;
		flex: none;
	}
	.nm {
		flex: 1;
		min-width: 0;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.tag {
		color: var(--t3);
		font-size: 12px;
		flex: none;
	}
	.btn {
		display: inline-flex;
		align-items: center;
		font: inherit;
		font-size: 13px;
		font-weight: 500;
		padding: 5px 12px;
		border-radius: 7px;
		border: 1px solid var(--border);
		background: var(--surface-2);
		color: var(--text);
		white-space: nowrap;
		cursor: pointer;
	}
	.btn:hover:not(:disabled) {
		border-color: var(--t2);
	}
	.btn:disabled {
		opacity: 0.6;
		cursor: default;
	}
	.btn:focus-visible,
	.sel:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}
	.btn.primary {
		background: var(--accent-strong);
		border-color: var(--accent-strong);
		color: #fff;
	}
	.btn.primary:hover:not(:disabled) {
		background: color-mix(in srgb, var(--accent-strong) 85%, #fff);
	}
	.foot {
		display: flex;
		justify-content: flex-end;
		gap: 8px;
		margin-top: 18px;
	}
</style>
