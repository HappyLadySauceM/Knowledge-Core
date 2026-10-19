package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// saveReplyOutput retains tool-free generated text before message/candidate and audit publication can fail.
// saveReplyOutput 在无工具生成的消息/候选及审计登记可能失败前保存生成文本。
func (s *Service) saveReplyOutput(ctx context.Context, l lease, output string) error {
	if len(output) > 512<<10 {
		return ErrCapacity
	}
	raw, e := json.Marshal(struct {
		Text string `json:"text"`
	}{output})
	if e != nil || len(raw) > 1<<20 {
		return ErrCapacity
	}
	kind, id := "reply", "reply-output"
	if l.record.Snapshot.Extraction != nil {
		kind, id = "extraction", "extraction-output"
	}
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	executor := toolExecutor{service: s, lease: l}
	return s.work.Within(ctx, func(tx Transaction) error {
		record, _, e := executor.load(ctx, tx)
		if e != nil {
			return e
		}
		artifacts, e := tx.Store.Artifacts(ctx, record.Run.Snapshot().ID)
		if e != nil {
			return e
		}
		for _, a := range artifacts {
			if a.ID == id {
				if a.ArgumentsHash != hash {
					return ErrConflict
				}
				return nil
			}
		}
		if len(artifacts) > 0 {
			return ErrConflict
		}
		if e = tx.Store.InsertArtifact(ctx, record.Run.Snapshot().ID, Artifact{ID: id, Name: kind, Arguments: string(raw), ArgumentsHash: hash, CreatedAt: s.now().UTC()}); e != nil {
			return e
		}
		return tx.Audit.Record(ctx, record.Snapshot.Runtime.OrganizationID, record.Snapshot.Runtime.InitiatorID, "execution."+kind+".output", record.Run.Snapshot().ID)
	})
}
