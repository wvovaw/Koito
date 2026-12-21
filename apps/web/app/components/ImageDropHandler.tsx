import { useMutation } from "@tanstack/react-query";
import { useEffect, useState } from "react";

import { ApiError } from "~/shared/api/client";
import { replaceImage } from "~/shared/api/operations";

interface Props {
  itemType: "artist" | "album";
  id: number;
  onComplete: () => void;
}

export default function ImageDropHandler({ itemType, id, onComplete }: Props) {
  const [error, setError] = useState("");
  const { mutateAsync } = useMutation({
    mutationFn: (vars: { itemType: "artist" | "album"; id: number; formData: FormData }) =>
      replaceImage(vars.itemType, vars.id, vars.formData),
  });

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
        await mutateAsync({ itemType, id, formData });
        if (active) {
          setError("");
          onComplete();
        }
      } catch (err) {
        if (!active) return;
        if (err instanceof ApiError) {
          setError(
            typeof err.body === "string" ? `Upload failed (HTTP ${err.status})` : err.message || "Upload failed",
          );
        } else {
          setError(err instanceof Error && err.message ? err.message : "Upload failed");
        }
      }
    };

    window.addEventListener("dragover", handleDragOver);
    window.addEventListener("drop", handleDrop);

    return () => {
      active = false;
      window.removeEventListener("dragover", handleDragOver);
      window.removeEventListener("drop", handleDrop);
    };
  }, [itemType, id, onComplete, mutateAsync]);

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
