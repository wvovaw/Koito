import { useQuery } from "@tanstack/react-query";
import { ExternalLink } from "lucide-react";
import { Link } from "react-router";

import { useAppContext } from "~/shared/providers/AppProvider";
import { getLatestRelease } from "~/shared/providers/updateCheck";

export default function About() {
  const { updateAvailable, currentVersion } = useAppContext();
  const { data: latestVersionInfo } = useQuery({
    queryKey: ["latest-release"],
    queryFn: getLatestRelease,
    retry: false,
  });

  return (
    <div>
      <div className="w-full bg p-6 rounded-sm flex flex-col items-center gap-4">
        <div className="inline-flex items-center">
          <img src="/web-app-manifest-192x192.png" alt="koito logo" style={{ width: 70 }} />
          <h5 className="text-6xl font-semibold">Koito</h5>
        </div>
        <div className="px-2 py-1 rounded-sm bg-secondary">Koito {currentVersion}</div>
        {updateAvailable && latestVersionInfo && (
          <Link
            className="text-(--color-info) text-sm mt-1 hover:cursor-pointer"
            to={latestVersionInfo.html_url}
            target="_blank"
          >
            <span className="inline-flex items-center gap-1">
              🛈 Update available - click to view release
              <ExternalLink size={14} />
            </span>
          </Link>
        )}
        {!latestVersionInfo && <div>Loading...</div>}
      </div>
    </div>
  );
}
