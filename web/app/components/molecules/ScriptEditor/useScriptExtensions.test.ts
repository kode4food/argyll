import {
  CompletionContext,
  type CompletionResult,
} from "@codemirror/autocomplete";
import { EditorState } from "@codemirror/state";
import { scriptCompletionSource } from "./useScriptExtensions";

const ORDER_SCHEMA = {
  type: "object",
  properties: {
    sku: { type: "string" },
    customer: {
      type: "object",
      properties: { id: { type: "string" }, tier: { type: "string" } },
    },
  },
};

const complete = (doc: string, explicit = false) => {
  const source = scriptCompletionSource({
    completions: ["order", "amount", "amount.v2"],
    fieldSchemas: { order: ORDER_SCHEMA },
  });
  const state = EditorState.create({ doc });
  return source(
    new CompletionContext(state, doc.length, explicit)
  ) as CompletionResult | null;
};

const labels = (result: CompletionResult | null) =>
  result?.options.map((option) => option.label);

describe("scriptCompletionSource", () => {
  test("completes fields after a typed name", () => {
    const result = complete("order.");
    expect(labels(result)).toEqual(["sku", "customer"]);
    expect(result?.from).toBe(6);
  });

  test("completes nested fields from the typed prefix", () => {
    const result = complete("x && order.customer.ti");
    expect(labels(result)).toEqual(["id", "tier"]);
    expect(result?.from).toBe(20);
  });

  test("completes top-level names after an untyped name", () => {
    expect(labels(complete("amount."))).toEqual([
      "order",
      "amount",
      "amount.v2",
    ]);
    expect(complete("amount.")?.from).toBe(0);
  });

  test("completes top-level names elsewhere", () => {
    expect(labels(complete("am"))).toEqual(["order", "amount", "amount.v2"]);
  });
});
