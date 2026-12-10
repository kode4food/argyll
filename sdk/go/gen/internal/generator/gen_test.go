package generator_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/sdk/go/gen/internal/generator"
)

func TestNames(t *testing.T) {
	assert.Equal(t, "customer_id", generator.SnakeCase("CustomerID"))
	assert.Equal(t, "http_server", generator.SnakeCase("HTTPServer"))
	assert.Equal(t, "score", generator.SnakeCase("Score"))
	assert.Equal(t, "calculate-risk", generator.KebabCase("CalculateRisk"))
	assert.Equal(t, "Calculate Risk", generator.TitleCase("CalculateRisk"))
	assert.Equal(t, "CustomerId", generator.ExportedName("customer-id"))
	assert.Equal(t, "Score", generator.ExportedName("score"))
	assert.Empty(t, generator.ExportedName("---"))
}

func TestParseOptions(t *testing.T) {
	t.Run("head only", func(t *testing.T) {
		head, opts, err := generator.ParseOptions("  iso_currency  ")
		assert.NoError(t, err)
		assert.Equal(t, "iso_currency", head)
		assert.Empty(t, opts)
	})

	t.Run("options only", func(t *testing.T) {
		head, opts, err := generator.ParseOptions(" role:optional ")
		assert.NoError(t, err)
		assert.Empty(t, head)
		assert.Equal(t, generator.Options{
			{
				Key:   "role",
				Value: "optional",
			},
		}, opts)
	})

	t.Run("qualified head", func(t *testing.T) {
		head, opts, err := generator.ParseOptions("urn:acme:billing/order")
		assert.NoError(t, err)
		assert.Equal(t, "urn:acme:billing/order", head)
		assert.Empty(t, opts)
	})

	t.Run("qualified head with options", func(t *testing.T) {
		head, opts, err := generator.ParseOptions(
			"urn:acme:billing/order;role:optional",
		)
		assert.NoError(t, err)
		assert.Equal(t, "urn:acme:billing/order", head)
		assert.Equal(t, generator.Options{
			{
				Key:   "role",
				Value: "optional",
			},
		}, opts)
	})

	t.Run("head and options, loosely spaced", func(t *testing.T) {
		head, opts, err := generator.ParseOptions(" flow ; meta : flow_id ; label : domain = risk ")
		assert.NoError(t, err)
		assert.Equal(t, "flow", head)
		assert.Equal(t, generator.Options{
			{
				Key:   "meta",
				Value: "flow_id",
			},
			{
				Key:   "label",
				Value: "domain = risk",
			},
		}, opts)
	})

	t.Run("empty segments are skipped", func(t *testing.T) {
		head, opts, err := generator.ParseOptions("charge-card;;name:Charge;")
		assert.NoError(t, err)
		assert.Equal(t, "charge-card", head)
		assert.Len(t, opts, 1)
	})

	t.Run("an option needs a value", func(t *testing.T) {
		_, _, err := generator.ParseOptions("charge-card;name")
		assert.True(t, errors.Is(err, generator.ErrBadOption))
	})
}

func TestSplitHead(t *testing.T) {
	tests := map[string]generator.Head{
		"score-customer":         {Name: "score-customer"},
		" (a, b) -> (c) ":        {Attrs: "(a, b) -> (c)"},
		"score-v2 (a, b) -> (c)": {Name: "score-v2", Attrs: "(a, b) -> (c)"},
		"score-v2 -> (c)":        {Name: "score-v2", Attrs: "-> (c)"},
		"multi-word-id":          {Name: "multi-word-id"},
	}

	for text, want := range tests {
		t.Run(text, func(t *testing.T) {
			assert.Equal(t, want, generator.SplitHead(text))
		})
	}
}

func TestGeneratedFile(t *testing.T) {
	src, err := render(t, "../../../example")
	assert.NoError(t, err)

	path := filepath.Join("..", "..", "..", "example", generator.GeneratedFile)
	built, err := os.ReadFile(path)
	assert.NoError(t, err)
	assert.Equal(t, string(built), string(src))
}

func TestGeneratedSurface(t *testing.T) {
	src, err := render(t, "../../../example")
	assert.NoError(t, err)
	text := string(src)

	assert.Contains(t, text, "func ArgyllServiceSteps() []gen.StepDef")
	assert.Contains(t, text, "codecRiskArgs := codec.Struct(")
	assert.Contains(t, text, "codecRefundCardArgs := codec.Struct(")
	assert.NotContains(t, text, "var codecRiskArgs")
	assert.NotContains(t, text, "\nvar codec")
	assert.NotContains(t, text, "\ntype ScoreCustomerIn")
}

func TestGeneratedEmbeddedSurface(t *testing.T) {
	src, err := render(t, "../../../example")
	assert.NoError(t, err)
	text := string(src)

	assert.Contains(t, text, "func ArgyllEmbeddedHandlers() step.Handlers")
	assert.Contains(t, text, "func ArgyllEmbeddedSteps() []*api.Step")
	assert.Contains(t, text, `"calculate-risk": {`)
	assert.Contains(t, text, `"greeter": {`)
	assert.Contains(t, text, "Invoke: gen.EmbedInvoke(")
	assert.Contains(t, text, "Compensate: gen.EmbedComp(")
	assert.Regexp(t, `Type:\s+"calculate-risk",`, text)
	assert.Regexp(t, `Type:\s+"greeter",`, text)
	assert.Contains(t, text, "convertRiskArgs := convert.Struct(")
	assert.Contains(t, text, "convertNode := convert.Ref(&convertNodeImpl)")
	assert.Contains(t, text, "var convertNodeImpl convert.Converter[Node]")

	// the embedded handlers convert values and never touch the JSON codecs
	_, embedded, _ := strings.Cut(text, "func ArgyllEmbeddedHandlers()")
	assert.NotContains(t, embedded, "codec")
}

func TestGeneratedServerEmbedded(t *testing.T) {
	// the directive only names an embedded type, which a server never has
	src := "package main\n\n//argyll:step\n//argyll:embed\nfunc Run() {}\n"
	out, err := renderFile(t, src, true)
	assert.NoError(t, err)
	text := string(out)

	assert.NotContains(t, text, "ArgyllEmbeddedHandlers")
	assert.NotContains(t, text, "ArgyllEmbeddedSteps")
	assert.NotContains(t, text, "gen.EmbedInvoke")
	assert.NotContains(t, text, "convert")
}

func TestEmbedType(t *testing.T) {
	src, err := renderSource(t, "//argyll:step run-v2\n//argyll:embed runner\nfunc Run() {}")
	assert.NoError(t, err)
	text := string(src)
	assert.Contains(t, text, `"runner": {`)
	assert.Regexp(t, `ID:\s+"run-v2",`, text)
	assert.Regexp(t, `Type:\s+"runner",`, text)
}

func TestReservedEmbedType(t *testing.T) {
	for _, id := range []string{"service", "script", "flow"} {
		_, err := renderSource(t, "//argyll:step "+id+"\nfunc Run() {}")
		assert.ErrorIs(t, err, generator.ErrBadDirective)

		_, err = renderSource(t, "//argyll:step\n//argyll:embed "+id+"\nfunc Run() {}")
		assert.ErrorIs(t, err, generator.ErrBadDirective)
	}

	// a reserved ID is free once the embedded type is named
	_, err := renderSource(t, "//argyll:step script\n//argyll:embed scripted\nfunc Run() {}")
	assert.NoError(t, err)
}

func TestBadEmbedDirective(t *testing.T) {
	for _, src := range []string{
		"//argyll:step\n//argyll:embed\nfunc Run() {}",
		"//argyll:step\n//argyll:embed a\n//argyll:embed b\nfunc Run() {}",
		"//argyll:step\n//argyll:embed Bad_Type\nfunc Run() {}",
		"//argyll:step\n//argyll:embed shared\nfunc Run() {}\n\n" +
			"//argyll:step\n//argyll:embed shared\nfunc Walk() {}",
		"//argyll:step\nfunc Run() {}\n\n" +
			"//argyll:step\n//argyll:embed run\nfunc Walk() {}",
	} {
		_, err := renderSource(t, src)
		assert.ErrorIs(t, err, generator.ErrBadDirective)
	}
}

func TestGeneratedServer(t *testing.T) {
	src := "package main\n\n//argyll:step\nfunc Run() {}\n"
	out, err := renderFile(t, src, true)
	assert.NoError(t, err)
	text := string(out)

	assert.Contains(t, text, "func main()")
	assert.Contains(t, text, "gen.Serve(context.Background(), steps...)")
	assert.Contains(t, text, `slog.Info("Argyll step invoked",`)
	assert.Contains(t, text, `Invoke: logged("run", gen.Invoke(`)
	assert.Contains(t, text, `slog.Any("error", err)`)
	assert.NotContains(t, text, "ArgyllServiceSteps")
}

func TestGeneratedSurfaceLogging(t *testing.T) {
	src, err := render(t, "../../../example")
	assert.NoError(t, err)
	text := string(src)

	assert.NotContains(t, text, `"log/slog"`)
	assert.NotContains(t, text, "logged")
}

func TestGeneratedServerPackage(t *testing.T) {
	_, err := renderSourceWithServer(t, "//argyll:step\nfunc Run() {}", true)
	assert.ErrorIs(t, err, generator.ErrServerPackage)
}

func TestGeneratedServerMain(t *testing.T) {
	src := "package main\n\nfunc main() {}\n\n" +
		"//argyll:step\nfunc Run() {}\n"
	_, err := renderFile(t, src, true)
	assert.ErrorIs(t, err, generator.ErrMainDeclared)
}

func TestContractInference(t *testing.T) {
	st := steps(t, "../../../example")["calculate-risk"]
	assert.Equal(t, api.Name("Calculate Risk"), st.Name)
	assert.Equal(t, api.StepTypeService, st.Type)
	assert.Equal(t, api.HandlingMemoized, st.Handling)

	attrs := st.Attributes
	assert.True(t, attrs["customer_id"].IsRequired())
	assert.True(t, attrs["approved"].IsOutput())

	// a pointer field is an optional attribute
	assert.True(t, attrs["note"].IsOptional())

	// an error is control-plane information, never a step output
	assert.NotContains(t, attrs, api.Name("err"))
}

func TestWrapContract(t *testing.T) {
	src, err := render(t, "../../../example")
	assert.NoError(t, err)
	text := string(src)

	st := steps(t, "../../../example")["score-customer"]
	assert.Contains(t, st.Attributes, api.Name("customer-id"))
	assert.Contains(t, text, "r0, r1, err := ScoreCustomer(in.CustomerId, in.Amount)")
	assert.Contains(t, text, "return ScoreCustomerOut{Score: r0, Approved: r1}, nil")
}

func TestWrapInference(t *testing.T) {
	src, err := render(t, "../../../example")
	assert.NoError(t, err)
	text := string(src)
	byID := steps(t, "../../../example")

	// an ID beside the attribute spec, inputs inferred from the parameters
	assert.Contains(t, byID, api.StepID("rate-customer-v2"))
	assert.Contains(t, text, "type RateCustomerIn struct {\n\t\tCustomerId")

	// both sides inferred, from named parameters and named results
	assert.Contains(t, byID, api.StepID("grade-customer"))
	assert.Contains(t, text, "type GradeCustomerIn struct {\n\t\tCustomerId")
	assert.Contains(t, text, "type GradeCustomerOut struct {\n\t\tScore")
}

func TestStepContext(t *testing.T) {
	src := "import \"github.com/argyll-systems/argyll/sdk/go\"\n" +
		"type Ctx = argyll.StepContext\n" +
		"type Args struct { Order string `argyll:\"compensated:true\"` }\n" +
		"//argyll:step\n//argyll:compensate Undo\n" +
		"func Run(ctx Ctx, in Args) {}\n" +
		"func Undo(ctx Ctx, in Args) error { return nil }\n" +
		"//argyll:wrap (order-id) -> (reservation)\n//argyll:compensate Release\n" +
		"func Reserve(ctx argyll.StepContext, id string) string { return id }\n" +
		"func Release(ctx argyll.StepContext, reservation string) {}\n" +
		"//argyll:wrap\nfunc Audit(ctx argyll.StepContext) {}\n"
	steps := sourceSteps(t, src)
	assert.Len(t, steps["run"].Attributes, 1)
	assert.Len(t, steps["reserve"].Attributes, 2)
	assert.Empty(t, steps["audit"].Attributes)

	out, err := renderSource(t, src)
	assert.NoError(t, err)
	text := string(out)
	for _, want := range []string{
		"gen.InvokeCtx(",
		"gen.CompCtx(",
		"gen.EmbedInvokeCtx(",
		"gen.EmbedCompCtx(",
		"Run(ctx, in)",
		"Undo(ctx, in)",
		"Reserve(ctx, in.OrderId)",
		"Release(ctx, in.Reservation)",
		"Audit(ctx)",
	} {
		assert.Contains(t, text, want)
	}
}

func TestZeroOutputStep(t *testing.T) {
	src, err := render(t, "../../../example")
	assert.NoError(t, err)
	text := string(src)

	assert.Contains(t, steps(t, "../../../example"), api.StepID("audit"))
	assert.Contains(t, text, "codec.Struct[struct{}]()")
	assert.Contains(t, text, "return struct{}{}, Audit(in)")
}

func TestCompositeCodecs(t *testing.T) {
	src, err := render(t, "../../../example")
	assert.NoError(t, err)
	text := string(src)

	assert.Contains(t, text, "codec.Map(codec.Number[int]())")
	assert.Contains(t, text, "codec.Slice(codec.Text[string]())")
	assert.Contains(t, text, "codec.Optional(codec.Text[string]())")

	attrs := steps(t, "../../../example")["enroll"].Attributes
	assert.Contains(t, attrs, api.Name("address"))
	assert.Contains(t, attrs, api.Name("limits"))
}

func TestFieldTags(t *testing.T) {
	src, err := render(t, "../../../example")
	assert.NoError(t, err)
	text := string(src)

	attrs := steps(t, "../../../example")["enroll"].Attributes
	assert.Contains(t, attrs, api.Name("iso_currency"))
	assert.Contains(t, text, `codec.Field("iso_currency"`)

	// a tag of "-" keeps the field off the wire entirely
	assert.NotContains(t, text, "scratch")
	assert.NotContains(t, text, "Scratch")
}

func TestMappingName(t *testing.T) {
	src := "type In struct { Value string `argyll:\"outer;mapping:inner\"` }\n" +
		"//argyll:step\nfunc Run(in In) {}\n"
	out, err := renderSource(t, src)
	assert.NoError(t, err)
	assert.Contains(t, string(out), `codec.Field("inner"`)
}

func TestAttributeScripts(t *testing.T) {
	src := "type In struct {\n" +
		"Argyll string `argyll-match:\"argyll:value.ready\" argyll-mapping:\"argyll:value\"`\n" +
		"Lua string `argyll-match:\"lua:value = true; return value\"`\n" +
		"}\n" +
		"type Out struct { Value string `argyll-mapping:\"argyll:value\"` }\n" +
		"//argyll:step\nfunc Run(in In) Out { return Out{} }\n"
	attrs := sourceSteps(t, src)["run"].Attributes
	assert.Equal(t,
		&api.ScriptConfig{
			Language: "argyll",
			Source:   "value.ready",
		},
		attrs["argyll"].Required.Match)
	assert.Equal(t,
		&api.ScriptConfig{
			Language: "argyll",
			Source:   "value",
		},
		attrs["argyll"].Required.Mapping.Selector)
	assert.Equal(t,
		&api.ScriptConfig{
			Language: "lua",
			Source:   "value = true; return value",
		},
		attrs["lua"].Required.Match)
	assert.Equal(t,
		&api.ScriptConfig{
			Language: "argyll",
			Source:   "value",
		},
		attrs["value"].Output.Mapping.Selector)
}

func TestAttributeProps(t *testing.T) {
	attrs := steps(t, "../../../example")["charge-card-v2"].Attributes

	assert.True(t, attrs["order_id"].Required.ForEach)
	assert.Equal(t, api.InputCollectAll, attrs["order_id"].Required.Collect)

	assert.True(t, attrs["note"].IsOptional())
	assert.Equal(t, int64(5000), attrs["currency"].Optional.Deadline)
	assert.Equal(t, "flow_id", attrs["flow"].Meta.Key)
	assert.Equal(t, "argyll", attrs["amount"].Required.Match.Language)

	// a default or const value reaches the engine as JSON
	assert.Equal(t, `"USD"`, attrs["currency"].Optional.Default)
	assert.Equal(t, `"stripe"`, attrs["gateway"].Const.Value)
	assert.Equal(t, "value > 0", attrs["amount"].Required.Match.Source)
}

func TestMetaKey(t *testing.T) {
	src := "type In struct {\n" +
		"WorkToken string `argyll:\"role:meta\"`\n" +
		"Step string `argyll:\"step_id;role:meta\"`\n" +
		"Flow string `argyll:\"role:meta;key:flow_id\"`\n" +
		"}\n" +
		"//argyll:step\nfunc Run(in In) {}\n"
	attrs := sourceSteps(t, src)["run"].Attributes
	assert.Equal(t, "work_token", attrs["work_token"].MetaKey())
	assert.Equal(t, "step_id", attrs["step_id"].MetaKey())
	assert.Equal(t, "flow_id", attrs["flow"].MetaKey())
}

func TestFeedID(t *testing.T) {
	src := "type In struct {\n" +
		"OrderTotal int `argyll:\"role:feed\"`\n" +
		"Orders int `argyll:\"order_count;role:feed\"`\n" +
		"Revenue int `argyll:\"role:feed;id:daily-revenue\"`\n" +
		"}\n" +
		"//argyll:step\nfunc Run(in In) {}\n"
	attrs := sourceSteps(t, src)["run"].Attributes
	assert.Equal(t, api.FeedID("order_total"), attrs["order_total"].FeedID())
	assert.Equal(t, api.FeedID("order_count"), attrs["order_count"].FeedID())
	assert.Equal(t, api.FeedID("daily-revenue"), attrs["revenue"].FeedID())
}

func TestStepConfig(t *testing.T) {
	byID := steps(t, "../../../example")
	st := byID["charge-card-v2"]

	assert.Equal(t, api.Name("Charge Card (v2)"), st.Name)
	assert.Equal(t, int64(2500), st.HTTP.Invoke.Timeout)
	assert.Equal(t, api.ScriptLangArgyll, st.Predicate.Language)
	assert.Equal(t, "amount > 0", st.Predicate.Source)

	// the endpoints are paths until the step server knows its own host
	assert.Equal(t, "/charge-card-v2", st.HTTP.Invoke.Endpoint)
	assert.Equal(t, "/health", st.HTTP.Health)

	// the conventional ID and name are gone entirely
	assert.NotContains(t, byID, api.StepID("charge-card"))
}

func TestPredicate(t *testing.T) {
	src := "//argyll:step one\n" +
		"//argyll:predicate argyll:active\n" +
		"func One() {}\n" +
		"//argyll:step two\n" +
		"//argyll:predicate lua:ready = true; return ready\n" +
		"func Two() {}\n" +
		"//argyll:step three\n" +
		"//argyll:predicate lua:custom:ready()\n" +
		"func Three() {}\n"
	byID := sourceSteps(t, src)
	assert.Equal(t,
		&api.ScriptConfig{
			Language: "argyll",
			Source:   "active",
		},
		byID["one"].Predicate)
	assert.Equal(t,
		&api.ScriptConfig{
			Language: "lua",
			Source:   "ready = true; return ready",
		},
		byID["two"].Predicate)
	assert.Equal(t,
		&api.ScriptConfig{
			Language: "lua",
			Source:   "custom:ready()",
		},
		byID["three"].Predicate)
}

func TestWorkConfig(t *testing.T) {
	src := "//argyll:step\n" +
		"//argyll:work backoff_type:exponential;max_retries:3\n" +
		"//argyll:work init_backoff:100;max_backoff:5000;parallelism:4\n" +
		"//argyll:work memo_ttl:60000\n" +
		"func Run() {}\n"
	assert.Equal(t, &api.WorkConfig{
		BackoffType: "exponential",
		MaxRetries:  3,
		InitBackoff: 100,
		MaxBackoff:  5000,
		Parallelism: 4,
		MemoTTL:     60000,
	}, sourceSteps(t, src)["run"].WorkConfig)
}

func TestMetricsDirective(t *testing.T) {
	src := "//argyll:step\n" +
		"//argyll:metrics took:argyll:elapsed;tries:lua:return work.attempts.max\n" +
		"//argyll:metrics ok:argyll:succeeded\n" +
		"func Run() {}\n"
	metric := func(sel *api.ScriptConfig) *api.AttributeSpec {
		return &api.AttributeSpec{
			Role:   api.RoleMetric,
			Metric: &api.MetricConfig{Selector: sel},
		}
	}
	attrs := sourceSteps(t, src)["run"].Attributes
	assert.Equal(t, api.AttributeSpecs{
		"took": metric(&api.ScriptConfig{
			Language: api.ScriptLangArgyll,
			Source:   "elapsed",
		}),
		"tries": metric(&api.ScriptConfig{
			Language: api.ScriptLangLua,
			Source:   "return work.attempts.max",
		}),
		"ok": metric(&api.ScriptConfig{
			Language: api.ScriptLangArgyll,
			Source:   "succeeded",
		}),
	}, attrs)
}

func TestRecursiveCodec(t *testing.T) {
	src, err := render(t, "../../../example")
	assert.NoError(t, err)
	text := string(src)

	// a self-referential codec cannot be a plain var initializer
	assert.Contains(t, text, "var codecNodeImpl codec.Codec[Node]")
	assert.Contains(t, text, "codecNode := codec.Ref(&codecNodeImpl)")
	assert.Contains(t, text, "codecNodeImpl = codec.Struct(")
	assert.Contains(t, text, "codec.Slice(codecNode)")
	assert.Contains(t, text, "codec.Optional(codecNode)")

	// non-recursive codecs stay plain
	assert.Contains(t, text, "codecRiskArgs := codec.Struct(")
}

func TestNoDirectives(t *testing.T) {
	src, err := render(t, "./testdata/nodirectives")
	assert.NoError(t, err)
	assert.Nil(t, src)

	src, err = renderSource(t, "//argyll:stepper\nfunc Run() {}")
	assert.NoError(t, err)
	assert.Nil(t, src)
}

func TestDiagnostics(t *testing.T) {
	tests := map[string]struct {
		pattern string
		wants   []string
	}{
		"step arity": {
			pattern: "./testdata/badstep",
			wants:   []string{"TooManyArgs", "zero or one argument struct"},
		},
		"wrap arity": {
			pattern: "./testdata/badwrap",
			wants:   []string{"Add", "declares 2 outputs but returns 1"},
		},
		"tag syntax": {
			pattern: "./testdata/badsteptags",
			wants:   []string{"//argyll:tags has an empty tag"},
		},
		"attribute type": {
			pattern: "./testdata/badtype",
			wants:   []string{"chan int"},
		},
		"named composite": {
			pattern: "./testdata/badnamed",
			wants:   []string{"unsupported attribute type: Tags"},
		},
		"map key type": {
			pattern: "./testdata/badmapkey",
			wants:   []string{"int keys"},
		},
		"tag option": {
			pattern: "./testdata/badtag",
			wants:   []string{`unknown property "omitempty" on Amount`},
		},
		"tag name": {
			pattern: "./testdata/badtagname",
			wants:   []string{`bad attribute name: "order amount"`},
		},
		"step ID": {
			pattern: "./testdata/badid",
			wants:   []string{`bad step ID "Charge_Card"`},
		},
		"step attributes": {
			pattern: "./testdata/badstepattrs",
			wants:   []string{"//argyll:step takes no attribute spec"},
		},
		"step option": {
			pattern: "./testdata/badstepopt",
			wants:   []string{`unknown property "domain"`},
		},
		"field attributes": {
			pattern: "./testdata/badfieldattrs",
			wants:   []string{"a field tag can only name one attribute: Amount"},
		},
		"role mismatch": {
			pattern: "./testdata/badroles",
			wants:   []string{`"default" needs role "optional" on Amount`},
		},
		"output role": {
			pattern: "./testdata/badoutopt",
			wants:   []string{`an output takes no role "optional" on Score`},
		},
		"option value": {
			pattern: "./testdata/badoptvalue",
			wants:   []string{`"default" is not key:value`},
		},
		"for each role": {
			pattern: "./testdata/badforeach",
			wants:   []string{`"for_each" needs role "required" on Amount`},
		},
		"unnamed result": {
			pattern: "./testdata/badinfer",
			wants:   []string{"Add result 1 is unnamed"},
		},
		"unnamed parameter": {
			pattern: "./testdata/badinferin",
			wants:   []string{"Add parameter 1 is unnamed"},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := render(t, tt.pattern)
			if !assert.Error(t, err) {
				return
			}
			for _, want := range tt.wants {
				assert.Contains(t, err.Error(), want)
			}
			assert.Contains(t, err.Error(), "steps.go")
		})
	}
}

func TestAdditionalDiagnostics(t *testing.T) {
	tests := map[string]struct {
		src     string
		want    string
		wantErr error
	}{
		"step input is a struct": {
			src:  "//argyll:step\nfunc Bad(in int) {}",
			want: "int is not a struct",
		},
		"step has at most one input": {
			src: "//argyll:step\n" +
				"func Bad(left, right struct{}) {}",
			want: "takes zero or one argument struct",
		},
		"step output is a struct": {
			src: "//argyll:step\n" +
				"func Bad(in struct{}) int { return 0 }",
			want: "int is not a struct",
		},
		"step has at most two results": {
			src: "//argyll:step\n" +
				"func Bad(in struct{}) (int, int) { return 0, 0 }",
			want: "returns more than an outputs struct and an error",
		},
		"directive is not allowed on a method": {
			src: "type T struct{}\n" +
				"//argyll:step\nfunc (T) Bad(in struct{}) {}",
			want: "must be a plain generic-free function",
		},
		"directive is not allowed on a generic function": {
			src: "//argyll:step\n" +
				"func Bad[T any](in struct{}) {}",
			want: "must be a plain generic-free function",
		},
		"compensator exists": {
			src: "//argyll:step\n//argyll:compensate Missing\n" +
				"func Run() {}",
			want: "compensator Missing not found",
		},
		"compensator takes one struct": {
			src: "type In struct{}\ntype Out struct{}\n" +
				"//argyll:step\n//argyll:compensate Undo\n" +
				"func Run(In) Out { return Out{} }\n" +
				"func Undo(Out, In) {}",
			want: "compensator Undo takes zero or one argument struct",
		},
		"embedded structs do not collide on a field": {
			src: "type In struct{ Status string }\n" +
				"type Out struct{ Status string `argyll:\"state\"` }\n" +
				"type Args struct{ In; Out }\n" +
				"//argyll:step\nfunc Run(in Args) {}",
			want: "ambiguous embedded field: field Status",
		},
		"embedded structs do not collide on an attribute": {
			src: "type In struct{ Status string }\n" +
				"type Out struct{ Other string `argyll:\"status\"` }\n" +
				"type Args struct{ In; Out }\n" +
				"//argyll:step\nfunc Run(in Args) {}",
			want: "ambiguous embedded field: attribute \"status\"",
		},
		"compensator fields are selected": {
			src: "type In struct { Value string }\n" +
				"type UndoArgs struct { Value string }\n" +
				"//argyll:step\n//argyll:compensate Undo\n" +
				"func Run(In) {}\nfunc Undo(UndoArgs) {}",
			want: "field value is not compensated",
		},
		"compensator field types match": {
			src: "type In struct { Value string `argyll:\"compensated:true\"` }\n" +
				"type UndoArgs struct { Value int }\n" +
				"//argyll:step\n//argyll:compensate Undo\n" +
				"func Run(In) {}\nfunc Undo(UndoArgs) {}",
			want: "field value has type int; want string",
		},
		"compensator returns only error": {
			src: "//argyll:step\n//argyll:compensate Undo\n" +
				"func Run() {}\nfunc Undo() int { return 0 }",
			want: "must return nothing or error",
		},
		"compensator directive names a function": {
			src:  "//argyll:step\n//argyll:compensate\nfunc Run() {}",
			want: "needs a function name",
		},
		"compensator timeout is milliseconds": {
			src: "//argyll:step\n//argyll:compensate Undo;timeout:soon\n" +
				"func Run() {}\nfunc Undo() {}",
			want: "timeout\" needs milliseconds",
		},
		"compensator properties are known": {
			src: "//argyll:step\n//argyll:compensate Undo;retries:3\n" +
				"func Run() {}\nfunc Undo() {}",
			want: `unknown property "retries"`,
		},
		"wrap input count matches": {
			src: "//argyll:wrap (left) -> ()\n" +
				"func Bad(left, right int) {}",
			want: "declares 1 inputs but takes 2",
		},
		"wrap inputs are parenthesized": {
			src:  "//argyll:wrap () -> result\nfunc Bad() int { return 0 }",
			want: "attributes \"result\" are not parenthesized",
		},
		"wrap inputs have a closing parenthesis": {
			src:  "//argyll:wrap (left -> ()\nfunc Bad(left int) {}",
			want: "attributes \"(left\" are not parenthesized",
		},
		"wrap inputs have names": {
			src:  "//argyll:wrap (left, ) -> ()\nfunc Bad(left int) {}",
			want: "bad attribute name",
		},
		"handling is not a generator property": {
			src: "//argyll:step;handling:memoized\n" +
				"func Bad(in struct{}) {}",
			want: `unknown property "handling"`,
		},
		"memoize takes no value": {
			src: "//argyll:step\n//argyll:memoize sometimes\n" +
				"func Bad() {}",
			want: "memoize takes no value",
		},
		"memoize and compensate are exclusive": {
			src: "//argyll:step\n//argyll:memoize\n" +
				"//argyll:compensate Undo\nfunc Bad() {}\nfunc Undo() {}",
			want: "memoize and //argyll:compensate are mutually exclusive",
		},
		"timeout is milliseconds": {
			src: "//argyll:step\n//argyll:http timeout:soon\n" +
				"func Bad(in struct{}) {}",
			want: "timeout\" needs milliseconds",
		},
		"http properties need http": {
			src:  "//argyll:step;timeout:2\nfunc Bad() {}",
			want: `unknown property "timeout"`,
		},
		"parallelism is an integer": {
			src: "//argyll:step\n//argyll:work parallelism:many\n" +
				"func Bad(in struct{}) {}",
			want: "parallelism\" needs an integer",
		},
		"metrics need options": {
			src:  "//argyll:step\n//argyll:metrics\nfunc Bad() {}",
			want: "takes key:value options",
		},
		"metrics need a script": {
			src:     "//argyll:step\n//argyll:metrics took:lua:\nfunc Bad() {}",
			wantErr: generator.ErrScriptExpected,
		},
		"metrics need their own names": {
			src: "//argyll:step\n//argyll:metrics took:elapsed\n" +
				"func Bad(in struct{ Took int }) {}",
			want: `metric "took" is already an attribute`,
		},
		"work needs options": {
			src:  "//argyll:step\n//argyll:work\nfunc Bad() {}",
			want: "takes key:value options",
		},
		"work properties need work": {
			src: "//argyll:step\n//argyll:http parallelism:2\n" +
				"func Bad() {}",
			want: `unknown property "parallelism"`,
		},
		"predicate needs a script": {
			src:     "//argyll:step\n//argyll:predicate\nfunc Bad() {}",
			wantErr: generator.ErrScriptExpected,
		},
		"predicate does not repeat": {
			src: "//argyll:step\n//argyll:predicate lua:return true\n" +
				"//argyll:predicate lua:return false\nfunc Bad() {}",
			want: "predicate repeats",
		},
		"predicate requires a language": {
			src:     "//argyll:step\n//argyll:predicate return true\nfunc Bad() {}",
			wantErr: generator.ErrScriptExpected,
		},
		"predicate property needs directive": {
			src: "//argyll:step\n" +
				"//argyll:http predicate:return true\nfunc Bad() {}",
			want: `unknown property "predicate"`,
		},
		"http needs options": {
			src: "//argyll:step\n//argyll:http\n" +
				"func Bad(in struct{}) {}",
			want: "takes key:value options",
		},
		"http has no head": {
			src: "//argyll:step\n//argyll:http stray;timeout:2\n" +
				"func Bad(in struct{}) {}",
			want: "takes key:value options",
		},
		"roles are known": {
			src: "type In struct { Value string `argyll:\";role:weird\"` }\n" +
				"//argyll:step\nfunc Bad(in In) {}",
			want: "unknown role",
		},
		"collect needs an input": {
			src: "type In struct { Value string `argyll:\";role:const;collect:all\"` }\n" +
				"//argyll:step\nfunc Bad(in In) {}",
			want: "collect\" needs role",
		},
		"for each must be true": {
			src: "type In struct { Value string `argyll:\";for_each:sometimes\"` }\n" +
				"//argyll:step\nfunc Bad(in In) {}",
			want: "for_each\" needs true or false",
		},
		"match needs a required input": {
			src: "type In struct { Value *string `argyll-match:\"return true\"` }\n" +
				"//argyll:step\nfunc Bad(in In) {}",
			want: "argyll-match\" needs role",
		},
		"mapping needs an input or output": {
			src: "type In struct { Value string `argyll:\";role:const;mapping:x\"` }\n" +
				"//argyll:step\nfunc Bad(in In) {}",
			want: "mapping\" needs role",
		},
		"wrap input type is supported": {
			src:  "//argyll:wrap (value) -> ()\nfunc Bad(value chan int) {}",
			want: "unsupported attribute type",
		},
		"wrap output type is supported": {
			src: "//argyll:wrap () -> (value)\n" +
				"func Bad() chan int { return nil }",
			want: "unsupported attribute type",
		},
		"nested types are supported": {
			src: "type In struct { Value []chan int }\n" +
				"//argyll:step\nfunc Bad(in In) {}",
			want: "unsupported attribute type",
		},
		"basic types are supported": {
			src: "type In struct { Value complex64 }\n" +
				"//argyll:step\nfunc Bad(in In) {}",
			want: "unsupported attribute type",
		},
		"step directive options are valid": {
			src:  "//argyll:step;bad\nfunc Bad(in struct{}) {}",
			want: "invalid argyll option",
		},
		"http options are valid": {
			src: "//argyll:step\n//argyll:http;bad\n" +
				"func Bad(in struct{}) {}",
			want: "invalid argyll option",
		},
		"default needs an optional input": {
			src: "type In struct { Value string `argyll:\";default:x\"` }\n" +
				"//argyll:step\nfunc Bad(in In) {}",
			want: "default\" needs role",
		},
		"value needs a const": {
			src: "type In struct { Value string `argyll:\";value:x\"` }\n" +
				"//argyll:step\nfunc Bad(in In) {}",
			want: "value\" needs role",
		},
		"key needs metadata": {
			src: "type In struct { Value string `argyll:\";key:x\"` }\n" +
				"//argyll:step\nfunc Bad(in In) {}",
			want: "key\" needs role",
		},
		"id needs a feed": {
			src: "type In struct { Value string `argyll:\"id:orders\"` }\n" +
				"//argyll:step\nfunc Bad(in In) {}",
			want: "id\" needs role",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := renderSource(t, tt.src)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			assert.ErrorContains(t, err, tt.want)
		})
	}
}

func TestStepShapesAndProps(t *testing.T) {
	src := "import \"errors\"\n" +
		"type In struct {\n" +
		"Required string `argyll:\";mapping:source\"`\n" +
		"Optional *string `argyll:\";collect:all;for_each:true;mapping:fallback\"`\n" +
		"}\n" +
		"type Out struct { Result string `argyll:\";mapping:result\"` }\n" +
		"//argyll:step\nfunc Empty() {}\n" +
		"//argyll:step\nfunc EmptyError() error { return errors.New(\"bad\") }\n" +
		"//argyll:step\nfunc Source() Out { return Out{} }\n" +
		"//argyll:step\nfunc SourceError() (Out, error) { return Out{}, nil }\n" +
		"//argyll:step\nfunc NoResult(in In) {}\n" +
		"//argyll:step\nfunc ErrorOnly(in In) error { return errors.New(\"bad\") }\n" +
		"//argyll:step\nfunc ResultOnly(in In) Out { return Out{} }\n" +
		"//argyll:step\nfunc ResultError(in In) (Out, error) { return Out{}, nil }\n"

	out, err := renderSource(t, src)
	assert.NoError(t, err)
	assert.Contains(t, string(out), "Empty()")
	assert.Contains(t, string(out), "return struct{}{}, EmptyError()")
	assert.Contains(t, string(out), "return Source(), nil")
	assert.Contains(t, string(out), "return SourceError()")
	assert.Contains(t, string(out), "NoResult(in)")
	assert.Contains(t, string(out), "return struct{}{}, ErrorOnly(in)")
	assert.Contains(t, string(out), "return ResultOnly(in), nil")
	assert.Contains(t, string(out), "return ResultError(in)")
}

func TestCompensate(t *testing.T) {
	src := "type In struct { Value string `argyll:\"compensated:true\"` }\n" +
		"type Out struct { ID string `argyll:\"compensated:true\"` }\n" +
		"type UndoArgs struct { ID string }\n" +
		"//argyll:step\n//argyll:compensate Undo;timeout:2500\n" +
		"func Run(in In) (Out, error) { return Out{}, nil }\n" +
		"func Undo(UndoArgs) error { return nil }\n" +
		"//argyll:wrap\n//argyll:compensate Unwrap\n" +
		"func Wrapped(value string) (result int) { return 0 }\n" +
		"func Unwrap(result int) {}\n"
	src += "//argyll:step\n//argyll:compensate Reset\n" +
		"func Empty() {}\nfunc Reset() {}\n"

	out, err := renderSource(t, src)
	assert.NoError(t, err)
	text := string(out)
	assert.Contains(t, text, "/run/compensate")

	byID := sourceSteps(t, src)
	assert.Equal(t, &api.HTTPAction{
		Endpoint: "/run/compensate",
		Timeout:  2500,
	}, byID["run"].HTTP.Compensate)
	assert.Equal(t, api.HandlingCompensated, byID["run"].Handling)
	assert.True(t, byID["run"].Attributes["value"].Compensated)
	assert.Equal(t, &api.AttributeSpec{
		Output:      &api.OutputConfig{},
		Role:        api.RoleOutput,
		Compensated: true,
	}, byID["wrapped"].Attributes["result"])
	assert.Contains(t, text, "type WrappedCompIn struct")
	assert.NotContains(t, text, "CompensateIn")
	assert.Contains(t, text, "return Undo(in)")
	assert.Contains(t, text, "Unwrap(in.Result)\n")
	assert.Contains(t, text, "Reset()\n")
	assert.Contains(t, text, "Compensate: gen.Comp(")
}

func TestEmbeddedFields(t *testing.T) {
	src := "type In struct { Value string `argyll:\"compensated:true\"` }\n" +
		"type Out struct { ID string `argyll:\"compensated:true\"` }\n" +
		"type UndoArgs struct { In; Out }\n" +
		"//argyll:step\n//argyll:compensate Undo\n" +
		"func Run(in In) (Out, error) { return Out{}, nil }\n" +
		"func Undo(UndoArgs) error { return nil }\n"

	out, err := renderSource(t, src)
	assert.NoError(t, err)
	text := string(out)
	assert.Contains(t, text, `codec.Field("value", codec.Text[string](),`)
	assert.Contains(t, text, `codec.Field("id", codec.Text[string](),`)
	assert.Contains(t, text, "return &v.Value")
	assert.Contains(t, text, "return &v.ID")
	assert.NotContains(t, text, `codec.Field("in"`)
	assert.Contains(t, text, "return Undo(in)")
}

func TestMemoization(t *testing.T) {
	src := "//argyll:step\n//argyll:memoize\nfunc Run() {}"
	assert.Equal(t, api.HandlingMemoized, sourceSteps(t, src)["run"].Handling)
}

func TestGenerateIsIdempotent(t *testing.T) {
	_, err := generator.Generate(".", false, "../../../example")
	assert.NoError(t, err)

	written, err := generator.Generate(".", false, "../../../example")
	assert.NoError(t, err)
	assert.Empty(t, written)
}

func TestGenerateStale(t *testing.T) {
	dir := filepath.Join("testdata", "nodirectives")
	path := filepath.Join(dir, generator.GeneratedFile)
	assert.NoError(t, os.WriteFile(path, []byte("package nodirectives\n"), generator.FileMode))

	_, err := generator.Generate(".", false, "./"+dir)
	assert.NoError(t, err)
	assert.NoFileExists(t, path)
}

func TestGenerateTemporary(t *testing.T) {
	path := writeSource(t, "//argyll:step\nfunc Run(in struct{}) {}")
	written, err := generator.Generate(".", false, "file="+path)
	assert.NoError(t, err)
	assert.Len(t, written, 1)

	written, err = generator.Generate(".", false, "file="+path)
	assert.NoError(t, err)
	assert.Empty(t, written)
}

func TestGenerateError(t *testing.T) {
	path := writeSource(t, "//argyll:step\nfunc Bad(in int) {}")
	_, err := generator.Generate(".", false, "file="+path)
	assert.Error(t, err)
}

func TestLoadError(t *testing.T) {
	_, err := generator.Load(filepath.Join(t.TempDir(), "missing"), ".")
	assert.ErrorIs(t, err, generator.ErrLoadFailed)
}

func TestTags(t *testing.T) {
	byID := steps(t, "../../../example")

	assert.Equal(t, api.Tags{"domain:risk", "scoring"}, byID["calculate-risk"].Tags)

	// a step without tags directives declares none
	assert.Empty(t, byID["greet"].Tags)
}

func TestDescription(t *testing.T) {
	byID := steps(t, "../../../example")

	assert.Equal(t, "score a customer for risk", byID["calculate-risk"].Description)
	assert.Empty(t, byID["greet"].Description)
}

func TestDescriptionRepeats(t *testing.T) {
	src := "//argyll:step\n" +
		"//argyll:description one\n" +
		"//argyll:description two\n" +
		"func Run() {}"
	_, err := renderSource(t, src)
	assert.ErrorContains(t, err, "//argyll:description repeats")
}

func TestDescriptionEmpty(t *testing.T) {
	src := "//argyll:step\n//argyll:description\nfunc Run() {}"
	_, err := renderSource(t, src)
	assert.ErrorContains(t, err, "//argyll:description needs a description")
}

func TestTagsRepeatedAndSorted(t *testing.T) {
	src := "//argyll:step\n" +
		"//argyll:tags domain:risk; example\n" +
		"//argyll:tags domain:payments; example\n" +
		"func Run() {}"
	assert.Equal(t,
		api.Tags{"domain:payments", "domain:risk", "example"},
		sourceSteps(t, src)["run"].Tags)
}

func render(t *testing.T, pattern string) ([]byte, error) {
	t.Helper()
	pkgs, err := generator.Load(".", pattern)
	assert.NoError(t, err)
	assert.Len(t, pkgs, 1)
	return generator.Render(pkgs[0], false)
}

func renderSource(t *testing.T, src string) ([]byte, error) {
	return renderSourceWithServer(t, src, false)
}

func renderSourceWithServer(t *testing.T, src string, server bool) ([]byte, error) {
	t.Helper()
	path := writeSource(t, src)
	pkgs, err := generator.Load(".", "file="+path)
	assert.NoError(t, err)
	assert.Len(t, pkgs, 1)
	return generator.Render(pkgs[0], server)
}

func renderFile(t *testing.T, src string, server bool) ([]byte, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "steps.go")
	assert.NoError(t, os.WriteFile(path, []byte(src), generator.FileMode))
	pkgs, err := generator.Load(".", "file="+path)
	assert.NoError(t, err)
	assert.Len(t, pkgs, 1)
	return generator.Render(pkgs[0], server)
}

func writeSource(t *testing.T, src string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "steps.go")
	content := "package sample\n\n" + src + "\n"
	assert.NoError(t, os.WriteFile(path, []byte(content), generator.FileMode))
	return path
}

// sourceSteps returns specifications the generator infers from an ad-hoc source, keyed by step ID
func sourceSteps(t *testing.T, src string) map[api.StepID]*api.Step {
	t.Helper()
	return steps(t, "file="+writeSource(t, src))
}

// steps returns the specifications the generator emits as literals, keyed by step ID
func steps(t *testing.T, pattern string) map[api.StepID]*api.Step {
	t.Helper()
	pkgs, err := generator.Load(".", pattern)
	assert.NoError(t, err)
	assert.Len(t, pkgs, 1)

	specs, err := generator.Steps(pkgs[0])
	assert.NoError(t, err)

	res := map[api.StepID]*api.Step{}
	for _, st := range specs {
		assert.NoError(t, st.Validate())
		res[st.ID] = st
	}
	return res
}
