package pipeline

import (
	"context"

	"github.com/mide-clp/tare/internal/apps"
)

// LabelApps names the trading app on stored payments to a known fee
// account (T3). Accounts are kept hashed with this install's salt, so the
// match is by hash. It is cheap and safe to run at every start: a name
// added to the list reaches payments stored before it.
func (e *Engine) LabelApps(ctx context.Context) error {
	for acct, name := range apps.Known {
		if _, err := e.DB.Exec(ctx, `update payments set app = $2 where account_hash = $1 and app is distinct from $2`, e.Hash.Hash(acct), name); err != nil {
			return err
		}
	}
	return nil
}
