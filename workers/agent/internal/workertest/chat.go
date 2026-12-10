package workertest

import (
	"bytes"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"golang.org/x/oauth2"

	"github.com/argyll-systems/argyll/chat/contract"
	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/workers/agent/internal/worker"
)

func (s *suite) testChat(t *testing.T) {
	t.Run("answers with argyll tools", func(t *testing.T) {
		model := &fakeModel{responses: []string{
			s.reply(ToolCall{
				ID:        "t1",
				Name:      worker.ChatServer + "__lookup",
				Arguments: `{"name": "acme"}`,
			}),
			s.reply(),
			s.reply(ToolCall{
				ID:        "t2",
				Name:      "reply",
				Arguments: `{}`,
			}),
			s.reply(ToolCall{
				ID:        "t3",
				Name:      "reply",
				Arguments: `{"text": "40 seats"}`,
			}),
		}}
		modelSrv := httptest.NewServer(model)
		defer modelSrv.Close()
		crm := crmServer(t)
		defer crm.Close()
		cfg := s.config(modelSrv.URL)
		cfg.Servers = s.chatServers(crm.URL)

		resp, body := s.postChat(t, cfg, s.chatRequest())
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		var res contract.AgentChatReply
		assert.NoError(t, json.Unmarshal(body, &res))
		assert.Equal(t, "40 seats", res.Reply)
		assert.Equal(t, float64(4*replyInput), res.Usage["input_tokens"])

		first := model.request(0)
		tools := mustJSON(t, s.h.Tools(first))
		assert.Contains(t, tools, `"argyll__lookup"`)
		assert.Contains(t, tools, `"reply"`)
		assert.NotContains(t, tools, `"crm__lookup"`)
		assert.NotContains(t, tools, `"handoff"`)
		assert.Contains(t, mustJSON(t, first), "how many seats")
		assert.Contains(t, mustJSON(t, first), `\"space_id\":\"sales\"`)
		assert.Contains(t, mustJSON(t, s.h.System(first)), "Be brief")
		assert.Contains(t, mustJSON(t, model.request(1)), "acme has 40 seats")
		assert.Contains(t, mustJSON(t, model.request(2)), "Call the `reply` tool")
		assert.Contains(t, mustJSON(t, model.request(3)), "reply takes a non-empty text")
	})

	t.Run("reply takes the UI to a view", func(t *testing.T) {
		model := &fakeModel{responses: []string{
			s.reply(ToolCall{
				ID:        "t1",
				Name:      "reply",
				Arguments: `{"text": "started", "action": {"type": "open_flow"}}`,
			}),
			s.reply(ToolCall{
				ID:        "t2",
				Name:      "reply",
				Arguments: `{"text": "started", "action": "open_flow"}`,
			}),
			s.reply(ToolCall{
				ID:        "t3",
				Name:      "reply",
				Arguments: `{"text": "started", "action": {"type": "open_flow", "flow_id": "f1"}}`,
			}),
		}}
		modelSrv := httptest.NewServer(model)
		defer modelSrv.Close()
		crm := crmServer(t)
		defer crm.Close()
		cfg := s.config(modelSrv.URL)
		cfg.Servers = s.chatServers(crm.URL)

		resp, body := s.postChat(t, cfg, s.chatRequest())
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		var res contract.AgentChatReply
		assert.NoError(t, json.Unmarshal(body, &res))
		assert.Equal(t, "started", res.Reply)
		assert.Equal(t, &contract.ChatAction{
			Type:   contract.ChatActionOpenFlow,
			FlowID: "f1",
		}, res.Action)

		assert.Contains(t, mustJSON(t, s.h.Tools(model.request(0))), `"open_step"`)
		assert.Contains(t, mustJSON(t, model.request(1)), "chat action missing its target")
		assert.Contains(t, mustJSON(t, model.request(2)), "reply arguments invalid")
	})

	t.Run("tools act as the caller", func(t *testing.T) {
		model := &fakeModel{responses: []string{s.reply(ToolCall{
			ID:        "t1",
			Name:      "reply",
			Arguments: `{"text": "hi"}`,
		})}}
		modelSrv := httptest.NewServer(model)
		defer modelSrv.Close()
		crm := crmServer(t)
		defer crm.Close()
		cfg := s.config(modelSrv.URL)
		cfg.Servers = map[string]worker.MCPServer{
			worker.ChatServer: {URL: crm.URL},
		}

		// The server accepts only the caller's token, which the worker passes on
		resp, _ := s.postChatAs(t, cfg, s.chatRequest(), "Bearer "+crmToken)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		resp, _ = s.postChatAs(t, cfg, s.chatRequest(), "Bearer other")
		assert.NotEqual(t, http.StatusOK, resp.StatusCode)

		// The worker's own credentials never stand in for a chat caller
		cfg.Servers = map[string]worker.MCPServer{
			worker.ChatServer: {
				URL:    crm.URL,
				Tokens: oauth2.StaticTokenSource(&oauth2.Token{AccessToken: crmToken}),
			},
		}
		resp, _ = s.postChatAs(t, cfg, s.chatRequest(), "")
		assert.NotEqual(t, http.StatusOK, resp.StatusCode)

		// Nor do the server's configured headers
		cfg.Servers = s.chatServers(crm.URL)
		resp, _ = s.postChatAs(t, cfg, s.chatRequest(), "")
		assert.NotEqual(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("rejects", func(t *testing.T) {
		crm := crmServer(t)
		defer crm.Close()
		cfg := s.config("http://localhost:1")
		cfg.Servers = s.chatServers(crm.URL)
		bare := s.config("http://localhost:1")

		unknown := s.chatRequest()
		unknown.Provider = "unknown"
		empty := s.chatRequest()
		empty.Messages = nil
		for _, tc := range []struct {
			name   string
			cfg    *worker.Config
			body   any
			status int
		}{
			{
				name:   "invalid JSON",
				cfg:    cfg,
				body:   "{",
				status: http.StatusBadRequest,
			},
			{
				name:   "no messages",
				cfg:    cfg,
				body:   empty,
				status: http.StatusBadRequest,
			},
			{
				name:   "unknown provider",
				cfg:    cfg,
				body:   unknown,
				status: http.StatusUnprocessableEntity,
			},
			{
				name:   "no argyll server",
				cfg:    bare,
				body:   s.chatRequest(),
				status: http.StatusUnprocessableEntity,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				resp, _ := s.postChat(t, tc.cfg, tc.body)
				assert.Equal(t, tc.status, resp.StatusCode)
				assert.Equal(t, api.ProblemJSONContentType, resp.Header.Get("Content-Type"))
			})
		}
	})

	t.Run("compacts a long conversation", func(t *testing.T) {
		replies := []string{
			`{"text": "done"}`,
			`{"text": "done", "handoff": "  "}`,
			`{"text": "done", "handoff": "acme wants 40 seats"}`,
			`{"text": "done", "handoff": "unrequested"}`,
			`{"text": "done", "handoff": "tuned"}`,
			`{"text": "done", "handoff": {"note": "an object"}}`,
			`{"text": "done", "handoff": "goals chosen"}`,
		}
		model := &fakeModel{}
		for i, args := range replies {
			model.responses = append(model.responses, s.reply(ToolCall{
				ID:        "t" + strconv.Itoa(i),
				Name:      "reply",
				Arguments: args,
			}))
		}
		modelSrv := httptest.NewServer(model)
		defer modelSrv.Close()
		crm := crmServer(t)
		defer crm.Close()
		cfg := s.config(modelSrv.URL)
		cfg.Servers = s.chatServers(crm.URL)
		post := func(req *contract.AgentChatRequest) contract.AgentChatReply {
			resp, body := s.postChat(t, cfg, req)
			assert.Equal(t, http.StatusOK, resp.StatusCode)
			var res contract.AgentChatReply
			assert.NoError(t, json.Unmarshal(body, &res))
			return res
		}

		long := strings.Repeat("seats ", 900)
		started := &contract.ChatAction{
			Type:   contract.ChatActionOpenFlow,
			FlowID: "flow-9",
		}
		req := s.chatRequest()
		req.Summary = "acme is a customer"
		longMessages := []contract.ChatMessage{
			{Role: contract.ChatRoleUser, Content: long},
			{Role: contract.ChatRoleAssistant, Content: long, Action: started},
			{Role: contract.ChatRoleUser, Content: long},
			{Role: contract.ChatRoleAssistant, Content: long},
			{Role: contract.ChatRoleUser, Content: long},
			{Role: contract.ChatRoleAssistant, Content: long},
			{Role: contract.ChatRoleUser, Content: "how many seats?"},
		}
		req.Messages = longMessages

		// A reply that skips or blanks the handoff stands and keeps the conversation whole
		for range 2 {
			res := post(req)
			assert.Equal(t, "done", res.Reply)
			assert.Empty(t, res.Summary)
			assert.Zero(t, res.Summarized)
		}

		res := post(req)
		assert.Equal(t, "acme wants 40 seats", res.Summary)
		assert.Equal(t, 3, res.Summarized)
		first := model.request(0)
		schema := handoffSchema(s.h.Tools(first))
		if assert.NotNil(t, schema) {
			assert.NotContains(t, schema["required"], "handoff")
		}
		assert.Contains(t, mustJSON(t, first), "acme is a customer")
		assert.Contains(t, mustJSON(t, first), "flow-9")

		// Long messages among the verbatim ones leave the conversation whole
		req.Messages = req.Messages[len(req.Messages)-keptMessages-1:]
		res = post(req)
		assert.Empty(t, res.Summary)
		assert.NotContains(t, mustJSON(t, s.h.Tools(model.request(3))), `"handoff"`)

		// Tuned settings compact short conversations, keeping fewer messages verbatim
		cfg.Compaction = worker.Compaction{
			Tokens: 1,
			Keep:   2,
		}
		cfg.ChatMaxTokens = 1234
		req.Messages = s.chatRequest().Messages
		res = post(req)
		assert.Equal(t, "tuned", res.Summary)
		assert.Equal(t, 1, res.Summarized)
		assert.Contains(t, mustJSON(t, model.request(4)), "before the last 2 messages")
		assert.Contains(t, mustJSON(t, model.request(4)), "1234")

		// A handoff of any other kind than text leaves the reply whole
		cfg.Compaction = worker.Compaction{}
		req.Messages = longMessages
		res = post(req)
		assert.Equal(t, "done", res.Reply)
		assert.Empty(t, res.Summary)

		// Actions count toward the size, as the model receives them
		goals := &api.Goals{}
		for i := range 1000 {
			goals.Steps = append(goals.Steps, api.StepID("step-"+strconv.Itoa(i)))
		}
		selected := &contract.ChatAction{
			Type:  contract.ChatActionSelectGoals,
			Goals: goals,
		}
		req.Messages = []contract.ChatMessage{
			{Role: contract.ChatRoleUser, Content: "pick every goal"},
			{Role: contract.ChatRoleAssistant, Content: "Selected", Action: selected},
			{Role: contract.ChatRoleUser, Content: "a"},
			{Role: contract.ChatRoleAssistant, Content: "b"},
			{Role: contract.ChatRoleUser, Content: "c"},
			{Role: contract.ChatRoleAssistant, Content: "d"},
			{Role: contract.ChatRoleUser, Content: "e"},
		}
		res = post(req)
		assert.Equal(t, "goals chosen", res.Summary)
		assert.Equal(t, 3, res.Summarized)
	})

	t.Run("provider failure is a problem", func(t *testing.T) {
		model := &fakeModel{status: http.StatusUnauthorized}
		modelSrv := httptest.NewServer(model)
		defer modelSrv.Close()
		crm := crmServer(t)
		defer crm.Close()
		cfg := s.config(modelSrv.URL)
		cfg.Servers = s.chatServers(crm.URL)

		resp, body := s.postChat(t, cfg, s.chatRequest())
		assert.Equal(t, http.StatusBadGateway, resp.StatusCode)
		assert.Equal(t, api.ProblemJSONContentType, resp.Header.Get("Content-Type"))
		assert.Contains(t, string(body), `"status":502`)
	})
}

func (s *suite) chatServers(url string) map[string]worker.MCPServer {
	return map[string]worker.MCPServer{
		worker.ChatServer: crmConfig(url)["crm"],
	}
}

func (s *suite) chatRequest() *contract.AgentChatRequest {
	return &contract.AgentChatRequest{
		Provider: s.h.Provider,
		Model:    testModel,
		Messages: []contract.ChatMessage{
			{Role: contract.ChatRoleUser, Content: "hello"},
			{Role: contract.ChatRoleAssistant, Content: "hi"},
			{Role: contract.ChatRoleUser, Content: "how many seats for acme?"},
		},
		View: &contract.ChatView{SpaceID: "sales", Locale: "de-CH"},
	}
}

// postChat posts a chat as a caller the test MCP server accepts
func (s *suite) postChat(t *testing.T, cfg *worker.Config, body any) (*http.Response, []byte) {
	t.Helper()
	return s.postChatAs(t, cfg, body, "Bearer "+crmToken)
}

// postChatAs posts a chat with the caller's Authorization header, when one is given
func (s *suite) postChatAs(
	t *testing.T, cfg *worker.Config, body any, auth string,
) (*http.Response, []byte) {
	t.Helper()
	srv := httptest.NewServer(s.newWorker(cfg).Handler())
	defer srv.Close()
	data, ok := body.(string)
	if !ok {
		data = mustJSON(t, body)
	}
	req, err := http.NewRequest(
		http.MethodPost, srv.URL+contract.Path, bytes.NewBufferString(data),
	)
	assert.NoError(t, err)
	req.Header.Set("Content-Type", api.JSONContentType)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := http.DefaultClient.Do(req)
	assert.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(resp.Body)
	return resp, buf.Bytes()
}

// handoffSchema finds the tool schema whose properties include handoff, in whichever shape the
// provider's request nests its tools
func handoffSchema(v any) map[string]any {
	var items []any
	switch v := v.(type) {
	case map[string]any:
		if props, ok := v["properties"].(map[string]any); ok && props["handoff"] != nil {
			return v
		}
		items = slices.Collect(maps.Values(v))
	case []any:
		items = v
	}
	for _, item := range items {
		if res := handoffSchema(item); res != nil {
			return res
		}
	}
	return nil
}
