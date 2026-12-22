// Copyright 2023 Woodpecker Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package pubsub

import (
	"context"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
)

func TestPubsub(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var (
			wg sync.WaitGroup

			testMessage = Message{
				Data: []byte("test"),
			}
		)

		ctx, cancel := context.WithCancelCause(t.Context())

		broker := New()
		go func() {
			broker.Subscribe(ctx, func(message Message) { assert.Equal(t, testMessage, message); wg.Done() })
		}()
		go func() {
			broker.Subscribe(ctx, func(_ Message) { wg.Done() })
		}()

		synctest.Wait()

		wg.Add(2)
		go func() {
			broker.Publish(testMessage)
		}()

		wg.Wait()
		cancel(nil)
	})
}

// A subscriber gets messages in the order they were published, so a client
// never ends on an older state of a pipeline.
func TestPubsubKeepsOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancelCause(t.Context())
		defer cancel(nil)

		var got []string
		broker := New()
		go broker.Subscribe(ctx, func(m Message) { got = append(got, string(m.Data)) })
		synctest.Wait()

		var want []string
		for i := range 100 {
			data := strconv.Itoa(i)
			want = append(want, data)
			broker.Publish(Message{Data: []byte(data)})
		}
		synctest.Wait()

		assert.Equal(t, want, got)
	})
}
