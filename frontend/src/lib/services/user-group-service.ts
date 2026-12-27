import type { ListRequestOptions, Paginated } from '#lib/types/list-request.type.ts';
import type { UserGroup, UserGroupCreate, UserGroupMinimal } from '#lib/types/user-group.type.ts';
import APIService from './api-service';
import { pathSegment } from '#lib/utils/path-segment-util.ts';

// A group can have thousands of users, so its pages list them through the user service instead
const withoutUsers = { params: { includeUsers: false } };

export default class UserGroupService extends APIService {
	list = async (options?: ListRequestOptions, signal?: AbortSignal) => {
		const res = await this.api.get('/admin/user-groups', { params: options, signal });
		return res.data as Paginated<UserGroupMinimal>;
	};

	get = async (id: string) => {
		const res = await this.api.get(`/admin/user-groups/${pathSegment(id)}`, withoutUsers);
		return res.data as UserGroup;
	};

	create = async (user: UserGroupCreate) => {
		const res = await this.api.post('/admin/user-groups', user);
		return res.data as UserGroup;
	};

	update = async (id: string, user: UserGroupCreate) => {
		const res = await this.api.put(`/admin/user-groups/${pathSegment(id)}`, user, withoutUsers);
		return res.data as UserGroup;
	};

	remove = async (id: string) => {
		await this.api.delete(`/admin/user-groups/${pathSegment(id)}`);
	};

	addUsers = async (id: string, userIds: string[]) => {
		await this.api.post(`/admin/user-groups/${pathSegment(id)}/users`, { userIds });
	};

	removeUser = async (id: string, userId: string) => {
		await this.api.delete(`/admin/user-groups/${pathSegment(id)}/users/${pathSegment(userId)}`);
	};

	updateAllowedClients = async (id: string, clientIds: string[]) => {
		const res = await this.api.put(
			`/admin/user-groups/${pathSegment(id)}/allowed-clients`,
			{ clientIds },
			withoutUsers
		);
		return res.data as UserGroup;
	};
}
