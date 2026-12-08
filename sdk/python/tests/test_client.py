"""Tests for Client and FlowClient."""

import json

import requests
import responses

from argyll import Client
from argyll.errors import ClientError, FlowError
from argyll.types import ActionMode, Handling, StepType


def test_client_initialization():
    client = Client()
    assert client.base_url == "http://localhost:8080"
    assert client.timeout == 30


def test_client_custom_url():
    client = Client(base_url="http://example.com:9000/api")
    assert client.base_url == "http://example.com:9000/api"


def test_client_strips_engine_suffix():
    client = Client(base_url="http://localhost:8080/engine")
    assert client.base_url == "http://localhost:8080"


@responses.activate
def test_client_sends_token(monkeypatch):
    monkeypatch.delenv("ARGYLL_TOKEN_URL", raising=False)
    responses.add(
        responses.GET,
        "http://localhost:8080/engine/steps",
        json={"steps": []},
    )
    with requests.Session() as session:
        session.auth = requests.auth.HTTPBasicAuth("legacy", "password")
        Client(token="explicit", session=session).list_steps()
        Client(session=session).list_steps()

    first, second = responses.calls
    assert first.request.headers["Authorization"] == "Bearer explicit"
    assert second.request.headers["Authorization"].startswith("Basic ")


@responses.activate
def test_list_steps_empty():
    responses.add(
        responses.GET,
        "http://localhost:8080/engine/steps",
        json={"steps": []},
        status=200,
    )

    client = Client()
    steps = client.list_steps()
    assert steps == []


@responses.activate
def test_list_steps_with_data():
    responses.add(
        responses.GET,
        "http://localhost:8080/engine/steps",
        json={
            "steps": [
                {
                    "id": "step-1",
                    "name": "Step 1",
                    "type": "service",
                    "attributes": {
                        "input": {
                            "role": "required",
                        }
                    },
                }
            ],
            "count": 1,
        },
        status=200,
    )

    client = Client()
    steps = client.list_steps()
    assert len(steps) == 1
    assert steps[0].id == "step-1"
    assert steps[0].name == "Step 1"
    assert steps[0].type == StepType.SERVICE


@responses.activate
def test_list_steps_with_list_payload():
    responses.add(
        responses.GET,
        "http://localhost:8080/engine/steps",
        json=[
            {
                "id": "step-1",
                "name": "Step 1",
                "type": "service",
                "attributes": {
                    "input": {
                        "role": "required",
                    }
                },
            }
        ],
        status=200,
    )

    client = Client()
    steps = client.list_steps()
    assert len(steps) == 1
    assert steps[0].id == "step-1"


@responses.activate
def test_register_step():
    responses.add(
        responses.POST,
        "http://localhost:8080/engine/steps",
        json={},
        status=200,
    )

    from argyll.types import HTTPAction, HTTPConfig, Step

    client = Client()
    step = Step(
        id="test-step",
        name="Test",
        type=StepType.SERVICE,
        http=HTTPConfig(
            invoke=HTTPAction(endpoint="http://localhost:8081/test")
        ),
    )
    client.register_step(step)

    assert len(responses.calls) == 1
    assert responses.calls[0].request.url == (
        "http://localhost:8080/engine/steps"
    )


@responses.activate
def test_register_step_error(monkeypatch):
    import argyll.client as client_module

    monkeypatch.setattr(client_module.time, "sleep", lambda _: None)
    responses.add(
        responses.POST,
        "http://localhost:8080/engine/steps",
        json={"error": "Invalid step"},
        status=400,
    )

    from argyll.types import HTTPAction, HTTPConfig, Step

    client = Client()
    step = Step(
        id="test-step",
        name="Test",
        type=StepType.SERVICE,
        http=HTTPConfig(
            invoke=HTTPAction(endpoint="http://localhost:8081/test")
        ),
    )

    try:
        client.register_step(step)
        assert False, "Should have raised ClientError"
    except ClientError as e:
        assert e.status_code == 400

    assert len(responses.calls) == 5


@responses.activate
def test_register_step_conflict():
    responses.add(
        responses.POST,
        "http://localhost:8080/engine/steps",
        json={},
        status=409,
    )
    responses.add(
        responses.PUT,
        "http://localhost:8080/engine/steps/test-step",
        json={},
        status=200,
    )

    from argyll.types import HTTPAction, HTTPConfig, Step

    client = Client()
    step = Step(
        id="test-step",
        name="Test",
        type=StepType.SERVICE,
        http=HTTPConfig(
            invoke=HTTPAction(endpoint="http://localhost:8081/test")
        ),
    )
    client.register_step(step)

    assert [call.request.method for call in responses.calls] == ["POST", "PUT"]


@responses.activate
def test_register_step_update_error(monkeypatch):
    import argyll.client as client_module
    from argyll.types import HTTPAction, HTTPConfig, Step

    monkeypatch.setattr(client_module.time, "sleep", lambda _: None)
    responses.add(
        responses.POST,
        "http://localhost:8080/engine/steps",
        status=409,
    )
    responses.add(
        responses.PUT,
        "http://localhost:8080/engine/steps/test-step",
        status=500,
    )
    step = Step(
        id="test-step",
        name="Test",
        type=StepType.SERVICE,
        http=HTTPConfig(invoke=HTTPAction(endpoint="http://step")),
    )

    try:
        Client().register_step(step)
        assert False, "Should have raised ClientError"
    except ClientError as e:
        assert e.status_code == 500


@responses.activate
def test_update_schema():
    responses.add(
        responses.PUT,
        "http://localhost:8080/engine/schemas/urn%3Aacme%2Fcount",
        json={},
        status=200,
    )

    Client().update_schema("urn:acme/count", {"type": "integer"})

    body = json.loads(responses.calls[0].request.body)
    assert body == {"name": "urn:acme/count", "schema": {"type": "integer"}}


@responses.activate
def test_register_step_retry(monkeypatch):
    import argyll.client as client_module

    monkeypatch.setattr(client_module.time, "sleep", lambda _: None)
    responses.add(
        responses.POST,
        "http://localhost:8080/engine/steps",
        json={"error": "temporary"},
        status=503,
    )
    responses.add(
        responses.POST,
        "http://localhost:8080/engine/steps",
        json={"error": "temporary"},
        status=503,
    )
    responses.add(
        responses.POST,
        "http://localhost:8080/engine/steps",
        json={},
        status=200,
    )

    from argyll.types import HTTPAction, HTTPConfig, Step

    client = Client()
    step = Step(
        id="test-step",
        name="Test",
        type=StepType.SERVICE,
        http=HTTPConfig(
            invoke=HTTPAction(endpoint="http://localhost:8081/test")
        ),
    )

    client.register_step(step)

    assert len(responses.calls) == 3


@responses.activate
def test_register_schema():
    responses.add(
        responses.POST,
        "http://localhost:8080/engine/schemas",
        json={},
        status=201,
    )

    Client().register_schema("count", {"type": "integer"})

    assert len(responses.calls) == 1
    body = json.loads(responses.calls[0].request.body)
    assert body == {"name": "count", "schema": {"type": "integer"}}


@responses.activate
def test_register_schema_conflict():
    responses.add(
        responses.POST,
        "http://localhost:8080/engine/schemas",
        status=409,
    )

    try:
        Client().register_schema("count", {"type": "integer"})
        assert False, "Should have raised ClientError"
    except ClientError as e:
        assert e.status_code == 409

    assert len(responses.calls) == 1


@responses.activate
def test_register_schema_error(monkeypatch):
    import argyll.client as client_module

    monkeypatch.setattr(client_module.time, "sleep", lambda _: None)
    responses.add(
        responses.POST,
        "http://localhost:8080/engine/schemas",
        status=400,
    )

    try:
        Client().register_schema("count", {"type": "integer"})
        assert False, "Should have raised ClientError"
    except ClientError as e:
        assert e.status_code == 400

    assert len(responses.calls) == 5


def test_new_step():
    client = Client()
    builder = client.new_step().with_name("Test Step")
    assert builder._name == "Test Step"
    assert builder._id == "test-step"


def test_new_flow():
    client = Client()
    builder = client.new_flow("flow-123")
    assert builder._flow_id == "flow-123"


def test_flow_client():
    client = Client()
    flow_client = client.flow("flow-123")
    assert flow_client.flow_id == "flow-123"


@responses.activate
def test_flow_client_get_state():
    responses.add(
        responses.GET,
        "http://localhost:8080/engine/flows/flow-123",
        json={"status": "active", "attributes": {}},
        status=200,
    )

    client = Client()
    flow_client = client.flow("flow-123")
    state = flow_client.get_state()
    assert state["status"] == "active"


@responses.activate
def test_flow_client_get_state_error():
    responses.add(
        responses.GET,
        "http://localhost:8080/engine/flows/flow-123",
        json={"error": "Not found"},
        status=404,
    )

    client = Client()
    flow_client = client.flow("flow-123")

    try:
        flow_client.get_state()
        assert False, "Should have raised FlowError"
    except FlowError:
        pass


@responses.activate
def test_list_steps_error():
    responses.add(
        responses.GET,
        "http://localhost:8080/engine/steps",
        json={"error": "Server error"},
        status=500,
    )

    client = Client()
    try:
        client.list_steps()
        assert False, "Should have raised ClientError"
    except ClientError as e:
        assert e.status_code == 500


@responses.activate
def test_parse_step_with_all_fields():
    responses.add(
        responses.GET,
        "http://localhost:8080/engine/steps",
        json={
            "steps": [
                {
                    "id": "complex-step",
                    "name": "Complex Step",
                    "type": "service",
                    "attributes": {
                        "input": {
                            "role": "required",
                            "required": {
                                "collect": "all",
                                "for_each": True,
                                "match": {
                                    "language": "lua",
                                    "source": "return true",
                                },
                                "mapping": {
                                    "name": "source",
                                    "selector": {
                                        "language": "lua",
                                        "source": "return value",
                                    },
                                },
                            },
                        },
                        "optional": {
                            "role": "optional",
                            "optional": {
                                "default": '"fallback"',
                                "deadline": 1000,
                            },
                        },
                        "const": {
                            "role": "const",
                            "const": {"value": '"fixed"'},
                        },
                        "meta": {
                            "role": "meta",
                            "meta": {"key": "flow_id"},
                        },
                        "output": {
                            "role": "output",
                            "compensated": True,
                            "output": {"mapping": {"name": "result"}},
                        },
                        "took": {
                            "role": "metric",
                            "metric": {
                                "selector": {
                                    "language": "argyll",
                                    "source": "elapsed",
                                },
                            },
                        },
                    },
                    "tags": ["env:prod"],
                    "http": {
                        "invoke": {
                            "endpoint": "http://localhost:8081/complex",
                            "method": "POST",
                            "timeout": 5000,
                            "mode": "async",
                        },
                        "compensate": {
                            "endpoint": "http://localhost:8081/compensate",
                            "method": "POST",
                            "timeout": 2000,
                        },
                        "health": "http://localhost:8081/health",
                    },
                    "script": {"language": "lua", "source": "return 1 + 2"},
                    "predicate": {"language": "lua", "source": "return true"},
                    "work_config": {
                        "max_retries": 3,
                        "backoff_type": "exponential",
                        "init_backoff": 1000,
                        "max_backoff": 10000,
                        "parallelism": 2,
                    },
                    "flow": {
                        "goals": {
                            "steps": ["step-1", "step-2"],
                            "else": {"steps": ["step-3"]},
                        },
                    },
                    "handling": "compensated",
                }
            ],
            "count": 1,
        },
        status=200,
    )

    client = Client()
    steps = client.list_steps()
    assert len(steps) == 1
    step = steps[0]
    assert step.id == "complex-step"
    assert step.http is not None
    assert step.http.invoke.timeout == 5000
    assert step.http.invoke.mode == ActionMode.ASYNC
    assert step.http.compensate is not None
    assert step.attributes["input"].required is not None
    assert step.attributes["optional"].optional is not None
    assert step.attributes["const"].const is not None
    assert step.attributes["meta"].meta is not None
    assert step.attributes["output"].output is not None
    assert step.attributes["output"].compensated is True
    took = step.attributes["took"].metric
    assert took is not None
    assert took.selector.source == "elapsed"
    assert step.script is not None
    assert step.predicate is not None
    assert step.work_config is not None
    assert step.flow is not None
    assert step.flow.goals.sets() == [["step-1", "step-2"], ["step-3"]]
    assert step.handling == Handling.COMPENSATED
