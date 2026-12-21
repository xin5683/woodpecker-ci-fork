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

package notifywebhook

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"codefloe.com/crowci/crow/v7/server/model"
)

// PayloadVersion is the version of the crow format's JSON body. It changes
// only when a field is removed or changes meaning.
const PayloadVersion = 1

// Labels of an outcome, beside the pipeline statuses success, failure and error.
const (
	LabelFixed  = "fixed"
	LabelBroken = "broken"
	LabelTest   = "test"
)

const (
	commitShortLen   = 8
	messageMaxLen    = 300
	colorSuccess     = 0x2EA043
	colorFailure     = 0xD1242F
	colorNeutral     = 0x6E7781
	ntfyPriorityHigh = "high"
	gotifyPriority   = 5
	gotifyPriorityUp = 8
)

// Message is one pipeline outcome to send.
type Message struct {
	Repo     *model.Repo
	Pipeline *model.Pipeline
	// Label is the outcome: success, failure, error, fixed, broken or test.
	Label string
	// Link is the pipeline's page in the Crow UI.
	Link string
}

// request is a rendered webhook request.
type request struct {
	body        []byte
	contentType string
	headers     http.Header
}

func render(format model.NotifyWebhookFormat, msg *Message) (*request, error) {
	switch format {
	case model.NotifyWebhookFormatCrow:
		return renderCrow(msg)
	case model.NotifyWebhookFormatDiscord:
		return renderDiscord(msg)
	case model.NotifyWebhookFormatSlack:
		return renderSlack(msg)
	case model.NotifyWebhookFormatNtfy:
		return renderNtfy(msg), nil
	case model.NotifyWebhookFormatGotify:
		return renderGotify(msg)
	default:
		return nil, fmt.Errorf("%w %q", model.ErrNotifyWebhookFormat, format)
	}
}

func jsonRequest(v any) (*request, error) {
	body, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return &request{body: body, contentType: "application/json", headers: http.Header{}}, nil
}

// CrowPayload is the body of the crow format.
type CrowPayload struct {
	Version  int                 `json:"version"`
	Event    string              `json:"event"`
	Label    string              `json:"label"`
	Summary  string              `json:"summary"`
	Repo     CrowPayloadRepo     `json:"repo"`
	Pipeline CrowPayloadPipeline `json:"pipeline"`
}

// CrowPayloadRepo describes the repository of a crow payload.
type CrowPayloadRepo struct {
	ID       int64  `json:"id"`
	FullName string `json:"full_name"`
	ForgeURL string `json:"forge_url,omitempty"`
}

// CrowPayloadPipeline describes the pipeline of a crow payload.
type CrowPayloadPipeline struct {
	Number int64  `json:"number"`
	Status string `json:"status"`
	Event  string `json:"event"`
	// Branch is the target branch of a pull request.
	Branch string `json:"branch,omitempty"`
	Ref    string `json:"ref,omitempty"`
	// PullRequest is the number of the pull request, 0 for other events.
	PullRequest int64 `json:"pull_request,omitempty"`
	// Title is the title of the pull request.
	Title    string `json:"title,omitempty"`
	DeployTo string `json:"deploy_to,omitempty"`
	Commit   string `json:"commit,omitempty"`
	Message  string `json:"message,omitempty"`
	Author   string `json:"author,omitempty"`
	ForgeURL string `json:"forge_url,omitempty"`
	URL      string `json:"url"`
	Started  int64  `json:"started,omitempty"`
	Finished int64  `json:"finished,omitempty"`
}

func renderCrow(msg *Message) (*request, error) {
	event := "pipeline"
	if msg.Label == LabelTest {
		event = LabelTest
	}
	p := msg.Pipeline
	return jsonRequest(CrowPayload{
		Version: PayloadVersion,
		Event:   event,
		Label:   msg.Label,
		Summary: summary(msg),
		Repo: CrowPayloadRepo{
			ID:       msg.Repo.ID,
			FullName: msg.Repo.FullName,
			ForgeURL: msg.Repo.ForgeURL,
		},
		Pipeline: CrowPayloadPipeline{
			Number:      p.Number,
			Status:      string(p.Status),
			Event:       string(p.Event),
			Branch:      p.Branch,
			Ref:         p.Ref,
			PullRequest: pullRequestNumber(p),
			Title:       pullRequestTitle(p),
			DeployTo:    p.DeployTo,
			Commit:      p.Commit,
			Message:     p.Message,
			Author:      p.Author,
			ForgeURL:    p.ForgeURL,
			URL:         msg.Link,
			Started:     p.Started,
			Finished:    p.Finished,
		},
	})
}

type discordEmbedField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline"`
}

type discordEmbed struct {
	Title       string              `json:"title"`
	URL         string              `json:"url,omitempty"`
	Description string              `json:"description,omitempty"`
	Color       int                 `json:"color"`
	Fields      []discordEmbedField `json:"fields,omitempty"`
}

type discordPayload struct {
	Username        string            `json:"username"`
	Embeds          []discordEmbed    `json:"embeds"`
	AllowedMentions map[string][]bool `json:"allowed_mentions"`
}

func renderDiscord(msg *Message) (*request, error) {
	var fields []discordEmbedField
	if c := shortCommit(msg.Pipeline.Commit); c != "" {
		fields = append(fields, discordEmbedField{Name: "Commit", Value: c, Inline: true})
	}
	if a := msg.Pipeline.Author; a != "" {
		fields = append(fields, discordEmbedField{Name: "Author", Value: a, Inline: true})
	}
	return jsonRequest(discordPayload{
		Username: "Crow CI",
		Embeds: []discordEmbed{{
			Title:       summary(msg),
			URL:         msg.Link,
			Description: headline(msg.Pipeline),
			Color:       color(msg.Label),
			Fields:      fields,
		}},
		// a commit message must not ping anybody
		AllowedMentions: map[string][]bool{},
	})
}

type slackText struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type slackBlock struct {
	Type string     `json:"type"`
	Text *slackText `json:"text,omitempty"`
}

type slackPayload struct {
	Text   string       `json:"text"`
	Blocks []slackBlock `json:"blocks"`
}

// slackEscape escapes the characters Slack's mrkdwn treats as control
// sequences, so a commit message cannot mention a channel or forge a link.
func slackEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

func renderSlack(msg *Message) (*request, error) {
	text := fmt.Sprintf("<%s|%s>", msg.Link, slackEscape(summary(msg)))
	if line := headline(msg.Pipeline); line != "" {
		text += "\n" + slackEscape(line)
	}
	if details := details(msg); details != "" {
		text += "\n" + slackEscape(details)
	}
	return jsonRequest(slackPayload{
		// text is shown in notifications, and by Mattermost and Rocket.Chat,
		// which ignore blocks
		Text:   text,
		Blocks: []slackBlock{{Type: "section", Text: &slackText{Type: "mrkdwn", Text: text}}},
	})
}

func renderNtfy(msg *Message) *request {
	body := headline(msg.Pipeline)
	if details := details(msg); details != "" {
		body = strings.TrimSpace(body + "\n" + details)
	}
	if body == "" {
		body = summary(msg)
	}
	headers := http.Header{}
	// ntfy reads RFC 2047 encoded headers, which keeps non-ASCII titles intact
	headers.Set("Title", headerValue(summary(msg)))
	headers.Set("Click", msg.Link)
	headers.Set("Tags", ntfyTag(msg.Label))
	if isBad(msg.Label) {
		headers.Set("Priority", ntfyPriorityHigh)
	}
	return &request{body: []byte(body), contentType: "text/plain; charset=utf-8", headers: headers}
}

type gotifyPayload struct {
	Title    string         `json:"title"`
	Message  string         `json:"message"`
	Priority int            `json:"priority"`
	Extras   map[string]any `json:"extras"`
}

func renderGotify(msg *Message) (*request, error) {
	text := headline(msg.Pipeline)
	if details := details(msg); details != "" {
		text = strings.TrimSpace(text + "\n" + details)
	}
	text = strings.TrimSpace(text + "\n" + msg.Link)
	priority := gotifyPriority
	if isBad(msg.Label) {
		priority = gotifyPriorityUp
	}
	return jsonRequest(gotifyPayload{
		Title:    summary(msg),
		Message:  text,
		Priority: priority,
		Extras: map[string]any{
			"client::notification": map[string]any{"click": map[string]string{"url": msg.Link}},
		},
	})
}

// summary is the one-line title of a message, for example
// "owner/repo: pipeline #12 on main is broken".
func summary(msg *Message) string {
	if msg.Label == LabelTest {
		return fmt.Sprintf("%s: test notification from Crow CI", msg.Repo.FullName)
	}
	verb := "finished"
	switch msg.Label {
	case string(model.StatusSuccess):
		verb = "succeeded"
	case string(model.StatusFailure):
		verb = "failed"
	case string(model.StatusError):
		verb = "errored"
	case LabelFixed:
		verb = "is fixed"
	case LabelBroken:
		verb = "is broken"
	}
	return fmt.Sprintf("%s: pipeline #%d %s %s", msg.Repo.FullName, msg.Pipeline.Number, targetLabel(msg.Pipeline), verb)
}

// targetLabel names what a pipeline ran for, for example "on main".
func targetLabel(p *model.Pipeline) string {
	switch p.Event {
	case model.EventCron:
		return fmt.Sprintf("for cron %s", p.Sender)
	case model.EventDeploy:
		return fmt.Sprintf("deploying to %s", p.DeployTo)
	case model.EventTag, model.EventRelease:
		return fmt.Sprintf("for %s %s", p.Event, strings.TrimPrefix(p.Ref, "refs/tags/"))
	case model.EventPull:
		if n := pullRequestNumber(p); n != 0 {
			return fmt.Sprintf("for PR #%d into %s", n, p.Branch)
		}
		return fmt.Sprintf("for a pull request into %s", p.Branch)
	default:
		return fmt.Sprintf("on %s", p.Branch)
	}
}

// headline is the first line of the message, or the title of a pull request.
func headline(p *model.Pipeline) string {
	if title := pullRequestTitle(p); title != "" {
		return firstLine(title)
	}
	return firstLine(p.Message)
}

// pullRequestNumber reads the number of a pull request from its ref, such as
// refs/pull/12/head or GitLab's refs/merge-requests/12/head.
func pullRequestNumber(p *model.Pipeline) int64 {
	if p.Event != model.EventPull {
		return 0
	}
	for _, prefix := range []string{"refs/pull/", "refs/merge-requests/"} {
		rest, ok := strings.CutPrefix(p.Ref, prefix)
		if !ok {
			continue
		}
		num, _, _ := strings.Cut(rest, "/")
		if n, err := strconv.ParseInt(num, 10, 64); err == nil && n > 0 {
			return n
		}
	}
	return 0
}

func pullRequestTitle(p *model.Pipeline) string {
	if p.Event != model.EventPull {
		return ""
	}
	return p.Title
}

func details(msg *Message) string {
	var parts []string
	if c := shortCommit(msg.Pipeline.Commit); c != "" {
		parts = append(parts, "commit "+c)
	}
	if a := msg.Pipeline.Author; a != "" {
		parts = append(parts, "by "+a)
	}
	return strings.Join(parts, " ")
}

func shortCommit(commit string) string {
	if len(commit) > commitShortLen {
		return commit[:commitShortLen]
	}
	return commit
}

func firstLine(s string) string {
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		s = s[:idx]
	}
	s = strings.TrimSpace(s)
	if len(s) > messageMaxLen {
		s = strings.ToValidUTF8(s[:messageMaxLen], "") + "…"
	}
	return s
}

func isBad(label string) bool {
	switch label {
	case string(model.StatusFailure), string(model.StatusError), LabelBroken:
		return true
	default:
		return false
	}
}

func color(label string) int {
	switch {
	case isBad(label):
		return colorFailure
	case label == string(model.StatusSuccess) || label == LabelFixed:
		return colorSuccess
	default:
		return colorNeutral
	}
}

func ntfyTag(label string) string {
	switch {
	case isBad(label):
		return "x"
	case label == string(model.StatusSuccess) || label == LabelFixed:
		return "white_check_mark"
	default:
		return "bell"
	}
}
