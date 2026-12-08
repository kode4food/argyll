import { AttributeRole, Step } from "@/app/api";
import {
  attributeNames,
  emptyDraft,
  isDraftValid,
  parseSchema,
  schemaDescription,
  schemaSteps,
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
  {
    id: "tally",
    name: "Tally",
    type: "service",
    attributes: { order: { role: AttributeRole.Metric } },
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
      schema: { type: "object" },
    };
    expect(toSchema(toDraft(schema))).toEqual(schema);
    expect(toSchema({ name: " order ", schema: "true" })).toEqual({
      name: "order",
      schema: true,
    });
  });

  test("reads a text description from a schema", () => {
    expect(schemaDescription({ description: "An order" })).toBe("An order");
    expect(schemaDescription({ description: 3 })).toBeUndefined();
    expect(schemaDescription({ type: "object" })).toBeUndefined();
    expect(schemaDescription(true)).toBeUndefined();
    expect(schemaDescription(null)).toBeUndefined();
  });

  test("collects declared names and their Steps", () => {
    expect(attributeNames(STEPS)).toEqual(["amount", "order"]);
  });

  test("splits declaring Steps into producers and consumers", () => {
    const ids = (steps: Step[]) => steps.map((s) => s.id);
    const order = schemaSteps(STEPS, "order");
    expect(ids(order.producers)).toEqual(["tally"]);
    expect(ids(order.consumers)).toEqual(["charge", "notify"]);
    const amount = schemaSteps(STEPS, "amount");
    expect(ids(amount.producers)).toEqual(["charge"]);
    expect(amount.consumers).toEqual([]);
    expect(schemaSteps(STEPS, "missing")).toEqual({
      producers: [],
      consumers: [],
    });
  });
});
