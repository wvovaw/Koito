import { logout, updateUser } from "api/api";
import { useState } from "react";

import { useAppContext } from "~/providers/AppProvider";
import { reloadPage } from "~/utils/pageReload";

import { AsyncButton } from "../AsyncButton";
import SubHeader from "../primitives/SubHeader";

export default function Account() {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPw, setConfirmPw] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");
  const { user, setUsername: setCtxUsername } = useAppContext();

  const logoutHandler = async () => {
    setLoading(true);
    try {
      const r = await logout();
      if (r.ok) {
        reloadPage();
      } else {
        const body = await r.json();
        setError(body.error);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoading(false);
    }
  };
  const updateHandler = async () => {
    setError("");
    setSuccess("");
    if (password != "" && confirmPw === "") {
      setError("confirm your new password before submitting");
      return;
    }
    setError("");
    setSuccess("");
    setLoading(true);
    try {
      const r = await updateUser(username, password);
      if (r.ok) {
        setSuccess("sucessfully updated user");
        if (username != "") {
          setCtxUsername(username);
        }
        setUsername("");
        setPassword("");
        setConfirmPw("");
      } else {
        const body = await r.json();
        setError(body.error);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoading(false);
    }
  };

  return (
    <>
      <SubHeader>Account</SubHeader>
      <div className="flex flex-col gap-6">
        <div className="flex flex-col gap-4 items-center">
          <p>
            You're logged in as <strong>{user?.username}</strong>
          </p>
          <AsyncButton loading={loading} onClick={logoutHandler}>
            Logout
          </AsyncButton>
        </div>
        <SubHeader>Update User</SubHeader>
        <form action="#" onSubmit={(e) => e.preventDefault()} className="flex flex-col gap-4">
          <div className="flex gap-4">
            <input
              name="koito-update-username"
              type="text"
              aria-label="Update username"
              placeholder="Update username"
              className="w-full mx-auto fg bg rounded p-2"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
            />
          </div>
          <div className="w-fit">
            <AsyncButton loading={loading} onClick={updateHandler}>
              Submit
            </AsyncButton>
          </div>
        </form>
        <form action="#" onSubmit={(e) => e.preventDefault()} className="flex flex-col gap-4">
          <div className="flex gap-4">
            <input
              name="koito-update-password"
              type="password"
              aria-label="Update password"
              placeholder="Update password"
              className="w-full mx-auto fg bg rounded p-2"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
            <input
              name="koito-confirm-password"
              type="password"
              aria-label="Confirm new password"
              placeholder="Confirm new password"
              className="w-full mx-auto fg bg rounded p-2"
              value={confirmPw}
              onChange={(e) => setConfirmPw(e.target.value)}
            />
          </div>
          <div className="w-fit">
            <AsyncButton loading={loading} onClick={updateHandler}>
              Submit
            </AsyncButton>
          </div>
        </form>
        {success != "" && <p className="success">{success}</p>}
        {error != "" && <p className="error">{error}</p>}
      </div>
    </>
  );
}
