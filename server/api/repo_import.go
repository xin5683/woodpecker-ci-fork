// Copyright 2025 Crow Authors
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

package api

import (
	"context"
	"net/url"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/router/middleware/session"
	"codefloe.com/crowci/crow/v7/server/store"
)

// ImportSettingsRequest represents the request body for importing settings.
type ImportSettingsRequest struct {
	SourceRepoID int64 `json:"source_repo_id"`
	Settings     bool  `json:"settings"`
	Secrets      bool  `json:"secrets"`
	Registries   bool  `json:"registries"`
	Crons        bool  `json:"crons"`
	Pipelines    bool  `json:"pipelines"`
	DeleteSource bool  `json:"delete_source"`
}

// ImportSettingsResponse represents the response after importing settings.
type ImportSettingsResponse struct {
	Message            string `json:"message"`
	SettingsImported   bool   `json:"settings_imported"`
	SecretsImported    int    `json:"secrets_imported"`
	RegistriesImported int    `json:"registries_imported"`
	CronsImported      int    `json:"crons_imported"`
	PipelinesImported  int    `json:"pipelines_imported"`
	SourceDeleted      bool   `json:"source_deleted"`
}

type ImportSettingsInput struct {
	RepoID int64 `path:"repo_id" doc:"the target repository id"`
	Body   ImportSettingsRequest
}

type ImportSettingsOutput struct {
	Body ImportSettingsResponse
}

func ImportSettings(ctx context.Context, input *ImportSettingsInput) (*ImportSettingsOutput, error) {
	c := ginCtx(ctx)
	_store := store.FromContext(c)
	user := session.User(c)
	targetRepo := session.Repo(c)

	req := input.Body

	if req.SourceRepoID == 0 {
		return nil, huma.Error400BadRequest("source_repo_id is required")
	}

	sourceRepo, err := importSourceRepo(c, _store, user, req.SourceRepoID)
	if err != nil {
		return nil, err
	}

	// Check user has admin access to target repo (already done by middleware, but double-check)
	targetPerm, err := _store.PermFind(user, targetRepo)
	if err != nil || !targetPerm.Admin {
		return nil, huma.Error403Forbidden("You need admin access to the target repository")
	}

	// Prevent importing from same repo
	if sourceRepo.ID == targetRepo.ID {
		return nil, huma.Error400BadRequest("Cannot import settings from the same repository")
	}

	response := ImportSettingsResponse{}

	// Import settings
	if req.Settings {
		targetRepo.Timeout = sourceRepo.Timeout
		targetRepo.Visibility = sourceRepo.Visibility
		targetRepo.Trusted = sourceRepo.Trusted
		targetRepo.RequireApproval = sourceRepo.RequireApproval
		targetRepo.AllowPull = sourceRepo.AllowPull
		targetRepo.AllowDeploy = sourceRepo.AllowDeploy
		targetRepo.AllowManual = sourceRepo.AllowManual
		targetRepo.SkippedPRStatus = sourceRepo.SkippedPRStatus
		targetRepo.DeployTeam = sourceRepo.DeployTeam
		targetRepo.Config = sourceRepo.Config
		targetRepo.CancelPreviousPipelineEvents = sourceRepo.CancelPreviousPipelineEvents
		targetRepo.NetrcTrustedPlugins = sourceRepo.NetrcTrustedPlugins

		if err := _store.UpdateRepo(targetRepo); err != nil {
			log.Error().Err(err).Msg("Failed to update target repo settings")
			return nil, huma.Error500InternalServerError("Failed to import settings")
		}
		response.SettingsImported = true
	}

	// Import secrets
	if req.Secrets {
		secrets, err := _store.SecretList(sourceRepo, false, &model.ListOptions{All: true})
		if err != nil {
			log.Error().Err(err).Msg("Failed to list source secrets")
			return nil, huma.Error500InternalServerError("Failed to list source secrets")
		}

		for _, secret := range secrets {
			// Check if secret already exists in target
			existing, _ := _store.SecretFind(targetRepo, secret.Name)
			if existing != nil {
				// Update existing secret
				existing.Value = secret.Value
				existing.Images = secret.Images
				existing.Events = secret.Events
				if err := _store.SecretUpdate(existing); err != nil {
					log.Error().Err(err).Str("secret", secret.Name).Msg("Failed to update secret")
					continue
				}
			} else {
				// Create new secret
				newSecret := &model.Secret{
					RepoID: targetRepo.ID,
					Name:   secret.Name,
					Value:  secret.Value,
					Images: secret.Images,
					Events: secret.Events,
				}
				if err := _store.SecretCreate(newSecret); err != nil {
					log.Error().Err(err).Str("secret", secret.Name).Msg("Failed to create secret")
					continue
				}
			}
			response.SecretsImported++
		}
	}

	// Import registries
	if req.Registries {
		registries, err := _store.RegistryList(sourceRepo, false, &model.ListOptions{All: true})
		if err != nil {
			log.Error().Err(err).Msg("Failed to list source registries")
			return nil, huma.Error500InternalServerError("Failed to list source registries")
		}

		for _, registry := range registries {
			// Check if registry already exists in target
			existing, _ := _store.RegistryFind(targetRepo, registry.Address)
			if existing != nil {
				// Update existing registry
				existing.Username = registry.Username
				existing.Password = registry.Password
				existing.Type = registry.Type
				existing.ProviderConfig = registry.ProviderConfig
				if err := _store.RegistryUpdate(existing); err != nil {
					log.Error().Err(err).Str("registry", registry.Address).Msg("Failed to update registry")
					continue
				}
			} else {
				// Create new registry
				newRegistry := &model.Registry{
					RepoID:         targetRepo.ID,
					Address:        registry.Address,
					Username:       registry.Username,
					Password:       registry.Password,
					Type:           registry.Type,
					ProviderConfig: registry.ProviderConfig,
				}
				if err := _store.RegistryCreate(newRegistry); err != nil {
					log.Error().Err(err).Str("registry", registry.Address).Msg("Failed to create registry")
					continue
				}
			}
			response.RegistriesImported++
		}
	}

	// Import crons
	if req.Crons {
		sourceCrons, err := _store.CronList(sourceRepo, &model.ListOptions{All: true})
		if err != nil {
			log.Error().Err(err).Msg("Failed to list source crons")
			return nil, huma.Error500InternalServerError("Failed to list source crons")
		}

		// Get existing crons in target to check for duplicates by name
		targetCrons, _ := _store.CronList(targetRepo, &model.ListOptions{All: true})
		targetCronsByName := make(map[string]*model.Cron)
		for _, tc := range targetCrons {
			targetCronsByName[tc.Name] = tc
		}

		for _, cron := range sourceCrons {
			// Check if cron already exists in target (by name)
			if existing, found := targetCronsByName[cron.Name]; found {
				// Update existing cron
				existing.Schedule = cron.Schedule
				existing.Branch = cron.Branch
				if err := _store.CronUpdate(targetRepo, existing); err != nil {
					log.Error().Err(err).Str("cron", cron.Name).Msg("Failed to update cron")
					continue
				}
			} else {
				// Create new cron
				newCron := &model.Cron{
					RepoID:    targetRepo.ID,
					CreatorID: user.ID,
					Name:      cron.Name,
					Schedule:  cron.Schedule,
					Branch:    cron.Branch,
				}
				if err := _store.CronCreate(newCron); err != nil {
					log.Error().Err(err).Str("cron", cron.Name).Msg("Failed to create cron")
					continue
				}
			}
			response.CronsImported++
		}
	}

	// Import pipelines
	if req.Pipelines {
		imported, err := importPipelines(_store, sourceRepo, targetRepo)
		if err != nil {
			log.Error().Err(err).Msg("Failed to import pipelines")
			return nil, huma.Error500InternalServerError("Failed to import pipelines: " + err.Error())
		}
		response.PipelinesImported = imported
	}

	// Delete source repo if requested
	if req.DeleteSource {
		if err := _store.DeleteRepo(sourceRepo); err != nil {
			log.Error().Err(err).Msg("Failed to delete source repo")
			// Don't fail the whole operation, just note that deletion failed
		} else {
			response.SourceDeleted = true
			purgeBuildCaches(ctx, sourceRepo)
		}
	}

	response.Message = "Import completed successfully"
	return &ImportSettingsOutput{Body: response}, nil
}

type GetImportableReposInput struct {
	RepoID int64 `path:"repo_id" doc:"the target repository id"`
}

type GetImportableReposOutput struct {
	Body []*model.Repo
}

func GetImportableRepos(ctx context.Context, input *GetImportableReposInput) (*GetImportableReposOutput, error) {
	c := ginCtx(ctx)

	importableRepos, err := listImportableRepos(c, store.FromContext(c), session.User(c), session.Repo(c).ID)
	if err != nil {
		return nil, err
	}

	return &GetImportableReposOutput{Body: importableRepos}, nil
}

type GetUserImportableReposOutput struct {
	Body []*model.Repo
}

// GetUserImportableRepos lists the import sources of the user without needing
// a target repository, so that a repository can be migrated into before it is
// enabled.
func GetUserImportableRepos(ctx context.Context, _ *struct{}) (*GetUserImportableReposOutput, error) {
	c := ginCtx(ctx)

	importableRepos, err := listImportableRepos(c, store.FromContext(c), session.User(c), 0)
	if err != nil {
		return nil, err
	}

	return &GetUserImportableReposOutput{Body: importableRepos}, nil
}

// listImportableRepos returns the active repos the user administers, leaving
// out excludeRepoID.
func listImportableRepos(c *gin.Context, _store store.Store, user *model.User, excludeRepoID int64) ([]*model.Repo, error) {
	// Get all repos where user has admin access
	repos, err := _store.RepoList(user, true, true) // owned=true (push or admin), active=true
	if err != nil {
		return nil, huma.Error500InternalServerError("Failed to list repositories")
	}

	// Filter to only repos where user is admin and exclude target repo
	importableRepos := make([]*model.Repo, 0)
	for _, repo := range repos {
		if repo.ID == excludeRepoID || !session.AccessTokenAllowsRepo(c, repo) {
			continue
		}

		// Check admin permission
		perm, err := _store.PermFind(user, repo)
		if err != nil || !perm.Admin {
			continue
		}

		importableRepos = append(importableRepos, repo)
	}

	return importableRepos, nil
}

// importSourceRepo loads the repo to import from and checks that the request
// may read it.
func importSourceRepo(c *gin.Context, _store store.Store, user *model.User, sourceRepoID int64) (*model.Repo, error) {
	sourceRepo, err := _store.GetRepo(sourceRepoID)
	if err != nil {
		return nil, huma.Error404NotFound("Source repository not found")
	}

	if !session.AccessTokenAllowsRepo(c, sourceRepo) {
		return nil, huma.Error403Forbidden("Access token is restricted to another repository")
	}

	perm, err := _store.PermFind(user, sourceRepo)
	if err != nil || !perm.Admin {
		return nil, huma.Error403Forbidden("You need admin access to the source repository")
	}

	return sourceRepo, nil
}

// ImportPreviewResponse contains repo info and counts for import preview.
type ImportPreviewResponse struct {
	Repo          *model.Repo `json:"repo"`
	SecretCount   int         `json:"secret_count"`
	RegistryCount int         `json:"registry_count"`
	CronCount     int         `json:"cron_count"`
	PipelineCount int         `json:"pipeline_count"`
	// Org-level assets that would be migrated from same-named orgs on other forges
	OrgSecretCount   int    `json:"org_secret_count"`
	OrgRegistryCount int    `json:"org_registry_count"`
	OrgName          string `json:"org_name,omitempty"`
	OrgSourceForge   string `json:"org_source_forge,omitempty"`
}

type GetRepoForImportInput struct {
	RepoID       int64 `path:"repo_id" doc:"the target repository id"`
	SourceRepoID int64 `path:"source_repo_id" doc:"the source repository id"`
}

type GetRepoForImportOutput struct {
	Body ImportPreviewResponse
}

func GetRepoForImport(ctx context.Context, input *GetRepoForImportInput) (*GetRepoForImportOutput, error) {
	c := ginCtx(ctx)
	_store := store.FromContext(c)
	targetRepo := session.Repo(c)

	sourceRepo, err := importSourceRepo(c, _store, session.User(c), input.SourceRepoID)
	if err != nil {
		return nil, err
	}

	// Get target repo's org
	var orgName string
	if targetOrg, err := _store.OrgGet(targetRepo.OrgID); err == nil && targetOrg != nil {
		orgName = targetOrg.Name
	}

	return &GetRepoForImportOutput{Body: buildImportPreview(_store, sourceRepo, orgName, targetRepo.ForgeID)}, nil
}

type GetUserImportPreviewInput struct {
	SourceRepoID  int64  `path:"source_repo_id" doc:"the source repository id"`
	ForgeID       int64  `query:"forge_id" required:"true" doc:"the forge of the repository to import into"`
	ForgeRemoteID string `query:"forge_remote_id" required:"true" doc:"the id at the forge of the repository to import into"`
}

// GetUserImportPreview previews an import into a repository that does not have
// to be enabled yet. The forge vouches for the target, as it does when enabling
// a repository: its org decides which org-level assets the preview reveals, so
// it must not be chosen by the caller.
func GetUserImportPreview(ctx context.Context, input *GetUserImportPreviewInput) (*GetRepoForImportOutput, error) {
	c := ginCtx(ctx)
	_store := store.FromContext(c)
	user := session.User(c)

	sourceRepo, err := importSourceRepo(c, _store, user, input.SourceRepoID)
	if err != nil {
		return nil, err
	}

	forgeRemoteID := model.ForgeRemoteID(input.ForgeRemoteID)
	if !forgeRemoteID.IsValid() {
		return nil, huma.Error400BadRequest("The provided 'forge_remote_id' is either invalid or empty")
	}

	userWithCreds, forgeID, err := getUserWithForgeCredentials(_store, user, input.ForgeID)
	if err != nil {
		log.Error().Err(err).Msg("Unable to get user credentials for forge")
		return nil, huma.Error403Forbidden("Unable to access forge: " + err.Error())
	}

	_forge, err := server.Config.Services.Manager.ForgeByID(forgeID)
	if err != nil {
		log.Error().Err(err).Msg("Unable to get forge info")
		return nil, huma.Error409Conflict("Unable to get forge info")
	}

	refreshUserTokenForForge(c, userWithCreds, forgeID)
	if c.IsAborted() {
		return nil, huma.Error401Unauthorized("Your authorization has expired and couldn't be refreshed automatically. Please log in again")
	}

	target, err := _forge.Repo(c, userWithCreds, forgeRemoteID, "", "")
	if err != nil {
		log.Error().Err(err).Msg("Unable to get repo information from forge")
		return nil, huma.Error500InternalServerError("Unable to get repo information from forge")
	}
	if !target.Perm.Admin {
		return nil, huma.Error403Forbidden("You need admin access to the target repository")
	}

	return &GetRepoForImportOutput{Body: buildImportPreview(_store, sourceRepo, target.Owner, forgeID)}, nil
}

// buildImportPreview counts what would be imported from sourceRepo, plus the
// org-level assets of the same-named org on another forge than targetForgeID.
func buildImportPreview(_store store.Store, sourceRepo *model.Repo, orgName string, targetForgeID int64) ImportPreviewResponse {
	// Count repo-level secrets
	secrets, _ := _store.SecretList(sourceRepo, false, &model.ListOptions{All: true})
	secretCount := len(secrets)

	// Count repo-level registries
	registries, _ := _store.RegistryList(sourceRepo, false, &model.ListOptions{All: true})
	registryCount := len(registries)

	// Count crons
	crons, _ := _store.CronList(sourceRepo, &model.ListOptions{All: true})
	cronCount := len(crons)

	// Count pipelines
	pipelineCount, _ := _store.GetPipelineCountByRepo(sourceRepo.ID)

	preview := ImportPreviewResponse{
		Repo:          sourceRepo,
		SecretCount:   secretCount,
		RegistryCount: registryCount,
		CronCount:     cronCount,
		PipelineCount: int(pipelineCount),
	}

	if orgName == "" {
		return preview
	}

	// Calculate org-level secrets that would be migrated from same-named orgs on other forges
	allOrgs, err := _store.OrgFindByNameAllForges(orgName)
	if err != nil {
		return preview
	}

	for _, org := range allOrgs {
		// Skip the target org itself
		if org.ForgeID == targetForgeID {
			continue
		}

		// Count org secrets
		orgSecrets, _ := _store.OrgSecretList(org.ID, &model.ListOptions{All: true})
		// Count org registries
		orgRegistries, _ := _store.OrgRegistryList(org.ID, &model.ListOptions{All: true})

		if len(orgSecrets) > 0 || len(orgRegistries) > 0 {
			preview.OrgSecretCount = len(orgSecrets)
			preview.OrgRegistryCount = len(orgRegistries)
			preview.OrgName = org.Name
			// Get forge URL for display (extract hostname)
			if forge, err := server.Config.Services.Manager.ForgeByID(org.ForgeID); err == nil {
				forgeURL := forge.URL()
				if parsed, err := url.Parse(forgeURL); err == nil {
					preview.OrgSourceForge = parsed.Host
				} else {
					// Fallback: strip protocol manually
					preview.OrgSourceForge = strings.TrimPrefix(strings.TrimPrefix(forgeURL, "https://"), "http://")
				}
			}
			break // Use first org with data
		}
	}

	return preview
}

// userForgeMapping holds the target forge user info for mapping authors.
type userForgeMapping struct {
	Login  string
	Email  string
	Avatar string
}

// buildUserForgeMapping builds a mapping of source forge logins to target forge user info
// for users who have linked both forges.
func buildUserForgeMapping(_store store.Store, sourceForgeID, targetForgeID int64) map[string]*userForgeMapping {
	mapping := make(map[string]*userForgeMapping)

	// Get all user forge connections
	allUserForges, err := _store.UserForgeListAll()
	if err != nil {
		log.Warn().Err(err).Msg("Failed to get user forges for mapping")
		return mapping
	}

	// Group by user ID
	userForgesByUser := make(map[int64][]*model.UserForge)
	for _, uf := range allUserForges {
		userForgesByUser[uf.UserID] = append(userForgesByUser[uf.UserID], uf)
	}

	// Find users with both source and target forge links
	for _, userForges := range userForgesByUser {
		var sourceUF, targetUF *model.UserForge
		for _, uf := range userForges {
			if uf.ForgeID == sourceForgeID {
				sourceUF = uf
			}
			if uf.ForgeID == targetForgeID {
				targetUF = uf
			}
		}

		// If user has both forges linked, add to mapping
		if sourceUF != nil && targetUF != nil {
			mapping[sourceUF.ForgeLogin] = &userForgeMapping{
				Login:  targetUF.ForgeLogin,
				Email:  targetUF.ForgeEmail,
				Avatar: targetUF.ForgeAvatar,
			}
		}
	}

	return mapping
}

// importPipelines imports all pipelines from sourceRepo to targetRepo,
// adapting forge URLs to point to the target forge.
func importPipelines(_store store.Store, sourceRepo, targetRepo *model.Repo) (int, error) {
	// Get all pipelines from source repo
	pipelines, err := _store.GetPipelineList(sourceRepo, &model.ListOptions{All: true}, nil)
	if err != nil {
		return 0, err
	}

	if len(pipelines) == 0 {
		return 0, nil
	}

	// Build user mapping for authors who have linked both forges
	userMapping := buildUserForgeMapping(_store, sourceRepo.ForgeID, targetRepo.ForgeID)

	// Get the current max pipeline number in target repo
	var maxNumber int64
	targetPipelines, err := _store.GetPipelineList(targetRepo, &model.ListOptions{Page: 1, PerPage: 1}, nil)
	if err == nil && len(targetPipelines) > 0 {
		maxNumber = targetPipelines[0].Number
	}

	imported := 0
	for _, srcPipeline := range pipelines {
		maxNumber++

		// Map author to target forge if they have linked both forges
		author := srcPipeline.Author
		sender := srcPipeline.Sender
		email := srcPipeline.Email
		avatar := adaptForgeURL(srcPipeline.Avatar, sourceRepo.ForgeURL, targetRepo.ForgeURL)

		if targetUser, found := userMapping[srcPipeline.Author]; found {
			author = targetUser.Login
			if srcPipeline.Sender == srcPipeline.Author {
				sender = targetUser.Login
			}
			if targetUser.Email != "" {
				email = targetUser.Email
			}
			if targetUser.Avatar != "" {
				avatar = targetUser.Avatar
			}
		}

		// Create new pipeline with adapted URLs and mapped user info
		newPipeline := &model.Pipeline{
			RepoID:              targetRepo.ID,
			Number:              maxNumber,
			Author:              author,
			Parent:              srcPipeline.Parent,
			Event:               srcPipeline.Event,
			Status:              srcPipeline.Status,
			Errors:              srcPipeline.Errors,
			Created:             srcPipeline.Created,
			Updated:             srcPipeline.Updated,
			Started:             srcPipeline.Started,
			Finished:            srcPipeline.Finished,
			DeployTo:            srcPipeline.DeployTo,
			DeployTask:          srcPipeline.DeployTask,
			Commit:              srcPipeline.Commit,
			Branch:              srcPipeline.Branch,
			Ref:                 srcPipeline.Ref,
			Refspec:             srcPipeline.Refspec,
			Title:               srcPipeline.Title,
			Message:             srcPipeline.Message,
			Timestamp:           srcPipeline.Timestamp,
			Sender:              sender,
			Avatar:              avatar,
			Email:               email,
			ForgeURL:            adaptForgeURL(srcPipeline.ForgeURL, sourceRepo.ForgeURL, targetRepo.ForgeURL),
			Reviewer:            srcPipeline.Reviewer,
			Reviewed:            srcPipeline.Reviewed,
			ChangedFiles:        srcPipeline.ChangedFiles,
			AdditionalVariables: srcPipeline.AdditionalVariables,
			PullRequestLabels:   srcPipeline.PullRequestLabels,
			IsPrerelease:        srcPipeline.IsPrerelease,
			FromFork:            srcPipeline.FromFork,
			LogsDeleted:         srcPipeline.LogsDeleted,
		}

		// Get source workflows and steps
		srcWorkflows, err := _store.WorkflowGetTree(srcPipeline)
		if err != nil {
			log.Error().Err(err).Int64("pipeline", srcPipeline.ID).Msg("Failed to get workflows for pipeline")
			continue
		}

		// Collect all steps for the CreatePipeline call, creating new step objects
		// to avoid ID conflicts (source steps have their original IDs set)
		var allSteps []*model.Step
		for _, wf := range srcWorkflows {
			for _, step := range wf.Children {
				newStep := &model.Step{
					// ID is intentionally 0 for auto-increment
					UUID:       "", // Empty for imported steps, will be set if needed
					PipelineID: 0,  // Will be set by CreatePipeline
					PID:        step.PID,
					PPID:       step.PPID,
					Name:       step.Name,
					State:      step.State,
					Error:      step.Error,
					Failure:    step.Failure,
					ExitCode:   step.ExitCode,
					Started:    step.Started,
					Finished:   step.Finished,
					Type:       step.Type,
					DependsOn:  step.DependsOn,
				}
				allSteps = append(allSteps, newStep)
			}
		}

		// Create the pipeline with steps
		if err := _store.CreatePipeline(newPipeline, allSteps...); err != nil {
			log.Error().Err(err).Int64("pipeline", srcPipeline.ID).Msg("Failed to create pipeline")
			continue
		}

		// Create workflows with updated pipeline ID
		var newWorkflows []*model.Workflow
		for _, srcWf := range srcWorkflows {
			newWf := &model.Workflow{
				PipelineID:        newPipeline.ID,
				PID:               srcWf.PID,
				Name:              srcWf.Name,
				PipelineName:      srcWf.PipelineName,
				State:             srcWf.State,
				Error:             srcWf.Error,
				Started:           srcWf.Started,
				Finished:          srcWf.Finished,
				AgentID:           srcWf.AgentID,
				AgentPersistentID: srcWf.AgentPersistentID,
				AgentName:         srcWf.AgentName,
				Platform:          srcWf.Platform,
				Environ:           srcWf.Environ,
				DependsOn:         srcWf.DependsOn,
				AxisID:            srcWf.AxisID,
			}
			newWorkflows = append(newWorkflows, newWf)
		}

		if len(newWorkflows) > 0 {
			if err := _store.WorkflowsCreate(newWorkflows); err != nil {
				log.Error().Err(err).Int64("pipeline", newPipeline.ID).Msg("Failed to create workflows")
			}
		}

		// Copy configs
		srcConfigs, err := _store.ConfigsForPipeline(srcPipeline.ID)
		if err != nil {
			log.Error().Err(err).Int64("pipeline", srcPipeline.ID).Msg("Failed to get configs for pipeline")
		} else {
			for _, srcConfig := range srcConfigs {
				// Create or reuse config in target repo
				newConfig := &model.Config{
					RepoID:        targetRepo.ID,
					Hash:          srcConfig.Hash,
					Name:          srcConfig.Name,
					Data:          srcConfig.Data,
					GeneratedFrom: srcConfig.GeneratedFrom,
				}
				persistedConfig, err := _store.ConfigPersist(newConfig)
				if err != nil {
					log.Error().Err(err).Str("config", srcConfig.Name).Msg("Failed to persist config")
					continue
				}

				// Link config to pipeline
				if err := _store.PipelineConfigCreate(&model.PipelineConfig{
					ConfigID:   persistedConfig.ID,
					PipelineID: newPipeline.ID,
				}); err != nil {
					log.Error().Err(err).Str("config", srcConfig.Name).Msg("Failed to link config to pipeline")
				}
			}
		}

		// Copy logs for each step
		srcSteps, err := _store.StepList(srcPipeline)
		if err != nil {
			log.Error().Err(err).Int64("pipeline", srcPipeline.ID).Msg("Failed to get steps for pipeline")
		} else {
			// Get the new steps to map old step IDs to new ones
			newSteps, _ := _store.StepList(newPipeline)
			stepIDMap := make(map[int]int64) // PID -> new step ID
			for _, newStep := range newSteps {
				stepIDMap[newStep.PID] = newStep.ID
			}

			for _, srcStep := range srcSteps {
				newStepID, ok := stepIDMap[srcStep.PID]
				if !ok {
					continue
				}

				logs, err := server.Config.Services.LogStore.LogFind(srcStep)
				if err != nil {
					continue
				}

				if len(logs) > 0 {
					// Update step IDs in log entries
					for _, logEntry := range logs {
						logEntry.ID = 0 // Reset ID for new insert
						logEntry.StepID = newStepID
					}

					newStep := &model.Step{ID: newStepID}
					if err := server.Config.Services.LogStore.LogAppend(newStep, logs); err != nil {
						log.Error().Err(err).Int64("step", srcStep.ID).Msg("Failed to copy logs")
					}
				}
			}
		}

		imported++
	}

	return imported, nil
}

// adaptForgeURL adapts a URL from the source forge to the target forge.
// For example, if sourceURL is "https://old.forge/user/repo/commit/abc"
// and we're migrating from "https://old.forge/user/repo" to "https://new.forge/user/repo",
// the result would be "https://new.forge/user/repo/commit/abc".
func adaptForgeURL(sourceURL, sourceRepoURL, targetRepoURL string) string {
	if sourceURL == "" || sourceRepoURL == "" || targetRepoURL == "" {
		return sourceURL
	}

	// Parse the source repo URL to get the base
	srcParsed, err := url.Parse(sourceRepoURL)
	if err != nil {
		return sourceURL
	}
	srcBase := srcParsed.Scheme + "://" + srcParsed.Host

	// Parse the target repo URL to get the base
	tgtParsed, err := url.Parse(targetRepoURL)
	if err != nil {
		return sourceURL
	}
	tgtBase := tgtParsed.Scheme + "://" + tgtParsed.Host

	// If the source URL starts with the source base, replace it with the target base
	if strings.HasPrefix(sourceURL, srcBase) {
		return tgtBase + strings.TrimPrefix(sourceURL, srcBase)
	}

	return sourceURL
}
