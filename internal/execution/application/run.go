package application

import "context"

func (s *Service) GetRun(ctx context.Context, q Query) (out RunView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		r, e := tx.Store.Run(ctx, q.OrganizationID, q.ID)
		if e != nil {
			return e
		}
		rq := q
		rq.ID = r.Run.Snapshot().TaskID
		if _, e = taskAccess(ctx, tx, rq); e != nil {
			return e
		}
		if e = validateRun(ctx, tx, r, q.ActorID); e != nil {
			return e
		}
		out = runView(r)
		if out.Operations, e = tx.Store.Operations(ctx, q.ID); e != nil {
			return e
		}
		out.Artifacts, e = tx.Store.Artifacts(ctx, q.ID)
		return e
	})
	if err != nil {
		return RunView{}, err
	}
	return
}
