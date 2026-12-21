import { useState } from "react";

import AllTimeStats from "~/components/AllTimeStats";
import TopAlbumsCard from "~/components/TopAlbumsCard";
import TopArtistsCard from "~/components/TopArtistsCard";
import TopTracks from "~/components/TopTracks";
import { ActivityGrid, LastPlayed } from "~/features/listens";
import { AsyncButton } from "~/shared/ui/AsyncButton";

import { useTheme } from "../hooks/useTheme";
import { parseCustomTheme, defaultCustomTheme, serializeCustomTheme } from "../model/theme";

export default function ThemeHelper() {
  const [custom, setCustom] = useState(() => serializeCustomTheme(defaultCustomTheme));
  const { setCustomTheme } = useTheme();

  const handleCustomTheme = () => {
    const theme = parseCustomTheme(custom);
    if (theme) setCustomTheme(theme);
  };

  const homeItems = 10;

  return (
    <div className="mt-10 flex flex-col gap-10 items-center">
      <div className="flex gap-5">
        <AllTimeStats />
        <ActivityGrid />
      </div>
      <div className="container justify-center flex flex-wrap gap-10">
        <TopArtistsCard period="all_time" />
        <TopAlbumsCard period="all_time" />
        <TopTracks period="all_time" limit={homeItems} />
        <LastPlayed limit={5} />
      </div>
      <div className="flex gap-10">
        <div className="flex flex-col items-center gap-3 bg-secondary p-5 rounded-lg">
          <textarea
            name="custom-theme"
            aria-label="Custom theme JSON"
            onChange={(e) => setCustom(e.target.value)}
            id="custom-theme-input"
            className="bg-(--color-bg) w-[300px] p-5 h-full rounded-md"
            value={custom}
          />
          <AsyncButton onClick={handleCustomTheme}>Submit</AsyncButton>
        </div>
        <div className="flex flex-col gap-6 bg-secondary p-10 rounded-lg">
          <div className="flex flex-col gap-4 items-center">
            <p>
              You"re logged in as <strong>Example User</strong>
            </p>
            <AsyncButton loading={false} onClick={() => {}}>
              Logout
            </AsyncButton>
          </div>
          <div className="flex gap-4">
            <input
              name="koito-update-username"
              type="text"
              aria-label="Update username"
              placeholder="Update username"
              className="w-full mx-auto fg bg rounded p-2"
            />
            <AsyncButton loading={false} onClick={() => {}}>
              Submit
            </AsyncButton>
          </div>
          <div className="flex gap-4">
            <input
              name="koito-update-password"
              type="password"
              aria-label="Update password"
              placeholder="Update password"
              className="w-full mx-auto fg bg rounded p-2"
            />
            <input
              name="koito-confirm-password"
              type="password"
              aria-label="Confirm password"
              placeholder="Confirm password"
              className="w-full mx-auto fg bg rounded p-2"
            />
            <AsyncButton loading={false} onClick={() => {}}>
              Submit
            </AsyncButton>
          </div>
          <div className="flex gap-2 mt-3">
            <input type="checkbox" id="reverse-merge-order" name="reverse-merge-order" onChange={() => {}} />
            <label htmlFor="reverse-merge-order">Example checkbox</label>
          </div>
          <p className="success">successfully displayed example text</p>
          <p className="error">this is an example of error text</p>
          <p className="info">here is an informational example</p>
          <p className="warning">heed this warning, traveller</p>
        </div>
      </div>
    </div>
  );
}
