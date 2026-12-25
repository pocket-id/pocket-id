package cmds

import (
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/common"
)

func TestAskForConfirmationHidesDatabasePassword(t *testing.T) {
	originalConfig, originalStdin, originalStdout := common.EnvConfig, os.Stdin, os.Stdout
	t.Cleanup(func() {
		common.EnvConfig, os.Stdin, os.Stdout = originalConfig, originalStdin, originalStdout
	})
	common.EnvConfig.DbProvider = common.DbProviderPostgres

	for _, connectionString := range []string{
		"postgres://pocketid:hunter2@db.example.com:5433/pocketid",
		"postgres://db.example.com:5433/pocketid?user=pocketid&password=hunter2",
	} {
		common.EnvConfig.DbConnectionString = connectionString

		// Decline the prompt and collect what was printed
		stdin, answer, err := os.Pipe()
		require.NoError(t, err)
		_, err = answer.WriteString("n\n")
		require.NoError(t, err)
		output, stdout, err := os.Pipe()
		require.NoError(t, err)
		os.Stdin, os.Stdout = stdin, stdout

		ok, err := askForConfirmation()
		require.NoError(t, err)
		assert.False(t, ok)

		require.NoError(t, stdout.Close())
		printed, err := io.ReadAll(output)
		require.NoError(t, err)
		assert.Contains(t, string(printed), "db.example.com:5433/pocketid\n")
		assert.NotContains(t, string(printed), "hunter2")
	}
}
