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
		padding: 0 26px 0 8px;
		border: 1px solid var(--border);
		border-radius: 6px;
		/* Same chevron as the Settings selects; the native arrow ran over the list name. */
		background: var(--surface-2)
			url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24' fill='none' stroke='%23a3acb7' stroke-width='2' stroke-linecap='round'%3E%3Cpath d='m6 9 6 6 6-6'/%3E%3C/svg%3E")
			no-repeat right 7px center / 13px;
		appearance: none;
		text-overflow: ellipsis;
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
