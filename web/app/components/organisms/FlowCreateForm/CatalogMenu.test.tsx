import { act, fireEvent, render, screen } from "@testing-library/react";
import { ChatAction } from "@/app/api";
import { useChatStore } from "@/app/store/chatStore";
import { t } from "@/app/testUtils/i18n";
import CatalogMenu from "./CatalogMenu";

interface MockManagerProps {
  isOpen: boolean;
  onClose: () => void;
  spaceId?: string;
  feedId?: string;
}

// A declaration, so jest.mock's hoisted factories can reach it
function mockManager(name: string) {
  const MockManager = ({
    isOpen,
    onClose,
    spaceId,
    feedId,
  }: MockManagerProps) => {
    const at = spaceId ?? feedId;
    return isOpen ? (
      <button onClick={onClose}>
        {name} open{at ? ` at ${at}` : ""}
      </button>
    ) : null;
  };
  return MockManager;
}

jest.mock("@/app/components/organisms/SpaceManager", () => ({
  __esModule: true,
  default: mockManager("Spaces"),
}));

jest.mock("@/app/components/organisms/FeedManager", () => ({
  __esModule: true,
  default: mockManager("Feeds"),
}));

jest.mock("@/app/components/organisms/SchemaManager", () => ({
  __esModule: true,
  default: mockManager("Schemas"),
}));

const openMenu = () =>
  fireEvent.click(
    screen.getByRole("button", { name: t("flowCreate.catalogMenu") })
  );

describe("CatalogMenu", () => {
  test("lists the Catalog managers", () => {
    render(<CatalogMenu />);
    expect(screen.queryByRole("menu")).toBeNull();

    openMenu();
    expect(
      screen.getByRole("menuitem", { name: t("spaceManager.title") })
    ).toBeInTheDocument();
    expect(
      screen.getByRole("menuitem", { name: t("feedManager.title") })
    ).toBeInTheDocument();
    expect(
      screen.getByRole("menuitem", { name: t("schemaManager.title") })
    ).toBeInTheDocument();
  });

  test.each([
    ["spaceManager.title", "Spaces open"],
    ["feedManager.title", "Feeds open"],
    ["schemaManager.title", "Schemas open"],
  ])("opens %s and closes it", (labelKey, opened) => {
    render(<CatalogMenu />);
    openMenu();
    fireEvent.click(screen.getByRole("menuitem", { name: t(labelKey) }));

    expect(screen.queryByRole("menu")).toBeNull();
    fireEvent.click(screen.getByText(opened));
    expect(screen.queryByText(opened)).toBeNull();
  });

  test("opens a manager from the keyboard", () => {
    render(<CatalogMenu />);
    const button = screen.getByRole("button", {
      name: t("flowCreate.catalogMenu"),
    });
    fireEvent.keyDown(button, { key: "ArrowDown" });
    fireEvent.keyDown(button, { key: "ArrowDown" });
    fireEvent.keyDown(button, { key: "Enter" });

    expect(screen.getByText("Feeds open")).toBeInTheDocument();
  });

  test.each([
    ["spaceManager.title", "Spaces open"],
    ["feedManager.title", "Feeds open"],
  ])("keeps keys typed in %s away from the menu", (labelKey, opened) => {
    render(<CatalogMenu />);
    openMenu();
    fireEvent.click(screen.getByRole("menuitem", { name: t(labelKey) }));

    fireEvent.keyDown(screen.getByText(opened), { key: " " });
    fireEvent.keyDown(screen.getByText(opened), { key: "Enter" });
    expect(screen.queryByRole("menu")).toBeNull();
  });

  test.each<[ChatAction, string]>([
    [{ type: "open_space", space_id: "sales" }, "Spaces open at sales"],
    [{ type: "open_feed", feed_id: "rates" }, "Feeds open at rates"],
    [{ type: "open_space" }, "Spaces open"],
  ])("opens the manager chat action %j names", (action, opened) => {
    render(<CatalogMenu />);
    act(() => {
      useChatStore.setState({ action });
    });

    expect(screen.getByText(opened)).toBeInTheDocument();
    expect(useChatStore.getState().action).toBeNull();
  });
});
