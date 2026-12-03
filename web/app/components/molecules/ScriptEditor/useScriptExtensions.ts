import { useMemo } from "react";
import {
  completeFromList,
  type CompletionSource,
} from "@codemirror/autocomplete";
import { StreamLanguage } from "@codemirror/language";
import { json as jsonLanguage } from "@codemirror/lang-json";
import { markdown as markdownLanguage } from "@codemirror/lang-markdown";
import { lua } from "@codemirror/legacy-modes/mode/lua";
import { javascript } from "@codemirror/legacy-modes/mode/javascript";
import { EditorView } from "@codemirror/view";
import { schemaFields } from "@/utils/scriptCompletions";

export interface ScriptCompletionsRequest {
  completions?: readonly string[];
  fieldSchemas?: Readonly<Record<string, unknown>>;
}

const FIELD_PATH = /[A-Za-z_]\w*(?:\.[A-Za-z_]\w*)*\.\w*/;
const FIELD_PREFIX = /^\w*$/;

// a dotted path after a typed name completes the fields its Schema declares,
// and anything else completes the top-level names
export const scriptCompletionSource = ({
  completions = [],
  fieldSchemas = {},
}: ScriptCompletionsRequest): CompletionSource => {
  const topLevel = completeFromList([...completions]);
  return (ctx) => {
    const match = ctx.matchBefore(FIELD_PATH);
    if (!match) return topLevel(ctx);
    const [root, ...path] = match.text.split(".");
    const prefix = path.pop() ?? "";
    if (!Object.hasOwn(fieldSchemas, root)) return topLevel(ctx);
    return {
      from: match.to - prefix.length,
      options: schemaFields(fieldSchemas[root], path).map((label) => ({
        label,
        type: "property",
      })),
      validFor: FIELD_PREFIX,
    };
  };
};

export const useScriptExtensions = (
  language: string,
  request: ScriptCompletionsRequest
) => {
  const { completions, fieldSchemas } = request;
  return useMemo(() => {
    if (language === "json") {
      return [jsonLanguage(), EditorView.lineWrapping];
    }
    if (language === "markdown") {
      return [markdownLanguage(), EditorView.lineWrapping];
    }
    const langMode = language === "lua" ? lua : javascript;
    const langExt = StreamLanguage.define(langMode);
    const hasCompletions =
      !!completions?.length || Object.keys(fieldSchemas ?? {}).length > 0;
    return [
      langExt,
      ...(hasCompletions
        ? [
            langExt.data.of({
              autocomplete: scriptCompletionSource({
                completions,
                fieldSchemas,
              }),
            }),
          ]
        : []),
      EditorView.lineWrapping,
    ];
  }, [completions, fieldSchemas, language]);
};
