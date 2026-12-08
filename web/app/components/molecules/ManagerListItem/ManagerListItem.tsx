import React from "react";
import styles from "./ManagerListItem.module.css";

export interface ManagerListItemProps {
  name: string;
  id?: string;
  description?: React.ReactNode;
  onClick: () => void;
  className?: string;
  children?: React.ReactNode;
}

const ManagerListItem: React.FC<ManagerListItemProps> = ({
  name,
  id,
  description,
  onClick,
  className = "",
  children,
}) => (
  <button
    type="button"
    className={`${styles.item} ${className}`}
    onClick={onClick}
  >
    <span className={styles.label}>
      <span>
        <span className={styles.name}>{name}</span>
        {id && (
          <>
            {" "}
            <span className={styles.muted}>({id})</span>
          </>
        )}
      </span>
      <span className={styles.muted}>{description || " "}</span>
    </span>
    {children}
  </button>
);

export default ManagerListItem;
