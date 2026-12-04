<script lang="ts">
	type Mockup = {
		slug: string;
		created: string;
		title: string;
		desc: string;
		tags: string[];
		done?: boolean;
		cancelled?: boolean;
		chosen?: string;
	};

	const mockups: Mockup[] = [
		{
			slug: 'game-list-sync',
			created: '2026-11-30',
			title: 'Per-account game lists: copy, skip, named lists, grid',
			desc: 'GitHub #105. Five accounts sharing most games. A editor tools (Copy Shared list, Copy from, Clear all, "Save to apply", Save (n), draft count in the rail). B a "Shared, skip some" mode. C named lists. D named lists plus per-account skips. E lists based on another list, minus some, plus extras. F the D model as a games-by-accounts grid. The add-a-game search gets a list picker.',
			tags: ['games', 'accounts', 'discover'],
			done: true,
			chosen: 'Variant D (named lists plus per-account skips, list picker on the add-a-game search), now live on /games'
		},
		{
			slug: 'needs-link-dismiss',
			created: '2026-11-09',
			title: 'Needs link: dismiss a group, three ways',
			desc: 'GRUB-74. A Needs link group for a game the account will never link (Escape from Tarkov on TTik3r, 20 drops) can be hidden per account and campaign; the API is built. A a Dismiss text button after Check now that folds the group into an Undo line, B an x on the group header with an Undo toast, C a Hide button plus a Hidden list at the bottom of the panel to show groups again.',
			tags: ['inventory', 'dismiss'],
			done: true,
			chosen: 'Variant A (Dismiss button, Undo until you leave), now live on /inventory'
		},
		{
			slug: 'bell-filters',
			created: '2026-11-09',
			title: 'Bell filters, three ways to split the feed',
			desc: 'Ten "Link your account" rows for one campaign buried the one claim. V1 tabs All, Claims, Alerts with unread counts (codes under Claims). V2 multi-select chips: Claims, Links, Login, Errors, Codes. V3 the tabs of V1 plus repeated link rows for one account and campaign folded into one expandable row.',
			tags: ['bell'],
			done: true,
			chosen: 'V3 (tabs plus folded link rows), now live in the bell'
		},
		{
			slug: 'discover-upcoming',
			created: '2026-11-09',
			title: 'Upcoming campaigns on Discover, three layouts',
			desc: 'Discover now gets campaigns that have not started yet, with their drops where Twitch or Kick list them. A puts them in an Upcoming section after the live list, B behind a Live / Upcoming switch, C inside each game card tagged with the start. Each starts in the display time zone and turns live on time; the clock buttons skip ahead to show it.',
			tags: ['discover', 'upcoming'],
			done: true,
			chosen: 'Variant B (Live / Upcoming switch), now live on /discover'
		},
		{
			slug: 'inventory-all-progress',
			created: '2026-11-09',
			title: 'Inventory In progress shows every started drop, three layouts',
			desc: 'In progress lists every drop with minutes on each account, not only the one mined now (GitHub #81). A one flat list with a Mining tag on the current drop, B grouped per account with the current drop on a tinted row, C the current drop as a big row with the waiting drops compact under it.',
			tags: ['inventory', 'progress'],
			done: true,
			chosen: 'Variant B (grouped per account), now live on /inventory'
		},
		{
			slug: 'add-game-hint',
			created: '2026-11-01',
			title: 'Field hint: one line plus tagged examples, three layouts',
			desc: 'The Add a game box loses its "e.g." line and the "Campaign missing?" toggle for one hint line with a Twitch and a Kick link. Built as one hint component, also shown on Points, Proxy URL, cookies.txt and the Android login. A examples on their own line, B on the hint line, C like A but a click fills the field.',
			tags: ['games', 'hint', 'component'],
			done: true,
			chosen: 'Variant C, now live on Games, Points, Kick login, Twitch login and Proxy URL'
		},
		{
			slug: 'points-watch-timer',
			created: '2026-11-01',
			title: 'Points watch timer, four placements',
			desc: 'How long each account has been on its Points watch channel ("37m", "1h 12m"), live ticking. A on the channel rows (Home tile, watch order), B on the account (Points card and header), C Home tile plus account card, D account cards as a mini dashboard with state, timer and points total for six accounts. No new field: runner.started_at is already set when the runner enters force_watching.',
			tags: ['points', 'force watch', 'home'],
			done: true,
			chosen: 'Variant D, now live at /points'
		},
		{
			slug: 'settings-redesign',
			created: '2026-11-01',
			title: 'Settings, a colour pass and three layouts for a bigger page',
			desc: 'Settings outgrew one scroll. A colour pass of today\'s page (hue and icon per section, state chips, platform colours), then three layouts that split it into Accounts, Mining, Notifications and System: A sidebar with search, B overview hub of cards with live summaries, C one page of grouped cards with a sticky index and an unsaved-changes bar.',
			tags: ['settings', 'theme'],
			done: true,
			chosen: 'Colorful pass, now live at /settings'
		},
		{
			slug: 'account-panel',
			created: '2026-10-31',
			title: 'Account detail view in Settings > Accounts, three ways to open it',
			desc: 'Per-account options outgrew the ⋯ menu and row badges. Each account gets a detail view from its row: header, Login, Mining (on/off, own games, skip sleep, Mine now), Channel points read-only with a link to /points, and Danger (restart, remove). A right-side drawer, B centered modal with tabs, C row that expands in place.',
			tags: ['settings', 'accounts', 'GRUB-50'],
			done: true,
			chosen: 'Variant A (side drawer), now live in Settings > Accounts; points mode editable in the drawer'
		},
		{
			slug: 'points-page',
			created: '2026-10-30',
			title: 'Points page with Twitch and Kick tabs, four layouts',
			desc: 'New top-level Points page that takes over the Force watch list: global channel order, per-channel account toggles, live and who is watching. Twitch adds each account\'s points mode and cached balances. Channel-first rows with account chips, account-first cards, a channels x accounts matrix, or D, a hybrid of A and B: account wallets on top of the ranked channel rows.',
			tags: ['points', 'force watch', 'GRUB-43'],
			done: true,
			chosen: 'Variant A, now live at /points'
		},
		{
			slug: 'games-drop-priority',
			created: '2026-10-27',
			title: 'Drop priority switch on Games, three placements',
			desc: 'Where the Priority Order / Ending Soonest switch goes on Games so the game list starts near the top: rows above the list (A, B), next to the title (C), or in the rail (D, E, F). Each variant toggles Ending Soonest.',
			tags: ['games', 'ending soonest'],
			done: true,
			chosen: 'Variant F, a Priority Mode panel at the top of the rail; Cards | List beside Scan now'
		},
		{
			slug: 'home-drawer',
			created: '2026-10-27',
			title: 'Campaign drawer on Home, two click targets',
			desc: 'Opens the campaign drawer from a Home game card campaign and from an Up next row, with the clicked drop highlighted. The campaign name is the link, or a details button sits beside it so drag in Up next stays clear.',
			tags: ['home', 'GRUB-27'],
			done: true,
			chosen: 'Variant A, the campaign name is the link'
		},
		{
			slug: 'home-idle-accounts',
			created: '2026-10-27',
			title: 'Where idle accounts go on Home, four placements',
			desc: 'Idle, paused and signed-out accounts all pile under the rank 1 card today. A separate Not mining strip; each account under the best card it can mine; one quiet line under the last card, grouped by state; or the same line as chips. A Today page shows the current layout.',
			tags: ['home', 'GRUB-36'],
			done: true,
			chosen: 'Variant D, chips under the last card, with no Log in link'
		},
		{
			slug: 'inventory-upnext',
			created: '2026-10-27',
			title: 'Inventory Up next grouped by game, two ways to open a game',
			desc: "One Up next row per game in queue order, with drops added up across its campaigns. A expands the row in place; B opens a side drawer with all of that game's campaigns. Home Up next stays one row per drop.",
			tags: ['inventory', 'GRUB-29'],
			done: true,
			chosen: 'Variant A, the row expands in place'
		},
		{
			slug: 'home-force-watch',
			created: '2026-10-27',
			title: 'Force watch on Home, three placements; round 2: points on the tile',
			desc: 'Round 1: live forced channels and who is watching them, shown only when the Force watch list has a channel. A fourth KPI tile, a section above Up next, or a status next to the mining line. Round 2 (2026-11-01, /sandbox/home-force-watch/points): channel points on the Points watch tile. A makes the Twitch points total the tile value, B adds a balance to each live row, C adds a separate Points collected tile (needs a new points earned log).',
			tags: ['home', 'force watch', 'points', 'GRUB-24'],
			done: true,
			chosen: 'Round 1: Variant A, as the third KPI tile before Accounts healthy. Round 2: Variant B, live on Home'
		},
		{
			slug: 'force-watch',
			created: '2026-10-27',
			title: 'Force watch panel on Games, two add flows',
			desc: 'A Force watch panel under Lists on the Games rail. Paste a twitch.tv or kick.com link, pick the accounts that watch it when idle. Panel order decides. Adding in a dialog or inline in the panel.',
			tags: ['games', 'force watch', 'GRUB-24'],
			done: true,
			chosen: 'Variant A, add in a dialog'
		},
		{
			slug: 'campaign-detail',
			created: '2026-10-27',
			title: 'Campaign detail from Games and Rewards, three containers',
			desc: 'One view of a whole campaign: every drop, minutes, per-account claimed, progress or needs-link, clicked reward highlighted. Shown as a modal, a side drawer, or inline expand.',
			tags: ['games', 'rewards', 'GRUB-25', 'GRUB-26'],
			done: true,
			chosen: 'Variant B, side drawer on /games and /rewards'
		},
		{
			slug: 'account-games',
			created: '2026-10-26',
			title: 'Per-account game lists on Games, three layouts',
			desc: 'Where the own-list switch and editor live on Games: a section below the shared list with a modal, a left rail with a modal, or a left rail that swaps the main list.',
			tags: ['games', 'accounts'],
			done: true,
			chosen: 'Variant B, now live on /games as the Lists rail'
		},
		{
			slug: 'light-mode',
			created: '2026-10-26',
			title: 'Light mode, three darker options',
			desc: 'Light theme is too bright. Three token sets (dimmed off-white, warm paper, cool grey-blue) on a slice of the real UI, with AA contrast checks.',
			tags: ['theme', 'light mode', 'GRUB-22'],
			done: true,
			chosen: 'V1 Dimmed off-white, now the light theme in app.css'
		},
		{
			slug: 'login',
			created: '2026-10-26',
			title: 'Login and setup, three layouts',
			desc: 'Card, split pane and bare page. Each shows default, wrong password, SSO only, signing in, and first admin setup.',
			tags: ['auth', 'login', 'SSO'],
			done: true,
			chosen: 'Variant A, now live at /login'
		},
		{
			slug: 'onboarding',
			created: '2026-10-26',
			title: 'First-run onboarding, three flows',
			desc: 'Checklist on Home, guided wizard, inline empty states. Each walks add account, pick games, mining started. The live wizard has two steps: accounts (several allowed) and games.',
			tags: ['onboarding', 'first run'],
			done: true,
			chosen: 'Variant B, now live as the first-run wizard'
		}
	];
</script>

<main>
	<h1>Sandbox</h1>
	<p class="sub">Design mockups. Dev builds only.</p>
	<div class="grid">
		{#each mockups as m (m.slug)}
			<a class="card" href={`/sandbox/${m.slug}/`}>
				<div class="meta"><code>{m.slug}</code><time>{m.created}</time></div>
				<h2>{m.title}</h2>
				<p>{m.desc}</p>
				<div class="tags">
					{#each m.tags as tag, i (`${i}-${tag}`)}<span>{tag}</span>{/each}
					{#if m.done}<span class="ok">done</span>{/if}
					{#if m.cancelled}<span class="no">cancelled</span>{/if}
				</div>
				{#if m.chosen}<p class="chosen">{m.chosen}</p>{/if}
			</a>
		{/each}
	</div>
</main>

<style>
	main {
		max-width: 960px;
		margin: 0 auto;
		padding: 32px 20px;
	}
	h1 {
		margin: 0;
		font-size: 24px;
	}
	.sub {
		color: var(--t3);
		margin: 4px 0 24px;
	}
	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
		gap: 14px;
	}
	.card {
		display: block;
		padding: 16px;
		border: 1px solid var(--border-soft);
		border-radius: 10px;
		background: var(--surface);
	}
	.card:hover {
		border-color: var(--accent);
	}
	.meta {
		display: flex;
		justify-content: space-between;
		font-size: 12px;
		color: var(--t3);
	}
	code {
		font-family: var(--mono);
	}
	h2 {
		margin: 8px 0 6px;
		font-size: 16px;
	}
	p {
		margin: 0;
		color: var(--t2);
	}
	.tags {
		display: flex;
		flex-wrap: wrap;
		gap: 6px;
		margin-top: 12px;
	}
	.tags span {
		padding: 2px 8px;
		border-radius: 999px;
		background: var(--surface-2);
		color: var(--t2);
		font-size: 12px;
	}
	.tags .ok {
		background: var(--green-soft);
		color: var(--green);
	}
	.tags .no {
		background: var(--red-soft);
		color: var(--red);
	}
	.chosen {
		margin-top: 10px;
		font-size: 13px;
	}
</style>
