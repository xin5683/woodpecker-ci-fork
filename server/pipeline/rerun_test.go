package pipeline

import (
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"

	backend_types "codefloe.com/crowci/crow/v7/pipeline/backend/types"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/pipeline/stepbuilder"
)

func TestUpdateWorkflowNumberInConfig(t *testing.T) {
	cfg := &backend_types.Config{
		Stages: []*backend_types.Stage{
			{
				Steps: []*backend_types.Step{
					{
						Name: "clone",
						Environment: map[string]string{
							"CI_WORKFLOW_NUMBER": "1",
							"CI_REPO_OWNER":      "owner",
						},
					},
					{
						Name: "build",
						Environment: map[string]string{
							"CI_WORKFLOW_NUMBER": "1",
							"CI_REPO_OWNER":      "owner",
						},
					},
				},
			},
			{
				Steps: []*backend_types.Step{
					{
						Name: "test",
						Environment: map[string]string{
							"CI_WORKFLOW_NUMBER": "1",
						},
					},
				},
			},
		},
	}

	updateWorkflowNumberInConfig(cfg, 5)

	for _, stage := range cfg.Stages {
		for _, step := range stage.Steps {
			assert.Equal(t, "5", step.Environment["CI_WORKFLOW_NUMBER"], "step %s should have updated CI_WORKFLOW_NUMBER", step.Name)
		}
	}
	// Other env vars should be untouched
	assert.Equal(t, "owner", cfg.Stages[0].Steps[0].Environment["CI_REPO_OWNER"])
}

func TestCollectRerunWorkflows(t *testing.T) {
	tests := []struct {
		name      string
		target    *model.Workflow
		workflows []*model.Workflow
		expected  []string
	}{
		{
			name:   "single workflow with no deps",
			target: &model.Workflow{ID: 1, Name: "build"},
			workflows: []*model.Workflow{
				{ID: 1, Name: "build"},
			},
			expected: []string{"build"},
		},
		{
			name:   "includes downstream dependents",
			target: &model.Workflow{ID: 1, Name: "build"},
			workflows: []*model.Workflow{
				{ID: 1, Name: "build"},
				{ID: 2, Name: "test", DependsOn: []string{"build"}},
				{ID: 3, Name: "deploy", DependsOn: []string{"test"}},
			},
			expected: []string{"build", "deploy", "test"},
		},
		{
			name:   "includes upstream dependencies",
			target: &model.Workflow{ID: 3, Name: "deploy", DependsOn: []string{"test"}},
			workflows: []*model.Workflow{
				{ID: 1, Name: "build"},
				{ID: 2, Name: "test", DependsOn: []string{"build"}},
				{ID: 3, Name: "deploy", DependsOn: []string{"test"}},
			},
			expected: []string{"build", "deploy", "test"},
		},
		{
			name:   "leaf workflow includes only its upstream chain",
			target: &model.Workflow{ID: 3, Name: "docs-release", DependsOn: []string{"images"}},
			workflows: []*model.Workflow{
				{ID: 1, Name: "images"},
				{ID: 2, Name: "release", DependsOn: []string{"images"}},
				{ID: 3, Name: "docs-release", DependsOn: []string{"images"}},
				{ID: 4, Name: "unrelated"},
			},
			expected: []string{"docs-release", "images"},
		},
		{
			name:   "mid-chain workflow includes both upstream and downstream",
			target: &model.Workflow{ID: 2, Name: "test", DependsOn: []string{"build"}},
			workflows: []*model.Workflow{
				{ID: 1, Name: "build"},
				{ID: 2, Name: "test", DependsOn: []string{"build"}},
				{ID: 3, Name: "deploy", DependsOn: []string{"test"}},
				{ID: 4, Name: "notify", DependsOn: []string{"deploy"}},
			},
			expected: []string{"build", "deploy", "notify", "test"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := collectRerunWorkflows(tt.target, tt.workflows)
			sort.Strings(result)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// identicalMatrixSiblings mirrors a matrix whose two entries have the same
// values: both workflows share a name and environ, only the axis tells them apart.
func identicalMatrixSiblings() (first, second *model.Workflow) {
	environ := model.JSONMapStringString{"VERSION": "1"}
	first = &model.Workflow{
		ID: 11, Name: "build", Environ: environ, AxisID: 1, Attempt: 1,
		Children: []*model.Step{{ID: 111, Name: "clone", Attempt: 1}},
	}
	second = &model.Workflow{
		ID: 12, Name: "build", Environ: environ, AxisID: 2, Attempt: 1,
		Children: []*model.Step{{ID: 121, Name: "clone", Attempt: 1}},
	}
	return first, second
}

func TestBuildAttemptInfoKeepsIdenticalMatrixEntriesApart(t *testing.T) {
	first, second := identicalMatrixSiblings()
	retried := &model.Workflow{ID: 13, Name: "build", Environ: second.Environ, AxisID: 2, Attempt: 2, OriginalWorkflowID: 12}

	info := buildAttemptInfo([]*model.Workflow{first, second, retried})

	assert.Equal(t, attemptData{originalID: 11, maxAttempt: 1}, info[variantKey(first)])
	assert.Equal(t, attemptData{originalID: 12, maxAttempt: 2}, info[variantKey(second)])
}

func TestBuildStepAttemptInfoKeepsIdenticalMatrixEntriesApart(t *testing.T) {
	first, second := identicalMatrixSiblings()

	info := buildStepAttemptInfo([]*model.Workflow{first, second}, second)

	assert.Equal(t, stepAttemptData{originalID: 121, maxAttempt: 1}, info["clone"])
}

func TestFindLatestWorkflowByVariantKeepsIdenticalMatrixEntriesApart(t *testing.T) {
	first, second := identicalMatrixSiblings()

	assert.Same(t, first, findLatestWorkflowByVariant([]*model.Workflow{first, second}, first))
	assert.Same(t, second, findLatestWorkflowByVariant([]*model.Workflow{first, second}, second))
}

func TestItemsToRerun(t *testing.T) {
	first, second := identicalMatrixSiblings()
	dependent := &model.Workflow{ID: 14, Name: "deploy", State: model.StatusFailure, Attempt: 1}
	passed := &model.Workflow{ID: 15, Name: "notify", State: model.StatusSuccess, Attempt: 1}
	workflows := []*model.Workflow{first, second, dependent, passed}

	items := []*stepbuilder.Item{
		{Workflow: &model.Workflow{Name: "build", Environ: first.Environ, AxisID: 1}},
		{Workflow: &model.Workflow{Name: "build", Environ: second.Environ, AxisID: 2}},
		{Workflow: &model.Workflow{Name: "deploy"}},
		{Workflow: &model.Workflow{Name: "notify"}},
	}

	got := itemsToRerun(items, second, workflows)

	assert.Equal(t, []*stepbuilder.Item{items[1], items[2]}, got)
}
