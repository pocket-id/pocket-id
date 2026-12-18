import { BaseTemplate } from '../components/base-template';
import CardHeader from '../components/card-header';
import { Muted } from '../components/text';
import { type SharedProps, sharedPreviewProps, sharedTemplateProps } from '../props';

export const AdminLoginCodesOffEmail = (props: SharedProps) => (
	<BaseTemplate {...props} preview={props.t('admin_login_codes_off_preview')}>
		<CardHeader title={props.t('admin_login_codes_off_title')}>
			{props.t('admin_login_codes_off_description', { appName: props.appName })}
		</CardHeader>

		<Muted>{props.t('login_codes_off_ignore')}</Muted>
	</BaseTemplate>
);

export default AdminLoginCodesOffEmail;

AdminLoginCodesOffEmail.TemplateProps = sharedTemplateProps;

AdminLoginCodesOffEmail.PreviewProps = sharedPreviewProps;
