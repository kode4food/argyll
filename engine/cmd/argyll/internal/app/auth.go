package app

import (
	"net/http"

	"golang.org/x/oauth2"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/auth"
)

func workerClient() *http.Client {
	c := &http.Client{CheckRedirect: api.SameOriginRedirect}
	if ts := auth.ServiceTokens(); ts != nil {
		c.Transport = &oauth2.Transport{Source: ts}
	}
	return c
}
