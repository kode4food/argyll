module github.com/argyll-systems/argyll/sdk/go

go 1.27.4

require (
	github.com/argyll-systems/argyll/engine v0.0.0-20261210102359-11714df8e4e2
	github.com/argyll-systems/timebox v0.5.1-0.20261210091331-460a41d6fd9f
	github.com/stretchr/testify v1.12.1
	golang.org/x/oauth2 v0.38.0
	golang.org/x/tools v0.53.0
)

require (
	github.com/BurntSushi/toml v1.6.0 // indirect
	github.com/Shopify/go-lua v0.0.0-20261007132305-3f823f845ff9 // indirect
	github.com/argyll-systems/argex v0.1.14-0.20261210090514-49b224f0cc86 // indirect
	github.com/argyll-systems/caravan v0.0.0-20261210090517-707d092928bd // indirect
	github.com/argyll-systems/lru v0.0.0-20261210090512-4e213e6b4e89 // indirect
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/exp/typeparams v0.0.0-20260824195058-e88cd73687aa // indirect
	golang.org/x/mod v0.43.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/telemetry v0.0.0-20261116191925-e77a43154acb // indirect
	golang.org/x/text v0.44.0 // indirect
	honnef.co/go/tools v0.8.2 // indirect
)

tool (
	github.com/argyll-systems/argyll/sdk/go/gen/cmd/argyll-gen
	golang.org/x/tools/cmd/goimports
	honnef.co/go/tools/cmd/staticcheck
)
