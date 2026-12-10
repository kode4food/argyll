# Argyll Go SDK

## Install

```bash
go get github.com/argyll-systems/argyll/sdk/go
```

Write an ordinary function, mark it as a Step, and generate its contract and HTTP adapter:

```go
//go:generate go run github.com/argyll-systems/argyll/sdk/go/gen/cmd/argyll-gen ./...

type (
	GreetArgs struct {
		Name string
	}
	GreetRes struct {
		Greeting string
	}
)

//argyll:step
func Greet(args GreetArgs) GreetRes {
	return GreetRes{Greeting: "Hello, " + args.Name}
}
```

Run `go generate ./...`, then serve the generated Steps with `gen.Serve(ctx, ArgyllServiceSteps()...)`.

Each generated Step carries a JSON Schema for every output, built from the output's Go type. `gen.Serve` and `gen.Register` register those Schemas along with the Steps. A name that already has an equal Schema registers cleanly, and a different Schema stops registration with the conflict. Register a Schema by hand with `client.RegisterSchema`.

Add `ctx argyll.StepContext` as the first parameter of a generated handler or compensator to read Work Item metadata. Only the remaining parameters describe Step inputs.

Fields tagged `role:meta` or `role:feed` use the Attribute name as the metadata key or Feed ID. Use `key:` or `id:` to select a different source. For example, `OrderTotal int` with `argyll:"role:feed;id:daily-total"` reads the `daily-total` Feed as the `order_total` Attribute.

For a standalone `package main`, pass `-server` before the package pattern to generate a minimal `main` function that registers and serves the steps. Generated servers log each step invocation with `slog`:

```go
//go:generate go run github.com/argyll-systems/argyll/sdk/go/gen/cmd/argyll-gen -server .
```

Normal generation also runs the same functions inside an embedded engine: install `ArgyllEmbeddedHandlers()` among the engine's handlers and register `ArgyllEmbeddedSteps()`. The generated handlers pass values straight between the engine and your function, in memory. Each Step's embedded type is its ID unless `//argyll:embed <type>` names one, and every Step registered with that type runs on the same function.

- [Go SDK guide](https://www.argyll.app/docs/sdks/go/)
- [Go Step Generator](https://www.argyll.app/docs/sdks/go-gen/)
- [Embedding](https://www.argyll.app/docs/guides/embedding/)
- [Runnable examples](../../examples/)

## Develop

```bash
go test ./...
```
