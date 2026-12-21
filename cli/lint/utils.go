package lint

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/term"

	pipeline_errors "codefloe.com/crowci/crow/v7/pipeline/errors"
)

func FormatLintError(file string, err error, strict bool) (string, error) {
	if err == nil {
		return "", nil
	}

	style := newTextStyle()
	str := ""

	amountErrors := 0
	amountWarnings := 0
	linterErrors := pipeline_errors.GetPipelineErrors(err)
	for _, err := range linterErrors {
		line := "  "

		if !strict && err.IsWarning {
			line = fmt.Sprintf("%s ⚠️ ", line)
			amountWarnings++
		} else {
			line = fmt.Sprintf("%s ❌", line)
			amountErrors++
		}

		if data := pipeline_errors.GetLinterData(err); data != nil {
			line = fmt.Sprintf("%s %s\t%s", line, style.bold(data.Field), err.Message)
		} else {
			line = fmt.Sprintf("%s %s", line, err.Message)
		}

		// TODO: use table output
		str = fmt.Sprintf("%s%s\n", str, line)
	}

	if amountErrors > 0 {
		if amountWarnings > 0 {
			str = fmt.Sprintf("🔥 %s has %d errors and warnings:\n%s", style.underline(file), len(linterErrors), str)
		} else {
			str = fmt.Sprintf("🔥 %s has %d errors:\n%s", style.underline(file), len(linterErrors), str)
		}
		return str, errors.New("config has errors")
	}

	str = fmt.Sprintf("⚠️  %s has %d warnings:\n%s", style.underline(file), len(linterErrors), str)
	return str, nil
}

// textStyle adds bold and underline only when stdout is a terminal and NO_COLOR is unset.
type textStyle struct{ enabled bool }

func newTextStyle() textStyle {
	_, noColor := os.LookupEnv("NO_COLOR")
	return textStyle{enabled: !noColor && term.IsTerminal(int(os.Stdout.Fd()))}
}

func (s textStyle) wrap(code, text string) string {
	if !s.enabled {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (s textStyle) bold(text string) string { return s.wrap("1", text) }

func (s textStyle) underline(text string) string { return s.wrap("4", text) }
