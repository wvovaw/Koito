import { useDeferredValue, useEffect, useState } from "react";
import { Modal } from "./Modal";
import { search, type SearchResponse } from "api/api";
import SearchResults from "./SearchModal/SearchResults";
import type {
  MergeFunc,
  MergeSearchCleanerFunc,
} from "~/routes/MediaItems/MediaLayout";
import { useNavigate } from "react-router";
import SubHeader from "../primitives/SubHeader";
import { AsyncButton } from "../AsyncButton";

interface Props {
  open: boolean;
  setOpen: Function;
  type: string;
  currentId: number;
  currentTitle: string;
  mergeFunc: MergeFunc;
  mergeCleanerFunc: MergeSearchCleanerFunc;
}

export default function MergeModal(props: Props) {
  const [query, setQuery] = useState(props.currentTitle);
  const [data, setData] = useState<SearchResponse>();
  const deferredQuery = useDeferredValue(query);
  const [mergeTarget, setMergeTarget] = useState<{ title: string; id: number }>(
    { title: "", id: 0 },
  );
  const [mergeOrderReversed, setMergeOrderReversed] = useState(false);
  const [replaceImage, setReplaceImage] = useState(false);
  const [createRedirect, setCreateRedirect] = useState(true);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | undefined>();
  const [mergeWarning, setMergeWarning] = useState<string | undefined>();
  const navigate = useNavigate();

  const closeMergeModal = () => {
    props.setOpen(false);
    setQuery("");
    setData(undefined);
    setMergeOrderReversed(false);
    setMergeTarget({ title: "", id: 0 });
    setCreateRedirect(true);
    setMergeWarning(undefined);
    setError(undefined);
  };

  const toggleSelect = ({ title, id }: { title: string; id: number }) => {
    setMergeTarget({ title: title, id: id });
  };

  const finishMerge = () => {
    if (mergeOrderReversed) {
      navigate(`/${props.type.toLowerCase()}/${mergeTarget.id}`);
      closeMergeModal();
    } else {
      window.location.reload();
    }
  };

  const doMerge = async () => {
    setLoading(true);
    setError(undefined);
    setMergeWarning(undefined);
    let from, to;
    if (!mergeOrderReversed) {
      from = mergeTarget;
      to = { id: props.currentId, title: props.currentTitle };
    } else {
      from = { id: props.currentId, title: props.currentTitle };
      to = mergeTarget;
    }
    try {
      const r = await props.mergeFunc(from.id, to.id, {
        replaceImage,
        createRedirect:
          props.type.toLowerCase() === "track" ? createRedirect : false,
      });
      setLoading(false);
      if (!r.ok) {
        const body = await r.json().catch(() => undefined);
        setError(body?.error ?? "Merge failed");
        return;
      }
      // A track merge that had to keep conflicting listens on the source track
      // replies with 200 and a warning instead of the usual 204.
      if (r.status === 200) {
        const body = await r.json().catch(() => undefined);
        if (body?.conflicting_listens > 0 && body?.message) {
          setMergeWarning(body.message);
          return;
        }
      }
      finishMerge();
    } catch (err) {
      setLoading(false);
      console.log(err);
      setError("Merge failed");
    }
  };

  useEffect(() => {
    if (deferredQuery) {
      search(deferredQuery).then((r) => {
        r = props.mergeCleanerFunc(r, props.currentId);
        setData(r);
      });
    }
  }, [deferredQuery]);

  return (
    <Modal isOpen={props.open} onClose={closeMergeModal}>
      <SubHeader>Merge {props.type}s</SubHeader>
      <div className="flex flex-col items-center">
        <input
          type="text"
          autoFocus
          defaultValue={props.currentTitle}
          // i find my stupid a(n) logic to be a little silly so im leaving it in even if its not optimal
          placeholder={`Search for a${
            props.type.toLowerCase()[0] === "a" ? "n" : ""
          } ${props.type.toLowerCase()} to be merged into the current ${props.type.toLowerCase()}`}
          className="w-full mx-auto fg bg rounded p-2"
          onFocus={(e) => {
            setQuery(e.target.value);
            e.target.select();
          }}
          onChange={(e) => setQuery(e.target.value)}
        />
        <SearchResults selectorMode data={data} onSelect={toggleSelect} />
        {mergeTarget.id !== 0 ? (
          <div className="flex flex-col items-center">
            {mergeOrderReversed ? (
              <p className="mt-5 mb-5">
                <strong>{props.currentTitle}</strong> will be merged into{" "}
                <strong>{mergeTarget.title}</strong>
              </p>
            ) : (
              <p className="mt-5 mb-5">
                <strong>{mergeTarget.title}</strong> will be merged into{" "}
                <strong>{props.currentTitle}</strong>
              </p>
            )}
            {mergeWarning ? (
              <>
                <div className="warning text-center max-w-md">{mergeWarning}</div>
                <AsyncButton onClick={finishMerge}>Continue</AsyncButton>
              </>
            ) : (
              <AsyncButton onClick={doMerge} loading={loading}>
                Merge Items
              </AsyncButton>
            )}
            {error && <div className="error">{error}</div>}
            <div className="flex items-center gap-2 mt-3">
              <input
                type="checkbox"
                name="reverse-merge-order"
                checked={mergeOrderReversed}
                onChange={() => setMergeOrderReversed(!mergeOrderReversed)}
              />
              <label htmlFor="reverse-merge-order">Reverse merge order</label>
            </div>
            {props.type.toLowerCase() === "track" && (
              <div className="flex items-center gap-2 mt-3">
                <input
                  type="checkbox"
                  name="create-redirect"
                  checked={createRedirect}
                  onChange={() => setCreateRedirect(!createRedirect)}
                />
                <label htmlFor="create-redirect">
                  Redirect future scrobbles to the kept track
                </label>
              </div>
            )}
            {(props.type.toLowerCase() === "album" ||
              props.type.toLowerCase() === "artist") && (
              <div className="flex items-center gap-2 mt-3">
                <input
                  type="checkbox"
                  name="replace-image"
                  checked={replaceImage}
                  onChange={() => setReplaceImage(!replaceImage)}
                />
                <label htmlFor="replace-image">Replace image</label>
              </div>
            )}
          </div>
        ) : (
          ""
        )}
      </div>
    </Modal>
  );
}
