import type { CSSProperties } from "react";

/** Marks a region as a native window drag handle (Wails). */
export const dragStyle = { "--wails-draggable": "drag" } as CSSProperties;

export function DragRegion({ className }: { className?: string }) {
  return <div className={className} style={dragStyle} aria-hidden="true" />;
}
