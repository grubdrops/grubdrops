<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { api } from '$lib/app';
	import type { Account, AccountSubs, Platform, Sub } from '$lib/api/types';
	import Icon from '$lib/components/Icon.svelte';
	import NewPill from '$lib/components/NewPill.svelte';
	import { relTime, shortDate } from '$lib/format';
	import { t } from '$lib/i18n/index.svelte';
	import { prefs } from '$lib/prefs.svelte';

	/**
	 * Per account of the open tab: its active subscriptions (gifted ones
	 * included) and the followed-channel sync switch.
	 */
	let { tab, accounts }: { tab: Platform; accounts: Account[] } = $props();

	let rows = $state<AccountSubs[] | null>(null);
	let loading = $state(false);
	let failed = $state(false);
	let now = $state(Date.now());
	let busy = $state<Record<string, boolean>>({});
	let timer: ReturnType<typeof setTimeout> | undefined;

	const byId = $derived(new Map((rows ?? []).map((r) => [r.account_id, r])));
	const shown = $derived(accounts.filter((a) => byId.has(a.id)));

	async function load(refresh = false): Promise<void> {
		loading = true;
		try {
			rows = (await api.subscriptions(refresh)).accounts;
			failed = false;
		} catch {
			failed = true;
		} finally {
			loading = false;
			now = Date.now();
		}
	}

	onMount(() => void load());
	onDestroy(() => clearTimeout(timer));

	/** Reloads a little later, once the background sync or check ran. */
	function reloadSoon(): void {
		clearTimeout(timer);
		timer = setTimeout(() => void load(), 4000);
	}

	async function toggleSync(r: AccountSubs): Promise<void> {
		const on = !r.follow.on;
		busy[r.account_id] = true;
		r.follow.on = on;
		try {
			await api.setSyncFollows(r.account_id, on);
			reloadSoon();
		} catch {
			r.follow.on = !on;
		} finally {
			busy[r.account_id] = false;
		}
	}

	function kindText(s: Sub): string {
		if (s.kind === 'prime') return t('subs.kind_prime');
		if (s.kind === 'gift') return s.gifter ? t('subs.kind_gift', { name: s.gifter }) : t('subs.kind_gift_anon');
		return t('subs.kind_paid');
	}

	function endText(s: Sub): string {
		if (s.renews_at) return t('subs.renews', { date: shortDate(s.renews_at, prefs.zone) });
		if (s.ends_at) return t('subs.ends', { date: shortDate(s.ends_at, prefs.zone) });
		return '';
	}

	/** The server's follow sync error for a login that cannot list its follows. */
	const UNSUPPORTED = 'not supported for this login';

	function syncLine(r: AccountSubs): string {
		if (!r.follow.on) return t('subs.sync_sub', { max: r.follow.max });
		if (r.follow.error === UNSUPPORTED) return t('subs.sync_unsupported');
		if (r.follow.error) return t('subs.sync_failed', { error: r.follow.error });
		if (!r.follow.at) return t('subs.sync_pending');
		const line = t('subs.sync_state', { n: r.follow.added, time: relTime(r.follow.at, now) });
		if (!r.follow.skipped) return line;
		return line + ' · ' + t('subs.sync_capped', { n: r.follow.skipped, max: r.follow.max });
	}
</script>

<section class="subs" aria-labelledby="subs-h">
	<div class="head">
		<h2 class="rh" id="subs-h">{t('subs.title')}<NewPill since="2.6" /></h2>
		<button type="button" class="btn" class:spin={loading} disabled={loading} onclick={() => load(true)}
			><Icon name="refresh" />{t('subs.refresh')}</button
		>
	</div>
	{#if failed}<p class="bad" role="alert">{t('subs.load_failed')}</p>{/if}
	{#if rows === null && !failed}
		<p class="dim">{t('subs.loading')}</p>
	{:else if !shown.length}
		<p class="dim">{t('subs.no_accounts')}</p>
	{/if}
	<div class="grid">
		{#each shown as a (a.id)}
			{@const r = byId.get(a.id)!}
			<div class="card">
				<b class="pf-name {tab}">{a.name}</b>

				<div class="opt">
					<div class="lbl">
						<b id="sf-{a.id}">{t('subs.sync')}</b>
						<small class:bad={r.follow.on && !!r.follow.error}>{syncLine(r)}</small>
					</div>
					<button
						type="button"
						class="sw"
						role="switch"
						aria-checked={r.follow.on}
						aria-labelledby="sf-{a.id}"
						disabled={busy[a.id]}
						onclick={() => toggleSync(r)}
					></button>
				</div>

				<div class="list">
					<small class="cap">{t('subs.active')}</small>
					{#if r.error}
						<small class="bad">{t('subs.read_failed', { error: r.error })}</small>
					{:else}
						{#each r.subs as s (s.channel)}
							<div class="sub">
								<b>{s.display_name || s.channel}</b>
								<span class="tag {s.kind}">{kindText(s)}</span>
								{#if s.tier && s.tier !== '1000'}<span class="tag">{t('subs.tier', { n: s.tier.slice(0, 1) })}</span>{/if}
								<small>{endText(s)}</small>
							</div>
						{:else}
							<small class="dim">{t('subs.none')}</small>
						{/each}
					{/if}
				</div>
			</div>
		{/each}
	</div>
</section>

<style>
	.subs {
		margin-top: 28px;
	}
	.head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 10px;
		margin-bottom: 8px;
	}
	.rh {
		margin: 0;
		font-size: 11px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.06em;
		color: var(--t3);
	}
	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(320px, 100%), 1fr));
		gap: 10px;
	}
	.card {
		display: grid;
		gap: 12px;
		padding: 12px 14px;
		border: 1px solid var(--border-soft);
		border-radius: 10px;
		background: var(--surface);
		align-content: start;
		min-width: 0;
	}
	.card > b {
		font-size: 14px;
	}
	.opt {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
	}
	.lbl,
	.list {
		display: grid;
		gap: 3px;
		min-width: 0;
	}
	.lbl b {
		font-size: 13px;
		font-weight: 600;
	}
	small {
		font-size: 12px;
		color: var(--t3);
	}
	.cap {
		font-size: 11px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.06em;
	}
	.sub {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 4px 8px;
		font-size: 13px;
	}
	.tag {
		font-size: 10.5px;
		font-weight: 600;
		padding: 1px 6px;
		border-radius: 999px;
		background: var(--surface-3);
		color: var(--t2);
		white-space: nowrap;
	}
	.tag.prime {
		background: var(--accent-soft);
		color: var(--accent);
	}
	.tag.gift {
		background: var(--green-soft);
		color: var(--green);
	}
	.btn {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		font-size: 12px;
		font-weight: 500;
		background: var(--surface-2);
		border: 1px solid var(--border);
		border-radius: 6px;
		padding: 3px 9px;
		color: var(--text);
		white-space: nowrap;
		cursor: pointer;
	}
	.btn:hover:not([disabled]) {
		border-color: var(--t3);
		background: var(--surface-3);
	}
	.btn[disabled] {
		opacity: 0.45;
		cursor: default;
	}
	.btn:focus-visible,
	.sw:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}
	.bad,
	small.bad {
		color: var(--red);
	}
	p.bad,
	p.dim {
		margin: 0 0 8px;
		font-size: 12px;
	}
	.dim {
		color: var(--dim);
	}
	.sw {
		position: relative;
		width: 34px;
		height: 20px;
		border-radius: 10px;
		border: 1px solid var(--border);
		background: var(--surface-3);
		flex: none;
		padding: 0;
		cursor: pointer;
		transition:
			background 0.15s,
			border-color 0.15s;
	}
	.sw::after {
		content: '';
		position: absolute;
		top: 2px;
		left: 2px;
		width: 14px;
		height: 14px;
		border-radius: 50%;
		background: var(--t2);
		transition:
			transform 0.15s,
			background 0.15s;
	}
	.sw[aria-checked='true'] {
		background: var(--accent-strong);
		border-color: var(--accent-strong);
	}
	.sw[aria-checked='true']::after {
		transform: translateX(14px);
		background: #fff;
	}
	.sw:disabled {
		opacity: 0.5;
		cursor: default;
	}
</style>
