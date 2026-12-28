package oauth

import (
	"context"
	"fmt"
	"time"

	"github.com/serversupervisor/server/internal/config"
	"github.com/serversupervisor/server/internal/safego"
	"github.com/serversupervisor/server/internal/services/notifychannels"
	"github.com/serversupervisor/server/internal/services/push"
)

// ChannelNotifier sends the notices through the configured channels.
type ChannelNotifier struct {
	cfg      *config.Config
	dispatch *notifychannels.Dispatcher
}

func NewChannelNotifier(cfg *config.Config, pushSvc *push.Service) *ChannelNotifier {
	return &ChannelNotifier{cfg: cfg, dispatch: notifychannels.NewDispatcher(cfg, pushSvc)}
}

func (n *ChannelNotifier) TokenReused(ctx context.Context, username, clientName string) {
	n.send(ctx, "oauth-reuse", "Accès de "+clientName+" coupé",
		fmt.Sprintf("Une clé d'accès déjà utilisée a été présentée une seconde fois pour l'accès de %s autorisé par %s. "+
			"L'accès a été coupé par précaution. Pour le rétablir, reconnectez le connecteur dans %s.", clientName, username, clientName))
}

func (n *ChannelNotifier) Expiring(ctx context.Context, username, clientName string, at time.Time) {
	n.send(ctx, "oauth-expiry", "Accès de "+clientName+" bientôt terminé",
		fmt.Sprintf("L'accès de %s autorisé par %s prend fin le %s. Reconnectez le connecteur dans %s avant cette date.",
			clientName, username, at.Format("02/01/2006"), clientName))
}

// send works in the background: a slow mail server must not hold a token
// request.
func (n *ChannelNotifier) send(ctx context.Context, tag, title, body string) {
	ctx = context.WithoutCancel(ctx)
	channels := []string{"browser"}
	if n.cfg.SMTPTo != "" && n.cfg.SMTPFrom != "" {
		channels = append(channels, "smtp")
	}
	if n.cfg.NotifyURL != "" {
		channels = append(channels, "ntfy")
	}
	safego.Go(ctx, "oauth.notify", func() {
		n.dispatch.Send(ctx, notifychannels.Event{
			LogID: tag, Channels: channels,
			SMTPSubject: "[ServerSupervisor] " + title, SMTPBody: body, SMTPTo: n.cfg.SMTPTo,
			NtfyTitle: title, NtfyBody: body, NtfyURL: n.cfg.NotifyURL,
			Push: &push.Payload{Title: title, Body: body, Tag: tag, URL: "/connected-apps"},
		})
	})
}
