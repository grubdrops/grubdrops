<script lang="ts">
	import { t } from '$lib/i18n/index.svelte';
	import { getLive } from '$lib/live-context';

	/**
	 * Which list an account mines: the Shared list or a named one. onpick saves;
	 * when it fails the select goes back to the stored list.
	 */
	let {
		value,
		label,
		disabled = false,
		onpick
	}: { value: string | null; label: string; disabled?: boolean; onpick: (listId: string | null) => Promise<boolean> } = $props();

	const live = getLive();

	async function pick(el: HTMLSelectElement): Promise<void> {
		if (!(await onpick(el.value || null))) el.value = value ?? '';
	}
</script>

<select class="sel" value={value ?? ''} {disabled} aria-label={label} onchange={(e) => pick(e.currentTarget)}>
	<option value="">{t('games.shared')}</option>
	{#each live.lists as l (l.id)}<option value={l.id}>{l.name}</option>{/each}
</select>

<style>
	.sel {
		height: 28px;
		max-width: 130px;
		padding: 0 6px;
		border: 1px solid var(--border);
		border-radius: 6px;
		background: var(--surface-2);
		color: var(--text);
		font: 12px var(--font);
		flex: none;
	}
	.sel:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}
	.sel:disabled {
		opacity: 0.6;
	}
</style>
