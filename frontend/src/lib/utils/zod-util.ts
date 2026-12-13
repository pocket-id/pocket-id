import { m } from '#lib/paraglide/messages.js';
import { z } from 'zod/v4';

export const emptyToUndefined = <T>(validation: z.ZodType<T>) =>
	z.preprocess((v) => (v === '' ? undefined : v), validation.optional());

// Zod's default pattern only allows letter-only top-level domains, which rejects punycode and internationalized addresses like me@xn--9kq.xn--q9jyb4c
// The backend validates the address too, so this only catches obvious typos
export const emailSchema = (error?: string) =>
	z
		.string()
		.trim()
		.pipe(z.email({ pattern: z.regexes.unicodeEmail, error }));

export const optionalUrl = z
	.url()
	.optional()
	.or(z.literal('').transform(() => undefined));

export const callbackUrlSchema = z
	.string()
	.nonempty()
	.refine(
		(val) => {
			if (/^(javascript|data):/i.test(val)) {
				return false;
			}
			if (val.includes('*')) {
				return true;
			}
			try {
				new URL(val);
				return true;
			} catch {
				return false;
			}
		},
		{
			message: m.invalid_redirect_url()
		}
	);

export const usernameSchema = z
	.string()
	.min(1)
	.max(30)
	.regex(/^[a-zA-Z0-9]/, m.username_must_start_with())
	.regex(/[a-zA-Z0-9]$/, m.username_must_end_with())
	.regex(/^[a-zA-Z0-9_.@-]+$/, m.username_allowed_characters());
