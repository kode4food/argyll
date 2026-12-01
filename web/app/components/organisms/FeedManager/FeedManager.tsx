import React from "react";
import ManagerListItem from "@/app/components/molecules/ManagerListItem";
import Modal from "@/app/components/molecules/Modal";
import ValuePreview from "@/app/components/molecules/ValuePreview";
import { useT } from "@/app/i18n";
import { useWatchedFeeds } from "@/app/store/flowStore";
import FeedManagerForm from "./FeedManagerForm";
import { FeedEditor, useFeedEditor } from "./useFeedEditor";
import styles from "@/app/styles/components/manager.module.css";
import feedStyles from "./FeedManager.module.css";

interface FeedManagerProps {
  isOpen: boolean;
  onClose: () => void;
  feedId?: string;
}

const titleKey = (isEditing: boolean, editingId: string | null): string => {
  if (!isEditing) return "feedManager.title";
  return editingId ? "feedManager.updateTitle" : "feedManager.createTitle";
};

interface FeedManagerFooterProps {
  editor: FeedEditor;
}

const FeedManagerFooter: React.FC<FeedManagerFooterProps> = ({ editor }) => {
  const t = useT();
  const { canSave, editingId, handleClose, isDirty, isEditing, isSaving } =
    editor;

  if (!isEditing) {
    return (
      <>
        <button
          autoFocus
          type="button"
          className={styles.buttonPrimary}
          onClick={() => editor.openEditor()}
        >
          {t("feedManager.new")}
        </button>
        <button type="button" className={styles.button} onClick={handleClose}>
          {t("feedManager.close")}
        </button>
      </>
    );
  }

  return (
    <>
      {editingId && (
        <button
          type="button"
          className={styles.buttonDanger}
          onClick={() => void editor.handleDelete()}
          disabled={isSaving}
        >
          {t("feedManager.delete")}
        </button>
      )}
      <div className={styles.footerActions}>
        <button type="button" className={styles.button} onClick={handleClose}>
          {isDirty ? t("feedManager.cancel") : t("feedManager.close")}
        </button>
        <button
          type="button"
          className={styles.buttonPrimary}
          onClick={() => void editor.handleSave()}
          disabled={!canSave}
        >
          {t("feedManager.save")}
        </button>
      </div>
    </>
  );
};

const FeedManager: React.FC<FeedManagerProps> = ({
  isOpen,
  onClose,
  feedId,
}) => {
  const t = useT();
  const editor = useFeedEditor(onClose, feedId);
  const { editingId, error, feeds, isEditing } = editor;
  const watchedFeeds = useWatchedFeeds();

  return (
    <Modal
      isOpen={isOpen}
      onClose={editor.handleClose}
      title={t(titleKey(isEditing, editingId))}
      width={760}
      footer={<FeedManagerFooter editor={editor} />}
    >
      <div className={isEditing ? styles.editor : styles.list}>
        {isEditing ? (
          <FeedManagerForm editor={editor} />
        ) : feeds.length === 0 ? (
          <div className={styles.empty}>{t("feedManager.empty")}</div>
        ) : (
          <div className={feedStyles.table}>
            <div className={feedStyles.header}>
              <span className={styles.label}>{t("feedManager.nameLabel")}</span>
              <span className={styles.label}>
                {t("feedManager.currentValueLabel")}
              </span>
            </div>
            {feeds.map((feed) => (
              <ManagerListItem
                key={feed.id}
                name={feed.name}
                id={feed.id}
                description={feed.description}
                className={feedStyles.row}
                onClick={() => editor.openEditor(feed)}
              >
                {feed.id in watchedFeeds ? (
                  <ValuePreview
                    title={t("feedManager.currentValueLabel")}
                    value={watchedFeeds[feed.id].value}
                  />
                ) : (
                  <span />
                )}
              </ManagerListItem>
            ))}
          </div>
        )}
        {error && <div className={styles.error}>{error}</div>}
      </div>
    </Modal>
  );
};

export default FeedManager;
