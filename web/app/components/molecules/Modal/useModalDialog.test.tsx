import { render, screen } from "@testing-library/react";
import Modal from "./Modal";

describe("useModalDialog", () => {
  const showModal = HTMLDialogElement.prototype.showModal;

  afterEach(() => {
    HTMLDialogElement.prototype.showModal = showModal;
  });

  test("moves focus from a scroll area to its first enabled field", () => {
    // Chromium focuses the scroll area when its first field is disabled
    HTMLDialogElement.prototype.showModal = function () {
      this.open = true;
      this.querySelector<HTMLElement>("[data-testid=scroll]")?.focus();
    };
    render(
      <Modal isOpen onClose={jest.fn()} title="Edit">
        <div data-testid="scroll" tabIndex={-1}>
          <input aria-label="id" disabled />
          <input aria-label="name" />
        </div>
      </Modal>
    );
    expect(screen.getByLabelText("name")).toHaveFocus();
  });

  test("keeps focus on a field the dialog already focused", () => {
    HTMLDialogElement.prototype.showModal = function () {
      this.open = true;
      this.querySelector<HTMLElement>("[aria-label=id]")?.focus();
    };
    render(
      <Modal isOpen onClose={jest.fn()} title="Create">
        <div>
          <input aria-label="id" />
          <input aria-label="name" />
        </div>
      </Modal>
    );
    expect(screen.getByLabelText("id")).toHaveFocus();
  });
});
