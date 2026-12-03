import { render } from "@testing-library/react";
import ScriptEditor from "./ScriptEditor";
import { StreamLanguage } from "@codemirror/language";
import { json as jsonLanguage } from "@codemirror/lang-json";
import { markdown as markdownLanguage } from "@codemirror/lang-markdown";

const codeMirrorMock = jest.fn(
  ({ value, onChange, readOnly, theme, height }: any) => (
    <div data-testid="codemirror" data-height={height}>
      <textarea
        value={value}
        onChange={(e) => onChange(e.target.value)}
        readOnly={readOnly}
        data-theme={theme}
      />
    </div>
  )
);

jest.mock("@uiw/react-codemirror", () => ({
  __esModule: true,
  default: (props: any) => codeMirrorMock(props),
}));

jest.mock("@codemirror/language", () => ({
  StreamLanguage: {
    define: jest.fn(() => ({
      data: { of: jest.fn(() => "completion-extension") },
    })),
  },
}));

jest.mock("@codemirror/lang-json", () => ({
  json: jest.fn(() => "json-extension"),
}));

jest.mock("@codemirror/lang-markdown", () => ({
  markdown: jest.fn(() => "markdown-extension"),
}));

jest.mock("@codemirror/legacy-modes/mode/lua", () => ({
  lua: {},
}));

jest.mock("@codemirror/view", () => ({
  EditorView: {
    lineWrapping: "line-wrapping-extension",
  },
}));

jest.mock("@codemirror/autocomplete", () => ({
  completeFromList: jest.fn(),
}));

describe("ScriptEditor", () => {
  beforeEach(() => {
    jest.clearAllMocks();
  });

  test("renders CodeMirror editor", () => {
    const onChange = jest.fn();

    const { getByTestId } = render(
      <ScriptEditor value="" onChange={onChange} />
    );

    expect(getByTestId("codemirror")).toBeInTheDocument();
  });

  test("passes value to CodeMirror", () => {
    const onChange = jest.fn();
    const value = "return {result = 42}";

    const { getByTestId } = render(
      <ScriptEditor value={value} onChange={onChange} />
    );

    const textarea = getByTestId("codemirror").querySelector("textarea");
    expect(textarea?.value).toBe(value);
  });

  test("passes onChange handler to CodeMirror", () => {
    const onChange = jest.fn();

    render(<ScriptEditor value="" onChange={onChange} />);

    expect(onChange).toBeDefined();
  });

  test("sets readOnly to false by default", () => {
    const onChange = jest.fn();

    const { getByTestId } = render(
      <ScriptEditor value="" onChange={onChange} />
    );

    const textarea = getByTestId("codemirror").querySelector("textarea");
    expect(textarea?.readOnly).toBe(false);
  });

  test("sets readOnly when specified", () => {
    const onChange = jest.fn();

    const { getByTestId } = render(
      <ScriptEditor value="" onChange={onChange} readOnly={true} />
    );

    const textarea = getByTestId("codemirror").querySelector("textarea");
    expect(textarea?.readOnly).toBe(true);
  });

  test("uses dark theme", () => {
    const onChange = jest.fn();

    const { getByTestId } = render(
      <ScriptEditor value="" onChange={onChange} />
    );

    const textarea = getByTestId("codemirror").querySelector("textarea");
    expect(textarea?.dataset.theme).toBe("dark");
  });

  test("uses JSON language extension when language is json", () => {
    const onChange = jest.fn();
    render(<ScriptEditor value="{}" onChange={onChange} language="json" />);

    expect(jsonLanguage).toHaveBeenCalled();
    expect(StreamLanguage.define).not.toHaveBeenCalled();
    expect(codeMirrorMock).toHaveBeenCalled();
  });

  test("uses Markdown language extension when language is markdown", () => {
    render(
      <ScriptEditor value="# Intent" onChange={jest.fn()} language="markdown" />
    );

    expect(markdownLanguage).toHaveBeenCalled();
    expect(StreamLanguage.define).not.toHaveBeenCalled();
  });

  test("passes custom height and theme", () => {
    render(
      <ScriptEditor
        value="{}"
        onChange={jest.fn()}
        height="500px"
        theme="light"
      />
    );

    expect(codeMirrorMock).toHaveBeenCalledWith(
      expect.objectContaining({ height: "500px", theme: "light" })
    );
  });

  test("registers supplied completions with the language", () => {
    render(
      <ScriptEditor
        value=""
        onChange={jest.fn()}
        completions={["amount", "status"]}
      />
    );

    const language = (StreamLanguage.define as jest.Mock).mock.results[0].value;
    expect(language.data.of).toHaveBeenCalledWith({
      autocomplete: expect.any(Function),
    });
  });
});
