import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useRevalidator } from "react-router";

import { replaceImage } from "~/shared/api/operations";
import { AsyncButton } from "~/shared/ui/AsyncButton";
import { Modal } from "~/shared/ui/Modal";
import SubHeader from "~/shared/ui/SubHeader";

interface Props {
  type: string;
  id: number;
  musicbrainzId?: string | null;
  open: boolean;
  setOpen: (open: boolean) => void;
}

export default function ImageReplaceModal({ musicbrainzId, type, id, open, setOpen }: Props) {
  const [query, setQuery] = useState("");
  const [error, setError] = useState("");
  const [suggestedImgLoading, setSuggestedImgLoading] = useState(true);
  const queryClient = useQueryClient();
  const { revalidate } = useRevalidator();

  const replaceMutation = useMutation({
    mutationFn: (url: string) => {
      const formData = new FormData();
      formData.set("image_url", url);
      return replaceImage(type.toLowerCase(), id, formData);
    },
    onMutate: () => setError(""),
    onSuccess: () => {
      void queryClient.invalidateQueries();
      void revalidate();
      closeModal();
    },
    onError: (err) => setError(err instanceof Error ? err.message : String(err)),
  });

  const closeModal = () => {
    setOpen(false);
    setQuery("");
    setError("");
  };

  const doImageReplace = (url: string) => {
    replaceMutation.mutate(url);
  };

  return (
    <Modal isOpen={open} onClose={closeModal}>
      <SubHeader>Replace Image</SubHeader>
      <div className="flex flex-col items-center">
        <input
          type="text"
          autoFocus
          aria-label="Image URL"
          placeholder={`Enter image URL, or drag-and-drop a local file`}
          className="w-full mx-auto text-fg bg-bg rounded p-2"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
        />
        {query != "" ? (
          <div className="flex gap-2 mt-4">
            <AsyncButton loading={replaceMutation.isPending} onClick={() => doImageReplace(query)}>
              Submit
            </AsyncButton>
          </div>
        ) : (
          ""
        )}
        {type === "Album" && musicbrainzId ? (
          <div className="flex flex-col items-center mt-6">
            <SubHeader>Suggested Image (Click to Apply)</SubHeader>
            <button
              type="button"
              aria-label="Use suggested image"
              className="mt-4"
              disabled={replaceMutation.isPending}
              onClick={() => doImageReplace(`https://coverartarchive.org/release/${musicbrainzId}/front`)}
            >
              <div className={`relative`}>
                {suggestedImgLoading && (
                  <div className="absolute inset-0 flex items-center justify-center">
                    <div
                      className="animate-spin rounded-full border-2 border-gray-300 border-t-transparent"
                      style={{ width: 20, height: 20 }}
                    />
                  </div>
                )}
                <img
                  src={`https://coverartarchive.org/release/${musicbrainzId}/front`}
                  onLoad={() => setSuggestedImgLoading(false)}
                  onError={() => setSuggestedImgLoading(false)}
                  className={`block w-[150px] h-auto ${
                    suggestedImgLoading ? "opacity-0" : "opacity-100"
                  } transition-opacity duration-300`}
                />
              </div>
            </button>
          </div>
        ) : (
          ""
        )}
        <p className="text-error">{error}</p>
      </div>
    </Modal>
  );
}
