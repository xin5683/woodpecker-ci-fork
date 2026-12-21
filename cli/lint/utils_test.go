package lint

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTextStyle(t *testing.T) {
	on := textStyle{enabled: true}
	assert.Equal(t, "\x1b[1mfield\x1b[0m", on.bold("field"))
	assert.Equal(t, "\x1b[4mfile\x1b[0m", on.underline("file"))

	off := textStyle{}
	assert.Equal(t, "field", off.bold("field"))
	assert.Equal(t, "file", off.underline("file"))
}

func TestNewTextStyleHonorsNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	assert.False(t, newTextStyle().enabled)
}
