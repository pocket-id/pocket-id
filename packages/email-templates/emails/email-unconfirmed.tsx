import { BaseTemplate } from '../components/base-template';
import { Button } from '../components/button';
import CardHeader from '../components/card-header';
import { Muted, MutedLink } from '../components/text';
import { type SharedProps, sharedPreviewProps, sharedTemplateProps } from '../props';

interface EmailUnconfirmedData {
	username: string;
	releaseLink: string;
	expiration: string;
}

interface EmailUnconfirmedProps extends SharedProps {
	data: EmailUnconfirmedData;
}

export const EmailUnconfirmedEmail = ({ data, ...props }: EmailUnconfirmedProps) => (
	<BaseTemplate {...props} preview={props.t('email_unconfirmed_preview')}>
		<CardHeader title={props.t('email_unconfirmed_title')}>
			{props.t('email_unconfirmed_description', {
				appName: props.appName,
				username: data.username
			})}
		</CardHeader>

		<Button href={`${props.appURL}/settings/account#preferences`}>
			{props.t('email_unconfirmed_button')}
		</Button>

		<Muted>
			{props.t('email_unconfirmed_release', { expiration: data.expiration }, 0)}
			<MutedLink href={data.releaseLink}>
				{props.t('email_unconfirmed_release', { expiration: data.expiration }, 1)}
			</MutedLink>
			{props.t('email_unconfirmed_release', { expiration: data.expiration }, 2)}
		</Muted>
	</BaseTemplate>
);

export default EmailUnconfirmedEmail;

EmailUnconfirmedEmail.TemplateProps = {
	...sharedTemplateProps,
	data: {
		username: '{{.Data.Username}}',
		releaseLink: '{{.Data.ReleaseLink}}',
		expiration: '{{.Duration .Data.Expiration}}'
	}
};

EmailUnconfirmedEmail.PreviewProps = {
	...sharedPreviewProps,
	data: {
		username: 'tim',
		releaseLink: 'https://id.example.com/release-email?token=abcdefg12345',
		expiration: '1 day'
	}
};
