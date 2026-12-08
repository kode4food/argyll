import React from "react";
import Tag from "@/app/components/atoms/Tag";
import styles from "./TagList.module.css";

export interface TagListItem {
  id: string;
  label: string;
}

interface TagListProps {
  items: TagListItem[];
}

const TagList: React.FC<TagListProps> = ({ items }) => (
  <span className={styles.list}>
    {items.map(({ id, label }) => (
      <Tag key={id}>{label}</Tag>
    ))}
  </span>
);

export default TagList;
