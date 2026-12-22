package httpserver

import (
	"context"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin/binding"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
)

func TestClassifyUnmappedPersistenceErrorAsInternal(t *testing.T) {
	classified := ClassifyError(gorm.ErrRecordNotFound)

	require.Equal(t, apperror.CodeInternal, classified.Code)
	require.Equal(t, http.StatusInternalServerError, classified.Status)
}

func TestClassifyValidationErrorCapsReportedViolations(t *testing.T) {
	var input struct {
		Names []string `binding:"dive,required"`
	}
	input.Names = make([]string, 1000)

	classified := ClassifyError(binding.Validator.ValidateStruct(&input))
	require.Len(t, classified.Fields, maxReportedViolations)
}

func TestClassifyDeadlineAsRequestTimeout(t *testing.T) {
	classified := ClassifyError(context.DeadlineExceeded)

	require.Equal(t, apperror.CodeRequestTimeout, classified.Code)
	require.Equal(t, http.StatusGatewayTimeout, classified.Status)
	require.Equal(t, "Request timed out", classified.Message)
}
