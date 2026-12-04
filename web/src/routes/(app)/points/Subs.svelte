<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { api } from '$lib/app';
	import type { Account, AccountSubs, Platform, PrimeStatus, Sub } from '$lib/api/types';
	import Icon from '$lib/components/Icon.svelte';
	import { clock, relTime, shortDate } from '$lib/format';
	import { t } from '$lib/i18n/index.svelte';
	import { prefs } from '$lib/prefs.svelte';

	/**
	 * Per account of the open tab: its active subscriptions (gifted ones
	 * included), the followed-channel sync switch and, on Twitch, the channel
	 * the Prime credit renews.
	 */
	let { tab, accounts }: { tab: Platform; accounts: Account[] } = $props();

	let rows = $state<AccountSubs[] | null>(null);
	let loading = $state(false);
	let failed = $state(false);
	let now = $state(Date.now());
	let prime = $state<Record<string, string>>({});
	let primeErr = $state<Record<string, string>>({});
	let primeSaved = $state<Record<string, boolean>>({});
	let busy = $state<Record<string, boolean>>({});
	let timer: ReturnType<typeof setTimeout> | undefined;

	const byId = $derived(new Map((rows ?? []).map((r) => [r.account_id, r])));
	const shown = $derived(accounts.filter((a) => byId.has(a.id)));

	async function load(refresh = false): Promise<void> {
		loading = true;
		try {
			rows = (await api.subscriptions(refresh)).accounts;
			for (const r of rows) if (r.prime && !(r.account_id in prime)) prime[r.account_id] = r.prime.channel;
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

	async function savePrime(e: SubmitEvent, r: AccountSubs): Promise<void> {
		e.preventDefault();
		const id = r.account_id;
		primeErr[id] = '';
		primeSaved[id] = false;
		try {
			await api.setPrimeChannel(id, (prime[id] ?? '').trim());
			primeSaved[id] = true;
			reloadSoon();
		} catch (err) {
			primeErr[id] = (err as { code?: string }).code === 'bad_channel' ? t('subs.prime_bad') : t('subs.prime_failed');
		}
	}

	const when = (iso: string) => t('subs.at', { date: shortDate(iso, prefs.zone), time: clock(iso, prefs.zone, prefs.fmt) });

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

	const PRIME_TEXT: Record<Exclude<PrimeStatus, ''>, string> = {
		off: 'subs.prime_off',
		waiting: 'subs.prime_waiting',
		retrying: 'subs.prime_retrying',
		unavailable: 'subs.prime_unavailable',
		no_prime: 'subs.prime_no_prime',
		no_channel: 'subs.prime_no_channel',
		renewed: 'subs.prime_renewed',
		error: 'subs.prime_error',
		no_session: 'subs.prime_no_session'
	};

	function primeLine(r: AccountSubs): string {
		const p = r.prime;
		if (!p) return '';
		if (!p.status) return t('subs.prime_pending');
		return t(PRIME_TEXT[p.status], {
			when: p.next ? when(p.next) : '–',
			error: p.error,
			channel: p.last_channel || p.channel
		});
	}

	function syncLine(r: AccountSubs): string {
		if (!r.follow.on) return t('subs.sync_sub');
		if (r.follow.error) return t('subs.sync_failed', { error: r.follow.error });
		if (!r.follow.at) return t('subs.sync_pending');
		return t('subs.sync_state', { n: r.follow.added, time: relTime(r.follow.at, now) });
	}
</script>

<section class="subs" aria-labelledby="subs-h">
	<div class="head">
		<h2 class="rh" id="subs-h">{t('subs.title')}</h2>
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

				{#if r.prime}
					<form class="prime" onsubmit={(e) => savePrime(e, r)}>
						<label for="pc-{a.id}"><b>{t('subs.prime')}</b><small>{t('subs.prime_sub')}</small></label>
						<span class="row">
							<input
								id="pc-{a.id}"
								type="text"
								autocomplete="off"
								spellcheck="false"
								placeholder={t('subs.prime_placeholder')}
								bind:value={prime[a.id]}
								oninput={() => (primeSaved[a.id] = false)}
							/>
							<button type="submit" class="btn">{primeSaved[a.id] ? t('subs.prime_saved') : t('subs.prime_save')}</button>
						</span>
						{#if primeErr[a.id]}<small class="bad" role="alert">{primeErr[a.id]}</small>{/if}
						<small class:bad={r.prime.status === 'error'}>{primeLine(r)}</small>
					</form>
				{/if}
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
	.list,
	.prime,
	label {
		display: grid;
		gap: 3px;
		min-width: 0;
	}
	.lbl b,
	label b {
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
	.row {
		display: flex;
		gap: 6px;
	}
	input {
		flex: 1;
		min-width: 0;
		font: inherit;
		font-size: 13px;
		padding: 4px 8px;
		border-radius: 6px;
		border: 1px solid var(--border);
		background: var(--surface-2);
		color: var(--text);
	}
	input:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 1px;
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
