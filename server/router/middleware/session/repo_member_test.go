package session

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"codefloe.com/crowci/crow/v7/server/model"
)

func TestVisitGrantsMembership(t *testing.T) {
	user := &model.User{}
	admin := &model.User{Admin: true}
	public := &model.Repo{Visibility: model.VisibilityPublic}
	internal := &model.Repo{Visibility: model.VisibilityInternal}
	private := &model.Repo{Visibility: model.VisibilityPrivate}
	read := &model.Perm{Pull: true}
	write := &model.Perm{Pull: true, Push: true}
	full := &model.Perm{Pull: true, Push: true, Admin: true}

	tests := []struct {
		name string
		user *model.User
		repo *model.Repo
		perm *model.Perm
		want bool
	}{
		{"read access to a public repo is open to anyone", user, public, read, false},
		{"read access to an internal repo is open to anyone signed in", user, internal, read, false},
		{"read access to a private repo needs membership", user, private, read, true},
		{"write access needs membership", user, public, write, true},
		{"admin access needs membership", user, public, full, true},
		{"an instance admin's access may come from forge admin rights", admin, public, full, false},
		{"an instance admin's read access to a private repo too", admin, private, read, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, visitGrantsMembership(tt.user, tt.repo, tt.perm))
		})
	}
}
