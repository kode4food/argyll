package main

import (
	"context"
	"flag"
	"net/http"
	"os"
	"time"

	"golang.org/x/oauth2"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/auth"
	"github.com/argyll-systems/argyll/mcp"
)

const readHeaderTimeout = 10 * time.Second

func main() {
	if err := run(); err != nil {
		_, _ = os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(1)
	}
}

func run() error {
	argyllURL := flag.String("url", mcp.DefaultBaseURL, "Argyll base URL")
	listen := flag.String("listen", "", "Address for the Streamable HTTP transport")
	flag.Parse()

	client := &http.Client{CheckRedirect: api.SameOriginRedirect}
	if *listen == "" {
		if ts := auth.ServiceTokens(); ts != nil {
			client.Transport = &oauth2.Transport{Source: ts}
		}
		return mcp.NewServer(*argyllURL, client).Run(context.Background())
	}
	h, err := mcp.NewServer(*argyllURL, client).Handler()
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              *listen,
		Handler:           h,
		ReadHeaderTimeout: readHeaderTimeout,
	}
	return srv.ListenAndServe()
}
