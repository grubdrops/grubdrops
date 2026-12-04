<script lang="ts">
	import Mock from './_Mock.svelte';
	import { variants } from './_data';
</script>

<main>
	<p><a href="/sandbox/">Sandbox</a> / game-list-sync</p>
	<h1>Per-account game lists: copy, skip, named lists, grid (GitHub #105)</h1>
	<p class="sub">
		Static data, clickable. Try: switch an account to its own list, Clear all, Copy from, then add a game from the search bar and watch where it lands. Full page per
		variant: {#each variants as v, i (v.id)}{i ? ', ' : ''}<a href={`/sandbox/game-list-sync/${v.id}`}>{v.id}</a>{/each}.
	</p>
	{#each variants as v (v.id)}
		<section>
			<h2>{v.name}</h2>
			<p class="note">{v.note}</p>
			<Mock variant={v} />
		</section>
	{/each}
</main>

<style>
	main {
		padding: 24px 20px 48px;
		background: var(--bg);
		color: var(--text);
		min-height: 100vh;
	}
	a {
		text-decoration: underline;
	}
	h1 {
		margin: 4px 0;
		font-size: 22px;
	}
	.sub,
	.note {
		color: var(--t2);
		margin: 0 0 12px;
		max-width: 80ch;
	}
	section {
		margin-top: 36px;
	}
	h2 {
		margin: 0 0 2px;
		font-size: 16px;
	}
</style>
