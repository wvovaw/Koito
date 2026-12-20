import { replaceImage } from "api/api";
import { useEffect, useState } from "react";

interface Props {
  itemType: "artist" | "album";
  id: number;
  onComplete: () => void;
}

export default function ImageDropHandler({ itemType, id, onComplete }: Props) {
  const [error, setError] = useState("");

  useEffect(() => {
    let active = true;

    const handleDragOver = (e: DragEvent) => {
      e.preventDefault();
    };

    const handleDrop = async (e: DragEvent) => {
      e.preventDefault();
      if (!e.dataTransfer?.files.length) return;

      const imageFile = Array.from(e.dataTransfer.files).find((file) => file.type.startsWith("image/"));
      if (!imageFile) return;

      setError("");
      const formData = new FormData();
      formData.append("image", imageFile);
      try {
        const r = await replaceImage(itemType.toLowerCase(), id, formData);
        if (!r.ok) {
          let message = `Upload failed (HTTP ${r.status})`;
          try {
            const body = await r.json();
            if (body?.error) message = String(body.error);
          } catch {
            // Non-JSON error body: keep the HTTP status fallback.
          }
          if (active) setError(message);
          return;
        }
        if (active) {
          setError("");
          onComplete();
        }
      } catch (err) {
        if (active) setError(err instanceof Error && err.message ? err.message : "Upload failed");
      }
    };

    window.addEventListener("dragover", handleDragOver);
    window.addEventListener("drop", handleDrop);

    return () => {
      active = false;
      window.removeEventListener("dragover", handleDragOver);
      window.removeEventListener("drop", handleDrop);
    };
  }, [itemType, id, onComplete]);

  if (!error) return null;

  return (
    <p
      role="alert"
      className="error fixed bottom-4 left-1/2 z-50 -translate-x-1/2 rounded bg-(--color-bg) px-4 py-2 shadow"
    >
      {error}
    </p>
  );
}
