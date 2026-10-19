package application

import "context"

// Check revalidates fixed source/Skill access and the live fence before each model request.
// Check 在每次模型请求前复核固定来源/Skill 权限及当前 fence。
func (e *toolExecutor) Check(ctx context.Context) error {
	return e.service.work.Within(ctx, func(tx Transaction) error {
		v := e.lease.record.Run.Snapshot()
		r, err := tx.Store.Run(ctx, v.OrganizationID, v.ID)
		if err != nil {
			return err
		}
		if err = r.Run.CheckLease(e.lease.worker, e.lease.fence, e.service.now()); err != nil {
			return err
		}
		return checkRun(ctx, tx, r)
	})
}
