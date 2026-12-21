// Copyright 2026 Crow Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package authz

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/services"
	"codefloe.com/crowci/crow/v7/server/store"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

// CanDeploy returns (allowed, denial-reason, error) for a deployment of repo
// started by user. It is the single check for every way a deployment can
// start or run again: the deploy button and API, restarting a deployment,
// rerunning one of its workflows or steps, and a forge deployment webhook.
//
//  1. Deployments must be enabled on the repo (AllowDeploy).
//  2. Without a DeployTeam, anyone who got this far may deploy. Callers have
//     already required push access (API) or a forge event (webhook).
//  3. With a DeployTeam, the user's identity on the repo's forge is resolved
//     through user_forges (no row ⇒ deny) and checked against the forge:
//     - "org/team" must match a team membership (TeamMembership.Path()).
//     - a bare "org" must match an organization membership. This is the
//     meaning the setting has always had and is kept for existing repos.
//     Names are compared case-insensitively, as forges treat them.
//
// The denial reason names the configured team and is safe to show to the
// user: it is the repo's own setting, not data about other users.
func CanDeploy(
	ctx context.Context,
	s store.Store,
	fmgr services.Manager,
	user *model.User,
	repo *model.Repo,
) (bool, string, error) {
	if !repo.AllowDeploy {
		return false, "deployments are disabled for this repo", nil
	}

	team := strings.TrimSpace(repo.DeployTeam)
	if team == "" {
		return true, "", nil
	}
	if user == nil {
		return false, fmt.Sprintf("only members of %q may deploy", team), nil
	}

	uf, err := s.UserForgeGet(user.ID, repo.ForgeID)
	if errors.Is(err, types.RecordNotExist) || (err == nil && uf == nil) {
		return false, fmt.Sprintf("only members of %q may deploy; you have no linked account on this repo's forge", team), nil
	}
	if err != nil {
		return false, "user forge lookup failed", err
	}

	f, err := fmgr.ForgeFromRepo(repo)
	if err != nil {
		return false, "forge lookup failed", err
	}
	forgeUser, err := forgeUserFor(ctx, f, s, user, uf)
	if err != nil {
		return false, "forge token refresh failed", err
	}

	if strings.Contains(team, "/") {
		memberships, err := f.TeamMemberships(ctx, forgeUser)
		if err != nil {
			return false, "forge team lookup failed", err
		}
		for _, m := range memberships {
			if strings.EqualFold(m.Path(), team) {
				return true, "", nil
			}
		}
		if len(memberships) == 0 {
			return false, fmt.Sprintf("only members of team %q may deploy; no team memberships found for you on this forge (Bitbucket has no teams)", team), nil
		}
		return false, fmt.Sprintf("only members of team %q may deploy", team), nil
	}

	orgs, err := f.Teams(ctx, forgeUser)
	if err != nil {
		return false, "forge organization lookup failed", err
	}
	for _, o := range orgs {
		if strings.EqualFold(o.Login, team) {
			return true, "", nil
		}
	}
	return false, fmt.Sprintf("only members of organization %q may deploy", team), nil
}

// CanDeployAsForgeSender runs CanDeploy for the Crow user linked to the forge
// account with senderID on the repo's forge. It serves forge webhooks, which
// name the sender only by their forge account. The sender is matched by
// immutable ID, never by login, since logins can be renamed and reused. When
// the repo restricts deployments to a team, a sender with no linked Crow
// account is denied.
func CanDeployAsForgeSender(
	ctx context.Context,
	s store.Store,
	fmgr services.Manager,
	senderID model.ForgeRemoteID,
	repo *model.Repo,
) (bool, string, error) {
	if !repo.AllowDeploy || strings.TrimSpace(repo.DeployTeam) == "" {
		return CanDeploy(ctx, s, fmgr, nil, repo)
	}
	if senderID == "" {
		return false, "the forge did not identify the sender of this deployment", nil
	}

	uf, err := s.UserForgeGetByRemoteID(repo.ForgeID, senderID)
	if errors.Is(err, types.RecordNotExist) || (err == nil && uf == nil) {
		return false, "the sender of this deployment has no linked Crow account", nil
	}
	if err != nil {
		return false, "user forge lookup failed", err
	}
	user, err := s.GetUser(uf.UserID)
	if err != nil {
		return false, "user lookup failed", err
	}
	return CanDeploy(ctx, s, fmgr, user, repo)
}

// ValidateDeployTeam checks the format of a repo's DeployTeam setting:
// empty, a bare "org", or a slash-separated team path without empty parts
// ("org/team", or "parent/sub/team" on GitLab).
func ValidateDeployTeam(team string) error {
	team = strings.TrimSpace(team)
	if team == "" {
		return nil
	}
	for part := range strings.SplitSeq(team, "/") {
		if strings.TrimSpace(part) == "" {
			return fmt.Errorf("invalid deploy team %q: use \"org\" or \"org/team\"", team)
		}
	}
	return nil
}
