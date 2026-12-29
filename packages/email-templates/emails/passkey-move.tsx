import { BaseTemplate } from '../components/base-template';
import { Button } from '../components/button';
import CardHeader from '../components/card-header';
import { Muted } from '../components/text';
import { type SharedProps, sharedPreviewProps, sharedTemplateProps } from '../props';

interface PasskeyMoveData {
	previousDomain: string;
	domain: string;
}

interface PasskeyMoveEmailProps extends SharedProps {
	data: PasskeyMoveData;
}

export const PasskeyMoveEmail = ({ data, ...props }: PasskeyMoveEmailProps) => (
	<BaseTemplate {...props} preview={props.t('passkey_move_preview', { appName: props.appName })}>
		<CardHeader title={props.t('passkey_move_title')}>
			{props.t('passkey_move_description', {
				appName: props.appName,
				previousDomain: data.previousDomain,
				domain: data.domain
			})}
		</CardHeader>

		<Button href={`${props.appURL}/settings/account#passkeys`}>
			{props.t('passkey_move_button')}
		</Button>

		<Muted>{props.t('passkey_move_check', { previousDomain: data.previousDomain })}</Muted>
	</BaseTemplate>
);

export default PasskeyMoveEmail;

PasskeyMoveEmail.TemplateProps = {
	...sharedTemplateProps,
	data: {
		previousDomain: '{{.Data.PreviousDomain}}',
		domain: '{{.Data.Domain}}'
	}
};

PasskeyMoveEmail.PreviewProps = {
	...sharedPreviewProps,
	data: {
		previousDomain: 'old.example.com',
		domain: 'id.example.com'
	}
};
