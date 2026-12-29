<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import { clickGuard } from '#lib/utils/click-guard-util.ts';
	import { Button } from '@pocket-id/ui/button';
	import { authQuietClass } from './auth-util.ts';

	let { disabled, onclick }: { disabled: boolean; onclick: () => void } = $props();
</script>

<!-- Shown once a passkey prompt failed, because the passkey may belong to the other domain while Pocket ID moves to a new one -->
{#if $appConfigStore.previousPasskeyDomain}
	<Button {@attach clickGuard} variant="link" class={authQuietClass} {disabled} {onclick}>
		{m.auth_passkey_not_showing_up()}
	</Button>
{/if}
