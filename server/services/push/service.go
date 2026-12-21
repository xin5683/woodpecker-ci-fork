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

// Package push sends push notifications to the Crow mobile app through a push
// relay, which forwards them to Apple Push Notification service. The relay
// lives in crowci/mobile and holds only the APNs key.
package push

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/server/authz"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/services"
	"codefloe.com/crowci/crow/v7/server/store"
)

const (
	defaultWorkers   = 4
	defaultQueueSize = 256
	// One event, finding its recipients and sending to their devices, may take this long.
	jobTimeout = 2 * time.Minute

	// The relay refuses longer titles and bodies, so they are cut to these rune counts.
	maxTitle = 120
	maxBody  = 240
)

// Config configures a Service.
type Config struct {
	// RelayURL is the base URL of the push relay.
	RelayURL string
	// ServerHost is the public URL of the Crow server, used for pipeline links.
	ServerHost string
	// Manager resolves the forge of a repository for team-based approval gates.
	Manager services.Manager
	// Workers is the number of events sent at once; zero uses 4.
	Workers int
	// QueueSize is the number of events that may wait; zero uses 256.
	// An event that finds the queue full is dropped with a warning.
	QueueSize int
}

// Service sends push notifications in the background. Its methods never
// block: events go to a bounded queue served by a fixed number of workers.
// A nil *Service is valid and sends nothing.
type Service struct {
	store      store.Store
	client     *Client
	serverHost string
	manager    services.Manager

	mu     sync.RWMutex
	closed bool
	jobs   chan func(context.Context)
	wg     sync.WaitGroup
}

// New creates a service and starts its workers. Canceling ctx aborts the
// sends in progress; Close stops the workers.
func New(ctx context.Context, s store.Store, cfg Config) *Service {
	workers, size := cfg.Workers, cfg.QueueSize
	if workers <= 0 {
		workers = defaultWorkers
	}
	if size <= 0 {
		size = defaultQueueSize
	}
	svc := &Service{
		store:      s,
		client:     NewClient(cfg.RelayURL),
		serverHost: strings.TrimRight(cfg.ServerHost, "/"),
		manager:    cfg.Manager,
		jobs:       make(chan func(context.Context), size),
	}
	svc.wg.Add(workers)
	for range workers {
		go svc.work(ctx)
	}
	return svc
}

func (s *Service) work(ctx context.Context) {
	defer s.wg.Done()
	for job := range s.jobs {
		jobCtx, cancel := context.WithTimeout(ctx, jobTimeout)
		job(jobCtx)
		cancel()
	}
}

// Close stops accepting events and waits until the queued ones are sent.
func (s *Service) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		close(s.jobs)
	}
	s.mu.Unlock()
	s.wg.Wait()
}

// enqueue hands a job to the workers without blocking.
func (s *Service) enqueue(job func(context.Context)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return
	}
	select {
	case s.jobs <- job:
	default:
		log.Warn().Msg("push: queue is full, dropping a notification")
	}
}

// WorkflowApprovalWaiting announces a workflow approval gate that just became
// pending to the users who may decide it, the same users that list it in
// GET /api/v1/user/approvals/pending.
func (s *Service) WorkflowApprovalWaiting(wf *model.Workflow) {
	if s == nil || wf == nil {
		return
	}
	gate := *wf
	s.enqueue(func(ctx context.Context) {
		pipeline, err := s.store.GetPipeline(gate.PipelineID)
		if err != nil {
			log.Warn().Err(err).Int64("workflow_id", gate.ID).Msg("push: loading pipeline of approval gate failed")
			return
		}
		repo, err := s.store.GetRepo(pipeline.RepoID)
		if err != nil {
			log.Warn().Err(err).Int64("pipeline_id", pipeline.ID).Msg("push: loading repo of approval gate failed")
			return
		}
		users := s.Approvers(ctx, repo, &gate)
		s.sendToUsers(ctx, users, s.message(KindApproval, "Approval needed: "+gate.Name, repo, pipeline))
	})
}

// PipelineApprovalWaiting announces a pipeline that waits for approval as a
// whole, for example a pull request from a fork, to the users who may approve
// it: instance admins and users with push access to the repository.
func (s *Service) PipelineApprovalWaiting(repo *model.Repo, pipeline *model.Pipeline) {
	if s == nil || repo == nil || pipeline == nil {
		return
	}
	r, p := *repo, *pipeline
	s.enqueue(func(ctx context.Context) {
		// A workflow without approver lists stands for the repository's push permission.
		users := s.Approvers(ctx, &r, &model.Workflow{PipelineID: p.ID})
		s.sendToUsers(ctx, users, s.message(KindApproval, "Approval needed: "+pipelineSubject(&p), &r, &p))
	})
}

// PipelineFailed announces a failed pipeline to the given users, the watchers
// of its branch or other watch key.
func (s *Service) PipelineFailed(repo *model.Repo, pipeline *model.Pipeline, userIDs []int64) {
	if s == nil || repo == nil || pipeline == nil || len(userIDs) == 0 {
		return
	}
	r, p, users := *repo, *pipeline, append([]int64(nil), userIDs...)
	s.enqueue(func(ctx context.Context) {
		s.sendToUsers(ctx, users, s.message(KindFailure, "Pipeline failed: "+failureSubject(&p), &r, &p))
	})
}

// Approvers returns the users with a push device that may decide the gate,
// using the same check as GET /api/v1/user/approvals/pending.
func (s *Service) Approvers(ctx context.Context, repo *model.Repo, wf *model.Workflow) []int64 {
	ids, err := s.store.PushDeviceUserIDs()
	if err != nil {
		log.Warn().Err(err).Msg("push: listing users with devices failed")
		return nil
	}
	var out []int64
	for _, id := range ids {
		user, err := s.store.GetUser(id)
		if err != nil || user == nil {
			continue
		}
		ok, _, err := authz.CanApproveWorkflow(ctx, s.store, s.manager, user, wf, repo)
		if err != nil {
			log.Debug().Err(err).Int64("user_id", id).Msg("push: approval permission check failed")
			continue
		}
		if ok {
			out = append(out, id)
		}
	}
	return out
}

// message builds the payload shared by every device of an event.
func (s *Service) message(kind, title string, repo *model.Repo, pipeline *model.Pipeline) Payload {
	sum := sha256.Sum256(fmt.Appendf(nil, "%s\x00%d\x00%d\x00%s", s.serverHost, repo.ID, pipeline.Number, kind))
	return Payload{
		Kind:       kind,
		Title:      truncate(title, maxTitle),
		Body:       truncate(fmt.Sprintf("%s, pipeline #%d", repo.FullName, pipeline.Number), maxBody),
		URL:        fmt.Sprintf("%s/repos/%d/pipeline/%d", s.serverHost, repo.ID, pipeline.Number),
		CollapseID: hex.EncodeToString(sum[:]),
	}
}

// sendToUsers sends the message to every device of the users. A device the
// relay reports as gone is deleted.
func (s *Service) sendToUsers(ctx context.Context, userIDs []int64, msg Payload) {
	for _, id := range userIDs {
		devices, err := s.store.PushDeviceListByUser(id)
		if err != nil {
			log.Warn().Err(err).Int64("user_id", id).Msg("push: listing devices failed")
			continue
		}
		for _, d := range devices {
			p := msg
			p.DeviceToken, p.Platform = d.Token, d.Platform
			err := s.client.Send(ctx, &p)
			switch {
			case errors.Is(err, ErrDeviceGone):
				log.Debug().Int64("device_id", d.ID).Msg("push: relay reports the device token as gone, deleting the device")
				if err := s.store.PushDeviceDeleteToken(d.Token); err != nil {
					log.Warn().Err(err).Int64("device_id", d.ID).Msg("push: deleting device failed")
				}
			case err != nil:
				log.Warn().Err(err).Int64("device_id", d.ID).Str("kind", msg.Kind).Msg("push: sending to relay failed")
			default:
				log.Debug().Int64("device_id", d.ID).Str("kind", msg.Kind).Msg("push: sent")
			}
		}
	}
}

// failureSubject names what failed: the branch, cron, deployment target, tag or event.
func failureSubject(p *model.Pipeline) string {
	if _, target, ok := model.WatchKeyFor(p); ok && target != "" {
		return target
	}
	if tag, ok := strings.CutPrefix(p.Ref, "refs/tags/"); ok && tag != "" {
		return tag
	}
	return string(p.Event)
}

// pipelineSubject names a pipeline waiting for approval by its title, such as
// the pull request title, or the first line of its commit message.
func pipelineSubject(p *model.Pipeline) string {
	for _, s := range []string{p.Title, p.Message} {
		if line, _, _ := strings.Cut(strings.TrimSpace(s), "\n"); line != "" {
			return strings.TrimSpace(line)
		}
	}
	return fmt.Sprintf("pipeline #%d", p.Number)
}

func truncate(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	r := []rune(s)
	return string(r[:limit-1]) + "…"
}
