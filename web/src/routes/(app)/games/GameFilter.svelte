<script lang="ts">
	import type { Snippet } from 'svelte';
	import { t } from '$lib/i18n/index.svelte';

	/**
	 * Name filter above a dialog's game rows, which are its children. While it holds text, Escape
	 * clears it instead of closing the dialog, and the rows keep their height so the box stays put.
	 */
	let {
		q = $bindable(''),
		shown,
		total,
		children
	}: {
		q?: string;
		/** Rows left by the filter. */
		shown: number;
		total: number;
		children: Snippet;
	} = $props();

	const on = $derived(q.trim() !== '');
	let input = $state<HTMLInputElement>();
	let rows = $state<HTMLDivElement>();
	let held = $state(0);

	// Before the rows change, so it is the unfiltered height.
	$effect.pre(() => {
		if (!on) held = 0;
		else if (held === 0) held = rows?.offsetHeight ?? 0;
	});

	function clear(): void {
		q = '';
		input?.focus();
	}
</script>

<!-- Capture: an account drawer behind the dialog listens here too, and would close first. -->
<svelte:window
	onkeydowncapture={(e) => {
		if (e.key !== 'Escape' || q === '' || e.defaultPrevented) return;
		e.preventDefault();
		clear();
	}}
/>

<div class="filter">
	<input bind:this={input} type="search" bind:value={q} placeholder={t('games.filter_ph')} aria-label={t('games.filter_ph')} autocomplete="off" />
	<span class="cnt" role="status">{on ? t('games.filter_count', { n: shown, total }) : ''}</span>
	{#if q !== ''}
		<button type="button" aria-label={t('games.filter_clear')} title={t('games.filter_clear')} onclick={clear}>
			<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M18 6 6 18M6 6l12 12" /></svg>
		</button>
	{/if}
</div>
<div bind:this={rows} style:min-height={held ? `${held}px` : undefined}>
	{#if on && shown === 0}
		<p>{t('games.filter_none')}</p>
	{:else}
		{@render children()}
	{/if}
</div>

<style>
	.filter {
		display: flex;
		align-items: center;
		gap: 6px;
		height: 34px;
		margin: 12px 0 8px;
		padding: 0 4px 0 10px;
		box-sizing: border-box;
		border: 1px solid var(--border);
		border-radius: 7px;
		background: var(--surface);
	}
	.filter:focus-within {
		border-color: var(--accent);
		box-shadow: 0 0 0 3px var(--accent-soft);
	}
	input {
		flex: 1;
		min-width: 0;
		height: 100%;
		padding: 0;
		border: 0;
		outline: 0;
		background: none;
		color: var(--text);
		font: 13px var(--font);
	}
	/* The clear button is ours: Firefox has none. */
	input::-webkit-search-cancel-button {
		display: none;
	}
	.cnt {
		color: var(--t3);
		font-size: 12px;
		white-space: nowrap;
	}
	button {
		width: 24px;
		height: 24px;
		display: grid;
		place-items: center;
		padding: 0;
		border: 0;
		border-radius: 5px;
		background: none;
		color: var(--t2);
		cursor: pointer;
		flex: none;
	}
	button:hover {
		background: var(--surface-2);
		color: var(--text);
	}
	button:focus-visible {
		outline: 2px solid var(--accent);
	}
	svg {
		width: 14px;
		height: 14px;
		fill: none;
		stroke: currentColor;
		stroke-width: 2;
		stroke-linecap: round;
	}
	p {
		margin: 0;
		padding: 6px 0;
		color: var(--t2);
		font-size: 13px;
	}
</style>
