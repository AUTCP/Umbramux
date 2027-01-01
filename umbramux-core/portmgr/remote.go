package portmgr

import "context"

type RemotePortdClient interface {
	Ping(ctx context.Context) error
	Status(ctx context.Context) (OuterRouterStatus, error)
	Sync(ctx context.Context) error
}
