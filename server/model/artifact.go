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

package model

import "github.com/uptrace/bun"

// Artifact is an archive of workspace paths a workflow keeps for a fixed time.
// Unlike a build cache it is never restored into a run and never evicted to
// make room: it stays until it expires or is deleted by hand.
type Artifact struct {
	bun.BaseModel `bun:"table:artifacts"`

	ID         int64  `json:"id"          bun:"id,pk,autoincrement"`
	RepoID     int64  `json:"repo_id"     bun:"repo_id,notnull"`
	PipelineID int64  `json:"pipeline_id" bun:"pipeline_id,notnull"`
	WorkflowID int64  `json:"workflow_id" bun:"workflow_id,notnull,unique:artifact_name"`
	Name       string `json:"name"        bun:"name,type:varchar(128),notnull,unique:artifact_name"`
	// Size is the reserved size while the upload is pending, the stored size
	// once committed.
	Size int64 `json:"size"      bun:"size,notnull,default:0"`
	// SHA256 is the digest the uploading step reported.
	SHA256 string `json:"sha256"    bun:"sha256,type:varchar(64),notnull,default:''"`
	// Committed is false while the archive is being uploaded.
	Committed bool  `json:"committed" bun:"committed,notnull,default:false"`
	Created   int64 `json:"created"   bun:"created,notnull,default:0"`
	Expires   int64 `json:"expires"   bun:"expires,notnull,default:0"`
} //	@name	Artifact

// TableName returns the database table name.
func (Artifact) TableName() string {
	return "artifacts"
}

// ArtifactFilter narrows the artifacts a store query covers. Zero values do
// not filter.
type ArtifactFilter struct {
	RepoID     int64
	PipelineID int64
	// OrgID selects the artifacts of the repos currently owned by this org.
	OrgID int64
}
