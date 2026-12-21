import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { apiClient, unwrap } from "~/shared/api/client";
import { reloadPage } from "~/shared/lib/pageReload";
import { useAppContext } from "~/shared/providers/AppProvider";
import { AsyncButton } from "~/shared/ui/AsyncButton";
import SubHeader from "~/shared/ui/SubHeader";

export default function Account() {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPw, setConfirmPw] = useState("");
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");
  const { user, setUsername: setCtxUsername } = useAppContext();
  const queryClient = useQueryClient();

  const logoutMutation = useMutation({
    mutationFn: async () => unwrap(await apiClient.POST("/apis/web/v1/logout")),
    onSuccess: () => reloadPage(),
    onError: (err) => setError(err instanceof Error ? err.message : String(err)),
  });

  const updateMutation = useMutation({
    mutationFn: async (vars: { username: string; password: string }) =>
      unwrap(
        await apiClient.PATCH("/apis/web/v1/user", {
          body: { username: vars.username, password: vars.password },
        }),
      ),
    onSuccess: (_data, vars) => {
      setSuccess("sucessfully updated user");
      if (vars.username != "") {
        setCtxUsername(vars.username);
      }
      setUsername("");
      setPassword("");
      setConfirmPw("");
      void queryClient.invalidateQueries();
    },
    onError: (err) => setError(err instanceof Error ? err.message : String(err)),
  });

  const loading = logoutMutation.isPending || updateMutation.isPending;

  const logoutHandler = () => {
    setError("");
    logoutMutation.mutate();
  };

  const updateHandler = () => {
    setError("");
    setSuccess("");
    if (password != "" && confirmPw === "") {
      setError("confirm your new password before submitting");
      return;
    }
    updateMutation.mutate({ username, password });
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
