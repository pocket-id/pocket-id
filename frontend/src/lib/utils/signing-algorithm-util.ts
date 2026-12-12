import { m } from '#lib/paraglide/messages.js';

// The algorithms a client or API can choose, where an empty one follows the default key
export function signingAlgorithmOptions(defaultAlgorithm: string) {
	return [
		{
			value: '',
			label: m.default_signing_algorithm({ alg: defaultAlgorithm }),
			description: m.signing_algorithm_default_description()
		},
		{ value: 'RS256', label: 'RS256', description: m.signing_algorithm_rs256_description() },
		{ value: 'PS256', label: 'PS256', description: m.signing_algorithm_ps256_description() },
		{ value: 'ES256', label: 'ES256', description: m.signing_algorithm_es256_description() },
		{ value: 'ES384', label: 'ES384', description: m.signing_algorithm_es384_description() },
		{
			value: 'ML-DSA-65',
			label: 'ML-DSA-65',
			description: m.signing_algorithm_ml_dsa_65_description()
		},
		{
			value: 'ML-DSA-87',
			label: 'ML-DSA-87',
			description: m.signing_algorithm_ml_dsa_87_description()
		}
	];
}
