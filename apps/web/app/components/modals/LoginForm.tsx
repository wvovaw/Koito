import { useMutation } from "@tanstack/react-query";
import { useState } from "react";

import { apiClient, unwrap } from "~/shared/api/client";
import { reloadPage } from "~/shared/lib/pageReload";
import { AsyncButton } from "~/shared/ui/AsyncButton";
import SubHeader from "~/shared/ui/SubHeader";

export default function LoginForm() {
  const [error, setError] = useState("");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [remember, setRemember] = useState(false);

  const loginMutation = useMutation({
    mutationFn: async (vars: { username: string; password: string; remember: boolean }) =>
      unwrap(
        await apiClient.POST("/apis/web/v1/login", {
          body: {
            username: vars.username,
            password: vars.password,
            remember_me: vars.remember,
          },
        }),
      ),
    onSuccess: () => reloadPage(),
    onError: (err) => setError(err instanceof Error ? err.message : String(err)),
  });

  const loginHandler = () => {
    if (username && password) {
      setError("");
      loginMutation.mutate({ username, password, remember });
    } else if (username || password) {
      setError("username and password are required");
    }
  };

  return (
    <>
      <SubHeader>Log In</SubHeader>
      <div className="flex flex-col items-center gap-4 w-full">
        <p>
          Logging in gives you access to <strong>admin tools</strong>, such as updating images, merging items, deleting
          items, and more.
        </p>
        <form action="#" className="flex flex-col items-center gap-4 w-3/4" onSubmit={(e) => e.preventDefault()}>
          <input
            name="koito-username"
            type="text"
            placeholder="Username"
            aria-label="Username"
            className="w-full mx-auto fg bg rounded p-2"
            onChange={(e) => setUsername(e.target.value)}
          />
          <input
            name="koito-password"
            type="password"
            placeholder="Password"
            aria-label="Password"
            className="w-full mx-auto fg bg rounded p-2"
            onChange={(e) => setPassword(e.target.value)}
          />
          <div className="flex gap-2 items-center">
            <input type="checkbox" name="koito-remember" id="koito-remember" onChange={() => setRemember(!remember)} />
            <label htmlFor="koito-remember">Remember me</label>
          </div>
          <AsyncButton loading={loginMutation.isPending} onClick={loginHandler}>
            Login
          </AsyncButton>
        </form>
        <p className="error">{error}</p>
      </div>
    </>
  );
}
