<script lang="ts">
	import { tick } from 'svelte';
	import type { ListGame } from '$lib/api/types';
	import { listOptions, SHARED_ID } from '$lib/add-to-lists';
	import { t, tn } from '$lib/i18n/index.svelte';
	import { getLive } from '$lib/live-context';

	/**
	 * The add control for a game: a button that adds it to one list, and, when named lists exist, a caret
	 * that opens a picker for any mix of lists. onadd does the adding and resolves true when it took,
	 * which closes the picker.
	 */
	let {
		game,
		onShared,
		label,
		disabled = false,
		main = SHARED_ID,
		onadd
	}: {
		game: ListGame;
		/** The game is on the Shared list already. */
		onShared: boolean;
		/** The Add button's text; null leaves only the caret. */
		label: string | null;
		disabled?: boolean;
		/** The list the button adds to. */
		main?: string;
		onadd: (ids: string[]) => Promise<boolean>;
	} = $props();

	const live = getLive();
	let open = $state(false);
	let picked = $state<string[]>([]);
	let caret = $state<HTMLButtonElement>();
	let pop = $state<HTMLDivElement>();
	// Nudge that keeps the picker inside the viewport on a narrow screen.
	let shift = $state(0);
	const opts = $derived(listOptions(live.lists, live.accounts, game, onShared));
	const onMain = $derived(opts.some((o) => o.id === main && o.already));

	async function toggle(): Promise<void> {
		open = !open;
		if (!open) return;
		picked = onMain ? [] : [main];
		shift = 0;
		await tick();
		if (pop) {
			const r = pop.getBoundingClientRect();
			shift = Math.max(8 - r.left, 0) || Math.min(innerWidth - 8 - r.right, 0);
		}
		pop?.querySelector<HTMLInputElement>('input:not(:disabled)')?.focus();
	}

	function close(): void {
		open = false;
		caret?.focus();
	}

	async function submit(): Promise<void> {
		if (await onadd(picked)) open = false;
	}
</script>

{#if label !== null || live.lists.length > 0}
	<span class="wrap">
		<span class="split">
			{#if label !== null}
				<button type="button" class="add-btn" disabled={disabled || onMain} onclick={() => onadd([main])}>{label}</button>
			{/if}
			{#if live.lists.length > 0}
				<button
					type="button"
					class="add-btn caret"
					bind:this={caret}
					aria-label={t('games.pick_for', { game: game.name })}
					title={t('games.pick_for', { game: game.name })}
					aria-expanded={open}
					{disabled}
					onclick={toggle}
				>
					<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
				</button>
			{/if}
		</span>
		{#if open}
			<!-- svelte-ignore a11y_no_static_element_interactions -->
			<div class="pop" bind:this={pop} style:translate={shift ? `${shift}px` : undefined} onkeydown={(e) => e.key === 'Escape' && (e.stopPropagation(), close())}>
				<fieldset>
					<legend>{t('games.add_to_legend', { game: game.name })}</legend>
					{#each opts as o (o.id)}
						<label class="opt" class:dim={o.already}>
							<input type="checkbox" value={o.id} bind:group={picked} disabled={o.already} />
							<span>{o.name ?? t('games.shared')}<small>{o.already ? t('games.already_on') : tn('games.count_accounts', o.accounts)}</small></span>
						</label>
					{/each}
					<div class="pfoot">
						<button type="button" class="add-btn" onclick={close}>{t('games.cancel')}</button>
						<button type="button" class="add-btn primary" disabled={picked.length === 0 || disabled} onclick={submit}
							>{t('games.add_to_n', { n: picked.length })}</button
						>
					</div>
				</fieldset>
			</div>
		{/if}
	</span>
{/if}

<style>
	.wrap {
		position: relative;
		display: inline-flex;
		flex: none;
	}
	.split {
		display: flex;
	}
	/* A page can match the buttons to the ones beside them. */
	.split .add-btn {
		min-height: var(--add-height, auto);
	}
	.add-btn {
		font-size: 12.5px;
		font-weight: 500;
		padding: 4px 10px;
		border-radius: 6px;
		border: 1px solid var(--border);
		background: var(--surface);
		color: var(--text);
		cursor: pointer;
		white-space: nowrap;
	}
	.add-btn:hover:not(:disabled) {
		border-color: var(--accent);
		color: var(--accent);
	}
	.add-btn:active:not(:disabled) {
		background: var(--surface-3);
	}
	.add-btn:disabled {
		color: var(--t2);
		background: none;
		border-color: transparent;
		cursor: default;
	}
	.split > .add-btn:not(:only-child):first-child {
		border-radius: 6px 0 0 6px;
	}
	.caret {
		display: grid;
		place-items: center;
		margin-left: -1px;
		padding: 4px 6px;
		border-radius: 0 6px 6px 0;
	}
	.i {
		width: 14px;
		height: 14px;
		fill: none;
		stroke: currentColor;
		stroke-width: 1.8;
		stroke-linecap: round;
		stroke-linejoin: round;
	}
	.caret:disabled {
		border-color: var(--border);
	}
	.add-btn:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}
	.add-btn.primary:not(:disabled) {
		background: var(--accent-strong);
		border-color: var(--accent-strong);
		color: #fff;
	}
	.pop {
		position: absolute;
		z-index: 5;
		top: calc(100% + 4px);
		right: 0;
		width: 260px;
		max-width: calc(100vw - 32px);
		box-sizing: border-box;
		padding: 10px;
		border: 1px solid var(--border);
		border-radius: 8px;
		background: var(--bg);
		box-shadow: 0 8px 24px rgb(0 0 0 / 0.35);
		font-size: 13px;
		text-align: left;
		white-space: normal;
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
		overflow-wrap: anywhere;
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
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.opt small {
		color: var(--t3);
		font-size: 12px;
	}
	.opt.dim {
		color: var(--t3);
		cursor: default;
	}
	.pfoot {
		display: flex;
		justify-content: flex-end;
		gap: 8px;
		margin-top: 10px;
	}
</style>
