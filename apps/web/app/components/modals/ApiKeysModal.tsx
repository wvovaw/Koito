import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Copy, Trash } from "lucide-react";
import { useRef, useState } from "react";

import { apiClient, unwrap, type CreatedApiKey } from "~/shared/api/client";

import { AsyncButton } from "../AsyncButton";
import SubHeader from "../primitives/SubHeader";

type CopiedState = {
  x: number;
  y: number;
  visible: boolean;
};

const fallbackCopy = (text: string) => {
  const textarea = document.createElement("textarea");
  textarea.value = text;
  textarea.style.position = "fixed"; // prevent scroll to bottom
  document.body.appendChild(textarea);
  textarea.focus();
  textarea.select();
  try {
    document.execCommand("copy");
  } catch (e) {
    console.error("Fallback: Copy failed", e);
  }
  document.body.removeChild(textarea);
};

function formatCreatedAt(value: string) {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleDateString();
}

export default function ApiKeysModal() {
  const [input, setInput] = useState("");
  const [err, setError] = useState<string>();
  const [createdKey, setCreatedKey] = useState<CreatedApiKey | null>(null);
  const [copied, setCopied] = useState<CopiedState | null>(null);
  const containerRef = useRef<HTMLDivElement | null>(null);
  const queryClient = useQueryClient();

  const { isPending, isError, data, error } = useQuery({
    queryKey: ["api-keys"],
    queryFn: async () => unwrap(await apiClient.GET("/apis/web/v1/user/apikeys")),
  });

  const createMutation = useMutation({
    mutationFn: async (label: string) => unwrap(await apiClient.POST("/apis/web/v1/user/apikeys", { body: { label } })),
    onSuccess: (created) => {
      setCreatedKey(created);
      setInput("");
      void queryClient.invalidateQueries({ queryKey: ["api-keys"] });
    },
    onError: (caught) => setError(caught instanceof Error ? caught.message : String(caught)),
  });

  const deleteMutation = useMutation({
    mutationFn: async (id: number) =>
      unwrap(await apiClient.DELETE("/apis/web/v1/user/apikeys/{id}", { params: { path: { id } } })),
    onSuccess: (_data, id) => {
      if (createdKey?.id === id) {
        setCreatedKey(null);
      }
      void queryClient.invalidateQueries({ queryKey: ["api-keys"] });
    },
    onError: (caught) => setError(caught instanceof Error ? caught.message : String(caught)),
  });

  const loading = createMutation.isPending || deleteMutation.isPending;
  const displayData = data ?? [];

  if (isError) {
    return <p className="error">Error: {error.message}</p>;
  }
  if (isPending) {
    return <p>Loading...</p>;
  }

  const handleCopy = (e: React.MouseEvent<HTMLButtonElement>, text: string) => {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).catch(() => fallbackCopy(text));
    } else {
      fallbackCopy(text);
    }

    const container = containerRef.current;
    if (!container) {
      return;
    }
    const parentRect = container.getBoundingClientRect();
    const buttonRect = e.currentTarget.getBoundingClientRect();

    setCopied({
      x: buttonRect.left - parentRect.left + buttonRect.width / 2,
      y: buttonRect.top - parentRect.top - 8,
      visible: true,
    });

    setTimeout(() => setCopied(null), 1500);
  };

  const handleCreateApiKey = () => {
    setError(undefined);
    if (input === "") {
      setError("a label must be provided");
      return;
    }
    createMutation.mutate(input);
  };

  const handleDeleteApiKey = (id: number) => {
    setError(undefined);
    deleteMutation.mutate(id);
  };

  return (
    <div className="">
      <SubHeader>API Keys</SubHeader>
      <div ref={containerRef} className="flex flex-col gap-4 relative">
        {createdKey && (
          <div role="status" className="bg rounded-md p-3 flex flex-col gap-2">
            <p className="text-sm">Copy this API key now. It will not be shown again after you close this dialog.</p>
            <div className="flex gap-2 items-center">
              <code className="bg p-2 rounded-md flex-grow select-all break-all">{createdKey.key}</code>
              <button
                type="button"
                aria-label="Copy new API key"
                onClick={(e) => handleCopy(e, createdKey.key)}
                className="large-button px-5 rounded-md"
              >
                <Copy size={16} />
              </button>
            </div>
          </div>
        )}
        {displayData.map((v) => (
          <div className="flex gap-2" key={v.id}>
            <div className="bg p-3 rounded-md flex-grow min-w-0">
              <div className="truncate font-medium">{v.label}</div>
              <div className="text-xs opacity-70">
                #{v.id} · {formatCreatedAt(v.created_at)}
              </div>
            </div>
            <AsyncButton
              loading={loading}
              onClick={() => handleDeleteApiKey(v.id)}
              confirm
              danger
              ariaLabel="Delete API key"
            >
              <Trash size={16} />
            </AsyncButton>
          </div>
        ))}
        <div className="flex gap-2 w-3/5">
          <input
            type="text"
            aria-label="New API key label"
            placeholder="Add a label for a new API key"
            className="mx-auto fg bg rounded-md p-3 flex-grow"
            value={input}
            onChange={(e) => setInput(e.target.value)}
          />
          <AsyncButton loading={loading} onClick={handleCreateApiKey}>
            Create
          </AsyncButton>
        </div>
        {err && <p className="error">{err}</p>}
        {copied?.visible && (
          <div
            style={{
              position: "absolute",
              top: copied.y,
              left: copied.x,
              transform: "translate(-50%, -100%)",
            }}
            className="pointer-events-none bg-black text-white text-sm px-2 py-1 rounded shadow-lg opacity-90 animate-fade"
          >
            Copied!
          </div>
        )}
      </div>
    </div>
  );
}
