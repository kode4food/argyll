import { renderHook } from "@testing-library/react";
import { useAttributeCompletions } from "./useAttributeCompletions";
import type { Attribute } from "./stepEditorUtils";

jest.mock("@/app/store/flowStore", () => ({
  useSteps: () => [
    { attributes: { order: {}, amount: {} } },
    { attributes: { customer: {} } },
  ],
  useSchemas: () => [{ name: "risk_score", schema: { type: "integer" } }],
}));

describe("useAttributeCompletions", () => {
  test("suggests catalog names the Step lacks", () => {
    const attributes = [
      { id: "a", role: "required", name: "amount" },
    ] as Attribute[];
    const { result } = renderHook(() => useAttributeCompletions(attributes));
    expect(result.current.nameSuggestions).toEqual([
      "customer",
      "order",
      "risk_score",
    ]);
  });
});
