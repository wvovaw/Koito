import { useState } from "react";

import { AsyncButton } from "../AsyncButton";
import SubHeader from "../primitives/SubHeader";

export default function ExportModal() {
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  const handleExport = async () => {
    setLoading(true);
    setError("");
    try {
      const res = await fetch(`/apis/web/v1/export`, {
        method: "GET",
      });
      if (res.ok) {
        const blob = await res.blob();
        const url = window.URL.createObjectURL(blob);
        const a = document.createElement("a");
        a.href = url;
        a.download = "koito_export.json";
        document.body.appendChild(a);
        a.click();
        a.remove();
        window.URL.revokeObjectURL(url);
      } else {
        const body = await res.json();
        setError(body.error);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoading(false);
    }
  };

  return (
    <div>
      <SubHeader>Export</SubHeader>
      <AsyncButton loading={loading} onClick={handleExport}>
        Export Data
      </AsyncButton>
      {error && <p className="error">{error}</p>}
    </div>
  );
}
