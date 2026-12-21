// Copyright 2022 Woodpecker Authors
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
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/pipeline"
	"codefloe.com/crowci/crow/v7/pipeline/rpc"
	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/queue"
	"codefloe.com/crowci/crow/v7/server/router/middleware/session"
	"codefloe.com/crowci/crow/v7/server/services/agentrestart"
	"codefloe.com/crowci/crow/v7/server/store"
	"codefloe.com/crowci/crow/v7/version"
)

// validateOrgIDs ensures every referenced organization exists.
func validateOrgIDs(s store.Store, orgIDs []int64) error {
	for _, id := range orgIDs {
		if _, err := s.OrgGet(id); err != nil {
			return huma.Error400BadRequest(fmt.Sprintf("organization %d does not exist", id))
		}
	}
	return nil
}

//
// Global Agents.
//

// The org sets are the same when they hold the same ids in any order.
func sameOrgSet(a, b []int64) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(slices.Compact(x), slices.Compact(y))
}

type GetAgentsInput struct {
	PaginationParams
	Search   string `query:"search" doc:"search in name, platform, backend, custom labels, ID"`
	Platform string `query:"platform" doc:"filter by platform"`
	Backend  string `query:"backend" doc:"filter by backend"`
	Sort     string `query:"sort" default:"id" doc:"sort field: id, name, platform, backend, last_contact, capacity"`
	Order    string `query:"order" default:"asc" doc:"sort order: asc or desc"`
}

type GetAgentsOutput struct {
	Body []model.AgentWithStats
}

func GetAgents(ctx context.Context, input *GetAgentsInput) (*GetAgentsOutput, error) {
	c := ginCtx(ctx)
	opts := &model.AgentListOptions{
		ListOptions: model.ListOptions{Page: input.Page, PerPage: input.PerPage},
		Search:      input.Search,
		Platform:    input.Platform,
		Backend:     input.Backend,
		Sort:        input.Sort,
		Order:       input.Order,
	}

	agents, err := store.FromContext(c).AgentList(opts)
	if err != nil {
		return nil, huma.Error500InternalServerError("Error getting agent list", err)
	}

	hosts := loadAgentHosts(c)
	orgs := newAgentOrgNames(c)
	resp := make([]model.AgentWithStats, 0, len(agents))
	for _, agent := range agents {
		if agent == nil {
			continue
		}
		stats := hosts.stats(agent)
		orgs.fill(&stats)
		resp = append(resp, stats)
	}

	return &GetAgentsOutput{Body: resp}, nil
}

type GetAgentInput struct {
	AgentID int64 `path:"agent_id" doc:"the agent's id"`
}

type GetAgentOutput struct {
	Body *model.AgentWithStats
}

func GetAgent(ctx context.Context, input *GetAgentInput) (*GetAgentOutput, error) {
	c := ginCtx(ctx)
	agent, err := store.FromContext(c).AgentFind(input.AgentID)
	if err != nil {
		return nil, dbErr(err)
	}

	stats := loadAgentHosts(c).stats(agent)
	newAgentOrgNames(c).fill(&stats)
	return &GetAgentOutput{Body: &stats}, nil
}

// agentHosts holds what the agents in API responses need to know about their
// hosts. It covers all agents, since an agent's host group, its warning and
// its host's usage depend on the other agents on its machine.
type agentHosts struct {
	running   map[int64]int
	groups    model.HostGroups
	summaries map[string]model.HostSummary
}

// loadAgentHosts indexes the running workflows and host groups. A failed
// agent lookup only drops the host groups and warnings.
func loadAgentHosts(c *gin.Context) agentHosts {
	running := make(map[int64]int)
	for _, task := range server.Config.Services.Queue.Info(c).Running {
		running[task.AgentID]++
	}
	agents, err := store.FromContext(c).AgentList(&model.AgentListOptions{ListOptions: model.ListOptions{All: true}})
	if err != nil {
		log.Error().Err(err).Msg("failed to list agents for host capacity")
	}
	return agentHosts{
		running:   running,
		groups:    model.NewHostGroups(agents),
		summaries: queue.HostSummaries(agents, running),
	}
}

// stats returns the agent with its running workflows and its host.
func (h agentHosts) stats(agent *model.Agent) model.AgentWithStats {
	stats := model.AgentWithStats{
		Agent:               *agent,
		RunningWorkflows:    h.running[agent.ID],
		HostCapacityWarning: h.groups.Warning(agent),
	}
	// An agent that does not see its machine's host file still runs on that
	// host, so it shows the host's usage.
	key := h.groups.Key(agent)
	if key == "" {
		key = h.groups.Missed(agent)
	}
	if summary, ok := h.summaries[key]; ok && key != "" {
		summary.ID = hostSummaryID(key)
		stats.Host = &summary
	}
	return stats
}

// agentOrgNames names the organizations agents are scoped to, looking each
// one up once per request. Any signed-in user can list agents, so names are
// only handed to users who may read all agents.
type agentOrgNames struct {
	store   store.Store
	enabled bool
	orgs    map[int64]*model.Org
}

func newAgentOrgNames(c *gin.Context) *agentOrgNames {
	user := session.User(c)
	return &agentOrgNames{
		store:   store.FromContext(c),
		enabled: user != nil && user.Can(model.PermAgentsRead),
		orgs:    make(map[int64]*model.Org),
	}
}

// fill sets the names of the agent's organizations. An organization that
// cannot be found is left out, so the client falls back to its id.
func (n *agentOrgNames) fill(stats *model.AgentWithStats) {
	if !n.enabled {
		return
	}
	for _, id := range stats.OrgIDs {
		org, ok := n.orgs[id]
		if !ok {
			var err error
			if org, err = n.store.OrgGet(id); err != nil {
				log.Debug().Err(err).Int64("org_id", id).Msg("failed to name an agent's organization")
				org = nil
			}
			n.orgs[id] = org
		}
		if org != nil {
			stats.Orgs = append(stats.Orgs, model.AgentOrg{ID: org.ID, Name: org.Name, IsUser: org.IsUser})
		}
	}
}

// hostSummaryID turns a host group key into an opaque id, keeping the
// machine id in the key out of API responses.
func hostSummaryID(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:8])
}

type GetAgentHostsInput struct {
	Search   string `query:"search" doc:"search in name, platform, backend, custom labels, ID"`
	Platform string `query:"platform" doc:"filter by platform"`
	Backend  string `query:"backend" doc:"filter by backend"`
	Sort     string `query:"sort" default:"id" doc:"sort field within each host: id, name, platform, backend, last_contact, capacity"`
	Order    string `query:"order" default:"asc" doc:"sort order: asc or desc"`
}

type GetAgentHostsOutput struct {
	Body model.AgentHosts
}

// GetAgentHosts lists the agents grouped by the host budget they share. It is
// not paginated, so a host's agents are never split across pages. Filters
// select the agents listed; a host's usage always covers all its agents.
func GetAgentHosts(ctx context.Context, input *GetAgentHostsInput) (*GetAgentHostsOutput, error) {
	c := ginCtx(ctx)
	agents, err := store.FromContext(c).AgentList(&model.AgentListOptions{
		ListOptions: model.ListOptions{All: true},
		Search:      input.Search,
		Platform:    input.Platform,
		Backend:     input.Backend,
		Sort:        input.Sort,
		Order:       input.Order,
	})
	if err != nil {
		return nil, huma.Error500InternalServerError("Error getting agent list", err)
	}

	hosts := loadAgentHosts(c)
	orgs := newAgentOrgNames(c)
	body := model.AgentHosts{Hosts: []*model.AgentHost{}, Unshared: []model.AgentWithStats{}}
	byID := make(map[string]*model.AgentHost)
	for _, agent := range agents {
		if agent == nil {
			continue
		}
		stats := hosts.stats(agent)
		orgs.fill(&stats)
		if stats.Host == nil {
			body.Unshared = append(body.Unshared, stats)
			continue
		}
		host := byID[stats.Host.ID]
		if host == nil {
			host = &model.AgentHost{HostSummary: *stats.Host}
			byID[stats.Host.ID] = host
			body.Hosts = append(body.Hosts, host)
		}
		host.Members = append(host.Members, stats)
	}
	slices.SortStableFunc(body.Hosts, func(a, b *model.AgentHost) int {
		return strings.Compare(a.Name, b.Name)
	})
	return &GetAgentHostsOutput{Body: body}, nil
}

type GetAgentTasksInput struct {
	AgentID int64 `path:"agent_id" doc:"the agent's id"`
}

type GetAgentTasksOutput struct {
	Body []model.QueueTask
}

func GetAgentTasks(ctx context.Context, input *GetAgentTasksInput) (*GetAgentTasksOutput, error) {
	c := ginCtx(ctx)
	_store := store.FromContext(c)
	agent, err := _store.AgentFind(input.AgentID)
	if err != nil {
		return nil, dbErr(err)
	}

	var running []*model.Task
	info := server.Config.Services.Queue.Info(c)
	for _, task := range info.Running {
		if task.AgentID == agent.ID {
			running = append(running, task)
		}
	}

	// running tasks are never stuck, so no classifier is needed
	enrich := queueTaskEnricher{
		store:      _store,
		agentNames: map[int64]string{agent.ID: agent.Name},
		pipelines:  loadQueuePipelines(_store, running),
	}

	return &GetAgentTasksOutput{Body: enrich.tasks(running, false)}, nil
}

type GetAgentWorkflowsInput struct {
	PaginationParams
	AgentID int64 `path:"agent_id" doc:"the agent's id"`
}

type GetAgentWorkflowsOutput struct {
	Body []*model.AgentWorkflow
}

// GetAgentWorkflows returns the historic workflows processed by an agent,
// most recently finished first, paginated.
func GetAgentWorkflows(ctx context.Context, input *GetAgentWorkflowsInput) (*GetAgentWorkflowsOutput, error) {
	c := ginCtx(ctx)
	_store := store.FromContext(c)
	agent, err := _store.AgentFind(input.AgentID)
	if err != nil {
		return nil, dbErr(err)
	}

	workflows, err := _store.WorkflowListByAgent(agent.ID, &model.ListOptions{
		Page:    input.Page,
		PerPage: input.PerPage,
	})
	if err != nil {
		return nil, huma.Error500InternalServerError("error getting agent workflows", err)
	}

	return &GetAgentWorkflowsOutput{Body: workflows}, nil
}

type PatchAgentBody struct {
	Name       string   `json:"name" doc:"name of the agent"`
	NoSchedule bool     `json:"no_schedule" doc:"disable scheduling for this agent"`
	Priority   int32    `json:"priority" doc:"agent priority"`
	OrgIDs     *[]int64 `json:"org_ids,omitempty" doc:"organizations this agent is scoped to; empty means global. Changing them requires agents:register; ignored on org-scoped patch"`
}

type PatchAgentInput struct {
	AgentID int64 `path:"agent_id" doc:"the agent's id"`
	Body    PatchAgentBody
}

type PatchAgentOutput struct {
	Body *model.Agent
}

func PatchAgent(ctx context.Context, input *PatchAgentInput) (*PatchAgentOutput, error) {
	c := ginCtx(ctx)
	_store := store.FromContext(c)
	agent, err := _store.AgentFind(input.AgentID)
	if err != nil {
		return nil, dbErr(err)
	}

	agent.Name = input.Body.Name
	agent.NoSchedule = input.Body.NoSchedule
	if input.Body.Priority >= 0 {
		agent.Priority = input.Body.Priority
	}
	if input.Body.OrgIDs != nil && !sameOrgSet(agent.OrgIDs, *input.Body.OrgIDs) {
		// Changing the org scope can turn an agent global, so it needs the
		// same permission as registering one.
		if !session.User(c).Can(model.PermAgentsRegister) {
			return nil, huma.Error403Forbidden("changing an agent's organizations requires the agents:register permission")
		}
		if err := validateOrgIDs(_store, *input.Body.OrgIDs); err != nil {
			return nil, err
		}
		agent.OrgIDs = *input.Body.OrgIDs
	}

	if err = _store.AgentUpdate(agent); err != nil {
		return nil, huma.Error409Conflict("conflict updating agent")
	}
	// Kick the waiting polls only once the drain is stored, or a poll the
	// agent opens again in between still sees it as schedulable.
	if agent.NoSchedule {
		server.Config.Services.Queue.KickAgentWorkers(agent.ID)
	}

	return &PatchAgentOutput{Body: agent}, nil
}

type PostAgentBody struct {
	RetireOnExit bool `json:"retire_on_exit,omitempty" doc:"permanently retire this disposable worker when its workflow lifetime budget is exhausted"`
	// MaxLifetimeWorkflows is enforced by the server, unlike the agent's own
	// CROW_AGENT_MAX_LIFETIME_WORKFLOWS, so it also binds a copied token.
	MaxLifetimeWorkflows int64             `json:"max_lifetime_workflows,omitempty" minimum:"0" doc:"number of workflows the server hands this agent over its lifetime; 0 means no limit"`
	Name                 string            `json:"name" minLength:"1" doc:"name of the agent"`
	NoSchedule           bool              `json:"no_schedule,omitempty" doc:"disable scheduling for this agent"`
	Priority             int32             `json:"priority,omitempty" doc:"agent priority"`
	CustomLabels         map[string]string `json:"custom_labels,omitempty" doc:"custom labels for the agent"`
	OrgIDs               []int64           `json:"org_ids,omitempty" doc:"organizations this agent is scoped to; empty means global"`
}

type PostAgentInput struct {
	Body PostAgentBody
}

type PostAgentOutput struct {
	Body *model.AgentWithToken
}

func PostAgent(ctx context.Context, input *PostAgentInput) (*PostAgentOutput, error) {
	c := ginCtx(ctx)
	if err := validateCustomLabels(input.Body.CustomLabels); err != nil {
		return nil, err
	}
	user := session.User(c)
	_store := store.FromContext(c)

	if err := validateOrgIDs(_store, input.Body.OrgIDs); err != nil {
		return nil, err
	}

	agent := &model.Agent{
		Name:                 input.Body.Name,
		RetireOnExit:         input.Body.RetireOnExit,
		MaxLifetimeWorkflows: input.Body.MaxLifetimeWorkflows,
		OwnerID:              user.ID,
		OrgIDs:               input.Body.OrgIDs,
		NoSchedule:           input.Body.NoSchedule,
		Priority:             input.Body.Priority,
		CustomLabels:         input.Body.CustomLabels,
		Token:                model.GenerateNewAgentToken(),
	}
	if err := _store.AgentCreate(agent); err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	// Return the token only on creation.
	return &PostAgentOutput{Body: &model.AgentWithToken{
		Agent: *agent,
		Token: agent.Token,
	}}, nil
}

type AgentRestartInput struct {
	AgentID int64 `path:"agent_id" doc:"the agent's id"`
}

// PostAgentRestart asks an agent to restart onto a newer release. The server
// stops handing the agent work at once, the agent finishes its running
// workflows, exits, and its supervisor starts it again. The request is cleared
// when the agent registers again.
func PostAgentRestart(ctx context.Context, input *AgentRestartInput) (*PatchAgentOutput, error) {
	return setAgentRestartRequested(ctx, input.AgentID, true)
}

// DeleteAgentRestart withdraws a restart request the agent has not acted on yet.
func DeleteAgentRestart(ctx context.Context, input *AgentRestartInput) (*PatchAgentOutput, error) {
	return setAgentRestartRequested(ctx, input.AgentID, false)
}

func setAgentRestartRequested(ctx context.Context, agentID int64, requested bool) (*PatchAgentOutput, error) {
	c := ginCtx(ctx)
	_store := store.FromContext(c)
	agent, err := _store.AgentFind(agentID)
	if err != nil {
		return nil, dbErr(err)
	}

	if requested && agent.Retired {
		return nil, huma.Error409Conflict("the agent is permanently retired; create a new agent instead")
	}
	if requested && !agentrestart.AcceptsRestart(agent, server.Config.Agent.RestartByDefault) {
		return nil, huma.Error409Conflict(restartNotAcceptedMessage(agent))
	}

	if err := _store.AgentSetRestartRequested(agent.ID, requested); err != nil {
		return nil, huma.Error500InternalServerError("Error updating agent", err)
	}
	agent.RestartRequested = requested
	agent.RestartQueued = false
	if requested {
		// Release the agent's waiting polls so none of them picks up new work.
		server.Config.Services.Queue.KickAgentWorkers(agent.ID)
	}

	return &PatchAgentOutput{Body: agent}, nil
}

// restartNotAcceptedMessage tells the admin where restarts are switched on for
// an agent that does not accept them.
func restartNotAcceptedMessage(agent *model.Agent) string {
	switch agent.RemoteUpdate {
	case rpc.RemoteUpdateOff:
		return "the agent opted out of restart requests with CROW_AGENT_REMOTE_UPDATE=off"
	case rpc.RemoteUpdateDefault:
		return "the agent follows the server default, set CROW_AGENT_REMOTE_UPDATE_DEFAULT=restart on the server or CROW_AGENT_REMOTE_UPDATE=restart on the agent to allow restarts"
	default:
		return "the agent does not accept restart requests, set CROW_AGENT_REMOTE_UPDATE=restart on the agent to allow them"
	}
}

type PostAgentRestartsOutput struct {
	Body struct {
		Queued int `json:"queued" doc:"number of agents queued for a restart"`
	}
}

// PostAgentRestarts queues a restart for every agent that accepts restart
// requests and runs a release other than the server's. The queued agents
// restart a few at a time, limited by CROW_AGENT_AUTO_RESTART_MAX_PARALLEL, so
// the instance keeps capacity while they update.
func PostAgentRestarts(ctx context.Context, _ *struct{}) (*PostAgentRestartsOutput, error) {
	c := ginCtx(ctx)
	_store := store.FromContext(c)
	agents, err := _store.AgentList(&model.AgentListOptions{ListOptions: model.ListOptions{All: true}})
	if err != nil {
		return nil, huma.Error500InternalServerError("Error listing agents", err)
	}

	out := &PostAgentRestartsOutput{}
	serverVersion := version.String()
	for _, agent := range agents {
		if agent.Retired || !agentrestart.AcceptsRestart(agent, server.Config.Agent.RestartByDefault) ||
			agent.RestartRequested || agent.RestartQueued ||
			!agentrestart.ReleaseDiffers(agent, serverVersion) {
			continue
		}
		if err := _store.AgentQueueRestart(agent.ID); err != nil {
			return nil, huma.Error500InternalServerError("Error queueing agent restart", err)
		}
		out.Body.Queued++
	}
	return out, nil
}

type DeleteAgentInput struct {
	AgentID int64 `path:"agent_id" doc:"the agent's id"`
}

func DeleteAgent(ctx context.Context, input *DeleteAgentInput) (*struct{}, error) {
	c := ginCtx(ctx)
	_store := store.FromContext(c)

	agent, err := _store.AgentFind(input.AgentID)
	if err != nil {
		return nil, dbErr(err)
	}

	info := server.Config.Services.Queue.Info(c)
	for _, task := range info.Running {
		if task.AgentID == agent.ID {
			return nil, huma.Error409Conflict("Agent has running tasks")
		}
	}

	if err = _store.AgentDelete(agent); err != nil {
		return nil, huma.Error500InternalServerError("Error deleting agent", err)
	}
	// Kick the waiting polls only once the agent is gone, so a poll it opens
	// again cannot find it.
	server.Config.Services.Queue.KickAgentWorkers(agent.ID)
	return nil, nil
}

//
// Org/User Agents.
//

type PostOrgAgentInput struct {
	OrgID int64 `path:"org_id" doc:"the organization's id"`
	Body  PostAgentBody
}

func PostOrgAgent(ctx context.Context, input *PostOrgAgentInput) (*PostAgentOutput, error) {
	c := ginCtx(ctx)
	if err := validateCustomLabels(input.Body.CustomLabels); err != nil {
		return nil, err
	}
	user := session.User(c)

	agent := &model.Agent{
		Name:                 input.Body.Name,
		RetireOnExit:         input.Body.RetireOnExit,
		MaxLifetimeWorkflows: input.Body.MaxLifetimeWorkflows,
		OwnerID:              user.ID,
		OrgIDs:               model.JSONSliceInt64{input.OrgID},
		NoSchedule:           input.Body.NoSchedule,
		Priority:             input.Body.Priority,
		CustomLabels:         input.Body.CustomLabels,
		Token:                model.GenerateNewAgentToken(),
	}

	if err := store.FromContext(c).AgentCreate(agent); err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}

	// Return the token only on creation.
	return &PostAgentOutput{Body: &model.AgentWithToken{
		Agent: *agent,
		Token: agent.Token,
	}}, nil
}

type GetOrgAgentsInput struct {
	PaginationParams
	OrgID int64 `path:"org_id" doc:"the organization's id"`
}

func GetOrgAgents(ctx context.Context, input *GetOrgAgentsInput) (*GetAgentsOutput, error) {
	c := ginCtx(ctx)
	org := session.Org(c)

	agents, err := store.FromContext(c).AgentListForOrg(org.ID, &model.ListOptions{
		Page:    input.Page,
		PerPage: input.PerPage,
	})
	if err != nil {
		return nil, huma.Error500InternalServerError("Error getting agent list", err)
	}

	hosts := loadAgentHosts(c)
	resp := make([]model.AgentWithStats, 0, len(agents))
	for _, agent := range agents {
		if agent == nil {
			continue
		}
		resp = append(resp, hosts.stats(agent))
	}

	return &GetAgentsOutput{Body: resp}, nil
}

type PatchOrgAgentInput struct {
	OrgID   int64 `path:"org_id" doc:"the organization's id"`
	AgentID int64 `path:"agent_id" doc:"the agent's id"`
	Body    PatchAgentBody
}

func PatchOrgAgent(ctx context.Context, input *PatchOrgAgentInput) (*PatchAgentOutput, error) {
	c := ginCtx(ctx)
	_store := store.FromContext(c)
	org := session.Org(c)

	agent, err := _store.AgentFind(input.AgentID)
	if err != nil {
		return nil, huma.Error404NotFound("Agent not found")
	}

	if !slices.Contains(agent.OrgIDs, org.ID) {
		return nil, huma.Error400BadRequest("Agent does not belong to this organization")
	}

	agent.Name = input.Body.Name
	agent.NoSchedule = input.Body.NoSchedule
	if input.Body.Priority >= 0 {
		agent.Priority = input.Body.Priority
	}
	if err := _store.AgentUpdate(agent); err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	// Kick the waiting polls only once the drain is stored, see PatchAgent.
	if agent.NoSchedule {
		server.Config.Services.Queue.KickAgentWorkers(agent.ID)
	}

	return &PatchAgentOutput{Body: agent}, nil
}

type DeleteOrgAgentInput struct {
	OrgID   int64 `path:"org_id" doc:"the organization's id"`
	AgentID int64 `path:"agent_id" doc:"the agent's id"`
}

func DeleteOrgAgent(ctx context.Context, input *DeleteOrgAgentInput) (*struct{}, error) {
	c := ginCtx(ctx)
	_store := store.FromContext(c)
	org := session.Org(c)

	agent, err := _store.AgentFind(input.AgentID)
	if err != nil {
		return nil, huma.Error404NotFound("Agent not found")
	}

	if !slices.Contains(agent.OrgIDs, org.ID) {
		return nil, huma.Error400BadRequest("Agent does not belong to this organization")
	}

	info := server.Config.Services.Queue.Info(c)
	for _, task := range info.Running {
		if task.AgentID == agent.ID {
			return nil, huma.Error409Conflict("Agent has running tasks")
		}
	}

	// De-scope: drop this org from the agent. Keep the agent alive if other
	// orgs still use it; only delete when this was its sole scope.
	remaining := slices.DeleteFunc(slices.Clone(agent.OrgIDs), func(id int64) bool {
		return id == org.ID
	})
	if len(remaining) > 0 {
		agent.OrgIDs = remaining
		if err := _store.AgentUpdate(agent); err != nil {
			return nil, huma.Error500InternalServerError(err.Error())
		}
		return nil, nil
	}

	if err := _store.AgentDelete(agent); err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	// Kick the waiting polls only once the agent is gone, see DeleteAgent.
	server.Config.Services.Queue.KickAgentWorkers(agent.ID)

	return nil, nil
}

// The validateCustomLabels check rejects custom labels with the reserved
// crowci/ prefix, which the server uses for task metadata and agent scoping.
func validateCustomLabels(labels map[string]string) error {
	if _, dropped := model.StripReservedAgentLabels(labels); len(dropped) > 0 {
		return huma.Error422UnprocessableEntity(fmt.Sprintf("custom labels must not use the reserved %s/ prefix: %s",
			pipeline.InternalLabelPrefix, strings.Join(dropped, ", ")))
	}
	return nil
}
