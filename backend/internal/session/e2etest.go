//go:build e2etest

package session

// IssueToken issues the token of a session that the E2E tests store directly in the user's actor, so every test can share it
func (m *Module) IssueToken(userID string, session Session) (string, error) {
	return m.service.tokens.issue(userID, session)
}
