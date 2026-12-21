// Copyright 2024 crow Authors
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

package main

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	prometheus_auto "github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/store"
)

// agentMetricLabels identify an agent in the per-agent gauges. The ID is the
// stable key; the name is there for readable alerts, and system tells server-wide
// agents apart from those registered by a user or organization.
var agentMetricLabels = []string{"agent_id", "name", "system"}

// setAgentContactMetrics replaces the per-agent gauges with the given agents, so
// that a deleted agent drops out instead of reporting its last value forever.
// Agents that never connected (or never ran work) are left out of that gauge
// rather than reported at the Unix epoch.
func setAgentContactMetrics(lastContact, lastWork *prometheus.GaugeVec, agents []*model.Agent) {
	lastContact.Reset()
	lastWork.Reset()
	for _, agent := range agents {
		labels := prometheus.Labels{
			"agent_id": strconv.FormatInt(agent.ID, 10),
			"name":     agent.Name,
			"system":   strconv.FormatBool(agent.IsSystemAgent()),
		}
		if agent.LastContact > 0 {
			lastContact.With(labels).Set(float64(agent.LastContact))
		}
		if agent.LastWork > 0 {
			lastWork.With(labels).Set(float64(agent.LastWork))
		}
	}
}

func startMetricsCollector(ctx context.Context, _store store.Store) {
	pendingSteps := prometheus_auto.NewGauge(prometheus.GaugeOpts{
		Namespace: "crow",
		Name:      "pending_steps",
		Help:      "Total number of pending pipeline steps.",
	})
	waitingSteps := prometheus_auto.NewGauge(prometheus.GaugeOpts{
		Namespace: "crow",
		Name:      "waiting_steps",
		Help:      "Total number of pipeline waiting on deps.",
	})
	runningSteps := prometheus_auto.NewGauge(prometheus.GaugeOpts{
		Namespace: "crow",
		Name:      "running_steps",
		Help:      "Total number of running pipeline steps.",
	})
	workers := prometheus_auto.NewGauge(prometheus.GaugeOpts{
		Namespace: "crow",
		Name:      "worker_count",
		Help:      "Total number of workers.",
	})
	pipelines := prometheus_auto.NewGauge(prometheus.GaugeOpts{
		Namespace: "crow",
		Name:      "pipeline_total_count",
		Help:      "Total number of pipelines.",
	})
	users := prometheus_auto.NewGauge(prometheus.GaugeOpts{
		Namespace: "crow",
		Name:      "user_count",
		Help:      "Total number of users.",
	})
	repos := prometheus_auto.NewGauge(prometheus.GaugeOpts{
		Namespace: "crow",
		Name:      "repo_count",
		Help:      "Total number of repos.",
	})
	connectedAgents := prometheus_auto.NewGauge(prometheus.GaugeOpts{
		Namespace: "crow",
		Name:      "connected_agents",
		Help:      "Current number of connected agents.",
	})
	agentLastContact := prometheus_auto.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: "crow",
		Name:      "agent_last_contact_timestamp_seconds",
		Help:      "Unix time at which the agent last contacted the server.",
	}, agentMetricLabels)
	agentLastWork := prometheus_auto.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: "crow",
		Name:      "agent_last_work_timestamp_seconds",
		Help:      "Unix time of the agent's latest workflow activity, updated at most once a minute.",
	}, agentMetricLabels)

	go func() {
		log.Info().Msg("queue metric collector started")

		for {
			stats := server.Config.Services.Queue.Info(ctx)
			pendingSteps.Set(float64(stats.Stats.Pending))
			waitingSteps.Set(float64(stats.Stats.WaitingOnDeps))
			runningSteps.Set(float64(stats.Stats.Running))
			workers.Set(float64(stats.Stats.Workers))

			select {
			case <-ctx.Done():
				log.Info().Msg("queue metric collector stopped")
				return
			case <-time.After(queueInfoRefreshInterval):
			}
		}
	}()
	go func() {
		log.Info().Msg("store metric collector started")

		for {
			repoCount, repoErr := _store.GetRepoCount()
			userCount, userErr := _store.GetUserCount()
			pipelineCount, pipelineErr := _store.GetPipelineCount()
			agents, agentErr := _store.AgentList(nil)
			pipelines.Set(float64(pipelineCount))
			users.Set(float64(userCount))
			repos.Set(float64(repoCount))
			connectedAgents.Set(float64(len(agents)))
			if agentErr == nil {
				setAgentContactMetrics(agentLastContact, agentLastWork, agents)
			}

			if err := errors.Join(repoErr, userErr, pipelineErr, agentErr); err != nil {
				log.Error().Err(err).Msg("could not update store information for metrics")
			}

			select {
			case <-ctx.Done():
				log.Info().Msg("store metric collector stopped")
				return
			case <-time.After(storeInfoRefreshInterval):
			}
		}
	}()
}
