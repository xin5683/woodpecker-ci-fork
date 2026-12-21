package pipeline

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	pipeline_errors "codefloe.com/crowci/crow/v7/pipeline/errors"
	"codefloe.com/crowci/crow/v7/pipeline/errors/types"
)

func linterErr(msg, field string, warning bool) *types.PipelineError {
	return &types.PipelineError{
		Type:      types.PipelineErrorTypeLinter,
		Message:   msg,
		IsWarning: warning,
		Data:      &pipeline_errors.LinterErrorData{File: ".crow/a.yaml", Field: field},
	}
}

func TestConfigError(t *testing.T) {
	t.Parallel()

	t.Run("nil", func(t *testing.T) {
		t.Parallel()
		assert.NoError(t, configError("rerun the workflow", nil))
	})

	t.Run("only warnings", func(t *testing.T) {
		t.Parallel()
		err := errors.Join(
			linterErr("no depends_on", "steps.b", true),
			linterErr("no depends_on", "steps.c", true),
		)
		assert.NoError(t, configError("rerun the workflow", err))
	})

	t.Run("one error, warnings dropped", func(t *testing.T) {
		t.Parallel()
		err := errors.Join(
			linterErr("no depends_on", "steps.b", true),
			linterErr("Invalid or missing image", "steps.c", false),
		)
		got := configError("rerun the workflow", err)
		assert.ErrorIs(t, got, &ErrBadRequest{})
		assert.Equal(t, "Cannot rerun the workflow: the pipeline config has an error.\n- .crow/a.yaml › steps.c: Invalid or missing image", got.Error())
	})

	t.Run("duplicates collapse, generic errors kept", func(t *testing.T) {
		t.Parallel()
		err := errors.Join(
			linterErr("Invalid or missing image", "steps.c", false),
			linterErr("Invalid or missing image", "steps.c", false),
			errors.New("forge unreachable"),
		)
		got := configError("rerun the step", err)
		assert.Equal(t, "Cannot rerun the step: the pipeline config has 2 errors.\n- .crow/a.yaml › steps.c: Invalid or missing image\n- forge unreachable", got.Error())
	})
}
