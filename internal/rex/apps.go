package rex

import (
	"context"
	"fmt"
)

// app returns the client to send actions to.
func (c *client) app(ctx context.Context) (string, error) {
	if c.opts.ClientID != "" {
		return c.opts.ClientID, nil
	}
	var reply struct {
		Clients []struct {
			ClientID string `json:"client_id"`
			// Some clients have no info. That doesn't prove the app is absent.
			Info *struct {
				Kind string `json:"kind"`
			} `json:"info"`
		} `json:"clients"`
	}
	if err := c.ask(ctx, &reply, "client", "ls", "--json"); err != nil {
		return "", err
	}
	var apps []string
	for _, cl := range reply.Clients {
		if cl.Info != nil && cl.Info.Kind == "app" && usable(cl.ClientID) {
			apps = append(apps, cl.ClientID)
		}
	}
	if len(apps) != 1 {
		return "", fmt.Errorf("%w: found %d", ErrNoApp, len(apps))
	}
	return apps[0], nil
}
