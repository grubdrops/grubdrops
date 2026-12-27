<script lang="ts">
	import { tick, untrack } from 'svelte';
	import { api } from '$lib/app';
	import { ApiError } from '$lib/api/client';
	import type { Account, Platform, PlayDrops, PlayDropsMatch } from '$lib/api/types';
	import { addToLists, homeList, tookIt } from '$lib/add-to-lists';
	import AddToLists from '$lib/components/AddToLists.svelte';
	import CampaignDrawer, { type CampaignTarget } from '$lib/components/CampaignDrawer.svelte';
	import { gameKey, isAdded } from '$lib/discover';
	import { formatInt } from '$lib/format';
	import { linkHref } from '$lib/games';
	import { t, tn } from '$lib/i18n/index.svelte';
	import { getLive } from '$lib/live-context';
	import { PLATFORMS } from '$lib/points';
	import Hint from '$lib/components/Hint.svelte';
	import Icon from '$lib/components/Icon.svelte';
	import NewPill from '$lib/components/NewPill.svelte';
	import PlatformMark from '$lib/components/PlatformMark.svelte';

	const LINK_LABEL = { twitch: 'play.link_twitch', kick: 'play.link_kick' } as const;
	const HOURS = [0, 1, 5, 10, 25, 50, 100];
	const STEAM_ERR = {
		bad_key: 'play.err_bad_key',
		not_found: 'play.err_not_found',
		private: 'play.err_private',
		unavailable: 'play.err_unavailable',
		too_many: 'play.err_too_many'
	} as const;

	/** Loaded with the page's settings, so the section never grows after it shows; null: that failed. */
	let { initial }: { initial: PlayDrops | null } = $props();
	const live = getLive();
	let d = $state(untrack(() => initial));

	/** The control whose last save or check failed; the message shows next to it. */
	type Where = Platform | 'steam' | 'hours' | 'extra' | 'check';
	let failed = $state<Where | null>(null);
	let checking = $state(false);
	/** Saves and checks under way: until they end, an empty list says nothing. */
	let pending = $state(0);
	const on = $derived(!!d && (d.twitch || d.kick));
	/** A platform that is on couldn't be read; its own row says so. */
	const unread = $derived(PLATFORMS.some((p) => d?.[p] && d.errors[p]));
	const hours = $derived(d ? [...new Set([...HOURS, d.min_hours])].sort((a, b) => a - b) : HOURS);

	// Saves run one after the other, so a slow answer can't undo a later one.
	let queue: Promise<unknown> = Promise.resolve();
	let saves = 0;
	/** Saves, then checks for drops unless another save has started. */
	async function run(change: () => Promise<PlayDrops>): Promise<void> {
		const mine = ++saves;
		pending++;
		const job = queue.then(async () => {
			d = await change();
		});
		queue = job.catch(() => {});
		try {
			await job;
		} finally {
			if (mine === saves) void check();
			pending--;
		}
	}

	let checks = 0;
	async function check(refresh = false): Promise<void> {
		const at = saves;
		const mine = ++checks;
		// Only a check the user asked for shows as one.
		if (refresh) checking = true;
		pending++;
		try {
			const r = await api.checkPlayDrops(refresh);
			// A save or check since then brings its own answer.
			if (at === saves && mine === checks) d = r;
			if (failed === 'check') failed = null;
		} catch {
			failed ??= 'check';
		} finally {
			if (refresh) checking = false;
			pending--;
		}
	}

	async function save(where: Where, change: () => Promise<PlayDrops>): Promise<boolean> {
		failed = null;
		try {
			await run(change);
			return true;
		} catch {
			failed = where;
			return false;
		}
	}

	/** Saves a select's new value; a failed save puts the old one back. */
	async function pick(e: Event, where: Where, was: string | number, change: (v: string) => Promise<PlayDrops>): Promise<void> {
		const el = e.currentTarget as HTMLSelectElement;
		const v = el.value;
		if (!(await save(where, () => change(v)))) el.value = String(was);
	}

	let editing = $state(false);
	let profile = $state('');
	let key = $state('');
	let linking = $state(false);
	let linkErr = $state<string>('');
	let profileInput = $state<HTMLInputElement>();
	let addBtn = $state<HTMLButtonElement>();

	function open(): void {
		editing = true;
		void tick().then(() => profileInput?.focus());
	}
	function close(): void {
		editing = false;
		profile = key = linkErr = '';
	}
	const canLink = $derived(!linking && profile.trim() !== '' && (key.trim() !== '' || !!d?.steam.length));
	async function link(): Promise<void> {
		if (!canLink) return;
		linking = true;
		linkErr = '';
		try {
			await run(() => api.linkSteam(profile.trim(), key.trim()));
			close();
			await tick();
			addBtn?.focus();
		} catch (e) {
			const code = e instanceof ApiError ? e.code : '';
			linkErr = t(code in STEAM_ERR ? STEAM_ERR[code as keyof typeof STEAM_ERR] : 'settings.save_failed');
		} finally {
			linking = false;
		}
	}
	/** The Steam account whose removal waits for a yes. */
	let removing = $state<string | null>(null);
	async function askRemove(id: string): Promise<void> {
		removing = id;
		await tick();
		document.getElementById(`rm-yes-${id}`)?.focus();
	}
	async function keepSteam(id: string): Promise<void> {
		removing = null;
		await tick();
		document.getElementById(`rm-${id}`)?.focus();
	}
	async function removeSteam(id: string): Promise<void> {
		removing = null;
		await save('steam', () => api.unlinkSteam(id));
		addBtn?.focus();
	}
	function formKey(e: KeyboardEvent): void {
		if (e.key === 'Enter' && e.isTrusted) void link();
		else if (e.key === 'Escape' && !linking) close();
	}

	const choices = (p: Platform): Account[] => live.accounts.filter((a) => a.platform === p);
	/** A link to a removed account counts as any account, so it shows as that. */
	const linkOf = (id: string, p: Platform): string => (id === 'none' || choices(p).some((a) => a.id === id) ? id : '');

	let extra = $state('');
	let extraInput = $state<HTMLInputElement>();
	async function addExtra(): Promise<void> {
		const name = extra.trim();
		if (name === '' || !d) return;
		// The list is read when the save runs: one before it may have changed it.
		if (await save('extra', () => api.savePlayDrops({ extra: [...(d?.extra ?? []), name] })) && extra.trim() === name) extra = '';
		extraInput?.focus();
	}
	async function removeExtra(name: string): Promise<void> {
		if (!d) return;
		await save('extra', () => api.savePlayDrops({ extra: (d?.extra ?? []).filter((n) => n !== name) }));
		extraInput?.focus();
	}

	let drawer = $state<CampaignTarget | null>(null);
	let acting = $state(false);
	/** What the last add or hide did; it outlives the row, which goes away. */
	let acted = $state<{ text: string; bad?: boolean; undo?: string } | null>(null);
	let checkBtn = $state<HTMLButtonElement>();
	let undoBtn = $state<HTMLButtonElement>();

	/** Runs a row's action and, when it changed something, rechecks in the background: the list is the last check's. */
	async function act(job: () => Promise<boolean>): Promise<void> {
		acting = true;
		acted = null;
		try {
			if (await job()) void check().then(refocus);
		} finally {
			acting = false;
			await refocus();
		}
	}

	/** Focus moves on when its button went away with the row. */
	async function refocus(): Promise<void> {
		await tick();
		if (document.activeElement === document.body) (undoBtn ?? checkBtn)?.focus({ preventScroll: true });
	}

	async function add(m: PlayDropsMatch, ids: string[]): Promise<boolean> {
		let ok = false;
		await act(async () => {
			const r = await addToLists(api, live.lists, { id: '', name: m.game }, ids);
			const took = tookIt(r, t('games.shared_short'));
			ok = took.length > 0 && r.missed.length === 0;
			if (r.missed.length > 0) acted = { text: t('games.add_to_failed', { lists: r.missed.join(', ') }), bad: true };
			else if (ok) acted = { text: t('games.added_to', { game: r.game.name, lists: took.join(', ') }) };
			else if (r.dupe !== null) acted = { text: t('games.already', { n: r.dupe }) };
			else acted = { text: t('discover.add_failed', { game: m.game }), bad: true };
			try {
				if (r.done.length + r.missed.length > 0) live.lists = await api.lists();
				if (r.shared) live.games = await api.games();
			} catch {
				/* the lists and games events refetch */
			}
			return !r.failed;
		});
		return ok;
	}

	/** Hides a game here and on Discover, or shows it again. Its row goes at once, so a double click would hide the next game too. */
	function hide(name: string, hidden: boolean): Promise<void> {
		return act(async () => {
			const key = gameKey(name);
			try {
				await api.setDiscoverHidden({ key, name }, hidden);
			} catch {
				acted = { text: t('discover.hidden_failed', { game: name }), bad: true };
				return false;
			}
			if (!hidden) return true;
			acted = { text: t('play.hidden', { game: name }), undo: name };
			if (d) d.matches = d.matches.filter((m) => gameKey(m.game) !== key);
			return true;
		});
	}
</script>

<h3 class="sub-h"><span class="tile sm" aria-hidden="true"><Icon name="gift" size={13} /></span>{t('play.title')}<NewPill since="2.7" /></h3>
<p class="help intro">{t('play.sub')}</p>
{#snippet bad(where: Where)}
	{#if failed === where}<small class="bad" role="alert">{where === 'check' ? t('play.check_failed') : t('settings.save_failed')}</small>{/if}
{/snippet}

{#if !d}<p class="help intro bad" role="alert">{t('play.load_failed')}</p>{/if}
<div class="panel">
	{#each PLATFORMS as p (p)}
		<div class="row ev">
			<PlatformMark platform={p} />
			<div class="lbl">
				<b id="play-{p}">{p === 'twitch' ? t('play.twitch') : t('play.kick')}</b>
				{#if d?.[p] && d.errors[p]}
					<small class="bad">
						{#if d.errors[p] === 'needs_android'}{t('discover.needs_android')} <a href="#accounts">{t('discover.needs_android_link')}</a>{:else}{t('play.catalog_failed')}{/if}
					</small>
				{/if}
				{@render bad(p)}
			</div>
			<button type="button" class="sw" role="switch" aria-checked={d?.[p] ?? false} aria-labelledby="play-{p}" disabled={!d || linking} onclick={() => save(p, () => api.savePlayDrops({ [p]: !d?.[p] }))}
			></button>
		</div>
	{/each}

	<div class="card-body">
		<div class="card-title">
			<b>Steam</b>
			{#if d && !editing}
				<button type="button" class="btn tint push" onclick={open} bind:this={addBtn}>{t('play.add_steam')}</button>
			{/if}
		</div>
		{#if d && d.steam.length > 0}
			<ul class="steam">
				{#each d.steam as a (a.steam_id)}
					<li>
						<div class="lbl">
							<a href="https://steamcommunity.com/profiles/{a.steam_id}" target="_blank" rel="noopener noreferrer">{a.name}</a>
							<small>{tn('play.counted', a.games, { used: formatInt(a.counted) })}</small>
							{#if a.error}<small class="bad">{t(STEAM_ERR[a.error])}</small>{/if}
						</div>
						<div class="links">
							{#each PLATFORMS as p (p)}
								<label>
									<PlatformMark platform={p} />
									<select class="sel" aria-label="{t(LINK_LABEL[p])} {a.name}" value={linkOf(a[p], p)} disabled={linking} onchange={(e) => pick(e, 'steam', linkOf(a[p], p), (v) => api.setSteam(a.steam_id, { [p]: v }))}>
										<option value="">{t('play.link_any')}</option>
										{#each choices(p) as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
										<option value="none">{t('play.link_none')}</option>
									</select>
								</label>
							{/each}
						</div>
						<button type="button" class="x" class:gone={removing === a.steam_id} id="rm-{a.steam_id}" aria-label={t('welcome.remove_account', { name: a.name })} disabled={linking} onclick={() => askRemove(a.steam_id)}><Icon name="x" size={14} /></button>
						{#if removing === a.steam_id}
							<!-- svelte-ignore a11y_no_static_element_interactions -->
							<div class="sure" onkeydown={(e) => e.key === 'Escape' && keepSteam(a.steam_id)}>
								<small>{t(d.steam.length === 1 ? 'play.remove_last' : 'play.remove_steam', { name: a.name })}</small>
								<button type="button" class="btn danger" id="rm-yes-{a.steam_id}" disabled={linking} onclick={() => removeSteam(a.steam_id)}>{t('accounts.remove_yes')}</button>
								<button type="button" class="btn" onclick={() => keepSteam(a.steam_id)}>{t('accounts.cancel')}</button>
							</div>
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
		{@render bad('steam')}
		{#if editing}
			<div class="two">
				<div class="field">
					<label for="steam-profile">{t('play.profile')}</label>
					<input class="inp" id="steam-profile" name="steam-profile" type="text" autocomplete="off" autocapitalize="none" spellcheck="false" placeholder="steamcommunity.com/id/…" readonly={linking} bind:value={profile} bind:this={profileInput} onkeydown={formKey} />
				</div>
				<div class="field">
					<label for="steam-key">{t('play.key')}</label>
					<input class="inp masked" id="steam-key" name="steam-key" type="text" autocomplete="off" autocapitalize="none" spellcheck="false" data-1p-ignore data-lpignore="true" data-bwignore placeholder={d?.steam.length ? t('play.key_keep') : ''} readonly={linking} bind:value={key} onkeydown={formKey} />
				</div>
			</div>
			<Hint text={t('play.steam_help')}><a href="https://steamcommunity.com/dev/apikey" target="_blank" rel="noopener noreferrer">{t('play.get_key')}</a></Hint>
			{#if linkErr}<span class="feedback bad" role="alert">{linkErr}</span>{/if}
			<div class="inline wrap">
				<button type="button" class="btn" disabled={!canLink} onclick={link}>{linking ? t('play.checking') : t('settings.connect')}</button>
				<button type="button" class="btn ghost" disabled={linking} onclick={close}>{t('accounts.cancel')}</button>
			</div>
		{/if}
	</div>

	{#if d && d.steam.length > 0}
		<div class="row">
			<div class="lbl"><b id="play-hours">{t('play.min_hours')}</b><small>{t('play.min_hours_sub')}</small>{@render bad('hours')}</div>
			<select class="sel" aria-labelledby="play-hours" value={d.min_hours} disabled={linking} onchange={(e) => pick(e, 'hours', d?.min_hours ?? 1, (v) => api.savePlayDrops({ min_hours: Number(v) }))}>
				{#each hours as h (h)}<option value={h}>{h === 0 ? t('play.any') : tn('settings.n_hours', h)}</option>{/each}
			</select>
		</div>
	{/if}

	<div class="card-body">
		<div class="field">
			<label for="play-extra">{t('play.extra')}</label>
			<div class="inline">
				<input class="inp grow name" id="play-extra" name="play-extra" type="text" maxlength="100" autocomplete="off" placeholder={t('play.extra_ph')} disabled={!d || linking} bind:value={extra} bind:this={extraInput} onkeydown={(e) => e.key === 'Enter' && e.isTrusted && addExtra()} />
				<button type="button" class="btn" disabled={extra.trim() === '' || linking} onclick={addExtra}>{t('force.add_btn')}</button>
			</div>
			{@render bad('extra')}
		</div>
		{#if d && d.extra.length > 0}
			<ul class="names" aria-label={t('play.extra')}>
				{#each d.extra as n (n)}
					<li><span>{n}</span><button type="button" aria-label={t('welcome.remove', { game: n })} disabled={linking} onclick={() => removeExtra(n)}><Icon name="x" size={13} /></button></li>
				{/each}
			</ul>
		{/if}
	</div>

	{#if d && on}
		<div class="card-body">
			<div class="card-title">
				<b>{t('play.live')}</b>
				<button type="button" class="btn push" disabled={checking} bind:this={checkBtn} onclick={() => check(true)}>{checking ? t('play.checking') : t('play.check')}</button>
			</div>
			{@render bad('check')}
			<div>
				{#if d.matches.length > 0}
					<ul class="hits">
						{#each d.matches as m (`${m.platform}:${m.id}:${m.account_id}`)}
							{@const href = linkHref(m.link_url)}
							{@const main = homeList(live.accounts, m.platform, m.account_id)}
							{@const onShared = isAdded(live.games?.games ?? [], m.game)}
							<li>
								<button type="button" class="open" data-campaign aria-haspopup="dialog" title={t('campaign.open')} onclick={() => (drawer = { platform: m.platform, id: m.id })}>
									<PlatformMark platform={m.platform} />
									<span class="lbl">
										<b>{m.game}</b>
										<small>{m.campaign}{#if m.account_name}{' · '}{t('play.for', { name: m.account_name })}{/if}</small>
										<small class="as">{m.steam_name ? t('play.as_steam', { name: m.played_as, hours: formatInt(m.hours), who: m.steam_name }) : t('play.as_extra', { name: m.played_as })}</small>
									</span>
								</button>
								<div class="acts">
									{#if href}<a class="btn" {href} target="_blank" rel="noopener noreferrer">{t('discover.link')}</a>{/if}
									<AddToLists game={{ id: '', name: m.game }} {onShared} {main} label={t('discover.add')} disabled={acting} onadd={(ids) => add(m, ids)} />
									<button type="button" class="btn ghost" title={t('play.never_title', { game: m.game })} aria-label={t('play.never_title', { game: m.game })} disabled={acting} onclick={(e) => e.detail < 2 && hide(m.game, true)}>{t('play.never')}</button>
								</div>
							</li>
						{/each}
					</ul>
				{:else if pending > 0}
					<p class="help">{t('play.checking')}</p>
				{:else if d.checked_at && !unread}
					<p class="help">{t('play.live_none')}</p>
				{/if}
				{#if acted}
					<p class="help acted" class:bad={acted.bad} role={acted.bad ? 'alert' : 'status'}>
						{acted.text}
						{#if acted.undo}{@const g = acted.undo}<button type="button" class="undo" bind:this={undoBtn} disabled={acting} onclick={() => hide(g, false)}>{t('needslink.undo')}</button>{/if}
					</p>
				{/if}
			</div>
		</div>
	{/if}
</div>

<CampaignDrawer target={drawer} onclose={() => (drawer = null)} />

<style>
	.help {
		margin: 0;
		color: var(--t2);
		font-size: 12.5px;
	}
	.help.intro {
		margin: 0 0 10px;
	}
	.push {
		margin-left: auto;
	}
	.panel .bad,
	.help.bad {
		color: var(--red);
	}
	.card-body > small,
	.field > small {
		font-size: 12.5px;
	}
	/* Masked by CSS, not a password input, so password managers leave it alone. */
	.masked {
		-webkit-text-security: disc;
	}
	.grow {
		flex: 1;
		min-width: 0;
	}
	.inline .btn.ghost,
	.acts .btn.ghost {
		background: none;
		border-color: transparent;
		color: var(--t2);
	}
	.steam {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: 14px;
	}
	.steam li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 8px 14px;
	}
	.steam .lbl {
		flex: 1 1 160px;
		font-size: 13px;
	}
	.sure {
		display: flex;
		flex: 1 1 100%;
		flex-wrap: wrap;
		align-items: center;
		justify-content: flex-end;
		gap: 8px;
		order: 2;
		font-size: 12.5px;
		overflow-wrap: anywhere;
	}
	.sure small {
		flex: 1 1 160px;
		min-width: 0;
		font-size: inherit;
	}
	/* Keeps its place, so the selects don't move. */
	.gone {
		visibility: hidden;
	}
	.btn.danger {
		color: var(--red);
	}
	.links {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 8px 12px;
		min-width: 0;
	}
	.links label {
		display: inline-flex;
		align-items: center;
		gap: 8px;
		min-width: 0;
	}
	.links .sel {
		width: 150px;
		text-overflow: ellipsis;
	}
	a:not(.btn),
	.undo {
		text-decoration: underline;
		text-underline-offset: 3px;
	}
	.panel .inp.name {
		font-family: var(--font);
		font-size: 13px;
	}
	ul {
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.names {
		display: flex;
		flex-wrap: wrap;
		gap: 6px;
	}
	.names li {
		display: inline-flex;
		align-items: center;
		max-width: 100%;
		padding-left: 10px;
		border: 1px solid var(--border);
		border-radius: 999px;
		background: var(--surface-2);
		font-size: 13px;
	}
	.names span {
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.names button,
	.x {
		display: grid;
		flex: none;
		place-items: center;
		width: 28px;
		height: 28px;
		padding: 0;
		border: 0;
		border-radius: 50%;
		background: none;
		color: var(--t2);
		cursor: pointer;
	}
	.names button:focus-visible,
	.x:focus-visible {
		outline: 2px solid var(--hue);
	}
	.names button:active,
	.x:active {
		background: var(--border);
		color: var(--text);
	}
	/* One height for all of a row's buttons. */
	.hits {
		--add-height: 32px;
		/* Every button in it shows its own press. */
		-webkit-tap-highlight-color: transparent;
	}
	@media (hover: hover) {
		.open:hover {
			background: var(--surface-2);
		}
		.names button:hover,
		.x:hover {
			color: var(--text);
		}
	}
	@media (pointer: coarse) {
		.hits {
			--add-height: 38px;
		}
		.names button,
		.x {
			width: 38px;
			height: 38px;
		}
	}
	.hits {
		display: grid;
		gap: 16px;
	}
	.hits li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 8px 12px;
		min-width: 0;
	}
	.open {
		display: flex;
		flex: 1 1 260px;
		align-items: flex-start;
		gap: 12px;
		min-width: 0;
		margin: -6px -8px;
		padding: 6px 8px;
		border: 0;
		border-radius: 8px;
		background: none;
		color: inherit;
		font: inherit;
		text-align: left;
		cursor: pointer;
	}
	.open:active,
	.acts .btn:active:not(:disabled) {
		background: var(--surface-3);
	}
	.open:focus-visible,
	.undo:focus-visible {
		outline: 2px solid var(--hue);
	}
	.acts {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 8px;
	}
	.acts .btn {
		min-height: var(--add-height);
		padding: 0 10px;
		font-size: 12.5px;
	}
	/* Stays in view beside a long list. */
	.acted {
		position: sticky;
		bottom: 12px;
		width: fit-content;
		max-width: 100%;
		box-sizing: border-box;
		margin-top: 12px;
		padding: 8px 12px;
		border: 1px solid var(--border);
		border-radius: 8px;
		background: var(--bg);
		overflow-wrap: anywhere;
	}
	.undo {
		/* Easier to tap than the word is tall. */
		margin: -10px -6px;
		padding: 10px 6px;
		border: 0;
		background: none;
		color: inherit;
		font: inherit;
		cursor: pointer;
	}
	.hits li :global(.pm) {
		margin-top: 3px;
	}
	.panel .hits .as {
		color: var(--t3);
	}
	@media (max-width: 720px) {
		/* Mark, label and switch stay on one line. */
		.panel .row.ev {
			flex-wrap: nowrap;
		}
		/* Name and remove on one line, the two selects under them. */
		.links {
			order: 1;
			width: 100%;
		}
		.links label {
			flex: 1 1 200px;
		}
		.sure small {
			flex-basis: 100%;
		}
		.links .sel {
			flex: 1;
			width: auto;
		}
	}
</style>
