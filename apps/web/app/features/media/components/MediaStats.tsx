import { timeListenedString } from "~/shared/lib/utils";

interface Props {
  listenCount: number;
  timeListened: number;
  firstListen: number;
}

export function MediaStats({ listenCount, timeListened, firstListen }: Props) {
  return (
    <>
      {listenCount > 0 && (
        <p>
          {listenCount} play{listenCount > 1 ? "s" : ""}
        </p>
      )}
      {timeListened !== 0 && (
        <p title={Math.floor(timeListened / 60 / 60) + " hours"}>{timeListenedString(timeListened)}</p>
      )}
      {firstListen > 0 && (
        <p title={new Date(firstListen * 1000).toLocaleString()}>
          Listening since {new Date(firstListen * 1000).toLocaleDateString()}
        </p>
      )}
    </>
  );
}
