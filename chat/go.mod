module github.com/argyll-systems/argyll/chat

go 1.27.4

require (
	github.com/argyll-systems/argyll/engine v0.0.0-20261210102359-11714df8e4e2
	github.com/stretchr/testify v1.12.1
)

require (
	github.com/Shopify/go-lua v0.0.0-20261007132305-3f823f845ff9 // indirect
	github.com/argyll-systems/argex v0.1.14-0.20261210090514-49b224f0cc86 // indirect
	github.com/argyll-systems/lru v0.0.0-20261210090512-4e213e6b4e89 // indirect
	github.com/argyll-systems/timebox v0.5.1-0.20261210091331-460a41d6fd9f // indirect
	github.com/coreos/go-oidc/v3 v3.21.0 // indirect
	github.com/go-jose/go-jose/v4 v4.1.9 // indirect
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/oauth2 v0.38.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

replace github.com/argyll-systems/argyll/engine => ../engine
