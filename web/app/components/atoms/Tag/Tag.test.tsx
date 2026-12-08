import { render, screen } from "@testing-library/react";
import Tag from "./Tag";

describe("Tag", () => {
  test("renders its content as a tag", () => {
    render(<Tag>Charge</Tag>);
    expect(screen.getByText("Charge")).toHaveClass("tag");
  });
});
