import React from "react";

const CONTROLS =
  "input:not(:disabled), select:not(:disabled), textarea:not(:disabled), " +
  "button:not(:disabled), [tabindex]:not([tabindex='-1'])";

// Chromium can focus a scroll container ahead of the fields inside it, which
// draws a focus ring around the whole area, so focus its first field instead
const focusFirstControl = () => {
  const active = document.activeElement;
  if (!(active instanceof HTMLElement) || active.matches(CONTROLS)) return;
  active.querySelector<HTMLElement>(CONTROLS)?.focus();
};

export const useModalDialog = (isOpen: boolean, onClose: () => void) => {
  const dialogRef = React.useRef<HTMLDialogElement>(null);

  React.useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (isOpen && !dialog.open) {
      dialog.showModal();
      focusFirstControl();
    }
    if (!isOpen && dialog.open) dialog.close();
  }, [isOpen]);

  const handleClick = (e: React.MouseEvent<HTMLDialogElement>) => {
    if (e.target === dialogRef.current) onClose();
  };

  return { dialogRef, handleClick };
};
