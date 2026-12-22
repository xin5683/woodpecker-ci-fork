// Copyright 2022 Woodpecker Authors
// Copyright 2018 Drone.IO Inc.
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
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/logging"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/pubsub"
	"codefloe.com/crowci/crow/v7/server/router/middleware/session"
	"codefloe.com/crowci/crow/v7/server/store"
)

const (
	// How many batches of logs to keep for each client before starting to
	// drop them if the client is not consuming them faster than they arrive.
	maxQueuedBatchesPerClient int = 30
	// How many events to keep for each client of the event stream. A client
	// that falls further behind is disconnected, see EventStreamSSE.
	maxQueuedEventsPerClient int = 100
)

var errSlowEventClient = errors.New("event stream client is too slow")

// EventStreamSSE streams events like pipeline updates via Server-Sent Events.
func EventStreamSSE(c *gin.Context) {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-store")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	rw := c.Writer

	flusher, ok := rw.(http.Flusher)
	if !ok {
		c.String(http.StatusInternalServerError, "Streaming not supported")
		return
	}

	// ping the client
	logWriteStringErr(io.WriteString(rw, ": ping\n\n"))
	flusher.Flush()

	log.Debug().Msg("user feed: connection opened")

	user := session.User(c)
	repo := map[string]bool{}
	if user != nil {
		repos, _ := store.FromContext(c).RepoList(user, false, true)
		for _, r := range repos {
			// An access token limited to an org or repo sees only those.
			if session.AccessTokenAllowsRepo(c, r) {
				repo[r.FullName] = true
			}
		}
	}

	eventChan := make(chan []byte, maxQueuedEventsPerClient)
	ctx, cancel := context.WithCancelCause(
		context.Background(),
	)

	defer func() {
		cancel(nil)
		log.Debug().Msg("user feed: connection closed")
	}()

	go func() {
		// The publisher calls the receiver in order and must not be held up,
		// so the receiver never blocks.
		server.Config.Services.Pubsub.Subscribe(ctx, func(m pubsub.Message) {
			name := m.Labels[pubsub.LabelRepo]
			if !repo[name] && !pubsub.VisibleWithoutRepoPerm(m.Labels, user != nil) {
				return
			}
			select {
			case <-ctx.Done():
			case eventChan <- m.Data:
			default:
				// A client that misses an event would show stale state, so end
				// the stream: the client reconnects and reloads what it shows.
				cancel(errSlowEventClient)
			}
		})
		cancel(nil)
	}()

	for {
		select {
		case <-rw.CloseNotify():
			return
		case <-ctx.Done():
			return
		case <-time.After(time.Second * 30):
			logWriteStringErr(io.WriteString(rw, ": ping\n\n"))
			flusher.Flush()
		case buf := <-eventChan:
			logWriteStringErr(io.WriteString(rw, "data: "))
			logWriteStringErr(rw.Write(buf))
			logWriteStringErr(io.WriteString(rw, "\n\n"))
			flusher.Flush()
		}
	}
}

// LogStreamSSE streams logs of a pipeline step via Server-Sent Events.
func LogStreamSSE(c *gin.Context) {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	rw := c.Writer

	flusher, ok := rw.(http.Flusher)
	if !ok {
		c.String(http.StatusInternalServerError, "Streaming not supported")
		return
	}

	logWriteStringErr(io.WriteString(rw, ": ping\n\n"))
	flusher.Flush()

	_store := store.FromContext(c)
	repo := session.Repo(c)

	pipeline, err := strconv.ParseInt(c.Param("pipeline"), 10, 64)
	if err != nil {
		log.Debug().Err(err).Msg("pipeline number invalid")
		logWriteStringErr(io.WriteString(rw, "event: error\ndata: pipeline number invalid\n\n"))
		return
	}
	pl, err := _store.GetPipelineNumber(repo, pipeline)
	if err != nil {
		log.Debug().Err(err).Msg("stream cannot get pipeline number")
		logWriteStringErr(io.WriteString(rw, "event: error\ndata: pipeline not found\n\n"))
		return
	}

	stepID, err := strconv.ParseInt(c.Param("stepId"), 10, 64)
	if err != nil {
		log.Debug().Err(err).Msg("step id invalid")
		logWriteStringErr(io.WriteString(rw, "event: error\ndata: step id invalid\n\n"))
		return
	}
	step, err := _store.StepLoad(stepID)
	if err != nil {
		log.Debug().Err(err).Msg("stream cannot get step number")
		logWriteStringErr(io.WriteString(rw, "event: error\ndata: process not found\n\n"))
		return
	}

	if step.PipelineID != pl.ID {
		// make sure we cannot read arbitrary logs by id
		err = fmt.Errorf("step with id %d is not part of repo %s", stepID, repo.FullName)
		log.Debug().Err(err).Msg("event error")
		logWriteStringErr(io.WriteString(rw, "event: error\ndata: "+err.Error()+"\n\n"))
		return
	}

	// Allow streaming for any step that has started (pending, running, or completed)
	// Only reject steps that haven't been created/initialized properly
	if step.State == model.StatusCreated {
		log.Debug().Msg("step not yet initialized for streaming.")
		logWriteStringErr(io.WriteString(rw, "event: error\ndata: step not yet ready for streaming\n\n"))
		return
	}

	// A finished step has nothing more to stream, and the client reads its
	// logs from the store. Opening a stream for it would wait for a close that
	// already happened.
	if step.Ended() {
		logWriteStringErr(io.WriteString(rw, "event: error\ndata: eof\n\n"))
		flusher.Flush()
		return
	}

	// Only this handler writes to rw: the goroutines below hand it frames.
	frames := make(chan logStreamFrame, 10)
	ctx, cancel := context.WithCancelCause(
		context.Background(),
	)

	log.Debug().Msg("log stream: connection opened")

	defer func() {
		cancel(nil)
		log.Debug().Msg("log stream: connection closed")
	}()

	err = server.Config.Services.Logs.Open(ctx, step.ID)
	if err != nil {
		log.Error().Err(err).Msg("log stream: open failed")
		logWriteStringErr(io.WriteString(rw, "event: error\ndata: can't open stream\n\n"))
		return
	}

	send := func(frame logStreamFrame) bool {
		select {
		case frames <- frame:
			return true
		case <-ctx.Done():
			return false
		}
	}

	go func() {
		batches := make(logging.LogChan, maxQueuedBatchesPerClient)
		consumed := make(chan struct{})

		go func() {
			defer close(consumed)
			for entries := range batches {
				for _, entry := range entries {
					frame, ok := logStreamFrameFor(entry, step.ID)
					if !ok {
						continue
					}
					if !send(frame) {
						// Drain so Tail never blocks on a client that left.
						for range batches {
						}
						return
					}
				}
			}
		}()

		err := server.Config.Services.Logs.Tail(ctx, step.ID, batches)
		// Tail no longer sends once it returns, so closing ends the consumer
		// goroutine instead of leaving it blocked on the channel.
		close(batches)
		<-consumed
		if err != nil {
			log.Error().Err(err).Msg("tail of logs failed")
		}

		// The end of the stream comes after every log line before it.
		send(logStreamFrame{event: "error", data: []byte("eof")})
	}()

	id := 1
	last, _ := strconv.Atoi(
		c.Request.Header.Get("Last-Event-ID"),
	)
	if last != 0 {
		log.Debug().Msgf("log stream: reconnect: last-event-id: %d", last)
	}

	for {
		select {
		// after 1 hour of idle (no response) end the stream.
		// this is more of a safety mechanism than anything,
		// and can be removed once the code is more mature.
		case <-time.After(time.Hour):
			return
		case <-rw.CloseNotify():
			return
		case <-ctx.Done():
			return
		case <-time.After(time.Second * 30):
			logWriteStringErr(io.WriteString(rw, ": ping\n\n"))
			flusher.Flush()
		case frame := <-frames:
			if frame.event != "" {
				logWriteStringErr(io.WriteString(rw, "event: "+frame.event+"\ndata: "))
				logWriteStringErr(rw.Write(frame.data))
				logWriteStringErr(io.WriteString(rw, "\n\n"))
				flusher.Flush()
				if frame.event == "error" {
					return
				}
				continue
			}
			if id > last {
				logWriteStringErr(io.WriteString(rw, "id: "+strconv.Itoa(id)))
				logWriteStringErr(io.WriteString(rw, "\n"))
				logWriteStringErr(io.WriteString(rw, "data: "))
				logWriteStringErr(rw.Write(frame.data))
				logWriteStringErr(io.WriteString(rw, "\n\n"))
				flusher.Flush()
			}
			id++
		}
	}
}

// logStreamFrame is one message of the log stream: a log entry, or a named
// event such as a reload signal or the end of the stream.
type logStreamFrame struct {
	event string
	data  []byte
}

// logStreamFrameFor turns a log entry into the frame that carries it. It
// reports false for an entry that cannot be sent.
func logStreamFrameFor(entry *model.LogEntry, stepID int64) (logStreamFrame, bool) {
	// A reload or redirect signal of the distributed logger.
	if entry.ID == -1 && entry.Line == -1 && entry.Type == model.LogEntryMetadata {
		event := "reload"
		if strings.Contains(string(entry.Data), `"redirect":true`) {
			event = "redirect"
		}
		log.Debug().Int64("stepID", stepID).Str("event", event).Msg("sending log stream signal to UI client")
		return logStreamFrame{event: event, data: entry.Data}, true
	}
	data, err := json.Marshal(entry)
	if err != nil {
		log.Error().Err(err).Msg("unable to serialize log entry")
		return logStreamFrame{}, false
	}
	return logStreamFrame{data: data}, true
}

func logWriteStringErr(_ int, err error) {
	if err != nil {
		log.Error().Err(err).Caller(1).Msg("fail to write string")
	}
}
