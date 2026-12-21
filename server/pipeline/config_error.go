package pipeline

import (
	"fmt"
	"strings"

	pipeline_errors "codefloe.com/crowci/crow/v7/pipeline/errors"
	"codefloe.com/crowci/crow/v7/pipeline/errors/types"
)

// configError turns the error of parsing a pipeline's config into a bad request
// that names each blocking problem once, with the file and field it is in.
// Warnings never stop a run, so they are left out. It returns nil when the
// error holds only warnings.
func configError(action string, err error) error {
	if !pipeline_errors.HasBlockingErrors(err) {
		return nil
	}

	seen := map[string]bool{}
	var lines []string
	for _, e := range pipeline_errors.GetPipelineErrors(err) {
		if e.IsWarning {
			continue
		}
		line := e.Message
		if where := errorLocation(e); where != "" {
			line = where + ": " + line
		}
		if seen[line] {
			continue
		}
		seen[line] = true
		lines = append(lines, "- "+line)
	}

	problems := "an error"
	if len(lines) > 1 {
		problems = fmt.Sprintf("%d errors", len(lines))
	}
	return &ErrBadRequest{Msg: fmt.Sprintf("Cannot %s: the pipeline config has %s.\n%s", action, problems, strings.Join(lines, "\n"))}
}

func errorLocation(e *types.PipelineError) string {
	var file, field string
	switch data := e.Data.(type) {
	case *pipeline_errors.LinterErrorData:
		file, field = data.File, data.Field
	case *pipeline_errors.CompilerErrorData:
		file, field = data.File, data.Step
	case *pipeline_errors.DeprecationErrorData:
		file, field = data.File, data.Field
	case *pipeline_errors.BadHabitErrorData:
		file, field = data.File, data.Field
	}
	switch {
	case file != "" && field != "":
		return file + " › " + field
	case file != "":
		return file
	default:
		return field
	}
}
