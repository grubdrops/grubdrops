<script lang="ts">
	import { untrack } from 'svelte';
	import PlatformMark from '$lib/components/PlatformMark.svelte';
	import { catalog, seedAccounts, seedLists, shared as seedShared, type Acct, type Mode, type NamedList, type Variant } from './_data';

	let { variant }: { variant: Variant } = $props();
	const v = $derived(variant.id);
	// C to F keep lists as their own objects; D and F add per-account skips on top.
	const named = $derived(v !== 'a' && v !== 'b');
	const skips = $derived(v === 'd' || v === 'f');

	let accts = $state<Acct[]>(untrack(() => seedAccounts(variant.id)).map((a) => ({ ...a, seen: [...seedShared] })));
	let lists = $state<NamedList[]>(untrack(() => seedLists(variant.id)));
	let sharedA = $state<string[]>([...seedShared]);
	// Named variants keep the Shared list as lists[0], so the editor and picker treat it like any list.
	const shared = $derived(named ? lists[0].games : sharedA);
	function setShared(next: string[]): void {
		if (named) lists[0].games = next;
		else sharedA = next;
	}

	function listGames(id: string): string[] {
		const l = lists.find((x) => x.id === id);
		if (!l) return [];
		if (!l.base) return l.games;
		const kept = listGames(l.base).filter((g) => !(l.minus ?? []).includes(g));
		return [...kept, ...(l.extra ?? []).filter((g) => !kept.includes(g))];
	}
	function gamesOf(a: Acct): string[] {
		switch (a.mode) {
			case 'shared':
				return shared;
			case 'skip':
				return shared.filter((g) => !a.skip.includes(g));
			case 'own':
				return a.own;
			case 'list':
				return skips ? listGames(a.list).filter((g) => !a.skip.includes(g)) : listGames(a.list);
		}
	}
	const listName = (id: string) => lists.find((l) => l.id === id)?.name ?? '';
	const onList = (id: string) => accts.filter((a) => a.list === id).length;
	const skipsOn = (a: Acct) => a.skip.filter((g) => listGames(a.list).includes(g)).length;
	const newOnShared = (a: Acct) => shared.filter((g) => !a.own.includes(g) && !(a.seen ?? []).includes(g));
	const plural = (n: number, w: string) => `${n} ${w}${n === 1 ? '' : 's'}`;
	// Every game on any list, Shared order first, for the grid rows.
	const allGames = $derived([...new Set(lists.flatMap((l) => listGames(l.id)))]);

	// ---- editor ----
	type Target = { kind: 'acct' | 'list'; id: string };
	let target = $state<Target | null>(null);
	let dlg = $state<HTMLDialogElement | null>(null);
	let mode = $state<Mode>('own');
	let draft = $state<string[]>([]);
	let skip = $state<string[]>([]);
	let name = $state('');
	let draftList = $state('shared');
	let draftBase = $state('');
	let minus = $state<string[]>([]);
	let extra = $state<string[]>([]);
	let origin = $state<string | null>(null);
	let snap = $state('');
	let q = $state('');
	let copyFrom = $state('');

	const acct = $derived(target?.kind === 'acct' ? (accts.find((a) => a.id === target?.id) ?? null) : null);
	const list = $derived(target?.kind === 'list' ? (lists.find((l) => l.id === target?.id) ?? null) : null);
	const cur = () => JSON.stringify({ mode, draft, skip, name, draftList, draftBase, minus, extra });
	const dirty = $derived(target !== null && cur() !== snap);
	const based = () => {
		const kept = listGames(draftBase).filter((g) => !minus.includes(g));
		return [...kept, ...extra.filter((g) => !kept.includes(g))];
	};
	// What the editor shows: an account's skip view (D/F), a based list (E), or a plain ranked list.
	const view = $derived(
		acct && skips ? 'pick' : list && draftBase ? 'based' : mode === 'shared' ? 'shared' : mode === 'skip' ? 'skip' : 'own'
	);
	const draftCount = $derived.by(() => {
		if (view === 'pick') return listGames(draftList).filter((g) => !skip.includes(g)).length;
		if (view === 'based') return based().length;
		if (view === 'shared') return shared.length;
		if (view === 'skip') return shared.filter((g) => !skip.includes(g)).length;
		return draft.length;
	});
	// Only Shared games added since the last save; ones the user dropped on purpose stay quiet.
	const missing = $derived(acct && view === 'own' && v === 'a' ? shared.filter((g) => !draft.includes(g) && !(acct.seen ?? []).includes(g)) : []);
	const copySources = $derived(
		named
			? lists.filter((l) => l.id !== 'shared' && l.id !== list?.id).map((l) => ({ id: l.id, label: l.name }))
			: accts.filter((a) => a.id !== acct?.id && a.mode !== 'shared').map((a) => ({ id: a.id, label: a.name }))
	);
	const baseOptions = $derived(lists.filter((l) => l.id !== list?.id && !l.base));

	function reset(): void {
		draftBase = '';
		minus = [];
		extra = [];
		origin = null;
		q = '';
	}
	function openAcct(a: Acct, as?: Mode): void {
		target = { kind: 'acct', id: a.id };
		reset();
		mode = a.mode;
		draft = [...a.own];
		skip = [...a.skip];
		name = '';
		draftList = a.list;
		snap = cur();
		if (as) setMode(as);
		else if (mode === 'own' && draft.length === 0) prefill();
		dlg?.showModal();
	}
	function openList(l: NamedList): void {
		target = { kind: 'list', id: l.id };
		reset();
		mode = 'own';
		draft = [...l.games];
		skip = [];
		name = l.name;
		draftList = l.id;
		draftBase = l.base ?? '';
		minus = [...(l.minus ?? [])];
		extra = [...(l.extra ?? [])];
		snap = cur();
		if (!draftBase && draft.length === 0) prefill();
		dlg?.showModal();
	}
	function newList(): void {
		const id = `l${lists.length + 1}`;
		// E starts a new list on top of Shared, the others from a copy of it.
		lists.push(v === 'e' ? { id, name: `List ${lists.length}`, games: [], base: 'shared', minus: [], extra: [] } : { id, name: `List ${lists.length}`, games: [] });
		openList(lists[lists.length - 1]);
		snap = '';
	}
	function setMode(m: Mode): void {
		mode = m;
		if (m === 'own' && draft.length === 0) prefill();
	}
	function setBase(b: string): void {
		if (!b) {
			draft = based();
			origin = `Copied the games from ${listName(draftBase)}; new ones there no longer arrive.`;
		} else {
			minus = [];
			extra = [];
		}
		draftBase = b;
	}
	function prefill(): void {
		draft = [...shared];
		origin = 'Pre-filled from the Shared list.';
	}
	function copyShared(): void {
		draft = [...shared];
		origin = 'Copied from the Shared list.';
	}
	function copy(id: string): void {
		if (!id) return;
		if (named) {
			draft = [...listGames(id)];
			origin = `Copied from ${listName(id)}.`;
		} else {
			const a = accts.find((x) => x.id === id);
			if (a) {
				draft = [...gamesOf(a)];
				origin = `Copied from ${a.name}.`;
			}
		}
		copyFrom = '';
	}
	function clearAll(): void {
		draft = [];
		origin = 'Cleared.';
	}
	function move(i: number, d: -1 | 1): void {
		const j = i + d;
		if (j < 0 || j >= draft.length) return;
		const next = [...draft];
		[next[i], next[j]] = [next[j], next[i]];
		draft = next;
	}
	function addTyped(): void {
		const g = q.trim();
		q = '';
		if (!g) return;
		if (view === 'based') {
			if (!based().some((x) => x.toLowerCase() === g.toLowerCase())) extra = [...extra, g];
		} else if (!draft.some((x) => x.toLowerCase() === g.toLowerCase())) draft = [...draft, g];
	}
	const flip = (arr: string[], g: string) => (arr.includes(g) ? arr.filter((x) => x !== g) : [...arr, g]);
	function save(): void {
		if (acct) {
			acct.mode = mode;
			if (mode === 'own') acct.own = [...draft];
			if (skips) {
				acct.list = draftList;
				acct.skip = skip.filter((g) => listGames(draftList).includes(g));
			} else acct.skip = [...skip];
			acct.seen = [...shared];
		}
		if (list) {
			if (draftBase) {
				list.base = draftBase;
				list.minus = [...minus];
				list.extra = [...extra];
			} else {
				list.base = undefined;
				list.games = [...draft];
			}
			if (name.trim()) list.name = name.trim();
		}
		dlg?.close();
	}

	// ---- rail switch (A) ----
	function toggleOwn(a: Acct): void {
		if (a.mode === 'own') a.mode = 'shared';
		else openAcct(a, 'own');
	}
	function summary(a: Acct): string {
		if (a.mode === 'skip') return `Shared, skips ${a.skip.length}`;
		if (a.mode === 'own') return `Own list · ${plural(a.own.length, 'game')}`;
		return 'Shared list';
	}
	function listSub(l: NamedList): string {
		return `${plural(listGames(l.id).length, 'game')} · ${plural(onList(l.id), 'account')}`;
	}
	function baseSub(l: NamedList): string {
		const parts = [`${listName(l.base ?? '')}`];
		if (l.minus?.length) parts.push(`minus ${l.minus.length}`);
		if (l.extra?.length) parts.push(`plus ${l.extra.length}`);
		return parts.join(' ');
	}

	// ---- Add a game: the Games search bar, with a list picker ----
	let find = $state('');
	let pick = $state<string | null>(null);
	let picked = $state<string[]>([]);
	let addedMsg = $state<string | null>(null);
	const options = $derived(
		named
			? lists.map((l) => ({ id: l.id, label: l.name, sub: l.base ? `${baseSub(l)} · ${plural(onList(l.id), 'account')}` : plural(onList(l.id), 'account') }))
			: [
					{
						id: 'shared',
						label: 'Shared list',
						sub: `${plural(accts.filter((a) => a.mode === 'shared' || a.mode === 'skip').length, 'account')} get it`
					},
					...accts.filter((a) => a.mode === 'own').map((a) => ({ id: a.id, label: `${a.name}, own list`, sub: plural(a.own.length, 'game') }))
				]
	);
	function has(id: string, g: string): boolean {
		if (id === 'shared') return shared.includes(g);
		if (named) return listGames(id).includes(g);
		return accts.find((a) => a.id === id)?.own.includes(g) ?? false;
	}
	const known = $derived(named ? allGames : [...new Set([...shared, ...accts.flatMap((a) => a.own)])]);
	const found = $derived.by(() => {
		const s = find.trim().toLowerCase();
		if (!s) return [];
		const hits = [...new Set([...catalog, ...known])].filter((n) => n.toLowerCase().includes(s)).slice(0, 5);
		// Last row adds the typed name as-is, like the real search.
		return hits.some((n) => n.toLowerCase() === s) ? hits : [...hits, find.trim()];
	});
	function where(g: string): string {
		const on = options.filter((o) => has(o.id, g)).map((o) => (o.id === 'shared' ? `Shared #${shared.indexOf(g) + 1}` : o.label));
		return on.length ? `On ${on.join(', ')}` : '';
	}
	function marked(n: string): { pre: string; hit: string; post: string } {
		const s = find.trim();
		const i = n.toLowerCase().indexOf(s.toLowerCase());
		return i < 0 ? { pre: n, hit: '', post: '' } : { pre: n.slice(0, i), hit: n.slice(i, i + s.length), post: n.slice(i + s.length) };
	}
	function openPick(g: string): void {
		pick = pick === g ? null : g;
		picked = has('shared', g) ? [] : ['shared'];
	}
	function addTo(g: string, ids: string[]): void {
		const labels: string[] = [];
		for (const id of ids) {
			if (id === 'shared') {
				setShared([...shared, g]);
				labels.push('Shared');
			} else if (named) {
				const l = lists.find((x) => x.id === id);
				if (!l) continue;
				// A based list takes new games as extras.
				if (l.base) l.extra = [...(l.extra ?? []), g];
				else l.games = [...l.games, g];
				labels.push(l.name);
			} else {
				const a = accts.find((x) => x.id === id);
				if (!a) continue;
				a.own = [...a.own, g];
				labels.push(a.name);
			}
		}
		addedMsg = `Added ${g} to ${labels.join(', ')}.`;
		pick = null;
		find = '';
	}
</script>

{#snippet draftTag(n: number)}
	<small class="own">{plural(n, 'game')} <span class="pill">unsaved</span></small>
{/snippet}

{#snippet listIcon()}
	<span class="mk" aria-hidden="true"><svg viewBox="0 0 24 24"><path d="M4 6h16M4 12h16M4 18h10" /></svg></span>
{/snippet}

{#snippet check(on: boolean)}
	<svg viewBox="0 0 24 24" aria-hidden="true"><path d={on ? 'm5 12 5 5 9-10' : 'M7 12h10'} /></svg>
{/snippet}

<div class="app">
	<aside class="rail" aria-label="Lists">
		{#if named}
			<h2 class="rh">Lists</h2>
			<ul>
				{#each lists as l (l.id)}
					<li class="ri">
						{@render listIcon()}
						<span class="who">
							<b>{l.name}</b>
							{#if list?.id === l.id && dirty}
								{@render draftTag(draftCount)}
							{:else}
								<small>{listSub(l)}</small>
								{#if l.base}<small class="own">{baseSub(l)}</small>{/if}
							{/if}
						</span>
						<button type="button" class="lnk sm" onclick={() => openList(l)}>Edit</button>
					</li>
				{/each}
			</ul>
			<button type="button" class="btn ghost new" onclick={newList}>+ New list</button>
			{#if v !== 'f'}
				<h3 class="rh">Accounts</h3>
				<ul>
					{#each accts as a (a.id)}
						<li class="ri top">
							<PlatformMark platform={a.platform} />
							<span class="who">
								<b>{a.name}</b>
								{#if acct?.id === a.id && dirty}
									{@render draftTag(draftCount)}
								{:else}
									<small class:own={skips && skipsOn(a) > 0}
										>{plural(gamesOf(a).length, 'game')}{#if skips && skipsOn(a)}{' '}· skips {skipsOn(a)}{/if}</small
									>
								{/if}
								{#if skips}<button type="button" class="lnk sm left" onclick={() => openAcct(a)}>Skip games…</button>{/if}
							</span>
							<select class="sel" bind:value={a.list} onchange={() => (a.skip = [])} aria-label={`List for ${a.name}`}>
								{#each lists as l (l.id)}<option value={l.id}>{l.name}</option>{/each}
							</select>
						</li>
					{/each}
				</ul>
			{:else}
				<p class="hint">Accounts are the grid columns. Click a cell to skip or mine that game.</p>
			{/if}
		{:else}
			<h2 class="rh">Lists</h2>
			<div class="ri">
				{@render listIcon()}
				<span class="who">
					<b>Shared list</b>
					<small>{plural(shared.length, 'game')} · {plural(accts.filter((a) => a.mode !== 'own').length, 'account')}</small>
				</span>
			</div>
			<h3 class="rh">Accounts</h3>
			<ul>
				{#each accts as a (a.id)}
					<li class="ri">
						<PlatformMark platform={a.platform} />
						<span class="who">
							<b>{a.name}</b>
							{#if acct?.id === a.id && dirty}
								{@render draftTag(draftCount)}
							{:else if v === 'a'}
								{#if a.mode === 'own'}
									<small class="own"
										>{plural(a.own.length, 'game')} ·
										<button type="button" class="lnk" onclick={() => openAcct(a)}>Edit list</button></small
									>
									{#if newOnShared(a).length}<small class="warn">{newOnShared(a).length} new on Shared</small>{/if}
								{:else}
									<small>Shared list</small>
								{/if}
							{:else}
								<small class:own={a.mode !== 'shared'}>{summary(a)}</small>
							{/if}
						</span>
						{#if v === 'a'}
							<button
								type="button"
								class="sw"
								role="switch"
								aria-checked={a.mode === 'own' || (acct?.id === a.id && mode === 'own')}
								aria-label={`Own list for ${a.name}`}
								onclick={() => toggleOwn(a)}
							></button>
						{:else}
							<button type="button" class="lnk sm" onclick={() => openAcct(a)}>Change</button>
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
	</aside>

	<section class="main">
		<div class="add">
			<label class="find">
				<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" /></svg>
				<input
					type="search"
					bind:value={find}
					oninput={() => {
						pick = null;
						addedMsg = null;
					}}
					placeholder="Game name or category link"
					aria-label="Add a game"
					autocomplete="off"
				/>
			</label>
			{#if found.length}
				<ul class="sugg">
					{#each found as g, i (`${i}:${g}`)}
						{@const typed = !catalog.includes(g) && !known.includes(g)}
						{@const m = marked(g)}
						{@const on = where(g)}
						<li>
							<span class="thumb" aria-hidden="true">{typed ? '+' : g[0]}</span>
							<span class="snm">
								<b>{#if typed}Add "{g}"{:else}{m.pre}<mark>{m.hit}</mark>{m.post}{/if}</b>
								{#if on}<small>{on}</small>{/if}
							</span>
							<span class="split">
								<button type="button" class="add-btn" disabled={has('shared', g)} onclick={() => addTo(g, ['shared'])}
									>{has('shared', g) ? 'On Shared' : 'Add'}</button
								>
								<button
									type="button"
									class="add-btn caret"
									aria-label={`Choose lists for ${g}`}
									aria-expanded={pick === g}
									onclick={() => openPick(g)}
								>
									<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
								</button>
							</span>
							{#if pick === g}
								<div class="pop">
									<fieldset>
										<legend>Add {g} to</legend>
										{#each options as o (o.id)}
											{@const already = has(o.id, g)}
											<label class="opt" class:dim={already}>
												<input type="checkbox" value={o.id} bind:group={picked} disabled={already} />
												<span>{o.label}<small>{already ? 'already on it' : o.sub}</small></span>
											</label>
										{/each}
										<div class="foot tight">
											<button type="button" class="btn" onclick={() => (pick = null)}>Cancel</button>
											<button type="button" class="btn primary" disabled={picked.length === 0} onclick={() => addTo(g, picked)}
												>Add to {picked.length}</button
											>
										</div>
									</fieldset>
								</div>
							{/if}
						</li>
					{/each}
				</ul>
			{:else}
				<p class="hint2">
					Add puts it on the Shared list; the arrow picks lists. Try
					<button type="button" class="lnk" onclick={() => (find = 'Valorant')}>Valorant</button> or
					<button type="button" class="lnk" onclick={() => (find = 'Rust')}>Rust</button>.
				</p>
			{/if}
			{#if addedMsg}<p class="added" role="status">{addedMsg}</p>{/if}
		</div>

		{#if v === 'f'}
			<div class="ph">
				<h2>Who mines what</h2>
				<span class="cnt">✓ mines · – skipped · blank not on that list</span>
			</div>
			<div class="mx-wrap">
				<table class="mx">
					<thead>
						<tr>
							<th class="gcol" scope="col">Game</th>
							{#each accts as a (a.id)}
								<th scope="col">
									<span class="ah"><PlatformMark platform={a.platform} /><b>{a.name}</b></span>
									<select class="sel" bind:value={a.list} onchange={() => (a.skip = [])} aria-label={`List for ${a.name}`}>
										{#each lists as l (l.id)}<option value={l.id}>{l.name}</option>{/each}
									</select>
								</th>
							{/each}
						</tr>
					</thead>
					<tbody>
						{#each allGames as g, i (i)}
							<tr>
								<th class="gcol" scope="row">{g}</th>
								{#each accts as a (a.id)}
									<td>
										{#if listGames(a.list).includes(g)}
											{@const on = !a.skip.includes(g)}
											<button
												type="button"
												class="cell"
												class:on
												aria-pressed={on}
												aria-label={`${g} on ${a.name}`}
												title={on ? 'Mines it. Click to skip.' : 'Skipped. Click to mine.'}
												onclick={() => (a.skip = flip(a.skip, g))}>{@render check(on)}</button
											>
										{/if}
									</td>
								{/each}
							</tr>
						{/each}
					</tbody>
					<tfoot>
						<tr>
							<th class="gcol" scope="row">Mines</th>
							{#each accts as a (a.id)}<td class="tot">{gamesOf(a).length}</td>{/each}
						</tr>
					</tfoot>
				</table>
			</div>
		{:else}
			<div class="ph">
				<h2>Shared list</h2>
				<span class="cnt"
					>{plural(shared.length, 'game')}, top first{#if v === 'e'}{@const built = lists.filter((l) => l.base === 'shared')}{#if built.length}
							· {built.map((l) => l.name).join(', ')} {built.length === 1 ? 'builds' : 'build'} on it{/if}{/if}</span
				>
			</div>
			<ol class="gl big">
				{#each shared as g, i (g)}
					{@const skippers = accts.filter(
						(a) => a.skip.includes(g) && (a.mode === 'skip' || (skips && a.mode === 'list' && a.list === 'shared'))
					)}
					<li>
						<span class="n">{i + 1}</span>
						<span class="nm">{g}</span>
						{#if skippers.length}<span class="skipby">skipped by {skippers.map((a) => a.name).join(', ')}</span>{/if}
					</li>
				{/each}
			</ol>
		{/if}
	</section>
</div>

<dialog class="dlg" bind:this={dlg} aria-labelledby={`h-${v}`} onclose={() => (target = null)} onclick={(e) => e.target === dlg && dlg?.close()}>
	{#if target}
		<div class="dlg-head">
			<h2 id={`h-${v}`}>{acct ? `Games for ${acct.name}` : `Edit ${list?.name}`}</h2>
			<button type="button" class="ico" aria-label="Close" onclick={() => dlg?.close()}>
				<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M18 6 6 18M6 6l12 12" /></svg>
			</button>
		</div>

		{#if list && list.id !== 'shared'}
			<label class="row">Name <input class="inp" bind:value={name} /></label>
			{#if v === 'e'}
				<label class="row"
					>Based on
					<select class="sel wide" value={draftBase} onchange={(e) => setBase(e.currentTarget.value)}>
						<option value="">Nothing, its own games</option>
						{#each baseOptions as b (b.id)}<option value={b.id}>{b.name}</option>{/each}
					</select>
				</label>
			{/if}
		{/if}
		{#if list}
			<p class="sub">Used by {plural(onList(list.id), 'account')}. Changes apply to all of them.</p>
		{/if}

		{#if acct && v === 'b'}
			<div class="seg" role="tablist" aria-label="Mode">
				{#each [['shared', 'Shared list'], ['skip', 'Shared, skip some'], ['own', 'Own list']] as [m, label] (m)}
					<button type="button" role="tab" aria-selected={mode === m} onclick={() => setMode(m as Mode)}>{label}</button>
				{/each}
			</div>
		{/if}

		{#if view === 'pick'}
			<label class="row"
				>List
				<select class="sel wide" bind:value={draftList} onchange={() => (skip = [])}>
					{#each lists as l (l.id)}<option value={l.id}>{l.name}</option>{/each}
				</select>
			</label>
			<p class="sub">
				Mines {draftCount} of {listGames(draftList).length}. Untick to skip on this account only. New games on {listName(draftList)} are included.
			</p>
			<ul class="gl">
				{#each listGames(draftList) as g, i (g)}
					<li class:off={skip.includes(g)}>
						<label class="chk">
							<input type="checkbox" checked={!skip.includes(g)} onchange={() => (skip = flip(skip, g))} />
							<span class="n">{i + 1}</span>
							<span class="nm">{g}</span>
						</label>
						{#if skip.includes(g)}<span class="tag">skipped</span>{/if}
					</li>
				{/each}
			</ul>
		{:else if view === 'based'}
			<p class="sub">
				Mines {draftCount}: {listName(draftBase)} minus the unticked, plus extras. New games on {listName(draftBase)} are included.
			</p>
			<ul class="gl">
				{#each listGames(draftBase) as g, i (g)}
					<li class:off={minus.includes(g)}>
						<label class="chk">
							<input type="checkbox" checked={!minus.includes(g)} onchange={() => (minus = flip(minus, g))} />
							<span class="n">{i + 1}</span>
							<span class="nm">{g}</span>
						</label>
						{#if minus.includes(g)}<span class="tag">left out</span>{/if}
					</li>
				{/each}
			</ul>
			<h3 class="xh">Extras, not on {listName(draftBase)}</h3>
			{#if extra.length === 0}
				<p class="empty sm">None.</p>
			{:else}
				<ul class="gl">
					{#each extra as g, i (i)}
						<li>
							<span class="nm">{g}</span>
							<button type="button" class="mini" aria-label={`Remove ${g}`} onclick={() => (extra = extra.filter((x) => x !== g))}>
								<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M18 6 6 18M6 6l12 12" /></svg>
							</button>
						</li>
					{/each}
				</ul>
			{/if}
			{@render search()}
		{:else if view === 'shared'}
			<p class="sub">Mines the Shared list, top first. New Shared games are included.</p>
		{:else if view === 'skip'}
			<p class="sub">Mines {draftCount} of {shared.length} Shared games. New Shared games are included.</p>
			<ul class="gl">
				{#each shared as g, i (g)}
					<li class:off={skip.includes(g)}>
						<label class="chk">
							<input type="checkbox" checked={!skip.includes(g)} onchange={() => (skip = flip(skip, g))} />
							<span class="n">{i + 1}</span>
							<span class="nm">{g}</span>
						</label>
						{#if skip.includes(g)}<span class="tag">skipped</span>{/if}
					</li>
				{/each}
			</ul>
		{:else}
			{#if acct}<p class="sub">Mines only these games, top first. New Shared games are not added.</p>{/if}
			<div class="tools">
				{#if !(list && list.id === 'shared')}
					<button type="button" class="btn sm" onclick={copyShared}>Copy Shared list</button>
				{/if}
				{#if copySources.length}
					<select class="sel" bind:value={copyFrom} onchange={() => copy(copyFrom)} aria-label="Copy from">
						<option value="">Copy from…</option>
						{#each copySources as s (s.id)}<option value={s.id}>{s.label}</option>{/each}
					</select>
				{/if}
				<button type="button" class="btn sm danger" disabled={draft.length === 0} onclick={clearAll}>Clear all</button>
			</div>
			{#if origin && dirty}<p class="note">{origin} Save to apply.</p>{/if}
			{#if draft.length === 0}
				<p class="empty">No games. Add some below or copy a list.</p>
			{:else}
				<ol class="gl">
					{#each draft as g, i (g)}
						<li>
							<span class="n">{i + 1}</span>
							<span class="nm">{g}</span>
							<button type="button" class="mini" aria-label="Move up" disabled={i === 0} onclick={() => move(i, -1)}>
								<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m6 15 6-6 6 6" /></svg>
							</button>
							<button type="button" class="mini" aria-label="Move down" disabled={i === draft.length - 1} onclick={() => move(i, 1)}>
								<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
							</button>
							<button type="button" class="mini" aria-label={`Remove ${g}`} onclick={() => (draft = draft.filter((_, j) => j !== i))}>
								<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M18 6 6 18M6 6l12 12" /></svg>
							</button>
						</li>
					{/each}
				</ol>
			{/if}
			{#if missing.length}
				<p class="miss">
					On Shared, not here: {missing.join(', ')}
					<button type="button" class="lnk" onclick={() => (draft = [...draft, ...missing])}>Add {missing.length === 1 ? 'it' : 'all'}</button>
				</p>
			{/if}
			{@render search()}
		{/if}

		{#if origin && dirty && view === 'based'}<p class="note">{origin} Save to apply.</p>{/if}
		<div class="foot">
			<button type="button" class="btn" onclick={() => dlg?.close()}>Cancel</button>
			<button type="button" class="btn primary" disabled={!dirty} onclick={save}>Save ({draftCount})</button>
		</div>
	{/if}
</dialog>

{#snippet search()}
	<input
		class="inp search"
		type="search"
		bind:value={q}
		onkeydown={(e) => {
			if (e.key === 'Enter') {
				e.preventDefault();
				addTyped();
			}
		}}
		placeholder="Add a game (type a name, Enter)"
		aria-label="Add a game"
		autocomplete="off"
	/>
{/snippet}

<style>
	.app {
		display: grid;
		grid-template-columns: 280px minmax(0, 1fr);
		gap: 16px;
		align-items: start;
		max-width: 1100px;
		color: var(--text);
		font-size: 13px;
	}
	@media (max-width: 760px) {
		.app {
			grid-template-columns: 1fr;
		}
	}
	.rail,
	.main {
		border: 1px solid var(--border-soft);
		border-radius: 10px;
		background: var(--surface);
		padding: 8px;
	}
	.main {
		padding: 16px;
	}
	.rh {
		margin: 8px 8px 4px;
		font-size: 11px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.06em;
		color: var(--t3);
	}
	ul,
	ol {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	.ri {
		display: flex;
		align-items: center;
		gap: 10px;
		padding: 8px;
	}
	.ri.top {
		align-items: flex-start;
	}
	.mk {
		width: 14px;
		height: 14px;
		display: grid;
		place-items: center;
		color: var(--accent);
		flex: none;
	}
	.mk svg,
	.ico svg,
	.mini svg,
	.caret svg,
	.cell svg {
		width: 14px;
		height: 14px;
		fill: none;
		stroke: currentColor;
		stroke-width: 2;
		stroke-linecap: round;
		stroke-linejoin: round;
	}
	.who {
		flex: 1;
		min-width: 0;
		display: grid;
		justify-items: start;
	}
	.who b {
		max-width: 100%;
		font-weight: 600;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.who small {
		color: var(--t3);
		font-size: 12px;
	}
	.who small.own {
		color: var(--accent);
	}
	.who small.warn {
		color: var(--amber);
	}
	.hint {
		margin: 4px 8px 8px;
		color: var(--t3);
		font-size: 12px;
	}
	.pill {
		margin-left: 4px;
		padding: 0 6px;
		border-radius: 999px;
		background: var(--amber-soft);
		color: var(--amber);
		font-size: 11px;
	}
	.lnk {
		padding: 0;
		border: 0;
		background: none;
		color: inherit;
		font: inherit;
		text-decoration: underline;
		cursor: pointer;
	}
	.lnk.sm {
		color: var(--t2);
		font-size: 12px;
		flex: none;
	}
	.lnk.left {
		margin-top: 2px;
	}
	.lnk:hover {
		color: var(--text);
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
		transition: transform 0.15s;
	}
	.sw[aria-checked='true'] {
		background: var(--accent-strong);
		border-color: var(--accent-strong);
	}
	.sw[aria-checked='true']::after {
		transform: translateX(14px);
		background: #fff;
	}
	.sel {
		height: 28px;
		max-width: 120px;
		padding: 0 6px;
		border: 1px solid var(--border);
		border-radius: 6px;
		background: var(--surface-2);
		color: var(--text);
		font: 12px var(--font);
	}
	.sel.wide {
		flex: 1;
		max-width: none;
		height: 32px;
	}
	.new {
		margin: 2px 8px 6px;
	}
	.ph {
		display: flex;
		align-items: baseline;
		flex-wrap: wrap;
		gap: 10px;
		margin-bottom: 10px;
	}
	.ph h2 {
		margin: 0;
		font-size: 15px;
	}
	.cnt {
		color: var(--t3);
		font-size: 12px;
	}
	.add {
		position: relative;
		margin-bottom: 14px;
	}
	.find {
		display: flex;
		align-items: center;
		gap: 10px;
		height: 42px;
		padding: 0 14px;
		border: 1px solid var(--border);
		border-radius: 10px;
		background: var(--surface);
		color: var(--t3);
	}
	.find:focus-within {
		border-color: var(--accent);
		box-shadow: 0 0 0 3px var(--accent-soft);
	}
	.find .i {
		width: 16px;
		height: 16px;
		fill: none;
		stroke: currentColor;
		stroke-width: 2;
		stroke-linecap: round;
		flex: none;
	}
	.find input {
		flex: 1;
		min-width: 0;
		background: none;
		border: 0;
		outline: 0;
		color: var(--text);
		font: inherit;
	}
	.find input::placeholder {
		color: var(--t3);
	}
	.sugg {
		margin: 6px 0 0;
		padding: 4px;
		border: 1px solid var(--border);
		border-radius: 10px;
		background: var(--surface-2);
	}
	.sugg li {
		position: relative;
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 8px 10px;
		border-radius: 6px;
	}
	.sugg li:hover {
		background: var(--surface-3);
	}
	.sugg mark {
		background: none;
		color: var(--accent);
	}
	.thumb {
		width: 28px;
		height: 37px;
		border-radius: 4px;
		flex: none;
		display: grid;
		place-items: center;
		background: var(--art-bg);
		color: var(--t2);
		font: 600 12px var(--font);
	}
	.snm {
		flex: 1;
		min-width: 0;
	}
	.snm b {
		display: block;
		font-weight: 500;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.snm small {
		color: var(--t3);
		font-size: 12px;
	}
	.add-btn {
		font: inherit;
		font-size: 12.5px;
		font-weight: 500;
		padding: 4px 10px;
		border: 1px solid var(--border);
		background: var(--surface);
		color: var(--text);
		cursor: pointer;
	}
	.add-btn:hover:not(:disabled) {
		border-color: var(--accent);
		color: var(--accent);
	}
	.add-btn:disabled {
		color: var(--t2);
		background: none;
		cursor: default;
	}
	.hint2,
	.added {
		margin: 8px 2px 0;
		font-size: 12.5px;
		color: var(--t2);
	}
	.added {
		color: var(--green);
	}
	.gl {
		margin-top: 12px;
		border: 1px solid var(--border-soft);
		border-radius: 8px;
		max-height: 300px;
		overflow: auto;
	}
	.gl.big {
		margin-top: 0;
		max-height: none;
	}
	.gl li {
		display: flex;
		align-items: center;
		gap: 6px;
		min-height: 24px;
		padding: 6px 8px 6px 10px;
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
	.skipby,
	.tag {
		color: var(--t3);
		font-size: 12px;
		flex: none;
	}
	.mini {
		width: 24px;
		height: 24px;
		display: grid;
		place-items: center;
		padding: 0;
		border: 1px solid transparent;
		border-radius: 5px;
		background: none;
		color: var(--t2);
		cursor: pointer;
		flex: none;
	}
	.mini:hover:not(:disabled) {
		border-color: var(--border);
		color: var(--text);
		background: var(--surface-2);
	}
	.mini:disabled {
		opacity: 0.35;
		cursor: default;
	}
	.mx-wrap {
		overflow-x: auto;
		border: 1px solid var(--border-soft);
		border-radius: 8px;
	}
	.mx {
		width: 100%;
		border-collapse: collapse;
	}
	.mx th,
	.mx td {
		padding: 6px 8px;
		border-bottom: 1px solid var(--border-soft);
		text-align: center;
		font-weight: 400;
	}
	.mx thead th {
		vertical-align: bottom;
		background: var(--surface-2);
	}
	.mx tbody tr:hover {
		background: var(--surface-2);
	}
	.mx .gcol {
		text-align: left;
		white-space: nowrap;
	}
	.mx thead .gcol,
	.mx tfoot th {
		color: var(--t3);
		font-size: 12px;
	}
	.ah {
		display: flex;
		align-items: center;
		justify-content: center;
		gap: 6px;
		margin-bottom: 6px;
		white-space: nowrap;
	}
	.ah b {
		font-weight: 600;
	}
	.cell {
		width: 26px;
		height: 26px;
		display: inline-grid;
		place-items: center;
		padding: 0;
		border: 1px solid var(--border);
		border-radius: 6px;
		background: none;
		color: var(--t3);
		cursor: pointer;
	}
	.cell.on {
		border-color: var(--accent-strong);
		background: var(--accent-soft);
		color: var(--accent);
	}
	.tot {
		font: 12px var(--mono);
		color: var(--t2);
	}
	.split {
		display: flex;
	}
	.split > :first-child {
		border-radius: 6px 0 0 6px;
	}
	.caret {
		display: grid;
		place-items: center;
		margin-left: -1px;
		border-radius: 0 6px 6px 0;
		padding: 4px 6px;
	}
	.pop {
		position: absolute;
		z-index: 5;
		top: calc(100% + 4px);
		right: 0;
		width: 260px;
		padding: 10px;
		border: 1px solid var(--border);
		border-radius: 8px;
		background: var(--bg);
		box-shadow: 0 8px 24px rgb(0 0 0 / 0.35);
	}
	.pop fieldset {
		min-width: 0;
		margin: 0;
		padding: 0;
		border: 0;
	}
	.pop legend {
		float: left;
		width: 100%;
		margin-bottom: 6px;
		font-weight: 600;
	}
	.opt {
		clear: both;
		display: flex;
		align-items: flex-start;
		gap: 8px;
		padding: 5px 0;
		cursor: pointer;
	}
	.opt span {
		display: grid;
	}
	.opt.dim {
		color: var(--t3);
		cursor: default;
	}
	.opt small {
		color: var(--t3);
		font-size: 12px;
	}
	.dlg {
		width: min(520px, calc(100vw - 32px));
		max-height: calc(100dvh - 32px);
		padding: 20px;
		border: 1px solid var(--border);
		border-radius: 12px;
		background: var(--bg);
		color: var(--text);
		font-size: 13px;
	}
	.dlg::backdrop {
		background: rgb(0 0 0 / 0.55);
	}
	.dlg-head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		margin-bottom: 10px;
	}
	.dlg-head h2 {
		margin: 0;
		font-size: 17px;
		font-weight: 600;
	}
	.ico {
		width: 30px;
		height: 30px;
		display: grid;
		place-items: center;
		border: 0;
		border-radius: 6px;
		background: none;
		color: var(--t2);
		cursor: pointer;
	}
	.ico:hover {
		background: var(--surface-3);
		color: var(--text);
	}
	.sub {
		margin: 0 0 12px;
		color: var(--t2);
	}
	.row {
		display: flex;
		align-items: center;
		gap: 10px;
		margin-bottom: 10px;
		color: var(--t2);
	}
	.row .inp {
		flex: 1;
	}
	.xh {
		margin: 16px 0 0;
		font-size: 12px;
		font-weight: 600;
		color: var(--t2);
	}
	.seg {
		display: flex;
		gap: 2px;
		margin-bottom: 12px;
		padding: 2px;
		border: 1px solid var(--border-soft);
		border-radius: 8px;
		background: var(--surface-2);
	}
	.seg button {
		flex: 1;
		padding: 6px 8px;
		border: 0;
		border-radius: 6px;
		background: none;
		color: var(--t2);
		font: inherit;
		cursor: pointer;
	}
	.seg button[aria-selected='true'] {
		background: var(--surface-3);
		color: var(--text);
		font-weight: 600;
	}
	.tools {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 6px;
	}
	.tools .sel {
		height: 30px;
		max-width: none;
	}
	.note {
		margin: 10px 0 0;
		padding: 6px 10px;
		border-radius: 6px;
		background: var(--amber-soft);
		color: var(--amber);
	}
	.miss {
		margin: 10px 0 0;
		color: var(--t2);
	}
	.empty {
		margin: 14px 0 0;
		color: var(--t2);
	}
	.empty.sm {
		margin-top: 6px;
	}
	.search {
		width: 100%;
		margin-top: 12px;
		box-sizing: border-box;
	}
	.inp {
		height: 34px;
		padding: 0 10px;
		border: 1px solid var(--border);
		border-radius: 7px;
		background: var(--surface);
		color: var(--text);
		font: 13px var(--font);
	}
	.inp:focus {
		outline: 0;
		border-color: var(--accent);
		box-shadow: 0 0 0 3px var(--accent-soft);
	}
	.btn {
		display: inline-flex;
		align-items: center;
		font: inherit;
		font-weight: 500;
		padding: 5px 12px;
		border-radius: 7px;
		border: 1px solid var(--border);
		background: var(--surface-2);
		color: var(--text);
		white-space: nowrap;
		cursor: pointer;
	}
	.btn.sm {
		padding: 4px 10px;
		font-size: 12.5px;
	}
	.btn.ghost {
		background: none;
		border-style: dashed;
		color: var(--t2);
	}
	.btn.danger:not(:disabled) {
		color: var(--red);
	}
	.btn:hover:not(:disabled) {
		border-color: var(--t2);
	}
	.btn:disabled {
		opacity: 0.5;
		cursor: default;
	}
	.btn.primary {
		background: var(--accent-strong);
		border-color: var(--accent-strong);
		color: #fff;
	}
	.btn:focus-visible,
	.lnk:focus-visible,
	.sw:focus-visible,
	.ico:focus-visible,
	.mini:focus-visible,
	.cell:focus-visible,
	.seg button:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}
	.foot {
		display: flex;
		justify-content: flex-end;
		gap: 8px;
		margin-top: 18px;
	}
	.foot.tight {
		margin-top: 10px;
	}
</style>
