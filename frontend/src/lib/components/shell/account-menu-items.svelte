<script lang="ts">
	import { page } from '$app/state';
	import { m } from '#lib/paraglide/messages.js';
	import userStore from '#lib/stores/user-store.ts';
	import type { Features } from '#lib/types/feature.type.ts';
	import { setModeInstantly } from '#lib/utils/color-mode-util.ts';
	import * as DropdownMenu from '@pocket-id/ui/dropdown-menu';
	import SunMoon from '~icons/solar/palette-round-bold';
	import Plug from '~icons/solar/plug-circle-bold';
	import IdCard from '~icons/solar/user-id-bold';
	import { userPrefersMode } from 'mode-watcher';

	let {
		inline,
		onOpenMcpServer
	}: {
		// Without room beside the menu for a submenu, such as on a phone, the appearance options sit inline
		inline: boolean;
		onOpenMcpServer: () => void;
	} = $props();

	// An MCP client signs in either as a CIMD client or with an API key, so with neither feature enabled the server can't be used
	const features = $derived(page.data.features as Features | undefined);
	const mcpServerUsable = $derived(!!(features?.cimd.enabled || features?.apiKeys.enabled));

	const appearanceLabels = { light: m.light(), dark: m.dark(), system: m.system() };
</script>

{#snippet appearanceOptions()}
	<DropdownMenu.RadioGroup
		value={userPrefersMode.current}
		onValueChange={(v) => setModeInstantly(v as 'light' | 'dark' | 'system')}
	>
		<DropdownMenu.RadioItem value="light">{m.light()}</DropdownMenu.RadioItem>
		<DropdownMenu.RadioItem value="dark">{m.dark()}</DropdownMenu.RadioItem>
		<DropdownMenu.RadioItem value="system">{m.system()}</DropdownMenu.RadioItem>
	</DropdownMenu.RadioGroup>
{/snippet}

<DropdownMenu.Group>
	<DropdownMenu.Item>
		{#snippet child({ props })}
			<a {...props} href="/settings/account">
				<IdCard />
				{m.my_account()}
			</a>
		{/snippet}
	</DropdownMenu.Item>
	{#if $userStore?.isAdmin && mcpServerUsable}
		<DropdownMenu.Item onclick={onOpenMcpServer}>
			<Plug />
			{m.mcp_server()}
		</DropdownMenu.Item>
	{/if}
	{#if !inline}
		<DropdownMenu.Sub>
			<DropdownMenu.SubTrigger>
				<SunMoon />
				<span class="flex flex-col">
					{m.appearance()}
					<span class="text-fg-muted text-xs">
						{appearanceLabels[userPrefersMode.current]}
					</span>
				</span>
			</DropdownMenu.SubTrigger>
			<DropdownMenu.SubContent class="bg-surface-raised">
				{@render appearanceOptions()}
			</DropdownMenu.SubContent>
		</DropdownMenu.Sub>
	{/if}
</DropdownMenu.Group>
{#if inline}
	<DropdownMenu.Separator />
	<DropdownMenu.Group>
		<DropdownMenu.GroupHeading>{m.appearance()}</DropdownMenu.GroupHeading>
		{@render appearanceOptions()}
	</DropdownMenu.Group>
{/if}
