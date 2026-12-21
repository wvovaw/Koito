import { useMutation } from "@tanstack/react-query";
import { useState } from "react";

import { apiClient, unwrap } from "~/shared/api/client";
import { AsyncButton } from "~/shared/ui/AsyncButton";
import SubHeader from "~/shared/ui/SubHeader";

export default function ExportModal() {
  const [error, setError] = useState("");

  const exportMutation = useMutation({
    mutationFn: async () => {
      const blob = await unwrap(await apiClient.GET("/apis/web/v1/export", { parseAs: "blob" }));
      const url = window.URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = "koito_export.json";
      document.body.appendChild(a);
      a.click();
      a.remove();
      window.URL.revokeObjectURL(url);
    },
    onError: (err) => setError(err instanceof Error ? err.message : String(err)),
  });

  const handleExport = () => {
    setError("");
    exportMutation.mutate();
  };

  return (
    <div>
      <SubHeader>Export</SubHeader>
      <AsyncButton loading={exportMutation.isPending} onClick={handleExport}>
        Export Data
      </AsyncButton>
      {error && <p className="text-error">{error}</p>}
    </div>
  );
}
