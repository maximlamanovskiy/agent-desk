package composition

import "context"

func (d *Desk) CloseNext(ctx context.Context) error {
	if d.ReadOnly {
		return nil
	}
	return d.Runtime.CloseNext(ctx, d.DB)
}
