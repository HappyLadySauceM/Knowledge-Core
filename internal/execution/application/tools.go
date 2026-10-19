package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/contracts"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/execution/domain"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	"io"
	"strings"
	"time"
)

const idParameters = `{"type":"object","properties":{"id":{"type":"string"}},"required":["id"],"additionalProperties":false}`

func definitions(t domain.Task) []agent.ToolDefinition {
	d := t.Snapshot().Delegation
	out := []agent.ToolDefinition{{Name: "read_document", Description: "Read only a pinned document or an output created by this run. IDs are never general search authority.", Parameters: idParameters}, {Name: "read_asset", Description: "Read only pinned attachment metadata. This does not return private URLs or execute file bytes.", Parameters: idParameters}}
	if d.Kind == "reply" || d.Kind == "extraction" {
		return nil
	}
	if d.Kind == "document" {
		out = append(out, agent.ToolDefinition{Name: "write_document", Description: "Save only the explicitly delegated document draft, metadata or proposal. Empty id creates one private document only when no target was delegated. Never publish implicitly.", Parameters: `{"type":"object","properties":{"id":{"type":"string"},"title":{"type":"string"},"slug":{"type":"string"},"body":{"type":"string"},"category":{"type":"string"},"tags":{"type":"array","items":{"type":"string"}}},"additionalProperties":false}`})
		if d.Mode == "publish" {
			out = append(out, agent.ToolDefinition{Name: "publish_document", Description: "Explicitly publish the fixed or newly saved revision, only because the human delegated publication.", Parameters: idParameters})
		}
	} else {
		out = append(out, agent.ToolDefinition{Name: "mutate_asset", Description: "Perform only the fixed delegated file action. Generate produces UTF-8 txt/md; replacement copies the pinned replacement source, never an arbitrary URL or path.", Parameters: `{"type":"object","properties":{"id":{"type":"string"},"name":{"type":"string"},"text":{"type":"string"}},"additionalProperties":false}`})
	}
	return out
}

type arguments struct {
	ID       string    `json:"id"`
	Title    *string   `json:"title,omitempty"`
	Slug     *string   `json:"slug,omitempty"`
	Body     *string   `json:"body,omitempty"`
	Category *string   `json:"category,omitempty"`
	Tags     *[]string `json:"tags,omitempty"`
	Name     *string   `json:"name,omitempty"`
	Text     *string   `json:"text,omitempty"`
}

func decodeArguments(raw string) (arguments, error) {
	var out arguments
	if len(raw) > 600<<10 {
		return out, ErrInvalid
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if e := decoder.Decode(&out); e != nil {
		return out, ErrInvalid
	}
	var extra any
	if e := decoder.Decode(&extra); !errors.Is(e, io.EOF) {
		return out, ErrInvalid
	}
	return out, nil
}
func hashArguments(name string, a arguments) (string, error) {
	data, e := json.Marshal(a)
	if e != nil {
		return "", e
	}
	sum := sha256.Sum256(append([]byte(name+"\x00"), data...))
	return hex.EncodeToString(sum[:]), nil
}

type toolExecutor struct {
	service *Service
	lease   lease
}

func (t *toolExecutor) load(ctx context.Context, tx Transaction) (RunRecord, []Operation, error) {
	if e := tx.Store.LockQueue(ctx); e != nil {
		return RunRecord{}, nil, e
	}
	v := t.lease.record.Run.Snapshot()
	r, e := tx.Store.Run(ctx, v.OrganizationID, v.ID)
	if e != nil {
		return r, nil, e
	}
	if e = r.Run.CheckLease(t.lease.worker, t.lease.fence, t.service.now()); e != nil {
		return r, nil, e
	}
	if e = checkRun(ctx, tx, r); e != nil {
		return r, nil, e
	}
	ops, e := tx.Store.Operations(ctx, v.ID)
	return r, ops, e
}
func knownDocument(snapshot Snapshot, ops []Operation, id string) (content.Document, bool) {
	for _, v := range snapshot.Documents {
		if v.ID == id {
			for _, op := range ops {
				if op.TargetKind == "document" && op.TargetID == id && op.Revision > 0 && op.Action != "proposal" {
					v.Revision = op.Revision
					v.Version = op.Version
				}
			}
			return v, true
		}
	}
	for _, op := range ops {
		if op.TargetKind == "document" && op.TargetID == id && op.Action == "create" {
			v := content.Document{ID: id, Revision: op.Revision, Version: op.Version}
			for _, newer := range ops {
				if newer.TargetKind == "document" && newer.TargetID == id && newer.Action != "proposal" {
					v.Revision = newer.Revision
					v.Version = newer.Version
				}
			}
			return v, true
		}
	}
	return content.Document{}, false
}
func knownAsset(snapshot Snapshot, id string) (media.Asset, bool) {
	for _, v := range snapshot.Assets {
		if v.ID == id {
			return v, true
		}
	}
	return media.Asset{}, false
}
func (t *toolExecutor) Invoke(ctx context.Context, name, id, raw string) (out string, err error) {
	if len(id) == 0 || len(id) > 200 {
		return "", ErrInvalid
	}
	allowed := false
	for _, tool := range definitions(t.lease.task) {
		if tool.Name == name {
			allowed = true
		}
	}
	if !allowed {
		return "", ErrForbidden
	}
	a, e := decodeArguments(raw)
	if e != nil {
		return "", e
	}
	hash, e := hashArguments(name, a)
	if e != nil {
		return "", e
	}
	if name == "write_document" || name == "publish_document" || name == "mutate_asset" {
		if e = t.captureArtifact(ctx, name, id, hash, raw, a); e != nil {
			return "", e
		}
	}
	var staged media.StagedAsset
	defer func() {
		if staged.UploadID != "" {
			cleanup, done := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer done()
			_ = t.service.stager.DiscardAsset(cleanup, t.lease.task.Snapshot().InitiatorID, t.lease.task.Snapshot().OrganizationID, staged.UploadID)
		}
	}()
	// Byte preparation is deliberately outside the operation transaction; the final commit rechecks everything.
	// 字节准备刻意置于操作事务之外；最终提交会重新核对全部条件。
	if name == "mutate_asset" {
		var request *media.StageRequest
		err = t.service.work.Within(ctx, func(tx Transaction) error {
			r, ops, e := t.load(ctx, tx)
			if e != nil {
				return e
			}
			if existing, e := tx.Store.Operation(ctx, r.Run.Snapshot().ID, id); e == nil {
				if existing.ArgumentsHash != hash || existing.Name != name {
					return ErrConflict
				}
				out = existing.Result
				return nil
			} else if !errors.Is(e, ErrNotFound) {
				return e
			}
			d := t.lease.task.Snapshot().Delegation
			if d.Action != "replace" {
				return nil
			}
			if len(ops) >= 20 {
				return ErrCapacity
			}
			if e = assetScope(d, a, ops); e != nil {
				return e
			}
			v := t.lease.task.Snapshot()
			groups, e := snapshotSources(r.Snapshot)
			if e != nil {
				return e
			}
			req := media.StageRequest{SourceGroups: groups, ActorID: v.InitiatorID, OrganizationID: v.OrganizationID, TargetID: a.ID, ConfirmPublicReplacement: d.AllowPublicReplacement}
			target, ok := knownAsset(r.Snapshot, a.ID)
			if !ok {
				return ErrForbidden
			}
			source, ok := knownAsset(r.Snapshot, d.ReplacementAssetID)
			if !ok {
				return ErrForbidden
			}
			req.ExpectedGeneration = target.Generation
			req.SourceID = source.ID
			req.ExpectedSourceGeneration = source.Generation
			request = &req
			return nil
		})
		if err != nil || out != "" {
			return out, err
		}
		if request != nil {
			staged, err = t.service.stager.PrepareAsset(ctx, *request)
			if err != nil {
				return "", err
			}
		}
	}
	err = t.service.work.Within(ctx, func(tx Transaction) error {
		r, ops, e := t.load(ctx, tx)
		if e != nil {
			return e
		}
		runID := r.Run.Snapshot().ID
		if saved, e := tx.Store.Operation(ctx, runID, id); e == nil {
			if saved.Name != name || saved.ArgumentsHash != hash {
				return ErrConflict
			}
			out = saved.Result
			return nil
		} else if !errors.Is(e, ErrNotFound) {
			return e
		}
		if len(ops) >= 20 {
			return ErrCapacity
		}
		v := t.lease.task.Snapshot()
		d := v.Delegation
		op := Operation{ID: id, Name: name, ArgumentsHash: hash, CreatedAt: t.service.now().UTC()}
		var result any
		switch name {
		case "read_document":
			if a.Title != nil || a.Slug != nil || a.Body != nil || a.Category != nil || a.Tags != nil || a.Name != nil || a.Text != nil {
				return ErrInvalid
			}
			base, ok := knownDocument(r.Snapshot, ops, a.ID)
			if !ok {
				return ErrForbidden
			}
			current, e := tx.Documents.ReadDocument(ctx, content.DocumentRequest{ActorID: v.InitiatorID, OrganizationID: v.OrganizationID, ID: a.ID})
			if e != nil {
				return e
			}
			if current.Revision != base.Revision || current.Version != base.Version {
				return ErrConflict
			}
			result = current
		case "read_asset":
			if a.Title != nil || a.Slug != nil || a.Body != nil || a.Category != nil || a.Tags != nil || a.Name != nil || a.Text != nil {
				return ErrInvalid
			}
			base, ok := knownAsset(r.Snapshot, a.ID)
			if !ok {
				return ErrForbidden
			}
			current, e := tx.Assets.ReadAsset(ctx, media.AssetRequest{ActorID: v.InitiatorID, OrganizationID: v.OrganizationID, ID: a.ID})
			if e != nil {
				return e
			}
			if current.Generation != base.Generation {
				return ErrConflict
			}
			result = current
		case "write_document", "publish_document":
			if d.Kind != "document" || a.Name != nil || a.Text != nil {
				return ErrForbidden
			}
			base, known := knownDocument(r.Snapshot, ops, a.ID)
			newDocument := a.ID == "" && len(d.Targets) == 0 && d.Action == "edit"
			if !newDocument && (!known || (!contains(d.Targets, a.ID) && !createdByRun(ops, a.ID))) {
				return ErrForbidden
			}
			if a.Body != nil {
				for _, assetID := range media.IDs(*a.Body) {
					if _, ok := knownAsset(r.Snapshot, assetID); !ok {
						return ErrForbidden
					}
				}
			}
			groups, e := snapshotSources(r.Snapshot)
			if e != nil {
				return e
			}
			command := content.DocumentMutation{SourceGroups: groups, ActorID: v.InitiatorID, AgentID: v.AgentID, OrganizationID: v.OrganizationID, ID: a.ID, ExpectedRevision: base.Revision, ExpectedVersion: base.Version, Title: a.Title, Slug: a.Slug, Body: a.Body, Category: a.Category, Tags: a.Tags}
			if name == "publish_document" {
				if d.Mode != "publish" || newDocument || a.Title != nil || a.Slug != nil || a.Body != nil || a.Category != nil || a.Tags != nil {
					return ErrForbidden
				}
				command.Action = "publish"
			} else {
				command.Action = d.Action
				if d.Mode == "proposal" {
					command.Action = "proposal"
				}
				if newDocument {
					for _, op := range ops {
						if op.Action == "create" {
							return ErrConflict
						}
					}
					command.Action = "create"
				}
				for _, op := range ops {
					if op.TargetID == a.ID && op.Name == name {
						return ErrConflict
					}
				}
			}
			changed, e := tx.Documents.MutateDocument(ctx, command)
			if e != nil {
				return e
			}
			op.TargetID = changed.Document.ID
			op.TargetKind = "document"
			op.Action = command.Action
			op.Revision = changed.Document.Revision
			op.Version = changed.Document.Version
			result = struct {
				ID, ProposalID    string
				Revision, Version int64
			}{op.TargetID, changed.ProposalID, op.Revision, op.Version}
		case "mutate_asset":
			if e = assetScope(d, a, ops); e != nil {
				return e
			}
			if d.Action == "generate" {
				if e = tx.Assets.ValidateAssetText(ctx, *a.Name, *a.Text); e != nil {
					return e
				}
				op.TargetKind = "attachment"
				op.Action = "generate"
				result = struct {
					PendingImport bool   `json:"pending_import"`
					ArtifactID    string `json:"artifact_id"`
				}{true, id}
				break
			}
			groups, e := snapshotSources(r.Snapshot)
			if e != nil {
				return e
			}
			command := media.AssetMutation{SourceGroups: groups, ActorID: v.InitiatorID, OrganizationID: v.OrganizationID, ID: a.ID, Action: d.Action}
			if staged.UploadID != "" {
				command.Action = "commit"
				command.UploadID = staged.UploadID
			} else {
				base, ok := knownAsset(r.Snapshot, a.ID)
				if !ok {
					return ErrForbidden
				}
				command.ExpectedGeneration = base.Generation
				if a.Name != nil {
					command.Name = *a.Name
				}
			}
			if d.Action == "delete" {
				ids := []string{}
				for _, file := range r.Snapshot.Assets {
					deleted := file.ID == a.ID
					for _, prior := range ops {
						if prior.TargetKind == "attachment" && prior.Action == "delete" && prior.TargetID == file.ID {
							deleted = true
						}
					}
					if !deleted {
						ids = append(ids, file.ID)
					}
				}
				if e = tx.AssetReferences.Replace(ctx, media.ReferenceSet{ActorID: v.InitiatorID, OrganizationID: v.OrganizationID, Kind: "execution", ConsumerID: runID, Slot: "context", AssetIDs: ids}); e != nil {
					return e
				}
			}
			changed, e := tx.Assets.MutateAsset(ctx, command)
			if e != nil {
				return e
			}
			op.TargetID = changed.ID
			op.TargetKind = "attachment"
			op.Action = d.Action
			op.Generation = changed.Generation
			result = changed
		default:
			return ErrForbidden
		}
		data, e := json.Marshal(result)
		if e != nil {
			return e
		}
		if len(data) > 600<<10 {
			return ErrInvalid
		}
		size := len(data)
		for _, previous := range ops {
			size += len(previous.Result)
		}
		if size > 1<<20 {
			return ErrInvalid
		}
		op.Result = string(data)
		if e = tx.Store.InsertOperation(ctx, runID, op); e != nil {
			return e
		}
		if e = tx.Audit.Record(ctx, v.OrganizationID, v.InitiatorID, "execution.tool."+name, runID); e != nil {
			return e
		}
		out = op.Result
		return nil
	})
	if err != nil {
		return "", err
	}
	staged.UploadID = ""
	return
}
func createdByRun(ops []Operation, id string) bool {
	for _, op := range ops {
		if op.TargetID == id && op.TargetKind == "document" && op.Action == "create" {
			return true
		}
	}
	return false
}
func assetScope(d domain.DelegationState, a arguments, ops []Operation) error {
	if d.Kind != "attachment" || a.Title != nil || a.Slug != nil || a.Body != nil || a.Category != nil || a.Tags != nil {
		return ErrForbidden
	}
	if d.Action == "generate" {
		if a.ID != "" || len(d.Targets) != 0 || a.Name == nil || a.Text == nil {
			return ErrInvalid
		}
		for _, op := range ops {
			if op.Action == "generate" {
				return ErrConflict
			}
		}
	} else {
		if !contains(d.Targets, a.ID) || a.Text != nil {
			return ErrForbidden
		}
		if d.Action == "rename" {
			if a.Name == nil {
				return ErrInvalid
			}
		} else if a.Name != nil {
			return ErrInvalid
		}
		for _, op := range ops {
			if op.TargetKind == "attachment" && op.TargetID == a.ID {
				return ErrConflict
			}
		}
	}
	return nil
}

var _ agent.ToolExecutor = (*toolExecutor)(nil)
