import { BaseTemplate } from '../components/base-template';
import { Button } from '../components/button';
import CardHeader from '../components/card-header';
import { Muted } from '../components/text';
import { type SharedProps, sharedPreviewProps, sharedTemplateProps } from '../props';

export const LoginCodesOffEmail = (props: SharedProps) => (
	<BaseTemplate {...props} preview={props.t('login_codes_off_preview')}>
		<CardHeader title={props.t('login_codes_off_title')}>
			{props.t('login_codes_off_description', { appName: props.appName })}
		</CardHeader>

		<Button href={`${props.appURL}/settings/account#preferences`}>
			{props.t('login_codes_off_button')}
		</Button>

		<Muted>{props.t('login_codes_off_ignore')}</Muted>
	</BaseTemplate>
);

export default LoginCodesOffEmail;

LoginCodesOffEmail.TemplateProps = sharedTemplateProps;

LoginCodesOffEmail.PreviewProps = sharedPreviewProps;
