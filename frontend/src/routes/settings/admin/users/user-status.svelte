<script lang="ts">
	import { Badge } from '@pocket-id/ui/badge';
	import { m } from '#lib/paraglide/messages.js';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import type { User } from '#lib/types/user.type.ts';
	import type { Snippet } from 'svelte';

	// Children render when the user has no status worth a badge
	let { user, children }: { user: Pick<User, 'disabled' | 'emailVerified'>; children?: Snippet } =
		$props();
</script>

{#if user.disabled}
	<Badge variant="destructive">{m.user_disabled()}</Badge>
{:else if !user.emailVerified && $appConfigStore.emailVerification !== 'disabled'}
	<Badge variant="warning">{m.unverified()}</Badge>
{:else}
	{@render children?.()}
{/if}
