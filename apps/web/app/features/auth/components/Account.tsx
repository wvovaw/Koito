import { useState, type FormEvent } from "react";

import { useAppContext } from "~/shared/providers/AppProvider";
import { AsyncButton } from "~/shared/ui/AsyncButton";
import SubHeader from "~/shared/ui/SubHeader";

import { useLogout, useUpdateUser } from "../api/mutations";
import { validateAccountUpdate } from "../model/forms";

export default function Account() {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPw, setConfirmPw] = useState("");
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");
  const { user, setUsername: setCtxUsername } = useAppContext();
  const logoutMutation = useLogout();
  const updateMutation = useUpdateUser();

  const loading = logoutMutation.isPending || updateMutation.isPending;

  const logoutHandler = () => {
    setError("");
    logoutMutation.mutate(undefined, {
      onError: (err) => setError(err instanceof Error ? err.message : String(err)),
    });
  };

  const updateHandler = () => {
    setError("");
    setSuccess("");
    const validationError = validateAccountUpdate(password, confirmPw);
    if (validationError) {
      setError(validationError);
      return;
    }
    updateMutation.mutate(
      { username, password },
      {
        onSuccess: (_data, vars) => {
          setSuccess("sucessfully updated user");
          if (vars.username !== "") {
            setCtxUsername(vars.username);
          }
          setUsername("");
          setPassword("");
          setConfirmPw("");
        },
        onError: (err) => setError(err instanceof Error ? err.message : String(err)),
      },
    );
  };

  const submitHandler = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    updateHandler();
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
        <form onSubmit={submitHandler} className="flex flex-col gap-4">
          <div className="flex gap-4">
            <input
              name="koito-update-username"
              type="text"
              aria-label="Update username"
              placeholder="Update username"
              className="w-full mx-auto text-fg bg-bg rounded p-2"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
            />
          </div>
          <div className="w-fit">
            <AsyncButton type="submit" loading={loading}>
              Submit
            </AsyncButton>
          </div>
        </form>
        <form onSubmit={submitHandler} className="flex flex-col gap-4">
          <div className="flex gap-4">
            <input
              name="koito-update-password"
              type="password"
              aria-label="Update password"
              placeholder="Update password"
              className="w-full mx-auto text-fg bg-bg rounded p-2"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
            <input
              name="koito-confirm-password"
              type="password"
              aria-label="Confirm new password"
              placeholder="Confirm new password"
              className="w-full mx-auto text-fg bg-bg rounded p-2"
              value={confirmPw}
              onChange={(e) => setConfirmPw(e.target.value)}
            />
          </div>
          <div className="w-fit">
            <AsyncButton type="submit" loading={loading}>
              Submit
            </AsyncButton>
          </div>
        </form>
        {success != "" && <p className="text-success">{success}</p>}
        {error != "" && <p className="text-error">{error}</p>}
      </div>
    </>
  );
}
