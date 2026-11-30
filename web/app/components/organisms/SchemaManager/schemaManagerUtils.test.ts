import { AttributeRole, Step } from "@/app/api";
import {
  attributeNames,
  emptyDraft,
  isDraftValid,
  parseSchema,
  schemaConsumers,
  toDraft,
  toSchema,
} from "./schemaManagerUtils";

const STEPS: Step[] = [
  {
    id: "notify",
    name: "Notify",
    type: "service",
    attributes: { order: { role: AttributeRole.Required } },
  },
  {
    id: "charge",
    name: "Charge",
    type: "service",
    attributes: {
      amount: { role: AttributeRole.Output },
      order: { role: AttributeRole.Required },
    },
  },
];

describe("schemaManagerUtils", () => {
  test("parses objects and Booleans as schemas", () => {
    expect(parseSchema('{"type":"string"}')).toEqual({
      value: { type: "string" },
    });
    expect(parseSchema("true")).toEqual({ value: true });
    expect(parseSchema("[]")).toBeNull();
    expect(parseSchema("3")).toBeNull();
    expect(parseSchema("{")).toBeNull();
  });

  test("requires a name and a schema", () => {
    expect(isDraftValid(emptyDraft())).toBe(false);
    expect(isDraftValid({ ...emptyDraft(), name: "order" })).toBe(true);
    expect(isDraftValid({ ...emptyDraft(), name: "order", schema: "[" })).toBe(
      false
    );
  });

  test("round-trips a schema through a draft", () => {
    const schema = {
      name: "order",
      description: "An order",
      schema: { type: "object" },
    };
    expect(toSchema(toDraft(schema))).toEqual(schema);
    expect(
      toSchema({ name: " order ", description: " ", schema: "true" })
    ).toEqual({ name: "order", schema: true });
  });

  test("collects declared names and their Steps", () => {
    expect(attributeNames(STEPS)).toEqual(["amount", "order"]);
    expect(schemaConsumers(STEPS, "order").map((s) => s.id)).toEqual([
      "charge",
      "notify",
    ]);
    expect(schemaConsumers(STEPS, "missing")).toEqual([]);
  });
});
