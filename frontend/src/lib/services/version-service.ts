import APIService from './api-service';

export default class VersionService extends APIService {
	getNewestVersion = async () => {
		const response = await this.api
			.get('/version/latest', { timeout: 2000 })
			.then((res) => res.data);
		return response.latestVersion;
	};

	getCurrentVersion = async () => {
		const response = await this.api.get('/version/current').then((res) => res.data);
		return response.currentVersion as string;
	};
}
