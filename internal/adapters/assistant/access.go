package assistant

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
	"github.com/SchedulerTeam/Scheduler/internal/domain/accesstoken"
)

func (e *Engine) AccessURL(ctx context.Context, channel, user string) (string, error) {
	u, err := url.Parse(e.PublicURL)
	if err != nil || u.Host == "" || u.Scheme != "https" && u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" {
		return "", dialogue.ErrInvalid
	}
	token := accesstoken.New()
	err = e.Store.CreateSession(ctx, accesstoken.Hash(token), channel, user)
	if err != nil {
		return "", err
	}
	return accountURL(u, token), nil
}

func (e *Engine) DownloadURL(ctx context.Context, user, university string, files []File) (string, error) {
	u, err := url.Parse(e.PublicURL)
	if err != nil || u.Host == "" || u.Scheme != "https" || len(files) == 0 || len(files) > 5 {
		return "", dialogue.ErrInvalid
	}
	data, err := json.Marshal(files)
	if err != nil || len(data) > 16<<20 {
		return "", dialogue.ErrInvalid
	}
	token := accesstoken.New()
	if err = e.Store.CreateDownload(ctx, accesstoken.Hash(token), user, university, data); err != nil {
		return "", err
	}
	return accountURL(u, token), nil
}

func accountURL(u *url.URL, token string) string {
	u.Path = strings.TrimSuffix(u.Path, "/") + "/app"
	u.Fragment = "account=" + token
	u.RawQuery = ""
	return u.String()
}
