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

package api

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/pipeline/frontend/metadata"
	"codefloe.com/crowci/crow/v7/pipeline/frontend/yaml"
	"codefloe.com/crowci/crow/v7/pipeline/frontend/yaml/constraint"
	"codefloe.com/crowci/crow/v7/server"
	forge_types "codefloe.com/crowci/crow/v7/server/forge/types"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/pipeline/stepbuilder"
	"codefloe.com/crowci/crow/v7/server/router/middleware/session"
	"codefloe.com/crowci/crow/v7/server/store"
)

// DeployWorkflow is a workflow of the pipeline's config that runs on a
// deployment, with the variables it reads.
type DeployWorkflow struct {
	Name      string                `json:"name"`
	Variables []yaml.ManualVariable `json:"variables,omitempty"`
	// Approval is set when the workflow waits for an approval gate.
	Approval *DeployApproval `json:"approval,omitempty"`
}

// DeployApproval is a workflow's approval gate. Without users and teams,
// anyone with push access may approve.
type DeployApproval struct {
	Users   []string `json:"users,omitempty"`
	Teams   []string `json:"teams,omitempty"`
	Timeout string   `json:"timeout,omitempty"`
}

// DeployOptions lists what the pipeline's config files declare for
// deployments: the targets and tasks the `when` filters name, and the
// workflows that run with their variables.
type DeployOptions struct {
	// Environments are the deploy targets named literally in `when.environment`.
	Environments []string `json:"environments"`
	// EnvironmentPatterns are glob patterns from `when.environment`.
	EnvironmentPatterns []string `json:"environment_patterns,omitempty"`
	// AnyEnvironment is set when a workflow runs on a deployment to any target.
	AnyEnvironment bool `json:"any_environment"`
	// Tasks are the tasks named literally in `when.task` by the workflows that
	// run for the selected environment, or by all of them without one.
	Tasks []string `json:"tasks"`
	// Workflows run for the selected environment and task, or on any
	// deployment without an environment.
	Workflows []DeployWorkflow `json:"workflows"`
}

type GetPipelineDeployOptionsInput struct {
	RepoID      int64  `path:"repo_id" doc:"the repository id"`
	Number      int64  `path:"number" doc:"the number of the pipeline to deploy"`
	Environment string `query:"environment" doc:"the deploy target to list the running workflows for"`
	Task        string `query:"task" doc:"the deploy task to list the running workflows for"`
}

type GetPipelineDeployOptionsOutput struct {
	Body DeployOptions
}

// GetPipelineDeployOptions lists the deploy targets, tasks, workflows and
// variables that the pipeline's config files declare.
func GetPipelineDeployOptions(ctx context.Context, input *GetPipelineDeployOptionsInput) (*GetPipelineDeployOptionsOutput, error) {
	c := ginCtx(ctx)
	_store := store.FromContext(c)
	repo := session.Repo(c)

	pl, err := _store.GetPipelineNumber(repo, input.Number)
	if err != nil {
		return nil, dbErr(err)
	}

	workflows, err := loadDeployWorkflows(_store, repo, pl)
	if err != nil {
		return nil, err
	}

	return &GetPipelineDeployOptionsOutput{Body: deployOptions(workflows, repo, pl, input.Environment, input.Task)}, nil
}

// deployWorkflow is a parsed workflow config with what a deploy needs from it.
type deployWorkflow struct {
	name      string
	when      constraint.When
	stepWhens []constraint.When
	variables []yaml.ManualVariable
	declared  map[string]yaml.Variable
	approval  *DeployApproval
}

// loadDeployWorkflows parses the config files that pl ran with, which a
// deployment of pl runs with too.
func loadDeployWorkflows(_store store.Store, repo *model.Repo, pl *model.Pipeline) ([]*deployWorkflow, error) {
	configs, err := _store.ConfigsForPipeline(pl.ID)
	if err != nil {
		return nil, dbErr(err)
	}

	files := make([]*forge_types.FileMeta, 0, len(configs))
	for _, config := range configs {
		if config.IsGenerated() {
			continue
		}
		files = append(files, &forge_types.FileMeta{Name: config.Name, Data: config.Data})
	}

	if slices.ContainsFunc(files, func(f *forge_types.FileMeta) bool { return strings.HasSuffix(f.Name, ".jsonnet") }) {
		forge, err := server.Config.Services.Manager.ForgeFromRepo(repo)
		if err != nil {
			return nil, huma.Error500InternalServerError("cannot get forge from repo", err)
		}
		files, err = preprocessJsonnetConfigs(files, repo, pl, forge)
		if err != nil {
			return nil, huma.Error500InternalServerError("Error preprocessing Jsonnet configs: " + err.Error())
		}
	}

	return parseDeployWorkflows(files), nil
}

// parseDeployWorkflows parses config files, skipping the ones that do not parse.
func parseDeployWorkflows(files []*forge_types.FileMeta) []*deployWorkflow {
	workflows := make([]*deployWorkflow, 0, len(files))
	for _, file := range files {
		parsed, err := yaml.ParseBytes(file.Data)
		if err != nil {
			log.Debug().Err(err).Str("file", file.Name).Msg("cannot parse config for deploy options")
			continue
		}
		wf := &deployWorkflow{name: parsed.Name, when: parsed.When}
		if wf.name == "" {
			wf.name = stepbuilder.SanitizePath(file.Name)
		}
		if parsed.Approval != nil && parsed.Approval.Required {
			wf.approval = &DeployApproval{Timeout: parsed.Approval.Timeout}
			if parsed.Approval.Approvers != nil {
				wf.approval.Users = parsed.Approval.Approvers.Users
				wf.approval.Teams = parsed.Approval.Approvers.Teams
			}
		}
		for _, step := range parsed.Steps.ContainerList {
			wf.stepWhens = append(wf.stepWhens, step.When)
		}
		if wf.variables, err = yaml.ExtractManualVariables(file.Data); err != nil {
			log.Debug().Err(err).Str("file", file.Name).Msg("cannot extract variables for deploy options")
		}
		if wf.declared, err = yaml.ParseVariableDefs(file.Data); err != nil {
			log.Debug().Err(err).Str("file", file.Name).Msg("cannot parse declared variables for deploy options")
		}
		workflows = append(workflows, wf)
	}
	return workflows
}

// deployConstraints returns the constraints of when that can match a
// deployment. An empty when matches every event.
func deployConstraints(when constraint.When) []constraint.Constraint {
	if when.IsEmpty() {
		return []constraint.Constraint{{}}
	}
	var result []constraint.Constraint
	for _, c := range when.Constraints {
		if len(c.Event) == 0 || slices.Contains(c.Event, string(model.EventDeploy)) {
			result = append(result, c)
		}
	}
	return result
}

// runsOnDeploy reports whether the workflow runs on some deployment.
func (wf *deployWorkflow) runsOnDeploy() bool {
	return len(deployConstraints(wf.when)) > 0
}

// matches reports whether the workflow may run for m. Filters that depend on
// the agent or on variables (platform, evaluate) are left out, so a false
// result means the workflow does not run. With anyTask, the task filter is
// left out too.
func (wf *deployWorkflow) matches(m metadata.Metadata, anyTask bool) bool {
	constraints := deployConstraints(wf.when)
	for _, c := range constraints {
		c.Platform = constraint.List{}
		c.Evaluate = ""
		if anyTask {
			c.Task = constraint.List{}
		}
		match, err := c.Match(m, true, nil)
		if err != nil || match {
			return true
		}
	}
	return false
}

// isGlob reports whether pattern holds a doublestar wildcard.
func isGlob(pattern string) bool {
	return strings.ContainsAny(pattern, `*?[{\`)
}

// addUnique appends v to list unless it is there already.
func addUnique(list []string, v string) []string {
	if v == "" || slices.Contains(list, v) {
		return list
	}
	return append(list, v)
}

// deployMetadata is the metadata a deployment of pl to environment runs with.
func deployMetadata(repo *model.Repo, pl *model.Pipeline, environment, task string) metadata.Metadata {
	deploy := *pl
	deploy.Event = model.EventDeploy
	deploy.DeployTo = environment
	deploy.DeployTask = task
	return stepbuilder.MetadataFromStruct(nil, repo, &deploy, nil, &model.Workflow{}, server.Config.Server.Host)
}

// deployOptions collects what workflows declare for deployments. With an
// environment, tasks and workflows are limited to those that run for it.
func deployOptions(workflows []*deployWorkflow, repo *model.Repo, pl *model.Pipeline, environment, task string) DeployOptions {
	opts := DeployOptions{Environments: []string{}, Tasks: []string{}, Workflows: []DeployWorkflow{}}

	for _, wf := range workflows {
		constraints := deployConstraints(wf.when)
		for _, c := range constraints {
			if len(c.Environment.Include) == 0 {
				opts.AnyEnvironment = true
			}
			for _, env := range c.Environment.Include {
				if isGlob(env) {
					opts.EnvironmentPatterns = addUnique(opts.EnvironmentPatterns, env)
				} else {
					opts.Environments = addUnique(opts.Environments, env)
				}
			}
		}
		if len(constraints) == 0 {
			continue
		}
		// Steps can pick environments within a workflow that runs for several.
		for _, stepWhen := range wf.stepWhens {
			for _, c := range deployConstraints(stepWhen) {
				for _, env := range c.Environment.Include {
					if !isGlob(env) {
						opts.Environments = addUnique(opts.Environments, env)
					}
				}
			}
		}
	}

	envMeta := deployMetadata(repo, pl, environment, "")
	runMeta := deployMetadata(repo, pl, environment, task)
	for _, wf := range workflows {
		if !wf.runsOnDeploy() {
			continue
		}
		if environment != "" && !wf.matches(envMeta, true) {
			continue
		}
		for _, when := range append([]constraint.When{wf.when}, wf.stepWhens...) {
			for _, c := range deployConstraints(when) {
				if environment != "" && !c.Environment.Match(environment) {
					continue
				}
				for _, t := range c.Task.Include {
					if !isGlob(t) {
						opts.Tasks = addUnique(opts.Tasks, t)
					}
				}
			}
		}
		if environment != "" && !wf.matches(runMeta, false) {
			continue
		}
		opts.Workflows = append(opts.Workflows, DeployWorkflow{Name: wf.name, Variables: wf.variables, Approval: wf.approval})
	}

	slices.Sort(opts.Environments)
	slices.Sort(opts.EnvironmentPatterns)
	slices.Sort(opts.Tasks)
	return opts
}

// validateDeploy rejects a new deployment of pl that no workflow runs for, or
// whose variables break a declaration of a workflow that runs.
func validateDeploy(workflows []*deployWorkflow, repo *model.Repo, pl *model.Pipeline, environment, task string, variables map[string]string) error {
	if !slices.ContainsFunc(workflows, (*deployWorkflow).runsOnDeploy) {
		// The config files say nothing about deployments; leave the decision
		// to the pipeline filters as before.
		return nil
	}

	m := deployMetadata(repo, pl, environment, task)
	var running []*deployWorkflow
	for _, wf := range workflows {
		if wf.runsOnDeploy() && wf.matches(m, false) {
			running = append(running, wf)
		}
	}
	if len(running) == 0 {
		opts := deployOptions(workflows, repo, pl, "", "")
		target := fmt.Sprintf("deploy target %q", environment)
		if task != "" {
			target += fmt.Sprintf(" with task %q", task)
		}
		msg := "no workflow runs for " + target
		if known := slices.Concat(opts.Environments, opts.EnvironmentPatterns); len(known) > 0 {
			msg += "; the config declares: " + strings.Join(known, ", ")
		}
		return huma.Error400BadRequest(msg)
	}

	// Only declared variables are checked: variables a step reads from its
	// environment are not declared and stay allowed.
	declared := map[string][]yaml.ManualVariable{}
	for _, wf := range running {
		for name, def := range wf.declared {
			declared[name] = append(declared[name], yaml.ManualVariable{
				Name:     name,
				Options:  def.Options,
				Required: def.Required,
				Pattern:  def.Pattern,
			})
		}
	}
	submitted := map[string]string{}
	for name, value := range variables {
		if _, ok := declared[name]; ok {
			submitted[name] = value
		}
	}
	if err := validateManualVariables(submitted, declared); err != nil {
		return huma.Error400BadRequest(err.Error())
	}
	return nil
}
