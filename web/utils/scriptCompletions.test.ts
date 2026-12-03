import {
  namedFieldSchemas,
  schemaFields,
  spaceSelectorCompletions,
  stepAttributeCompletions,
  stepFieldSchemas,
} from "./scriptCompletions";

test("builds completions from Step attributes and selector metadata", () => {
  const attributes = [
    { name: "amount", role: "required", mappingName: "value" },
    { name: "result", role: "output" },
  ];
  expect(stepAttributeCompletions(attributes, false)).toEqual(["value"]);
  expect(stepAttributeCompletions(attributes, true)).toEqual([
    "value",
    "result",
  ]);

  const completions = spaceSelectorCompletions(
    [{ attributes: { score: {} }, tags: ["domain:risk"] }],
    "lua"
  );
  expect(completions).toContain('value["tags"]');
  expect(completions).toContain('value["attributes"]["score"]["compensated"]');
  expect(completions).toContain('has(value["tags"], "domain:risk")');

  const argExCompletions = spaceSelectorCompletions(
    [{ attributes: { score: {} }, tags: ["domain:risk"] }],
    "argyll"
  );
  expect(argExCompletions).toContain('"domain:risk" in value.tags');
  expect(argExCompletions).toContain("value.attributes.score.compensated");
});

test("maps typed inputs to the Schemas scripts read", () => {
  const schema = { type: "object" };
  const schemas = ["order", "items", "each", "shaped", "result", "untyped"]
    .filter((name) => name !== "untyped")
    .map((name) => ({ name, schema }));
  const attributes = [
    { name: "order", role: "required", mappingName: "o" },
    { name: "items", role: "required", collect: "all" },
    { name: "each", role: "optional", collect: "all", forEach: true },
    { name: "shaped", role: "required", mappingScript: "shaped.id" },
    { name: "result", role: "output" },
    { name: "untyped", role: "const" },
  ];
  expect(stepFieldSchemas(attributes, schemas)).toEqual({
    o: schema,
    each: schema,
  });
  expect(namedFieldSchemas(["order", "untyped"], schemas)).toEqual({
    order: schema,
  });
});

test("lists Schema fields along a path", () => {
  const schema = {
    $defs: {
      "a/b": { properties: { city: {}, "zip-code": {} } },
      named: { properties: { first: {} } },
    },
    type: "object",
    properties: {
      address: { $ref: "#/$defs/a~1b" },
      person: {
        allOf: [{ $ref: "#/$defs/named" }, { properties: { last: {} } }],
      },
      self: { $ref: "#" },
    },
  };
  expect(schemaFields(schema, [])).toEqual(["address", "person", "self"]);
  expect(schemaFields(schema, ["address"])).toEqual(["city"]);
  expect(schemaFields(schema, ["person"])).toEqual(["first", "last"]);
  expect(schemaFields(schema, ["self", "self"])).toEqual([
    "address",
    "person",
    "self",
  ]);
  expect(schemaFields(schema, ["missing"])).toEqual([]);
  expect(schemaFields(true, [])).toEqual([]);
});
