import { openConfirmDialog } from '#lib/components/confirm-dialog/index.ts';
import { m } from '#lib/paraglide/messages.js';
import ApisService from '#lib/services/apis-service.ts';
import type { Api } from '#lib/types/api.type.ts';
import { axiosErrorToast } from '#lib/utils/error-util.ts';
import { formatNames } from '#lib/utils/locale.util.ts';
import { toast } from 'svelte-sonner';
import { z } from 'zod/v4';

const apisService = new ApisService();

export const resourceSchema = z
	.url()
	.max(350)
	.refine((value) => !/[#\s]/.test(value), { message: m.resource_no_whitespace_or_fragment() });

// The consequence names the clients that lose access, so it is looked up before the dialog opens
export async function confirmDeleteApi(api: Api, onDeleted: () => unknown) {
	let clients: string[];
	try {
		const res = await apisService.listClients(api.id, { pagination: { page: 1, limit: 100 } });
		clients = res.data
			.filter((entry) => entry.userDelegatedAccess || entry.clientAccess)
			.map((entry) => entry.client.name);
	} catch (e) {
		axiosErrorToast(e);
		return;
	}

	let message: string;
	if (clients.length === 1) message = m.delete_api_consequence_one_client({ client: clients[0] });
	else if (clients.length > 1)
		message = m.delete_api_consequence_clients({
			clients: formatNames(clients, 3, (count) => m.count_others({ count }))
		});
	else if (api.allowCimdClients) message = m.delete_api_consequence_cimd();
	else message = m.delete_api_consequence_no_clients();

	openConfirmDialog({
		title: m.delete_name_question({ name: api.name }),
		message,
		confirm: {
			label: m.delete_api(),
			destructive: true,
			action: async () => {
				try {
					await apisService.remove(api.id);
					toast.success(m.name_deleted({ name: api.name }));
					await onDeleted();
				} catch (e) {
					axiosErrorToast(e);
				}
			}
		}
	});
}
