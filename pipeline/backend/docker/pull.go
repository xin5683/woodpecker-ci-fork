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

package docker

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/moby/moby/client"
	json_message "github.com/moby/moby/client/pkg/jsonmessage"
	"github.com/rs/zerolog/log"
	"golang.org/x/term"

	backend "codefloe.com/crowci/crow/v7/pipeline/backend/types"
)

const imagePullAttempts = 3

func (e *docker) pullImage(ctx context.Context, image string, opts client.ImagePullOptions, output io.Writer) error {
	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("pull image %q: %w", image, err)
		}
		err := e.pullImageOnce(ctx, image, opts, output)
		if err == nil {
			return nil
		}
		wrapped := fmt.Errorf("pull image %q (attempt %d/%d): %w", image, attempt, imagePullAttempts, err)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("%w (pull canceled: %w)", wrapped, ctxErr)
		}
		if attempt == imagePullAttempts || !retryablePullError(err) {
			return wrapped
		}
		baseDelay := e.pullRetryBaseDelay
		if baseDelay <= 0 {
			baseDelay = time.Second
		}
		delay := time.Duration(attempt) * baseDelay
		log.Warn().Err(err).Str("image", image).Int("attempt", attempt).Dur("retry_in", delay).Msg("image pull failed; retrying")
		backend.ReportStepProgress(ctx, fmt.Sprintf("Retrying image pull (attempt %d/%d)", attempt+1, imagePullAttempts))
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return fmt.Errorf("%w (retry canceled: %w)", wrapped, ctx.Err())
		case <-timer.C:
		}
	}
}

// Docker can report pull failures in the JSON stream after returning HTTP 200.
func (e *docker) pullImageOnce(ctx context.Context, image string, opts client.ImagePullOptions, output io.Writer) error {
	stream, err := e.client.ImagePull(ctx, image, opts)
	if err != nil {
		return err
	}
	var fd uintptr
	var terminal bool
	if file, ok := output.(interface{ Fd() uintptr }); ok {
		fd = file.Fd()
		terminal = term.IsTerminal(int(fd))
	}
	// TODO(1936): show image pull progress in web-ui
	err = json_message.DisplayJSONMessagesStream(stream, output, fd, terminal, nil)
	closeErr := stream.Close()
	if err == nil {
		err = closeErr
	}
	return err
}
