"""HTTP client for Argyll engine API."""

import time
from typing import TYPE_CHECKING, Any, Callable, Dict, List, Optional
from urllib.parse import quote

import requests

from .auth import BearerAuth, ServiceAccountAuth
from .errors import ClientError, FlowError
from .types import FlowID, Step

if TYPE_CHECKING:
    from .builder import FlowBuilder, StepBuilder

MAX_REGISTRATION_ATTEMPTS = 5
BACKOFF_MULTIPLIER_SECONDS = 2


class FlowClient:
    """Client for flow-scoped operations."""

    def __init__(self, client: "Client", flow_id: FlowID) -> None:
        self._client = client
        self._flow_id = flow_id

    @property
    def flow_id(self) -> FlowID:
        """Get the flow ID."""
        return self._flow_id

    def get_state(self) -> Dict[str, Any]:
        """Get the current flow state."""
        url = f"{self._client.base_url}/engine/flows/{self._flow_id}"
        try:
            resp = self._client._request("GET", url)
            resp.raise_for_status()
            data: Dict[str, Any] = resp.json()
            return data
        except requests.RequestException as e:
            raise FlowError(f"Failed to get flow state: {e}") from e


class Client:
    """HTTP client for Argyll engine API."""

    def __init__(
        self,
        base_url: str = "http://localhost:8080",
        timeout: int = 30,
        session: Optional[requests.Session] = None,
        token: Optional[str] = None,
    ) -> None:
        trimmed = base_url.rstrip("/")
        if trimmed.endswith("/engine"):
            trimmed = trimmed[: -len("/engine")]
        self.base_url = trimmed
        self.timeout = timeout
        self.session = session or requests.Session()
        self._auth = (
            BearerAuth(token) if token else ServiceAccountAuth.from_env(timeout)
        )

    def _request(
        self, method: str, url: str, **kwargs: Any
    ) -> requests.Response:
        return self.session.request(
            method, url, auth=self._auth, timeout=self.timeout, **kwargs
        )

    def list_steps(self) -> List[Step]:
        """List all registered steps."""
        url = f"{self.base_url}/engine/steps"
        try:
            resp = self._request("GET", url)
            resp.raise_for_status()
            data = resp.json()
            if isinstance(data, dict):
                step_items = data.get("steps", [])
            else:
                step_items = data

            steps = []
            for step_data in step_items:
                steps.append(self._parse_step(step_data))
            return steps
        except requests.RequestException as e:
            status = getattr(e.response, "status_code", None)
            raise ClientError(
                f"Failed to list steps: {e}", status_code=status
            ) from e

    def register_step(self, step: Step) -> None:
        """Register or update a step, retrying transient failures."""
        self._retry(lambda: self._register_step_once(step))

    def _register_step_once(self, step: Step) -> None:
        """Create a step registration, updating it on conflict."""
        body = step.to_dict()
        what = f"step {step.id}"
        try:
            self._send("POST", f"{self.base_url}/engine/steps", body, what)
        except ClientError as e:
            if e.status_code != 409:
                raise
            url = f"{self.base_url}/engine/steps/{step.id}"
            self._send("PUT", url, body, what)

    def register_schema(self, name: str, schema: Dict[str, Any]) -> None:
        """Register the JSON Schema of an Attribute name, retrying transient
        failures. An equal Schema already registered succeeds, and a
        different one raises the conflict at once."""
        url = f"{self.base_url}/engine/schemas"
        body = {"name": name, "schema": schema}
        self._retry(lambda: self._send("POST", url, body, f"schema {name}"))

    def update_schema(self, name: str, schema: Dict[str, Any]) -> None:
        """Replace the registered JSON Schema of an Attribute name, retrying
        transient failures."""
        url = f"{self.base_url}/engine/schemas/{quote(name, safe='')}"
        body = {"name": name, "schema": schema}
        self._retry(lambda: self._send("PUT", url, body, f"schema {name}"))

    def _retry(self, send: Callable[[], None]) -> None:
        """Retry send until it succeeds, raising a conflict as it arrives."""
        for attempt in range(1, MAX_REGISTRATION_ATTEMPTS + 1):
            try:
                send()
                return
            except ClientError as e:
                if e.status_code == 409 or attempt >= MAX_REGISTRATION_ATTEMPTS:
                    raise
                time.sleep(attempt * BACKOFF_MULTIPLIER_SECONDS)

    def _send(
        self, method: str, url: str, body: Dict[str, Any], what: str
    ) -> None:
        try:
            resp = self._request(method, url, json=body)
            resp.raise_for_status()
        except requests.RequestException as e:
            status = getattr(e.response, "status_code", None)
            action = "register" if method == "POST" else "update"
            msg = f"Failed to {action} {what}: {e}"
            raise ClientError(msg, status_code=status) from e

    def new_step(self, name: str = "") -> "StepBuilder":
        """Create a new step builder."""
        from .builder import StepBuilder

        return StepBuilder(client=self, name=name)

    def new_flow(self, flow_id: FlowID) -> "FlowBuilder":
        """Create a new flow builder."""
        from .builder import FlowBuilder

        return FlowBuilder(client=self, flow_id=flow_id)

    def flow(self, flow_id: FlowID) -> FlowClient:
        """Get a flow client for the specified flow."""
        return FlowClient(self, flow_id)

    def _parse_step(self, data: Dict[str, Any]) -> Step:
        """Parse step data from API response."""
        from .types import (
            ActionMode,
            AttributeRole,
            AttributeSpec,
            BackoffType,
            ConstConfig,
            FlowConfig,
            Goals,
            Handling,
            HTTPAction,
            HTTPConfig,
            InputCollect,
            MappingConfig,
            MetaConfig,
            MetricConfig,
            OptionalConfig,
            OutputConfig,
            RequiredConfig,
            ScriptConfig,
            ScriptLanguage,
            StepType,
            WorkConfig,
        )

        def _parse_mapping(m: Any) -> Optional[MappingConfig]:
            if not m:
                return None
            selector = None
            if "selector" in m:
                s = m["selector"]
                selector = ScriptConfig(
                    language=ScriptLanguage(s["language"]),
                    source=s["source"],
                )
            return MappingConfig(name=m.get("name", ""), selector=selector)

        def _parse_script(s: Any) -> Optional[ScriptConfig]:
            if not s:
                return None
            return ScriptConfig(
                language=ScriptLanguage(s["language"]),
                source=s["source"],
            )

        # Parse attributes
        attributes = {}
        for name, spec_data in data.get("attributes", {}).items():
            role = AttributeRole(spec_data["role"])
            required = None
            optional = None
            const = None
            meta = None
            output = None
            metric = None
            if role == AttributeRole.REQUIRED and "required" in spec_data:
                rd = spec_data["required"]
                required = RequiredConfig(
                    collect=InputCollect(rd.get("collect", "first")),
                    for_each=rd.get("for_each", False),
                    match=_parse_script(rd.get("match")),
                    mapping=_parse_mapping(rd.get("mapping")),
                )
            elif role == AttributeRole.OPTIONAL and "optional" in spec_data:
                od = spec_data["optional"]
                optional = OptionalConfig(
                    collect=InputCollect(od.get("collect", "first")),
                    for_each=od.get("for_each", False),
                    default=od.get("default", ""),
                    deadline=od.get("deadline", 0),
                    mapping=_parse_mapping(od.get("mapping")),
                )
            elif role == AttributeRole.CONST and "const" in spec_data:
                cd = spec_data["const"]
                const = ConstConfig(value=cd.get("value", ""))
            elif role == AttributeRole.META and "meta" in spec_data:
                md = spec_data["meta"]
                meta = MetaConfig(key=md.get("key", ""))
            elif role == AttributeRole.OUTPUT and "output" in spec_data:
                outd = spec_data["output"]
                output = OutputConfig(
                    mapping=_parse_mapping(outd.get("mapping"))
                )
            elif role == AttributeRole.METRIC and "metric" in spec_data:
                selector = _parse_script(spec_data["metric"].get("selector"))
                if selector:
                    metric = MetricConfig(selector=selector)
            attributes[name] = AttributeSpec(
                role=role,
                required=required,
                optional=optional,
                const=const,
                meta=meta,
                output=output,
                metric=metric,
                compensated=spec_data.get("compensated", False),
            )

        # Parse HTTP config
        http = None
        if "http" in data:
            http_data = data["http"]
            invoke_data = http_data.get("invoke", {})
            compensate_data = http_data.get("compensate")
            http = HTTPConfig(
                invoke=HTTPAction(
                    endpoint=invoke_data.get("endpoint", ""),
                    method=invoke_data.get("method", ""),
                    timeout=invoke_data.get("timeout", 0),
                    mode=ActionMode(invoke_data.get("mode", "sync")),
                ),
                compensate=(
                    HTTPAction(
                        endpoint=compensate_data.get("endpoint", ""),
                        method=compensate_data.get("method", ""),
                        timeout=compensate_data.get("timeout", 0),
                        mode=ActionMode(compensate_data.get("mode", "sync")),
                    )
                    if compensate_data
                    else None
                ),
                health=http_data.get("health", ""),
            )

        # Parse script config
        script = None
        if "script" in data:
            script_data = data["script"]
            script = _parse_script(script_data)

        # Parse predicate config
        predicate = None
        if "predicate" in data:
            pred_data = data["predicate"]
            predicate = ScriptConfig(
                language=ScriptLanguage(pred_data["language"]),
                source=pred_data["source"],
            )

        # Parse work config
        work_config = None
        if "work_config" in data:
            work_data = data["work_config"]
            work_config = WorkConfig(
                max_retries=work_data.get("max_retries", 0),
                backoff_type=BackoffType(
                    work_data.get("backoff_type", "fixed")
                ),
                init_backoff=work_data.get("init_backoff", 0),
                max_backoff=work_data.get("max_backoff", 0),
                parallelism=work_data.get("parallelism", 0),
                memo_ttl=work_data.get("memo_ttl", 0),
            )

        # Parse flow config
        flow = None
        if "flow" in data:
            flow_data = data["flow"]
            flow = FlowConfig(
                goals=Goals.from_dict(flow_data["goals"]),
                space_id=flow_data.get("space_id", ""),
            )

        return Step(
            id=data["id"],
            name=data["name"],
            type=StepType(data["type"]),
            description=data.get("description", ""),
            attributes=attributes,
            tags=data.get("tags", []),
            http=http,
            script=script,
            predicate=predicate,
            work_config=work_config,
            flow=flow,
            handling=Handling(data.get("handling", "standard")),
        )
