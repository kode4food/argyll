import { render, screen } from "@testing-library/react";
import TagList from "./TagList";

describe("TagList", () => {
  test("renders each item as a tag", () => {
    render(
      <TagList
        items={[
          { id: "charge", label: "Charge" },
          { id: "notify", label: "Notify" },
        ]}
      />
    );
    expect(screen.getByText("Charge")).toHaveClass("tag");
    expect(screen.getByText("Notify")).toHaveClass("tag");
  });
});
