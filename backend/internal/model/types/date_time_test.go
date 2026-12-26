package datatype

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDateTimeRejectsTimesThatCannotBeMarshalledBack(t *testing.T) {
	for _, value := range []string{`"0000-01-01T00:00:00+23:59"`, `"9999-12-31T23:59:59-01:00"`} {
		var date DateTime
		require.Error(t, json.Unmarshal([]byte(value), &date), value)
	}
}
