//go:build unit

package email

import (
	"bufio"
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestNewLoadsEveryEmailTemplate(t *testing.T) {
	module, err := New(nil)
	require.NoError(t, err)
	require.Len(t, module.textTemplates, len(templatePaths))
	require.Len(t, module.htmlTemplates, len(templatePaths))

	for _, templatePath := range templatePaths {
		assert.NotNil(t, module.textTemplates[templatePath])
		assert.NotNil(t, module.htmlTemplates[templatePath])
	}
}

func TestModuleSendsEveryEmailType(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	userEmail := "recipient@example.test"
	user := model.User{
		Base:      model.Base{ID: "email-recipient"},
		Username:  "email-recipient",
		Email:     &userEmail,
		FirstName: "Test",
		LastName:  "User",
	}
	require.NoError(t, db.Create(&user).Error)

	module, err := New(db)
	require.NoError(t, err)

	eventTime := time.Date(2030, time.January, 2, 15, 4, 5, 0, time.UTC)
	tests := []struct {
		name          string
		subject       string
		recipientName string
		bodyContains  []string
		send          func(ctx context.Context, config *appconfig.AppConfigModel) error
	}{
		{
			name:          "test email",
			subject:       "Test email",
			recipientName: "Test User",
			bodyContains:  []string{"Test email", "Your email setup is working correctly!"},
			send: func(ctx context.Context, config *appconfig.AppConfigModel) error {
				return module.SendTestEmail(ctx, config, user.ID)
			},
		},
		{
			name:          "email verification",
			subject:       "Verify your Pocket ID Test email address",
			recipientName: "Test User",
			bodyContains:  []string{"Verify your email address", "Hello Test User", "The link expires in 1 day", "https://id.example.test/verify-token"},
			send: func(ctx context.Context, config *appconfig.AppConfigModel) error {
				return module.SendEmailVerification(ctx, config, user.FullName(), userEmail, nil, "https://id.example.test/verify-token", 24*time.Hour)
			},
		},
		{
			name:          "one-time access",
			subject:       "Your Pocket ID Test login code",
			recipientName: "Test User",
			bodyContains:  []string{"Your login code", "123456", "https://id.example.test/lc/123456", "15 minutes"},
			send: func(ctx context.Context, config *appconfig.AppConfigModel) error {
				return module.SendOneTimeAccessEmail(ctx, config, user.FullName(), userEmail, nil, "123456", "https://id.example.test/lc", "https://id.example.test/lc/123456", 15*time.Minute)
			},
		},
		{
			name:         "signup invitation",
			subject:      "You're invited to Pocket ID Test",
			bodyContains: []string{"You're invited", "https://id.example.test/st/abcdefgh12345678", "1 day"},
			send: func(ctx context.Context, config *appconfig.AppConfigModel) error {
				return module.SendSignupInvitation(ctx, config, userEmail, "https://id.example.test/st/abcdefgh12345678", 24*time.Hour)
			},
		},
		{
			name:          "new login",
			subject:       "New sign-in to your Pocket ID Test account",
			recipientName: "Test User",
			bodyContains:  []string{"New sign-in detected", "Zurich, Switzerland", "192.0.2.10", "Firefox on Linux", "Sign-in method", "One-time code", "January 2, 2030 at 3:04 pm UTC"},
			send: func(ctx context.Context, config *appconfig.AppConfigModel) error {
				return module.SendNewLogin(ctx, config, user.FullName(), userEmail, nil, "192.0.2.10", "Switzerland", "Zurich", "Firefox on Linux", "sign_in_method_one_time_code", eventTime)
			},
		},
		{
			name:          "API key expiration",
			subject:       "Your API key Automation expires soon",
			recipientName: "Test User",
			bodyContains:  []string{"API key expiring soon", "Hello Test", "Automation", "January 2, 2030 at 3:04 pm UTC"},
			send: func(ctx context.Context, config *appconfig.AppConfigModel) error {
				return module.SendAPIKeyExpiringSoon(ctx, config, user.FullName(), userEmail, nil, user.FirstName, "Automation", eventTime)
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Use the real SMTP transport so the test covers module mapping, rendering, MIME generation, and delivery together
			server := newSMTPTestServer(t)
			config := newSMTPTestConfig(t, server.address())

			require.NoError(t, test.send(t.Context(), config))

			session, sessionErr := server.wait()
			require.NoError(t, sessionErr)
			assert.Equal(t, "<sender@example.test>", session.mailFrom)
			assert.Equal(t, "<recipient@example.test>", session.rcptTo)

			message, err := mail.ReadMessage(strings.NewReader(session.message))
			require.NoError(t, err)
			from, err := mail.ParseAddress(message.Header.Get("From"))
			require.NoError(t, err)
			assert.Equal(t, "Pocket ID Test", from.Name)
			assert.Equal(t, "sender@example.test", from.Address)
			to, err := mail.ParseAddress(message.Header.Get("To"))
			require.NoError(t, err)
			assert.Equal(t, test.recipientName, to.Name)
			assert.Equal(t, "recipient@example.test", to.Address)
			assert.Equal(t, test.subject, message.Header.Get("Subject"))

			assert.Contains(t, session.message, "Content-Type: multipart/alternative; boundary=")
			assert.Contains(t, session.message, "Content-Type: text/plain; charset=UTF-8")
			assert.Contains(t, session.message, "Content-Type: text/html; charset=UTF-8")
			body := decodedBody(t, message)
			for _, expected := range test.bodyContains {
				assert.Contains(t, body, expected)
			}
		})
	}
}

func TestModuleSendsInRecipientLanguage(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	userEmail := "recipient@example.test"
	user := model.User{Base: model.Base{ID: "email-recipient"}, Username: "email-recipient", Email: &userEmail, Locale: new("de")}
	require.NoError(t, db.Create(&user).Error)

	module, err := New(db)
	require.NoError(t, err)
	module.localizers, err = loadLocalizers(testCatalogs, ".")
	require.NoError(t, err)

	server := newSMTPTestServer(t)
	require.NoError(t, module.SendTestEmail(t.Context(), newSMTPTestConfig(t, server.address()), user.ID))

	session, err := server.wait()
	require.NoError(t, err)
	message, err := mail.ReadMessage(strings.NewReader(session.message))
	require.NoError(t, err)
	assert.Equal(t, "Test-E-Mail", message.Header.Get("Subject"))
	body := decodedBody(t, message)
	assert.Contains(t, body, `lang="de"`)
	assert.Contains(t, body, "Your email setup is working correctly!")

	// An invitee has no account, so the invitation takes the language of the user whose request sends it
	server = newSMTPTestServer(t)
	ctx := authz.ContextWithPrincipal(t.Context(), &authz.Principal{UserID: user.ID})
	require.NoError(t, module.SendSignupInvitation(ctx, newSMTPTestConfig(t, server.address()), "invitee@example.test", "https://id.example.test/st/abc", time.Hour))

	session, err = server.wait()
	require.NoError(t, err)
	message, err = mail.ReadMessage(strings.NewReader(session.message))
	require.NoError(t, err)
	assert.Contains(t, decodedBody(t, message), `lang="de"`)
}

func TestModuleSendsToNamesWithLineBreaks(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	user := model.User{Username: "recipient", Email: new("recipient@example.test"), FirstName: "Test\nUser"}
	require.NoError(t, db.Create(&user).Error)
	module, err := New(db)
	require.NoError(t, err)

	server := newSMTPTestServer(t)
	config := newSMTPTestConfig(t, server.address())
	config.AppName = "Pocket\r\nID"
	require.NoError(t, module.SendTestEmail(t.Context(), config, user.ID))

	session, err := server.wait()
	require.NoError(t, err)
	message, err := mail.ReadMessage(strings.NewReader(session.message))
	require.NoError(t, err)
	to, err := mail.ParseAddress(message.Header.Get("To"))
	require.NoError(t, err)
	assert.Equal(t, "Test User", to.Name)
	from, err := mail.ParseAddress(message.Header.Get("From"))
	require.NoError(t, err)
	assert.Equal(t, "Pocket ID", from.Name)
}

// decodedBody joins the decoded text and HTML parts, so assertions don't depend on where quoted-printable breaks lines
func decodedBody(t *testing.T, message *mail.Message) string {
	t.Helper()
	_, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	require.NoError(t, err)

	var body strings.Builder
	reader := multipart.NewReader(message.Body, params["boundary"])
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			return body.String()
		}
		require.NoError(t, err)
		_, err = io.Copy(&body, part)
		require.NoError(t, err)
	}
}

func TestSendTestEmailRequiresUserEmail(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	user := model.User{
		Base:     model.Base{ID: "user-without-email"},
		Username: "user-without-email",
	}
	require.NoError(t, db.Create(&user).Error)

	module, err := New(db)
	require.NoError(t, err)

	err = module.SendTestEmail(t.Context(), &appconfig.AppConfigModel{}, user.ID)
	require.True(t, apperror.IsCode(err, apperror.CodeUserEmailNotSet))
}

func TestSendTestEmailRejectsMissingUser(t *testing.T) {
	module, err := New(testutils.NewDatabaseForTest(t))
	require.NoError(t, err)

	err = module.SendTestEmail(t.Context(), &appconfig.AppConfigModel{}, "missing-user")

	require.True(t, apperror.IsCode(err, apperror.CodeUserNotFound))
}

func TestSMTPConnStringPreservesConfiguration(t *testing.T) {
	config := &appconfig.AppConfigModel{
		AppName:            "Pocket ID Test",
		SmtpHost:           "smtp.example.test",
		SmtpPort:           "2525",
		SmtpFrom:           "sender@example.test",
		SmtpUser:           "mailer",
		SmtpPassword:       "secret",
		SmtpTls:            "starttls",
		SmtpSkipCertVerify: "true",
	}

	connectionString, err := smtpConnString(config)
	require.NoError(t, err)

	smtpURL, err := url.Parse(connectionString)
	require.NoError(t, err)
	assert.Equal(t, "smtp", smtpURL.Scheme)
	assert.Equal(t, "smtp.example.test:2525", smtpURL.Host)
	assert.Equal(t, "mailer", smtpURL.User.Username())
	password, hasPassword := smtpURL.User.Password()
	assert.True(t, hasPassword)
	assert.Equal(t, "secret", password)
	assert.Equal(t, "sender@example.test", smtpURL.Query().Get("fromAddress"))
	assert.Equal(t, "Pocket ID Test", smtpURL.Query().Get("fromName"))
	assert.Equal(t, "starttls", smtpURL.Query().Get("tls"))
	assert.Equal(t, "true", smtpURL.Query().Get("insecureSkipVerify"))
}

func TestSMTPConnStringRequiresHostAndDefaultsTLS(t *testing.T) {
	_, err := smtpConnString(&appconfig.AppConfigModel{})
	require.ErrorContains(t, err, "SMTP host is not configured")

	connectionString, err := smtpConnString(&appconfig.AppConfigModel{SmtpHost: "smtp.example.test"})
	require.NoError(t, err)

	smtpURL, err := url.Parse(connectionString)
	require.NoError(t, err)
	assert.Equal(t, "none", smtpURL.Query().Get("tls"))
	assert.Empty(t, smtpURL.Query().Get("insecureSkipVerify"))
}

func TestMalformedSMTPHostDoesNotLeakPassword(t *testing.T) {
	_, err := (&Module{}).getEmailer(t.Context(), &appconfig.AppConfigModel{
		SmtpHost:     "127.0.0.1:2525",
		SmtpPort:     "2525",
		SmtpUser:     "mailer",
		SmtpPassword: "secret-password",
	})
	require.Error(t, err)
	require.NotContains(t, err.Error(), "secret-password")
}

type smtpTestSession struct {
	mailFrom string
	rcptTo   string
	message  string
}

type smtpTestServer struct {
	listener  net.Listener
	sessionCh chan smtpTestSession
	errorCh   chan error
}

func newSMTPTestServer(t *testing.T) *smtpTestServer {
	t.Helper()

	// Bind an ephemeral loopback port so each delivery test gets an isolated SMTP endpoint
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	server := &smtpTestServer{
		listener:  listener,
		sessionCh: make(chan smtpTestSession, 1),
		errorCh:   make(chan error, 1),
	}
	go server.serve()

	t.Cleanup(func() {
		_ = listener.Close()
	})

	return server
}

func newSMTPTestConfig(t *testing.T, address string) *appconfig.AppConfigModel {
	t.Helper()

	host, port, err := net.SplitHostPort(address)
	require.NoError(t, err)

	return &appconfig.AppConfigModel{
		AppName:     "Pocket ID Test",
		SmtpEnabled: "true",
		SmtpHost:    appconfig.AppConfigValue(host),
		SmtpPort:    appconfig.AppConfigValue(port),
		SmtpFrom:    "sender@example.test",
		SmtpTls:     "none",
	}
}

func (s *smtpTestServer) address() string {
	return s.listener.Addr().String()
}

func (s *smtpTestServer) wait() (smtpTestSession, error) {
	select {
	case session := <-s.sessionCh:
		return session, nil
	case err := <-s.errorCh:
		return smtpTestSession{}, err
	case <-time.After(5 * time.Second):
		return smtpTestSession{}, context.DeadlineExceeded
	}
}

func (s *smtpTestServer) serve() {
	conn, err := s.listener.Accept()
	if err != nil {
		s.errorCh <- err
		return
	}

	session, err := handleSMTPConnection(conn)
	if err != nil {
		s.errorCh <- err
		return
	}

	s.sessionCh <- session
}

func handleSMTPConnection(conn net.Conn) (smtpTestSession, error) {
	defer func() {
		_ = conn.Close()
	}()

	reader := bufio.NewReader(conn)
	writer := bufio.NewWriter(conn)
	session := smtpTestSession{}

	err := writeSMTPResponse(writer, "220 localhost ESMTP test")
	if err != nil {
		return smtpTestSession{}, err
	}

	for {
		line, readErr := reader.ReadString('\n')
		if readErr != nil {
			return smtpTestSession{}, readErr
		}
		line = strings.TrimRight(line, "\r\n")

		switch {
		case strings.HasPrefix(line, "EHLO "):
			err = writeSMTPResponse(writer, "250-localhost ESMTP test", "250 OK")
		case strings.HasPrefix(line, "HELO "):
			err = writeSMTPResponse(writer, "250 localhost")
		case strings.HasPrefix(line, "MAIL FROM:"):
			session.mailFrom = strings.TrimPrefix(line, "MAIL FROM:")
			err = writeSMTPResponse(writer, "250 2.1.0 Ok")
		case strings.HasPrefix(line, "RCPT TO:"):
			session.rcptTo = strings.TrimPrefix(line, "RCPT TO:")
			err = writeSMTPResponse(writer, "250 2.1.5 Ok")
		case line == "DATA":
			err = writeSMTPResponse(writer, "354 End data with <CR><LF>.<CR><LF>")
			if err != nil {
				return smtpTestSession{}, err
			}
			session.message, err = readSMTPData(reader)
			if err == nil {
				err = writeSMTPResponse(writer, "250 2.0.0 Ok: queued")
			}
		case line == "QUIT":
			err = writeSMTPResponse(writer, "221 2.0.0 Bye")
			return session, err
		default:
			err = writeSMTPResponse(writer, "250 2.0.0 Ok")
		}

		if err != nil {
			return smtpTestSession{}, err
		}
	}
}

func writeSMTPResponse(writer *bufio.Writer, lines ...string) error {
	for _, line := range lines {
		_, err := writer.WriteString(line + "\r\n")
		if err != nil {
			return err
		}
	}

	return writer.Flush()
}

func readSMTPData(reader *bufio.Reader) (string, error) {
	var message strings.Builder
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return "", err
		}
		if line == ".\r\n" {
			return message.String(), nil
		}
		if strings.HasPrefix(line, "..") {
			line = line[1:]
		}
		_, err = io.WriteString(&message, line)
		if err != nil {
			return "", err
		}
	}
}

func TestNewLoginRendersSignInMethodInBothTemplates(t *testing.T) {
	module, err := New(nil)
	require.NoError(t, err)
	text, html, err := renderBody(module, newLoginTemplate, &templateData[newLoginTemplateData]{
		localizer: module.localizers[baseLocale],
		AppName:   "Pocket ID", AppURL: "https://id.example.test", LogoURL: "https://id.example.test/logo.png",
		Data: &newLoginTemplateData{IPAddress: "192.0.2.1", Device: "Firefox on Linux", Method: "sign_in_method_one_time_code", DateTime: time.Now()},
	})
	require.NoError(t, err)
	for _, body := range []string{text, html} {
		assert.Contains(t, body, "Sign-in method")
		assert.Contains(t, body, "One-time code")
	}
}
